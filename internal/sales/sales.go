// Package sales is a quote, an invoice or its cancellation as a thing of its own: who, what, how
// much, by when. It knows no database and no page. Every number on paper, on the screen and in the
// e-invoice comes from Totals, never from a person and never from the model.
package sales

import (
	"sort"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/vat"
)

// Kind is what a document is.
type Kind string

const (
	Quote   Kind = "quote"
	Invoice Kind = "invoice"
	// Cancellation takes a whole invoice back, line by line with the sign turned.
	Cancellation Kind = "cancellation"
)

// Party is one side of a document, kept in it as it was on that day.
type Party struct {
	Name string `json:"name"`
	// Contact is the person it goes to, Extra a second line such as a department.
	Contact string `json:"contact,omitempty" jsonschema:"the person it goes to"`
	Extra   string `json:"extra,omitempty" jsonschema:"a second line, such as a department"`
	Street  string `json:"street,omitempty"`
	Zip     string `json:"zip,omitempty"`
	City    string `json:"city,omitempty"`
	Country string `json:"country,omitempty" jsonschema:"two letters, such as DE"`
	VatID   string `json:"vatId,omitempty"`
	Email   string `json:"email,omitempty"`
	Phone   string `json:"phone,omitempty"`
	// Number is the customer's number here.
	Number string `json:"number,omitempty" jsonschema:"the customer's number here; the app gives it"`
	// Reference is what the buyer wants to find on the invoice, for an authority its Leitweg-ID.
	Reference string `json:"reference,omitempty" jsonschema:"what the buyer wants to find on the invoice; for an authority its Leitweg-ID"`
}

// Seller is the company itself, with what the law wants on its letters.
type Seller struct {
	Party
	TaxNumber string `json:"taxNumber,omitempty"`
	// Register is court and number, such as "Amtsgericht Berlin (Charlottenburg), HRB 12345".
	Register  string `json:"register,omitempty" jsonschema:"court and number, such as Amtsgericht Berlin (Charlottenburg), HRB 12345"`
	Directors string `json:"directors,omitempty"`
	Website   string `json:"website,omitempty"`
	Bank      string `json:"bank,omitempty"`
	IBAN      string `json:"iban,omitempty"`
	BIC       string `json:"bic,omitempty"`
}

// Line is one position.
type Line struct {
	Title string `json:"title"`
	Text  string `json:"text,omitempty"`
	// Qty in thousandths, Unit one of Units.
	Qty   amount.Qty   `json:"qty"`
	Unit  string       `json:"unit" jsonschema:"piece, hour, day, month, year, flat (a flat rate), km, m, m2, m3, kg, l, kwh or person"`
	Price amount.Cents `json:"price" jsonschema:"for one, without tax, in euros"`
	// Discount on this line.
	Discount amount.Rate `json:"discount,omitempty" jsonschema:"off this line, in per cent"`
	Vat      vat.Key     `json:"vat,omitempty"`
	// Optional is offered but not counted, on quotes only.
	Optional bool `json:"optional,omitempty" jsonschema:"offered but not counted, on quotes only"`
}

// Net is what the line comes to, without tax.
func (l Line) Net() amount.Cents {
	n := l.Price.Times(l.Qty)
	return n - n.Percent(l.Discount)
}

// Doc is the document.
type Doc struct {
	Kind   Kind   `json:"kind"`
	Number string `json:"number,omitempty"`
	Lang   string `json:"lang"`
	Seller Seller `json:"seller"`
	Buyer  Party  `json:"buyer"`
	Date   Day    `json:"date"`
	// From and To say when the work was done; on a single day only From.
	From Day `json:"from,omitzero"`
	To   Day `json:"to,omitzero"`
	// Due is the day it has to be paid, on a quote the day it is good until.
	Due   Day    `json:"due,omitzero"`
	Title string `json:"title,omitempty"`
	Intro string `json:"intro,omitempty"`
	Outro string `json:"outro,omitempty"`
	Lines []Line `json:"lines"`
	Early Early  `json:"early,omitzero"`
	// Refers names the invoice a cancellation takes back.
	Refers     string `json:"refers,omitempty"`
	RefersDate Day    `json:"refersDate,omitzero"`
	// Order is the buyer's own order number.
	Order string `json:"order,omitempty"`
	// Paid is what was paid before the invoice was written.
	Paid amount.Cents `json:"paid,omitempty"`
}

// Early is a discount for paying soon (Skonto).
type Early struct {
	Rate amount.Rate `json:"rate,omitempty"`
	Days int         `json:"days,omitempty"`
}

// IsZero lets the encoder leave it out.
func (e Early) IsZero() bool { return e.Rate == 0 || e.Days == 0 }

// Group is the tax for one treatment.
type Group struct {
	Vat vat.Key      `json:"vat"`
	Net amount.Cents `json:"net"`
	Tax amount.Cents `json:"tax"`
}

// Totals is what a document comes to.
type Totals struct {
	Groups []Group      `json:"groups"`
	Net    amount.Cents `json:"net"`
	Tax    amount.Cents `json:"tax"`
	Gross  amount.Cents `json:"gross"`
	// Due is what is left to pay.
	Due amount.Cents `json:"due"`
}

