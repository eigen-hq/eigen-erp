// Package sales is a quote, an invoice or its cancellation as a thing of its own: who, what, how
// much, by when. It knows no database and no page. Every number on paper, on the screen and in the
// e-invoice comes from Totals, never from a person and never from the model.
package sales

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/table"
)

// Kind is what a document is.
type Kind string

const (
	Quote   Kind = "quote"
	Invoice Kind = "invoice"
	// Cancellation takes a whole invoice back, line by line with the sign turned.
	Cancellation Kind = "cancellation"
)

// Step is where an invoice stands when a job is billed in several; empty for the usual one.
type Step string

const (
	// Part asks for money before the work is done (Abschlagsrechnung). Its tax is due once it is paid.
	Part Step = "part"
	// Final bills the whole work and takes off what was paid on the parts before it (Schlussrechnung).
	Final Step = "final"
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
	Qty   amount.Qty   `json:"qty" jsonschema:"left out: 1"`
	Unit  string       `json:"unit" jsonschema:"piece, hour, day, month, year, flat (a flat rate), km, m, m2, m3, kg, l, kwh or person"`
	Price amount.Cents `json:"price" jsonschema:"for one, without tax, in euros"`
	// Discount on this line.
	Discount amount.Rate `json:"discount,omitempty" jsonschema:"off this line, in per cent"`
	Vat      vat.Key     `json:"vat,omitempty"`
	// Optional is offered but not counted, on quotes only.
	Optional bool `json:"optional,omitempty" jsonschema:"offered but not counted, on quotes only"`
	// Bill is the company's own bill this line passes on. It stands nowhere on the paper.
	Bill int64 `json:"bill,omitempty" jsonschema:"on an invoice: the bill of ours that this line passes on to the customer, by its number; it then counts as billed on, and is free again when the line goes"`
}

// UnmarshalJSON reads it. Whoever names a price and no quantity means one.
func (l *Line) UnmarshalJSON(b []byte) error {
	type line Line
	x := line{Qty: amount.One}
	err := json.Unmarshal(b, &x)
	*l = Line(x)
	return err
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
	// Refers names the invoice a cancellation takes back, or the cancelled one an invoice stands in for.
	Refers     string `json:"refers,omitempty"`
	RefersDate Day    `json:"refersDate,omitzero"`
	// Order is the buyer's own order number.
	Order string `json:"order,omitempty"`
	// Paid is what was paid before the invoice was written.
	Paid amount.Cents `json:"paid,omitempty"`
	Step Step         `json:"step,omitempty"`
	// Before is what was paid on the parts a final invoice comes after.
	Before []Earlier `json:"before,omitempty"`
	// Down is what a quote asks for with the order, off the whole.
	Down amount.Rate `json:"down,omitempty"`
	// Sheet lists the hours of the invoice on a paper of their own that goes along: Days, or Names with who worked.
	Sheet string `json:"sheet,omitempty"`
	// With is what goes along with it.
	With []Enclosure `json:"with,omitempty"`
	// Given is what an invoice from another program came to, by its tax. It counts as it is.
	Given []Group `json:"given,omitempty"`
}

// How the hours go along.
const (
	Days  = "days"
	Names = "names"
)

// Enclosure is a file that goes along with a document.
type Enclosure struct {
	File int64  `json:"file"`
	Name string `json:"name"`
	// Made by the app when the paper went out, such as the list of hours.
	Made bool `json:"made,omitempty"`
}

// Earlier is a part invoice and what was paid on it, by its tax.
type Earlier struct {
	Number string  `json:"number"`
	Date   Day     `json:"date"`
	Groups []Group `json:"groups"`
	// Open: more was asked for than paid. The rest is in the final invoice.
	Open bool `json:"open,omitempty"`
}

// Net and Tax of it, and Gross for both.
func (e Earlier) Net() (sum amount.Cents) {
	for _, g := range e.Groups {
		sum += g.Net
	}
	return sum
}

func (e Earlier) Tax() (sum amount.Cents) {
	for _, g := range e.Groups {
		sum += g.Tax
	}
	return sum
}

