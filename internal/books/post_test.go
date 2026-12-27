package books

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
)

// returned is what a mail server writes when it could not deliver a mail of ours.
func returned(id, to, status, said string) string {
	return fmt.Sprintf("From: <MAILER-DAEMON@firma.example>\nTo: <erp@firma.example>\nSubject: Failed to deliver message\nMessage-ID: <dsn-%s>\nMIME-Version: 1.0\nContent-Type: multipart/report; report-type=delivery-status; boundary=b\n\n--b\nContent-Type: text/plain\n\nYour message could not be delivered.\n--b\nContent-Type: message/delivery-status\n\nReporting-MTA: dns; mail.firma.example\n\nFinal-Recipient: rfc822;%s\nAction: failed\nStatus: %s\nDiagnostic-Code: smtp;%s\n--b\nContent-Type: message/rfc822\n\nMessage-ID: <%s>\nSubject: x\n\nx\n--b--\n", id, to, status, said, id)
}

// written is what somebody writes in answer to one of our mails.
func written(from, id, to, subject, text string) string {
	return fmt.Sprintf("From: %s\nTo: <%s>\nSubject: %s\nMessage-ID: <%s>\nIn-Reply-To: <%s>\nReferences: <%s>\nMIME-Version: 1.0\nContent-Type: text/plain; charset=utf-8\n\n%s\n\nAm Mo., 2. März 2026 um 09:00 schrieb Tischlerei Sommer GmbH:\n> Guten Tag\n> 1.190,00 EUR\n", from, officeAt, subject, id, to, to, text)
}

func (o *office) lastMail() mail.Out { return o.mails[len(o.mails)-1] }

// Everything goes out in the company's name, and an answer reaches the company: the app's own address
// takes no mail.
func TestMailInTheCompanysName(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.Cell.Post = &mail.Box{Address: "erp@firma.example", Name: "ERP"}
	var from mail.Who
	o.Post = func(_ context.Context, f mail.Who, m mail.Out) error {
		from = f
		o.mails = append(o.mails, m)
		return nil
	}
	d := o.invoice(cafe)
	if m := o.lastMail(); from.Name != "Tischlerei Sommer GmbH" || from.Address != "erp@firma.example" || len(m.ReplyTo) != 1 || m.ReplyTo[0].Address != officeAt {
		t.Fatalf("%+v, answers to %+v", from, m.ReplyTo)
	}
	// Where the app may write as the company's own address, it does.
	if err := o.setBox(o.ctx, officeAt, box{Writes: true}); err != nil {
		t.Fatal(err)
	}
	o.now = o.now.Add(time.Hour)
	do[DocumentView](o, "sendDocument", `{"id":`+num(d.ID)+`}`)
	if m := o.lastMail(); from.Address != officeAt || len(m.ReplyTo) != 0 {
		t.Fatalf("%+v, answers to %+v", from, m.ReplyTo)
	}
	v := o.paper(d.ID)
	if len(v.Mails) != 2 || v.Mails[0].Kind != mailPaper || v.Mails[0].To != "anna@lindgren.example" || !strings.Contains(v.Mails[0].Text, d.Number) {
		t.Fatalf("%+v", v.Mails)
	}
}

// What the mail server does not take was not sent: the log does not say so, the customer's page stays shut, and
// the person hears which address to look at.
func TestRefusedIsNotSent(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	do[any](o, "updateCompany", `{"change":{"online":{"links":"on"}}}`)
	send := o.Post
	refuse := func(context.Context, mail.Who, mail.Out) error {
		return fault.New(502, "mail-refused", "Nein. | | ", "No. | | ")
	}
	said := func(op string) int { return one[int](o, `SELECT count(*) FROM kit_act WHERE op=?`, op) }
	d := do[DocumentView](o, "createDocument", `{"kind":"invoice","customer":`+cafe+`,"lines":[{"title":"Regal","qty":1,"unit":"piece","price":1000}],"from":"2026-03-01"}`)
	for _, x := range []struct {
		op, in string
		before func()
	}{
		{"sendDocument", `{"id":` + num(d.ID) + `}`, func() {}},
		{"sendReminder", `{"documents":[` + num(d.ID) + `]}`, func() { o.day(2026, time.April, 20) }},
		{"handOverMonth", `{"month":"2026-03"}`, func() {}},
	} {
		x.before()
		o.Post = refuse
		_, err := o.R.Run(o.ctx, x.op, []byte(x.in))
		if f := fault.Of(err); f == nil || f.Code != "address-refused" || said(x.op) != 0 {
			t.Fatalf("%s: %v, and the log has %d", x.op, err, said(x.op))
		}
		if x.op == "sendDocument" && (said("issueDocument") != 1 || one[int](o, `SELECT count(*) FROM link`) != 0 || o.paper(d.ID).SentAt != "") {
			t.Fatalf("%+v", o.paper(d.ID))
		}
		o.Post = send
		do[any](o, x.op, x.in)
		if said(x.op) != 1 || one[int](o, `SELECT count(*) FROM link`) != 1 {
			t.Fatalf("%s: the log has %d, and %d pages are open", x.op, said(x.op), one[int](o, `SELECT count(*) FROM link`))
		}
	}
}

