package sales

import (
	"encoding/json"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/vat"
)

func example() Doc {
	return Doc{
		Kind: Invoice, Number: "2026-0042", Lang: "de", Date: On(2026, 12, 24), Due: On(2027, 1, 7), From: On(2026, 12, 1), To: On(2026, 12, 23),
		Seller: Seller{Party: Party{Name: "Studio Nord GmbH", Street: "Hafenstraße 5", Zip: "20457", City: "Hamburg", Country: "DE", VatID: "DE136695976", Email: "rechnung@studio-nord.example", Phone: "+49 40 1234567"},
			IBAN: "DE02120300000000202051", BIC: "BYLADEM1001", Bank: "DKB", Register: "Amtsgericht Hamburg, HRB 12345", Directors: "Jana Petersen", TaxNumber: "27/123/45678"},
		Buyer: Party{Name: "Bäckerei Müller GmbH", Contact: "Frau Müller", Street: "Marktplatz 1", Zip: "10115", City: "Berlin", Country: "DE", Email: "buero@mueller.example", Number: "10001"},
		Lines: []Line{
			{Title: "Gestaltung der neuen Webseite", Qty: 12500, Unit: "hour", Price: 9500, Vat: vat.Full},
			{Title: "Bildband", Qty: 3000, Unit: "piece", Price: 1999, Discount: 1000, Vat: vat.Reduced},
		},
	}
}

func TestTotals(t *testing.T) {
	got := example().Totals()
	// 12.5 h at 95 = 1187.50, 3 at 19.99 less 10 % = 53.97
	if got.Net != 118750+5397 || got.Tax != 22563+378 || got.Gross != got.Net+got.Tax || got.Due != got.Gross {
		t.Errorf("%+v", got)
	}
	if len(got.Groups) != 2 || got.Groups[0].Vat != vat.Full {
		t.Errorf("groups %+v", got.Groups)
	}
}

func TestCancelTakesAllBack(t *testing.T) {
	d := example()
	c := Cancel(d)
	if c.Refers != d.Number || c.Number != "" || c.Totals().Gross != -d.Totals().Gross {
		t.Errorf("%+v", c)
	}
	if d.Lines[0].Qty < 0 {
		t.Error("the invoice itself changed")
	}
	if g := c.Gaps(); len(g) > 0 {
		t.Errorf("gaps %v", g)
	}
}

func TestGaps(t *testing.T) {
	if g := example().Gaps(); len(g) > 0 {
		t.Fatalf("complete, but %v", g)
	}
	d := example()
	d.From, d.Buyer.Street, d.Seller.VatID, d.Seller.TaxNumber, d.Lines[1].Vat = Day{}, "", "", "", vat.EUGoods
	names := map[string]bool{}
	for _, g := range d.Gaps() {
		names[g.Name] = true
	}
	for _, n := range []string{"when-done", "buyer-address", "seller-tax", "buyer-vat-id"} {
		if !names[n] {
			t.Errorf("%s is missing in %v", n, names)
		}
	}
	d.Kind = Quote
	if g := d.Gaps(); len(g) > 0 {
		t.Errorf("a quote needs none of that: %v", g)
	}
}

func TestDaysSurviveJSON(t *testing.T) {
	b, err := json.Marshal(example())
	if err != nil {
		t.Fatal(err)
	}
	var d Doc
	if err := json.Unmarshal(b, &d); err != nil || d.Date != example().Date || !d.RefersDate.IsZero() {
		t.Errorf("%v %+v", err, d.Date)
	}
}
