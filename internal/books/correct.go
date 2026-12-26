package books

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
)

// An invoice that went out turns out to be wrong: ten hours on it, and it were eight. The law wants two
// papers for that, a cancellation and a new invoice. The person wants one thing, the right number with the
// customer. So "correct it" opens the invoice as a draft, nothing happens while they write, and with the one
// yes that sends it the old one is cancelled and the customer gets both papers in one mail.

// Takes is the invoice a paper takes the place of, as long as that is not over: the cancellation is still to
// be written, or still to go out.
type Takes struct {
	ID     int64  `json:"id"`
	Number string `json:"number"`
	Along  bool   `json:"along,omitempty" jsonschema:"the cancellation goes to the customer in the same mail"`
	// What it said, so whoever corrects it sees what is different now.
	Gross amount.Cents `json:"gross"`
	To    string       `json:"to,omitempty" jsonschema:"who got it"`
	Same  bool         `json:"same,omitempty" jsonschema:"the draft still says what the old one said: nothing was corrected yet"`
}

// ours is an invoice that still holds.
const ours = `('open','paid','lost')`

// correcting is true for a draft that corrects an invoice that still holds.
const correcting = `(state='draft' AND replaces IS NOT NULL AND (SELECT o.state FROM document o WHERE o.id=document.replaces) IN ` + ours + `)`

func (b *Books) correctOps() {
	op.Add(b.R, op.Op{Name: "correctInvoice", Kind: op.Write, Title: text("Rechnung berichtigt", "Began to correct an invoice"), Does: text("Rechnung berichtigen", "Correct an invoice"),
		About: "For an invoice that went out and is wrong: wrong hours, a wrong price, a wrong address. Writes a draft with the same content that takes its place. Change it with updateDocument, then sendDocument: that cancels the old invoice and mails the customer the cancellation and the right invoice together, with one yes. Until then the old one holds and nobody hears of it; deleteDraft calls it off. To take an invoice back without a new one use cancelInvoice."},
		func(ctx context.Context, in paperID) (DocumentView, error) {
			id, err := b.correct(ctx, in.ID)
			if err != nil {
				return DocumentView{}, err
			}
			return b.view(ctx, id)
		})
}

// correct is the draft that takes the place of an invoice: the one that is there already, or a new one.
func (b *Books) correct(ctx context.Context, id int64) (int64, error) {
	b.once.Lock()
	defer b.once.Unlock()
	d, err := b.document(ctx, id)
	switch {
	case err != nil:
		return 0, err
	case d.State == draft:
		return d.ID, nil // it can simply be changed
	}
	if d, err = b.canCancel(ctx, id); err != nil {
		return 0, err
	}
	if d.Step == sales.Final { // what was paid on its parts is free again only once it is cancelled
		return 0, fault.New(409, "cancel-first", "Eine Schlussrechnung lässt sich nur in zwei Schritten berichtigen. | Sie zieht ab, was auf die Abschläge bezahlt wurde. Das geht erst neu, wenn sie storniert ist. | Storniere sie und leg dabei gleich eine neue an.", "A final invoice can only be corrected in two steps. | It takes off what was paid on the progress invoices. That can only be done anew once it is cancelled. | Cancel it and start a new one with that.").Then("cancelInvoice")
	}
	if have, err := b.correction(ctx, d.ID); err != nil || have != 0 {
		return have, err
	}
	store.Note(ctx, ref("document", d.ID), b.noted(d))
	return b.again(ctx, d, false)
}

// correction is the draft that corrects an invoice, if somebody began one.
func (b *Books) correction(ctx context.Context, id int64) (int64, error) {
	return store.One[int64](ctx, b.DB, `SELECT coalesce(max(id),0) FROM document WHERE replaces=? AND state='draft'`, id)
}

// corrects is the invoice a draft corrects, while that one still holds: its money, its hours and its bills
// stay with it until the draft goes out.
func (b *Books) corrects(ctx context.Context, d Document) (old Document, still bool, err error) {
	if d.Replaces == 0 || d.State != draft {
		return old, false, nil
	}
	old, err = b.document(ctx, d.Replaces)
	return old, err == nil && old.State != cancelled, err
}

