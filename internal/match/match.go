// Package match finds which invoice or bill a movement on the bank account pays. It is a rule, not
// a guess of a model: the same payment always finds the same paper, and it says why.
package match

import (
	"slices"
	"sort"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// Open is a paper that is not paid yet.
type Open struct {
	ID string
	// In: a customer pays us. Otherwise we pay.
	In bool
	// Numbers that name it: the invoice's, the customer's, the ID of our own transfer.
	Number, Customer, Ref string
	// Also are numbers of papers this one took the place of: a part in a final invoice, a cancelled one.
	Also []string
	// Lost was given up. It is meant only when the payment names it, or nothing else fits as well.
	Lost bool
	// Rest is what is left to pay, always positive.
	Rest amount.Cents
	// Early is the smaller sum that is enough until EarlyUntil.
	Early      amount.Cents
	EarlyUntil sales.Day
	Name       string
	IBANs      []string
	Date, Due  sales.Day
	// Currency and Printed are the sum on a paper that is not in euros. Rest is then only what it comes
	// to by an exchange rate, and Spread how far the bank may be from it.
	Currency string
	Printed  amount.Cents
	Spread   amount.Rate
	// Said is the day somebody said this was paid, in Rest. The movement that shows it is still to come.
	Said sales.Day
	// Cash: it is down as paid in cash. A movement that fits says it was not, and a person decides.
	Cash bool
}

// Part is how much of a payment goes to one paper. Early is what it left out for paying soon.
type Part struct {
	ID    string       `json:"id"`
	Sum   amount.Cents `json:"sum"`
	Early amount.Cents `json:"early,omitempty"`
}

// Hit is what was found. When it is sure it is booked at once, otherwise a person sees it as a
// suggestion.
type Hit struct {
	Parts []Part `json:"parts"`
	Sure  bool   `json:"sure"`
	// Why: number, transfer, person (the same person and sum), several, part, sum, currency (a paper
	// in another currency whose sum can be this one), cash (it is down as paid in cash).
	Why string `json:"why"`
}

const (
	// grace is how many days late a discount is still taken as meant.
	grace = 3
	// apart is how many days there can be between what somebody said and the movement.
	apart = 14
)

// near says whether a movement can be what somebody said was paid that day.
func (o Open) near(on sales.Day) bool {
	days := o.Said.Until(on)
	return max(days, -days) <= apart
}

// Find looks for what a movement pays.
func Find(e bank.Entry, open []Open) (Hit, bool) {
	in, sum := e.Sum > 0, e.Sum.Abs()
	if sum == 0 {
		return Hit{}, false
	}
	text := e.Text + " " + e.Ref
	var named, theirs, all, abroad, cash []Open
	for _, o := range open {
		if o.In != in || o.Rest <= 0 && o.Currency == "" {
			continue
		}
		if o.Currency != "" {
			abroad = append(abroad, o)
			continue
		}
		names := says(text, o.Number) || slices.ContainsFunc(o.Also, func(n string) bool { return says(text, n) })
		if !o.Said.IsZero() && !names && !o.near(e.Day) {
			continue
		}
		if o.Cash {
			if o.Rest == sum && (names || person(e, o)) {
				cash = append(cash, o)
			}
			continue
		}
		if o.Ref != "" && squeeze(o.Ref) == squeeze(e.Ref) && o.Rest == sum {
			return Hit{Parts: []Part{{ID: o.ID, Sum: sum}}, Sure: true, Why: "transfer"}, true
		}
		all = append(all, o)
		if names {
			named = append(named, o)
		}
		if person(e, o) {
			theirs = append(theirs, o)
		}
	}
	for _, l := range [][]Open{all, theirs} {
		sort.SliceStable(l, func(i, j int) bool {
			if l[i].Lost != l[j].Lost {
				return l[j].Lost
			}
			return l[i].Due.Before(l[j].Due.Time)
		})
	}

	if h, ok := find(e, sum, named, theirs, all, abroad); ok || len(cash) == 0 {
		return h, ok
	}
	return Hit{[]Part{{ID: cash[0].ID, Sum: sum}}, false, "cash"}, true
}

func find(e bank.Entry, sum amount.Cents, named, theirs, all, abroad []Open) (Hit, bool) {
	if len(named) > 0 {
		if p, ok := whole(named, sum, e.Day); ok {
			return Hit{p, true, "number"}, true
		}
		if len(named) == 1 && sum < named[0].Rest {
			return Hit{[]Part{{ID: named[0].ID, Sum: sum}}, person(e, named[0]), "part"}, true
		}
		// They named one invoice and paid several.
		if len(theirs) > 1 {
			if p, unique := subset(theirs, sum, e.Day); unique {
				return Hit{p, true, "several"}, true
			}
		}
		return Hit{}, false
	}
	if one, n := single(theirs, sum, e.Day); n > 0 {
		// The same person and the same sum twice: the older one, which is what they owe first.
		return Hit{[]Part{one}, n == 1 || alike(theirs, sum), "person"}, true
	}
	if len(theirs) > 1 {
		if p, unique := subset(theirs, sum, e.Day); unique {
			return Hit{p, true, "several"}, true
		} else if p != nil {
			return Hit{p, false, "several"}, true
		}
	}
	// Someone who owes us pays less than they owe: most likely a part of the oldest.
	if len(theirs) > 0 && e.Sum > 0 && !theirs[0].Lost && sum < theirs[0].Rest {
		return Hit{[]Part{{ID: theirs[0].ID, Sum: sum}}, false, "part"}, true
	}
	if h, ok := other(e, abroad); ok {
		return h, true
	}
	if one, n := single(all, sum, e.Day); n == 1 && len(theirs) == 0 {
		return Hit{[]Part{one}, false, "sum"}, true
	}
	return Hit{}, false
}

// A card pays on the day of the bill or a few days later, and some shops send the bill afterwards.
const (
	before = 5
	after  = 14
	// long is how much later it can still be meant, when a person says so.
	long = 60
)

// other finds the paper in another currency that a movement in euros pays. It pays it whole: what
// the bank took is what the paper cost.
func other(e bank.Entry, open []Open) (Hit, bool) {
	sum := e.Sum.Abs()
	type found struct {
		Open
		days        int
		sure, exact bool
	}
	var all []found
	for _, o := range open {
		days := o.Date.Until(e.Day)
		f := found{Open: o, days: max(days, -days)}
		near := (sum - o.Rest).Abs() <= o.Rest.Percent(o.Spread)
		f.exact = names(e.Text, o.Printed, o.Currency)
		soon := days >= -before && days <= after
		known := person(e, o) || says(e.Text+" "+e.Ref, o.Number)
		switch {
		case known && soon && (f.exact || near):
			f.sure = true
		case known && days >= -before && days <= long && (f.exact || near || o.Rest == 0):
		case f.exact && soon:
		default:
			continue
		}
		all = append(all, f)
	}
	if len(all) == 0 {
		return Hit{}, false
	}
	// When the bank names the sum, it is that one and not one that is merely near.
	if exact := slices.DeleteFunc(slices.Clone(all), func(f found) bool { return !f.exact }); len(exact) > 0 {
		all = exact
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].sure != all[j].sure {
			return all[i].sure
		}
		return all[i].days < all[j].days
	})
	best := all[0]
	if len(all) > 1 && all[1].sure && (all[1].Printed != best.Printed || all[1].Currency != best.Currency) {
		best.sure = false // two bills that are nearly the same: only a person can tell
	}
	return Hit{[]Part{{ID: best.ID, Sum: sum}}, best.sure, "currency"}, true
}

