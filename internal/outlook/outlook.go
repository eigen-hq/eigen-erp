// Package outlook shows how much money will be on the account in the next weeks. It only counts
// what is known: open invoices, open bills and what comes back again and again.
package outlook

import (
	"cmp"
	"sort"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// Item is money expected to move.
type Item struct {
	Day sales.Day `json:"day"`
	// Sum with its sign: in is positive.
	Sum  amount.Cents `json:"sum"`
	Name string       `json:"name"`
	// Kind: invoice, bill, regular, tax.
	Kind string `json:"kind"`
	ID   string `json:"id,omitempty"`
}

// Point is the balance at the end of a day.
type Point struct {
	Day sales.Day    `json:"day"`
	Sum amount.Cents `json:"sum"`
}

// Outlook is the picture.
type Outlook struct {
	Points []Point `json:"points"`
	Items  []Item  `json:"items"`
	// Low is the lowest point.
	Low Point `json:"low"`
}

// Look adds it up from today's balance for so many days. What should have moved already moves
// tomorrow.
func Look(today sales.Day, balance amount.Cents, days int, items []Item) Outlook {
	end := today.Plus(days)
	var keep []Item
	for _, i := range items {
		if !i.Day.After(today.Time) {
			i.Day = today.Plus(1)
		}
		if !i.Day.After(end.Time) {
			keep = append(keep, i)
		}
	}
	sort.SliceStable(keep, func(a, b int) bool { return keep[a].Day.Before(keep[b].Day.Time) })
	o := Outlook{Items: keep, Low: Point{today, balance}}
	n := 0
	for d := today; !d.After(end.Time); d = d.Plus(1) {
		for ; n < len(keep) && !keep[n].Day.After(d.Time); n++ {
			balance += keep[n].Sum
		}
		o.Points = append(o.Points, Point{d, balance})
		if balance < o.Low.Sum {
			o.Low = Point{d, balance}
		}
	}
	return o
}

// Regular finds what comes back in the movements of the account and says when it comes next: rent, wages,
// insurance, a customer on a contract. Known names people we have papers of; a paper says it better.
func Regular(entries []bank.Entry, today sales.Day, until sales.Day, known func(bank.Entry) bool) []Item {
	var l []Move
	var names []string
	for _, e := range entries {
		if known != nil && known(e) {
			continue
		}
		l, names = append(l, Move{cmp.Or(e.IBAN, strings.ToLower(e.Name)), e.Day, e.Sum}), append(names, e.Name)
	}
	var out []Item
	for _, s := range Again(l) {
		if _, over := s.Next(l, today); over {
			continue
		}
		last := s.At[len(s.At)-1]
		for n := s.Months; ; n += s.Months {
			d := Later(l[last].Day, n)
			if d.After(until.Time) {
				break
			}
			if d.After(today.Plus(-5).Time) {
				out = append(out, Item{Day: d, Sum: s.Usual(l), Name: names[last], Kind: "regular"})
			}
		}
	}
	return out
}
