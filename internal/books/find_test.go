package books

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/table"
)

// The pages search by the same rule: web/src/find.ts is held to the same cases in e2e/work.spec.ts.
func TestFinds(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("testdata/finds.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Search string       `json:"search"`
		Sum    amount.Cents `json:"sum"`
		Texts  []string     `json:"texts"`
		Found  bool         `json:"found"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil || len(cases) < 10 {
		t.Fatal(err)
	}
	for _, x := range cases {
		if got := finds(x.Search, x.Sum, x.Texts...); got != x.Found {
			t.Errorf("%+v: %v", x, got)
		}
	}
}

// What a list shows for a search is what its table has, and nothing is found for a word nobody sees.
func TestSearchIsOneRule(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	inv := o.invoice(cafe)
	do[DocumentView](o, "createDocument", `{"kind":"quote","title":"Küche","customer":{"name":"Müller & Söhne"},"lines":[{"title":"Tresen Eiche","qty":1,"price":2000}]}`)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Öl Kern"},"number":"R-7","date":"2026-02-20","gross":119,"text":"Ordner","splits":[{"net":50,"vat":9.5,"tax":"19","category":"office"},{"net":50,"vat":9.5,"tax":"19","category":"goods"}],"how":"transfer"}`)
	o.statement(sales.On(2026, 3, 2), 500000, bank.Entry{Day: sales.On(2026, 3, 2), Sum: inv.Gross, Name: "A. Lindgren", Text: inv.Number}, bank.Entry{Day: sales.On(2026, 3, 2), Sum: -990, Name: "Sparkasse", Text: "Entgelt"})
	count := func(op, text string) int {
		t.Helper()
		v := do[map[string]any](o, op, `{"text":"`+text+`"}`)
		for _, k := range []string{"papers", "expenses", "entries", "partners"} {
			if l, ok := v[k].([]any); ok {
				return len(l)
			}
		}
		return 0
	}
	table1 := func(list, text string) int {
		t.Helper()
		v, err := o.R.Run(o.ctx, "exportList", json.RawMessage(`{"list":"`+list+`","text":"`+text+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		return len(v.(table.Sheet).Rows)
	}
	for _, x := range []struct {
		op, list, text string
		want           int
	}{
		{"listDocuments", "sales", "müller", 1}, {"listDocuments", "sales", "SÖHNE küche", 1}, {"listDocuments", "sales", "1190", 1}, {"listDocuments", "sales", "seller", 0}, {"listDocuments", "sales", "%", 2},
		{"listExpenses", "expenses", "öl kern", 1}, {"listExpenses", "expenses", "oel 119", 1}, {"listExpenses", "expenses", "splits", 0},
		{"listEntries", "account", "bankgebühren", 1}, {"listEntries", "account", "café " + inv.Number, 1}, {"listEntries", "account", "9,90", 1},
		{"listPartners", "customers", "müller", 1}, {"listPartners", "customers", "KÖLN", 1},
	} {
		if got := count(x.op, x.text); got != x.want {
			t.Errorf("%s %q: %d, want %d", x.op, x.text, got, x.want)
		}
		if got := table1(x.list, x.text); got != x.want {
			t.Errorf("the table of %s for %q: %d, want %d", x.list, x.text, got, x.want)
		}
	}
	if n := count("listDocuments", "tresen"); n != 1 {
		t.Errorf("a line is not found: %d", n)
	}
	if l := do[struct{ Expenses []ExpenseLine }](o, "listExpenses", `{"category":"goods"}`).Expenses; len(l) != 1 || len(l[0].Kinds) != 2 {
		t.Errorf("%+v", l)
	}
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Neu"},"gross":10,"category":"office","how":"transfer"}`)
	if _, _, err := o.DB.Exec(o.ctx, `UPDATE expense SET state='reading' WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	v, err := o.R.Run(o.ctx, "exportList", json.RawMessage(`{"list":"expenses","state":"look"}`))
	if err != nil || len(v.(table.Sheet).Rows) != 1 {
		t.Errorf("what is being read is looked at next: %+v %v", v, err)
	}
}

// Long lists leave out what is old and done, never what somebody still has to do something about.
func TestLongLists(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	old := o.invoice(cafe)
	o.day(2026, 3, 20)
	for range 3 {
		do[DocumentView](o, "cancelInvoice", `{"id":`+num(o.invoice(weber).ID)+`}`)
	}
	l, more, err := o.documentsUpTo(o.ctx, 3, `1`)
	if err != nil || !more || len(l) != 3 || l[2].ID != old.ID || !slices.IsSortedFunc(l, func(a, b DocumentLine) int { return strings.Compare(b.Day, a.Day) }) {
		t.Errorf("%v %v %+v", err, more, l)
	}
	o.statement(sales.On(2026, 3, 20), 1, bank.Entry{Day: sales.On(2026, 3, 1), Sum: 777, Name: "Wer"}, bank.Entry{Day: sales.On(2026, 3, 18), Sum: -990, Name: "Bank", Text: "Entgelt"}, bank.Entry{Day: sales.On(2026, 3, 19), Sum: -990, Name: "Bank", Text: "Entgelt"})
	e, more, err := o.entriesUpTo(o.ctx, 2, `1`)
	if err != nil || !more || len(e) != 2 || e[0].Day != "2026-03-19" || e[1].Name != "Wer" {
		t.Errorf("%v %v %+v", err, more, e)
	}
	p := do[struct {
		Partners []PartnerLine
		Total    int
	}](o, "listPartners", `{"kind":"customer","limit":1,"sort":"size"}`)
	if p.Total != 2 || len(p.Partners) != 1 || p.Partners[0].Name != old.Doc.Buyer.Name {
		t.Errorf("%+v", p)
	}
}

// What stands above the papers of a contact is the sum of exactly these papers, by calendar year.
func TestSumsOfAYear(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.day(2025, 12, 31)
	old := o.invoice(weber, "1000")
	o.day(2026, 1, 1)
	o.invoice(weber, "300")
	do[DocumentView](o, "cancelInvoice", `{"id":`+num(o.invoice(weber, "50").ID)+`}`)
	do[DocumentView](o, "createDocument", `{"customer":`+weber+`,"lines":[{"title":"Entwurf","qty":1,"unit":"piece","price":9}]}`)
	see := func(id int64) PartnerLine { return do[PartnerView](o, "getPartner", `{"id":`+num(id)+`}`).Sum }
	if s := see(old.Partner); s.Sold != 35700 || s.Net != 30000 || s.SoldBefore != 119000 || s.Owes != 154700 {
		t.Errorf("a customer: %+v", s)
	}
	o.day(2026, 3, 2)
	bill := o.owe("S-1", "DE89370400440532013000")
	do[ExpenseView](o, "updateExpense", `{"id":`+num(bill.ID)+`,"change":{"date":"2025-12-30"}}`)
	o.owe("S-2", "DE89370400440532013000")
	look := o.owe("S-3", "DE89370400440532013000")
	if _, _, err := o.DB.Exec(o.ctx, `UPDATE expense SET state='look' WHERE id=?`, look.ID); err != nil {
		t.Fatal(err)
	}
	// Nobody has said yet that the third is right, so it is not among what is to be paid.
	if s := see(bill.Partner); s.Spent != 119000 || s.SpentBefore != 119000 || s.Owed != 238000 || s.Look != 119000 {
		t.Errorf("a supplier: %+v", s)
	}
}

// The list says whether a job that was agreed still has to be billed: its next step stands in the row.
func TestAgreedAndNotBilled(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	q := o.quote(`[{"title":"Theke","qty":1,"unit":"flat","price":1000}]`)
	do[DocumentView](o, "answerQuote", `{"id":`+num(q.ID)+`,"yes":true}`)
	billed := func() bool {
		return do[papersOut](o, "listDocuments", `{"kind":"quote"}`).Papers[0].Billed
	}
	if billed() {
		t.Error("billed before there is an invoice")
	}
	bill := do[DocumentView](o, "billQuote", `{"id":`+num(q.ID)+`}`)
	if !billed() {
		t.Error("the draft of the invoice does not count")
	}
	do[struct{}](o, "deleteDraft", `{"id":`+num(bill.ID)+`}`)
	if billed() {
		t.Error("billed, and the draft is gone")
	}
}
