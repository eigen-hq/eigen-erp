// Package trip knows what someone gets back for a trip they made for the company: money for the
// kilometres with their own vehicle, and for eating away from home.
package trip

import (
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// Rates are the sums a company pays back without tax for a trip inside Germany.
type Rates struct {
	// Since is the first day they hold for.
	Since sales.Day
	// Car and Motorcycle for each kilometre with the traveller's own; Motorcycle is every other motor
	// vehicle, a scooter too.
	Car, Motorcycle amount.Cents
	// Whole for a day of 24 hours away, Part for the day someone leaves or comes back, and for a day
	// of more than eight hours without a night away.
	Whole, Part amount.Cents
}

// rates, the latest first. A new year with new sums is one line more here.
//
// Kilometres: § 9 Abs. 1 Satz 3 Nr. 4a EStG with § 5 BRKG, 0.30 and 0.20 euros. Meals: § 9 Abs. 4a
// EStG, 28 and 14 euros. Checked in December 2026 for 2026 and 2027:
// https://www.gesetze-im-internet.de/estg/__9.html and
// https://www.etl.de/aktuelles/fahrtkosten-bei-dienstreisen-2026/
var rates = []Rates{
	{Since: sales.On(2020, 1, 1), Car: 30, Motorcycle: 20, Whole: 2800, Part: 1400},
}

// RatesOn are those that hold on a day.
func RatesOn(d sales.Day) Rates {
	for _, r := range rates {
		if !d.Before(r.Since.Time) {
			return r
		}
	}
	return rates[len(rates)-1]
}

// A meal somebody else paid takes away this much of the sum for a whole day (§ 9 Abs. 4a Satz 8 EStG).
const (
	breakfast amount.Rate = 2000
	mainMeal  amount.Rate = 4000
)

// longDay is the time away from which a day without a night away counts.
const longDay = 8 * time.Hour

// Vehicle is what somebody drove with.
type Vehicle string

const (
	Car        Vehicle = "car"
	Motorcycle Vehicle = "motorcycle"
	// Other gives no money for kilometres: the train, a car of the company, a bicycle, a lift.
	Other Vehicle = "other"
)

// Meals are those of one day that the traveller did not pay.
type Meals struct {
	Day       sales.Day `json:"day"`
	Breakfast bool      `json:"breakfast,omitempty"`
	Lunch     bool      `json:"lunch,omitempty"`
	Dinner    bool      `json:"dinner,omitempty"`
}

// Trip is what the traveller says about it.
type Trip struct {
	Where   string    `json:"where,omitempty" jsonschema:"the place, such as Bonn"`
	Purpose string    `json:"purpose,omitempty" jsonschema:"what for and with whom, in a few words"`
	From    sales.Day `json:"from,omitzero" jsonschema:"the day they left"`
	Until   sales.Day `json:"until,omitzero" jsonschema:"the day they came back; left out for a trip of one day"`
	Leave   string    `json:"leave,omitempty" jsonschema:"when they left home or work, such as 07:00; a trip of one day needs both times for the meal allowance"`
	Back    string    `json:"back,omitempty" jsonschema:"when they were back, such as 18:00"`
	// Awake: on the way or at work through the night. Two days then count as one.
	Awake   bool       `json:"awake,omitempty" jsonschema:"only for a trip through one night: they slept nowhere, so both days count as one"`
	Km      amount.Qty `json:"km,omitempty" jsonschema:"kilometres driven in their own vehicle, there and back together"`
	Vehicle Vehicle    `json:"vehicle,omitempty" jsonschema:"their own car or motorcycle (a scooter too), or other: train, company car, bicycle, a lift; other gives no money for kilometres"`
	Meals   []Meals    `json:"meals,omitempty" jsonschema:"meals they did not pay themselves, day by day: the company or a host paid, or breakfast was on the hotel bill"`
	Country string     `json:"country,omitempty" jsonschema:"two letters; left out for Germany"`
	// Whole and Part are the sums for another country. The tax office has a list with one for each.
	Whole amount.Cents `json:"whole,omitempty" jsonschema:"only abroad: the meal allowance of that country for a whole day, from the list of the ministry of finance. Never guess it: leave it out and say it is missing"`
	Part  amount.Cents `json:"part,omitempty" jsonschema:"only abroad: the same for the day of leaving and coming back"`
}

// Abroad says whether it went to another country.
func (t Trip) Abroad() bool { return t.Country != "" && t.Country != "DE" }

// Why a day counts as it does.
type Why string

const (
	Whole   Why = "whole"    // 24 hours away
	Edge    Why = "edge"     // the day of leaving or coming back
	Long    Why = "long"     // more than eight hours
	Night   Why = "night"    // through the night, on the day with more hours
	Short   Why = "short"    // eight hours or less
	NoTimes Why = "no-times" // nobody said when
	Before  Why = "before"   // another trip has the money for this day already
	Months  Why = "months"   // more than three months at the same place
	NoRate  Why = "no-rate"  // abroad, and nobody entered the sum of that country
)

// Day is one day of a trip.
type Day struct {
	Day sales.Day `json:"day"`
	Why Why       `json:"why" jsonschema:"whole: 24 hours away; edge: left or came back; long: over 8 hours; night: through the night; none for short: 8 hours or less, no-times: times missing, before: another trip has it, months: over three months there, no-rate: the country's sum is missing"`
	// Rate is the sum of the day, Cut what the meals somebody else paid take away.
	Rate amount.Cents `json:"rate"`
	Cut  amount.Cents `json:"cut,omitempty" jsonschema:"for meals somebody else paid"`
}

// Sum is what is left of the day.
func (d Day) Sum() amount.Cents { return d.Rate - d.Cut }

// Sums is what the traveller gets back.
type Sums struct {
	PerKm amount.Cents `json:"perKm,omitempty"`
	Road  amount.Cents `json:"road" jsonschema:"for the kilometres"`
	Days  []Day        `json:"days"`
	Food  amount.Cents `json:"food" jsonschema:"for eating away from home"`
}

// Total is all of it.
func (s Sums) Total() amount.Cents { return s.Road + s.Food }

// Clean puts in what follows by itself: a trip without an end is one of a day, and who is back at an
// earlier hour than they left was away through the night.
func (t Trip) Clean() Trip {
	if t.Until.IsZero() {
		t.Until = t.From
		leave, ok := Clock(t.Leave)
		back, ok2 := Clock(t.Back)
		if ok && ok2 && back < leave {
			t.Until, t.Awake = t.From.Plus(1), true
		}
	}
	if t.From.Until(t.Until) != 1 {
		t.Awake = false
	}
	if t.Km == 0 {
		t.Vehicle = ""
	} else if t.Vehicle == "" {
		t.Vehicle = Car
	}
	if !t.Abroad() {
		t.Country, t.Whole, t.Part = "", 0, 0
	}
	var meals []Meals
	for _, m := range t.Meals {
		if (m.Breakfast || m.Lunch || m.Dinner) && !m.Day.Before(t.From.Time) && !m.Day.After(t.Until.Time) {
			meals = append(meals, m)
		}
	}
	t.Meals = meals
	return t
}

// Count works out the money. paid are days for which another trip of the same person has the sum for
// meals already: a day counts once.
func (t Trip) Count(paid map[string]bool) Sums {
	r := RatesOn(t.From)
	var out Sums
	switch t.Vehicle {
	case Car:
		out.PerKm = r.Car
	case Motorcycle:
		out.PerKm = r.Motorcycle
	}
	out.Road = out.PerKm.Times(t.Km)
	leave, ok := Clock(t.Leave)
	back, ok2 := Clock(t.Back)
	times := ok && ok2
	night := -1 // the day that stands for both when nobody slept
	if t.Awake {
		night = 0
		if times && back > 24*time.Hour-leave {
			night = 1
		}
	}
	last := t.From.Until(t.Until)
	for i := 0; i <= last; i++ {
		d := Day{Day: t.From.Plus(i)}
		r := RatesOn(d.Day)
		whole, part := r.Whole, r.Part
		if t.Abroad() {
			whole, part = t.Whole, t.Part
		}
		switch {
		case night >= 0 && i != night:
			continue
		case last == 0 && times && back-leave > longDay:
			d.Why, d.Rate = Long, part
		case night >= 0 && times && 24*time.Hour-leave+back > longDay:
			d.Why, d.Rate = Night, part
		case last == 0 || night >= 0:
			d.Why = Short
			if !times {
				d.Why = NoTimes
			}
		case i == 0 || i == last:
			d.Why, d.Rate = Edge, part
		default:
			d.Why, d.Rate = Whole, whole
		}
		switch {
		case d.Why == Short || d.Why == NoTimes:
		case paid[d.Day.String()]:
			d.Why, d.Rate = Before, 0
		case !d.Day.Before(t.From.AddDate(0, 3, 0)):
			d.Why, d.Rate = Months, 0
		case t.Abroad() && whole == 0 && part == 0:
			d.Why = NoRate
		}
		for _, m := range t.Meals {
			if !m.Day.Equal(d.Day.Time) {
				continue
			}
			if m.Breakfast {
				d.Cut += whole.Percent(breakfast)
			}
			if m.Lunch {
				d.Cut += whole.Percent(mainMeal)
			}
			if m.Dinner {
				d.Cut += whole.Percent(mainMeal)
			}
		}
		d.Cut = min(d.Cut, d.Rate)
		out.Food += d.Sum()
		out.Days = append(out.Days, d)
	}
	return out
}

// Clock reads a time of day, 07:30.
func Clock(s string) (time.Duration, bool) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, false
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute, true
}
