package outlook

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

func TestAgain(t *testing.T) {
	var l []Move
	pay := func(who string, sum amount.Cents, days ...sales.Day) {
		for _, d := range days {
			l = append(l, Move{who, d, -sum})
		}
	}
	every := func(from sales.Day, months, times int) (out []sales.Day) {
		for i := range times {
			out = append(out, Later(from, i*months))
		}
		return out
	}
	on := sales.On
	pay("landlord", 145000, on(2026, 1, 1), on(2026, 2, 2), on(2026, 3, 2), on(2026, 4, 1), on(2026, 5, 4)) // weekends move it
	pay("phone", 3995, every(on(2026, 1, 12), 1, 7)...)                                                     // two contracts with one company,
	pay("phone", 4295, every(on(2026, 8, 12), 1, 4)...)                                                     // one of them dearer since August
	pay("phone", 4995, every(on(2026, 1, 20), 1, 11)...)
	pay("insurance", 18900, every(on(2026, 1, 5), 3, 4)...)
	pay("licence", 12000, on(2025, 3, 3))
	pay("licence", 13500, on(2026, 3, 10))
	for i, s := range []amount.Cents{17900, 21400, 19600, 16800, 20200} { // power, by what was used
		pay("power", s, Later(on(2026, 6, 18), i))
	}
	pay("paper", 9900, on(2026, 1, 8), on(2026, 2, 8), on(2026, 4, 8), on(2026, 5, 8)) // March was never handed in
	pay("machines", 480000, on(2025, 5, 2))                                            // bought twice, not the same thing
	pay("machines", 610000, on(2026, 5, 7))
	r := rand.New(rand.NewPCG(1, 2))
	for i := range 400 { // a shop where somebody orders every other day
		pay("shop", amount.Cents(900+r.IntN(9000)), on(2025, 1, 1).Plus(i*2))
	}
	pay("shop", 899, every(on(2025, 6, 14), 1, 12)...) // and a membership there

	var got []string
	for _, s := range Again(l) {
		last := l[s.At[len(s.At)-1]]
		next, over := s.Next(l, on(2026, 12, 20))
		line := fmt.Sprintf("%s %d×%d %s next %s", last.Who, len(s.At), s.Months, s.Usual(l).Abs().Decimal(), next)
		if n := s.Changed(l); n > 0 {
			line += fmt.Sprintf(" before %s", l[s.At[n-1]].Sum.Abs().Decimal())
		}
		if over {
			line += " over"
		}
		if !s.Steady(l) {
			line += " varies"
		}
		got = append(got, line)
	}
	slices.Sort(got)
	want := []string{
		"insurance 4×3 189.00 next 2027-01-05",
		"landlord 5×1 1450.00 next 2026-06-04 over",
		"licence 2×12 135.00 next 2027-03-10 before 120.00",
		"paper 4×1 99.00 next 2026-06-08 over",
		"phone 11×1 42.95 next 2026-12-12 before 39.95",
		"phone 11×1 49.95 next 2026-12-20",
		"power 5×1 188.66 next 2026-11-18 over varies",
		"shop 12×1 8.99 next 2026-06-14 over",
	}
	if !slices.Equal(got, want) {
		t.Errorf("found\n%q\nwant\n%q", got, want)
	}

	// Years of a busy company, and half of it with one side that takes the cards: that is a moment's work.
	l = nil
	for i := range 20000 {
		who := "cards"
		if i%2 == 0 {
			who = fmt.Sprint(r.IntN(200))
		}
		pay(who, amount.Cents(500+r.IntN(3000)*10), on(2024, 1, 1).Plus(r.IntN(1000)))
	}
	pay("cards", 1995, every(on(2024, 3, 9), 1, 20)...)
	start := time.Now()
	all := Again(l)
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("it took %s", took)
	}
	if !slices.ContainsFunc(all, func(s Series) bool { return len(s.At) == 20 && l[s.At[0]].Sum == -1995 }) {
		t.Error("what costs the same every month is lost in the crowd")
	}
	t.Log(len(all), time.Since(start))
}
