package audit_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/audit"
	"github.com/eigen-hq/eigen-erp/internal/audit/audittest"
)

func TestSet(t *testing.T) {
	s := audit.Set{Company: "Sommer & Söhne <GmbH>", Place: "Köln", Comment: "2026", Name: "Unterlagen", Tables: []audit.Table{
		{File: "belege.csv", Name: "Belege", About: "Was kam", Columns: []audit.Column{{Name: "Nr", Kind: audit.Whole, Key: true}, {Name: "Tag", Kind: audit.Day}, {Name: "Betrag", About: "mit Steuer", Kind: audit.Money}, {Name: "Menge", Kind: audit.Fine}, {Name: "Text"}}},
		{File: "teile.csv", Name: "Teile", About: "Woraus", Columns: []audit.Column{{Name: "Beleg", Kind: audit.Whole, Key: true, Of: "Belege"}, {Name: "Teil", Kind: audit.Whole, Key: true}}},
	}}
	var index bytes.Buffer
	if err := s.Index(&index); err != nil {
		t.Fatal(err)
	}
	if err := audittest.Check(index.Bytes()); err != nil {
		t.Fatal(err)
	}
	// Elements in another order are refused by the programs that read this.
	if err := audittest.Check(bytes.Replace(index.Bytes(), []byte("<Range><From>2</From></Range>\n"), nil, 1)); err == nil {
		t.Error("a table without its Range passes")
	}
	var csv bytes.Buffer
	r := s.Tables[0].Start(&csv)
	for _, row := range [][]any{{int64(1), "2026-03-31", int64(-5), int64(1500), "sagt \"ja\";\nund geht"}, {int64(2), nil, int64(123456), nil, "=1+1"}} {
		if err := r.Add(row...); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.End(); err != nil {
		t.Fatal(err)
	}
	want := "\ufeff\"Nr\";\"Tag\";\"Betrag\";\"Menge\";\"Text\"\r\n1;31.03.2026;-0,05;1,500;\"sagt \"\"ja\"\"; und geht\"\r\n2;;1234,56;;\"=1+1\"\r\n"
	if csv.String() != want || r.Count != 2 || r.Sums[2] != 123451 {
		t.Errorf("%q", csv.String())
	}
	if err := r.Add(int64(1), "31.03.2026", int64(1), nil, ""); err == nil || !strings.Contains(err.Error(), "Tag") {
		t.Errorf("a day in another form passes: %v", err)
	}
}
