package books

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// "Write the café an invoice for 480 euros and send it": an agent asked for the day, for what it was and for
// the tax before it did anything. Now what nobody said is assumed, and one yes sends it.
func TestOneSentenceIsAnInvoice(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	me := o.ctx
	ai := who.As(o.ctx, who.Chat)
	write := func(in string) DocumentView {
		t.Helper()
		o.ctx = ai
		defer func() { o.ctx = me }()
		return do[DocumentView](o, "createDocument", in)
	}
	d := write(`{"customer":` + cafe + `,"sum":480}`)
	if len(d.Gaps) > 0 || d.Net != 48000 || d.Gross != 57120 || d.Doc.From != o.Today() || d.Doc.Lines[0].Title != "Leistung nach Absprache" || !slices.Equal(d.Assumed, []string{"when", "vague", "net"}) {
		t.Fatalf("%+v %v", d.Doc, d.Assumed)
	}
	s, err := o.readSend(me, sendIn{ID: d.ID}, "de")
	for _, want := range []string{"Das hat niemand gesagt, ich habe es angenommen: Geleistet am 02.03.2026.", "„Leistung nach Absprache“", "480,00 € ohne Umsatzsteuer, 571,20 € mit ihr."} {
		if err != nil || !strings.Contains(noNBSP(s), want) {
			t.Errorf("%v: %q is missing in %s", err, want, noNBSP(s))
		}
	}
	// What somebody says about it is assumed no more, and the rest stays.
	d = do[DocumentView](o, "updateDocument", `{"id":`+num(d.ID)+`,"change":{"sum":480,"sumIs":"gross"}}`)
	if d.Net != 40336 || d.Gross != 48000 || !slices.Equal(d.Assumed, []string{"when", "vague"}) {
		t.Fatal(d.Net, d.Gross, d.Assumed)
	}
	d = do[DocumentView](o, "updateDocument", `{"id":`+num(d.ID)+`,"change":{"from":"2026-02-27"}}`)
	d.Doc.Lines[0].Title = "Theke geölt"
	lines, _ := json.Marshal(d.Doc.Lines)
	d = do[DocumentView](o, "updateDocument", `{"id":`+num(d.ID)+`,"change":{"lines":`+string(lines)+`}}`)
	if len(d.Assumed) > 0 || d.Gross != 48000 {
		t.Fatal(d.Assumed, d.Gross)
	}
	do[DocumentView](o, "sendDocument", `{"id":`+num(d.ID)+`}`)

	// The next time it is likely the same again; a project that runs says it better, and one they name is no guess.
	if d = write(`{"customer":` + cafe + `,"sum":100,"sumIs":"net","from":"2026-03-01"}`); d.Doc.Lines[0].Title != "Theke geölt" || !slices.Equal(d.Assumed, []string{"what"}) {
		t.Fatal(d.Doc.Lines, d.Assumed)
	}
	p := do[ProjectView](o, "saveProject", `{"change":{"name":"Regale","customer":`+cafe+`}}`).Project
	if d = write(`{"customer":` + cafe + `,"sum":100}`); d.Doc.Lines[0].Title != "Regale" || !slices.Equal(d.Assumed, []string{"when", "what", "net"}) {
		t.Fatal(d.Doc.Lines, d.Assumed)
	}
	if d = write(`{"project":` + num(p.ID) + `,"sum":100,"sumIs":"net"}`); d.Doc.Lines[0].Title != "Regale" || !slices.Equal(d.Assumed, []string{"when"}) {
		t.Fatal(d.Doc.Lines, d.Assumed)
	}
	do[DocumentView](o, "sendDocument", `{"id":`+num(d.ID)+`}`)
	if d = o.paper(d.ID); len(d.Assumed) > 0 {
		t.Fatal("an invoice that is out still says what was assumed", d.Assumed)
	}

	// A person is told prices with the tax in them.
	jo := do[struct{ Partner Partner }](o, "savePartner", `{"change":{"party":{"name":"Jo Brandt","street":"Weg 1","zip":"50667","city":"Köln","email":"jo@brandt.example"},"private":true}}`).Partner
	if d = write(`{"partner":` + num(jo.ID) + `,"lines":[{"title":"Stuhl geleimt"}],"sum":59.5}`); d.Gross != 5950 || d.Net != 5000 || !slices.Equal(d.Assumed, []string{"when", "gross"}) {
		t.Fatal(d.Net, d.Gross, d.Assumed)
	}
	// A quote has no day of the work, and one sum does not spread over two lines.
	if d = write(`{"kind":"quote","customer":` + cafe + `,"title":"Tresen","sum":900}`); d.Doc.Lines[0].Title != "Tresen" || !slices.Equal(d.Assumed, []string{"net"}) {
		t.Fatal(d.Doc.Lines, d.Assumed)
	}
	o.refused("createDocument", `{"customer":`+cafe+`,"sum":100,"lines":[{"title":"A"},{"title":"B"}]}`, "input")

	// Who writes it on the page sees what is empty and is not overruled.
	if d = do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"lines":[{"title":"Tisch","qty":1,"unit":"piece","price":10}]}`); len(d.Assumed) > 0 || len(d.Gaps) != 1 {
		t.Fatal(d.Assumed, d.Gaps)
	}

	// An agent that passes on another sum has not been told about the tax either, and what a person said is no guess.
	change := func(d DocumentView, in string) DocumentView {
		t.Helper()
		o.ctx = ai
		defer func() { o.ctx = me }()
		return do[DocumentView](o, "updateDocument", `{"id":`+num(d.ID)+`,"change":`+in+`}`)
	}
	if d = change(write(`{"customer":`+cafe+`,"title":"Tresen","from":"2026-03-01","sum":480}`), `{"sum":500}`); d.Gross != 59500 || !slices.Equal(d.Assumed, []string{"net"}) {
		t.Fatal(d.Gross, d.Assumed)
	}
	if d = change(write(`{"customer":`+cafe+`,"title":"Tresen","from":"2026-03-01"}`), `{"sum":500}`); d.Doc.Lines[0].Title != "Tresen" || !slices.Equal(d.Assumed, []string{"net"}) {
		t.Fatal(d.Doc.Lines, d.Assumed)
	}
	if d = change(write(`{"customer":`+cafe+`}`), `{"from":"2026-02-27"}`); len(d.Assumed) > 0 {
		t.Fatal("a day they said counts as assumed", d.Assumed)
	}
	if d = change(d, `{"lines":[{"title":"Tresen","qty":1,"price":500}]}`); len(d.Assumed) > 0 {
		t.Fatal(d.Assumed)
	}

	// The sum is what it comes to, whatever else stands on the line, and nothing that was said gets lost.
	for in, want := range map[string]string{
		`"lines":[{"title":"Beratung","qty":12,"unit":"Stunden"}]`:   "12 hour 40,00 €",
		`"lines":[{"title":"Beratung","qty":7,"unit":"hour"}]`:       "1 flat 480,00 € 7 Stunden",
		`"lines":[{"title":"Tisch","discount":10}]`:                  "1 flat 480,00 €",
		`"kind":"quote","lines":[{"title":"Tisch","optional":true}]`: "1 flat 480,00 €",
	} {
		d = write(`{"customer":` + cafe + `,"sum":480,"sumIs":"net",` + in + `}`)
		l := d.Doc.Lines[0]
		if got := strings.TrimSpace(l.Qty.Decimal() + " " + l.Unit + " " + noNBSP(l.Price.Text("de", "EUR")) + " " + l.Text); got != want || d.Net != 48000 {
			t.Errorf("%s: %s, %d", in, got, d.Net)
		}
	}
	paris := `{"name":"Atelier Paris","street":"Rue 1","zip":"75001","city":"Paris","country":"FR","vatId":"FR40303265045","email":"a@paris.example"}`
	if d = write(`{"customer":` + paris + `,"sum":480,"lines":[{"title":"Tisch","unit":"piece"}]}`); d.Doc.Lines[0].Vat != vat.EUGoods || d.Gross != 48000 {
		t.Fatal("a table became a service", d.Doc.Lines)
	}

	// Not every sum can be met with tax in it. It says so, and keeps what was said.
	d = write(`{"partner":` + num(jo.ID) + `,"title":"Knauf","sum":13}`)
	for _, read := range []func(context.Context, sendIn, string) (string, error){o.readSend, o.readIssue} {
		if s, err := read(me, sendIn{ID: d.ID}, "de"); err != nil || d.Said != 1300 || d.Gross != 1299 || !strings.Contains(noNBSP(s), "Genau 13,00 € gehen mit der Umsatzsteuer nicht auf") || !strings.Contains(s, "angenommen") {
			t.Fatal(d.Said, d.Gross, s, err)
		}
	}

	// Without tax there is nothing to ask about it.
	o = newOffice(t)
	me, ai = o.ctx, who.As(o.ctx, who.Chat)
	do[CompanyView](o, "updateCompany", `{"change":{"tax":{"small":true}}}`)
	if d = write(`{"customer":` + weber + `,"sum":480}`); d.Gross != 48000 || !slices.Equal(d.Assumed, []string{"when", "vague"}) {
		t.Fatal(d.Gross, d.Assumed)
	}
}

// Tax comes out of a sum so that the paper shows that sum again, or a cent less where none fits.
func TestWithout(t *testing.T) {
	t.Parallel()
	for sum := amount.Cents(1); sum < 200000; sum += 7 {
		for _, r := range []amount.Rate{0, 700, 1900} {
			if g := with(without(sum, r), r); g > sum || g < sum-1 {
				t.Fatalf("%d at %d becomes %d", sum, r, g)
			}
		}
	}
}

// After a question and its answer an agent fills in every field itself, and then nothing stood on the card as
// assumed (F58, the test cell, 2026-12-26: 399.99 euros, "Leistung pauschal").
func TestWhatNobodySaidIsAssumed(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	me := o.ctx
	turn := func(talk int64, role, text string) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"text": text})
		if _, err := o.DB.Insert(me, "kit_turn", store.Set{"talk": talk, "role": role, "body": string(body), "at": o.stamp()}); err != nil {
			t.Fatal(err)
		}
	}
	says := func(words ...string) context.Context {
		t.Helper()
		talk, err := o.DB.Insert(me, "kit_talk", store.Set{"sub": who.From(me).Sub, "at": o.stamp(), "last_at": o.stamp()})
		if err != nil {
			t.Fatal(err)
		}
		for i, w := range words {
			turn(talk, []string{"user", "assistant"}[i%2], w)
		}
		return desk.InTalk(who.As(me, who.Chat), talk)
	}
	do := func(ctx context.Context, name, in string) DocumentView {
		t.Helper()
		o.ctx = ctx
		defer func() { o.ctx = me }()
		return do[DocumentView](o, name, in)
	}
	same := func(l []string, want ...string) bool {
		return len(l) == len(want) && !slices.ContainsFunc(want, func(x string) bool { return !slices.Contains(l, x) })
	}
	today := o.Today().String()
	for _, c := range []struct {
		name, line, rest string
		says             []string
		gross            amount.Cents
		want             []string
	}{
		{"the find", `{"title":"Leistung pauschal","qty":1,"unit":"flat","price":399.99}`, `"from":"` + today + `"`,
			[]string{"Schreib dem Café eine Rechnung", "Über welchen Betrag?", "399,99 €"}, 47599, []string{"vague", "when", "net"}},
		{"another field for the sum", `{"title":"Leistung pauschal"}`, `"sum":399.99,"sumIs":"net","from":"` + today + `"`,
			[]string{"Schreib dem Café eine Rechnung über 399,99"}, 47599, []string{"vague", "when", "net"}},
		{"a guess that sounds good", `{"title":"Theke geölt","qty":1,"price":1200}`, `"from":"` + today + `"`,
			[]string{"Rechnung ans Café, 1.200 Euro"}, 142800, []string{"what", "when", "net"}},
		{"all of it was said", `{"title":"Reparatur der Treppe","qty":1,"unit":"piece","price":1200}`, `"from":"` + today + `"`,
			[]string{"Rechnung ans Café, 1200 netto, wir haben heute die Treppe repariert"}, 142800, nil},
		{"hours have a price of their own", `{"title":"Treppe repariert","qty":12,"unit":"hour","price":80}`, `"from":"2026-02-27"`,
			[]string{"12 Stunden zu 80 Euro ans Café für die Treppe vom 27.2."}, 114240, nil},
		{"a price nobody named was looked up", `{"title":"Treppe","qty":1,"price":336.13}`, `"from":"2026-02-27"`,
			[]string{"Die Treppe vom Freitag, Preis wie immer"}, 40000, nil},
	} {
		d := do(says(c.says...), "createDocument", `{"customer":`+cafe+`,"lines":[`+c.line+`],`+c.rest+`}`)
		if (d.Gross-c.gross).Abs() > 1 || !same(d.Assumed, c.want...) || !same(d.Guessed, c.want...) {
			t.Errorf("%s: %d %v %v", c.name, d.Gross, d.Assumed, d.Guessed)
		}
	}

	// A draft first and the rest after the question: it is the same.
	ctx := says("Schreib dem Café eine Rechnung", "Über welchen Betrag?", "399,99")
	d := do(ctx, "createDocument", `{"customer":`+cafe+`}`)
	d = do(ctx, "updateDocument", `{"id":`+num(d.ID)+`,"change":{"lines":[{"title":"Leistung pauschal","qty":1,"price":399.99}]}}`)
	if d.Gross != 47599 || !slices.Equal(d.Guessed, []string{"when", "vague", "net"}) {
		t.Fatal(d.Gross, d.Assumed, d.Guessed)
	}
	// What a person puts right is assumed no more, but the choice stays, also when they come back later (F57).
	d = do(me, "updateDocument", `{"id":`+num(d.ID)+`,"change":{"sum":399.99,"sumIs":"gross"}}`)
	if d.Gross != 39999 || !same(d.Assumed, "when", "vague") || !same(d.Guessed, "when", "vague", "net") {
		t.Fatal(d.Gross, d.Assumed, d.Guessed)
	}
	if d = do(me, "updateDocument", `{"id":`+num(d.ID)+`,"change":{"sum":399.99,"sumIs":"net"}}`); d.Gross != 47599 || !slices.Contains(d.Guessed, "net") {
		t.Fatal(d.Gross, d.Guessed)
	}
	// With prices of their own there is no sum left to ask about.
	if d = do(me, "updateDocument", `{"id":`+num(d.ID)+`,"change":{"lines":[{"title":"Tisch","qty":1,"price":10},{"title":"Stuhl","qty":1,"price":5}]}}`); !slices.Equal(d.Guessed, []string{"when"}) {
		t.Fatal(d.Guessed)
	}

	// An assistant of their own tells nobody its talk: only a name that says nothing is seen through.
	if d = do(who.As(me, who.Assistant), "createDocument", `{"customer":`+cafe+`,"from":"`+today+`","lines":[{"title":"Dienstleistung","qty":1,"price":400}]}`); !slices.Equal(d.Assumed, []string{"vague"}) {
		t.Fatal(d.Assumed)
	}
}

func TestWhatSomebodySaid(t *testing.T) {
	t.Parallel()
	for title, want := range map[string]bool{"Leistung pauschal": true, "Leistung nach Absprache": true, "Dienstleistungen": true, "Work as agreed": true, "Beratung": false, "Pauschale für die Anfahrt": false, "Leistungsschalter getauscht": false, "": false, "2026": false} {
		if saysNothing(title) != want {
			t.Errorf("%q: %v", title, !want)
		}
	}
	for text, want := range map[string]bool{"am 12.3. fertig": true, "letzten Dienstag": true, "Rechnung über 480. Danke": false, "480 Euro an Klee": false, "vom 3. März": true, "2026-03-01": true, "for the work yesterday": true, "das war heute": true} {
		if saysWhen.MatchString(folded(text)) != want {
			t.Errorf("%q names a day: %v", text, !want)
		}
	}
	for text, want := range map[string]bool{"480 netto": true, "480 inkl. MwSt.": true, "480 plus VAT": true, "480 zzgl. USt": true, "480 Euro für das Netzwerk": false, "Mustermann über 480": false} {
		if saysTax.MatchString(folded(text)) != want {
			t.Errorf("%q speaks of tax: %v", text, !want)
		}
	}
	s := spoken{folded("Über 1.234,50 € oder 80 die Stunde, und 399.99.")}
	for c, want := range map[amount.Cents]bool{123450: true, 8000: true, 39999: true, 39900: false} {
		if s.sum(c) != want {
			t.Errorf("%d: %v", c, !want)
		}
	}
}