// holder is the paper that booked hours and passed on bills of a draft stand with for now.
func (b *Books) holder(ctx context.Context, d Document) (int64, error) {
	old, still, err := b.corrects(ctx, d)
	if err != nil || !still {
		return d.ID, err
	}
	return old.ID, nil
}

// takes says which invoice a paper takes the place of when it goes out.
func (b *Books) takes(ctx context.Context, d Document) (*Takes, error) {
	if d.Replaces == 0 || d.SentAt != "" {
		return nil, nil
	}
	old, err := b.document(ctx, d.Replaces)
	if err != nil {
		return nil, err
	}
	t := &Takes{ID: old.ID, Number: old.Number, Along: old.Partner == d.Partner, Gross: old.Gross, To: old.SentTo, Same: b.same(old, d)}
	if old.State != cancelled {
		return t, nil
	}
	if x, err := b.unsentCancellation(ctx, d); err != nil || x.ID == 0 || !t.Along {
		return nil, err
	}
	return t, nil
}

// same is true while a draft says what the invoice said that it is to correct. Its number and its days are its
// own; the time to pay counts only when somebody changed it.
func (b *Books) same(old, d Document) bool {
	if d.Doc.Date != b.Today() || d.Doc.Date.Until(d.Doc.Due) != old.Doc.Date.Until(old.Doc.Due) {
		return false
	}
	says := func(x sales.Doc) string {
		x.Number, x.Date, x.Due, x.Refers, x.RefersDate, x.Paid = "", sales.Day{}, sales.Day{}, "", sales.Day{}, 0
		x.With = slices.DeleteFunc(slices.Clone(x.With), func(e sales.Enclosure) bool { return e.Made })
		if len(x.With) == 0 {
			x.With = nil
		}
		j, _ := json.Marshal(x)
		return string(j)
	}
	return says(old.Doc) == says(d.Doc)
}

// unsentCancellation is the one of the invoice a paper replaces, while it has not gone out.
func (b *Books) unsentCancellation(ctx context.Context, d Document) (Document, error) {
	if d.Replaces == 0 {
		return Document{}, nil
	}
	l, err := store.All[Document](ctx, b.DB, documentCols+`WHERE kind='cancellation' AND refers=? AND sent_at='' LIMIT 1`, d.Replaces)
	if err != nil || len(l) == 0 {
		return Document{}, err
	}
	return l[0], nil
}

// mailCancellation tells the customer that an invoice no longer holds.
func (b *Books) mailCancellation(ctx context.Context, id int64, to string) error {
	x, err := b.document(ctx, id)
	if err != nil {
		return err
	}
	x, c, p, err := b.whole(ctx, x)
	if err != nil {
		return err
	}
	m := b.letter(c, p, x)
	m.To = to
	ctx = firm(ctx)
	if err := b.mail(ctx, Sent{Kind: mailPaper, Ref: ref("document", x.ID), Name: x.Doc.Buyer.Contact, About: b.noted(x)}, m, x.PDF, x.XML); err != nil {
		return unsent(b.nameIn(x, "de"), b.nameIn(x, "en"), m.To, err)
	}
	return b.DB.Update(ctx, "document", x.ID, store.Set{"sent_at": b.stamp(), "sent_to": to})
}

