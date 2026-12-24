// Package salestest holds the documents the tests of several packages look at: one of every kind
// a small company writes.
package salestest

import (
	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
)

// Plain is the usual invoice: work and a thing, two rates, a discount.
func Plain() sales.Doc {
	return sales.Doc{
		Kind: sales.Invoice, Number: "2026-0042", Lang: "de", Date: sales.On(2026, 12, 24), Due: sales.On(2027, 1, 7), From: sales.On(2026, 12, 1), To: sales.On(2026, 12, 23),
		Title: "Neue Webseite, Dezember",
		Intro: "vielen Dank für die gute Zusammenarbeit. Für unsere Arbeit im Dezember berechnen wir:",
		Seller: sales.Seller{Party: sales.Party{Name: "Studio Nord GmbH", Contact: "Jana Petersen", Street: "Hafenstraße 5", Zip: "20457", City: "Hamburg", Country: "DE", VatID: "DE136695976",
			Email: "rechnung@studio-nord.example", Phone: "+49 40 1234567"},
			IBAN: "DE02120300000000202051", BIC: "BYLADEM1001", Bank: "DKB", Register: "Amtsgericht Hamburg, HRB 12345", Directors: "Geschäftsführerin: Jana Petersen",
			TaxNumber: "27/123/45678", Website: "studio-nord.example"},
		Buyer: sales.Party{Name: "Bäckerei Müller GmbH", Contact: "Sabine Müller", Street: "Marktplatz 1", Zip: "10115", City: "Berlin", Country: "DE", Email: "buero@mueller.example", Number: "10001"},
		Lines: []sales.Line{
			{Title: "Gestaltung der neuen Webseite", Text: "Startseite, Sortiment und Filialen, zwei Runden Korrektur", Qty: 12500, Unit: "hour", Price: 9500, Vat: vat.Full},
			{Title: "Fotos im Laden", Qty: 1000, Unit: "flat", Price: 48000, Vat: vat.Full},
			{Title: "Bildband für die Auslage", Qty: 3000, Unit: "piece", Price: 1999, Discount: 1000, Vat: vat.Reduced},
		},
	}
}

// All is one of every kind, by name.
func All() map[string]sales.Doc {
	with := func(change func(*sales.Doc)) sales.Doc { d := Plain(); change(&d); return d }
	one := func(key vat.Key, country, vatID string) sales.Doc {
		return with(func(d *sales.Doc) {
			d.Lang = "en"
			d.Buyer.Country, d.Buyer.VatID, d.Buyer.Zip, d.Buyer.City = country, vatID, "1000", "Somewhere"
			d.Lines = d.Lines[:1]
			d.Lines[0].Vat = key
		})
	}
	return map[string]sales.Doc{
		"plain":        Plain(),
		"cancellation": with(func(d *sales.Doc) { *d = sales.Cancel(*d); d.Number, d.Date = "2026-0043", sales.On(2026, 12, 24) }),
		"early":        with(func(d *sales.Doc) { d.Early = sales.Early{Rate: 200, Days: 7} }),
		"prepaid":      with(func(d *sales.Doc) { d.Paid = 50000 }),
		"one-day":      with(func(d *sales.Doc) { d.To = sales.Day{} }),
		"small":        with(func(d *sales.Doc) { d.Seller.VatID = ""; every(d, vat.SmallTrade) }),
		"reverse":      with(func(d *sales.Doc) { d.Buyer.VatID = "DE136695976"; every(d, vat.Reverse) }),
		"solar":        with(func(d *sales.Doc) { every(d, vat.Zero) }),
		"exempt":       with(func(d *sales.Doc) { every(d, vat.Exempt) }),
		"eu-service":   one(vat.EUService, "FR", "FR40303265045"),
		"eu-goods":     one(vat.EUGoods, "FR", "FR40303265045"),
		"export":       one(vat.Export, "CH", ""),
		"abroad":       one(vat.Abroad, "CH", ""),
		"long":         with(long),
	}
}

func every(d *sales.Doc, k vat.Key) {
	for i := range d.Lines {
		d.Lines[i].Vat = k
	}
}

func long(d *sales.Doc) {
	first := d.Lines[0]
	d.Lines = nil
	for i := range 46 {
		l := first
		l.Qty, l.Price = amount.Qty(250*(i+1)), amount.Cents(8500+i*25)
		if i%3 > 0 {
			l.Text = ""
		}
		d.Lines = append(d.Lines, l)
	}
}