func (e Earlier) Gross() amount.Cents { return e.Net() + e.Tax() }

// Own is what a document adds by itself, by its tax: a final invoice only what its parts did not bring yet.
func (d Doc) Own() []Group {
	out := slices.Clone(d.Totals().Groups)
	for _, e := range d.Before {
		for _, g := range e.Groups {
			i := slices.IndexFunc(out, func(x Group) bool { return x.Vat == g.Vat })
			if i < 0 {
				i, out = len(out), append(out, Group{Vat: g.Vat})
			}
			out[i].Net -= g.Net
			out[i].Tax -= g.Tax
		}
	}
	return slices.DeleteFunc(out, func(g Group) bool { return g.Net == 0 && g.Tax == 0 })
}

// Received is what a payment on this document means for its taxes: all of it, or each treatment's share.
func (d Doc) Received(sum amount.Cents) []Group {
	own := d.Own()
	_, gross := d.Totals().Own()
	if sum == gross || gross == 0 {
		return own
	}
	out := make([]Group, len(own))
	rest := sum
	for i, g := range own {
		part := rest
		if i < len(own)-1 {
			part = sum.Share(g.Net+g.Tax, gross)
		}
		rest -= part
		tax := part.Share(g.Tax, g.Net+g.Tax)
		out[i] = Group{Vat: g.Vat, Net: part - tax, Tax: tax}
	}
	return out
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
	// Before is what was paid on earlier parts, BeforeTax the tax in it.
	Before    amount.Cents `json:"before,omitempty" jsonschema:"what was paid on the part invoices before a final one, with tax"`
	BeforeTax amount.Cents `json:"beforeTax,omitempty"`
	// Due is what is left to pay.
	Due amount.Cents `json:"due"`
}

// Own is what a document adds by itself: a final invoice only what its parts did not bring yet.
func (t Totals) Own() (net, gross amount.Cents) {
	return t.Net - (t.Before - t.BeforeTax), t.Gross - t.Before
}

// Part is a part of the whole, named without tax and shared over its taxes.
func (t Totals) Part(net amount.Cents) []Group {
	out, rest := []Group{}, net
	for i, g := range t.Groups {
		part := rest
		if i < len(t.Groups)-1 {
			part = net.Share(g.Net, t.Net)
		}
		rest -= part
		if part != 0 {
			out = append(out, Group{Vat: g.Vat, Net: part, Tax: part.Percent(rate(g.Vat))})
		}
	}
	return out
}

// Ask is what a share of the whole comes to with tax, to the cent as its part invoice asks for it.
func (t Totals) Ask(share amount.Rate) (gross amount.Cents) {
	for _, g := range t.Part(t.Net.Percent(share)) {
		gross += g.Net + g.Tax
	}
	return gross
}

// Totals adds the document up the way EN 16931 does: lines rounded one by one, tax once per
// treatment on the sum of its lines.
func (d Doc) Totals() Totals {
	var t Totals
	if len(d.Given) > 0 {
		t.Groups = slices.Clone(d.Given)
		for _, g := range d.Given {
			t.Net += g.Net
			t.Tax += g.Tax
		}
		t.Gross = t.Net + t.Tax
		t.Due = t.Gross
		return t
	}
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
	for _, e := range d.Before {
		t.Before += e.Gross()
		t.BeforeTax += e.Tax()
	}
	t.Due = t.Gross - t.Before - d.Paid
	return t
}

func rate(k vat.Key) amount.Rate { t, _ := vat.Of(k); return t.Rate }

