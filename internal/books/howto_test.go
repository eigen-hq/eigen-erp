package books

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/eigen-hq/eigen-kit/scan"
	"github.com/eigen-hq/eigen-kit/store"
)

// TestHowto: the document is written once there is something to say, only again when something that
// matters is different, and it says what the company set.
func TestHowto(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	versions := func() []HowtoVersion { return do[HowtoView](o, "getHowto", `{}`).Versions }
	keep := func() {
		t.Helper()
		if err := o.keepHowto(o.ctx); err != nil {
			t.Fatal(err)
		}
	}
	if keep(); len(versions()) != 0 {
		t.Fatal("nothing happened here yet, there is nothing to write about")
	}
	o.invoice(cafe, `1000`)
	keep()
	keep()
	do[CompanyView](o, "updateCompany", `{"change":{"greeting":"Bis bald"}}`) // says nothing about how papers are handled
	if keep(); len(versions()) != 1 {
		t.Fatalf("%+v", versions())
	}
	do[CompanyView](o, "confirmCompany", `{"change":{"alone":{"contracts":true},"numbers":{"invoice":"R-{YYYY}-{0000}"}}}`)
	if v := do[HowtoView](o, "getHowto", `{}`); !slices.Equal(v.Changed, []string{"Was ohne Rückfrage hinausgeht", "Muster der Nummern"}) {
		t.Fatalf("%+v", v)
	}
	v := do[HowtoView](o, "writeHowto", `{}`)
	if len(v.Versions) != 2 || len(v.Changed) != 0 || v.Versions[0].Version != 2 || len(v.Versions[0].Changed) != 2 || len(v.Versions[1].Changed) != 0 {
		t.Fatalf("%+v", v)
	}
	_, pdf, err := o.Files.Read(o.ctx, v.Versions[0].File.ID)
	if err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("OUT"); dir != "" { // to look at it
		if err := os.WriteFile(filepath.Join(dir, "howto.pdf"), pdf, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := scan.Read(o.ctx, pdf, false)
	if err != nil {
		t.Fatal(err)
	}
	text := bytes.Join(bytes.Fields([]byte(p.Text)), []byte(" "))
	for _, want := range []string{"Tischlerei Sommer GmbH, Werkstraße 3, 50667 Köln", "Verwaltung des Programms Mia Sommer", "R-{YYYY}-{0000}", "Rechnungen aus Verträgen, wenn sie fällig werden", "Frau Kern (kern@steuer.example)", "Neu: Was ohne Rückfrage hinausgeht und Muster der Nummern", "keine Rechts- oder Steuerberatung"} {
		if !bytes.Contains(text, []byte(want)) {
			t.Errorf("does not say %q:\n%s", want, text)
		}
	}
	if _, _, err := o.DB.Exec(o.ctx, `DELETE FROM howto`); err == nil {
		t.Error("a version can be deleted")
	}
	if n, _ := store.One[int](o.ctx, o.DB, `SELECT count(*) FROM howto`); n != 2 {
		t.Error(n)
	}
}
