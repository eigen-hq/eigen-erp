package einvoice

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/sales/salestest"
	"github.com/eigen-hq/eigen-erp/internal/vat"
)

// Every kind of document we write has to pass the norm. With OUT set the files stay there, and
// `make norm` has the official rules check them too.
func TestWritesWhatTheNormTakes(t *testing.T) {
	along := []File{{Name: "Aufmaß.pdf", Data: []byte("%PDF-1.7")}, {Name: "Stunden.xlsx", Data: []byte("PK")}}
	docs := salestest.All()
	with := salestest.Plain()
	with.With = []sales.Enclosure{{File: 1, Name: along[0].Name}, {File: 2, Name: along[1].Name}}
	docs["along"] = with
	for name, d := range docs {
		for _, p := range []Profile{ZUGFeRD, XRechnung} {
			b, err := Write(d, p, along...)
			if err != nil {
				t.Errorf("%s as %s: %v", name, p, err)
				continue
			}
			if out := os.Getenv("OUT"); out != "" {
				if err := os.WriteFile(filepath.Join(out, name+"-"+string(p)+".xml"), b, 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestRefusesWhatTheNormRefuses(t *testing.T) {
	d := salestest.Plain()
	d.Buyer.Name = ""
	if _, err := Write(d, ZUGFeRD); err == nil {
		t.Error("an invoice to nobody was written")
	}
	_ = sales.Invoice
}

// What has no gaps can go out, whatever the company and the customer have: a paper that is said to be
// ready and then cannot be written leaves a person with nothing to do about it.
func TestWithoutGapsItCanBeWritten(t *testing.T) {
	for _, tr := range vat.All() {
		for has := range 1 << 6 {
			d := salestest.Plain()
			on := func(bit int) bool { return has>>bit&1 == 1 }
			if on(0) {
				d.Seller.VatID = ""
			}
			if on(1) {
				d.Seller.TaxNumber = ""
			}
			if on(2) {
				d.Seller.Register = ""
			}
			if on(3) {
				d.Buyer.VatID = "FR40303265045"
			}
			if on(4) {
				d.Buyer.Street, d.Buyer.Zip, d.Buyer.City = "", "", ""
				d.Lines = d.Lines[1:2]
				d.Lines[0].Price = 9000 // a small one needs no address
			}
			if on(5) {
				d.Buyer.Email, d.Buyer.Contact, d.Seller.Phone, d.Seller.Contact = "", "", "", ""
			}
			for i := range d.Lines {
				d.Lines[i].Vat = tr.Key
			}
			if len(d.Gaps()) > 0 {
				continue
			}
			for _, p := range []Profile{ZUGFeRD, XRechnung} {
				if p == XRechnung && len(d.Authority()) > 0 {
					continue
				}
				if _, err := Write(d, p); err != nil {
					t.Errorf("%s, %06b as %s: %v", tr.Key, has, p, err)
				}
			}
		}
	}
}
