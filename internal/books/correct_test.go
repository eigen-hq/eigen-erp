package books

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// Ten hours went out, and it were eight. The old invoice holds until the right one leaves, and the customer
// gets both papers in one mail.
func TestCorrect(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	d := o.invoice(cafe)
	before := len(o.mails)
	n := do[DocumentView](o, "correctInvoice", `{"id":"`+d.Number+`"}`)
	if n.State != draft || n.Gross != d.Gross || n.Takes == nil || n.Takes.Number != d.Number || !n.Takes.Along || n.Doc.Refers != d.Number {
		t.Fatalf("%+v", n)
	}
	// It knows what the old one said and who got it, and that nothing is different yet.
	if !n.Takes.Same || n.Takes.Gross != d.Gross || n.Takes.To != d.SentTo || n.Takes.To != n.Mail.To {
		t.Fatalf("%+v", n.Takes)
	}
	if x := do[DocumentView](o, "correctInvoice", `{"id":`+num(d.ID)+`}`); x.ID != n.ID {
		t.Fatal("a second press began a second one")
	}
	if x := o.paper(d.ID); x.State != open || len(o.mails) != before {
		t.Fatalf("something happened before anybody sent it: %+v", x.Document)
	}
	// Nobody is reminded of an invoice they know is wrong.
	o.day(2026, 4, 20)
	o.job(o.chase)
	for _, c := range o.cards() {
		if c.Kind == "reminder" {
			t.Fatal("the customer would be reminded of the wrong one")
		}
	}
	do[DocumentView](o, "updateDocument", `{"id":`+num(n.ID)+`,"change":{"lines":[{"title":"Tisch","qty":1,"unit":"piece","price":800}]}}`)
	n = o.paper(n.ID)
	if n.Takes.Same {
		t.Fatal("the new sum went unseen")
	}
	was, _ := json.Marshal(d.Doc.Lines)
	do[DocumentView](o, "updateDocument", `{"id":`+num(n.ID)+`,"change":{"lines":`+string(was)+`,"due":"2026-05-30"}}`)
	if x := o.paper(n.ID); x.Takes.Same || x.Gross != d.Gross {
		t.Fatalf("more time to pay went unseen: %+v", x.Takes)
	}
	do[DocumentView](o, "updateDocument", `{"id":`+num(n.ID)+`,"change":{"lines":[{"title":"Tisch","qty":1,"unit":"piece","price":800}],"due":""}}`)
	n = o.paper(n.ID)
	if s, err := o.readSend(o.ctx, sendIn{ID: n.ID}, "de"); err != nil || !strings.Contains(s, "Die Rechnung "+d.Number+" wird damit storniert") {
		t.Fatal(s, err)
	}
	if !strings.Contains(n.Mail.Text, "Sie ersetzt die Rechnung "+d.Number+". Die Stornorechnung dazu liegt bei.") {
		t.Fatal(n.Mail.Text)
	}
	n = do[DocumentView](o, "sendDocument", `{"id":`+num(n.ID)+`}`)
	old := o.paper(d.ID)
	if old.State != cancelled || n.State != open || n.Net != 80000 || n.Takes != nil || len(o.mails) != before+1 {
		t.Fatalf("%+v %+v", old.Document, n.Document)
	}
	x := do[DocumentView](o, "getDocument", `{"id":"2026-002"}`)
	if x.Kind != sales.Cancellation || x.SentAt == "" || x.SentTo != n.SentTo || len(x.Mails) != 1 || x.Mails[0].ID != n.Mails[0].ID {
		t.Fatalf("%+v", x)
	}
	var names []string
	for _, f := range o.lastMail().Files {
		names = append(names, f.Name)
	}
	if got := strings.Join(names, ", "); !strings.Contains(got, "2026-003.pdf") || !strings.Contains(got, "2026-002.pdf") {
		t.Fatal(got)
	}
	o.refused("correctInvoice", `{"id":`+num(d.ID)+`}`, "not-to-cancel")
	// Sent once more it goes alone.
	o.day(2026, 4, 21)
	do[DocumentView](o, "sendDocument", `{"id":`+num(n.ID)+`}`)
	if m := o.lastMail(); len(m.Files) != 1 || strings.Contains(m.Text, "liegt bei") {
		t.Fatalf("%d %s", len(m.Files), m.Text)
	}
}