// names says whether a text names a sum in a currency: "USD 20.00" or "20,00 $".
func names(text string, sum amount.Cents, currency string) bool {
	sign := map[string]string{"USD": "$", "GBP": "£", "JPY": "¥"}[currency]
	if !strings.Contains(strings.ToUpper(text), currency) && (sign == "" || !strings.Contains(text, sign)) {
		return false
	}
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return (r < '0' || r > '9') && r != '.' && r != ',' }) {
		if c, err := amount.Parse(strings.Trim(w, ".,")); err == nil && c == sum {
			return true
		}
	}
	return false
}

// squeeze keeps letters and digits: "RE 2026-0042" and "re2026/0042" are the same number.
func squeeze(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'z' {
			return r
		}
		if r >= 'A' && r <= 'Z' {
			return r + 32
		}
		return -1
	}, s)
}

// says looks for a number in a text, however the bank or the customer spaced it: "RE 2026-0042",
// "2026 0042" and "2026-00 42" name 2026-0042, and 120260042 does not.
func says(text, number string) bool {
	n := squeeze(number)
	if len(n) < 3 {
		return false
	}
	text = strings.ToLower(text)
	for i := range len(text) {
		if text[i] != n[0] || i > 0 && digit(n[0]) && digit(text[i-1]) {
			continue
		}
		at := i
		for k := 0; k < len(n) && at < len(text); at++ {
			if text[at] == n[k] {
				if k++; k == len(n) && (at+1 == len(text) || !digit(text[at+1])) {
					return true
				}
			} else if squeeze(text[at:at+1]) != "" {
				break
			}
		}
	}
	return false
}

