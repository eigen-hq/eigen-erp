package books

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// Somebody types what they remember, the way they say it, and gets the thing itself with a place to open it.
func TestSearchEverywhere(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.Config.URL = "https://erp.example/"
	inv := o.invoice(cafe)
	paid := o.invoice(cafe, "700")
	do[any](o, "recordPayment", `{"ref":"document/`+num(paid.ID)+`","how":"cash"}`)
	q := do[DocumentView](o, "createDocument", `{"kind":"quote","title":"Küche","customer":{"name":"Müller & Söhne"},"lines":[{"title":"Tresen Eiche","qty":1,"price":2000}]}`)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Öl Kern"},"number":"R-7","date":"2026-02-20","gross":119,"text":"Ordner","category":"office","how":"transfer"}`)
	do[ProjectView](o, "saveProject", `{"change":{"name":"Umbau Theke","partner":`+num(inv.Partner)+`}}`)
	do[Contract](o, "saveContract", `{"change":{"name":"Wartung","partner":`+num(inv.Partner)+`,"lines":[{"title":"Wartung","qty":1,"price":90}]}}`)
	o.statement(sales.On(2026, 3, 2), 500000, bank.Entry{Day: sales.On(2026, 3, 2), Sum: -990, Name: "Sparkasse", Text: "Entgelt"})
	o.day(2026, 5, 4)

	look := func(text string) (refs []string, all []Hit) {
		t.Helper()
		in, _ := json.Marshal(map[string]any{"text": text})
		for _, h := range do[found](o, "search", string(in)).Found {
			refs, all = append(refs, h.Ref), append(all, h)
			if h.Title == "" || h.URL != "https://erp.example/to/"+h.Ref {
				t.Errorf("%q: %+v", text, h)
			}
		}
		return refs, all
	}
	invoice, quote := ref("document", inv.ID), ref("document", q.Document.ID)
	for _, x := range []struct{ text, want string }{
		{inv.Number, invoice},
		{"offene Rechnungen von Lindgren", invoice},
		{"overdue invoice Lindgren", invoice},
		{"bezahlte Rechnung Lindgren", ref("document", paid.ID)},
		{"Angebot für Müller", quote},
		{"tresen eiche", quote},
		{"Beleg Öl Kern", "expense/1"},
		{"oel kern unbezahlt", "expense/1"},
		{"Projekt Theke", "project/1"},
		{"Vertrag Wartung", "contract/1"},
		{"Kunde Lindgren", ref("partner", inv.Partner)},
		{"Sparkasse", "entry/1"},
		{"Rechn", ""}, // half a word calls nothing
		{"gibt es nicht", ""},
	} {
		if got, _ := look(x.text); strings.Join(got, " ") != x.want {
			t.Errorf("%q finds %v, want %s", x.text, got, x.want)
		}
	}
	// One name, and every kind of thing about it is there: many papers do not hide the rest.
	if got := do[found](o, "search", `{"text":"lindgren","limit":4}`); len(got.Found) != 4 || !got.More || got.Found[0].Ref != ref("partner", inv.Partner) || got.Found[1].Ref != "project/1" || got.Found[3].Ref != "contract/1" {
		t.Errorf("%+v", got)
	}
	_, l := look(inv.Number)
	if h := l[0]; noNBSP(h.Title+": "+h.Text) != "Rechnung "+inv.Number+" an Café Lindgren: 1.190,00 €, seit 49 Tagen überfällig, 2. März 2026" || h.Sum != inv.Gross {
		t.Errorf("%q %+v", h.Title+": "+h.Text, h)
	}
	o.refused("search", `{"text":" "}`, "input")
}
