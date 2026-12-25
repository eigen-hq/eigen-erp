package books

import (
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/app"
)

// A person's own calendar has what is due here: one line for each day and kind, and nothing that is done.
func TestTheirOwnCalendar(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	days := func() (out []string) {
		t.Helper()
		l, err := o.Calendar(o.ctx)
		if err != nil {
			t.Fatal(err)
		}
		for i, e := range l {
			out = append(out, noNBSP(e.Start+" "+e.Title))
			if e.Ref == "" || e.Busy || slices.ContainsFunc(l[:i], func(x app.Entry) bool { return x.UID == e.UID }) {
				t.Errorf("%+v", e)
			}
		}
		slices.Sort(out)
		return out
	}
	want := func(want ...string) {
		t.Helper()
		if got := days(); !slices.Equal(got, want) {
			t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	want()
	one := o.owe("R-1", known)
	o.owe("R-2", known)
	d := o.invoice(cafe)
	o.quote(`[{"title":"Theke","qty":1,"price":1000}]`)
	quote, vat := "2026-04-01 Letzter Tag: Angebot A-2026-001 an Café Lindgren", "2026-04-10 Umsatzsteuer melden und zahlen: März 2026"
	want("2026-03-04 2 Rechnungen bezahlen: 2.380,00 €", "2026-03-16 Café Lindgren soll zahlen: 1.190,00 €", quote) // the tax advisor reports the VAT
	do[CompanyView](o, "updateCompany", `{"change":{"advisor":{"email":""}}}`)
	want("2026-03-04 2 Rechnungen bezahlen: 2.380,00 €", "2026-03-16 Café Lindgren soll zahlen: 1.190,00 €", quote, vat)
	// The bank has it, and a customer asked for more time.
	b := do[Batch](o, "preparePayments", `{"refs":["`+ref("expense", one.ID)+`"]}`)
	do[Batch](o, "sentPayments", `{"batch":`+num(b.Batch)+`}`)
	do[DocumentView](o, "waitWithReminder", `{"id":`+num(d.ID)+`,"until":"2026-03-30"}`)
	want("2026-03-04 Stahlbau Probe bezahlen: 1.190,00 €", "2026-03-30 Café Lindgren soll zahlen: 1.190,00 €", quote, vat)
	// The quote ran out, the month is over, and somebody reported it.
	o.day(2026, 4, 2)
	want("2026-03-04 Stahlbau Probe bezahlen: 1.190,00 €", "2026-03-30 Café Lindgren soll zahlen: 1.190,00 €", vat, "2026-05-11 Umsatzsteuer melden und zahlen: April 2026")
	do[VatView](o, "fileVat", `{"period":"2026-03"}`)
	want("2026-03-04 Stahlbau Probe bezahlen: 1.190,00 €", "2026-03-30 Café Lindgren soll zahlen: 1.190,00 €", "2026-05-11 Umsatzsteuer melden und zahlen: April 2026")
}
