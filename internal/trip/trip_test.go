package trip

import (
	"fmt"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/sales"
)

func TestCount(t *testing.T) {
	mon := sales.On(2026, 12, 14)
	at := func(days int, leave, back string) Trip {
		x := Trip{From: mon, Leave: leave, Back: back}
		if days > 1 {
			x.Until = mon.Plus(days - 1)
		}
		return x
	}
	with := func(t Trip, f func(*Trip)) Trip { f(&t); return t }
	for name, c := range map[string]struct {
		t    Trip
		paid string
		want string // road, food, and each day
	}{
		"by car":        {t: with(at(1, "", ""), func(t *Trip) { t.Km = 64000 }), want: "19.20 0.00 no-times:0.00"},
		"half a km":     {t: with(at(1, "", ""), func(t *Trip) { t.Km, t.Vehicle = 64500, Motorcycle }), want: "12.90 0.00 no-times:0.00"},
		"company car":   {t: with(at(1, "", ""), func(t *Trip) { t.Km, t.Vehicle = 64000, Other }), want: "0.00 0.00 no-times:0.00"},
		"eight hours":   {t: at(1, "08:00", "16:00"), want: "0.00 0.00 short:0.00"},
		"a minute more": {t: at(1, "08:00", "16:01"), want: "0.00 14.00 long:14.00"},
		"three days":    {t: at(3, "07:00", "18:00"), want: "0.00 56.00 edge:14.00 whole:28.00 edge:14.00"},
		// The day of leaving counts whatever the hour, and nobody has to know it.
		"left late": {t: at(2, "23:00", ""), want: "0.00 28.00 edge:14.00 edge:14.00"},
		"hotel breakfast and a dinner of the host": {t: with(at(3, "", ""), func(t *Trip) {
			t.Meals = []Meals{{Day: mon.Plus(1), Breakfast: true, Dinner: true}, {Day: mon.Plus(2), Breakfast: true}, {Day: mon.Plus(9), Lunch: true}}
		}), want: "0.00 33.60 edge:14.00 whole:11.20 edge:8.40"},
		"never below zero":        {t: with(at(1, "08:00", "20:00"), func(t *Trip) { t.Meals = []Meals{{Day: mon, Lunch: true, Dinner: true}} }), want: "0.00 0.00 long:0.00"},
		"back after midnight":     {t: at(1, "17:00", "03:00"), want: "0.00 14.00 night:14.00"},
		"most of it the next day": {t: at(1, "22:00", "09:00"), want: "0.00 14.00 night:14.00"},
		"a short night":           {t: at(1, "20:00", "03:00"), want: "0.00 0.00 short:0.00"},
		"a day counts once":       {t: at(2, "", ""), paid: mon.String(), want: "0.00 14.00 before:0.00 edge:14.00"},
		"abroad, sum missing":     {t: with(at(2, "", ""), func(t *Trip) { t.Country = "AT" }), want: "0.00 0.00 no-rate:0.00 no-rate:0.00"},
		"abroad, sum entered": {t: with(at(3, "", ""), func(t *Trip) {
			t.Country, t.Whole, t.Part, t.Meals = "AT", 5000, 3300, []Meals{{Day: mon.Plus(1), Breakfast: true}}
		}), want: "0.00 106.00 edge:33.00 whole:40.00 edge:33.00"},
	} {
		x := c.t.Clean()
		s := x.Count(map[string]bool{c.paid: true})
		got := s.Road.Decimal() + " " + s.Food.Decimal()
		for _, d := range s.Days {
			got += fmt.Sprintf(" %s:%s", d.Why, d.Sum().Decimal())
		}
		if got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
	if d := at(1, "22:00", "09:00").Clean().Count(nil).Days; d[0].Day != mon.Plus(1) {
		t.Errorf("the money belongs to the day with more hours: %+v", d)
	}
	long := with(at(1, "", ""), func(t *Trip) { t.Until = sales.On(2027, 3, 20) }).Clean().Count(nil).Days
	if long[90-1].Why != Whole || long[90].Why != Months || long[len(long)-1].Rate != 0 {
		t.Errorf("after three months: %v %v", long[89], long[90])
	}
}
