package books

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// What a person reads before a yes is one sentence, in their assistant or on the platform: it names what goes
// where, and nothing that decides about money or papers travels along unseen.
func TestTheQuestionSaysItAll(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	ai := who.As(o.ctx, who.Assistant)
	asked := func(op, in string, want ...string) {
		t.Helper()
		out, err := o.R.Run(ai, op, json.RawMessage(in))
		w, ok := out.(desk.Waiting)
		if err != nil || !ok {
			t.Fatalf("%s %s did not ask: %+v %v", op, in, out, err)
		}
		both := one[string](o, `SELECT title FROM proposal WHERE id=?`, w.Proposal)
		got := noNBSP(words.Read(both, "en"))
		for _, x := range want {
			if !strings.Contains(got, x) {
				t.Errorf("%s asks %q, without %q", op, got, x)
			}
		}
		if words.Read(both, "de") == got {
			t.Errorf("%s asks %q in both languages", op, got)
		}
		do[desk.Accepted](o, "declineProposal", `{"id":`+num(w.Proposal)+`}`)
	}
	d := o.invoice(cafe)
	about := []string{d.Number, "Café Lindgren", d.Gross.Text("en", "EUR")}
	asked("cancelInvoice", `{"id":`+num(d.ID)+`,"again":true}`, append(about, "write it again", "anna@lindgren.example")...)
	asked("cancelInvoice", `{"id":`+num(d.ID)+`,"quiet":true}`, about...)
	asked("writeOff", `{"id":`+num(d.ID)+`}`, about...)
	asked("setNextNumber", `{"kind":"invoice","next":400}`, "400", "invoice")
	mail := one[int64](o, `SELECT id FROM post ORDER BY id DESC LIMIT 1`)
	asked("sendAgain", `{"id":`+num(mail)+`,"to":"new@lindgren.example"}`, d.Number, "new@lindgren.example")
	do[CompanyView](o, "updateCompany", `{"change":{"advisor":{"name":"Kranz","email":"post@kranz.example"}}}`)
	asked("handOverMonth", `{"month":"2026-01"}`, "January 2026", "Kranz", "post@kranz.example")
	asked("handOverMonth", `{"month":"2026-01","self":true}`, "January 2026", "Nothing changes")
	asked("changeAccount", `{"id":`+num(d.Partner)+`,"iban":"de89 3704 0044 0532 0130 00"}`, "Café Lindgren", "DE89 3704 0044 0532 0130 00")
	bill := o.owe("R-1", known)
	do[Partner](o, "changeAccount", `{"id":`+num(bill.Partner)+`,"iban":"`+other+`"}`)
	asked("chooseAccount", `{"bills":[`+num(bill.ID)+`],"iban":"`+other+`"}`, bill.Gross.Text("en", "EUR"), "DE89 3704 0044 0532 0130 00")

	// Several changes at once: each of them stands in the question.
	asked("confirmCompany", `{"change":{"seller":{"iban":"`+other+`"}}}`, "Should customers pay to another account", "DE89 3704")
	asked("confirmCompany", `{"change":{"seller":{"iban":"`+other+`","email":"a@else.example"},"advisor":{"email":"b@else.example"},"tax":{"office":{"iban":"`+other+`","debit":true}},"alone":{"contracts":true},"greeting":"Bye","online":{"links":"off"}}}`,
		"pay to the account DE89", "a@else.example", "b@else.example", "VAT goes to the account DE89", "takes the VAT", "Goes out without asking: Invoices of contracts", "how mails end", "page of their own")

	now, err := o.settings(o.ctx)
	if err != nil {
		t.Fatal(err)
	}
	now.Alone = Alone{Contracts: true}
	plain := now.asks(now)
	for _, change := range []string{`{"seller":{"name":"Else"}}`, `{"seller":{"street":"Else 1"}}`, `{"seller":{"bic":"COBADEFFXXX"}}`, `{"terms":{"days":3}}`, `{"terms":{"rate":1}}`, `{"tax":{"small":true}}`, `{"tax":{"usual":"7"}}`,
		`{"reminders":[]}`, `{"greeting":"Bye"}`, `{"online":{"withdrawal":"None."}}`, `{"alone":{"contracts":false,"quotes":true}}`, `{"alone":{"months":true}}`, `{"alone":{"reminders":true}}`, `{"numbers":{"invoice":"R-{0000}"}}`, `{"numbers":{"quote":"Q-{0000}"}}`} {
		var p Patch[Company]
		if err := json.Unmarshal([]byte(change), &p); err != nil {
			t.Fatal(err)
		}
		n, err := p.On(now)
		if err != nil {
			t.Fatal(change, err)
		}
		if !now.delicate(n) || now.asks(n) == plain {
			t.Errorf("%s: delicate %v, asks %q", change, now.delicate(n), now.asks(n).En)
		}
	}
}
