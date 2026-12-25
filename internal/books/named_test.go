package books

import (
	"fmt"
	"testing"

	"github.com/eigen-hq/eigen-kit/fault"
)

// TestByWhatItSays: nobody knows the number of a row. What is written on a paper and what somebody is called
// does everywhere, and what fits more than one is asked about.
func TestByWhatItSays(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	d := o.invoice(cafe)
	bill := o.owe("R/77-a", known)
	kitchen := do[ProjectView](o, "saveProject", `{"change":{"name":"Neue Küche","partner":`+num(d.Partner)+`,"billing":"hours","rate":90}}`).Project
	do[ProjectView](o, "saveProject", `{"change":{"name":"Büro Nord"}}`)
	do[ProjectView](o, "saveProject", `{"change":{"name":"Büro Süd"}}`)
	for _, c := range []struct {
		op, in string
		id     func(string) int64
		want   int64
	}{
		{"getDocument", `{"id":%q}`, func(s string) int64 { return do[DocumentView](o, "getDocument", s).ID }, d.ID},
		{"getExpense", `{"id":%q}`, func(s string) int64 { return do[ExpenseView](o, "getExpense", s).ID }, bill.ID},
		{"getProject", `{"id":%q}`, func(s string) int64 { return do[ProjectView](o, "getProject", s).Project.ID }, kitchen.ID},
		{"getPartner", `{"id":%q}`, func(s string) int64 { return do[PartnerView](o, "getPartner", s).Partner.ID }, d.Partner},
		{"listDocuments", `{"partner":%q}`, func(s string) int64 {
			return do[struct {
				Papers []DocumentLine `json:"papers"`
			}](o, "listDocuments", s).Papers[0].ID
		}, d.ID},
	} {
		said := map[string][]string{
			"getDocument": {d.Number, ref("document", d.ID), num(d.ID)}, "getExpense": {"r/77-A", ref("expense", bill.ID)},
			"getProject": {kitchen.Number, "neue kueche", "Küche", "Küche Lindgren", ref("project", kitchen.ID)}, "getPartner": {"Lindgren", ref("partner", d.Partner)}, "listDocuments": {"Café Lindgren"},
		}[c.op]
		for _, s := range said {
			if got := c.id(fmt.Sprintf(c.in, s)); got != c.want {
				t.Errorf("%s by %q found %d, want %d", c.op, s, got, c.want)
			}
		}
	}
	do[Worked](o, "bookTime", `{"project":"Neue Küche","day":"5.3.2026","minutes":90}`)
	if day := one[string](o, `SELECT day FROM worked`); day != "2026-03-05" {
		t.Errorf("booked on %s", day)
	}
	do[Paid](o, "recordPayment", `{"ref":"R/77-A"}`)
	if v := do[ExpenseView](o, "getExpense", `{"id":`+num(bill.ID)+`}`); v.Paid != v.Gross {
		t.Errorf("paid %v of %v", v.Paid, v.Gross)
	}
	for _, x := range [][3]string{
		{"getProject", `{"id":"Büro"}`, "which-one"}, {"getProject", `{"id":"Dach"}`, "no-such-project"}, {"getDocument", `{"id":"2031-007"}`, "no-such-number"},
		{"getExpense", `{"id":"R-99"}`, "no-such-number"}, {"getPartner", `{"id":"Niemand"}`, "no-partner"}, {"recordPayment", `{"ref":"R-99"}`, "no-such-number"},
		{"bookTime", `{"project":"Neue Küche","day":"3/4/2026","minutes":90}`, "input"}, {"bookTime", `{"project":"Neue Küche","day":"gestern","minutes":90}`, "input"},
	} {
		if _, err := o.R.Run(o.ctx, x[0], []byte(x[1])); err == nil || fault.Of(err).Code != x[2] {
			t.Errorf("%s %s: %v, want %s", x[0], x[1], err, x[2])
		}
	}
}
