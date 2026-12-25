package books

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
)

// Letter is what goes with a job besides its quotes and invoices.
type Letter struct {
	ID     int64  `json:"id"`
	Kind   string `json:"kind" jsonschema:"order: the confirmation of an order; delivery: a delivery note"`
	Day    string `json:"day"`
	File   int64  `json:"file"`
	Name   string `json:"name"`
	SentTo string `json:"sentTo,omitempty" db:"sent_to"`
	At     string `json:"at"`
}

const (
	letterOrder    = "order"
	letterDelivery = "delivery"
)

func (b *Books) letters(ctx context.Context, document int64) ([]Letter, error) {
	return store.All[Letter](ctx, b.DB, `SELECT l.id, l.kind, l.day, l.file, f.name, l.sent_to, l.at FROM letter l JOIN kit_file f ON f.id=l.file WHERE l.document=? ORDER BY l.id`, document)
}

// Agreed is what a customer said yes to.
type Agreed struct {
	Chosen []int        `json:"chosen" jsonschema:"the optional lines they took, by number"`
	Net    amount.Cents `json:"net"`
	Gross  amount.Cents `json:"gross"`
}

// agreedOn works it out for an accepted quote.
func (b *Books) agreedOn(ctx context.Context, d Document) (*Agreed, error) {
	if d.Kind != sales.Quote || d.State != accepted {
		return nil, nil
	}
	chosen := d.Chosen
	l, err := b.replies(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	if r := yes(l); r != nil {
		chosen = r.Chosen
	}
	t := asChosen(d.Doc, chosen).Totals()
	return &Agreed{Chosen: append([]int{}, chosen...), Net: t.Net, Gross: t.Gross}, nil
}

// OrderView is the confirmation of an order before it goes.
type OrderView struct {
	Page paper.Page `json:"page" jsonschema:"word for word what stands on the letter"`
	Mail Mail       `json:"mail"`
}

type deliveryIn struct {
	ID    int64             `json:"id" jsonschema:"the accepted quote or the invoice" named:"paper"`
	Day   sales.Day         `json:"day,omitzero" jsonschema:"the day it is delivered; today when left out"`
	Lines []paper.Delivered `json:"lines,omitempty" jsonschema:"what is delivered, when it is not everything; left out: all lines but time and travel"`
}

func (b *Books) letterOps() {
	op.Add(b.R, op.Op{Name: "getOrder", Kind: op.Read, Title: text("Auftragsbestätigung ansehen", "See an order confirmation"),
		About: "The written confirmation of an accepted quote (Auftragsbestätigung) and its mail, as they would go out now."},
		func(ctx context.Context, in paperID) (OrderView, error) {
			_, o, c, m, err := b.order(ctx, sendIn{ID: in.ID})
			if err != nil {
				return OrderView{}, err
			}
			return OrderView{Page: b.page(c, o.Read), Mail: m}, nil
		})
	op.Add(b.R, op.Op{Name: "confirmOrder", Kind: op.Reach, Rare: true, Lasting: "Die Bestätigung ist beim Kunden.", Title: text("Auftrag bestätigt", "Confirmed an order"), Does: text("Auftrag bestätigen", "Confirm an order"),
		About: "Mails a customer the written confirmation of their order (Auftragsbestätigung): what they took of an accepted quote, with prices, as a PDF. Whoever accepted on their own page got one already. Leave out subject and text for the usual ones."},
		b.confirmOrder, asks(b.askOrder), reads(b, b.readOrder), op.Try(func(ctx context.Context, in sendIn) error {
			_, _, _, _, err := b.canConfirm(ctx, in)
			return err
		}))
	op.Add(b.R, op.Op{Name: "writeDelivery", Kind: op.Write, Rare: true, Title: text("Lieferschein geschrieben", "Wrote a delivery note"), Does: text("Lieferschein schreiben", "Write a delivery note"),
		About: "Writes a delivery note (Lieferschein) for an accepted quote or an invoice: what is handed over, without prices, with a place to sign. It is kept with the paper as a PDF to print; nothing is sent."},
		b.writeDelivery)
}

// order puts the confirmation together without sending it.
func (b *Books) order(ctx context.Context, in sendIn) (d Document, o paper.Order, c Company, m Mail, err error) {
	if d, err = b.document(ctx, in.ID); err != nil {
		return
	}
	if d.Kind != sales.Quote || d.State != accepted {
		err = fault.New(409, "no-order", "Dazu gibt es noch keinen Auftrag. | Bestätigen lässt sich nur ein Angebot, das der Kunde angenommen hat. | Halte zuerst fest, dass er zugesagt hat.", "There is no order for this yet. | Only a quote the customer accepted can be confirmed. | Note first that they said yes.").Then("answerQuote")
		return
	}
	if c, err = b.company(ctx); err != nil {
		return
	}
	p, err := b.partner(ctx, d.Partner)
	if err != nil {
		return
	}
	if err = b.taken(ctx, &d); err != nil {
		return
	}
	o = paper.Order{Doc: d.Doc, Day: b.Today()}
	l, who := d.Doc.Lang, ""
	if d.Doc.Buyer.Contact != "" {
		who = " " + d.Doc.Buyer.Contact
	}
	about := text("", "")
	if d.Doc.Title != "" {
		about = text(" für „"+d.Doc.Title+"“", " for \""+d.Doc.Title+"\"")
	}
	money := d.Doc.Totals().Gross.Text(l, "EUR")
	m = Mail{To: cmp.Or(strings.TrimSpace(in.To), d.SentTo, p.Party.Email), Subject: o.Name(), Text: text("Guten Tag", "Hello").In(l) + who + ",\n\n" +
		text(fmt.Sprintf("vielen Dank für Ihren Auftrag%s über %s. Anbei bestätigen wir ihn Ihnen schriftlich.\n\nWenn etwas nicht so ist, wie wir es besprochen haben, sagen Sie uns bitte gleich Bescheid.", about.De, money),
			fmt.Sprintf("thank you for your order%s. It comes to %s. Please find our written confirmation attached.\n\nIf anything is not as we agreed, please let us know right away.", about.En, money)).In(l) + "\n\n" + b.goodbye(c, l)}
	m.Subject, m.Text = cmp.Or(strings.TrimSpace(in.Subject), m.Subject), cmp.Or(strings.TrimSpace(in.Text), m.Text)
	return
}

// canConfirm is the confirmation, or what keeps it from going out.
func (b *Books) canConfirm(ctx context.Context, in sendIn) (Document, paper.Order, Company, Mail, error) {
	d, o, c, m, err := b.order(ctx, in)
	if err != nil {
		return d, o, c, m, err
	}
	n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM letter WHERE document=? AND kind=? AND day=? AND sent_to=?`, d.ID, letterOrder, o.Day.String(), m.To)
	if err != nil {
		return d, o, c, m, err
	}
	if n > 0 {
		return d, o, c, m, fault.New(409, "confirmed-today", "Dieser Auftrag ist heute schon bestätigt worden. | Eine zweite Bestätigung würde nur verwirren. | Beim Angebot liegt die, die hinausging.", "This order was confirmed today already. | A second confirmation would only confuse. | The one that went out is with the quote.")
	}
	if m.To == "" {
		return d, o, c, m, noAddress(d.Doc.Buyer.Name)
	}
	return d, o, c, m, b.canMail()
}

func (b *Books) confirmOrder(ctx context.Context, in sendIn) (DocumentView, error) {
	b.once.Lock()
	defer b.once.Unlock()
	if err := b.asSeen(ctx, "confirmOrder", []string{ref("document", in.ID)}, in.ID); err != nil {
		return DocumentView{}, err
	}
	d, o, c, m, err := b.canConfirm(ctx, in)
	if err != nil {
		return DocumentView{}, err
	}
	pdf, err := o.PDF(b.look(ctx, c))
	if err != nil {
		return DocumentView{}, err
	}
	f, err := b.keep(ctx, o.Name()+".pdf", pdf)
	if err != nil {
		return DocumentView{}, err
	}
	m.Text = b.linked(c, d, m.Text)
	ctx = firm(ctx)
	if err := b.mail(ctx, Sent{Kind: mailOrder, Ref: ref("document", d.ID), Name: d.Doc.Buyer.Contact}, m, f.ID); err != nil {
		return DocumentView{}, unsent("Die Auftragsbestätigung", "The confirmation", m.To, err)
	}
	store.Note(ctx, ref("document", d.ID), b.noted(d))
	if _, err := b.DB.Insert(ctx, "letter", store.Set{"document": d.ID, "kind": letterOrder, "day": o.Day.String(), "file": f.ID, "sent_to": m.To, "at": b.stamp()}); err != nil {
		return DocumentView{}, err
	}
	if err := b.Desk.Drop(ctx, ref("document", d.ID), "order"); err != nil {
		return DocumentView{}, err
	}
	if err := b.agreed(ctx, d.Partner); err != nil {
		return DocumentView{}, err
	}
	return b.view(ctx, d.ID)
}

// offerOrder prepares the confirmation of a yes that did not come through the customer's page, for a
// company that has confirmed one before.
func (b *Books) offerOrder(ctx context.Context, id int64) error {
	n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM letter WHERE kind=?`, letterOrder)
	if err != nil || n == 0 {
		return err
	}
	d, _, _, m, err := b.order(ctx, sendIn{ID: id})
	if err != nil || m.To == "" {
		return err
	}
	name := d.Doc.Buyer.Name
	return b.propose(ctx, desk.Proposal{Op: "confirmOrder", Kind: "order", Ref: ref("document", id), Rank: 60}, sendIn{ID: id},
		text("Auftrag von "+name+" bestätigen", "Confirm the order of "+name),
		text("So habt ihr es beim letzten Mal auch gemacht. Darin steht, was vereinbart ist.", "You did the same the last time. It says what was agreed."), text("Der Auftrag gilt trotzdem.", "The order holds all the same."))
}

