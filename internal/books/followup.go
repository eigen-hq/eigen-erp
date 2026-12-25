package books

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
)

// A quote nobody answers is most often one somebody forgot. So the customer is asked once, kindly, and never
// a second time: after a week, or earlier when the quote is about to run out.
const (
	askAfter  = 7 // days without a word
	askBefore = 3 // days a quote still has to be good for, when it runs out sooner
	askSoon   = 2 // days a customer has in any case
)

func (b *Books) askOps() {
	op.Add(b.R, op.Op{Name: "getFollowUp", Kind: op.Read, Title: text("Nachfrage ansehen", "See a follow-up"),
		About: "The kind mail that asks a customer about a quote they have not answered, as it would go out now."},
		func(ctx context.Context, in documentID) (Mail, error) {
			_, m, err := b.followUp(ctx, sendIn{ID: in.ID})
			return m, err
		})
	op.Add(b.R, op.Op{Name: "sendFollowUp", Kind: op.Reach, Lasting: "Die Nachfrage ist beim Kunden.", Title: text("Nach einem Angebot gefragt", "Asked about a quote"),
		About: "Mails a customer a kind question about a quote they have not answered, with the quote and the link to it once more. Leave out subject and text for the usual ones. A rule prepares this once for each quote after a week; use it earlier when the person wants to."},
		b.sendFollowUp, op.Card(func(ctx context.Context, in sendIn) (string, string) {
			d, err := b.document(ctx, in.ID)
			if err != nil {
				return "", ""
			}
			return text("Nach dem "+b.nameIn(d, "de")+" fragen", "Ask about "+b.nameIn(d, "en")).Both(), ref("document", d.ID)
		}), op.May(func(ctx context.Context, in sendIn) error { // an AI hears what is missing before it asks for a yes
			if !byAI(ctx) {
				return nil
			}
			d, m, err := b.followUp(ctx, in)
			if err == nil && m.To == "" {
				err = noAddress(d.Doc.Buyer.Name)
			}
			return cmp.Or(err, b.canMail())
		}))
}

