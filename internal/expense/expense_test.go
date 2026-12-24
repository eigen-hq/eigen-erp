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
	} {
		d, k := paper(), k
		change(&d, &k)
		if got := codes(Check(d, k)); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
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
	} {
		if got := Same(c.a, c.b); got != c.want {
			t.Errorf("%q and %q: %v", c.a, c.b, got)
		}
	}
}