// takeBack cancels an invoice with a second paper. next is the draft that takes its place and keeps its hours,
// its bills and the money that came in; 0 where there is none. It runs in a transaction.
func (b *Books) takeBack(ctx context.Context, id int64, next func(ctx context.Context, d Document) (int64, error)) (cancellation, to int64, came amount.Cents, err error) {
	d, err := b.canCancel(ctx, id)
	if err != nil {
		return 0, 0, 0, err
	}
	c, err := b.company(ctx)
	if err != nil {
		return 0, 0, 0, err
	}
	p, err := b.partner(ctx, d.Partner)
	if err != nil {
		return 0, 0, 0, err
	}
	if came, err = b.came(ctx, d); err != nil {
		return 0, 0, 0, err
	}
	x := Document{Kind: sales.Cancellation, Step: d.Step, Partner: d.Partner, Project: d.Project, Refers: d.ID, Title: d.Title, Doc: sales.Cancel(d.Doc)}
	x.Doc.Date = b.Today()
	if err := b.write(ctx, c, p, &x); err != nil {
		return 0, 0, 0, err
	}
	net, gross := x.Doc.Totals().Own()
	st := paid
	if came != 0 {
		st = open // the money that came in goes back
	}
	if x.ID, err = b.DB.Insert(ctx, "document", store.Set{"kind": x.Kind, "step": x.Step, "number": x.Number, "state": st, "partner": null(d.Partner), "project": null(d.Project), "refers": d.ID, "title": d.Title,
		"day": x.Doc.Date.String(), "due": x.Doc.Date.Plus(7).String(), "net": net, "gross": gross, "paid": gross + came, "doc": x.Doc, "pdf": x.PDF, "xml": x.XML, "issued_at": b.stamp(), "at": b.stamp()}); err != nil {
		return 0, 0, 0, err
	}
	if err := b.lose(ctx, d, 0, b.Today()); err != nil { // the cancellation takes all of it back
		return 0, 0, 0, err
	}
	if err := b.DB.Update(ctx, "document", d.ID, store.Set{"state": cancelled}); err != nil {
		return 0, 0, 0, err
	}
	if d.Step == sales.Final {
		if err := b.part(ctx, d.ID); err != nil {
			return 0, 0, 0, err
		}
	}
	if err := b.unbilled(ctx, d.ID); err != nil {
		return 0, 0, 0, err
	}
	if to, err = next(ctx, d); err != nil {
		return 0, 0, 0, err
	}
	if to != 0 {
		n, err := b.document(ctx, to)
		if err != nil {
			return 0, 0, 0, err
		}
		if n.Partner == d.Partner { // what somebody else paid goes back to them
			if err := b.carry(ctx, d.ID, to, false); err != nil {
				return 0, 0, 0, err
			}
		}
	}
	// Hours and costs go with the corrected invoice, or can be billed again.
	for _, s := range []string{`UPDATE worked SET document=? WHERE document=?`, `UPDATE expense SET billed=? WHERE billed=?`} {
		if _, _, err := b.DB.Exec(ctx, s, null(to), d.ID); err != nil {
			return 0, 0, 0, err
		}
	}
	if err := b.drop(ctx, ref("document", d.ID)); err != nil {
		return 0, 0, 0, err
	}
	store.Note(ctx, ref("document", d.ID), b.noted(d))
	return x.ID, to, came, nil
}

// inItsPlace cancels the invoice a draft corrects, right before the draft goes out.
func (b *Books) inItsPlace(ctx context.Context, d Document) (Document, error) {
	old, still, err := b.corrects(ctx, d)
	if err != nil || !still {
		return d, err
	}
	if _, _, _, err := b.takeBack(ctx, old.ID, func(context.Context, Document) (int64, error) { return d.ID, nil }); err != nil {
		return d, err
	}
	if d, err = b.document(ctx, d.ID); err != nil {
		return d, err
	}
	return d, b.passOn(ctx, d, d.Doc.Lines) // a bill whose line is gone can be passed on again
}

// canTakePlace is what keeps a draft from going out because of the invoice it corrects.
func (b *Books) canTakePlace(ctx context.Context, d Document) error {
	old, still, err := b.corrects(ctx, d)
	if err == nil && still {
		_, err = b.canCancel(ctx, old.ID)
	}
	return err
}

// alsoGoes are the files of the cancellation that goes along with the invoice that takes its place.
func (b *Books) alsoGoes(ctx context.Context, d Document) (x Document, files []int64, elsewhere string, err error) {
	if d.SentAt != "" {
		return x, nil, "", nil
	}
	if x, err = b.unsentCancellation(ctx, d); err != nil || x.ID == 0 {
		return x, nil, "", err
	}
	if x.Partner == d.Partner {
		return x, []int64{x.PDF, x.XML}, "", nil
	}
	old, err := b.document(ctx, d.Replaces)
	return x, nil, old.SentTo, err
}