// followUp writes the question without sending it.
func (b *Books) followUp(ctx context.Context, in sendIn) (Document, Mail, error) {
	d, err := b.document(ctx, in.ID)
	if err != nil {
		return d, Mail{}, err
	}
	switch {
	case d.Kind != sales.Quote || d.State == draft:
		return d, Mail{}, fault.New(409, "not-a-quote", "Hier gibt es nichts nachzufragen. | Es ist kein Angebot, das schon beim Kunden liegt. | Schick es zuerst.", "There is nothing to ask about here. | It is not a quote the customer has. | Send it first.").Then("sendDocument")
	case d.State != sent:
		return d, Mail{}, fault.New(409, "answered", "Zu diesem Angebot gibt es schon eine Antwort. | Der Kunde hat sich entschieden. | Beim Angebot steht, wie es weitergeht.", "This quote is answered already. | The customer has made up their mind. | The quote says what comes next.")
	}
	c, err := b.company(ctx)
	if err != nil {
		return d, Mail{}, err
	}
	p, err := b.partner(ctx, d.Partner)
	if err != nil {
		return d, Mail{}, err
	}
	l, who := d.Doc.Lang, ""
	if d.Doc.Buyer.Contact != "" {
		who = " " + d.Doc.Buyer.Contact
	}
	about := text("", "")
	if d.Doc.Title != "" {
		about = text(" für „"+d.Doc.Title+"“", " for \""+d.Doc.Title+"\"")
	}
	left := b.Today().Until(d.Doc.Due)
	first := text(fmt.Sprintf("am %s haben wir Ihnen unser Angebot %s%s geschickt. Konnten Sie es sich schon ansehen?", b.dayOf(cmp.Or(d.SentAt, d.IssuedAt)).Text("de"), d.Number, about.De),
		fmt.Sprintf("on %s we sent you our quote %s%s. Have you had a chance to look at it?", b.dayOf(cmp.Or(d.SentAt, d.IssuedAt)).Text("en"), d.Number, about.En))
	good := text(fmt.Sprintf("Es gilt noch bis %s.", d.Doc.Due.Text("de")), fmt.Sprintf("It is good until %s.", d.Doc.Due.Text("en")))
	if left < 0 {
		good = text(fmt.Sprintf("Es galt bis %s. Wenn Sie noch Interesse haben, sagen Sie uns einfach Bescheid.", d.Doc.Due.Text("de")), fmt.Sprintf("It was good until %s. If you are still interested, just let us know.", d.Doc.Due.Text("en")))
	}
	parts := []string{text("Guten Tag", "Hello").In(l) + who + ",", first.In(l) + " " + good.In(l)}
	if at := b.linkAt(c, d); at != "" && left >= 0 {
		see := text("Hier finden Sie es noch einmal:", "Here it is once more:")
		if c.mayAccept(p, d) {
			see = text("Hier finden Sie es noch einmal und können es gleich annehmen:", "Here it is once more, and you can accept it right there:")
		}
		parts = append(parts, see.In(l)+"\n"+at)
	}
	parts = append(parts, text("Wenn etwas unklar ist oder anders sein soll, antworten Sie einfach auf diese Mail. Und falls es gerade nicht passt, genügt uns auch ein kurzes Nein.",
		"If something is unclear or should be different, simply reply to this mail. And if it does not suit you right now, a short no is fine too.").In(l), b.goodbye(c, l))
	m := Mail{To: cmp.Or(strings.TrimSpace(in.To), d.SentTo, p.Party.Email), Subject: text("Ihr Angebot "+d.Number+" von "+c.Seller.Name, "Your quote "+d.Number+" from "+c.Seller.Name).In(l), Text: strings.Join(parts, "\n\n")}
	m.Subject, m.Text = cmp.Or(strings.TrimSpace(in.Subject), m.Subject), cmp.Or(strings.TrimSpace(in.Text), m.Text)
	return d, m, nil
}

func (b *Books) sendFollowUp(ctx context.Context, in sendIn) (DocumentView, error) {
	b.once.Lock()
	defer b.once.Unlock()
	if err := b.asSeen(ctx, "sendFollowUp", []string{ref("document", in.ID)}, in.ID); err != nil {
		return DocumentView{}, err
	}
	d, m, err := b.followUp(ctx, in)
	if err != nil {
		return DocumentView{}, err
	}
	if d.AskedAt != "" && b.dayOf(d.AskedAt) == b.Today() {
		return DocumentView{}, fault.New(409, "asked-today", d.Doc.Buyer.Name+" ist heute schon gefragt worden. | Zwei Mails zum selben Angebot an einem Tag sehen nach einem Versehen aus. | Ab morgen kannst du noch einmal fragen.",
			d.Doc.Buyer.Name+" was asked today already. | Two mails about the same quote on one day look like a mistake. | You can ask again from tomorrow on.")
	}
	if m.To == "" {
		return DocumentView{}, noAddress(d.Doc.Buyer.Name)
	}
	if err := b.canMail(); err != nil {
		return DocumentView{}, err
	}
	c, err := b.company(ctx)
	if err != nil {
		return DocumentView{}, err
	}
	if m.Text, err = b.linked(ctx, c, d, m.Text); err != nil {
		return DocumentView{}, err
	}
	ctx = firm(ctx)
	if err := b.mail(ctx, Sent{Kind: mailAsk, Ref: ref("document", d.ID), Name: d.Doc.Buyer.Contact}, m, d.PDF); err != nil {
		return DocumentView{}, unsent("Die Nachfrage", "The question", err)
	}
	store.Note(ctx, ref("document", d.ID), b.noted(d))
	if err := b.DB.Update(ctx, "document", d.ID, store.Set{"asked_at": b.stamp()}); err != nil {
		return DocumentView{}, err
	}
	if err := b.agreed(ctx, d.Partner); err != nil {
		return DocumentView{}, err
	}
	if err := b.drop(ctx, ref("document", d.ID)); err != nil {
		return DocumentView{}, err
	}
	return b.view(ctx, d.ID)
}

