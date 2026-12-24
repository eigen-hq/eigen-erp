package paper

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/sales/salestest"
)

func TestInvoice(t *testing.T) {
	for name, d := range salestest.All() {
		pdf, xml, err := Invoice(d, Look{})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		again, _, _ := Invoice(d, Look{})
		if !bytes.Equal(pdf, again) {
			t.Errorf("%s: the same invoice gives another file", name)
		}
		if len(xml) == 0 {
			t.Errorf("%s: no data", name)
		}
		keep(t, name, pdf)
	}
	q := salestest.Plain()
	q.Kind, q.Number, q.Lines[2].Optional = sales.Quote, "A-2026-017", true
	pdf, err := PDF(q, Look{Color: "#3b4fd8"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	keep(t, "quote", pdf)
}

func keep(t *testing.T, name string, pdf []byte) {
	if out := os.Getenv("OUT"); out != "" {
		if err := os.WriteFile(filepath.Join(out, name+".pdf"), pdf, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
