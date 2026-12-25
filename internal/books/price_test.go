package books

import (
	"testing"
)

// TestPrices: the list writes itself from what went out, a price someone set counts more, and a line
// without a price takes it from there.
func TestPrices(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	send := func(day int, customer, lines string) {
		t.Helper()
		o.day(2026, 2, day)
		d := do[DocumentView](o, "createDocument", `{"customer":{"name":"`+customer+`","street":"Markt 1","zip":"50667","city":"Köln","email":"info@kunde.example"},"from":"2026-02-01","lines":[`+lines+`]}`)
		do[DocumentView](o, "sendDocument", `{"id":`+num(d.ID)+`}`)
	}
	send(2, "Weber GmbH", `{"title":"Tür  einbauen","text":"mit Zarge","qty":1,"unit":"piece","price":180},{"title":"Anfahrt","qty":1,"unit":"flat","price":35},{"title":"tür einbauen","qty":1,"unit":"piece","price":180}`)
	send(3, "Café Lindgren", `{"title":"Tür einbauen","qty":2,"unit":"piece","price":190},{"title":"Neue Theke","qty":1,"unit":"flat","price":8000}`)
	type list struct {
		Prices []Price `json:"prices"`
	}
	find := func(l []Price, title string) Price {
		t.Helper()
		for _, p := range l {
			if p.Title == title {
				return p
			}
		}
		t.Fatalf("no %s in %+v", title, l)
		return Price{}
	}
	weber := do[struct{ Partners []PartnerLine }](o, "listPartners", `{"text":"Weber"}`).Partners[0].ID
	l := do[list](o, "listPrices", `{"partner":`+num(weber)+`}`).Prices
	if p := find(l, "Tür einbauen"); len(l) != 3 || l[0] != p || p.Times != 2 || p.Price != 19000 || p.Theirs != 18000 || p.For != "Café Lindgren" {
		t.Fatalf("%+v", l)
	}
	if l := do[list](o, "listPrices", `{"text":"zarge EINBAU"}`).Prices; len(l) != 0 { // the newer paper said nothing of a frame
		t.Fatalf("%+v", l)
	}

	// Raised by the list, to full euros. What was a job of its own stays what it was.
	type raised struct {
		Prices []Raised `json:"prices"`
		Once   int      `json:"once"`
	}
	do[list](o, "savePrices", `{"prices":[{"title":"Anfahrt","unit":"flat","price":39.50}]}`)
	for _, look := range []string{"true", "false"} {
		if r := do[raised](o, "raisePrices", `{"percent":4,"to":1,"look":`+look+`}`).Prices; len(r) != 2 || r[0].Price != 19800 || r[1].Was != 3950 || r[1].Price != 4100 {
			t.Fatalf("%+v", r)
		}
	}
	if r := do[raised](o, "raisePrices", `{"percent":4,"look":true}`); r.Once == 0 {
		t.Error("nobody hears that prices stayed as they were")
	} else if all := do[raised](o, "raisePrices", `{"percent":4,"look":true,"once":true}`); len(all.Prices) != len(r.Prices)+r.Once || all.Once != 0 {
		t.Errorf("%d and %d make %d", len(r.Prices), r.Once, len(all.Prices))
	}
	o.refused("raisePrices", `{"percent":-100}`, "input")
	// Counted in anybody's words for it, and never by the piece because a word is not known.
	d := do[DocumentView](o, "createDocument", `{"customer":{"name":"Weber GmbH"},"lines":[{"title":"Tür einbauen","qty":1},{"title":"Fräsen","qty":2.5,"unit":"h","price":60},{"title":"Boden","qty":8,"unit":"qm","price":40}]}`)
	if l := d.Doc.Lines; l[0].Unit != "piece" || l[0].Price == 0 || l[1].Unit != "hour" || l[2].Unit != "m2" {
		t.Errorf("%+v", l)
	}
	for op, in := range map[string]string{"createDocument": `{"customer":{"name":"Weber GmbH"},"lines":[{"title":"Holz","unit":"Palette","price":60}]}`, "savePrices": `{"prices":[{"title":"Holz","unit":"Palette","price":60}]}`,
		"saveContract": `{"change":{"partner":` + num(weber) + `,"lines":[{"title":"Holz","unit":"Palette","price":60}],"months":1}}`} {
		o.refused(op, in, "unknown-unit")
	}
	o.refused("savePrices", `{"prices":[{"title":"Anfahrt","unit":"flat"}]}`, "input")

	// The new price is for everyone, until someone gets another one after that.
	price := func(customer string) (out []int64) {
		d := do[DocumentView](o, "createDocument", `{"customer":{"name":"`+customer+`"},"lines":[{"title":"Tür einbauen","qty":1},{"title":"Anfahrt","qty":1},{"title":"Etwas Neues","qty":1}]}`)
		for _, l := range d.Document.Doc.Lines {
			out = append(out, int64(l.Price))
		}
		return out
	}
	if a, b := price("Weber GmbH"), price("Neu GmbH"); a[0] != 19800 || a[1] != 4100 || a[2] != 0 || b[0] != 19800 || b[1] != 4100 {
		t.Fatal(a, b)
	}

	send(5, "Weber GmbH", `{"title":"Tür einbauen","qty":1,"unit":"piece","price":170}`)
	if a, b := price("Weber GmbH"), price("Neu GmbH"); a[0] != 17000 || b[0] != 19800 {
		t.Fatal(a, b)
	}

	l = do[list](o, "dropPrice", `{"title":"Anfahrt","unit":"flat"}`).Prices
	if len(l) != 2 {
		t.Fatalf("%+v", l)
	}
	l = do[list](o, "savePrices", `{"prices":[{"title":"Anfahrt","unit":"flat","price":45}]}`).Prices
	if p := find(l, "Anfahrt"); !p.Set || p.Price != 4500 || p.Times != 1 {
		t.Fatalf("%+v", p)
	}
}
