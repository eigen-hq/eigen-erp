package pay

import (
	"strings"
	"testing"
	"time"
)

func TestIBAN(t *testing.T) {
	for s, want := range map[string]bool{"DE02 1203 0000 0000 2020 51": true, "de02120300000000202051": true, "DE02120300000000202052": false, "DE0212030000000020205": false, "NL91ABNA0417164300": true, "": false, "12345678901234567890": false} {
		if _, err := IBAN(s); (err == nil) != want {
			t.Errorf("%q: %v", s, err)
		}
	}
}

func TestGiroCode(t *testing.T) {
	got, err := GiroCode("Studio Nord GmbH", "DE02120300000000202051", "BYLADEM1001", 204208, "2026-0042")
	if err != nil || got != "BCD\n002\n1\nSCT\nBYLADEM1001\nStudio Nord GmbH\nDE02120300000000202051\nEUR2042.08\n\n\n2026-0042" {
		t.Errorf("%q %v", got, err)
	}
	if _, err := GiroCode("x", "DE02120300000000202051", "", 0, ""); err == nil {
		t.Error("a code for nothing")
	}
}

func TestSEPA(t *testing.T) {
	at := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	b, err := SEPA(Order{ID: "z1", Name: "Studio Nord GmbH", IBAN: "DE02120300000000202051", Made: at, On: at, Transfers: []Transfer{
		{ID: "e1", Name: "Papier Schulz & Söhne", IBAN: "DE89370400440532013000", Text: "Rechnung 4711", Sum: 11900}, {ID: "e2", Name: "B", IBAN: "NL91ABNA0417164300", Sum: 100}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<CtrlSum>120.00</CtrlSum>", "<NbOfTxs>2</NbOfTxs>", "Papier Schulz + Soehne", `<InstdAmt Ccy="EUR">119.00</InstdAmt>`, "<Dt>2026-12-24</Dt>"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("%s is missing", want)
		}
	}
	if _, err := SEPA(Order{IBAN: "DE02120300000000202051", Transfers: []Transfer{{Name: "x", IBAN: "DE1", Sum: 1}}}); err == nil {
		t.Error("a wrong IBAN went through")
	}
}
