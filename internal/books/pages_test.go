package books

import (
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/mail"
)

// What the pages say has to agree with itself: one sum for one thing, and nothing made up.

// Transfers go from "to pay" over "prepared" to "at the bank", and none is made twice.
func TestTransfersOnTheirWay(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	for _, name := range []string{"Holz Brandt", "Lack Meier", "Glas Kern"} {
		do[ExpenseView](o, "createExpense", `{"supplier":{"name":"`+name+`"},"date":"2026-03-01","due":"2026-03-04","gross":100,"category":"goods","how":"transfer","iban":"`+third+`"}`)
	}
	o.job(o.payDue)
	if c := o.card("payments"); !strings.HasPrefix(c.Title, "3 Rechnungen bezahlen, zusammen 300") {
		t.Fatalf("%q", c.Title)
	}
	l := o.payablesNow()
	do[Paid](o, "recordPayment", `{"ref":"`+l[0].Ref+`","how":"cash"}`)
	o.job(o.dueAnew)
	if c := o.card("payments"); !strings.HasPrefix(c.Title, "2 Rechnungen bezahlen, zusammen 200") {
		t.Errorf("one is paid, the card says %q", c.Title)
	}
	b := do[Batch](o, "preparePayments", `{"refs":["`+l[1].Ref+`"]}`)
	if v := do[Today](o, "getToday", `{}`); v.ToPay != (Heap{1, 10000}) || v.Prepared != (Heap{1, 10000}) {
		t.Errorf("to pay %+v, prepared %+v", v.ToPay, v.Prepared)
	}
	o.statement(sales.On(2026, 3, 1), 100000) // statements come in here, so only they say what is paid
	do[struct{}](o, "sentPayments", `{"batch":`+num(b.Batch)+`}`)
	o.refused("sentPayments", `{"batch":`+num(b.Batch)+`}`, "none-ready")
	o.refused("preparePayments", `{"refs":["`+l[1].Ref+`"]}`, "at-the-bank")
	v := do[Today](o, "getToday", `{}`)
	left := amount.Cents(0)
	for _, i := range v.Outlook.Items {
		if i.Kind == "bill" {
			left += i.Sum
		}
	}
	if v.Prepared.Count != 0 || v.ToPay.Count != 1 || left != -20000 || len(do[struct{ Batches []Batch }](o, "getPayments", `{}`).Batches) != 0 {
		t.Errorf("%+v %+v, the outlook knows %s", v.ToPay, v.Prepared, left.Decimal())
	}
	// The statement brings it, and it is known by our own reference.
	o.statement(sales.On(2026, 3, 3), 90000, bank.Entry{Day: sales.On(2026, 3, 3), Sum: -10000, Name: "Lack Meier", IBAN: third, Ref: b.Transfers[0].Ref})
	o.match()
	if e := do[ExpenseView](o, "getExpense", `{"id":`+num(b.Transfers[0].Expense)+`}`); e.Paid != 10000 {
		t.Errorf("%+v", e.Expense)
	}
}

// Money that has probably come is not expected a second time.
func TestOutlookKnowsWhatMayHaveCome(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	d := o.invoice(cafe)
	expected := func() (sum amount.Cents) {
		for _, i := range do[Today](o, "getToday", `{}`).Outlook.Items {
			if i.ID == ref("document", d.ID) {
				sum += i.Sum
			}
		}
		return sum
	}
	if expected() != d.Gross {
		t.Fatalf("%s of %s", expected().Decimal(), d.Gross.Decimal())
	}
	o.moved(sales.On(2026, 3, 3), d.Gross, "A. Lindgren privat", "Danke") // the sum fits, the name nearly
	o.match()
	c := o.card("entry")
	if expected() != 0 {
		t.Errorf("still %s expected beside %q", expected().Decimal(), c.Title)
	}
	do[any](o, "declineProposal", `{"id":`+num(c.ID)+`}`)
	if expected() != d.Gross {
		t.Error("they said it is something else, so the money is still to come")
	}
}

