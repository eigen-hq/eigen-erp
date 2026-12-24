package einvoice

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/sales/salestest"
)

// What we write, we read back to the cent.
func TestReadBack(t *testing.T) {
	for name, d := range salestest.All() {
		if d.Kind == sales.Quote {
			continue
		}
		for _, p := range []Profile{ZUGFeRD, XRechnung} {
			b, err := Write(d, p)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			got, _, err := Read(b)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			want := d.Totals()
			if got.Gross != want.Gross.Abs() || got.Net() != want.Net.Abs() || got.Number != d.Number || got.Supplier.Name != d.Seller.Name || got.Buyer != d.Buyer.Name || got.Date != d.Date {
				t.Errorf("%s %s: %+v", name, p, got)
			}
			if got.Credit != (d.Kind == sales.Cancellation) || len(got.Items) != len(d.Lines) {
				t.Errorf("%s %s: credit %v, %d lines", name, p, got.Credit, len(got.Items))
			}
			if !got.Credit && got.Due != d.Due {
				t.Errorf("%s %s: due %s", name, p, got.Due)
			}
			for _, f := range expense.Check(got, expense.Known{Today: d.Date, Name: d.Buyer.Name}) {
				if f.Stop || f.Code == expense.TaxOff {
					t.Errorf("%s %s: %+v", name, p, f)
				}
			}
			if p == XRechnung && !d.Early.IsZero() && got.Early != d.Early {
				t.Errorf("%s: early %+v", name, got.Early)
			}
		}
	}
	if _, _, err := Read([]byte("<html>")); err == nil {
		t.Error("a page was read as an invoice")
	}
}

// Foreign files, when someone puts some there (the tests of KoSIT and of ZUGFeRD).
func TestReadOthers(t *testing.T) {
	dir := os.Getenv("SAMPLES")
	if dir == "" {
		t.Skip("SAMPLES names no folder")
	}
	files, _ := filepath.Glob(dir + "/*.xml")
	for _, f := range files {
		b, _ := os.ReadFile(f)
		d, _, err := Read(b)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
			continue
		}
		t.Logf("%s: %s %s %s %s %v", filepath.Base(f), d.Supplier.Name, d.Number, d.Date, d.Gross.Decimal(), expense.Check(d, expense.Known{}))
	}
}
