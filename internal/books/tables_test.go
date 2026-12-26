package books

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/bring"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/table"
)

// The lists come as tables: with every column, the filters of the page, and in a form the import reads again.
func TestListsAsTables(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	paidOne, openOne := o.invoice(weber), o.invoice(cafe, "50")
	do[DocumentView](o, "createDocument", `{"kind":"quote","customer":`+cafe+`,"lines":[{"title":"Theke","qty":1,"price":2000}]}`)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Papier Kern"},"date":"2026-02-20","gross":119,"text":"Ordner","category":"office","splits":[{"net":100,"vat":19,"tax":"19","category":"office"}],"how":"transfer"}`)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Kiosk"},"date":"2026-02-21","gross":5,"category":"office","how":"cash"}`)
	o.statement(sales.On(2026, 3, 2), 500000, bank.Entry{Day: sales.On(2026, 3, 2), Sum: paidOne.Gross, Name: "Weber", Text: paidOne.Number}, bank.Entry{Day: sales.On(2026, 3, 2), Sum: -990, Name: "Bank", Text: "Entgelt"})
	do[any](o, "savePrices", `{"prices":[{"title":"Tür einbauen","text":"Mit Zarge","unit":"hour","price":80.5}]}`)

	get := func(in string) (table.Sheet, string) {
		t.Helper()
		v, err := o.R.Run(o.ctx, "exportList", json.RawMessage(in))
		if err != nil {
			t.Fatal(err)
		}
		s := v.(table.Sheet)
		for _, r := range s.Rows {
			if len(r) != len(s.Head) {
				t.Fatalf("%s: %d columns, %d cells: %v", in, len(s.Head), len(r), r)
			}
		}
		var csv, xlsx bytes.Buffer
		if err := table.CSV(&csv, s, "de"); err != nil {
			t.Fatal(err)
		}
		if err := table.XLSX(&xlsx, s); err != nil || xlsx.Len() < 1000 {
			t.Fatalf("%s: %v", in, err)
		}
		return s, csv.String()
	}
	for _, x := range []struct {
		in   string
		rows int
		has  []string
	}{
		{`{"list":"sales"}`, 3, []string{paidOne.Number + ";Rechnung;", ";Bezahlt\r\n", ";Entwurf", "1000,00;190,00;1190,00"}},
		{`{"list":"sales","kind":"quote"}`, 1, []string{"2000,00;380,00;2380,00;;;"}},
		{`{"list":"sales","state":"open"}`, 1, []string{openOne.Number, "59,50;0,00;59,50"}},
		{`{"list":"expenses"}`, 2, []string{"Papier Kern;;Ordner;", ";100,00;19,00;119,00;0,00;119,00;", "Büro"}},
		{`{"list":"expenses","state":"unpaid"}`, 1, []string{"Papier Kern"}},
		{`{"list":"account"}`, 2, []string{"-9,90", "Bankgebühren", paidOne.Number}},
		{`{"list":"account","way":"out"}`, 1, []string{"Entgelt"}},
		{`{"list":"customers"}`, 2, []string{"Café Lindgren", "1190,00;0,00;0,00"}},
		{`{"list":"suppliers","text":"papier"}`, 1, []string{"Papier Kern"}},
		{`{"list":"prices","text":"tür"}`, 1, []string{"Tür einbauen;Mit Zarge;Stunde;80,50"}},
	} {
		s, csv := get(x.in)
		if len(s.Rows) != x.rows {
			t.Errorf("%s: %d rows, want %d\n%s", x.in, len(s.Rows), x.rows, csv)
		}
		for _, want := range x.has {
			if !strings.Contains(csv, want) {
				t.Errorf("%s without %q:\n%s", x.in, want, csv)
			}
		}
	}
	o.refused("exportList", `{"list":"wages"}`, "input")

	// What went out as a table comes back in: a price list changed in Excel, contacts for another office.
	for in, as := range map[string]bring.Kind{`{"list":"prices"}`: bring.Prices, `{"list":"customers"}`: bring.Customers, `{"list":"suppliers"}`: bring.Suppliers} {
		_, csv := get(in)
		tab, ok, err := table.Open("Liste.csv", []byte(csv))
		if err != nil || !ok {
			t.Fatal(in, ok, err)
		}
		l, ok := bring.Read(tab, "", nil, bring.Usual{})
		if !ok || l.Kind != as {
			t.Fatalf("%s reads as %q: %+v", in, l.Kind, l)
		}
		if as == bring.Prices && !slices.ContainsFunc(l.Prices, func(p bring.Price) bool { return p.Title == "Tür einbauen" && p.Price == 8050 && p.Unit == "hour" }) {
			t.Errorf("the prices: %+v", l.Prices)
		}
	}
}