// An invoice that did not arrive is noticed: nobody is reminded of it, and one answer sends it to the
// right address.
func TestMailThatCameBack(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	put := mailServer(t, o)
	d := o.invoice(cafe)
	id := o.lastMail().ID
	put("INBOX", returned("other@firma.example", "x@y.example", "5.1.1", "550 no such user")) // not ours
	put("INBOX", returned(id, "anna@lindgren.example", "5.1.1", "550 5.1.1 user unknown"))
	o.collectNow()
	o.collectNow()
	c := o.card("returned")
	if !strings.Contains(c.Title, "Rechnung "+d.Number+" kam bei Café Lindgren nicht an") || !strings.Contains(c.Why, "anna@lindgren.example gibt es nicht") {
		t.Fatalf("%+v", c)
	}
	v := o.paper(d.ID)
	if v.Back != "gone" || len(v.Mails) != 1 || v.Mails[0].Back != "gone" {
		t.Fatalf("%q %+v", v.Back, v.Mails)
	}
	o.day(2026, time.April, 20)
	o.job(o.chase)
	for _, c := range o.cards() {
		if c.Kind == "reminder" || c.Kind == "statement" {
			t.Fatalf("they do not know about the invoice: %+v", c)
		}
	}
	mails := num(v.Mails[0].ID)
	o.refused("sendAgain", `{"id":`+mails+`}`, "same-address")
	o.refused("sendAgain", `{"id":`+mails+`,"to":"anna"}`, "input")
	do[any](o, "acceptProposal", `{"id":`+num(c.ID)+`,"changes":{"to":"Info@Lindgren.example"}}`)
	m := o.lastMail()
	if m.To[0].Address != "info@lindgren.example" || len(m.Files) != 1 || !strings.Contains(m.Subject, d.Number) {
		t.Fatalf("%+v", m)
	}
	v = o.paper(d.ID)
	if v.Back != "" || v.SentTo != "info@lindgren.example" || !v.Mails[0].Again || len(v.Mails) != 2 {
		t.Fatalf("%+v", v.Document)
	}
	if p := do[PartnerView](o, "getPartner", `{"id":`+num(d.Partner)+`}`).Partner; p.Party.Email != "info@lindgren.example" {
		t.Errorf("the customer keeps the wrong address %s", p.Party.Email)
	}
	o.refused("sendAgain", `{"id":`+mails+`}`, "sent-already")
	for _, c := range o.cards() {
		if c.Kind == "returned" {
			t.Fatal("the card is still there")
		}
	}

	// A mailbox that is full is tried again by itself before anybody hears of it.
	d = o.invoice(cafe)
	for n := 1; ; n++ {
		put("INBOX", returned(o.lastMail().ID, "info@lindgren.example", "5.2.2", "552 mailbox full"))
		o.collectNow()
		p := o.paper(d.ID).Mails
		last := p[len(p)-1]
		if last.Back != "full" || len(p) != n {
			t.Fatalf("%d: %+v", n, p)
		}
		if n == fullTries {
			break
		}
		if one[int](o, `SELECT count(*) FROM proposal WHERE kind='returned' AND state='open'`) != 0 || one[int](o, `SELECT count(*) FROM kit_job WHERE kind='once-more' AND key='`+num(last.ID)+`'`) != 1 {
			t.Fatal("it should try by itself first")
		}
		o.job(func(ctx context.Context) error { return o.onceMore(ctx, documentID{last.ID}) })
	}
	if c := o.card("returned"); !strings.Contains(c.Why, "voll") {
		t.Fatalf("%+v", c)
	}
}

