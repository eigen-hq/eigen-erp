package vat

import (
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/amount"
)

// The form takes whole euros and works out the tax from those.
func TestFill(t *testing.T) {
	lines, due := Fill([]Amount{
		{Back, 0, -1901}, {SoldFull, 100099, 19019}, {SoldFull, 50050, 9510}, {SoldReduced, 1000, 70},
		{BoughtEU, 2999, 570}, {BackReverse, 0, -570}, {SoldEUService, 120050, 0}, {SoldExempt, 99, 0},
	}, "de")
	want := []Line{
		{Box: SoldFull, Name: "Umsätze zu 19 %", Base: 150100, Tax: 28519},
		{Box: SoldReduced, Name: "Umsätze zu 7 %", Base: 1000, Tax: 70},
		{Box: BoughtEU, Name: "Leistungen von Firmen aus der EU, für die ihr die Steuer schuldet", Base: 2900, Tax: 570, TaxBox: "47"},
		{Box: SoldEUService, Name: "Leistungen an Firmen in der EU", Base: 120000},
		{Box: Back, Name: "Vorsteuer aus Rechnungen", Tax: 1901},
		{Box: BackReverse, Name: "Vorsteuer aus Leistungen, für die ihr die Steuer schuldet", Tax: 570},
	}
	if len(lines) != len(want) {
		t.Fatalf("%+v", lines)
	}
	for i, l := range lines {
		if l != want[i] {
			t.Errorf("%+v, want %+v", l, want[i])
		}
	}
	if due != amount.Cents(28519+70-1901) {
		t.Errorf("due %s", due.Decimal())
	}
	// More went back than was sold.
	if lines, due := Fill([]Amount{{SoldFull, -10050, -1910}}, "en"); lines[0].Base != -10000 || due != -1900 {
		t.Errorf("%+v %s", lines, due.Decimal())
	}
	for _, x := range All() {
		if !SoldAs(x.Key).Known() {
			t.Errorf("a sale with %q has no field", x.Key)
		}
	}
}