// The welcome stays until an invoice could go out, whatever somebody clicks before.
func TestWelcomeStaysUntilAllIsThere(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	do[CompanyView](o, "updateCompany", `{"change":{"seller":{"taxNumber":"","vatId":""}}}`)
	id := do[DocumentView](o, "createDocument", `{"kind":"invoice","lines":[]}`).ID
	if v := do[Today](o, "getToday", `{}`); !v.Empty || len(v.Gaps) == 0 {
		t.Errorf("%v %v", v.Empty, v.Gaps)
	}
	do[CompanyView](o, "updateCompany", `{"change":{"seller":{"taxNumber":"12/345/67890"}}}`)
	if v := do[Today](o, "getToday", `{}`); v.Empty {
		t.Error("nothing is missing any more, and there is a draft")
	}
	if v := o.paper(id); v.Usual != "19" {
		t.Errorf("a new line gets %q", v.Usual)
	}
}

// An accepted quote is worth what they said yes to, wherever it is listed.
func TestAcceptedQuoteHasOneSum(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	q := o.quote(theke)
	do[DocumentView](o, "answerQuote", `{"id":`+num(q.ID)+`,"yes":true,"chosen":[2]}`)
	l := do[struct{ Papers []DocumentLine }](o, "listDocuments", `{}`).Papers
	if v := o.paper(q.ID); len(l) != 1 || l[0].Agreed != v.Agreed.Gross || l[0].Agreed == l[0].Gross {
		t.Errorf("%+v", l)
	}
}

// What a paper does not say is not claimed: no day it is due, no tax where there is none.
func TestNothingIsMadeUp(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	e := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Allianz"},"date":"2026-02-01","text":"Haftpflicht","gross":119}`)
	if !e.Doc.Due.IsZero() || e.Due != "2026-02-15" || e.Doc.Splits[0].Tax != expense.None {
		t.Errorf("due %s, on the paper %s, tax %q", e.Due, e.Doc.Due, e.Doc.Splits[0].Tax)
	}

	// Whoever changes the account does not get to say whom to call.
	raw := o.xml(bill(func(d *sales.Doc) { d.Seller.Phone = "+49 666 1" }))
	do[any](o, "savePartner", `{"change":{"party":{"name":"`+bill(nil).Seller.Name+`"},"ibans":["DE89370400440532013000"]}}`)
	if err := o.post("info@brandt.example", mail.Attachment{Name: "a.xml", Data: raw}); err != nil {
		t.Fatal(err)
	}
	o.readAll()
	x := do[ExpenseView](o, "getExpense", `{"id":`+num(o.lastBill().ID)+`}`)
	if x.newAccount() == "" || x.Call != "" {
		t.Errorf("%+v, call %q", x.Findings, x.Call)
	}
	do[any](o, "savePartner", `{"id":`+num(x.Partner)+`,"change":{"party":{"phone":"030 555"}}}`)
	if x = do[ExpenseView](o, "getExpense", `{"id":`+num(x.ID)+`}`); x.Call != "030 555" {
		t.Errorf("call %q", x.Call)
	}
}

// Late is counted the same way for a customer and for the year.
func TestOneFigureForLateness(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	for _, late := range []int{3, 4} {
		d := o.invoice(cafe)
		due, _ := sales.ParseDay(d.Due)
		o.now = due.Plus(late).Add(9 * time.Hour)
		do[Paid](o, "recordPayment", `{"ref":"document/`+num(d.ID)+`"}`)
	}
	p := do[PartnerView](o, "getPartner", `{"name":"Café Lindgren"}`)
	y := do[Year](o, "getYear", `{"year":2026}`)
	if len(y.Pays.Slow) != 1 || y.Pays.Slow[0].Late != p.Pays || p.Pays != 4 {
		t.Errorf("the customer: %d, the year: %+v", p.Pays, y.Pays.Slow)
	}
}
