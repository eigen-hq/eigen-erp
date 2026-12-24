package outlook

import (
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

func TestOutlook(t *testing.T) {
	today := sales.On(2026, 12, 24)
	var e []bank.Entry
	for m := 9; m <= 12; m++ {
		e = append(e, bank.Entry{Day: sales.On(2026, 0, 1), Sum: -120000, Name: "Hausverwaltung"})
		e[len(e)-1].Day = sales.On(2026, sales.On(2026, 1, 1).AddDate(0, m-1, 0).Month(), 1)
		e = append(e, bank.Entry{Day: e[len(e)-1].Day.Plus([]int{0, 14, 3, 21}[m-9]), Sum: -300, Name: "Bäcker"})
	}
	items := Regular(e, today, today.Plus(60), nil)
	if len(items) != 2 || items[0].Day != sales.On(2027, 1, 1) || items[1].Day != sales.On(2027, 2, 1) || items[0].Sum != -120000 {
		t.Fatalf("%+v", items)
	}
	items = append(items, Item{Day: sales.On(2026, 12, 1), Sum: 50000, Kind: "invoice"}, Item{Day: sales.On(2027, 1, 15), Sum: 200000, Kind: "invoice"})
	o := Look(today, 100000, 60, items)
	if len(o.Points) != 61 || o.Points[1].Sum != 150000 || o.Low.Sum != 30000 || o.Low.Day != sales.On(2027, 1, 1) || o.Points[60].Sum != 110000 {
		t.Errorf("%+v", o.Low)
	}
}