// What is paid, worked and bought stays with the old one until the new one leaves, and comes back when they
// think better of it.
func TestCorrectKeepsItsThings(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	p := do[ProjectView](o, "saveProject", `{"change":{"name":"Umbau","customer":`+cafe+`,"billing":"hours","rate":80,"passOn":true}}`)
	id := num(p.Project.ID)
	do[Worked](o, "bookTime", `{"project":`+id+`,"day":"2026-02-20","minutes":600}`)
	bill := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Holz Krüger"},"number":"K1","date":"2026-02-20","gross":119,"tax":"19","category":"goods","project":`+id+`}`)
	do[ExpenseView](o, "acceptExpense", `{"id":`+num(bill.ID)+`}`)
	d := do[DocumentView](o, "billProject", `{"project":`+id+`}`)
	d = do[DocumentView](o, "sendDocument", `{"id":`+num(d.ID)+`}`)
	if d.Hours != 10000 || d.Costs != 1 || d.Net != 90000 {
		t.Fatalf("%+v", d)
	}
	o.statement(sales.On(2026, 3, 2), 0, bank.Entry{Day: sales.On(2026, 3, 2), Sum: d.Gross, Name: "Café Lindgren", IBAN: "DE75512108001245126199", Text: d.Number})
	n := do[DocumentView](o, "correctInvoice", `{"id":`+num(d.ID)+`}`)
	if n.Hours != 10000 || n.Costs != 1 || n.Doc.Paid != d.Gross || n.Totals.Due != 0 || !n.Takes.Same {
		t.Fatalf("%+v", n)
	}
	same := func(why string) {
		t.Helper()
		if x := o.paper(d.ID); x.State != paid || x.Hours != 10000 || x.Costs != 1 || x.Paid != d.Gross {
			t.Fatalf("%s: %+v", why, x)
		}
	}
	same("begun")
	do[struct{}](o, "deleteDraft", `{"id":`+num(n.ID)+`}`)
	same("called off")
	o.refused("billProject", `{"project":`+id+`}`, "nothing-to-bill")

	// Eight hours, and the wood was theirs already: the bill is free again, and the rest of the money goes back.
	n = do[DocumentView](o, "correctInvoice", `{"id":`+num(d.ID)+`}`)
	do[DocumentView](o, "updateDocument", `{"id":`+num(n.ID)+`,"change":{"lines":[{"title":"Umbau","qty":8,"unit":"hour","price":80}]}}`)
	same("changed")
	n = do[DocumentView](o, "sendDocument", `{"id":`+num(n.ID)+`}`)
	if n.State != paid || n.Hours != 10000 || n.Costs != 0 || n.Net != 64000 {
		t.Fatalf("%+v", n)
	}
	if l := o.payablesNow(); len(l) != 2 || l[1].Sum != d.Gross-n.Gross {
		t.Fatalf("%+v", l)
	}
	if x := do[ProjectView](o, "getProject", `{"id":`+id+`}`); len(x.Costs) != 1 || x.Sum.Open != 0 {
		t.Fatalf("%+v", x)
	}
}

// It went to the wrong customer: each hears only what is theirs, and the money of the one is not the other's.
func TestCorrectAnotherCustomer(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	d := o.invoice(cafe)
	n := do[DocumentView](o, "correctInvoice", `{"id":`+num(d.ID)+`}`)
	n = do[DocumentView](o, "updateDocument", `{"id":`+num(n.ID)+`,"change":{"partner":0,"customer":`+weber+`}}`)
	if n.Partner == d.Partner || n.Takes == nil || n.Takes.Along || n.Doc.Refers != "" || strings.Contains(n.Mail.Text, d.Number) {
		t.Fatalf("%+v", n)
	}
	n = do[DocumentView](o, "sendDocument", `{"id":`+num(n.ID)+`,"to":"buchhaltung@weber.example"}`)
	l := o.mails[len(o.mails)-2:]
	if l[0].To[0].Address != "buchhaltung@weber.example" || len(l[0].Files) != 1 || l[1].To[0].Address != d.SentTo || !strings.Contains(l[1].Text, d.Number) {
		t.Fatalf("%+v %+v", l[0].To, l[1].To)
	}
	if x := o.paper(d.ID); x.State != cancelled || n.State != open {
		t.Fatalf("%+v", x.Document)
	}
}

// Whoever cancels it after all keeps what they began, and it is not sent as if the old one still held.
func TestCorrectThenCancel(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	d := o.invoice(cafe)
	n := do[DocumentView](o, "correctInvoice", `{"id":`+num(d.ID)+`}`)
	if c := do[Cancelled](o, "cancelInvoice", `{"id":`+num(d.ID)+`}`); c.Draft != n.ID {
		t.Fatalf("%+v", c)
	}
	if n = o.paper(n.ID); n.Takes != nil {
		t.Fatalf("%+v", n.Takes)
	}
	n = do[DocumentView](o, "sendDocument", `{"id":`+num(n.ID)+`}`)
	if n.Number != "2026-003" || len(o.lastMail().Files) != 1 {
		t.Fatalf("%+v", n.Document)
	}
}
