package paper

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

//go:embed hours.html
var hoursHTML string

var hoursPage = template.Must(template.New("hours").Parse(hoursHTML))

// Hours lists the time an invoice bills, for the customer to look over.
type Hours struct {
	Doc  sales.Doc // the invoice it goes along with
	Time []Time
}

// Time is one entry of it.
type Time struct {
	Day             sales.Day
	What, Note, Who string
	Minutes         int
}

// HoursName is what the list of hours is called.
func HoursName(lang string) string { return wordsFor(lang).HoursList }

// PDF writes the list in the look of the company's letters. Who worked stands on it only where the invoice says so.
func (h Hours) PDF(look Look) ([]byte, error) {
	d, w := h.Doc, wordsFor(h.Doc.Lang)
	type row struct{ Day, What, Note, Who, Hours string }
	v := struct {
		Page
		Names bool
		Rows  []row
	}{Page: view(d, look), Names: d.Sheet == sales.Names}
	if v.Name = w.HoursList; d.Number != "" {
		v.Name = fmt.Sprintf(w.HoursFor, w.name(d.Kind, d.Step)+" "+d.Number)
	}
	v.Sums, v.Total = nil, Field{}
	said := func(minutes int) string { // as the invoice counts them
		return amount.Group(amount.Qty(amount.MulDiv(int64(minutes), 1000, 60)).Decimal(), d.Lang)
	}
	var last sales.Day
	var kinds []string
	all, by := 0, map[string]int{}
	for _, t := range h.Time {
		r := row{What: t.What, Note: t.Note, Who: t.Who, Hours: amount.Group(amount.Cents(amount.MulDiv(int64(t.Minutes), 100, 60)).Decimal(), d.Lang)}
		if t.Day != last {
			r.Day, last = t.Day.Text(d.Lang), t.Day
		}
		if _, seen := by[t.What]; !seen {
			kinds = append(kinds, t.What)
		}
		by[t.What] += t.Minutes
		all += t.Minutes
		v.Rows = append(v.Rows, r)
	}
	if len(kinds) > 1 {
		for _, k := range kinds {
			label := k
			if label == "" {
				label = w.Other
			}
			v.Sums = append(v.Sums, Field{label, said(by[k])})
		}
	}
	v.Total = Field{w.HoursAll, said(all)}
	var html bytes.Buffer
	if err := hoursPage.Execute(&html, v); err != nil {
		return nil, err
	}
	return render(html.String(), look, v.Name, d.Seller.Name, d.Lang, d.Date.Time, nil)
}
