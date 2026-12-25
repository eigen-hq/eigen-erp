package books

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// TestRunningCosts pays the same again and again for some months, by bill and without, and looks at what
// the office makes of it.
func TestRunningCosts(t *testing.T) {
	o := newOffice(t)
	if v := do[RunningCosts](o, "listRunningCosts", `{}`); len(v.Costs) != 0 || v.Says == "" {
		t.Fatalf("%+v", v)
	}
	bill := func(name, day, gross, category, how string) ExpenseView {
		return do[ExpenseView](o, "createExpense", `{"supplier":{"name":"`+name+`"},"date":"`+day+`","gross":`+gross+`,"category":"`+category+`","tax":"19","how":"`+how+`"}`)
	}
	var moved []bank.Entry
	for m := 1; m <= 6; m++ {
		o.day(2026, time.Month(m), 28)
		month := fmt.Sprintf("2026-%02d", m)
		day := func(d int) sales.Day { return sales.On(2026, time.Month(m), d) }
		software, debit := "39", amount.Cents(3900)
		if m == 6 {
			software, debit = "46.41", 4641
		}
		x := bill("Zeichenwerk Software GmbH", month+"-14", software, "software", "card")
		if m < 6 && len(x.Findings) != 0 {
			t.Errorf("%s: %+v", month, x.Findings)
		} else if m == 6 && (len(x.Findings) != 1 || x.State != fine || noNBSP(x.Findings[0].Says) != "Das ist teurer geworden: 46,41 € statt bisher 39,00 €.") {
			t.Errorf("%+v", x.Findings)
		}
		bill("Stadtwerke", month+"-18", []string{"214", "190.50", "178", "201", "166", "183"}[m-1], "energy", "transfer")
		bill("Holz Kramer", month+"-20", "1190", "goods", "transfer") // material is no running cost
		moved = append(moved,
			bank.Entry{Day: day(1), Sum: -145000, Name: "Rheinauer Grundstücks GbR", IBAN: other, Text: "Miete Werkstatt"},
			bank.Entry{Day: day(15), Sum: -debit, Name: "ZEICHENWERK SOFTWARE GMBH", Text: "Abo"}, // pays the bill, and nobody has said so
			bank.Entry{Day: day(27), Sum: -231000, Name: "Aylin Demir", Text: "Lohn"},
			bank.Entry{Day: day(28), Sum: -990, Text: "Entgeltabrechnung Kontoführung"})
		if m < 3 {
			moved = append(moved, bank.Entry{Day: day(5), Sum: -7900, Name: "Fitness Heumarkt", Text: "Firmenfitness"})
		}
	}
	moved = append(moved, bank.Entry{Day: sales.On(2025, 12, 5), Sum: -7900, Name: "Fitness Heumarkt", Text: "Firmenfitness"})
	o.statement(sales.On(2026, 6, 28), 900000, moved...)

	v := do[RunningCosts](o, "listRunningCosts", `{}`)
	line := func(c RunningCost) string {
		s := fmt.Sprintf("%s, %s: %s every %d, next %s", c.Name, c.Kind, c.Sum.Decimal(), c.Months, c.Next)
		if c.Before != 0 {
			s += fmt.Sprintf(", before %s until %s, %s more", c.Before.Decimal(), c.Since, c.More.Decimal())
		}
		return s
	}
	var got []string
	for _, c := range v.Costs {
		got = append(got, line(c))
	}
	want := []string{
		"Rheinauer Grundstücks GbR, Miete: 1450.00 every 1, next 2026-07-01",
		"Stadtwerke, Strom, Gas, Wasser: 183.33 every 1, next 2026-07-18",
		"Zeichenwerk Software GmbH, Software und IT: 46.41 every 1, next 2026-07-14, before 39.00 until 2026-06-14, 88.92 more",
		"Bankgebühren, Bankgebühren: 9.90 every 1, next 2026-07-28",
	}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if v.Month != 168964 || v.Year != 2027568 || noNBSP(v.Says) != "Rund 1.690 € im Monat gehen immer wieder raus, 20.276 € im Jahr. Zeichenwerk Software GmbH ist teurer geworden, das macht 89 € mehr im Jahr." {
		t.Errorf("%v %v %s", v.Month, v.Year, v.Says)
	}
	if len(v.Over) != 1 || v.Over[0].Name != "Fitness Heumarkt" || v.Over[0].Last != "2026-02-05" {
		t.Errorf("%+v", v.Over)
	}
}
