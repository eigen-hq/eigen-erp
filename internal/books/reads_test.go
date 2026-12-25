package books

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/who"
)

// TestBelowTheQuestion: whoever is asked in their assistant has no page in front of them. They read what goes
// out before their yes, word for word, and the yes does exactly that. What cannot work is never asked.
func TestBelowTheQuestion(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	me := who.From(o.ctx)
	me.Lang = "en"
	ai := who.As(who.With(o.ctx, me), who.Assistant)
	asks := func(name, in string, want ...string) op.Question {
		t.Helper()
		_, err := o.R.Run(op.Asking(ai, "", true), name, json.RawMessage(in))
		var q op.Question
		if !errors.As(err, &q) {
			t.Fatalf("%s %s did not ask: %v", name, in, err)
		}
		t.Logf("%s\n%s", name, q.Message())
		for _, x := range want {
			if !strings.Contains(noNBSP(q.Message()), x) {
				t.Errorf("%s asks %q, without %q", name, q.Message(), x)
			}
		}
		return q
	}
	yes := func(name, in string, q op.Question) {
		t.Helper()
		if _, err := o.R.Run(op.Asking(ai, q.State(), false), name, json.RawMessage(in)); err != nil {
			t.Fatalf("%s %s: %v", name, in, err)
		}
	}
	not := func(name, in, code string) {
		t.Helper()
		_, err := o.R.Run(op.Asking(ai, "", false), name, json.RawMessage(in))
		if f := fault.Of(err); err == nil || f.Code != code {
			t.Errorf("%s %s: %v, want %s", name, in, err, code)
		}
	}

	draft := do[DocumentView](o, "createDocument", `{"kind":"invoice","customer":`+cafe+`,"title":"Counter","from":"2026-03-01","lines":[{"title":"Planning","qty":3.5,"unit":"hour","price":90},{"title":"Trip","qty":1,"unit":"flat","price":40}]}`)
	in := `{"id":` + num(draft.ID) + `}`
	q := asks("sendDocument", in, "• Planning: 3.5 hours × €90.00 = €315.00", "• Trip: €40.00", "Together €422.45", "Due by", "anna@lindgren.example", "Subject: ", "für „Counter“", "The number takes the place of …")
	yes("sendDocument", in, q)
	d := do[DocumentView](o, "getDocument", in)
	mail := one[string](o, `SELECT text FROM post ORDER BY id DESC LIMIT 1`)
	if _, said, _ := strings.Cut(q.Text, "Subject: "); d.SentAt == "" || !strings.Contains(said, strings.ReplaceAll(mail, d.Number, "…")) {
		t.Errorf("they said yes to\n%s\nand this went out\n%s", q.Text, mail)
	}
	asks("cancelInvoice", in, "stays in the books")
	o.R.Run(o.ctx, "recordPayment", json.RawMessage(`{"ref":"`+d.Number+`","sum":100}`))
	asks("cancelInvoice", in, "€100.00", "goes back to them")
	asks("cancelInvoice", `{"id":"`+d.Number+`","again":true,"quiet":true}`, "€100.00, counts for that one", "gets no mail")

	bill := o.owe("R-1", known)
	asks("changeAccount", `{"id":"Stahlbau Probe","iban":"`+other+`"}`, "Until now: ", "common fraud")
	do[Partner](o, "changeAccount", `{"id":"Stahlbau Probe","iban":"`+other+`"}`)
	pick := `{"bills":[` + num(bill.ID) + `],"iban":"` + known + `"}`
	q = asks("chooseAccount", pick, "On the bill: ", "With the contact: DE89", "One of you confirmed", "common fraud", "No money moves")
	yes("chooseAccount", pick, q)
	if n := one[int](o, `SELECT count(*) FROM transfer WHERE expense=?`, bill.ID); n != 1 {
		t.Errorf("%d transfers after the yes", n)
	}

	// Where one bill is to be paid, the account stands in the words an assistant asks with.
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Glas Kern"},"date":"2026-03-01","due":"2026-03-04","gross":100,"category":"goods","how":"transfer","iban":"`+third+`"}`)
	o.job(o.payDue)
	if c := o.card("payments"); !strings.Contains(c.Why, "Das Geld geht zum ersten Mal auf "+spaced(third)+". Hast du das bestellt?") {
		t.Error(c.Why)
	}

	twin := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Papier Union"},"number":"P-1","date":"2026-03-01","gross":119,"category":"office","tax":"19","how":"card"}`)
	twin = do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Papier Union"},"number":"P-1","date":"2026-03-01","gross":119,"category":"office","tax":"19","how":"card"}`)
	odd := `{"id":` + num(twin.ID) + `}`
	q = asks("acceptExpense", odd, "Is this paper right? Papier Union, €119.00", "already got this bill once")
	yes("acceptExpense", odd, q)
	if v := do[ExpenseView](o, "getExpense", odd); v.State != fine {
		t.Errorf("after the yes the bill is %s", v.State)
	}

	// What would not work is said, not asked.
	not("sendDocument", `{"id":"2026-999"}`, "no-such-number")
	not("writeOff", `{"id":`+num(do[DocumentView](o, "copyDocument", in).ID)+`}`, "not-open")
	not("cancelInvoice", `{"id":`+num(o.quote(`[{"title":"Counter","price":10}]`).ID)+`}`, "not-to-cancel")
	not("setNextNumber", `{"kind":"invoice","next":1}`, "number-used")

	// Whoever changes how invoices are numbered sees the next one before they say yes.
	count := `{"change":{"numbers":{"invoice":"RE-{0000}"}}}`
	not("updateCompany", count, "needs-yes")
	yes("confirmCompany", count, asks("confirmCompany", count, "how invoices and quotes are numbered", "Invoice: RE-0001, so far it would be 2026-002"))
	not("handOverMonth", `{"month":"`+o.Today().Format("2006-01")+`"}`, "month-running")
	asks("handOverMonth", `{"month":"2026-01"}`, "kern@steuer.example", "Subject: ")
	do[CompanyView](o, "updateCompany", `{"change":{"advisor":{"email":""}}}`)
	not("handOverMonth", `{"month":"2026-01"}`, "no-advisor")
	not("confirmOrder", in, "no-order")
	not("confirmCompany", `{"change":{"seller":{"iban":"DE00"}}}`, "bad-iban")
	if n := one[int](o, `SELECT count(*) FROM loss`) + one[int](o, `SELECT count(*) FROM counter WHERE last=0`); n != 0 {
		t.Error("asking whether it works left something behind")
	}
}
