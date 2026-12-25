package expense

import (
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

func paper() Doc {
	return Doc{Supplier: sales.Party{Name: "Papier Schulz GmbH", VatID: "DE136695976", Country: "DE"}, IBAN: "DE89370400440532013000", Number: "4711", Buyer: "Studio Nord GmbH",
		Date: sales.On(2026, 12, 1), Due: sales.On(2026, 12, 31), Gross: 119000, Splits: []Split{{Tax: Full, Net: 100000, Vat: 19000}}}
}

func codes(f []Finding) (out string) {
	for _, x := range f {
		out += x.Code + " "
	}
	return
}

func TestCheck(t *testing.T) {
	k := Known{Today: sales.On(2026, 12, 24), Name: "Studio Nord GmbH", IBANs: []string{"DE89 3704 0044 0532 0130 00"}}
	if f := Check(paper(), k); len(f) != 0 {
		t.Errorf("a clean paper: %v", f)
	}
	for want, change := range map[string]func(*Doc, *Known){
		"ours ":      func(d *Doc, _ *Known) { d.Supplier.Name, d.Supplier.VatID = "Studio Nord GmbH", "" },
		"twin ":      func(_ *Doc, k *Known) { k.Twin = "e7" },
		"new-iban ":  func(d *Doc, _ *Known) { d.IBAN = "DE02120300000000202051" },
		"bad-iban ":  func(d *Doc, _ *Known) { d.IBAN = "DE02120300000000202052" },
		"sum-off ":   func(d *Doc, _ *Known) { d.Gross = 120000 },
		"tax-off ":   func(d *Doc, _ *Known) { d.Splits[0].Net, d.Splits[0].Vat = 101000, 18000 },
		"not-ours ":  func(d *Doc, _ *Known) { d.Buyer = "Bäckerei Müller" },
		"no-tax-id ": func(d *Doc, _ *Known) { d.Supplier.VatID = "" },
		"no-number ": func(d *Doc, _ *Known) { d.Number = "" },
		"unusual ":   func(_ *Doc, k *Known) { k.Usual = 20000 },
		"overdue ":   func(d *Doc, _ *Known) { d.Due = sales.On(2026, 12, 20) },
		"future ":    func(d *Doc, _ *Known) { d.Date = sales.On(2027, 1, 20) },
		// Another currency is only news until it is certain what it cost.
		"other-currency ":         func(d *Doc, _ *Known) { d.Currency = "USD"; *d = d.Euros(Rough, 0, RoughRate("USD")) },
		"sum-off other-currency ": func(d *Doc, _ *Known) { d.Currency, d.Gross = "XXX", 120000; *d = d.Euros("", 0, 0) },
		"no-occasion ":            func(d *Doc, _ *Known) { d.Splits[0].Category, d.Meal = Entertainment, &Meal{Guests: "Aylin Kaya"} },
	} {
		d, k := paper(), k
		change(&d, &k)
		if got := codes(Check(d, k)); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	paid := paper()
	paid.Currency = "USD"
	if f := Check(paid.Euros(Bank, 111700, 0), k); len(f) != 0 {
		t.Errorf("in dollars and paid: %v", f)
	}
	lunch := paper()
	lunch.Splits[0].Category, lunch.Meal = Entertainment, &Meal{Occasion: "Neue Website", Guests: "Aylin Kaya, Jonas Becker"}
	if f := Check(lunch, k); len(f) != 0 {
		t.Errorf("a business meal with all it needs: %v", f)
	}
	coffee := Doc{Supplier: sales.Party{Name: "Café"}, Date: sales.On(2026, 12, 1), Gross: 1190, Paid: true, Splits: []Split{SplitGross(1190, Full)}}
	if f := Check(coffee, k); len(f) != 0 {
		t.Errorf("a small receipt: %v", f)
	}
}

func TestSplitGross(t *testing.T) {
	s := SplitGross(amount.Cents(1070), Reduced)
	if s.Net != 1000 || s.Vat != 70 {
		t.Errorf("%+v", s)
	}
}

func TestSame(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"Baeckerei Mueller", "Bäckerei Müller GmbH", true},
		{"BAECKEREI MUELLER GMBH", "Bäckerei Müller", true},
		{"Telekom Deutschland GmbH", "Deutsche Telekom AG", true},
		{"Müller", "Meier", false},
		{"Müller GmbH", "Schulz GmbH", false},
		{"", "Schulz", false},
		{"Amazon EU S.a.r.l.", "AMAZON EU SARL", true},
		{"Sabine Müller", "Müller, Sabine", true},
		{"Studio Nord GmbH", "Studio Süd GmbH", false},
		{"E. Kaya", "Familie Kaya", true},
		{"Hotel Adler Bonn", "Hotel Adler Köln", false},
		{"E2E Kunde Falsch", "E2E Kunde Nils", false},
		{"Hotel Adler", "Hotel Adler Köln GmbH", true},
		{"Praxis Dr. Weber, Zahnarzt", "Zahnarztpraxis Dr. Weber", true},
	} {
		if got := Same(c.a, c.b); got != c.want {
			t.Errorf("%q and %q: %v", c.a, c.b, got)
		}
	}
}

func TestEuros(t *testing.T) {
	d := Doc{Currency: "CHF", Gross: 10810, ForeignTax: 810, Splits: []Split{{Tax: None, Net: 3333}, {Tax: None, Net: 7477}}}
	for _, c := range []struct {
		by         From
		cost       amount.Cents
		rate       amount.Course
		gross      amount.Cents
		at         string
		final      bool
		tax, first amount.Cents
	}{
		{Rough, 0, RoughRate("CHF"), 11591, "0.9326", false, 869, 3574},
		{Bank, 11723, 0, 11723, "0.92212", true, 878, 3615},
		{Quoted, 0, 0, 0, "0", false, 0, 0},
	} {
		// It starts from what is printed each time, not from the last estimate.
		d = d.Euros(c.by, c.cost, c.rate)
		if d.Gross != c.gross || d.Net()+d.Vat() != c.gross || d.Foreign.Rate.Decimal() != c.at || d.Foreign.Final() != c.final || d.ForeignTax != c.tax || d.Splits[0].Net != c.first || d.Printed().Gross != 10810 {
			t.Errorf("%s: %+v %+v", c.by, d, *d.Foreign)
		}
	}
	for said, want := range map[string]string{"1.07": "1.07", "0.93": "1.07527", "0": "0"} {
		var r amount.Course
		if err := r.UnmarshalJSON([]byte(said)); err != nil || Upright("USD", r).Decimal() != want {
			t.Errorf("%s: %s, want %s", said, Upright("USD", r).Decimal(), want)
		}
	}
}
