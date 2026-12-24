// Package dunning says when an unpaid invoice deserves a word, how firm, and what the law lets us
// ask for on top.
package dunning

import (
	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// Step is one letter.
type Step struct {
	// After so many days past the day it was due, or past the letter before.
	After int `json:"after"`
	// Days the customer gets now.
	Days int `json:"days"`
	// Interest and the flat 40 € for companies are asked for.
	Interest bool `json:"interest,omitempty"`
	// Fee asked for on top.
	Fee amount.Cents `json:"fee,omitempty"`
}

// Usual is friendly first and firm last. A company can change it.
var Usual = []Step{{After: 4, Days: 7}, {After: 10, Days: 7}, {After: 10, Days: 7, Interest: true}}

// Next is the letter that is due today, counted from 1; ok is false while it is still too early or
// all have been sent. After the last one a person decides: a call, a lawyer, a court order.
func Next(steps []Step, due sales.Day, sent []sales.Day, today sales.Day) (level int, ok bool) {
	if len(sent) >= len(steps) || due.IsZero() {
		return 0, false
	}
	from := due
	if n := len(sent); n > 0 {
		from = sent[n-1].Plus(steps[n-1].Days)
		if from.Before(due.Time) {
			from = due
		}
	}
	wait := steps[len(sent)].After
	if len(sent) > 0 {
		wait -= steps[len(sent)-1].Days
	}
	return len(sent) + 1, from.Until(today) >= max(1, wait)
}

// base is the base rate of the Bundesbank (§ 247 BGB), in hundredths of a percent. It changes on
// 1 January and 1 July.
var base = []struct {
	from sales.Day
	rate amount.Rate
}{
	{sales.On(2023, 7, 1), 312}, {sales.On(2024, 1, 1), 362}, {sales.On(2024, 7, 1), 337}, {sales.On(2025, 1, 1), 227},
	{sales.On(2025, 7, 1), 127}, {sales.On(2026, 7, 1), 152}, {sales.On(2027, 1, 1), 202},
}

// BaseRate on a day.
func BaseRate(d sales.Day) amount.Rate {
	r := base[0].rate
	for _, b := range base {
		if !d.Before(b.from.Time) {
			r = b.rate
		}
	}
	return r
}

// LumpSum may be asked from a company that pays late (§ 288 Abs. 5 BGB).
const LumpSum amount.Cents = 4000

// Interest for paying late (§ 288 BGB): 9 points over the base rate from companies, 5 from people.
// It counts from the day after the due day.
func Interest(rest amount.Cents, due, today sales.Day, company bool) amount.Cents {
	points := amount.Rate(500)
	if company {
		points = 900
	}
	var sum int64 // cents times hundredths of a percent times days
	for d := due.Plus(1); !d.After(today.Time); d = d.Plus(1) {
		sum += int64(rest) * int64(BaseRate(d)+points)
	}
	return amount.Cents(amount.MulDiv(sum, 1, 365*10000))
}
