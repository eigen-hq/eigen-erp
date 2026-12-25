package books

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
)

// How a company stands to the tax office changes from a day on, and what is reported stays as it was. So the
// books keep how it was before, and every look at a month sees the company as it was then.

// TaxWas is how the company stood up to a day.
type TaxWas struct {
	To    string `json:"to"`
	Small bool   `json:"small,omitempty"`
	Until string `json:"until,omitempty"`
	Every string `json:"every,omitempty"`
	Paid  bool   `json:"paid,omitempty"`
}

func (t Tax) was() TaxWas {
	return TaxWas{Small: t.Small, Until: t.Until, Every: t.Every, Paid: t.Paid}
}

func (t Tax) with(w TaxWas) Tax {
	t.Small, t.Until, t.Every, t.Paid = w.Small, w.Until, w.Every, w.Paid
	return t
}

// at is what held on a day, before the end of a small business is looked at.
func (t Tax) at(day string) Tax {
	if t.all != nil {
		t = *t.all
	}
	for _, w := range t.Past {
		if day <= w.To {
			return t.with(w)
		}
	}
	return t
}

// smallOn says whether a sale of a day is one without VAT.
func (t Tax) smallOn(day string) bool {
	if t = t.at(day); t.Until != "" {
		return day <= t.Until
	}
	return t.Small
}

// paidOn says whether the tax on what was done on a day is owed once the customer has paid.
func (t Tax) paidOn(day string) bool { return t.at(day).Paid }

// everPaid says whether that ever held.
func (t Tax) everPaid() bool {
	if t.all != nil {
		t = *t.all
	}
	return t.Paid || slices.ContainsFunc(t.Past, func(w TaxWas) bool { return w.Paid })
}

// on is the company as it stood, or will stand, to the tax office on a day.
func (c Company) on(day sales.Day) Company {
	all := c.Tax
	if all.all != nil {
		all = *all.all
	}
	c.Tax = all.at(day.String())
	c.Tax.Small, c.Tax.all = c.Tax.smallOn(day.String()), &all
	return c
}

// small are the stretches without VAT, each with its first and last day; the open ends are empty.
func (t Tax) smallSpans() (out [][2]string) {
	if t.all != nil {
		t = *t.all
	}
	from := ""
	for _, w := range append(slices.Clone(t.Past), t.was()) {
		to := w.To
		if w.Until != "" && (to == "" || w.Until < to) {
			to = w.Until
		}
		if (w.Small || w.Until != "") && (to == "" || from <= to) {
			out = append(out, [2]string{from, to})
		}
		from = after(w.To)
	}
	return out
}

func after(day string) string {
	d, _ := sales.ParseDay(day)
	if d.IsZero() {
		return ""
	}
	return d.Plus(1).String()
}

// from changes something from a day on, and leaves what was before. Without a day it was never otherwise.
func (t *Tax) from(day string, change func(*TaxWas)) {
	list := append(slices.Clone(t.Past), t.was())
	i := 0
	if day != "" {
		first, _ := sales.ParseDay(day)
		before := first.Plus(-1).String()
		if i = slices.IndexFunc(list, func(w TaxWas) bool { return w.To == "" || w.To >= day }); i == 0 || list[i-1].To != before {
			was := list[i]
			was.To = before
			list = slices.Insert(list, i, was)
			i++
		}
	}
	for ; i < len(list); i++ {
		change(&list[i])
	}
	// Two that say the same are one. The end of a small business that is over says no more than none.
	says := func(w TaxWas, first string) TaxWas {
		if w.To = ""; w.Until != "" {
			if w.Small = first <= w.Until; !w.Small {
				w.Until = ""
			}
		}
		return w
	}
	out := list[:1:1]
	for _, w := range list[1:] {
		if last := &out[len(out)-1]; says(*last, after(last.To)) == says(w, after(last.To)) {
			last.To = w.To
			continue
		}
		out = append(out, w)
	}
	last := len(out) - 1
	*t = t.with(out[last])
	t.Past = slices.Clone(out[:last])
}

// begins is the first day of what holds last; empty: it always held.
func (t Tax) begins() string {
	if len(t.Past) == 0 {
		return ""
	}
	return after(t.Past[len(t.Past)-1].To)
}

