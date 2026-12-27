package books

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/sales/salestest"
	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/jobs"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/scan"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// TestMain answers as the process that reads PDFs, which starts this same program again.
func TestMain(m *testing.M) { scan.Test(m) }

// office is a whole app on a clock of its own.
type office struct {
	*Books
	t     *testing.T
	ctx   context.Context
	now   time.Time
	mails []mail.Out
}

func newOffice(t *testing.T) *office {
	t.Helper()
	o := &office{t: t, now: time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)}
	_, err := app.New(t.Context(), App("ERP", "0", fstest.MapFS{"index.html": {Data: []byte("x")}}, func(b *Books) {
		o.Books = b
		o.Now = func() time.Time { return o.now }
		o.Post = func(_ context.Context, _ mail.Who, m mail.Out) error { o.mails = append(o.mails, m); return nil }
	}), slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// Whoever reads the log sees what each act was about, and a draft's is the draft, not its customer.
		l, err := store.All[string](context.Background(), o.DB, `SELECT DISTINCT op||' ('||note||', '||ref||')' FROM kit_act WHERE op NOT IN ('-', 'forgetPerson') AND note='' AND ref=''
			OR op='createDocument' AND ref NOT LIKE 'document/%' OR op='sendDocument' AND ref NOT LIKE 'document/%' OR op IN ('createExpense', 'readExpense', 'updateExpense') AND ref NOT LIKE 'expense/%'`)
		if err != nil || len(l) > 0 {
			t.Errorf("the log does not say what these were about: %q %v", l, err)
		}
		_ = o.DB.Close()
	})
	o.ctx = who.With(t.Context(), who.Person{Sub: "mia", Name: "Mia Sommer", Username: "mia", Admin: true, Lang: "de"})
	do[CompanyView](o, "updateCompany", `{"change":{"seller":{"name":"Tischlerei Sommer GmbH","street":"Werkstraße 3","zip":"50667","city":"Köln","country":"DE","vatId":"DE136695976","taxNumber":"214/5678/0123","iban":"DE02120300000000202051","email":"buero@sommer.example"},"greeting":"Viele Grüße\nMia Sommer","advisor":{"name":"Frau Kern","email":"kern@steuer.example"}}}`)
	return o
}

// keeper lets somebody who is no admin keep the books.
func (o *office) keeper(sub string) {
	o.t.Helper()
	if _, _, err := o.DB.Exec(o.ctx, `INSERT INTO setting (name, value) VALUES ('keepers', json_array(?))`, sub); err != nil {
		o.t.Fatal(err)
	}
}

func do[O any](o *office, name, in string) O {
	o.t.Helper()
	var out O
	v, err := o.R.Run(o.ctx, name, json.RawMessage(in))
	if err != nil {
		o.t.Fatalf("%s %s: %v", name, in, err)
	}
	raw, _ := json.Marshal(v)
	if err := json.Unmarshal(raw, &out); err != nil {
		o.t.Fatalf("%s: %v", name, err)
	}
	return out
}

func (o *office) refused(name, in, code string) {
	o.t.Helper()
	_, err := o.R.Run(o.ctx, name, json.RawMessage(in))
	var f *fault.Fault
	if !errors.As(err, &f) || f.Code != code {
		o.t.Fatalf("%s %s: %v, want %s", name, in, err, code)
	}
}

func (o *office) day(y int, m time.Month, d int) { o.now = time.Date(y, m, d, 9, 0, 0, 0, time.UTC) }

// invoice writes one over 1000 euros net, or the price given, and sends it, dated the day the clock shows.
func (o *office) invoice(customer string, price ...string) Document {
	o.t.Helper()
	p := append(price, "1000")[0]
	d := do[DocumentView](o, "createDocument", `{"customer":`+customer+`,"from":"`+o.Today().String()+`","lines":[{"title":"Tisch","qty":1,"unit":"piece","price":`+p+`}]}`)
	return do[DocumentView](o, "sendDocument", `{"id":`+num(d.Document.ID)+`}`).Document
}

func (o *office) job(f func(context.Context) error) {
	o.t.Helper()
	if err := f(who.With(o.ctx, who.App(who.Rule, "de"))); err != nil {
		o.t.Fatal(err)
	}
}

func (o *office) match() {
	o.t.Helper()
	o.job(func(ctx context.Context) error { _, err := o.matchAll(ctx); return err })
}

func (o *office) statement(day sales.Day, balance amount.Cents, e ...bank.Entry) {
	o.t.Helper()
	for i := range e {
		if e[i].ID == "" {
			e[i].ID = e[i].Day.String() + e[i].Name + e[i].Text + e[i].Sum.Decimal()
		}
	}
	if _, _, err := o.addStatements(o.ctx, []bank.Statement{{IBAN: "DE02120300000000202051", Entries: e, Balance: balance, BalanceDay: day}}); err != nil {
		o.t.Fatal(err)
	}
	o.match()
}

func (o *office) cards() []desk.Proposal {
	o.t.Helper()
	all := do[struct {
		Proposals []desk.Proposal `json:"proposals"`
	}](o, "listProposals", `{}`).Proposals
	for i := range all { // as somebody reads them whose page is German
		all[i].Title, all[i].Why, all[i].Without = words.Read(all[i].Title, "de"), words.Read(all[i].Why, "de"), words.Read(all[i].Without, "de")
	}
	return all
}