// Cancel is the document that takes an invoice back. The number and the day come later.
func Cancel(d Doc) Doc {
	c := d
	c.Kind, c.Number, c.Refers, c.RefersDate = Cancellation, "", d.Number, d.Date
	c.Date, c.Due, c.Early, c.Paid, c.Intro, c.Outro = Day{}, Day{}, Early{}, 0, "", ""
	c.Sheet, c.With = "", nil
	c.Lines = make([]Line, len(d.Lines))
	for i, l := range d.Lines {
		l.Qty = -l.Qty
		c.Lines[i] = l
	}
	c.Before = make([]Earlier, len(d.Before)) // they stand for themselves again
	for i, e := range d.Before {
		c.Before[i] = Earlier{Number: e.Number, Date: e.Date, Open: e.Open, Groups: make([]Group, len(e.Groups))}
		for j, g := range e.Groups {
			c.Before[i].Groups[j] = Group{Vat: g.Vat, Net: -g.Net, Tax: -g.Tax}
		}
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

// spelled is how others write the units, small and without dots and blanks.
var spelled = map[string][]string{
	"piece":  {"stk", "stck", "st", "stueck", "pc", "pcs", "ea", "each", "unit", "units", "einheit", "einheiten", "anzahl", "x", "c62"},
	"hour":   {"std", "stdn", "h", "hr", "hrs", "arbeitsstunde", "arbeitsstunden", "stündlich"},
	"day":    {"d", "tagessatz", "tagessätze", "manntag", "manntage", "personentag", "personentage", "pt"},
	"month":  {"mon", "mtl", "monatlich", "monthly"},
	"year":   {"jährlich", "yearly"},
	"flat":   {"pausch", "psch", "pauschale", "festpreis", "lumpsum", "fixed", "flat"},
	"km":     {"kilometer"},
	"m":      {"meter", "lfm", "lfdm", "laufmeter", "laufendermeter"},
	"m2":     {"qm", "sqm", "quadratmeter"},
	"m3":     {"cbm", "kubikmeter"},
	"kg":     {"kilo", "kilogramm", "kilogram"},
	"l":      {"ltr", "lt"},
	"kwh":    {"kilowattstunde", "kilowattstunden"},
	"person": {"pers", "pax", "teilnehmer", "teilnehmerin"},
}

// FindUnit reads a unit the way someone else wrote it: Stk., Std. or psch.
func FindUnit(said string) (Unit, bool) {
	s := strings.NewReplacer(".", "", " ", "", "\u00a0", "", "-", "").Replace(strings.ToLower(said))
	for _, u := range Units {
		if s == u.Key || s == strings.ToLower(u.Code) || slices.Contains(spelled[u.Key], s) {
			return u, true
		}
		for _, names := range []map[string]string{u.One, u.Many} {
			for _, n := range names {
				if s == strings.ReplaceAll(strings.ToLower(n), " ", "") {
					return u, true
				}
			}
		}
	}
	return Units[0], false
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

// Long writes the day as people say it, with the name of the month: papers have the short one.
func (d Day) Long(lang string) string {
	if d.IsZero() || lang == "en" {
		return d.Text(lang)
	}
	return strconv.Itoa(d.Day()) + ". " + MonthDE(d.Month()) + d.Format(" 2006")
}

// MonthDE is the German name of a month.
func MonthDE(m time.Month) string {
	return [...]string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}[m-1]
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
	if err != nil {
		v, err = saidDay(s)
	}
	*d = v
	return err
}

// twoWays is a day that is another one here than elsewhere: 3/4/2026.
var twoWays = regexp.MustCompile(`^(0?[1-9]|1[0-2])/(0?[1-9]|1[0-2])/`)

// saidDay reads a day as people and their AIs write it, 29.12.2026 or 29 December 2026, where it can mean only one.
func saidDay(s string) (Day, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return Day{time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)}, nil
	}
	_, number := strconv.Atoi(s)
	if g := twoWays.FindStringSubmatch(s); number != nil && (g == nil || g[1] == g[2]) {
		if day, ok := (table.Writing{}).Day(s); ok {
			return ParseDay(day)
		}
	}
	return Day{}, fmt.Errorf("%q is no exact day, write it as 2026-12-29", s)
}

// MarshalText and UnmarshalText let a day be a key or a query value.
func (d Day) MarshalText() ([]byte, error)  { return []byte(d.String()), nil }
func (d *Day) UnmarshalText(b []byte) error { v, err := ParseDay(string(b)); *d = v; return err }
