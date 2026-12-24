package einvoice

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/sales/salestest"
)

// Every kind of document we write has to pass the norm. With OUT set the files stay there, and
// `make norm` has the official rules check them too.
func TestWritesWhatTheNormTakes(t *testing.T) {
	for name, d := range salestest.All() {
		for _, p := range []Profile{ZUGFeRD, XRechnung} {
			b, err := Write(d, p)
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