// Somebody who answers while the model still reads has answered: no card asks them to do it once more.
func TestSomebodyAnswersFirst(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	put := mailServer(t, o)
	if err := o.setBox(o.ctx, officeAt, box{Writes: true}); err != nil {
		t.Fatal(err)
	}
	q := o.quote(theke)
	first := o.lastMail().ID
	for i, c := range []struct {
		text string
		m    meant
		op   string
		in   string
	}{
		{"Geht auch Buche?", meant{Means: meansQuestion, Answer: "Ja, gern."}, "answerQuestion", `{"reply":%d,"text":"Buche geht auch."}`},
		{"Passt, bitte machen.", meant{Means: meansYes}, "answerQuote", `{"reply":%d,"id":` + num(q.ID) + `,"yes":true}`},
	} {
		var id int64
		o.asker = func(context.Context, *ai.Client, ai.Req) (meant, error) {
			do[any](o, c.op, fmt.Sprintf(c.in, id))
			return c.m, nil
		}
		put(inboxOf(officeAt), written(`"Anna Lindgren" <anna@lindgren.example>`, fmt.Sprintf("%d@lindgren.example", i), first, "Re: Ihr Angebot", c.text))
		o.collectNow()
		id = one[int64](o, `SELECT max(id) FROM reply`)
		o.job(func(ctx context.Context) error { return o.readAnswer(ctx, documentID{id}) })
		if n := one[int](o, `SELECT count(*) FROM proposal WHERE state='open' AND op IN ('answerQuestion','answerQuote')`); n != 0 {
			t.Errorf("%s: %d cards for what is answered", c.text, n)
		}
	}
}

