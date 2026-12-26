package books

import (
	"context"
	"fmt"
	"slices"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
)

// A job can be billed in several steps: parts ask for money before the work is done, and the final
// invoice bills all of it and takes off what came in on them. By law only what was paid is taken off
// (UStAE 14.8). So a part that was not paid, or not in full, is no longer owed by itself once the final
// invoice is out: what it adds to the books shrinks to what came in, and the rest is in the final one.

// merged is a part that was not paid in full and went into the final invoice.
const merged = "merged"

// Job is how far something is billed that is billed in several steps.
type Job struct {
	Whole  amount.Cents `json:"whole,omitempty" jsonschema:"what was agreed, with tax; left out when nobody said"`
	Billed amount.Cents `json:"billed" jsonschema:"on invoices that are out, with tax"`
	Paid   amount.Cents `json:"paid"`
	Drafts amount.Cents `json:"drafts,omitempty" jsonschema:"in drafts that are not out yet"`
	Final  bool         `json:"final,omitempty" jsonschema:"all of it is billed"`
}

// parts are the part invoices a final one of the same job has to account for: of the same quote, else
// the same project, else the same customer where a part belongs to neither.
func (b *Books) parts(ctx context.Context, d Document) ([]Document, error) {
	where, id := sameJob(d)
	return store.All[Document](ctx, b.DB, documentCols+`WHERE kind='invoice' AND step='part' AND merged IS NULL AND state IN ('open','paid','lost') AND `+where+` ORDER BY day, id`, id)
}

// sameJob finds the papers of one job. A quote and its project are the same one, whichever of them a part
// was billed from.
func sameJob(d Document) (where string, id int64) {
	switch {
	case d.Quote != 0:
		return `(quote=?1 OR quote IS NULL AND project=(SELECT q.project FROM document q WHERE q.id=?1))`, d.Quote
	case d.Project != 0:
		return `(project=?1 OR quote IN (SELECT q.id FROM document q WHERE q.kind='quote' AND q.project=?1))`, d.Project
	}
	return `quote IS NULL AND project IS NULL AND partner=?1`, d.Partner
}

// waiting are the drafts of the same job, without those that correct an invoice that counts already.
func (b *Books) waiting(ctx context.Context, d Document) ([]Document, error) {
	where, id := sameJob(d)
	return store.All[Document](ctx, b.DB, documentCols+`WHERE kind='invoice' AND state='draft' AND NOT `+correcting+` AND `+where+` ORDER BY id`, id)
}

