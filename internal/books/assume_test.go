package books

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-kit/who"
)

// "Write the café an invoice for 480 euros and send it": an agent asked for the day, for what it was and for
// the tax before it did anything. Now what nobody said is assumed, and one yes sends it.
func TestOneSentenceIsAnInvoice(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	me := o.ctx
	ai := who.As(o.ctx, who.Chat)
	write := func(in string) DocumentView {
		t.Helper()
		o.ctx = ai
		defer func() { o.ctx = me }()
		return do[DocumentView](o, "createDocument", in)
	}
	d := write(`{"customer":` + cafe + `,"sum":480}`)
	if len(d.Gaps) > 0 || d.Net != 48000 || d.Gross != 57120 || d.Doc.From != o.Today() || d.Doc.Lines[0].Title != "Leistung nach Absprache" || !slices.Equal(d.Assumed, []string{"when", "vague", "net"}) {
		t.Fatalf("%+v %v", d.Doc, d.Assumed)
	}
	s, err := o.readSend(me, sendIn{ID: d.ID}, "de")
	for _, want := range []string{"Das hat niemand gesagt, ich habe es angenommen: Geleistet am 02.03.2026.", "„Leistung nach Absprache“", "480,00 € ohne Umsatzsteuer, 571,20 € mit ihr."} {
		if err != nil || !strings.Contains(noNBSP(s), want) {
			t.Errorf("%v: %q is missing in %s", err, want, noNBSP(s))
		}
	}
	// What somebody says about it is assumed no more, and the rest stays.
	d = do[DocumentView](o, "updateDocument", `{"id":`+num(d.ID)+`,"change":{"sum":480,"sumIs":"gross"}}`)
	if d.Net != 40336 || d.Gross != 48000 || !slices.Equal(d.Assumed, []string{"when", "vague"}) {
		t.Fatal(d.Net, d.Gross, d.Assumed)
	}
	d = do[DocumentView](o, "updateDocument", `{"id":`+num(d.ID)+`,"change":{"from":"2026-02-27"}}`)
	d.Doc.Lines[0].Title = "Theke geölt"
	lines, _ := json.Marshal(d.Doc.Lines)
	d = do[DocumentView](o, "updateDocument", `{"id":`+num(d.ID)+`,"change":{"lines":`+string(lines)+`}}`)
	if len(d.Assumed) > 0 || d.Gross != 48000 {
		t.Fatal(d.Assumed, d.Gross)
	}
	do[DocumentView](o, "sendDocument", `{"id":`+num(d.ID)+`}`)

	// The next time it is likely the same again; a project that runs says it better, and one they name is no guess.
	if d = write(`{"customer":` + cafe + `,"sum":100,"sumIs":"net","from":"2026-03-01"}`); d.Doc.Lines[0].Title != "Theke geölt" || !slices.Equal(d.Assumed, []string{"what"}) {
		t.Fatal(d.Doc.Lines, d.Assumed)
	}
	p := do[ProjectView](o, "saveProject", `{"change":{"name":"Regale","customer":`+cafe+`}}`).Project
	if d = write(`{"customer":` + cafe + `,"sum":100}`); d.Doc.Lines[0].Title != "Regale" || !slices.Equal(d.Assumed, []string{"when", "what", "net"}) {
		t.Fatal(d.Doc.Lines, d.Assumed)
	}
	if d = write(`{"project":` + num(p.ID) + `,"sum":100,"sumIs":"net"}`); d.Doc.Lines[0].Title != "Regale" || !slices.Equal(d.Assumed, []string{"when"}) {
		t.Fatal(d.Doc.Lines, d.Assumed)
	}
	do[DocumentView](o, "sendDocument", `{"id":`+num(d.ID)+`}`)
	if d = o.paper(d.ID); len(d.Assumed) > 0 {
		t.Fatal("an invoice that is out still says what was assumed", d.Assumed)
	}

	// A person is told prices with the tax in them.
	jo := do[struct{ Partner Partner }](o, "savePartner", `{"change":{"party":{"name":"Jo Brandt","street":"Weg 1","zip":"50667","city":"Köln","email":"jo@brandt.example"},"private":true}}`).Partner
	if d = write(`{"partner":` + num(jo.ID) + `,"lines":[{"title":"Stuhl geleimt"}],"sum":59.5}`); d.Gross != 5950 || d.Net != 5000 || !slices.Equal(d.Assumed, []string{"when", "gross"}) {
		t.Fatal(d.Net, d.Gross, d.Assumed)
	}
	// A quote has no day of the work, and one sum does not spread over two lines.
	if d = write(`{"kind":"quote","customer":` + cafe + `,"title":"Tresen","sum":900}`); d.Doc.Lines[0].Title != "Tresen" || !slices.Equal(d.Assumed, []string{"net"}) {
		t.Fatal(d.Doc.Lines, d.Assumed)
	}
	o.refused("createDocument", `{"customer":`+cafe+`,"sum":100,"lines":[{"title":"A"},{"title":"B"}]}`, "input")

	// Who writes it on the page sees what is empty and is not overruled.
	if d = do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"lines":[{"title":"Tisch","qty":1,"unit":"piece","price":10}]}`); len(d.Assumed) > 0 || len(d.Gaps) != 1 {
		t.Fatal(d.Assumed, d.Gaps)
	}
	// Without tax there is nothing to ask about it.
	o = newOffice(t)
	me, ai = o.ctx, who.As(o.ctx, who.Chat)
	do[CompanyView](o, "updateCompany", `{"change":{"tax":{"small":true}}}`)
	if d = write(`{"customer":` + weber + `,"sum":480}`); d.Gross != 48000 || !slices.Equal(d.Assumed, []string{"when", "vague"}) {
		t.Fatal(d.Gross, d.Assumed)
	}
}

// Tax comes out of a sum so that the paper shows that sum again, or a cent less where none fits.
func TestWithout(t *testing.T) {
	t.Parallel()
	for sum := amount.Cents(1); sum < 200000; sum += 7 {
		for _, r := range []amount.Rate{0, 700, 1900} {
			if g := with(without(sum, r), r); g > sum || g < sum-1 {
				t.Fatalf("%d at %d becomes %d", sum, r, g)
			}
		}
	}
}