// staying are units of work and time: nobody carries them in through the door.
var staying = []string{"hour", "day", "month", "year", "km", "person"}

func (b *Books) writeDelivery(ctx context.Context, in deliveryIn) (DocumentView, error) {
	d, err := b.document(ctx, in.ID)
	if err == nil {
		err = d.notOurs()
	}
	if err != nil {
		return DocumentView{}, err
	}
	if d.Kind == sales.Quote && d.State != accepted || d.Kind == sales.Cancellation || d.State == cancelled {
		return DocumentView{}, fault.New(409, "nothing-to-deliver", "Dazu gibt es nichts zu liefern. | Einen Lieferschein gibt es zu einem angenommenen Angebot oder einer Rechnung. | Halte zuerst fest, dass der Kunde zugesagt hat.", "There is nothing to deliver for this. | A delivery note belongs to an accepted quote or an invoice. | Note first that the customer said yes.").Then("answerQuote")
	}
	if err := b.taken(ctx, &d); err != nil {
		return DocumentView{}, err
	}
	d, c, _, err := b.whole(ctx, d)
	if err != nil {
		return DocumentView{}, err
	}
	x := paper.Delivery{Doc: d.Doc, Day: in.Day, Lines: in.Lines}
	if x.Day.IsZero() {
		x.Day = b.Today()
	}
	if len(x.Lines) == 0 {
		var all []paper.Delivered
		for i, l := range d.Doc.Lines {
			if l.Optional {
				continue
			}
			all = append(all, paper.Delivered{No: i + 1})
			if !slices.Contains(staying, l.Unit) {
				x.Lines = append(x.Lines, paper.Delivered{No: i + 1})
			}
		}
		if len(x.Lines) == 0 {
			x.Lines = all
		}
	}
	for _, l := range x.Lines {
		if l.No < 1 || l.No > len(d.Doc.Lines) || l.Qty < 0 {
			return DocumentView{}, fault.Bad("Diese Auswahl passt nicht zum Papier. | Eine der Zeilen gibt es dort nicht. | Wähl die Zeilen noch einmal aus.", "This choice does not fit the paper. | One of the lines is not on it. | Choose the lines again.")
		}
	}
	if len(x.Lines) == 0 {
		return DocumentView{}, fault.Bad("Was wird geliefert? | Auf dem Papier steht noch nichts. | Trag zuerst ein, was der Kunde bekommt.", "What is delivered? | Nothing is on the paper yet. | Enter first what the customer gets.")
	}
	pdf, err := x.PDF(b.look(ctx, c))
	if err != nil {
		return DocumentView{}, err
	}
	f, err := b.keep(ctx, x.Name()+".pdf", pdf)
	if err != nil {
		return DocumentView{}, err
	}
	store.Note(ctx, ref("document", d.ID), b.noted(d))
	if _, err := b.DB.Insert(ctx, "letter", store.Set{"document": d.ID, "kind": letterDelivery, "day": x.Day.String(), "file": f.ID, "at": b.stamp()}); err != nil {
		return DocumentView{}, err
	}
	return b.view(ctx, d.ID)
}