// stepOf says what an invoice over a whole job is: the final one as soon as there are parts, also ones
// that are still to go out.
func (b *Books) stepOf(ctx context.Context, d Document) (sales.Step, error) {
	where, id := sameJob(d)
	n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM document WHERE kind='invoice' AND step='part' AND merged IS NULL AND state<>'cancelled' AND `+where, id)
	if err != nil || n == 0 {
		return "", err
	}
	return sales.Final, nil
}

// noParts makes a waiting final invoice a usual one when the last part it had was thrown away.
func (b *Books) noParts(ctx context.Context, part Document) error {
	l, err := b.waiting(ctx, part)
	if err != nil {
		return err
	}
	for _, d := range l {
		if d.Step != sales.Final {
			continue
		}
		if step, err := b.stepOf(ctx, d); err != nil || step != "" {
			return err
		}
		if err := b.DB.Update(ctx, "document", d.ID, store.Set{"step": ""}); err != nil {
			return err
		}
	}
	return nil
}

// oneJob keeps a job from being billed twice when a draft goes out: a part asks for nothing once all of it
// is billed, and what still waits as a part goes when the whole goes out.
func (b *Books) oneJob(ctx context.Context, d Document) error {
	if d.Kind != sales.Invoice || d.Quote == 0 {
		return nil
	}
	if d.Step == sales.Part {
		l, err := store.All[string](ctx, b.DB, `SELECT number FROM document WHERE kind='invoice' AND quote=? AND step<>'part' AND issued_at<>'' AND state<>'cancelled' LIMIT 1`, d.Quote)
		if err != nil || len(l) == 0 {
			return err
		}
		return fault.New(409, "all-billed", "Der ganze Auftrag ist schon abgerechnet. | Rechnung "+l[0]+" enthält alles, ein Abschlag dazu wäre zu viel. | Lösch diesen Entwurf.", "The whole job is billed already. | Invoice "+l[0]+" covers all of it, a part on top would be too much. | Delete this draft.").Then("deleteDraft")
	}
	l, err := b.waiting(ctx, d)
	if err != nil {
		return err
	}
	for _, x := range l {
		if x.ID == d.ID || x.Step != sales.Part || x.Quote != d.Quote || x.Replaces != 0 {
			continue
		}
		if err := b.drop(ctx, ref("document", x.ID)); err != nil {
			return err
		}
		if err := b.DB.Delete(ctx, "document", x.ID); err != nil {
			return err
		}
	}
	return nil
}

func draftWaits() error {
	return fault.New(409, "draft-waits", "Dafür liegt schon ein Entwurf über alles bereit. | Beides zusammen wäre zu viel. | Lösch den Entwurf, dann geht auch ein Abschlag.", "There is a draft over all of it already. | Both together would be too much. | Delete the draft, then a part of it can be billed.").Then("deleteDraft")
}

// received is what came in on a paper so far.
func (b *Books) received(ctx context.Context, id int64) (amount.Cents, error) {
	return store.One[amount.Cents](ctx, b.DB, `SELECT coalesce(sum(sum+early),0) FROM payment WHERE document=?`, id)
}

// whatCame adds to a draft what follows from money: what was paid on its parts, what it takes over from
// the invoice it replaces, and which one that is.
func (b *Books) whatCame(ctx context.Context, d *Document) error {
	d.Doc.Before = nil
	if d.Kind == sales.Invoice && d.Step == sales.Final {
		l, err := b.parts(ctx, *d)
		if err != nil {
			return err
		}
		for _, p := range l {
			e := sales.Earlier{Number: p.Number, Date: p.Doc.Date, Open: p.Paid < p.Gross}
			if p.Paid > 0 {
				e.Groups = p.Doc.Received(p.Paid)
			}
			d.Doc.Before = append(d.Doc.Before, e)
		}
	}
	d.Doc.Paid = 0
	if d.Replaces != 0 {
		old, err := b.document(ctx, d.Replaces)
		if err != nil {
			return err
		}
		d.Doc.Refers, d.Doc.RefersDate = "", sales.Day{}
		if old.Partner != d.Partner {
			return nil // it was the wrong customer: this is another matter for them, and the money is not theirs
		}
		d.Doc.Refers, d.Doc.RefersDate = old.Number, old.Doc.Date
		got, err := b.received(ctx, d.ID)
		if err != nil {
			return err
		}
		if old.State != cancelled {
			before, err := b.received(ctx, old.ID)
			if err != nil {
				return err
			}
			got += before
		}
		_, gross := d.Doc.Totals().Own()
		d.Doc.Paid = max(0, min(got, gross))
	}
	return nil
}

// merge accounts for the parts in the final invoice that just went out: each now adds only what came in.
func (b *Books) merge(ctx context.Context, d Document) error {
	l, err := b.parts(ctx, d)
	if err != nil {
		return err
	}
	for _, p := range l {
		if err := b.lose(ctx, p, 0, b.Today()); err != nil { // the final invoice asks for it again
			return err
		}
		s := store.Set{"merged": d.ID, "gross": p.Paid, "net": amount.Cents(0)}
		if p.Paid > 0 {
			s["net"] = sales.Earlier{Groups: p.Doc.Received(p.Paid)}.Net()
		}
		if p.Paid < p.Gross {
			s["state"] = merged
		}
		if err := b.DB.Update(ctx, "document", p.ID, s); err != nil {
			return err
		}
		if err := b.drop(ctx, ref("document", p.ID)); err != nil {
			return err
		}
	}
	return nil
}

// part lets the parts stand for themselves again once their final invoice is cancelled.
func (b *Books) part(ctx context.Context, final int64) error {
	l, err := store.All[Document](ctx, b.DB, documentCols+`WHERE merged=?`, final)
	if err != nil {
		return err
	}
	for _, p := range l {
		net, gross := p.Doc.Totals().Own()
		st := open
		if p.Paid >= gross {
			st = paid
		}
		if err := b.DB.Update(ctx, "document", p.ID, store.Set{"merged": nil, "net": net, "gross": gross, "state": st}); err != nil {
			return err
		}
	}
	return nil
}

// lose says how much of an invoice is given up now. Each change is a row of its own, so a month the tax
// advisor has stays as it was handed over.
func (b *Books) lose(ctx context.Context, d Document, sum amount.Cents, day sales.Day) error {
	have, err := store.One[amount.Cents](ctx, b.DB, `SELECT coalesce(sum(sum),0) FROM loss WHERE document=?`, d.ID)
	if err != nil || have == sum {
		return err
	}
	_, err = b.DB.Insert(ctx, "loss", store.Set{"document": d.ID, "day": day.String(), "sum": sum - have, "at": b.stamp()})
	return err
}

// carry moves the payments of one paper to another: a corrected invoice keeps the money of the one it
// replaces, and gives it back when it is thrown away.
func (b *Books) carry(ctx context.Context, from, to int64, back bool) error {
	l, err := store.All[Payment](ctx, b.DB, paymentCols+`WHERE document=? ORDER BY day, id`, from)
	if err != nil || len(l) == 0 {
		return err
	}
	for _, p := range l {
		if err := b.DB.Update(ctx, "payment", p.ID, store.Set{"document": to, "carried": !back}); err != nil {
			return err
		}
	}
	if err := b.settle(ctx, from); err != nil {
		return err
	}
	return b.settle(ctx, to)
}

// tooMuch gives back what a corrected invoice no longer asks for: it stays with the cancelled one and is
// paid out from there.
func (b *Books) tooMuch(ctx context.Context, d Document) error {
	if d.Replaces == 0 {
		return nil
	}
	got, err := b.received(ctx, d.ID)
	if err != nil {
		return err
	}
	over := got - max(0, d.Gross)
	if over <= 0 {
		return nil
	}
	l, err := store.All[Payment](ctx, b.DB, paymentCols+`WHERE document=? ORDER BY day DESC, id DESC`, d.ID)
	if err != nil {
		return err
	}
	for _, p := range l {
		if over <= 0 {
			break
		}
		all := p.Sum + p.Early
		if all <= over {
			err = b.DB.Update(ctx, "payment", p.ID, store.Set{"document": d.Replaces, "carried": false})
			over -= all
		} else {
			// What was let off for paying soon was never paid, so it is not paid back: it goes first.
			early := min(p.Early, over)
			sum := over - early
			if err = b.DB.Update(ctx, "payment", p.ID, store.Set{"sum": p.Sum - sum, "early": p.Early - early}); err == nil && sum > 0 {
				_, err = b.DB.Insert(ctx, "payment", store.Set{"entry": null(p.Entry), "document": d.Replaces, "day": p.Day, "sum": sum, "how": p.How, "handed": p.Handed, "at": b.stamp()})
			}
			over = 0
		}
		if err != nil {
			return err
		}
	}
	return b.settle(ctx, d.Replaces)
}

// job works out how far a paper's job is billed; nil when it is billed at once.
func (b *Books) job(ctx context.Context, d Document) (*Job, error) {
	quote := d.Quote
	if d.Kind == sales.Quote {
		quote = d.ID
	}
	where, id := `quote=?`, quote
	if quote == 0 {
		if d.Step == "" || d.Project == 0 {
			return nil, nil
		}
		where, id = `project=?`, d.Project
	}
	x, err := store.One[struct {
		Billed amount.Cents `json:"billed"`
		Paid   amount.Cents `json:"paid"`
		Drafts amount.Cents `json:"drafts"`
		Parts  int          `json:"parts"`
		Whole  int          `json:"whole"`
		Final  int64        `json:"final"`
	}](ctx, b.DB, `SELECT coalesce(sum(CASE WHEN issued_at<>'' THEN gross END),0) AS billed, coalesce(sum(CASE WHEN issued_at<>'' THEN paid END),0) AS paid,
		coalesce(sum(CASE WHEN issued_at='' THEN gross END),0) AS drafts, coalesce(sum(step='part'),0) AS parts, coalesce(sum(issued_at<>'' AND step<>'part'),0) AS whole,
		coalesce(max(CASE WHEN step='final' THEN id END),0) AS final
		FROM document WHERE kind='invoice' AND state<>'cancelled' AND NOT `+correcting+` AND `+where, id)
	if err != nil || x.Parts == 0 {
		return nil, err
	}
	j := &Job{Billed: x.Billed, Paid: x.Paid, Drafts: x.Drafts, Final: x.Whole > 0}
	if x.Final != 0 {
		// The final invoice says what the job comes to. Its draft already asks for what the parts did not bring.
		f, err := b.document(ctx, x.Final)
		if err != nil {
			return nil, err
		}
		if !j.Final {
			if f, _, _, err = b.whole(ctx, f); err != nil {
				return nil, err
			}
		}
		if j.Whole = f.Doc.Totals().Gross; !j.Final {
			j.Billed = j.Paid
		}
	} else if quote != 0 {
		q, err := b.document(ctx, quote)
		if err != nil {
			return nil, err
		}
		if q, _, _, err = b.whole(ctx, q); err != nil {
			return nil, err
		}
		if err := b.taken(ctx, &q); err != nil {
			return nil, err
		}
		j.Whole = q.Doc.Totals().Gross
	}
	return j, nil
}

type billQuoteIn struct {
	ID    int64        `json:"id" named:"paper"`
	Share amount.Rate  `json:"share,omitempty" jsonschema:"per cent of the whole to ask for now, before the work is done; left out: all that is left"`
	Sum   amount.Cents `json:"sum,omitempty" jsonschema:"instead of share: how much to ask for now, without tax"`
}

func (b *Books) stepOps() {
	op.Add(b.R, op.Op{Name: "billQuote", Kind: op.Write, Title: text("Angebot abgerechnet", "Billed a quote"), Does: text("Angebot abrechnen", "Bill a quote"),
		About: "Writes the draft of an invoice for a quote. With share or sum it is a progress invoice (Abschlagsrechnung) that asks for a part before the work is done. Without them it bills everything: where progress invoices went out before, as the final invoice (Schlussrechnung) that takes off what was paid on them, otherwise as a usual one. The quote counts as accepted then. sendDocument sends the draft, with one yes."},
		func(ctx context.Context, in billQuoteIn) (DocumentView, error) {
			id, err := b.billQuote(ctx, in)
			if err != nil {
				return DocumentView{}, err
			}
			return b.view(ctx, id)
		})
}

// billQuote writes the invoice for a quote, or for a part of it.
func (b *Books) billQuote(ctx context.Context, in billQuoteIn) (int64, error) {
	b.edits.Lock()
	defer b.edits.Unlock()
	return b.bill(ctx, in)
}

// bill does it for somebody who holds edits already. Whoever is writing must hold it before they start:
// only one can write, and the other way round each waits for the other.
func (b *Books) bill(ctx context.Context, in billQuoteIn) (int64, error) {
	q, err := b.document(ctx, in.ID)
	if err != nil {
		return 0, err
	}
	if q.Kind != sales.Quote {
		return 0, fault.New(409, "not-a-quote", "Das ist kein Angebot. | Eine Rechnung lässt sich nicht noch einmal abrechnen. | Schreib eine neue oder kopiere diese.", "This is not a quote. | An invoice cannot be billed again. | Write a new one or copy this one.").Then("copyDocument")
	}
	l, err := store.All[Document](ctx, b.DB, documentCols+`WHERE kind='invoice' AND quote=? AND state<>'cancelled' ORDER BY id`, q.ID)
	if err != nil {
		return 0, err
	}
	part, before := in.Share > 0 || in.Sum > 0, amount.Cents(0)
	for _, d := range l {
		switch {
		case d.Step == sales.Part:
			before += d.Doc.Totals().Net
		case d.State == draft && !part:
			return d.ID, nil // it is waiting already
		case d.State == draft:
			return 0, draftWaits()
		default:
			return 0, fault.New(409, "all-billed", "Dieses Angebot ist schon abgerechnet. | Dafür gibt es die Rechnung "+d.Number+". | Soll etwas dazukommen, schreib eine neue Rechnung.", "This quote is billed already. | Invoice "+d.Number+" covers it. | If something is to be added, write a new invoice.").Then("createDocument")
		}
	}
	var id int64
	err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		if part {
			id, err = b.partOf(ctx, q, in, before)
		} else {
			id, err = b.copy(ctx, q, sales.Invoice)
		}
		return err
	})
	return id, err
}

// partOf writes the draft that asks for a part of a quote, shared over its taxes as the whole is.
func (b *Books) partOf(ctx context.Context, q Document, in billQuoteIn, before amount.Cents) (int64, error) {
	if err := b.taken(ctx, &q); err != nil {
		return 0, err
	}
	if err := b.agreedTo(ctx, q); err != nil {
		return 0, err
	}
	q, _, _, err := b.whole(ctx, q)
	if err != nil {
		return 0, err
	}
	t := q.Doc.Totals()
	sum := in.Sum
	if in.Share > 0 {
		sum = t.Net.Percent(in.Share)
	}
	if left := t.Net - before; sum > left || sum <= 0 {
		return 0, tooMuchAsked(left)
	}
	lang := q.Doc.Lang
	name := q.Doc.Title
	if name == "" {
		name = text("Angebot ", "Quote ").In(lang) + q.Number
	}
	note := ""
	if q.Number != "" {
		note = text(fmt.Sprintf("Laut unserem Angebot %s vom %s", q.Number, q.Doc.Date.Text("de")), fmt.Sprintf("According to our quote %s of %s", q.Number, q.Doc.Date.Text("en"))).In(lang)
	}
	d := Draft{Kind: sales.Invoice, Step: sales.Part, Partner: q.Partner, Project: q.Project, Title: q.Doc.Title, Lang: lang, Contact: q.Doc.Buyer.Contact, Order: q.Doc.Order}
	d.Lines = partLines(name, note, lang, in.Share, sum, t)
	return b.create(ctx, d, store.Set{"quote": q.ID})
}

// partLines is what a part invoice asks for, one line for each tax.
func partLines(name, note, lang string, share amount.Rate, sum amount.Cents, all sales.Totals) []sales.Line {
	what := text("Abschlag", "Progress payment").In(lang)
	if share > 0 {
		what += " " + amount.Group(share.Decimal(), lang) + " %"
	}
	out := []sales.Line{}
	for _, g := range all.Part(sum) {
		out = append(out, sales.Line{Title: what + ": " + name, Text: note, Qty: amount.One, Unit: "flat", Price: g.Net, Vat: g.Vat})
	}
	return out
}

func tooMuchAsked(left amount.Cents) error {
	if left <= 0 {
		return fault.New(409, "all-billed", "Davon ist schon alles abgerechnet. | Mehr als vereinbart war, lässt sich nicht als Abschlag verlangen. | Schreib jetzt die Schlussrechnung.", "All of it is billed already. | More than was agreed cannot be asked for in advance. | Write the final invoice now.")
	}
	return fault.New(409, "too-much-asked", "So viel ist nicht mehr übrig. | Ohne Steuer sind noch "+left.Text("de", "EUR")+" nicht abgerechnet. | Nimm höchstens so viel, oder schreib gleich die Schlussrechnung.", "There is not that much left. | Without tax, "+left.Text("en", "EUR")+" is not billed yet. | Take at most that, or write the final invoice right away.")
}

// agreedTo notes that a quote was accepted once it is billed.
func (b *Books) agreedTo(ctx context.Context, q Document) error {
	if q.State != sent {
		return nil
	}
	if err := b.DB.Update(ctx, "document", q.ID, store.Set{"state": accepted}); err != nil {
		return err
	}
	return b.drop(ctx, ref("document", q.ID))
}

// uncounted refuses to take a payment away that another invoice names already.
func (b *Books) uncounted(ctx context.Context, p Payment) error {
	d, err := b.document(ctx, p.Document)
	if err != nil {
		return err
	}
	switch {
	case d.Merged != 0:
		f, err := b.document(ctx, d.Merged)
		if err != nil {
			return err
		}
		return fault.New(409, "counted-already", "Diese Zahlung steht schon auf der Schlussrechnung "+f.Number+". | Ohne sie würde die Schlussrechnung nicht mehr stimmen. | Storniere zuerst die Schlussrechnung und schreib sie danach neu.", "The final invoice "+f.Number+" already counts this payment. | Without it the final invoice would be wrong. | Cancel the final invoice first and write it again afterwards.").Then("cancelInvoice")
	case !p.Carried || d.State == cancelled:
		return nil
	case d.State == draft:
		return fault.New(409, "counted-already", "Diese Zahlung gehört zu einem Entwurf, der eine stornierte Rechnung ersetzt. | Dort ist sie schon abgezogen. | Lösch zuerst den Entwurf.", "This payment belongs to a draft that replaces a cancelled invoice. | It is taken off there already. | Delete the draft first.").Then("deleteDraft")
	}
	return fault.New(409, "counted-already", "Diese Zahlung steht schon auf der Rechnung "+d.Number+". | Ohne sie würde die Rechnung nicht mehr stimmen. | Storniere zuerst die Rechnung und schreib sie danach neu.", "Invoice "+d.Number+" already counts this payment. | Without it the invoice would be wrong. | Cancel the invoice first and write it again afterwards.").Then("cancelInvoice")
}

// split shares a payment on a part over its taxes. What comes in bit by bit adds up to the cent to what
// the whole of it means.
func (b *Books) split(ctx context.Context, d Document, p Payment) ([]sales.Group, error) {
	earlier, err := store.One[amount.Cents](ctx, b.DB, `SELECT coalesce(sum(sum),0) FROM payment WHERE document=? AND id<?`, d.ID, p.ID)
	if err != nil {
		return nil, err
	}
	return receivedOf(d.Doc, earlier, p.Sum), nil
}

// receivedOf is what a payment means for the taxes of a document, after what came earlier.
func receivedOf(d sales.Doc, earlier, sum amount.Cents) []sales.Group {
	sign := amount.Cents(1)
	if _, gross := d.Totals().Own(); gross < 0 {
		sign = -1 // money that goes back
	}
	out := d.Received(sign * (earlier + sum))
	if earlier == 0 {
		return out
	}
	out = slices.Clone(out)
	for _, g := range d.Received(sign * earlier) {
		i := slices.IndexFunc(out, func(x sales.Group) bool { return x.Vat == g.Vat })
		out[i].Net -= g.Net
		out[i].Tax -= g.Tax
	}
	return out
}
