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

func TestReminder(t *testing.T) {
	d := salestest.Plain()
	r := Reminder{Level: 1, Lang: "de", Seller: d.Seller, Buyer: d.Buyer, Date: d.Due.Plus(5), Until: d.Due.Plus(12), Owed: []Owed{{d.Number, d.Date, d.Due, d.Totals().Due}}}
	for level, name := range map[int]string{1: "Zahlungserinnerung", 2: "Mahnung", 3: "Letzte Mahnung", 9: "Letzte Mahnung"} {
		r.Level = level
		if r.Name() != name {
			t.Errorf("%d: %s", level, r.Name())
		}
	}
	r.Level, r.Interest, r.Lump = 3, 893, 4000
	r.Owed = append(r.Owed, Owed{"2026-0031", d.Date.Plus(-40), d.Date.Plus(-26), 50000})
	if r.Total() != d.Totals().Due+50000+4893 {
		t.Error(r.Total())
	}
	pdf, err := r.Letter(Look{})
	if err != nil {
		t.Fatal(err)
	}
	keep(t, "reminder", pdf)
	r.Level, r.Interest, r.Lump, r.Owed = 1, 0, 0, r.Owed[:1]
	if pdf, err = r.Letter(Look{Color: "#3b4fd8"}); err != nil {
		t.Fatal(err)
	}
	keep(t, "friendly", pdf)
}

func TestSlip(t *testing.T) {
	s := salestest.Plain().Seller
	for _, x := range []Slip{
		{Name: "Reisekosten 12", Title: "Baubesprechung bei Weber", Seller: s, Who: []string{"Jonas Becker"}, Facts: []Field{{"Ziel", "Bonn"}, {"Zeitraum", "14.12. – 16.12.2026"}}, Day: sales.On(2026, 12, 16),
			Lines: []SlipLine{{"Kilometergeld", "Eigenes Auto, hin und zurück", "64 km × 0,30 €", "19,20 €"}, {"Montag, 14.12.2026", "Tag der Abreise", "14,00 €", "14,00 €"}},
			Total: Field{"Zu erstatten", "33,20 €"}, Notes: []string{"Eingetragen von Jonas Becker am 16.12.2026."}},
		{Name: "Angaben zur Bewirtung", Seller: s, Facts: []Field{{"Beleg", "R-88"}}, Says: []Field{{"Anlass", "Neue Website"}, {"Teilnehmer", "Aylin Kaya, Jonas Becker"}}, Day: sales.On(2026, 12, 16)},
	} {
		pdf, err := x.PDF(Look{Color: "#3b4fd8"})
		if err != nil {
			t.Fatal(err)
		}
		if again, _ := x.PDF(Look{Color: "#3b4fd8"}); !bytes.Equal(pdf, again) {
			t.Errorf("%s: the same slip gives another file", x.Name)
		}
		keep(t, x.Name, pdf)
	}
}

func TestHours(t *testing.T) {
	h := Hours{Doc: salestest.Plain()}
	for i := range 60 {
		h.Time = append(h.Time, Time{Day: h.Doc.Date.Plus(i/3 - 30), What: []string{"Werkstatt", "Montage", ""}[i%3], Note: "Tresen, Nussbaum", Who: "Jonas Becker", Minutes: 20 + i})
	}
	for _, sheet := range []string{sales.Days, sales.Names} {
		h.Doc.Sheet = sheet
		pdf, err := h.PDF(Look{Color: "#1f5b46"})
		if err != nil {
			t.Fatal(err)
		}
		keep(t, "hours "+sheet, pdf)
	}
}

func TestOrderAndDelivery(t *testing.T) {
	d := salestest.Plain()
	d.Kind, d.Number = sales.Quote, "A-2026-012"
	pdf, err := Order{Doc: d, Day: d.Date.Plus(3)}.PDF(Look{Color: "#1f5b46"})
	if err != nil {
		t.Fatal(err)
	}
	keep(t, "order", pdf)
	if pdf, err = (Delivery{Doc: d, Day: d.Date.Plus(9), Lines: []Delivered{{No: 1}}}).PDF(Look{Color: "#1f5b46"}); err != nil {
		t.Fatal(err)
	}
	keep(t, "delivery", pdf)
}
