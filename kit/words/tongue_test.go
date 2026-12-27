package words

import "testing"

func TestAsked(t *testing.T) {
	for text, want := range map[string]string{
		"who owes us money":                     "en",
		"Who owes us money?":                    "en",
		"What is still open?":                   "en",
		"Bill Weber 12 hours of consulting":     "en",
		"open invoices":                         "en",
		"Remind Weber, please":                  "en",
		"Which customers did not answer?":       "en",
		"Show me the invoice for Bäckerei Groß": "en",
		"Wer schuldet uns Geld?":                "de",
		"Was ist noch offen?":                   "de",
		"offene Rechnungen":                     "de",
		"Rechnung an Weber über 480 Euro":       "de",
		"Schreib The Coffee Company eine Mail":  "de",
		"Ja":                                    "de",
		"What was the last invoice for Weber?":  "en",
		"An invoice for 480 euros":              "en",
		"Weber":                                 "",
		"480":                                   "",
		"":                                      "",
		"Combien nous doit Weber ?":             "",
		"Hoeveel facturen zijn nog open?":       "",
		"¿Quién nos debe dinero?":               "",
		"Was heißt das: we would like to order more of the same":                                         "",
		"Fass das zusammen:\n\nDear team, we have not been paid. Please let us know when you can do it.": "",
		`Was meint er mit "we would like to have more of it"?`:                                           "de",
	} {
		if got := Asked(text); got != want {
			t.Errorf("%q: %q, not %q", text, got, want)
		}
	}
}

func TestTongue(t *testing.T) {
	for text, want := range map[string]string{
		"Three customers owe you money: [Bäckerei und Café Groß](#partner/3) 480 €, and Weber 1.200 €.":         "en",
		"Drei Kunden schulden euch Geld: [The Coffee Company](#partner/3) 480 € und Weber.":                     "de",
		"Drei Rechnungen sind offen. Weber schrieb: \"We are going to pay you by Friday, that is what we do.\"": "de",
		"Weber, 480 €": "",
		"Hier ist der Text für die Kundin, und ich habe ihn kurz gehalten.\n\nDear Ann, thank you for your order. We send it to you today.": "",
	} {
		if got := Tongue(text); got != want {
			t.Errorf("%q: %q, not %q", text, got, want)
		}
	}
}
