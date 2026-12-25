package expense

import (
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// What customs took is found where a line names it, and only what is all tax.
func TestImportTaxByLines(t *testing.T) {
	t.Parallel()
	carrier := func(items ...Item) Doc {
		return Doc{Supplier: sales.Party{Name: "Express Fracht GmbH", VatID: "DE136695976"}, Number: "Z-1", Date: sales.On(2026, 3, 2), Gross: 8685, Items: items,
			Splits: []Split{{Tax: Full, Net: 1500, Vat: 285}, {Tax: None, Net: 6900}}}
	}
	duty, fee := Item{Title: "Zoll", Net: 1200}, Item{Title: "Vorlageprovision Einfuhrumsatzsteuer", Net: 1500}
	for _, name := range []string{"Einfuhrumsatzsteuer", "EUSt 19 %", "Einfuhr-Umsatzsteuer lt. Bescheid", "Import VAT"} {
		d := carrier(duty, Item{Title: name, Net: 5700}, fee).ByLines()
		if len(d.Splits) != 3 || d.Splits[1].Net != 1200 || d.Splits[2] != (Split{Tax: Import, Vat: 5700}) || d.Net()+d.Vat() != d.Gross {
			t.Errorf("%s: %+v", name, d.Splits)
		}
		if l := d.ByLines(); len(l.Splits) != 3 {
			t.Errorf("twice: %+v", l.Splits)
		}
		if l := Check(d, Known{Today: d.Date}); len(l) != 0 {
			t.Errorf("%+v", l)
		}
	}
	for _, x := range []Item{fee, {Title: "Zoll und EUSt", Net: 6900}, {Title: "Neuste Preisliste", Net: 6900}, {Title: "Einfuhrumsatzsteuer", Net: 9900}} {
		if d := carrier(x).ByLines(); len(d.Splits) != 2 {
			t.Errorf("%s: %+v", x.Title, d.Splits)
		}
	}
	// The paper of customs has nothing else on it.
	d := Doc{Supplier: sales.Party{Name: "Hauptzollamt Köln"}, Date: sales.On(2026, 3, 2), Gross: 57000, Items: []Item{{Title: "Einfuhrumsatzsteuer (B00)", Net: 57000}}, Splits: []Split{{Tax: None, Net: 57000}}}.ByLines()
	if len(d.Splits) != 1 || d.Vat() != 57000 || len(Check(d, Known{Today: d.Date})) != 0 {
		t.Errorf("%+v", d)
	}
}

// The parts of a bill are said with their tax, and the one that says nothing gets the rest.
func TestParted(t *testing.T) {
	t.Parallel()
	d := Doc{Gross: 11900 + 2140, Splits: []Split{{Tax: Full, Category: "hotel"}, {Tax: Reduced, Category: "meals", With: 2140}}}.Parted()
	if d.Splits[0] != (Split{Tax: Full, Category: "hotel", Net: 10000, Vat: 1900}) || d.Splits[1] != (Split{Tax: Reduced, Category: "meals", Net: 2000, Vat: 140}) {
		t.Errorf("%+v", d.Splits)
	}
	if d = (Doc{Gross: 5700, Splits: []Split{{Tax: Full}, {Tax: Import, With: 5700}}}).Parted(); len(d.Splits) != 1 || d.Splits[0] != (Split{Tax: Import, Vat: 5700}) {
		t.Errorf("%+v", d.Splits)
	}
}