// askAll looks every working day which quotes went quiet.
func (b *Books) askAll(ctx context.Context) error {
	today := b.Today()
	if d := today.Weekday(); d == time.Saturday || d == time.Sunday {
		return nil // nobody wants to hear about a quote then
	}
	c, err := b.company(ctx)
	if err != nil {
		return err
	}
	l, err := store.All[Document](ctx, b.DB, documentCols+`WHERE kind='quote' AND state='sent' AND sent_at<>'' AND asked_at='' AND due>=? ORDER BY sent_at`, today.String())
	if err != nil {
		return err
	}
	talking, lost, err := b.talking(ctx)
	if err != nil {
		return err
	}
	for _, d := range l {
		if talking[ref("document", d.ID)] {
			continue // they do not have it, or it is our turn: that comes first
		}
		// Whoever wrote is talking to us already: from our answer on the days count anew.
		said, err := store.All[Reply](ctx, b.DB, replyCols+`WHERE document=? AND kind IN ('question','mail') ORDER BY id DESC LIMIT 1`, d.ID)
		if err != nil {
			return err
		}
		since := b.dayOf(d.SentAt)
		if len(said) > 0 {
			if said[0].AnsweredAt == "" && said[0].Means != meansNothing {
				continue
			}
			since = b.dayOf(cmp.Or(said[0].AnsweredAt, said[0].At))
		}
		quiet, left := since.Until(today), today.Until(d.Doc.Due)
		if quiet < askSoon || quiet < askAfter && left > askBefore {
			continue
		}
		in := sendIn{ID: d.ID}
		if c.Alone.Quotes && b.mayAlone(ctx, d.Partner) && !lost[ref("document", d.ID)] {
			ctx := store.Begin(ctx, &store.Act{Op: "sendFollowUp", Title: text("Nach einem Angebot gefragt", "Asked about a quote"), Lasting: "Die Nachfrage ist beim Kunden."})
			if _, err := b.sendFollowUp(ctx, in); err == nil {
				continue
			} else if !undeliverable(err) {
				return err
			}
		}
		name, money := d.Doc.Buyer.Name, d.Doc.Totals().Due
		why := text(fmt.Sprintf("Das Angebot über %s liegt seit %d Tagen dort, und es kam noch nichts zurück.", money.Text("de", "EUR"), quiet), fmt.Sprintf("The quote for %s has been there for %d days, and nothing came back yet.", money.Text("en", "EUR"), quiet))
		if left <= askBefore {
			why = text(fmt.Sprintf("Das Angebot über %s gilt nur noch bis %s, und es kam noch nichts zurück.", money.Text("de", "EUR"), d.Doc.Due.Long("de")), fmt.Sprintf("The quote for %s is only good until %s, and nothing came back yet.", money.Text("en", "EUR"), d.Doc.Due.Text("en")))
		}
		what := cmp.Or(d.Title, text(paper.NameOf(sales.Quote, "", "de"), paper.NameOf(sales.Quote, "", "en")).Both()+" "+d.Number)
		if err := b.propose(ctx, desk.Proposal{Op: "sendFollowUp", Kind: "quote", Ref: ref("document", d.ID), Rank: 30}, in,
			text(fmt.Sprintf("Bei %s nachfragen: %s", name, what), fmt.Sprintf("Ask %s: %s", name, what)), why,
			text("Der Auftrag geht vielleicht verloren, nur weil die Mail untergegangen ist.", "The job may be lost only because the mail got buried.")); err != nil {
			return err
		}
	}
	return nil
}
