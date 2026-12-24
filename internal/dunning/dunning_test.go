package dunning

import (
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/sales"
)

func TestNext(t *testing.T) {
	due := sales.On(2026, 12, 1)
	var sent []sales.Day
	var got []string
	for d := due; d.Before(sales.On(2027, 2, 1).Time); d = d.Plus(1) {
		if _, ok := Next(Usual, due, sent, d); ok {
			sent = append(sent, d)
			got = append(got, d.String())
		}
	}
	if len(got) != 3 || got[0] != "2026-12-05" || got[1] != "2026-12-15" || got[2] != "2026-12-25" {
		t.Error(got)
	}
}

func TestInterest(t *testing.T) {
	// 1,000 € for 31 days at 9 + 1.52 %: 8.93 €.
	if got := Interest(100000, sales.On(2026, 11, 30), sales.On(2026, 12, 31), true); got != 893 {
		t.Error(got)
	}
	// Over the turn of the year the rate changes.
	if got := Interest(100000, sales.On(2026, 12, 31), sales.On(2027, 1, 31), false); got != 596 {
		t.Error(got)
	}
	if got := Interest(100000, sales.On(2026, 12, 31), sales.On(2026, 12, 31), true); got != 0 {
		t.Error(got)
	}
}
