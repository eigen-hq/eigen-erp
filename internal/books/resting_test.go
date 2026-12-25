package books

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/store"
)

// A draft nobody touched for days is laid on the stack, once; one that is not complete says what is missing.
func TestForgottenDrafts(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.day(2026, time.September, 1)
	draft := func(customer string) Document {
		return do[DocumentView](o, "createDocument", `{"customer":`+customer+`,"from":"2026-08-31","lines":[{"title":"Tisch","qty":1,"unit":"piece","price":1000}]}`).Document
	}
	log := func() { // the log goes by the real clock
		o.t.Helper()
		if err := o.DB.Do(o.ctx, func(ctx context.Context, tx *store.Tx) error {
			for _, s := range []string{`UPDATE kit_now SET forget=1`, `UPDATE kit_act SET at='` + o.stamp() + `' WHERE at>'2026-12-01'`, `UPDATE kit_now SET forget=0`} {
				if _, err := tx.ExecContext(ctx, s); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	whole, half := draft(cafe), draft(`{"name":"Bar Süd","street":"Weg 1","zip":"10115","city":"Berlin"}`)
	log()
	finish := func() (out []string) {
		o.t.Helper()
		for key, w := range o.waiting() {
			if strings.HasPrefix(key, "document/") {
				out = append(out, key+" "+w.Title+" "+w.Description)
			}
		}
		return out
	}
	offered := func(day int) (n int) {
		o.t.Helper()
		o.day(2026, time.September, day)
		o.job(o.wakeDrafts)
		for _, c := range o.cards() {
			if c.Op == "sendDocument" {
				n++
			}
		}
		return n
	}
	if n, w := offered(3), finish(); n != 0 || len(w) != 0 {
		t.Fatalf("two days are too soon: %d, %v", n, w)
	}
	if n := offered(4); n != 1 {
		t.Fatalf("%d cards, %v", n, finish())
	}
	c := o.card("document")
	if c.Ref != "document/"+num(whole.ID) || !strings.Contains(c.Why, "seit dem 1. September") {
		t.Fatalf("%+v", c)
	}
	if w := finish(); len(w) != 1 || !strings.HasPrefix(w[0], "document/"+num(half.ID)+" ") || !strings.Contains(w[0], "Mailadresse") || !strings.Contains(w[0], "Bar Süd über 1.190,00") {
		t.Fatalf("%v", w)
	}

	// Whoever works on it is not asked, and a no counts for good.
	do[DocumentView](o, "updateDocument", `{"id":`+num(half.ID)+`,"change":{"title":"Tisch für die Bar"}}`)
	log()
	if w := finish(); len(w) != 0 {
		t.Fatalf("just touched: %v", w)
	}
	do[any](o, "declineProposal", `{"id":`+num(c.ID)+`}`)
	if n, w := offered(8), finish(); n != 0 || len(w) != 1 {
		t.Fatalf("%d cards, %v", n, w)
	}
	o.day(2026, time.October, 20)
	if w := finish(); len(w) != 0 {
		t.Fatalf("what rests for weeks was left on purpose: %v", w)
	}
}