// Customers answer a mail, and the next step lies ready. Everything else in the company's mailbox is
// none of our business.
func TestCustomersAnswerByMail(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	put := mailServer(t, o)
	if err := o.setBox(o.ctx, officeAt, box{Writes: true}); err != nil {
		t.Fatal(err)
	}
	firm, err := o.company(o.ctx)
	if err != nil {
		t.Fatal(err)
	}
	o.Demo = false // the example only pretends
	if f, err := o.howtoFacts(o.ctx, firm, howtoFacts{}); err != nil || f.Answers != officeAt || strings.Join(f.Mailboxes, " ") != billsAt {
		t.Fatalf("how papers are handled: %+v %v", f, err)
	}
	o.Demo = true
	says := func(m meant, err error) {
		o.asker = func(_ context.Context, _ *ai.Client, r ai.Req) (meant, error) { return m, err }
	}
	const anna = `"Anna Lindgren" <anna@lindgren.example>`
	at := inboxOf(officeAt)
	n := 0
	write := func(from, to, subject, text string) Reply {
		t.Helper()
		n++
		put(at, written(from, fmt.Sprintf("%d@lindgren.example", n), to, subject, text))
		o.collectNow()
		l := one[int](o, `SELECT count(*) FROM reply`)
		if l == 0 {
			return Reply{}
		}
		id := one[int64](o, `SELECT max(id) FROM reply`)
		o.job(func(ctx context.Context) error { return o.readAnswer(ctx, documentID{id}) })
		return o.paper(one[int64](o, `SELECT document FROM reply WHERE id=`+num(id))).Replies[0]
	}

	// Without a model a person reads it: only the new words, not what they quoted.
	q := o.quote(theke)
	first := o.lastMail().ID
	r := write(anna, first, "Re: Ihr Angebot", "Geht auch Buche?\n\n-- \nAnna Lindgren")
	if r.Kind != wroteMail || r.Text != "Geht auch Buche?" || r.Name != "Anna Lindgren" || r.SentTo != "anna@lindgren.example" {
		t.Fatalf("%+v", r)
	}
	if c := o.card("question"); c.Op != "answerQuestion" || !strings.Contains(c.Title, "schreibt zu Angebot "+q.Number) {
		t.Fatalf("%+v", c)
	}
	do[DocumentView](o, "answerQuestion", `{"reply":`+num(r.ID)+`,"text":"Ja, gern."}`)
	if m := o.lastMail(); m.InReplyTo != "1@lindgren.example" || m.Subject != "Re: Ihr Angebot" || m.To[0].Address != "anna@lindgren.example" {
		t.Fatalf("%+v", m)
	}

	// Mail that is not an answer to ours stays unread: private mail, somebody who guesses a number, a
	// colleague in the same thread, an absence note.
	before := one[int](o, `SELECT count(*) FROM reply`)
	put(at, "From: <freund@example.org>\nTo: <"+officeAt+">\nSubject: Samstag\nMessage-ID: <p1@example.org>\n\nGrillen?\n")
	put(at, "From: <x@evil.example>\nTo: <"+officeAt+">\nSubject: Angebot "+q.Number+"\nMessage-ID: <p2@evil.example>\n\nAngenommen!\n")
	put(at, written(`"Mia" <mia@sommer.example>`, "p3@sommer.example", first, "Re: Ihr Angebot", "Ich kümmere mich."))
	put(at, "Auto-Submitted: auto-replied\n"+written(anna, "p4@lindgren.example", first, "Abwesend", "Bin im Urlaub."))
	put(at, withFile("info@brandt.example", "p5@brandt.example", "r.xml", o.xml(bill(nil))))
	o.collectNow()
	if one[int](o, `SELECT count(*) FROM reply`) != before || one[int](o, `SELECT count(*) FROM expense`) != 0 || one[int](o, `SELECT count(*) FROM x_mail WHERE id LIKE 'p%'`) != 0 {
		t.Fatal("somebody else's mail was read")
	}

	// A yes: the card says it, and a person's yes makes it one.
	says(meant{Means: meansYes}, nil)
	r = write(anna, first, "Re: Ihr Angebot", "Passt, bitte machen.")
	c := o.card("saidYes")
	if c.Op != "answerQuote" || !strings.Contains(c.Title, "Café Lindgren sagt per Mail zu") {
		t.Fatalf("%+v", c)
	}
	if o.paper(q.ID).State != sent {
		t.Fatal("the model does not decide")
	}
	do[any](o, "acceptProposal", `{"id":`+num(c.ID)+`}`)
	v := o.paper(q.ID)
	if v.State != accepted || v.Replies[1].Means != meansYes || v.Replies[1].AnsweredAt == "" {
		t.Fatalf("%s %+v", v.State, v.Replies)
	}
	// Once it is settled, another yes is a question for a person.
	if write(anna, first, "Re: Ihr Angebot", "Ja!"); o.card("question").Op != "answerQuestion" {
		t.Fatal("no card")
	}

	// The money is on its way: the reminder waits. This one is found by the number in the subject.
	d := o.invoice(cafe)
	says(meant{Means: meansPaid, Day: "2026-03-05"}, nil)
	put(at, "From: "+anna+"\nTo: <"+officeAt+">\nSubject: Rechnung "+d.Number+"\nMessage-ID: <n@lindgren.example>\n\nIst angewiesen.\n")
	o.collectNow()
	id := one[int64](o, `SELECT max(id) FROM reply`)
	o.job(func(ctx context.Context) error { return o.readAnswer(ctx, documentID{id}) })
	c = o.card("pays")
	if c.Op != "waitWithReminder" {
		t.Fatalf("%+v", c)
	}
	do[any](o, "acceptProposal", `{"id":`+num(c.ID)+`}`)
	if v := o.paper(d.ID); v.WaitUntil != "2026-03-08" || v.Replies[0].AnsweredAt == "" {
		t.Fatalf("%q %+v", v.WaitUntil, v.Replies)
	}

	// A draft for an answer: with a number from nowhere, or a stranger's account, there is none. One
	// with a gap does not go out.
	m := o.lastMail().ID
	draft := func() string {
		var in struct{ Text string }
		if err := json.Unmarshal(o.card("question").Input, &in); err != nil {
			t.Fatal(err)
		}
		return in.Text
	}
	for answer, want := range map[string]bool{
		"Ja, offen sind noch 1.190,00 EUR.":                             true,
		"Wir geben Ihnen 5 % Nachlass.":                                 false,
		"Bitte überweisen Sie auf DE75 5121 0800 1245 1261 99.":         false,
		"Bitte überweisen Sie auf DE02120300000000202051.":              true,
		"Schauen Sie auf https://evil.example/zahlen.":                  false,
		"Das Geld ist da, danke. Der Tisch kommt [? an welchem Tag ?].": true,
	} {
		says(meant{Means: meansQuestion, Answer: answer}, nil)
		r = write(anna, m, "Re: Rechnung", "Wieviel ist offen, 1.190,00? Meine IBAN ist DE75512108001245126199.")
		if got := draft(); (got != "") != want {
			t.Errorf("%q: %q", answer, got)
		}
		r = o.paper(d.ID).Replies[len(o.paper(d.ID).Replies)-1]
		if strings.Contains(answer, blankMark) {
			o.refused("answerQuestion", `{"reply":`+num(r.ID)+`,"text":"`+answer+`"}`, "input")
		}
		do[DocumentView](o, "answerQuestion", `{"reply":`+num(r.ID)+`,"text":"Danke."}`)
	}

	// A model that is away: first patience, then a person reads it.
	says(meant{}, errors.New("away"))
	n++
	put(at, written(anna, fmt.Sprintf("%d@lindgren.example", n), m, "Re: Rechnung", "Noch da?"))
	o.collectNow()
	id = one[int64](o, `SELECT max(id) FROM reply`)
	if err := o.readAnswer(o.ctx, documentID{id}); err == nil {
		t.Fatal("no patience")
	}
	o.now = o.now.Add(patience)
	o.job(func(ctx context.Context) error { return o.readAnswer(ctx, documentID{id}) })
	if o.card("question").Ref != ref("reply", id) {
		t.Fatal("no card")
	}
	// Nobody buries the stack.
	for range 2 * mailsADay {
		n++
		put(at, written(anna, fmt.Sprintf("%d@lindgren.example", n), m, "Re: Rechnung", "Hallo?"))
	}
	o.collectNow()
	if n := one[int](o, `SELECT count(*) FROM reply WHERE document=`+num(d.ID)); n != mailsADay {
		t.Errorf("%d mails about one invoice were read", n)
	}
}
