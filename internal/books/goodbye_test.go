package books

import (
	"strings"
	"testing"
)

// A mail ends once, with the company's own goodbye, and in the language it is written in.
func TestAMailEndsOnce(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	const ours, theirs = "\n\nViele Grüße\nMia Sommer", "\n\nBest regards\nMia Sommer"
	for in, want := range map[string]string{
		"": "",
		"Guten Tag,\n\nanbei die Rechnung …. Danke für den schönen Auftrag.":                          "Guten Tag,\n\nanbei die Rechnung …. Danke für den schönen Auftrag." + ours,
		"Guten Tag,\n\nanbei die Rechnung.\n\nMit freundlichen Grüßen\nTischlerei Sommer GmbH":        "Guten Tag,\n\nanbei die Rechnung." + ours,
		"Guten Tag,\n\nanbei die Rechnung." + ours:                                                    "Guten Tag,\n\nanbei die Rechnung." + ours,
		"Hello Tom,\n\nplease find attached the invoice for your table.\n\nKind regards,\nMia Sommer": "Hello Tom,\n\nplease find attached the invoice for your table." + theirs,
		"Guten Tag,\n\nanbei die Rechnung.\n\nViele Grüße\nMia Sommer\n\nPS: Der Lack kommt morgen.":  "Guten Tag,\n\nanbei die Rechnung.\n\nViele Grüße\nMia Sommer\n\nPS: Der Lack kommt morgen.",
	} {
		if got := o.signed(o.ctx, in); got != want || o.signed(o.ctx, got) != got {
			t.Errorf("%q:\n%q\nwant\n%q", in, got, want)
		}
	}
	for _, in := range []string{"Ja, das geht am Montag.", "Guten Tag Herr Kaya,\n\nJa, das geht am Montag.\n\nViele Grüße\nMia Sommer", "Hallo,\nJa, das geht am Montag."} {
		if got := o.bare(o.ctx, in); got != "Ja, das geht am Montag." {
			t.Errorf("%q: %q", in, got)
		}
	}
	// An English customer of a company that signs in German.
	d := do[DocumentView](o, "createDocument", `{"customer":{"name":"Tom Reed","country":"GB","email":"tom@reed.example"},"lang":"en","from":"2026-03-02","lines":[{"title":"Table","qty":1,"price":100}]}`)
	if m := o.send(d.ID).Mails[0]; !strings.HasSuffix(m.Text, theirs) || strings.Contains(m.Text, "Grüße") {
		t.Error(m.Text)
	}
	// What a person typed goes out as they typed it.
	d = do[DocumentView](o, "createDocument", `{"customer":{"name":"Café Lindgren","email":"anna@lindgren.example"},"from":"2026-03-02","lines":[{"title":"Tisch","qty":1,"price":100}]}`)
	if m := do[DocumentView](o, "sendDocument", `{"id":`+num(d.ID)+`,"text":"Bis Montag, eure Mia"}`).Mails[0]; !strings.HasPrefix(m.Text, "Bis Montag, eure Mia") || strings.Contains(m.Text, "Grüße") {
		t.Error(m.Text)
	}
}
