package outlook

import (
	"cmp"
	"slices"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// Move is money that went one way once: a bill, or a movement on the account.
type Move struct {
	Who string // the same for all from or to one side; below zero and above are two of them
	Day sales.Day
	Sum amount.Cents
}

// Series is what comes back again and again.
type Series struct {
	At     []int // the moves in it, by their place in the list, the oldest first
	Months int   // from one to the next: 1, 3, 6 or 12
}

// beat is how a series of so many months between two looks.
type beat struct {
	months, slack int // days it may come sooner or later
	least         int // moves it takes to believe it
}

var beats = []beat{{1, 6, 3}, {3, 10, 3}, {6, 14, 3}, {12, 21, 2}}

// Again finds what comes back every month, quarter, half year or year. Where one side gets money all the
// time, such as a shop, only what costs the same to the cent counts, or chance would find a series.
func Again(l []Move) []Series {
	by := map[string][]int{}
	var keys []string
	for i, m := range l {
		if m.Who == "" || m.Day.IsZero() || m.Sum == 0 {
			continue
		}
		who := m.Who
		if m.Sum < 0 {
			who += "-"
		}
		if by[who] == nil {
			keys = append(keys, who)
		}
		by[who] = append(by[who], i)
	}
	var out []Series
	for _, k := range keys {
		pool := by[k]
		slices.SortStableFunc(pool, func(a, b int) int { return l[a].Day.Compare(l[b].Day.Time) })
		if len(pool) <= crowd {
			out = append(out, series(l, pool)...)
			continue
		}
		var sums []amount.Cents
		same := map[amount.Cents][]int{}
		for _, i := range pool {
			if same[l[i].Sum] == nil {
				sums = append(sums, l[i].Sum)
			}
			same[l[i].Sum] = append(same[l[i].Sum], i)
		}
		for _, sum := range sums {
			if n := len(same[sum]); n < 5 || n > crowd {
				continue
			}
			for _, s := range series(l, same[sum]) {
				if n := len(s.At); n >= 5 && around(l, same[sum], s.At)*2 <= n*3 {
					out = append(out, s)
				}
			}
		}
	}
	return out
}

// crowd is how much may go to one side before it is a crowd: a shop, or the card machine.
const crowd = 200

func series(l []Move, pool []int) (out []Series) {
	pool = slices.Clone(pool)
	for _, b := range beats {
		for {
			s := longest(l, pool, b)
			if s == nil {
				break
			}
			out = append(out, Series{s, b.months})
			pool = slices.DeleteFunc(pool, func(i int) bool { return slices.Contains(s, i) })
		}
	}
	return out
}

func longest(l []Move, pool []int, b beat) []int {
	var best []int
	for from := range pool {
		if len(pool)-from <= len(best) {
			break
		}
		for _, exact := range []bool{false, true} {
			s := []int{pool[from]}
			for at := from; ; {
				if at = next(l, pool, at, b, exact); at < 0 {
					break
				}
				s = append(s, pool[at])
			}
			if len(s) > len(best) && believed(l, pool, s, b) {
				best = s
			}
		}
	}
	return best
}

// next is the move that follows one in the series, by its place in the pool. One may be missing in a
// monthly one: a bill nobody handed in.
func next(l []Move, pool []int, at int, b beat, exact bool) int {
	last := l[pool[at]]
	for skip := 1; skip == 1 || skip == 2 && b.months == 1; skip++ {
		due, best := Later(last.Day, skip*b.months), -1
		for i := at + 1; i < len(pool); i++ {
			m := l[pool[i]]
			if off := due.Until(m.Day); off > b.slack {
				break
			} else if off < -b.slack || exact && m.Sum != last.Sum || (m.Sum-last.Sum).Abs()*3 > max(m.Sum.Abs(), last.Sum.Abs()) {
				continue
			}
			if best < 0 || (m.Sum-last.Sum).Abs() < (l[pool[best]].Sum-last.Sum).Abs() {
				best = i
			}
		}
		if best >= 0 {
			return best
		}
	}
	return -1
}

func believed(l []Move, pool, s []int, b beat) bool {
	if len(s) < b.least {
		return false
	}
	near := around(l, pool, s)
	changes := 0
	for i := 1; i < len(s); i++ {
		if l[s[i]].Sum != l[s[i-1]].Sum {
			changes++
		}
	}
	if len(s) == 2 { // two are little to go by
		a, z := l[s[0]].Sum, l[s[1]].Sum
		return near <= 3 && (z-a).Abs()*7 <= z.Abs()
	}
	return near*2 <= len(s)*3 || changes < 2 && len(s) > 4+changes // several contracts with one side
}

// around counts what else there was while a series went on, the series with it.
func around(l []Move, pool, s []int) (n int) {
	first, last := l[s[0]].Day, l[s[len(s)-1]].Day
	for _, i := range pool {
		if !l[i].Day.Before(first.Time) && !l[i].Day.After(last.Time) {
			n++
		}
	}
	return n
}

// alike says whether two sums are the same but for rounding.
func alike(a, b amount.Cents) bool { return (a-b).Abs()*100 <= max(a.Abs(), b.Abs()) }

// Next is when the next one comes, and whether it should have been here by a day: then the series is over,
// or a bill is missing.
func (s Series) Next(l []Move, by sales.Day) (day sales.Day, over bool) {
	i := slices.IndexFunc(beats, func(b beat) bool { return b.months == s.Months })
	day = Later(l[s.At[len(s.At)-1]].Day, s.Months)
	return day, day.Until(by) > beats[i].slack+4
}

// Steady says whether the last ones cost the same.
func (s Series) Steady(l []Move) bool {
	n := len(s.At)
	return n < 2 || alike(l[s.At[n-1]].Sum, l[s.At[n-2]].Sum) || s.Changed(l) == n-1
}

// Changed is the place in the series from which on it costs something else than before, below one when there
// is none. What costs a little more or less every time, such as power, did not change.
func (s Series) Changed(l []Move) int {
	sum := func(i int) amount.Cents { return l[s.At[i]].Sum }
	for i := len(s.At) - 1; i > 0; i-- {
		if alike(sum(i), sum(i-1)) {
			continue
		}
		if i > 1 && !alike(sum(i-1), sum(i-2)) || i == 1 && s.Months < 12 || (sum(i)-sum(i-1)).Abs()*100 < 3*sum(i-1).Abs() {
			return 0
		}
		return i
	}
	return 0
}

// Usual is what one of the series costs: the last, or the middle of the last ones when each is different.
func (s Series) Usual(l []Move) amount.Cents {
	last := s.At[max(0, len(s.At)-3):]
	if s.Steady(l) || len(last) < 3 {
		return l[s.At[len(s.At)-1]].Sum
	}
	var sum amount.Cents
	for _, i := range last {
		sum += l[i].Sum
	}
	return amount.Cents(cmp.Or(int64(sum)/int64(len(last)), 1))
}

// Later is the same day some months later, the last one when the month is shorter.
func Later(d sales.Day, n int) sales.Day {
	first := sales.On(d.Year(), d.Month(), 1).AddDate(0, n, 0)
	last := first.AddDate(0, 1, -1).Day()
	return sales.On(first.Year(), first.Month(), min(d.Time.Day(), last))
}
