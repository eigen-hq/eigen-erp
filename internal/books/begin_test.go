package books

import (
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/who"
)

// "Twelve hours for Weber, at the rate of last time": who wrote it by hand left the draft, looked the rate up on
// the old invoice and came back. Now the form begins with it, and how many is what is left to type.
func TestAnInvoiceBeginsLikeTheLast(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	const weber = `{"name":"Weber Immobilien GmbH","street":"Lindenallee 12","zip":"50668","city":"Köln","email":"buero@weber.example"}`
	draft := func(in string) DocumentView { t.Helper(); return do[DocumentView](o, "createDocument", in) }
	change := func(d DocumentView, in string) DocumentView {
		t.Helper()
		return do[DocumentView](o, "updateDocument", `{"id":`+num(d.ID)+`,"change":`+in+`}`)
	}
	send := func(d DocumentView) DocumentView {
		t.Helper()
		return do[DocumentView](o, "issueDocument", `{"id":`+num(d.ID)+`}`)
	}
	old := send(draft(`{"customer":` + weber + `,"from":"2026-02-10","lines":[{"title":"Maurerarbeiten","text":"Hof, 10. Februar","qty":6,"unit":"hour","price":78}]}`))

	// Nobody is on it yet: the day is there, and nothing else is claimed.
	d := draft(`{"kind":"invoice","lines":[]}`)
	if len(d.Doc.Lines) != 0 || d.Doc.From != o.Today() || d.Like != nil {
		t.Fatalf("%+v", d)
	}
	d = change(d, `{"partner":`+num(old.Partner)+`}`)
	l := d.Doc.Lines
	if len(l) != 1 || l[0].Title != "Maurerarbeiten" || l[0].Price != 7800 || l[0].Unit != "hour" || l[0].Qty != 0 || l[0].Text != "" || d.Like == nil || d.Like.ID != old.ID {
		t.Fatalf("%+v %+v", l, d.Like)
	}
	if len(d.Gaps) != 1 || d.Gaps[0].Name != "line-qty" { // how many is never made up
		t.Fatalf("%+v", d.Gaps)
	}
	d = change(d, `{"lines":[{"title":"Maurerarbeiten","qty":12,"unit":"hour","price":78}]}`)
	if d.Net != 93600 || len(d.Gaps) != 0 || d.Like == nil {
		t.Fatalf("%v %+v %+v", d.Net, d.Gaps, d.Like)
	}
	// The wrong customer: what was the other one's goes, with their price.
	if x := change(d, `{"partner":0,"customer":`+cafe+`}`); len(x.Doc.Lines) != 0 || x.Like != nil || slices.Contains(x.Assumed, "last") {
		t.Fatalf("%+v %+v", x.Doc.Lines, x.Assumed)
	}
	// Their own words are theirs, whoever it goes to.
	own := change(draft(`{"partner":`+num(old.Partner)+`,"lines":[]}`), `{"lines":[{"title":"Aufmaß","qty":2,"unit":"hour","price":60}]}`)
	if own.Like != nil || slices.Contains(own.Assumed, "last") {
		t.Fatalf("%+v", own.Assumed)
	}
	if x := change(own, `{"partner":0,"customer":`+cafe+`}`); len(x.Doc.Lines) != 1 || x.Doc.Lines[0].Title != "Aufmaß" {
		t.Fatalf("%+v", x.Doc.Lines)
	}
	// A quote begins empty, and so does an invoice after one about several things.
	if q := draft(`{"kind":"quote","partner":` + num(old.Partner) + `,"lines":[]}`); len(q.Doc.Lines) != 0 || !q.Doc.From.IsZero() {
		t.Fatalf("%+v", q.Doc)
	}
	// An agent that was told only how many gets the rest from there, and the yes says so.
	me := o.ctx
	o.ctx = who.As(o.ctx, who.Chat)
	a := draft(`{"customer":{"name":"Weber Immobilien GmbH"},"lines":[{"title":"","qty":12,"unit":"Std."}]}`)
	if a.Net != 93600 || a.Doc.Lines[0].Title != "Maurerarbeiten" || !slices.Contains(a.Assumed, "last") || !strings.Contains(a.assumes("de"), "Maurerarbeiten zu 78,00") {
		t.Fatalf("%+v %q", a.Doc.Lines, a.assumes("de"))
	}
	if x := draft(`{"customer":{"name":"Weber Immobilien GmbH"},"lines":[{"title":"","qty":3,"unit":"piece"}]}`); x.Doc.Lines[0].Title != "" || x.Doc.Lines[0].Price != 0 { // it was never by the piece
		t.Fatalf("%+v", x.Doc.Lines)
	}
	o.ctx = me
	// The company took more since: the list says what it costs today.
	do[any](o, "savePrices", `{"prices":[{"title":"Maurerarbeiten","unit":"hour","price":82}]}`)
	if x := draft(`{"partner":` + num(old.Partner) + `,"lines":[]}`); x.Doc.Lines[0].Price != 8200 {
		t.Fatalf("%+v", x.Doc.Lines)
	}
	send(draft(`{"partner":` + num(old.Partner) + `,"from":"2026-02-11","lines":[{"title":"Material","qty":1,"price":300},{"title":"Anfahrt","qty":1,"price":40}]}`))
	if x := draft(`{"partner":` + num(old.Partner) + `,"lines":[]}`); len(x.Doc.Lines) != 0 {
		t.Fatalf("%+v", x.Doc.Lines)
	}
}

