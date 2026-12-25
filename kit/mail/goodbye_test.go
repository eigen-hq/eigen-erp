package mail

import "testing"

func TestHowAMailEnds(t *testing.T) {
	const theirs = "Viele Grüße\nJonas Keller\nMüller Bau GmbH, Werkstraße 3\nMüller Bau"
	for _, c := range [][3]string{
		{"Guten Tag,\n\nsie kommt am Montag.\n\nViele Grüße\nJonas Keller", "Guten Tag,\n\nsie kommt am Montag.", "Viele Grüße"},
		{"Sie kommt am Montag. Viele Grüße Jonas Keller", "Sie kommt am Montag.", "Viele Grüße"},
		{"Sie kommt.\n\nMit freundlichen Grüßen\n\nIhr Jonas Keller\nMüller Bau", "Sie kommt.", "Mit freundlichen Grüßen"},
		{"Sie kommt.\n\nVielen Dank und herzliche Grüße aus Köln\nJonas", "Sie kommt.", "Vielen Dank und herzliche Grüße aus Köln"},
		{"It arrives on Monday.\n\nBest regards,\nJonas", "It arrives on Monday.", "Best regards"},
		{"It arrives on Monday.\n\nKind regards", "It arrives on Monday.", "Kind regards"},
		{"Sie kommt.\n\nLG Jonas", "Sie kommt.", "LG"},
		{"Bitte kurz bestätigen.\n\nVielen Dank!\nJonas Keller", "Bitte kurz bestätigen.\n\nVielen Dank!", ""},
		// What says something more stays as it is.
		{"Sie kommt.\n\nViele Grüße\nJonas\n\nPS: Die Farbe ist Grün.", "Sie kommt.\n\nViele Grüße\nJonas\n\nPS: Die Farbe ist Grün.", ""},
		{"Viele Grüße an Ihre Kollegin, sie hatte recht.", "Viele Grüße an Ihre Kollegin, sie hatte recht.", ""},
		{"Am Montag kommt\nJonas Keller", "Am Montag kommt\nJonas Keller", ""},
		{"Best price is 5 euros.", "Best price is 5 euros.", ""},
		{"", "", ""},
	} {
		body, bye := Goodbye(c[0], theirs)
		if body != c[1] || bye != c[2] {
			t.Errorf("%q\n text %q\n bye  %q", c[0], body, bye)
		}
		if again, b := Goodbye(body, theirs); again != body || b != "" {
			t.Errorf("%q changes a second time: %q %q", body, again, b)
		}
	}
	for sig, want := range map[string]string{
		"Viele Grüße\nIda Brandt":                   "Best regards\nIda Brandt",
		"Mit freundlichen Grüßen,\n\nIda\nRösterei": "Best regards\nIda\nRösterei",
		"Best regards\nIda":                         "Best regards\nIda",
		"Ida Brandt\nRösterei Morgenrot":            "Ida Brandt\nRösterei Morgenrot", // no closing line, and none is made up
	} {
		if got := Signature(sig, ByeFor("en", sig)); got != want {
			t.Errorf("%q below an English mail: %q", sig, got)
		}
	}
	if got := Signature("Kind regards\nIda", ByeFor("de", "Kind regards\nIda")); got != "Viele Grüße\nIda" {
		t.Error(got)
	}
}
