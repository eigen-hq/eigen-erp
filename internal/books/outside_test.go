package books

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/who"
)

// What can go wrong between the office and the world: mails, customers' pages, and what an AI or a
// colleague may not do on the side.

var pageLink = regexp.MustCompile(`/p/[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*`)

// A customer says yes on their page while somebody at the office saves: neither waits for the other for ever.
func TestAYesWhileSomebodySaves(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.confirmed()
	p := o.quote(theke).Partner
	var w sync.WaitGroup
	done := make(chan struct{})
	for range 3 {
		q := o.quote(theke).ID
		w.Go(func() {
			if err := o.hear(o.ctx, q, saying{Kind: accepted, Name: "Anna"}); err != nil {
				t.Error(err)
			}
		})
		w.Go(func() {
			for range 5 {
				_, _ = o.R.Run(o.ctx, "savePartner", []byte(`{"id":`+num(p)+`,"change":{"note":"x"}}`))
			}
		})
	}
	go func() { w.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("they wait for each other")
	}
}

// What went out is noted, also when the person closes the page meanwhile. And nothing goes out twice.
func TestNothingGoesTwice(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.confirmed()
	d := o.invoice(cafe)
	o.day(2026, time.April, 20)
	n, send := len(o.mails), o.Post
	ctx, stop := context.WithCancel(o.ctx)
	o.Post = func(c context.Context, w mail.Who, m mail.Out) error { defer stop(); return send(c, w, m) }
	_, _ = o.R.Run(ctx, "sendReminder", []byte(`{"documents":[`+num(d.ID)+`]}`))
	o.Post = send
	o.refused("sendReminder", `{"documents":[`+num(d.ID)+`]}`, "reminded-today")
	if len(o.mails)-n != 1 || len(o.paper(d.ID).Mails) != 2 {
		t.Errorf("%d reminders went out, %+v are kept", len(o.mails)-n, o.paper(d.ID).Mails)
	}

	q := o.quote(theke)
	if err := o.hear(o.ctx, q.ID, saying{Kind: accepted, Name: "Anna", Mail: "anna@lindgren.example"}); err != nil {
		t.Fatal(err)
	}
	yes := one[int64](o, `SELECT max(id) FROM reply`)
	if err := o.hear(o.ctx, d.ID, saying{Kind: question, Name: "Anna", Text: "Wann?", Mail: "anna@lindgren.example"}); err != nil {
		t.Fatal(err)
	}
	asked := one[int64](o, `SELECT max(id) FROM reply`)
	n = len(o.mails)
	for range 2 {
		o.job(func(ctx context.Context) error { return o.confirm(ctx, documentID{yes}) })
		do[DocumentView](o, "answerQuestion", `{"reply":`+num(asked)+`,"text":"Morgen."}`)
	}
	if len(o.mails)-n != 2 {
		t.Errorf("%d mails for one confirmation and one answer", len(o.mails)-n)
	}
}

