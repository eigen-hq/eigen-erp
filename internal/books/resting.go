package books

import (
	"cmp"
	"context"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// A draft nobody touches is a forgotten one: the work is done, and nobody asks for the money. After a few
// days it lies on the stack, ready to go out, and one that is not complete says what is missing. What rests
// for longer was left on purpose.
const restsAfter, restsUntil, restsAtOnce = 3, 30, 3

type resting struct {
	Document
	since   sales.Day
	missing words.T // empty: it can go out
}

// resting are the drafts nobody has touched for days and nobody was asked about, the newest first.
func (b *Books) resting(ctx context.Context) ([]resting, error) {
	const touched = `(SELECT max(a.at) FROM kit_change c JOIN kit_act a ON a.id=c.act WHERE c.tbl='document' AND c.rid=document.id)`
	l, err := store.All[struct {
		ID int64  `json:"id"`
		At string `json:"at"`
	}](ctx, b.DB, `SELECT id, coalesce(`+touched+`, at) AS at FROM document WHERE state='draft'
		AND NOT EXISTS (SELECT 1 FROM proposal p WHERE p.ref='document/'||document.id AND p.state IN ('open','later','timed','failed','no')) ORDER BY 2 DESC`)
	if err != nil {
		return nil, err
	}
	var out []resting
	for _, x := range l {
		since := b.dayOf(x.At)
		if n := since.Until(b.Today()); n < restsAfter || n > restsUntil {
			continue
		}
		d, err := b.document(ctx, x.ID)
		if err != nil {
			return nil, err
		}
		d, c, p, err := b.whole(ctx, d)
		if err != nil {
			return nil, err
		}
		r := resting{Document: d, since: since}
		to := b.letter(c, p, d).To
		d.Doc.Buyer.Email = cmp.Or(d.Doc.Buyer.Email, to)
		var de, en []string
		for _, g := range b.gaps(c, p, d) {
			w := gapWords(g)
			de, en = append(de, w.De), append(en, w.En)
		}
		if len(de) == 0 && to == "" {
			de, en = []string{"Ich weiß noch nicht, an welche Mailadresse."}, []string{"I do not know which mail address yet."}
		}
		r.missing = text(strings.Join(de, " "), strings.Join(en, " "))
		if out = append(out, r); len(out) == restsAtOnce {
			break
		}
	}
	return out, nil
}

// wakeDrafts lays the ones that can go out on the stack.
func (b *Books) wakeDrafts(ctx context.Context) error {
	if b.canMail() != nil {
		return nil // whoever hands papers over in person knows about them
	}
	l, err := b.resting(ctx)
	if err != nil {
		return err
	}
	for _, r := range l {
		if r.missing.De != "" {
			continue
		}
		why := text("Der Entwurf liegt seit dem "+r.since.Long("de")+" hier. Erst wenn die Rechnung beim Kunden ist, kommt das Geld.", "The draft has been here since "+r.since.Text("en")+". The money comes once the customer has the invoice.")
		if r.Kind == sales.Quote {
			why = text("Der Entwurf liegt seit dem "+r.since.Long("de")+" hier. Vielleicht wartet der Kunde darauf.", "The draft has been here since "+r.since.Text("en")+". The customer may be waiting for it.")
		}
		if err := b.offer(ctx, r.ID, why, 25); err != nil {
			return err
		}
	}
	return nil
}

// draftsToFinish are those where only a person knows what is missing.
func (b *Books) draftsToFinish(ctx context.Context) ([]app.Waiting, error) {
	l, err := b.resting(ctx)
	if err != nil {
		return nil, err
	}
	lang := b.lang(ctx)
	var out []app.Waiting
	for _, r := range l {
		if r.missing.De == "" {
			continue
		}
		what := b.offered(r.Document)
		out = append(out, app.Waiting{Ref: ref("document", r.ID), At: since(r.since.String()), Title: text(what.De+" fertig machen", "Finish: "+what.En).In(lang),
			Why: text("Der Entwurf liegt seit dem "+r.since.Long("de")+" hier. "+r.missing.De, "The draft has been here since "+r.since.Text("en")+". "+r.missing.En).In(lang)})
	}
	return out, nil
}
