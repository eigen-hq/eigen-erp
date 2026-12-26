package books

import (
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/fault"
)

// TestWhoGetsThePaper gives customers by name and address and looks at whom the paper goes to: never to somebody
// whose name is only alike.
func TestWhoGetsThePaper(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	to := func(customer string) (int64, string) {
		d := do[DocumentView](o, "createDocument", `{"kind":"quote","customer":`+customer+`,"lines":[{"title":"Regal","qty":1,"unit":"piece","price":100}]}`)
		return d.Partner, d.Doc.Buyer.Name + ", " + d.Doc.Buyer.City
	}
	nils, _ := to(`{"name":"E2E Kunde Nils","street":"Weg 1","zip":"50667","city":"Köln","email":"nils@kunde.example"}`)
	koeln, _ := to(`{"name":"Hotel Adler Köln GmbH","street":"Domplatz 1","zip":"50667","city":"Köln"}`)
	peter, _ := to(`{"name":"Peter Müller","street":"Ring 5","zip":"50667","city":"Köln"}`)
	weber, _ := to(`{"name":"Weber GmbH","street":"Hof 2","zip":"10115","city":"Berlin","contact":"Lisa Weber"}`)
	for _, c := range []struct {
		customer string
		id       int64 // 0: somebody new
		buyer    string
	}{
		{`{"name":"E2E Kunde Falsch","street":"Allee 9","zip":"10115","city":"Berlin"}`, 0, "E2E Kunde Falsch, Berlin"},
		{`{"name":"E2E Kunde Falsch"}`, -1, "E2E Kunde Falsch, Berlin"}, // the one from the line before
		{`{"name":"E2E Kunde Nils"}`, nils, "E2E Kunde Nils, Köln"},
		{`{"name":"E2E-Kunde Nils","email":"NILS@kunde.example"}`, nils, "E2E Kunde Nils, Köln"},
		{`{"name":"Adler"}`, koeln, "Hotel Adler Köln GmbH, Köln"},
		{`{"name":"Hotel Adler","street":"Domplatz 1","zip":"50667","city":"Köln"}`, koeln, "Hotel Adler Köln GmbH, Köln"},
		{`{"name":"Hotel Adler Kiel"}`, 0, "Hotel Adler Kiel, "},
		{`{"name":"Hotel Adler Bonn GmbH","street":"Markt 2","zip":"53111","city":"Bonn"}`, 0, "Hotel Adler Bonn GmbH, Bonn"},
		{`{"name":"peter mueller","street":"Ring 5","zip":"50667","city":"Köln"}`, peter, "Peter Müller, Köln"},
		{`{"name":"Peter Müller","street":"Seestraße 3","zip":"80331","city":"München"}`, 0, "Peter Müller, München"},
		{`{"name":"Weber Berlin"}`, weber, "Weber GmbH, Berlin"},
		{`{"name":"Lisa Weber"}`, weber, "Weber GmbH, Berlin"},
		{`{"name":"Weber Gartenbau"}`, 0, "Weber Gartenbau, "}, // more than we know of anybody: not the Weber we know
	} {
		n := one[int64](o, `SELECT max(id) FROM partner`)
		id, buyer := to(c.customer)
		if fresh := id > n; buyer != c.buyer || fresh != (c.id == 0) || c.id > 0 && id != c.id {
			t.Errorf("%s went to %d, %s", c.customer, id, buyer)
		}
	}
	// A name that fits two is asked about, with what tells them apart.
	for _, x := range [][2]string{
		{"createDocument", `{"kind":"quote","customer":{"name":"Hotel Adler"},"lines":[]}`},
		{"getPartner", `{"name":"Hotel Adler"}`},
		{"createDocument", `{"kind":"quote","customer":{"name":"Peter Müller"},"lines":[]}`},
	} {
		_, err := o.R.Run(o.ctx, x[0], []byte(x[1]))
		if f := fault.Of(err); f == nil || f.Code != "which-partner" || !strings.Contains(f.Says.De, " oder ") || !strings.Contains(f.Says.De, " in ") {
			t.Errorf("%s %s: %v", x[0], x[1], err)
		}
	}
	_, err := o.R.Run(o.ctx, "getPartner", []byte(`{"name":"Weber Tiefbau"}`))
	if f := fault.Of(err); f == nil || f.Code != "no-partner" || !strings.Contains(f.Says.De, "Weber GmbH") {
		t.Errorf("who has a name like it: %v", err)
	}
	// A bill never waits for such a question: it comes from any branch, and from somebody new when unclear.
	bill := func(supplier string) int64 {
		return do[ExpenseView](o, "createExpense", `{"supplier":`+supplier+`,"date":"2026-03-01","gross":119,"category":"office","tax":"19","how":"card"}`).Partner
	}
	main := bill(`{"name":"Papier Union GmbH","zip":"22297","city":"Hamburg"}`)
	if a, b := bill(`{"name":"Papier Union","zip":"50667","city":"Köln"}`), bill(`{"name":"Papier Union Service GmbH"}`); a != main || b != main {
		t.Errorf("%d and %d, want %d", a, b, main)
	}
	if a := bill(`{"name":"Hotel Adler"}`); a <= main {
		t.Errorf("a bill of one of two hotels went to %d", a)
	}
}

// TestWhoReadsWhichLanguage: somebody in Hamburg gets a German quote, also from a company whose app speaks English.
func TestWhoReadsWhichLanguage(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.Config.Lang = "en"
	for customer, lang := range map[string]string{
		`{"name":"Nordlicht GmbH","city":"Hamburg","country":"DE"}`:  "de",
		`{"name":"Elbe Druck","zip":"20095","city":"Hamburg"}`:       "de",
		`{"name":"Alpenblick","country":"at"}`:                       "de",
		`{"name":"Atelier Duval SARL","city":"Lyon","country":"FR"}`: "en",
		`{"name":"Miller Ltd","city":"London","country":"GB"}`:       "en",
		// Nothing is known but how to write to them: as the app speaks.
		`{"name":"Somebody Else","email":"else@mail.example"}`: "en",
	} {
		d := do[DocumentView](o, "createDocument", `{"kind":"quote","customer":`+customer+`,"lines":[{"title":"Regal","qty":1,"unit":"piece","price":100}]}`)
		if d.Doc.Lang != lang {
			t.Errorf("%s gets %q", customer, d.Doc.Lang)
		}
	}
	// What was named wins, and the ones of a list are no different.
	do[any](o, "savePartner", `{"change":{"party":{"name":"Weser Yachts","city":"Bremen","country":"DE"},"lang":"en"}}`)
	do[any](o, "savePartner", `{"change":{"party":{"name":"Kiel Werft","country":"DE"}}}`)
	do[any](o, "bringList", `{"as":"customers","words":"Name;Ort;Land\nLeine Bau;Hannover;Deutschland\nRhone Vins;Lyon;Frankreich\n"}`)
	for name, lang := range map[string]string{"Weser Yachts": "en", "Kiel Werft": "de", "Leine Bau": "de", "Rhone Vins": "en"} {
		if got := one[string](o, `SELECT lang FROM partner WHERE name=?`, name); got != lang {
			t.Errorf("%s gets %q", name, got)
		}
	}
}
