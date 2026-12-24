package scan

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/einvoice"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales/salestest"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == Command {
		if err := Main(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestRead(t *testing.T) {
	d := salestest.Plain()
	pdf, xml, err := paper.Invoice(d, paper.Look{})
	if err != nil {
		t.Fatal(err)
	}
	p, err := Read(context.Background(), pdf, true)
	if err != nil {
		t.Fatal(err)
	}
	if p.Pages != 1 || p.Scanned() || !strings.Contains(p.Text, "Rechnung 2026-0042") || !strings.Contains(p.Text, "2.042,08") || len(p.Pictures) != 1 {
		t.Errorf("%d pages, %d pictures, %q", p.Pages, len(p.Pictures), p.Text)
	}
	if len(p.Files) != 1 || string(p.Files[0].Data) != string(xml) {
		t.Fatalf("%d files", len(p.Files))
	}
	if e, _, err := einvoice.Read(p.Files[0].Data); err != nil || e.Gross != d.Totals().Gross {
		t.Errorf("%v %+v", err, e)
	}
	if _, err := Read(context.Background(), []byte("no PDF at all"), false); err == nil {
		t.Error("a text was read as a PDF")
	}
}
