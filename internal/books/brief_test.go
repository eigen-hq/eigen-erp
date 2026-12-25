package books

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/who"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
)

// told is an answer as an AI reads it.
func told[O any](o *office, name, in string) (out O, text string) {
	o.t.Helper()
	_, raw, err := o.R.Tell(who.As(o.ctx, who.Assistant), name, json.RawMessage(in))
	if err != nil {
		o.t.Fatalf("%s %s: %v", name, in, err)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		o.t.Fatal(err)
	}
	return out, string(raw)
}

// An AI never adds up a column: a list begins with what all of it comes to, also what it does not show.
func TestAnAIGetsTheSums(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	for range lines + 3 {
		o.invoice(`{"name":"Hotel Linde","email":"wirt@linde.example"}`, "100")
	}
	paid := o.invoice(`{"name":"Hotel Linde"}`, "10")
	do[DocumentView](o, "createDocument", `{"customer":{"name":"Hotel Linde"},"lines":[{"title":"Stuhl","qty":1,"price":7}]}`)
	o.statement(o.Today(), 1190, bank.Entry{Day: o.Today(), Sum: 1190, Name: "Hotel Linde", Text: "Rechnung " + paid.Number})
	o.match()

	type sums struct {
		Says   string           `json:"says"`
		Sums   []Come           `json:"sums"`
		Papers []map[string]any `json:"papers"`
	}
	l, text := told[sums](o, "listDocuments", `{}`)
	want := []Come{{Kind: "invoice", Count: lines + 4, Net: 431000, Gross: 512890, Open: 511700}, {Kind: "invoice, draft", Count: 1, Net: 700, Gross: 833}}
	if len(l.Papers) != lines || len(l.Sums) != 2 || l.Sums[0] != want[0] || l.Sums[1] != want[1] || !strings.Contains(l.Says, "40 of 45") {
		t.Errorf("%d papers, %+v, %q", len(l.Papers), l.Sums, l.Says)
	}
	if one, _ := told[sums](o, "listDocuments", `{"state":"paid"}`); one.Says != "" || len(one.Sums) != 1 || one.Sums[0].Gross != 1190 || one.Sums[0].Open != 0 {
		t.Errorf("%+v", one)
	}
	if e, _ := told[sums](o, "listEntries", `{}`); len(e.Sums) != 1 || e.Sums[0] != (Come{Count: 1, In: 1190}) {
		t.Errorf("%+v", e.Sums)
	}
	// Our letterhead stands on each paper and in none of these answers; a person's page still has it.
	if strings.Contains(text, "DE136695976") {
		t.Error("the list has our VAT ID")
	}
	if v, text := told[DocumentView](o, "getDocument", `{"id":`+num(paid.ID)+`}`); strings.Contains(text, "DE136695976") || v.Doc.Buyer.Name != "Hotel Linde" || len(v.Doc.Lines) != 1 || v.Totals.Gross != 1190 {
		t.Error(text)
	}
	if v := do[DocumentView](o, "getDocument", `{"id":`+num(paid.ID)+`}`); v.Doc.Seller.VatID != "DE136695976" {
		t.Error("the page lost our letterhead")
	}
	// The balance of any day is there without the line behind the chart.
	day := do[Today](o, "getToday", `{}`)
	out, text := told[struct {
		Outlook struct {
			Items []struct {
				Then *amount.Cents `json:"then"`
			} `json:"items"`
			End struct {
				Sum amount.Cents `json:"sum"`
			} `json:"end"`
		} `json:"outlook"`
	}](o, "getToday", `{}`)
	n, last := len(out.Outlook.Items), day.Outlook.Points[len(day.Outlook.Points)-1].Sum
	if n == 0 || out.Outlook.Items[n-1].Then == nil || *out.Outlook.Items[n-1].Then != last || out.Outlook.End.Sum != last || strings.Contains(text, `"points"`) || strings.Contains(text, `"past"`) {
		t.Errorf("want %d at the end: %s", last, text)
	}
}

// short: what an AI reads of the example stays short enough to carry through a whole conversation.
func (o *office) short() {
	o.t.Helper()
	for _, p := range o.R.All() {
		if p.Kind != op.Read || p.Closed != "" || len(p.In.Required) > 0 {
			continue
		}
		if _, text, err := o.R.Tell(o.ctx, p.Name, json.RawMessage(`{}`)); err == nil && len(text) > 10_000 {
			o.t.Errorf("%s: an AI reads %d letters", p.Name, len(text))
		}
	}
}
