package books

import (
	"context"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
)

// smallOffice is a business without VAT that was paid some money on a day.
func smallOffice(t *testing.T, day sales.Day, price string) (*office, Document) {
	o := newOffice(t)
	do[CompanyView](o, "updateCompany", `{"change":{"tax":{"small":true}}}`)
	o.now = day.Time.Add(9 * 3600e9)
	d := o.invoice(cafe, price)
	o.statement(day, d.Gross, bank.Entry{Day: day, Sum: d.Gross, Name: "Café Mokka", Text: d.Number})
	return o, d
}

// Who took in more than 25,000 euros in a year is no small business in the next one: the agent sees it
// coming, one yes settles the day, and nothing changes before it.
func TestASmallBusinessGrows(t *testing.T) {
	t.Parallel()
	o, _ := smallOffice(t, sales.On(2026, 10, 5), "24000")
	if v := do[SmallView](o, "getSmallBusiness", `{}`); v.Came != 2400000 || !strings.Contains(v.Says, "noch 1.000 €") {
		t.Fatalf("below the limit: %+v", v)
	}
	if o.job(o.watchSmall); len(o.cards()) != 0 {
		t.Fatalf("nothing to say yet: %+v", o.cards())
	}
	d := o.invoice(cafe, "3000")
	if v := do[SmallView](o, "getSmallBusiness", `{}`); v.Open != 300000 || !strings.Contains(v.Says, "Kommt alles Offene") {
		t.Fatalf("with what is open: %+v", v)
	}
	o.day(2026, 11, 2)
	o.statement(sales.On(2026, 11, 2), 2700000, bank.Entry{Day: sales.On(2026, 11, 2), Sum: d.Gross, Name: "Café Mokka", Text: d.Number})
	o.job(o.watchSmall)
	c := o.card("small")
	if !strings.Contains(string(c.Input), `"2027-01-01"`) {
		t.Fatalf("the card: %+v", c)
	}
	do[any](o, "acceptProposal", `{"id":`+num(c.ID)+`}`)
	if o.job(o.watchSmall); len(o.cards()) != 0 {
		t.Fatalf("settled is settled: %+v", o.cards())
	}

	usual := func(in string) vat.Key {
		o.t.Helper()
		return do[DocumentView](o, "createDocument", in).Doc.Lines[0].Vat
	}
	line := `"customer":{"name":"Café Mokka"},"lines":[{"title":"Wartung","price":100}]`
	for in, want := range map[string]vat.Key{
		`{"kind":"invoice","from":"2026-11-02",` + line + `}`:                   vat.SmallTrade,
		`{"kind":"invoice","from":"2027-01-04",` + line + `}`:                   vat.Full,
		`{"kind":"invoice","from":"2026-12-28","to":"2027-01-04",` + line + `}`: vat.Full,
		`{"kind":"quote",` + line + `}`:                                         vat.SmallTrade, // good until the second of December
		`{"kind":"quote","due":"2027-01-15",` + line + `}`:                      vat.Full,
		`{"kind":"quote","from":"2026-12-01","due":"2027-01-15",` + line + `}`:  vat.SmallTrade,
	} {
		if got := usual(in); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
	bill := `"supplier":{"name":"Papier Kern"},"gross":119,"category":"office","splits":[{"net":100,"vat":19,"tax":"19","category":"office"}]`
	do[ExpenseView](o, "createExpense", `{"date":"2026-12-10",`+bill+`}`)

	o.day(2027, 1, 12)
	if c := do[CompanyView](o, "getCompany", `{}`).Company; c.Tax.Small || c.Tax.Every != "quarter" {
		t.Fatalf("the new year: %+v", c.Tax)
	}
	do[ExpenseView](o, "createExpense", `{"date":"2027-01-10",`+bill+`}`)
	if v := do[VatView](o, "getVat", `{}`); v.State != "nothing" || v.Period != "2026-Q4" {
		t.Fatalf("the last stretch without VAT: %+v", v)
	}
	if v := do[VatView](o, "getVat", `{"period":"2027-Q1"}`); v.Due != -1900 {
		t.Fatalf("only what was bought since brings tax back: %+v", v)
	}
	// Work of December that is billed in January is still without VAT.
	if got := usual(`{"kind":"invoice","from":"2026-12-20",` + line + `}`); got != vat.SmallTrade {
		t.Fatalf("work of the old year: %q", got)
	}
	if y := do[Year](o, "getYear", `{"year":2026}`); y.Out != 11900 || y.Small == nil {
		t.Fatalf("2026 keeps its costs with their tax: %+v", y)
	}
	if y := do[Year](o, "getYear", `{"year":2027}`); y.Out != 10000 || y.Small != nil {
		t.Fatalf("2027 counts without: %+v", y)
	}
	// Going back takes a first day, and what was before stays.
	o.refused("updateCompany", `{"change":{"tax":{"small":true}}}`, "small-from-when")
	back := do[CompanyView](o, "updateCompany", `{"change":{"tax":{"small":true,"from":"2028-01-01"}}}`)
	if back.Company.Tax.Small || back.Soon == nil || *back.Soon != (TaxNext{From: "2028-01-01", Small: true, Every: "never"}) {
		t.Fatalf("small again from 2028: %+v %+v", back.Company.Tax, back.Soon)
	}
	if got := usual(`{"kind":"invoice","from":"2028-01-20",` + line + `}`); got != vat.SmallTrade {
		t.Fatalf("work of 2028: %q", got)
	}
	if v := do[VatView](o, "getVat", `{"period":"2027-Q1"}`); v.Due != -1900 {
		t.Fatalf("2027 stays with VAT: %+v", v)
	}
	if c := do[CompanyView](o, "updateCompany", `{"change":{"tax":{"small":false}}}`); c.Soon != nil || c.Company.Tax.Every != "quarter" {
		t.Fatalf("after all not: %+v %+v", c.Company.Tax, c.Soon)
	}
}

// With 100,000 euros in a year it ends at once, and what went out without VAT is written again.
func TestASmallBusinessGrowsFast(t *testing.T) {
	t.Parallel()
	o, _ := smallOffice(t, sales.On(2026, 6, 1), "90000")
	over := o.invoice(cafe, "15000")
	o.day(2026, 7, 1)
	o.statement(sales.On(2026, 7, 1), 10500000, bank.Entry{Day: sales.On(2026, 7, 1), Sum: over.Gross, Name: "Café Mokka", Text: over.Number})
	o.day(2026, 7, 3)
	after := o.invoice(cafe, "500")
	o.job(o.watchSmall)
	c := o.card("small")
	if !strings.Contains(c.Why, over.Number) || !strings.Contains(string(c.Input), `"2026-07-01"`) {
		t.Fatalf("the card: %+v", c)
	}
	do[any](o, "acceptProposal", `{"id":`+num(c.ID)+`}`)
	var refs []string
	for _, c := range o.cards() {
		refs = append(refs, c.Kind+" "+c.Ref)
	}
	if len(refs) != 2 || !strings.Contains(strings.Join(refs, ","), "untaxed "+ref("document", over.ID)) || !strings.Contains(strings.Join(refs, ","), "untaxed "+ref("document", after.ID)) {
		t.Fatalf("written again: %v", refs)
	}
	for _, c := range o.cards() {
		do[any](o, "acceptProposal", `{"id":`+num(c.ID)+`}`)
	}
	for _, id := range []int64{over.ID, after.ID} {
		if d := o.paper(one[int64](o, `SELECT id FROM document WHERE replaces=?`, id)); d.Doc.Lines[0].Vat != vat.Full || d.State != draft {
			t.Fatalf("the new draft: %+v", d.Document)
		}
	}
	o.refused("leaveSmallBusiness", `{"from":"2019-01-01"}`, "input")
	newOffice(t).refused("leaveSmallBusiness", `{"from":"2026-08-01"}`, "not-small")
}

// The sum on a card is that of the draft under it, also after the draft or the tax changed.
func TestCardsKeepTheirSum(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	d := do[DocumentView](o, "createDocument", `{"kind":"invoice","customer":`+cafe+`,"lines":[{"title":"Regal","qty":1,"price":100}]}`)
	o.job(func(ctx context.Context) error { return o.offer(ctx, d.ID, text("Fertig.", "Ready."), 30) })
	says := func(sum string) {
		t.Helper()
		o.soon(sum, func() bool { return strings.Contains(noNBSP(o.card("document").Title), "über "+sum+" €") })
	}
	says("119,00")
	do[DocumentView](o, "updateDocument", `{"id":`+num(d.ID)+`,"change":{"lines":[{"title":"Regal","qty":2,"price":100}]}}`)
	says("238,00")
	do[CompanyView](o, "updateCompany", `{"change":{"tax":{"small":true}}}`)
	says("200,00")
}

// The limits count the whole year, also what came in before the books here began. Nobody else notices, so
// the agent asks for it once.
func TestAYearThatBeganElsewhere(t *testing.T) {
	t.Parallel()
	o, _ := smallOffice(t, sales.On(2026, 8, 27), "4000")
	w := o.waiting()["year/2026"]
	if !strings.Contains(w.Title, "2026 vor dem 27. August eingenommen") {
		t.Fatalf("it asks: %+v", w)
	}
	if v := do[SmallView](o, "getSmallBusiness", `{}`); v.Came != 400000 || v.Since != "2026-08-27" || v.Earlier != nil {
		t.Fatalf("only what is known: %+v", v)
	}
	do[CompanyView](o, "updateCompany", `{"change":{"tax":{"earlier":{"year":2026,"sum":22000}}}}`)
	if v := do[SmallView](o, "getSmallBusiness", `{}`); v.Came != 2600000 || v.Earlier == nil || v.Passed != "2026-08-27" {
		t.Fatalf("the whole year: %+v", v)
	}
	if _, ok := o.waiting()["year/2026"]; ok {
		t.Fatal("answered is answered")
	}
	o.job(func(ctx context.Context) error { return o.whoReports(ctx) })
	if c := o.card("small"); !strings.Contains(string(c.Input), `"2027-01-01"`) {
		t.Fatalf("the card: %+v", c)
	}
	// Another detail of the tax leaves it alone.
	if c := do[CompanyView](o, "updateCompany", `{"change":{"tax":{"usual":"7"}}}`).Company; c.Tax.Earlier.Sum != 2200000 {
		t.Fatalf("kept: %+v", c.Tax)
	}
}