func digit(b byte) bool { return b >= '0' && b <= '9' }

func person(e bank.Entry, o Open) bool {
	for _, i := range o.IBANs {
		if e.IBAN != "" && i == e.IBAN {
			return true
		}
	}
	if o.Customer != "" && len(o.Customer) > 4 && says(e.Text, o.Customer) {
		return true
	}
	return expense.Same(e.Name, o.Name) || !o.In && expense.Same(e.Text, o.Name)
}

func (o Open) inTime(on sales.Day) bool {
	return o.Early > 0 && !on.After(o.EarlyUntil.Plus(grace).Time)
}

// fits says whether a sum pays a paper in full, with or without the discount for paying soon.
func fits(o Open, sum amount.Cents, on sales.Day) (Part, bool) {
	if o.Rest == sum {
		return Part{ID: o.ID, Sum: sum}, true
	}
	if o.inTime(on) && (sum-o.Early).Abs() <= 1 {
		return Part{ID: o.ID, Sum: sum, Early: o.Rest - sum}, true
	}
	return Part{}, false
}

func single(open []Open, sum amount.Cents, on sales.Day) (first Part, n int) {
	for _, o := range open {
		if p, ok := fits(o, sum, on); ok {
			if n == 0 {
				first = p
			}
			n++
		}
	}
	return first, n
}

func alike(open []Open, sum amount.Cents) bool {
	for _, o := range open {
		if o.Rest != sum && o.Early == sum {
			return false
		}
	}
	return true
}

// whole takes all of them when they add up to the sum.
func whole(open []Open, sum amount.Cents, on sales.Day) ([]Part, bool) {
	if p, n := single(open, sum, on); n > 0 && len(open) == 1 {
		return []Part{p}, true
	}
	var full, early amount.Cents
	for _, o := range open {
		full += o.Rest
		if o.inTime(on) {
			early += o.Early
		} else {
			early += o.Rest
		}
	}
	var out []Part
	switch {
	case full == sum:
		for _, o := range open {
			out = append(out, Part{ID: o.ID, Sum: o.Rest})
		}
	case (early - sum).Abs() <= 1:
		for _, o := range open {
			if o.inTime(on) {
				out = append(out, Part{ID: o.ID, Sum: o.Early, Early: o.Rest - o.Early})
			} else {
				out = append(out, Part{ID: o.ID, Sum: o.Rest})
			}
		}
	}
	return out, out != nil
}

// subset finds the papers of one customer that add up to the sum. It looks at the 16 oldest.
func subset(open []Open, sum amount.Cents, _ sales.Day) (parts []Part, unique bool) {
	open = open[:min(len(open), 16)]
	found := 0
	for mask := 1; mask < 1<<len(open); mask++ {
		var s amount.Cents
		for i, o := range open {
			if mask>>i&1 == 1 {
				s += o.Rest
			}
		}
		if s != sum {
			continue
		}
		if found++; found > 1 {
			return parts, false
		}
		for i, o := range open {
			if mask>>i&1 == 1 {
				parts = append(parts, Part{ID: o.ID, Sum: o.Rest})
			}
		}
	}
	return parts, found == 1
}