// Papers and pages of one customer are nobody else's to see.
func TestCustomersSeeOnlyTheirs(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.confirmed()
	visit := customer(o)
	d := o.invoice(cafe)
	at := pageLink.FindString(o.lastMail().Text)
	draft := do[Cancelled](o, "cancelInvoice", `{"id":`+num(d.ID)+`,"again":true}`).Draft
	do[DocumentView](o, "updateDocument", `{"id":`+num(draft)+`,"change":{"partner":0,"customer":`+weber+`}}`)
	other := do[DocumentView](o, "sendDocument", `{"id":`+num(draft)+`}`)
	body := visit("GET", at, nil).Body.String()
	if !strings.Contains(body, "storniert") || strings.Contains(body, other.Number) || slices.ContainsFunc(pageLink.FindAllString(body, -1), func(l string) bool { return l != "/p/letter.ttf" && !strings.HasPrefix(l, at) }) {
		t.Errorf("the page of the first customer leads to %s", other.Number)
	}
	x := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"lines":[{"title":"Tisch","qty":1,"unit":"piece","price":100}]}`)
	o.refused("updateDocument", `{"id":`+num(x.ID)+`,"change":{"with":[`+num(other.PDF)+`]}}`, "somebody-elses")

	// A page was closed because the mail went astray: what is sent again has an address that works.
	put := mailServer(t, o)
	d = o.invoice(cafe)
	at = pageLink.FindString(o.lastMail().Text)
	put("INBOX", returned(o.lastMail().ID, "anna@lindgren.example", "5.1.1", "550 user unknown"))
	o.collectNow()
	do[DocumentView](o, "closeLink", `{"id":`+num(d.ID)+`}`)
	do[Sent](o, "sendAgain", `{"id":`+num(o.paper(d.ID).Mails[0].ID)+`,"to":"info@lindgren.example"}`)
	if again := pageLink.FindString(o.lastMail().Text); again == at || visit("GET", again, nil).Code != 200 || visit("GET", at, nil).Code == 200 {
		t.Errorf("%s was closed, the mail names %s", at, again)
	}
}

// Whatever lies in the mailbox, the mails behind it are read, and each stands with its paper.
func TestAMailboxGoesOn(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	put := mailServer(t, o)
	in := "Shared Folders/" + officeAt + "/INBOX"
	q, i := o.quote(theke), o.invoice(cafe)
	put(in, written("anna@lindgren.example", "off@x", o.lastMail().ID, "Re: Rechnung", "Eine Frage"))
	if err := o.setBox(o.ctx, officeAt, box{Bills: true}); err != nil { // nobody let us read answers
		t.Fatal(err)
	}
	o.collectNow()
	if n := one[int](o, `SELECT count(*) FROM reply`); n != 0 {
		t.Errorf("%d answers were read", n)
	}
	if err := o.setBox(o.ctx, officeAt, box{Writes: true}); err != nil {
		t.Fatal(err)
	}
	var many strings.Builder
	for i := range 33000 {
		fmt.Fprintf(&many, " <%d@x>\n", i)
	}
	put(in, "From: x@stranger.example\nTo: <"+officeAt+">\nSubject: hi\nMessage-ID: <many@x>\nReferences:"+many.String()+"Content-Type: text/plain\n\nhi\n")
	put(in, "From: anna@lindgren.example\nTo: <"+officeAt+">\nSubject: Zu "+q.Number+"\nMessage-ID: <q@x>\nContent-Type: text/plain\n\nJa, das nehmen wir.\n")
	put(in, "From: anna@lindgren.example\nTo: <"+officeAt+">\nSubject: Zu "+i.Number+"0\nMessage-ID: <n@x>\nContent-Type: text/plain\n\nEtwas ganz anderes.\n")
	var w sync.WaitGroup
	for range 3 { // the clock and a person at once
		w.Go(func() { _ = o.collect(who.With(o.ctx, who.App(who.Rule, "de"))) })
	}
	w.Wait()
	if on, n := one[int64](o, `SELECT coalesce(max(document),0) FROM reply`), one[int](o, `SELECT count(*) FROM reply`); on != q.ID || n != 1 {
		t.Errorf("%d answers, the last with paper %d, want one with %d", n, on, q.ID)
	}
}

// A mail that did not arrive stops nobody else, and is not sent again for nothing.
func TestAfterAMailCameBack(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	put := mailServer(t, o)
	do[CompanyView](o, "updateCompany", `{"change":{"alone":{"reminders":true}}}`)
	a, b, z := o.invoice(cafe), o.invoice(cafe), o.invoice(weber)
	send := o.Post
	o.Post = func(c context.Context, w mail.Who, m mail.Out) error {
		if strings.Contains(m.To[0].Address, "lindgren") {
			return fault.New(502, "mail-refused", "Nein. | | ", "No. | | ")
		}
		return send(c, w, m)
	}
	o.day(2026, time.April, 20)
	o.job(o.chase)
	if n := one[int](o, `SELECT count(*) FROM reminder WHERE document=?`, z.ID); n != 1 || o.card("reminder").Ref != ref("document", a.ID) {
		t.Errorf("the other customer has %d reminders", n)
	}
	o.Post = send
	do[ReminderView](o, "sendReminder", `{"documents":[`+num(a.ID)+`,`+num(b.ID)+`]}`)
	put("INBOX", returned(o.lastMail().ID, "anna@lindgren.example", "5.2.2", "552 mailbox full"))
	o.collectNow()
	quiet, _, err := o.talking(o.ctx)
	if err != nil || !quiet[ref("document", a.ID)] || !quiet[ref("document", b.ID)] || quiet[ref("document", z.ID)] {
		t.Errorf("waiting for the mailbox: %v %v", quiet, err)
	}
	// They pay before the next try: then there is nothing to remind of.
	back, n := one[int64](o, `SELECT max(id) FROM post`), len(o.mails)
	do[Paid](o, "recordPayment", `{"ref":"document/`+num(a.ID)+`"}`)
	o.day(2026, time.April, 22)
	o.job(func(ctx context.Context) error { return o.onceMore(ctx, documentID{back}) })
	if len(o.mails) != n {
		t.Errorf("they paid and got %q", o.lastMail().Subject)
	}
	// And the other invoice is not forgotten over it.
	o.day(2026, time.May, 20)
	if quiet, lost, err := o.talking(o.ctx); err != nil || quiet[ref("document", b.ID)] || !lost[ref("document", b.ID)] {
		t.Errorf("a month later: %v %v %v", quiet, lost, err)
	}
}

// What takes a yes or an admin is not had by taking something back either.
func TestUndoIsNoWayAround(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	last := func() string { return `{"act":` + num(one[int64](o, `SELECT max(id) FROM kit_act`)) + `}` }
	iban := func() string { return do[CompanyView](o, "getCompany", `{}`).Company.Seller.IBAN }
	do[CompanyView](o, "updateCompany", `{"change":{"seller":{"iban":"DE89370400440532013000"}}}`)
	if _, err := o.ai("undo", last()); err == nil || iban() != "DE89370400440532013000" {
		t.Errorf("an AI brought the old account back: %s", iban())
	}
	p := do[struct{ Partner Partner }](o, "savePartner", `{"change":{"party":{"name":"Holz Meyer","email":"falsch@meyer.example"},"ibans":["DE02120300000000202051"]}}`).Partner.ID
	do[any](o, "savePartner", `{"id":`+num(p)+`,"change":{"party":{"email":"richtig@meyer.example"}}}`)
	if _, err := o.ai("undo", last()); err == nil {
		t.Error("an AI brought a wrong address back")
	}
	do[any](o, "savePartner", `{"id":`+num(p)+`,"change":{"note":"ruft gern an"}}`)
	if _, err := o.ai("undo", last()); err != nil {
		t.Errorf("an AI may take back a note: %v", err)
	}

	o.keeper("tom")
	do[CompanyView](o, "updateCompany", `{"change":{"alone":{"contracts":true}}}`)
	do[any](o, "undo", last())
	mia := o.ctx
	o.ctx = who.With(t.Context(), who.Person{Sub: "tom", Name: "Tom", Username: "tom", Lang: "de"})
	o.refused("undo", last(), "admins-only")
	o.ctx = mia
	if c := do[CompanyView](o, "getCompany", `{}`).Company; c.Alone.Contracts {
		t.Error("a colleague switched on what only an admin may")
	}
	// Whatever an AI changes on the paper is seen by a person before the next one goes.
	do[CompanyView](o, "updateCompany", `{"change":{"alone":{"contracts":true}}}`)
	do[any](o, "saveContract", wartung)
	id := one[int64](o, `SELECT partner FROM contract`)
	if _, err := o.ai("savePartner", `{"id":`+num(id)+`,"change":{"party":{"street":"Anderswo 1"}}}`); err != nil {
		t.Fatal(err)
	}
	if _, err := o.ai("updateCompany", `{"change":{"tax":{"small":true}}}`); err == nil {
		t.Error("an AI changed the tax on papers that go out alone")
	}
	o.day(2026, time.April, 1)
	n := len(o.mails)
	o.job(o.billContracts)
	if len(o.mails) != n {
		t.Error("it went out without anyone seeing it")
	}
}