func (o *office) card(kind string) desk.Proposal {
	o.t.Helper()
	for _, p := range o.cards() {
		if p.Kind == kind {
			return p
		}
	}
	o.t.Fatalf("no card %s in %+v", kind, o.cards())
	return desk.Proposal{}
}

const cafe = `{"name":"Café Lindgren","street":"Marktplatz 1","zip":"50667","city":"Köln","email":"anna@lindgren.example","contact":"Anna Lindgren"}`

func TestFromQuoteToMoney(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	q := do[DocumentView](o, "createDocument", `{"kind":"quote","customer":`+cafe+`,"title":"Neue Theke","lines":[{"title":"Theke aus Eiche","qty":1,"unit":"piece","price":4800},{"title":"Einbau","qty":12.5,"unit":"hour","price":68},{"title":"Regal darüber","qty":1,"price":900,"optional":true}]}`)
	if len(q.Gaps) != 0 || q.Document.Net != 565000 || q.Totals.Gross != 672350 {
		t.Fatalf("%+v %+v", q.Gaps, q.Totals)
	}
	q = do[DocumentView](o, "sendDocument", `{"id":`+num(q.Document.ID)+`}`)
	if q.Document.Number != "A-2026-001" || q.Document.State != "sent" || len(o.mails) != 1 || len(o.mails[0].Files) != 1 || !bytes.HasPrefix(o.mails[0].Files[0].Data, []byte("%PDF")) {
		t.Fatalf("%+v %d", q.Document, len(o.mails))
	}
	do[DocumentView](o, "answerQuote", `{"id":`+num(q.Document.ID)+`,"yes":true}`)
	i := do[DocumentView](o, "copyDocument", `{"id":`+num(q.Document.ID)+`,"kind":"invoice"}`)
	if len(i.Document.Doc.Lines) != 2 {
		t.Fatalf("%+v", i.Document.Doc.Lines)
	}
	// An invoice needs to say when the work was done.
	o.refused("sendDocument", `{"id":`+num(i.Document.ID)+`}`, "not-ready")
	for where, next := range map[string]string{"company": "updateCompany", "customer": "savePartner", "document": "updateDocument"} {
		if got := fault.Of(o.notReady(o.ctx, []sales.Gap{{Name: "x", Where: where}})).Op; got != next {
			t.Errorf("what is missing about the %s is fixed with %s", where, got)
		}
	}
	do[DocumentView](o, "updateDocument", `{"id":`+num(i.Document.ID)+`,"change":{"from":"2026-02-16","to":"2026-02-27","early":{"rate":2,"days":7}}}`)
	i = do[DocumentView](o, "sendDocument", `{"id":`+num(i.Document.ID)+`}`)
	if i.Document.Number != "2026-001" || i.Document.State != "open" || i.Document.Due != "2026-03-16" {
		t.Fatalf("%+v", i.Document)
	}
	o.refused("updateDocument", `{"id":`+num(i.Document.ID)+`,"change":{"title":"x"}}`, "issued")
	if err := o.DB.Update(o.ctx, "document", i.Document.ID, store.Set{"gross": 1}); err == nil {
		t.Fatal("an issued invoice changed")
	}

	// The customer pays within a week and takes the two per cent.
	o.day(2026, 3, 9)
	o.statement(sales.On(2026, 3, 8), 1500000, bank.Entry{Day: sales.On(2026, 3, 6), Sum: 658903, Name: "CAFE LINDGREN", IBAN: "DE75512108001245126199", Text: "RG 2026-001 abzgl. Skonto"})
	i = do[DocumentView](o, "getDocument", `{"id":`+num(i.Document.ID)+`}`)
	if i.Document.State != "paid" || len(i.Payments) != 1 || i.Payments[0].Early != 13447 {
		t.Fatalf("%+v %+v", i.Document, i.Payments)
	}
	p := do[PartnerView](o, "getPartner", `{"id":`+num(i.Document.Partner)+`}`)
	if len(p.Partner.IBANs) != 1 || p.Partner.Customer != 10001 {
		t.Fatalf("%+v", p.Partner)
	}

	// The match is an act of its own that can be taken back, and then nobody makes it again by itself.
	l, err := store.One[int64](o.ctx, o.DB, `SELECT id FROM kit_act WHERE op='matchPayment' ORDER BY id DESC LIMIT 1`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.R.Run(o.ctx, "undo", json.RawMessage(`{"act":`+num(l)+`}`)); err != nil {
		t.Fatal(err)
	}
	o.match()
	if i = do[DocumentView](o, "getDocument", `{"id":`+num(i.Document.ID)+`}`); i.Document.State != "open" || i.Document.Paid != 0 {
		t.Fatalf("%+v", i.Document)
	}
	e, _ := o.entries(o.ctx, `1=1`)
	do[Entry](o, "assignEntry", `{"entry":`+num(e[0].ID)+`,"papers":[{"ref":"document/`+num(i.Document.ID)+`"}],"rest":"early"}`)
	if i = do[DocumentView](o, "getDocument", `{"id":`+num(i.Document.ID)+`}`); i.Document.State != "paid" {
		t.Fatalf("%+v", i.Document)
	}
}

func TestCancelAndRefund(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"from":"2026-03-02","lines":[{"title":"Tisch","qty":1,"unit":"piece","price":1000}]}`)
	i = do[DocumentView](o, "sendDocument", `{"id":`+num(i.Document.ID)+`}`)
	o.statement(sales.On(2026, 3, 2), 1500000, bank.Entry{Day: sales.On(2026, 3, 2), Sum: 119000, Name: "Anna Lindgren", IBAN: "DE75512108001245126199", Text: "2026-001"})
	c := do[Cancelled](o, "cancelInvoice", `{"id":`+num(i.Document.ID)+`,"again":true}`)
	if c.Cancellation.Document.Number != "2026-002" || c.Draft == 0 || c.Refund != 0 || c.Carried != 119000 || c.Cancellation.Document.State != paid {
		t.Fatalf("%+v", c)
	}
	// Nobody wants the corrected one after all: the money goes back.
	do[struct{}](o, "deleteDraft", `{"id":`+num(c.Draft)+`}`)
	l := do[struct {
		Payables []Payable `json:"payables"`
	}](o, "listPayables", `{}`)
	if len(l.Payables) != 1 || l.Payables[0].Sum != 119000 || l.Payables[0].IBAN == "" {
		t.Fatalf("%+v", l)
	}
}

func TestBills(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	d := salestest.Plain()
	d.Buyer.Name = "Tischlerei Sommer GmbH"
	d.Seller.VatID = "DE214578930"
	d.Date, d.From, d.To, d.Due = sales.On(2026, 2, 20), sales.On(2026, 2, 1), sales.On(2026, 2, 19), sales.On(2026, 3, 6)
	pdf, _, err := paper.Invoice(d, paper.Look{})
	if err != nil {
		t.Fatal(err)
	}
	take := func() Taken {
		f, err := o.Files.Put(o.ctx, "Rechnung.pdf", bytes.NewReader(pdf))
		if err != nil {
			t.Fatal(err)
		}
		l := do[struct {
			Files []Taken `json:"files"`
		}](o, "takeIn", `{"files":[`+num(f.ID)+`]}`)
		return l.Files[0]
	}
	x := take()
	if x.Kind != "expense" {
		t.Fatalf("%+v", x)
	}
	o.job(func(ctx context.Context) error { return o.read(ctx, x.Expense) })
	e := do[ExpenseView](o, "getExpense", `{"id":`+num(x.Expense)+`}`)
	if e.Expense.Gross != d.Totals().Gross || e.Expense.ReadBy != "data" || e.Expense.Number != "2026-0042" || len(e.Expense.Doc.Splits) != 2 {
		t.Fatalf("%+v", e.Expense)
	}
	if again := take(); again.Kind != "twin" {
		t.Fatalf("%+v", again)
	}
	if e.Expense.State != "ok" {
		t.Fatalf("%+v", e.Expense)
	}
	// Pay it, and the statement says that it happened.
	b := do[Batch](o, "preparePayments", `{"refs":["expense/`+num(x.Expense)+`"]}`)
	if len(b.Transfers) != 1 || b.File == 0 {
		t.Fatalf("%+v", b)
	}
	o.day(2026, 3, 4)
	o.statement(sales.On(2026, 3, 3), 800000, bank.Entry{Day: sales.On(2026, 3, 3), Sum: -b.Transfers[0].Sum, Name: "Studio Nord GmbH", IBAN: "DE02120300000000202051", Ref: b.Transfers[0].Ref})
	if e = do[ExpenseView](o, "getExpense", `{"id":`+num(x.Expense)+`}`); e.Expense.Paid != e.Expense.Gross {
		t.Fatalf("%+v", e.Expense)
	}
	// A final invoice takes off what the first ones asked for: the rest counts, and it says when one is missing.
	d = salestest.All()["final"]
	d.Buyer, d.Number, d.Date, d.Due = sales.Party{Name: "Tischlerei Sommer GmbH"}, "2026-0077", sales.On(2026, 3, 3), sales.On(2026, 3, 20)
	d.From, d.To, d.Seller.VatID = sales.On(2026, 2, 1), sales.On(2026, 3, 1), "DE214578930"
	if pdf, _, err = paper.Invoice(d, paper.Look{}); err != nil {
		t.Fatal(err)
	}
	x = take()
	o.job(func(ctx context.Context) error { return o.read(ctx, x.Expense) })
	e = do[ExpenseView](o, "getExpense", `{"id":`+num(x.Expense)+`}`)
	if s := d.Totals(); e.Expense.State != fine || e.Expense.Gross != s.Due || e.Expense.Doc.Before != s.Gross-s.Due || e.Expense.Doc.Net()+e.Expense.Doc.Vat() != s.Due || len(e.Findings) != 1 || e.Findings[0].Code != expense.NoEarlier {
		t.Fatalf("%+v %+v", e.Expense, e.Findings)
	}
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Studio Nord GmbH"},"number":"2026-0070","date":"2026-02-03","gross":`+e.Expense.Doc.Before.Decimal()+`,"category":"other","tax":"19"}`)
	if e = do[ExpenseView](o, "updateExpense", `{"id":`+num(x.Expense)+`,"change":{"note":"x"}}`); len(e.Findings) != 0 {
		t.Fatalf("%+v", e.Findings)
	}
	if e = do[ExpenseView](o, "updateExpense", `{"id":`+num(x.Expense)+`,"change":{"gross":`+d.Totals().Gross.Decimal()+`,"splits":[]}}`); e.Expense.Doc.Before != 0 {
		t.Fatalf("%+v", e.Expense)
	}
	// A receipt told in one sentence.
	r := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Shell"},"date":"2026-03-03","gross":71.40,"category":"car","tax":"19","how":"cash"}`)
	if r.Expense.State != "ok" || r.Expense.Paid != 7140 || r.Expense.Doc.Splits[0].Net != 6000 {
		t.Fatalf("%+v", r.Expense)
	}
}