// What stood on the last invoice was right for then and for them: the tax is today's, and a price goes with its
// customer when the draft turns out to be for somebody else.
func TestWhatBeganStaysRight(t *testing.T) {
	t.Parallel()
	const weber = `{"name":"Weber Immobilien GmbH","street":"Lindenallee 12","zip":"50668","city":"Köln","email":"buero@weber.example"}`
	for change, want := range map[[2]string]vat.Key{
		{"updateCompany", `{"change":{"tax":{"small":true,"from":"2026-03-01"}}}`}:                                                         vat.SmallTrade,
		{"savePartner", `{"id":1,"change":{"party":{"street":"Ring 1","zip":"1010","city":"Wien","country":"AT","vatId":"ATU12345675"}}}`}: vat.EUService,
	} {
		o := newOffice(t)
		old := do[DocumentView](o, "createDocument", `{"customer":`+weber+`,"from":"2026-02-10","lines":[{"title":"Beratung","qty":6,"unit":"hour","price":78,"vat":"7","discount":10}]}`)
		do[DocumentView](o, "issueDocument", `{"id":`+num(old.ID)+`}`)
		x := do[DocumentView](o, "createDocument", `{"partner":`+num(old.Partner)+`,"lines":[]}`)
		if l := x.Doc.Lines[0]; l.Vat != "7" || l.Discount != 1000 { // a tax of its own, and what they agreed on
			t.Errorf("%+v", l)
		}
		do[any](o, change[0], change[1])
		if x = do[DocumentView](o, "createDocument", `{"partner":`+num(old.Partner)+`,"lines":[]}`); x.Doc.Lines[0].Vat != want {
			t.Errorf("%s: %+v", change[0], x.Doc.Lines)
		}

		// A second line, and then it is for the café.
		x = do[DocumentView](o, "updateDocument", `{"id":`+num(x.ID)+`,"change":{"lines":[{"title":"Beratung","qty":2,"unit":"hour","price":78,"discount":10},{"title":"Anfahrt","qty":1,"price":40}]}}`)
		x = do[DocumentView](o, "updateDocument", `{"id":`+num(x.ID)+`,"change":{"partner":0,"customer":`+cafe+`}}`)
		if len(x.Doc.Lines) != 1 || x.Doc.Lines[0].Title != "Anfahrt" || slices.Contains(x.Assumed, "last") {
			t.Errorf("the café gets Weber's price: %+v %v", x.Doc.Lines, x.Assumed)
		}
	}
}
