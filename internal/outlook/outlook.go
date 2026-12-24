// Package outlook shows how much money will be on the account in the next weeks. It only counts
// what is known: open invoices, open bills and what comes back every month.
package outlook

import (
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

// Regular finds what comes back every month in the movements of the account and says when it comes
// next: rent, wages, insurance, a customer on a contract. Known names people we have papers of; a
// paper says it better.
func Regular(entries []bank.Entry, today sales.Day, until sales.Day, known func(bank.Entry) bool) []Item {
	type row struct{ list []bank.Entry }
	by := map[string]*row{}
	var keys []string
	for _, e := range entries {
		if known != nil && known(e) || e.Name == "" && e.IBAN == "" {
			continue
		}
		who := e.IBAN
		if who == "" {
			who = strings.ToLower(e.Name)
		}
		if e.Sum < 0 {
			who += "-"
		}
		if by[who] == nil {
			by[who] = &row{}
			keys = append(keys, who)
		}
		by[who].list = append(by[who].list, e)
	}
	var out []Item
	for _, k := range keys {
		l := by[k].list
		sort.SliceStable(l, func(a, b int) bool { return l[a].Day.Before(l[b].Day.Time) })
		if len(l) < 3 {
			continue
		}
		l = l[max(0, len(l)-6):]
		steady := true
		for i := 1; i < len(l); i++ {
			gap := l[i-1].Day.Until(l[i].Day)
			change := (l[i].Sum - l[i-1].Sum).Abs()
			if gap < 26 || gap > 35 || change*5 > l[i].Sum.Abs() {
				steady = false
			}
		}
		last := l[len(l)-1]
		if !steady || last.Day.Until(today) > 40 {
			continue
		}
		for n := 1; ; n++ {
			d := month(last.Day, n)
			if d.After(until.Time) {
				break
			}
			if d.After(today.Plus(-5).Time) {
				out = append(out, Item{Day: d, Sum: last.Sum, Name: last.Name, Kind: "regular"})
			}
		}
	}
	return out
}

// month is the same day some months later, the last one when the month is shorter.
func month(d sales.Day, n int) sales.Day {
	first := sales.On(d.Year(), d.Month(), 1).AddDate(0, n, 0)
	last := first.AddDate(0, 1, -1).Day()
	return sales.On(first.Year(), first.Month(), min(d.Time.Day(), last))
}
