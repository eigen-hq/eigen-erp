package vat

import (
	"slices"

	"github.com/eigen-hq/eigen-erp/internal/amount"
)

// Box is a field of the advance return, by the number printed beside it (Kennzahl). The numbers are those of
// the form USt 1 A for 2026 and 2027.
type Box string

// The fields a small company needs. Money in stands without tax, tax that comes back as tax.
const (
	SoldFull      Box = "81"
	SoldReduced   Box = "86"
	SoldZero      Box = "87"
	SoldEUGoods   Box = "41"
	SoldExport    Box = "43"
	SoldExempt    Box = "48"
	BoughtEUGoods Box = "89"
	BoughtEU      Box = "46" // a service from another EU country; its tax goes into 47
	BoughtReverse Box = "84" // every other purchase we owe the tax for; its tax goes into 85
	SoldReverse   Box = "60"
	SoldEUService Box = "21"
	SoldAbroad    Box = "45"
	Back          Box = "66"
	BackEUGoods   Box = "61"
	BackImport    Box = "62"
	BackReverse   Box = "67"
	// GivenUp repeats what is taken off above because it will never be paid.
	GivenUp Box = "50"
	// Ahead takes off what was paid in advance for the whole year; it has a form of its own, with the field
	// AheadSum (USt 1 H).
	Ahead    Box = "39"
	AheadSum Box = "38"
	// Due is what is left to pay, below zero what comes back.
	Due Box = "83"
)

// kind says what is written into a field.
type kind int

const (
	base    kind = iota // whole euros, the form knows the rate
	pair                // whole euros, and the tax in a field beside it
	taxOnly             // tax we get back
)

type field struct {
	box  Box
	kind kind
	rate amount.Rate
	// beside is the number of the field for the tax.
	beside Box
	name   map[string]string
}

// fields in the order of the form.
var fields = []field{
	{SoldFull, base, 1900, "", both("Umsätze zu 19 %", "Sales at 19%")},
	{SoldReduced, base, 700, "", both("Umsätze zu 7 %", "Sales at 7%")},
	{SoldZero, base, 0, "", both("Umsätze zu 0 % (Photovoltaik)", "Sales at 0% (photovoltaics)")},
	{SoldEUGoods, base, 0, "", both("Waren an Firmen in der EU", "Goods to companies in the EU")},
	{SoldExport, base, 0, "", both("Ausfuhr und andere steuerfreie Umsätze mit Vorsteuerabzug", "Exports and other exempt sales with input tax")},
	{SoldExempt, base, 0, "", both("Steuerfreie Umsätze ohne Vorsteuerabzug", "Exempt sales without input tax")},
	{BoughtEUGoods, base, 1900, "", both("Waren aus der EU zu 19 %", "Goods from the EU at 19%")},
	{BoughtEU, pair, 1900, "47", both("Leistungen von Firmen aus der EU, für die ihr die Steuer schuldet", "Services from companies in the EU that you owe the tax for")},
	{BoughtReverse, pair, 1900, "85", both("Andere Leistungen, für die ihr die Steuer schuldet", "Other services that you owe the tax for")},
	{SoldReverse, base, 0, "", both("Umsätze, für die der Kunde die Steuer schuldet", "Sales the customer owes the tax for")},
	{SoldEUService, base, 0, "", both("Leistungen an Firmen in der EU", "Services to companies in the EU")},
	{SoldAbroad, base, 0, "", both("Übrige Umsätze mit Leistungsort im Ausland", "Other sales that are taxed abroad")},
	{Back, taxOnly, 0, "", both("Vorsteuer aus Rechnungen", "Input tax from bills")},
	{BackEUGoods, taxOnly, 0, "", both("Vorsteuer aus Waren aus der EU", "Input tax on goods from the EU")},
	{BackImport, taxOnly, 0, "", both("Einfuhrumsatzsteuer, die der Zoll genommen hat", "Import VAT that customs took")},
	{BackReverse, taxOnly, 0, "", both("Vorsteuer aus Leistungen, für die ihr die Steuer schuldet", "Input tax on services that you owe the tax for")},
	{GivenUp, base, 0, "", both("Davon weniger, weil Rechnungen nie bezahlt werden", "Of that, less because invoices will never be paid")},
	{Ahead, taxOnly, 0, "", both("Sondervorauszahlung, die ihr schon gezahlt habt", "Special advance that you have paid already")},
}

// An Amount is something that counts for a return: a sale, a purchase, or what was taken off one later.
// Tax we get back stands below zero, so the sum over all is what is owed.
type Amount struct {
	Box Box
	Net amount.Cents
	Tax amount.Cents
}

// A Line is a field as it is typed into the form.
type Line struct {
	Box  Box    `json:"box" jsonschema:"the number of the field on the form (Kennzahl)"`
	Name string `json:"name"`
	// Base is in whole euros, as the form wants it.
	Base amount.Cents `json:"base,omitempty" jsonschema:"what goes into the field, in whole euros without tax; missing for fields that take tax"`
	Tax  amount.Cents `json:"tax,omitempty" jsonschema:"the tax: what goes into the field itself where there is no base, into taxBox where there is one, and else what the form works out by itself"`
	// TaxBox is the field for the tax, where the form does not work it out by itself.
	TaxBox Box `json:"taxBox,omitempty" jsonschema:"the number of the field the tax goes into, where it has one of its own"`
}

// Fill writes the form: its lines in their order, and what is to be paid. The form takes whole euros and
// works out the tax from those, so the sum differs from the books by cents.
func Fill(list []Amount, lang string) (lines []Line, due amount.Cents) {
	net, tax := map[Box]amount.Cents{}, map[Box]amount.Cents{}
	for _, a := range list {
		net[a.Box] += a.Net
		tax[a.Box] += a.Tax
	}
	lines = []Line{}
	for _, f := range fields {
		l := Line{Box: f.box, Name: Text(f.name, lang)}
		switch f.kind {
		case taxOnly:
			l.Tax = -tax[f.box]
			due -= l.Tax
		case pair:
			l.Base, l.Tax, l.TaxBox = whole(net[f.box]), tax[f.box], f.beside
			due += l.Tax
		default:
			l.Base = whole(net[f.box])
			l.Tax = l.Base.Percent(f.rate)
			due += l.Tax
		}
		if l.Base != 0 || l.Tax != 0 {
			lines = append(lines, l)
		}
	}
	return lines, due
}

// whole leaves the cents out, towards zero.
func whole(c amount.Cents) amount.Cents { return c / 100 * 100 }

// SoldAs is the field a sale goes into.
func SoldAs(k Key) Box {
	switch k {
	case Full:
		return SoldFull
	case Reduced:
		return SoldReduced
	case Zero:
		return SoldZero
	case Reverse:
		return SoldReverse
	case EUService:
		return SoldEUService
	case EUGoods:
		return SoldEUGoods
	case Export:
		return SoldExport
	case Abroad:
		return SoldAbroad
	}
	return SoldExempt
}

// Known says whether there is such a field.
func (b Box) Known() bool {
	return slices.ContainsFunc(fields, func(f field) bool { return f.box == b })
}