func TestReminders(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"from":"2026-03-02","lines":[{"title":"Tisch","qty":1,"unit":"piece","price":1000}]}`)
	do[DocumentView](o, "sendDocument", `{"id":`+num(i.Document.ID)+`}`)
	o.statement(sales.On(2026, 3, 2), 1000000)
	o.day(2026, 3, 30)
	o.job(o.chase)
	// The last statement is old: it asks for a new one before it reminds anyone.
	o.card("statement")
	o.statement(sales.On(2026, 3, 29), 1000000)
	o.job(o.chase)
	// They wrote: nobody is reminded before their mail is answered.
	o.card("reminder")
	o.job(func(ctx context.Context) error {
		return o.wrote(ctx, Sent{Ref: ref("document", i.Document.ID)}, mail.Mail{ID: "riss@cafe.example", From: mail.Who{Address: "anna@cafe.example"}, Subject: "Re: Rechnung", Text: "Die Platte hat einen Riss."})
	})
	q := o.card("question")
	o.job(o.chase)
	for _, c := range o.cards() {
		if c.Kind == "reminder" {
			t.Fatalf("a reminder instead of an answer: %+v", c)
		}
	}
	do[any](o, "declineProposal", `{"id":`+num(q.ID)+`}`)
	o.job(o.chase)
	p := o.card("reminder")
	n := len(o.mails)
	if _, err := o.R.Run(o.ctx, "acceptProposal", json.RawMessage(`{"id":`+num(p.ID)+`}`)); err != nil {
		t.Fatal(err)
	}
	if len(o.mails) != n+1 || !strings.Contains(o.mails[n].Text, "2026-001") {
		t.Fatalf("%d mails: %s", len(o.mails), o.mails[n].Text)
	}
	o.job(o.chase)
	for _, c := range o.cards() {
		if c.Kind == "reminder" {
			t.Fatalf("reminded twice: %+v", c)
		}
	}
	v := do[Today](o, "getToday", `{}`)
	if v.Late.Count != 1 || v.Late.Sum != 119000 || !strings.Contains(v.Says, "überfällig") {
		t.Fatalf("%+v", v)
	}
}

func TestContractsAndProjects(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	do[Contract](o, "saveContract", `{"change":{"customer":`+cafe+`,"name":"Pflege der Möbel","ahead":true,"next":"2026-03-01","lines":[{"title":"Pflege","qty":1,"unit":"month","price":120}]}}`)
	o.job(o.billContracts)
	o.job(o.billContracts)
	p := o.card("document")
	out, err := o.R.Run(o.ctx, "acceptProposal", json.RawMessage(`{"id":`+num(p.ID)+`}`))
	if err != nil || len(o.mails) != 1 {
		t.Fatalf("%v %+v", err, out)
	}

	v := do[ProjectView](o, "saveProject", `{"change":{"name":"Hotel am Markt","customer":{"name":"Hotel am Markt","street":"Markt 2","zip":"50667","city":"Köln","email":"info@hotel.example"},"rate":68,"minutes":2400,"activities":["Werkstatt","Montage"]}}`)
	id := num(v.Project.ID)
	if _, err := o.R.Run(o.ctx, "billProject", json.RawMessage(`{"project":`+id+`}`)); err == nil || !strings.Contains(err.Error(), "Nobody has booked time") {
		t.Fatal(err)
	}
	do[Worked](o, "bookTime", `{"project":`+id+`,"day":"2026-02-25","minutes":450,"activity":"Werkstatt"}`)
	do[Worked](o, "bookTime", `{"project":`+id+`,"day":"2026-02-26","minutes":240,"activity":"Montage","person":"Jonas"}`)
	w := do[Worked](o, "bookTime", `{"project":`+id+`,"day":"2026-02-26","minutes":60,"activity":"Werkstatt","free":true}`)
	if v = do[ProjectView](o, "getProject", `{"id":`+id+`}`); v.Sum.Worked != 750 || v.Sum.Open != 690 || v.Sum.OpenSum != 78200 {
		t.Fatalf("%+v", v.Sum)
	}
	o.job(o.billMonth)
	d := do[ProjectView](o, "getProject", `{"id":`+id+`}`).Papers
	if len(d) != 1 || d[0].Net != 78200 || d[0].State != "draft" {
		t.Fatalf("%+v", d)
	}
	o.refused("billProject", `{"project":`+id+`}`, "nothing-to-bill")
	do[struct{}](o, "deleteTime", `{"id":`+num(w.ID)+`}`)
	// Throwing the draft away frees the time again.
	if _, err := o.R.Run(o.ctx, "deleteDraft", json.RawMessage(`{"id":`+num(d[0].ID)+`}`)); err != nil {
		t.Fatal(err)
	}
	if v = do[ProjectView](o, "getProject", `{"id":`+id+`}`); v.Sum.Open != 690 {
		t.Fatalf("%+v", v.Sum)
	}
}

func TestMonth(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"from":"2026-03-02","early":{"rate":2,"days":10},"lines":[{"title":"Tisch","qty":1,"unit":"piece","price":1000}]}`)
	do[DocumentView](o, "sendDocument", `{"id":`+num(i.Document.ID)+`}`)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Shell"},"date":"2026-03-03","gross":71.40,"category":"car","tax":"19","how":"cash"}`)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Trattoria"},"date":"2026-03-04","gross":119,"category":"entertainment","tax":"19","how":"card","occasion":"Neue Theke","guests":"Anna Lindgren, Mia Sommer"}`)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Hauptzollamt"},"date":"2026-03-05","gross":20,"category":"goods","tax":"import","how":"cash"}`)
	o.statement(sales.On(2026, 3, 31), 1000000,
		bank.Entry{Day: sales.On(2026, 3, 6), Sum: 116620, Name: "Café Lindgren", Text: "2026-001"},
		bank.Entry{Day: sales.On(2026, 3, 5), Sum: -11900, Name: "Trattoria", Text: "Kartenzahlung"},
		bank.Entry{Day: sales.On(2026, 3, 31), Sum: -990, Name: "", Text: "Entgeltabrechnung Kontoführung"},
		bank.Entry{Day: sales.On(2026, 3, 20), Sum: -4990, Name: "Unbekannt AG", Text: "Dauerauftrag"})
	o.refused("handOverMonth", `{"month":"2026-03"}`, "month-running")
	o.day(2026, 4, 3)
	v := do[MonthView](o, "getMonth", `{"month":"2026-03"}`)
	if v.State != "gaps" || len(v.Gaps) != 1 || v.Gaps[0].Kind != "paper" || v.In != 100000 || v.Out != 16990 || v.Tax != 19000-380-3040-2000 { // less the tax on the discount
		t.Fatalf("%+v", v)
	}
	id, _ := refID(v.Gaps[0].Ref, "entry")
	do[Entry](o, "noPaper", `{"entry":`+num(id)+`,"category":"software","reason":"verloren"}`)
	o.job(o.closeMonths)
	p := o.card("month")
	if _, err := o.R.Run(o.ctx, "acceptProposal", json.RawMessage(`{"id":`+num(p.ID)+`}`)); err != nil {
		t.Fatal(err)
	}
	m := o.mails[len(o.mails)-1]
	if m.To[0].Address != "kern@steuer.example" || len(m.Files) != 3 {
		t.Fatalf("%+v", m.To)
	}
	csv := string(m.Files[0].Data)
	for _, want := range []string{
		`1190,00;"S";"EUR";;;;10001;8400;`,  // the invoice
		`71,40;"S";"EUR";;;;4530;70001;"9"`, // fuel
		`71,40;"H";"EUR";;;;1000;70001`,     // paid in cash
		`1166,20;"S";"EUR";;;;1200;10001`,   // the customer paid
		`23,80;"S";"EUR";;;;8736;10001`,     // and took the discount
		`83,30;"S";"EUR";;;;4650;70002;"9"`, // 70 % of the dinner
		`119,00;"H";"EUR";;;;1200;70002`,
		`20,00;"S";"EUR";;;;1588;70003;`, // what customs took is no cost
		`9,90;"H";"EUR";;;;1200;4970`,
		`49,90;"H";"EUR";;;;1200;4806`, // the lost paper
	} {
		if !strings.Contains(csv, want) {
			t.Errorf("no %s in\n%s", want, csv)
		}
	}
	v = do[MonthView](o, "getMonth", `{"month":"2026-03"}`)
	if v.State != "handed" || v.Fresh != 0 || len(v.Files) != 3 {
		t.Fatalf("%+v", v)
	}
	o.refused("handOverMonth", `{"month":"2026-03"}`, "nothing-new")
	if _, err := o.ai("handOverMonth", `{"month":"2026-03"}`); err == nil || fault.Of(err).Code != "nothing-new" {
		t.Errorf("said before anybody is asked for a yes: %v", err)
	}
	// What comes late goes with the next month, in a file of its own.
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Shell"},"date":"2026-03-28","gross":50,"category":"car","tax":"19","how":"cash"}`)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Shell"},"date":"2026-04-02","gross":60,"category":"car","tax":"19","how":"cash"}`)
	o.day(2026, 5, 4)
	v = do[MonthView](o, "handOverMonth", `{"month":"2026-04","self":true}`)
	if len(v.Files) != 3 || !strings.Contains(v.Files[0].Name, "Nachtrag_2026-03") || v.SentTo != "" {
		t.Fatalf("%+v", v.Files)
	}
	if l := do[struct {
		Months []Month `json:"months"`
	}](o, "listMonths", `{}`); len(l.Months) != 3 {
		t.Fatalf("%+v", l)
	}
}

func TestToday(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	if v := do[Today](o, "getToday", `{}`); !v.Empty || v.Known {
		t.Fatalf("%+v", v)
	}
	var e []bank.Entry
	for m := time.November; m <= time.December+3; m++ {
		e = append(e, bank.Entry{Day: sales.On(2025, m, 1), Sum: -120000, Name: "Hausverwaltung", IBAN: "DE75512108001245126199", Text: "Miete Werkstatt"})
	}
	i := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"from":"2026-03-02","lines":[{"title":"Tisch","qty":1,"unit":"piece","price":1000}]}`)
	do[DocumentView](o, "sendDocument", `{"id":`+num(i.Document.ID)+`}`)
	o.statement(sales.On(2026, 3, 1), 100000, e...)
	v := do[Today](o, "getToday", `{}`)
	kinds := map[string]int{}
	for _, x := range v.Outlook.Items {
		kinds[x.Kind]++
	}
	if !v.Known || v.Balance != 100000 || kinds["invoice"] != 1 || kinds["regular"] != 2 || kinds["tax"] != 1 {
		t.Fatalf("%+v", v.Outlook)
	}
	if v.Outlook.Low.Sum >= 0 || !strings.Contains(v.Says, "eng auf dem Konto") {
		t.Fatalf("%s %+v", v.Says, v.Outlook.Low)
	}
	if len(v.Past) < 60 || v.Past[len(v.Past)-1].Sum != 100000 {
		t.Fatalf("%d", len(v.Past))
	}
}