// Totals adds the document up the way EN 16931 does: lines rounded one by one, tax once per
// treatment on the sum of its lines.
func (d Doc) Totals() Totals {
	var t Totals
	at := map[vat.Key]int{}
	for _, l := range d.Lines {
		if l.Optional {
			continue
		}
		i, seen := at[l.Vat]
		if !seen {
			i = len(t.Groups)
			at[l.Vat] = i
			t.Groups = append(t.Groups, Group{Vat: l.Vat})
		}
		t.Groups[i].Net += l.Net()
	}
	for i, g := range t.Groups {
		if tr, ok := vat.Of(g.Vat); ok {
			t.Groups[i].Tax = g.Net.Percent(tr.Rate)
		}
		t.Net += g.Net
		t.Tax += t.Groups[i].Tax
	}
	sort.SliceStable(t.Groups, func(i, j int) bool { return rate(t.Groups[i].Vat) > rate(t.Groups[j].Vat) })
	t.Gross = t.Net + t.Tax
	t.Due = t.Gross - d.Paid
	return t
}

func rate(k vat.Key) amount.Rate { t, _ := vat.Of(k); return t.Rate }

// Cancel is the document that takes an invoice back. The number and the day come later.
func Cancel(d Doc) Doc {
	c := d
	c.Kind, c.Number, c.Refers, c.RefersDate = Cancellation, "", d.Number, d.Date
	c.Date, c.Due, c.Early, c.Paid, c.Intro, c.Outro = Day{}, Day{}, Early{}, 0, "", ""
	c.Lines = make([]Line, len(d.Lines))
	for i, l := range d.Lines {
		l.Qty = -l.Qty
		c.Lines[i] = l
	}
	return c
}

// Unit is how a quantity is counted, with its code for the e-invoice (UN/ECE Rec. 20).
type Unit struct {
	Key, Code string
	One, Many map[string]string
}

func both(de, en string) map[string]string { return map[string]string{"de": de, "en": en} }

// Units is every unit people can choose.
var Units = []Unit{
	{"piece", "H87", both("Stück", "piece"), both("Stück", "pieces")},
	{"hour", "HUR", both("Stunde", "hour"), both("Stunden", "hours")},
	{"day", "DAY", both("Tag", "day"), both("Tage", "days")},
	{"month", "MON", both("Monat", "month"), both("Monate", "months")},
	{"year", "ANN", both("Jahr", "year"), both("Jahre", "years")},
	{"flat", "LS", both("pauschal", "flat rate"), both("pauschal", "flat rate")},
	{"km", "KMT", both("km", "km"), both("km", "km")},
	{"m", "MTR", both("m", "m"), both("m", "m")},
	{"m2", "MTK", both("m²", "m²"), both("m²", "m²")},
	{"m3", "MTQ", both("m³", "m³"), both("m³", "m³")},
	{"kg", "KGM", both("kg", "kg"), both("kg", "kg")},
	{"l", "LTR", both("Liter", "litre"), both("Liter", "litres")},
	{"kwh", "KWH", both("kWh", "kWh"), both("kWh", "kWh")},
	{"person", "IE", both("Person", "person"), both("Personen", "people")},
}

// UnitOf finds a unit, a piece when it is unknown.
func UnitOf(key string) Unit {
	for _, u := range Units {
		if u.Key == key {
			return u
		}
	}
	return Units[0]
}

// Day is a day without a time, as invoices know them.
type Day struct{ time.Time }

// On makes a day.
func On(y int, m time.Month, d int) Day { return Day{time.Date(y, m, d, 0, 0, 0, 0, time.UTC)} }

// DayOf is the day of a moment, in the place it is given in.
func DayOf(t time.Time) Day { y, m, d := t.Date(); return On(y, m, d) }

// ParseDay reads 2026-12-24; empty is no day.
func ParseDay(s string) (Day, error) {
	if s == "" {
		return Day{}, nil
	}
	t, err := time.Parse(time.DateOnly, s)
	return Day{t}, err
}

// Plus is so many days later.
func (d Day) Plus(days int) Day { return Day{d.AddDate(0, 0, days)} }

// Until counts the days to another day.
func (d Day) Until(o Day) int { return int(o.Sub(d.Time).Hours() / 24) }

func (d Day) String() string {
	if d.IsZero() {
		return ""
	}
	return d.Format(time.DateOnly)
}

// Text writes the day for a person.
func (d Day) Text(lang string) string {
	if d.IsZero() {
		return ""
	}
	if lang == "en" {
		return d.Format("2 January 2006")
	}
	return d.Format("02.01.2006")
}

// TextTo writes a span of days, naming the month or the year once when they are the same.
func (d Day) TextTo(to Day, lang string) string {
	y, m, _ := d.Date()
	y2, m2, _ := to.Date()
	first, sep := d.Text(lang), " – "
	switch {
	case lang == "en" && y == y2 && m == m2:
		first, sep = d.Format("2"), "–"
	case lang == "en" && y == y2:
		first = d.Format("2 January")
	case lang != "en" && y == y2:
		first = d.Format("02.01.")
	}
	return first + sep + to.Text(lang)
}

// MarshalJSON writes 2026-12-24.
func (d Day) MarshalJSON() ([]byte, error) { return []byte(`"` + d.String() + `"`), nil }

// UnmarshalJSON reads it.
func (d *Day) UnmarshalJSON(b []byte) error {
	s := string(b)
	if s == "null" {
		*d = Day{}
		return nil
	}
	if len(s) >= 2 {
		s = s[1 : len(s)-1]
	}
	v, err := ParseDay(s)
	*d = v
	return err
}

// MarshalText and UnmarshalText let a day be a key or a query value.
func (d Day) MarshalText() ([]byte, error)  { return []byte(d.String()), nil }
func (d *Day) UnmarshalText(b []byte) error { v, err := ParseDay(string(b)); *d = v; return err }