// keepPast gives a change to how the tax works its first day: what was reported stays. How often it is
// reported holds for whole years (§ 18 Abs. 2 UStG), and one becomes a small business with a new year.
func (b *Books) keepPast(ctx context.Context, old Company, c *Company, said map[string]any) error {
	was, now := old.Tax, c.Tax
	c.Tax = was
	c.Tax.Usual, c.Tax.Later, c.Tax.Land, c.Tax.Office, c.Tax.Earlier, c.Tax.From = now.Usual, now.Later, now.Land, now.Office, now.Earlier, ""
	if said["small"] == nil && said["until"] == nil && now.Every == was.Every && now.Paid == was.Paid {
		return nil
	}
	last, err := store.One[string](ctx, b.DB, `SELECT coalesce(max(last),'') FROM vat_return WHERE period NOT LIKE '%-advance'`)
	if err != nil {
		return err
	}
	end, _ := sales.ParseDay(last)
	if d, err := sales.ParseDay(now.From); err != nil || last != "" && !d.IsZero() && !d.After(end.Time) {
		return fault.New(409, "reported-already", "Bis zum "+end.Long("de")+" ist die Umsatzsteuer schon gemeldet. | Was gemeldet ist, bleibt, wie es war. | Nimm einen Tag danach.", "The VAT is reported up to "+end.Text("en")+" already. | What is reported stays as it was. | Take a day after that.")
	}
	next := after(last)
	year := next
	if last != "" && !(end.Month() == time.December && end.Day() == 31) {
		year = sales.On(end.Year()+1, time.January, 1).String()
	}
	settled, today := was.Small && was.Until == "", was.smallOn(b.Today().String())
	switch {
	case said["until"] != nil:
		c.Tax.from(c.Tax.begins(), func(w *TaxWas) { w.Small, w.Until = true, now.Until })
	case said["small"] == nil || now.Small == settled:
	case now.Small == today && now.From == "": // what was settled ahead does not come after all
		c.Tax.from(c.Tax.begins(), func(w *TaxWas) { w.Small, w.Until = now.Small, "" })
	default:
		day := now.From
		if day == "" {
			// Papers went out the other way: only a person knows from when on it changes.
			n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM document WHERE kind='invoice' AND issued_at<>'' AND brought=0`)
			switch {
			case err != nil:
				return err
			case n > 0 && now.Small:
				return fault.New(409, "small-from-when", "Ab wann seid ihr Kleinunternehmer? | Es sind schon Rechnungen hinausgegangen, und die bleiben, wie sie sind. | Nenn mir den ersten Tag ohne Umsatzsteuer. Meist ist es der 1. Januar.", "From when on are you a small business? | Invoices have gone out already, and those stay as they are. | Tell me the first day without VAT. Mostly it is 1 January.")
			case n > 0:
				return fault.New(409, "small-until-when", "Ab wann berechnet ihr Umsatzsteuer? | Es sind schon Rechnungen ohne Umsatzsteuer hinausgegangen, und die bleiben, wie sie sind. | Nenn mir den ersten Tag mit Umsatzsteuer.", "From when on do you charge VAT? | Invoices without VAT have gone out already, and those stay as they are. | Tell me the first day with VAT.").Then("leaveSmallBusiness")
			}
			if day = next; now.Small {
				day = year
			}
		}
		c.Tax.from(day, func(w *TaxWas) { w.Small, w.Until = now.Small, "" })
	}
	every := now.Every
	if every == was.Every {
		every = "" // nothing was said about it
	}
	if s := c.Tax; s.Small && s.Until == "" {
		every = "never" // it reports only what it owes for others
	} else if s.Every == "never" && was.Small && every == "" {
		every = "quarter" // what the law starts with, the tax office says when it wants another
	}
	if every != "" && every != c.Tax.Every {
		day := cmp.Or(now.From, year)
		if last != "" && was.smallOn(last) {
			day = cmp.Or(now.From, next)
		}
		if c.Tax.Small || was.Small {
			day = c.Tax.begins()
		}
		c.Tax.from(day, func(w *TaxWas) { w.Every = every })
	}
	if now.Paid != was.Paid {
		c.Tax.from(cmp.Or(now.From, next), func(w *TaxWas) { w.Paid = now.Paid })
	}
	return nil
}

// TaxNext is what is settled about the tax and has not begun yet.
type TaxNext struct {
	From  string `json:"from" jsonschema:"the first day it counts"`
	Small bool   `json:"small" jsonschema:"a small business without VAT from then on"`
	Every string `json:"every" jsonschema:"how often VAT is reported from then on"`
	Paid  bool   `json:"paid" jsonschema:"VAT is owed once customers have paid, from then on"`
}

// taxNext is the change that comes next, if one is settled.
func (c Company) taxNext(today sales.Day) *TaxNext {
	t := c.Tax
	if t.all != nil {
		t = *t.all
	}
	day := ""
	for _, w := range t.Past {
		if w.To >= today.String() {
			day = after(w.To)
			break
		}
	}
	if until := t.at(today.String()).Until; until >= today.String() && (day == "" || after(until) < day) {
		day = after(until)
	}
	if day == "" {
		return nil
	}
	d, _ := sales.ParseDay(day)
	n := c.on(d).Tax
	return &TaxNext{From: day, Small: n.Small, Every: n.Every, Paid: n.Paid}
}
