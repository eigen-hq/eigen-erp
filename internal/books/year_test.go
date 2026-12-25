package books

import (
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

const weber = `{"name":"Architekturbüro Weber","street":"Ring 5","zip":"50667","city":"Köln","email":"mail@weber.example"}`

// invoice writes one and sends it, dated the day the clock shows.
func (o *office) invoice(customer, price string) Document {
	o.t.Helper()
	d := do[DocumentView](o, "createDocument", `{"customer":`+customer+`,"from":"`+o.Today().String()+`","lines":[{"title":"Tisch","qty":1,"unit":"piece","price":`+price+`}]}`)
	return do[DocumentView](o, "sendDocument", `{"id":`+num(d.Document.ID)+`}`).Document
}

// twoYears is an office with a year and a bit of known papers, on 20 March 2026.
func twoYears(t *testing.T) *office {
	o := newOffice(t)
	o.day(2025, 1, 15)
	old := o.invoice(cafe, "1000")
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Shell"},"date":"2025-03-10","gross":71.40,"category":"car","tax":"19","how":"cash"}`)
	o.day(2025, 11, 4)
	o.invoice(cafe, "500")
	o.day(2026, 1, 10)
	first := o.invoice(cafe, "2000")
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Shell"},"date":"2026-01-12","gross":119,"category":"car","tax":"19","how":"cash"}`)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Holz Kramer"},"date":"2026-01-20","gross":314,"how":"transfer","splits":[{"category":"goods","tax":"19","net":200,"vat":38},{"category":"car","tax":"none","net":76}]}`)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Holz Kramer"},"date":"2026-01-25","gross":11.90,"category":"goods","tax":"19","credit":true}`)
	o.day(2026, 2, 5)
	second := o.invoice(weber, "600")
	wrong := o.invoice(weber, "300")
	do[Cancelled](o, "cancelInvoice", `{"id":`+num(wrong.ID)+`}`)
	o.day(2026, 3, 1)
	o.statement(sales.On(2026, 2, 28), 900000,
		bank.Entry{Day: sales.On(2025, 1, 25), Sum: 119000, Name: "Café Lindgren", Text: old.Number},
		bank.Entry{Day: sales.On(2026, 2, 20), Sum: 238000, Name: "Café Lindgren", Text: first.Number},
		bank.Entry{Day: sales.On(2026, 2, 10), Sum: 71400, Name: "Architekturbüro Weber", Text: second.Number},
		bank.Entry{Day: sales.On(2026, 2, 27), Sum: -150000, Name: "Jonas Becker", Text: "Gehalt Februar"},
		bank.Entry{Day: sales.On(2026, 2, 12), Sum: -4990, Name: "Unbekannt AG", Text: "Dauerauftrag"},
		bank.Entry{Day: sales.On(2026, 2, 13), Sum: -8000, Name: "Irgendwer", Text: "Barverkauf"})
	l, err := o.entries(o.ctx, `e.sum=-4990`)
	if err != nil || len(l) != 1 {
		t.Fatalf("%+v %v", l, err)
	}
	do[Entry](o, "noPaper", `{"entry":`+num(l[0].ID)+`,"category":"software","reason":"verloren"}`)
	o.day(2026, 3, 20)
	return o
}

// TestYear holds a year against numbers one can add up by hand, and every month of the list
// against the month itself.
func TestYear(t *testing.T) {
	o := twoYears(t)
	v := do[Year](o, "getYear", `{}`)
	// Earned 2000 + 600 + 300 - 300; spent 100 + 200 + 76 - 10 + 1500 + 49.90.
	if v.Year != 2026 || !v.Running || v.In != 260000 || v.Out != 191590 || v.Left != 68410 || len(v.Months) != 3 {
		t.Fatalf("%+v", v)
	}
	// January to 20 March 2025 without the invoice of November: 1000 - 60.
	if v.Before == nil || v.Before.Until != "2025-03-20" || v.Before.In != 100000 || v.Before.Left != 94000 || *v.Months[0].Before != 100000 || *v.Months[2].Before != -6000 {
		t.Fatalf("%+v %+v", v.Before, v.Months)
	}
	if v.Says != "2026 bleiben bisher 684 € übrig, 27 % weniger als im Vorjahr um diese Zeit." {
		t.Error(v.Says)
	}
	if len(v.Customers) != 2 || v.Customers[0].Name != "Café Lindgren" || v.Customers[0].Share != 77 || v.Customers[1].Sum != 60000 || v.Customers[1].Papers != 2 {
		t.Errorf("%+v", v.Customers)
	}
	costs := map[string]amount.Cents{}
	for _, c := range v.Costs {
		costs[c.Category] = c.Sum
		s := do[Spending](o, "listSpending", `{"category":"`+c.Category+`"}`)
		var by amount.Cents
		for _, x := range s.Items {
			by += x.Sum
		}
		if s.Sum != c.Sum || by != c.Sum || s.Name != c.Name {
			t.Errorf("%s is %v in the year and %v opened", c.Category, c.Sum, s.Sum)
		}
	}
	if len(costs) != 4 || costs["wages"] != 150000 || costs["goods"] != 19000 || costs["car"] != 17600 || costs["software"] != 4990 || v.Costs[2].Before != 6000 {
		t.Errorf("%+v", v.Costs)
	}
	// 41 and 5 days, 27 days late and 9 early.
	if v.Pays.Papers != 2 || v.Pays.Days != 23 || v.Pays.Late != 9 || v.Pays.InTime != 1 || v.Pays.Before != 10 || v.Open.Count != 1 || v.Open.Sum != 59500 || v.Late.Count != 1 {
		t.Errorf("%+v %+v %+v", v.Pays, v.Open, v.Late)
	}
	if len(v.Notes) != 1 || v.Notes[0].Kind != "unclear" || !strings.Contains(v.Notes[0].Says, "80 €") || !slices.Equal(v.Years, []int{2026, 2025}) {
		t.Errorf("%+v %v", v.Notes, v.Years)
	}
	// The first year has none before it, and a whole year is told as one that is over.
	if v = do[Year](o, "getYear", `{"year":2025}`); v.Before != nil || len(v.Months) != 12 || v.Says != "2025 blieben 1.440 € übrig." {
		t.Errorf("%s %+v", v.Says, v.Before)
	}
	o.refused("getYear", `{"year":26}`, "input")

	for _, tax := range []string{`{}`, `{"paid":true}`, `{"paid":false,"small":true}`} {
		do[CompanyView](o, "updateCompany", `{"change":{"tax":`+tax+`}}`)
		l := do[struct {
			Months []Month `json:"months"`
		}](o, "listMonths", `{}`).Months
		if len(l) != 6 {
			t.Fatalf("%+v", l)
		}
		for _, m := range l {
			if one := do[MonthView](o, "getMonth", `{"month":"`+m.Month+`"}`); one.Month != m {
				t.Errorf("%s: the list says %+v, the month %+v", tax, m, one.Month)
			}
		}
	}
}
