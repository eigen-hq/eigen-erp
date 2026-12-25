package books

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

// A quote without an answer: one kind question after a week, none to somebody who is talking to us, and
// never a second one by itself.
func TestQuietQuotes(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.day(2026, time.September, 1) // a Tuesday, the quotes are good until 1 October
	q := o.quote(theke)
	asks := func() int {
		n := 0
		for _, c := range o.cards() {
			if c.Kind == "quote" {
				n++
			}
		}
		return n
	}
	rule := func(day int) { o.t.Helper(); o.day(2026, time.September, day); o.job(o.askAll) }
	rule(7)
	if asks() != 0 {
		t.Fatal("six days are too soon")
	}
	rule(8)
	c := o.card("quote")
	if !strings.Contains(c.Title, "Neue Theke") || !strings.Contains(c.Why, "7 Tagen") {
		t.Fatalf("%+v", c)
	}
	m := do[Mail](o, "getFollowUp", `{"id":`+num(q.ID)+`}`)
	for _, s := range []string{q.Number, "01.09.2026", "Es gilt noch bis 01.10.2026", "gleich annehmen:\nhttp://", "kurzes Nein"} {
		if !strings.Contains(m.Text, s) {
			t.Errorf("%q is not in\n%s", s, m.Text)
		}
	}

	// They ask something: the question comes first, and the days start again with our answer.
	if w := customer(o)("POST", q.Link.URL, url.Values{"do": {"ask"}, "name": {"Lina"}, "text": {"Geht auch Buche?"}}); w.Code != 303 {
		t.Fatal(w.Code)
	}
	if asks() != 0 {
		t.Fatal("they spoke up, the question is not needed")
	}
	rule(9)
	if asks() != 0 {
		t.Fatal("their question waits for us")
	}
	r := do[DocumentView](o, "getDocument", `{"id":`+num(q.ID)+`}`).Replies[0]
	do[DocumentView](o, "answerQuestion", `{"reply":`+num(r.ID)+`,"text":"Ja, gern."}`)
	rule(14)
	if asks() != 0 {
		t.Fatal("five days after our answer")
	}
	rule(16)
	sent := len(o.mails)
	do[any](o, "acceptProposal", `{"id":`+num(o.card("quote").ID)+`}`)
	if len(o.mails) != sent+1 || len(o.mails[sent].Files) != 1 {
		t.Fatalf("%d mails", len(o.mails)-sent)
	}
	o.refused("sendFollowUp", `{"id":`+num(q.ID)+`}`, "asked-today")
	rule(28)
	if asks() != 0 {
		t.Fatal("nobody is asked twice by itself")
	}

	// Allowed to go alone, and one that runs out soon does not wait a week.
	o.day(2026, time.September, 14)
	do[any](o, "updateCompany", `{"change":{"alone":{"quotes":true},"quoteDays":5}}`)
	short := o.quote(theke)
	sent = len(o.mails)
	rule(15)
	if len(o.mails) != sent {
		t.Fatal("a day is not enough")
	}
	rule(16)
	if len(o.mails) != sent+1 || do[DocumentView](o, "getDocument", `{"id":`+num(short.ID)+`}`).AskedAt == "" {
		t.Fatalf("%d mails", len(o.mails)-sent)
	}
	do[DocumentView](o, "answerQuote", `{"id":`+num(short.ID)+`,"yes":true}`)
	o.refused("getFollowUp", `{"id":`+num(short.ID)+`}`, "answered")
}
