package accounts

import (
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/vat"
)

func TestGuess(t *testing.T) {
	for text, want := range map[string]string{
		"Telekom Deutschland GmbH Festnetz": "phone",
		"DB Vertrieb GmbH Fahrkarte Bahn":   "travel",
		"Hetzner Online GmbH Cloud Server":  "software",
		"Aral Tankstelle Super E10":         "car",
		"Trattoria Da Mario":                "entertainment",
		"Schulz":                            "",
	} {
		if got, _ := Guess(text); got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
	for text, want := range map[string]string{"Parkuhr beim Hotel am Markt": "car", "Hotel in Bonn, mit Parken": "hotel", "Trinkgeld": ""} {
		if got := First(text); got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
	for text, want := range map[string]string{"AOK Nordost Beitrag 12/26": "social", "Entgeltabrechnung siehe Anlage": "bank", "Finanzamt Mitte USt 11/2026": "vat", "Rechnung 12": ""} {
		if got, _ := GuessPurpose(false, text); got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
}

func TestCost(t *testing.T) {
	for _, c := range []struct {
		s       expense.Split
		account int
		key     string
	}{
		{expense.Split{Category: "goods", Tax: expense.Full}, 5400, ""},
		{expense.Split{Category: "goods", Tax: expense.EUGoods}, 5200, "19"},
		{expense.Split{Category: "software", Tax: expense.Reverse}, 6495, "94"},
		{expense.Split{Category: "equipment", Tax: expense.Full, Net: 60000}, 670, "9"},
		{expense.Split{Category: "equipment", Tax: expense.Full, Net: 160000}, 650, "9"},
		{expense.Split{Category: "postage", Tax: expense.None}, 6800, ""},
		{expense.Split{Category: "mileage", Tax: expense.None}, 6668, ""},
		{expense.Split{Category: "mileage", Tax: expense.None, Owner: true}, 6590, ""},
		{expense.Split{Category: "meals", Tax: expense.None, Owner: true}, 6674, ""},
		{expense.Split{Category: "never heard of", Tax: expense.None}, 6300, ""},
	} {
		if p := Cost(SKR04, c.s); len(p) != 1 || p[0].Account != c.account || p[0].Key != c.key {
			t.Errorf("%+v: %+v", c.s, p)
		}
	}
	if p := Cost(SKR03, expense.Split{Category: "entertainment", Tax: expense.Full}); len(p) != 2 || p[0].Account != 4650 || p[1].Account != 4654 || p[0].Share+p[1].Share != 10000 {
		t.Errorf("%+v", p)
	}
	for _, tr := range vat.All() {
		if Income(SKR03, tr.Key) == 0 || Income(SKR04, tr.Key) == 0 {
			t.Errorf("no account for %s", tr.Key)
		}
	}
	seen := map[string]bool{}
	for _, c := range Categories {
		if seen[c.Key] || c.A03 == 0 || c.A04 == 0 || c.Name["de"] == "" || c.Name["en"] == "" {
			t.Errorf("%+v", c)
		}
		seen[c.Key] = true
	}
}