// TestOperations holds every operation against what the page and other apps rely on.
func TestOperations(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	raw, err := json.Marshal(o.R.OpenAPI("ERP", "0"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"createDocument", "getPartner", "handOverMonth", "getToday"} {
		if !bytes.Contains(raw, []byte(`"`+name+`"`)) {
			t.Errorf("no %s", name)
		}
	}
	for _, x := range o.R.All() {
		if x.About == "" || x.Title.De == "" || x.Title.En == "" {
			t.Errorf("%s says too little", x.Name)
		}
	}
}

// TestEdits sends field after field without waiting, as someone who types fast does.
func TestEdits(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	fields := map[string]string{"street": "Kai 1", "zip": "20457", "city": "Hamburg", "phone": "040 1", "email": "a@b.example", "taxNumber": "22/123/45678"}
	var all sync.WaitGroup
	for k, v := range fields {
		all.Go(func() {
			if _, err := o.R.Run(o.ctx, "updateCompany", json.RawMessage(`{"change":{"seller":{"`+k+`":"`+v+`"}}}`)); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	raw, _ := json.Marshal(do[CompanyView](o, "getCompany", `{}`).Company.Seller)
	for k, v := range fields {
		if !strings.Contains(string(raw), `"`+k+`":"`+v+`"`) {
			t.Errorf("%s is lost: %s", k, raw)
		}
	}
}

// TestReads asks everything that can be asked without saying more, in an empty office: nothing there
// may be answered with an error of ours.
func TestReads(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	for _, x := range o.R.All() {
		if x.Kind != op.Read || len(x.In.Required) > 0 {
			continue
		}
		if _, err := o.R.Run(o.ctx, x.Name, json.RawMessage(`{}`)); err != nil {
			if f := fault.Of(err); f.Status >= 500 {
				t.Errorf("%s: %v", x.Name, err)
			}
		}
	}
}

// TestDemo plays the example company: what the page then shows, and the sentences its little model
// understands. The example is told from today, and whoever tries it out does so on any day: also in the
// first hour of a year, when the last month still has gaps, before a month goes to the tax advisor, and in the
// night the clocks change.
func TestDemo(t *testing.T) {
	t.Parallel()
	for _, at := range []string{"2026-12-28 14:00", "2027-01-01 00:20", "2027-01-06 09:00", "2027-03-28 03:20"} {
		t.Run(at, func(t *testing.T) {
			t.Parallel()
			o := &office{t: t}
			_, err := app.New(t.Context(), App("ERP", "0", fstest.MapFS{"index.html": {Data: []byte("x")}}, func(b *Books) {
				o.Books = b
				from, err := time.ParseInLocation("2006-01-02 15:04", at, b.Config.Zone)
				if err != nil {
					t.Fatal(err)
				}
				began := time.Now()
				b.Now = func() time.Time { return from.Add(time.Since(began)) }
			}), slog.New(slog.DiscardHandler), true, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = o.DB.Close() })
			o.ctx = who.With(t.Context(), who.Person{Sub: "mia", Name: "Mia Sommer", Username: "mia", Admin: true, Lang: "de"})
			if err := o.Play(who.With(t.Context(), who.App(who.Rule, "de"))); err != nil {
				t.Fatal(err)
			}
			v := do[Today](o, "getToday", `{}`)
			if v.Empty || !v.Known || v.Balance <= 0 || v.Late.Count == 0 || v.ToPay.Count == 0 || v.Look != 2 || v.Unclear != 2 || len(v.Outlook.Items) == 0 {
				t.Fatalf("%+v", v)
			}
			kinds := map[string]int{}
			for _, p := range o.cards() {
				kinds[p.Kind]++
			}
			for _, k := range []string{"account", "payments", "reminder", "month", "entry", "document", "alone"} {
				if kinds[k] == 0 || k == "month" && kinds[k] > 1 {
					t.Errorf("%d cards of the kind %s: %v", kinds[k], k, kinds)
				}
			}
			// What moved in the last days is still open; every month before them is complete.
			for _, m := range do[struct {
				Months []Month `json:"months"`
			}](o, "listMonths", `{}`).Months[1:] {
				open := m.Month == o.Today().Plus(-4).Format("2006-01")
				if one := do[MonthView](o, "getMonth", `{"month":"`+m.Month+`"}`); m.Missing > 0 && !open || one.Month != m {
					t.Errorf("%+v, the month itself %+v", m, one.Month)
				}
			}
			o.short()
			for ask, want := range map[string]string{
				"Schreib Weber eine Rechnung über 12 Stunden": "816,00", "Wer schuldet uns noch Geld?": "Hotel am Markt",
				"Rechne das Hotel ab": "Der Entwurf für", "Wie steht es ums Konto?": "€", "Who still owes us money?": "overdue",
			} {
				l := []demoMsg{{Role: "user", Content: json.RawMessage(`"` + ask + `"`)}}
				_, tool, args := demoAnswer(l)
				in, _ := json.Marshal(args)
				_, raw, err := o.R.Tell(o.ctx, tool, in)
				if err != nil {
					t.Fatalf("%s: %s %s: %v", ask, tool, in, err)
				}
				said, _ := json.Marshal(string(raw))
				call := demoMsg{Role: "assistant"}
				_ = json.Unmarshal([]byte(`[{"function":{"name":"`+tool+`"}}]`), &call.Calls)
				if text, _, _ := demoAnswer(append(l, call, demoMsg{Role: "tool", Content: said})); !strings.Contains(text, want) {
					t.Errorf("%s: %s", ask, text)
				}
			}
		})
	}
}

// TestModelAway: a paper the model cannot read right now is never given up. A person can type it in
// right away, and what they typed stays.
func TestModelAway(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	photo := func(name string) int64 {
		t.Helper()
		f, err := o.Files.Put(o.ctx, name, strings.NewReader("\x89PNG\r\n\x1a\n"+name))
		if err != nil {
			t.Fatal(err)
		}
		return do[struct {
			Files []Taken `json:"files"`
		}](o, "takeIn", `{"files":[`+num(f.ID)+`]}`).Files[0].Expense
	}
	see := func(id int64) ExpenseView { return do[ExpenseView](o, "getExpense", `{"id":`+num(id)+`}`) }
	try := func(id int64) error { return o.read(who.With(o.ctx, who.App(who.Rule, "de")), id) }
	var again jobs.Again

	// No model at all: said at once, tried again for as long as it takes.
	first, second := photo("taxi.png"), photo("hotel.png")
	for range 2 {
		if err := try(first); !errors.As(err, &again) {
			t.Fatalf("given up: %v", err)
		}
	}
	if e := see(first); e.State != look || !e.waits("no-model") || !strings.Contains(e.Findings[0].Says, "von selbst") || len(e.Pages) != 1 {
		t.Fatalf("%+v", e.Expense)
	}

	// A model that does not answer: a moment of patience before anyone hears of it.
	fails := func(err error) {
		o.Books.reader = func(context.Context, string, [][]byte) (expense.Doc, string, error) { return expense.Doc{}, "", err }
	}
	fails(fault.New(502, "model-away", "Weg. | Weg. | Warte.", "Away. | Away. | Wait.").After(time.Minute))
	if err := try(second); err == nil || errors.As(err, &again) || see(second).State != reading {
		t.Fatalf("no patience: %v", err)
	}
	o.now = o.now.Add(patience)
	if err := try(second); !errors.As(err, &again) || !see(second).waits("model-away") {
		t.Fatalf("%v %+v", err, see(second).Expense)
	}
	if err := try(first); !errors.As(err, &again) || !see(first).waits("model-away") {
		t.Fatalf("%v %+v", err, see(first).Expense)
	}
	fails(fault.New(502, "model-unpaid", "Leer. | Leer. | Lade.", "Empty. | Empty. | Top up.").After(time.Hour))
	if err := try(first); !errors.As(err, &again) || time.Until(again.At) < 50*time.Minute || !strings.Contains(see(first).Findings[0].Says, "Guthaben") {
		t.Fatalf("%v %+v", err, see(first).Expense)
	}
	if n := len(o.cards()); n != 2 {
		t.Fatalf("%d cards for two papers", n)
	}

	// The model is back. What someone said about the paper meanwhile stays with it.
	do[ExpenseView](o, "updateExpense", `{"id":`+num(first)+`,"change":{"note":"Messe","supplier":{"name":"Taxi Krause"}}}`)
	o.Books.reader = func(context.Context, string, [][]byte) (expense.Doc, string, error) {
		return expense.Doc{Supplier: sales.Party{Name: "Taxi Krause", City: "Köln"}, Number: "77", Date: sales.On(2026, 2, 27), Gross: 2350, Paid: true, TaxNumber: "214/1/1",
			Splits: []expense.Split{expense.SplitGross(2350, expense.Reduced)}}, "travel", nil
	}
	if err := try(first); err != nil {
		t.Fatal(err)
	}
	if e := see(first); e.State != fine || e.ReadBy != "model" || e.Expense.Gross != 2350 || e.Note != "Messe" || len(e.Pages) != 1 {
		t.Fatalf("%+v", e.Expense)
	}

	// Typed in on the card: that settles it, whatever the model says later.
	c := o.card("unread")
	o.refused("acceptProposal", `{"id":`+num(c.ID)+`}`, "input")
	do[desk.Accepted](o, "acceptProposal", `{"id":`+num(c.ID)+`,"changes":{"change":{"gross":119,"date":"2026-02-28","supplier":{"name":"Hotel Linde"},"text":"Übernachtung"}}}`)
	if err := try(second); err != nil {
		t.Fatal(err)
	}
	if e := see(second); e.ReadBy != "person" || e.Expense.Gross != 11900 || e.Name != "Hotel Linde" {
		t.Fatalf("%+v", e.Expense)
	}
	for _, c := range o.cards() {
		if c.Kind == "unread" {
			t.Fatalf("still asks: %+v", c)
		}
	}

	// A model that never gets it right: a person is asked, and it is not tried for ever.
	third := photo("park.png")
	fails(fault.New(502, "model-unfit", "Nein. | Nein. | Nein.", "No. | No. | No."))
	if err := try(third); err != nil {
		t.Fatal(err)
	}
	if e := see(third); e.State != look || e.unread() || o.card("unread").Without == "" {
		t.Fatalf("%+v", e.Expense)
	}
}

// TestGivenUp: papers an earlier version stopped reading are taken up again by the update.
func TestGivenUp(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	sql, err := migrations.ReadFile("migrations/002_unread.sql")
	if err != nil {
		t.Fatal(err)
	}
	run := func(q string, args ...any) {
		t.Helper()
		if _, _, err := o.DB.Exec(o.ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	at := store.Time(o.now)
	run(`INSERT INTO expense (id, state, doc, file, at) VALUES (1,'reading','{}',5,?1), (2,'look','{}',6,?1)`, at)
	run(`INSERT INTO kit_job (kind, key, payload, run_at, at, state, tries) VALUES ('read','1','{"id":1}',?1,?1,'failed',4)`, at)
	for _, q := range strings.SplitAfter(string(sql), ";\n") {
		if strings.TrimSpace(q) != "" {
			run(q)
		}
	}
	n, err := store.One[int](o.ctx, o.DB, `SELECT count(*) FROM kit_job WHERE kind='read' AND state='waiting' AND payload IN ('{"id":1}','{"id":2}')`)
	if err != nil || n != 2 {
		t.Fatalf("%d papers taken up again: %v", n, err)
	}
}

// TestReadsPhoto: a photo goes to the model as Claude's models take it, and its copy of the paper
// becomes an expense that rules have checked.
func TestReadsPhoto(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	form, _ := json.Marshal(`{"kind":"receipt","supplier":{"name":"Taxi Krause","taxNumber":"214/1/1"},"number":"77","date":"2026-02-27","currency":"EUR","gross":"23,50","taxes":[{"rate":"7","net":"21,96","tax":"1,54"}],"how":"cash","text":"Fahrt zur Messe","category":"travel"}`)
	pictures := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if bytes.Contains(raw, []byte(`"tool_choice"`)) {
			http.Error(w, `{"error":{"message":"tool_choice: type \"tool\" and \"any\" are not supported for this model."}}`, http.StatusBadRequest)
			return
		}
		pictures += bytes.Count(raw, []byte("data:image/png;base64,"))
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c1\",\"function\":{\"name\":%q,\"arguments\":%s}}]}}]}\n\ndata: [DONE]\n\n", ai.Answer, form)
	}))
	defer srv.Close()
	o.AI = &ai.Client{URL: srv.URL, Key: "k", Default: "big", Fast: "small"}
	f, err := o.Files.Put(o.ctx, "quittung.png", strings.NewReader("\x89PNG\r\n\x1a\nphoto"))
	if err != nil {
		t.Fatal(err)
	}
	id := do[struct {
		Files []Taken `json:"files"`
	}](o, "takeIn", `{"files":[`+num(f.ID)+`]}`).Files[0].Expense
	o.job(func(ctx context.Context) error { return o.read(ctx, id) })
	e := do[ExpenseView](o, "getExpense", `{"id":`+num(id)+`}`)
	if pictures != 1 || e.ReadBy != "model" || e.Name != "Taxi Krause" || e.Expense.Gross != 2350 || e.Day != "2026-02-27" || e.State != fine || e.Doc.Splits[0].Category != "travel" || e.How != "cash" || e.Expense.Paid != 2350 {
		t.Fatalf("%d pictures, %+v", pictures, e.Expense)
	}
}
