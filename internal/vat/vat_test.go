package vat

import "testing"

func TestFor(t *testing.T) {
	for _, c := range []struct {
		name string
		sale Sale
		want Key
	}{
		{"at home", Sale{Country: "DE"}, Full},
		{"no country is home", Sale{}, Full},
		{"a book at home", Sale{Country: "DE", Usual: Reduced}, Reduced},
		{"small business abroad stays small", Sale{Small: true, Country: "FR", VatID: "FR1"}, SmallTrade},
		{"service to a French company", Sale{Country: "fr", VatID: "FR40303265045"}, EUService},
		{"goods to a French company", Sale{Country: "FR", VatID: "FR40303265045", Goods: true}, EUGoods},
		{"a private person in France", Sale{Country: "FR"}, Full},
		{"service to Switzerland", Sale{Country: "CH"}, Abroad},
		{"goods to Switzerland", Sale{Country: "CH", Goods: true}, Export},
	} {
		if got := For(c.sale); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestShape(t *testing.T) {
	for id, want := range map[string]bool{
		"DE 136 695 976": true, "DE136695977": false, "DE12345678": false, "ATU12345678": true, "FR40303265045": true, "XX123": false, "": false,
	} {
		if _, ok := Shape(id); ok != want {
			t.Errorf("Shape(%q) = %v", id, ok)
		}
	}
}

func TestEveryTreatmentSaysWhy(t *testing.T) {
	for _, tr := range All() {
		if tr.Rate == 0 && (Text(tr.Note, "de") == "" || Text(tr.Note, "en") == "") {
			t.Errorf("%s takes no tax and does not say why", tr.Key)
		}
	}
}
