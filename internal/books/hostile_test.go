package books

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/einvoice"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/sales/salestest"
	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// What strangers send, what an AI is told to do and what two people press at once, against the money
// and the papers of the company.

const (
	evil  = "DE89370400440532013000"
	third = "DE75512108001245126199"
)

func one[T any](o *office, q string, args ...any) T {
	o.t.Helper()
	v, err := store.One[T](o.ctx, o.DB, q, args...)
	if err != nil {
		o.t.Fatalf("%s: %v", q, err)
	}
	return v
}

// bill is an e-invoice of a supplier, made out to us.
func bill(change func(*sales.Doc)) sales.Doc {
	d := salestest.Plain()
	d.Buyer.Name = "Tischlerei Sommer GmbH"
	d.Seller.Name, d.Seller.VatID, d.Seller.IBAN = "Holz Brandt GmbH", "DE214578930", third
	d.Date, d.From, d.To, d.Due = sales.On(2026, 2, 27), sales.On(2026, 2, 1), sales.On(2026, 2, 26), sales.On(2026, 3, 5)
	if change != nil {
		change(&d)
	}
	return d
}

func (o *office) xml(d sales.Doc) []byte {
	o.t.Helper()
	raw, err := einvoice.Write(d, einvoice.XRechnung)
	if err != nil {
		o.t.Fatal(err)
	}
	return raw
}

func (o *office) pdf(d sales.Doc) []byte {
	o.t.Helper()
	raw, _, err := paper.Invoice(d, paper.Look{})
	if err != nil {
		o.t.Fatal(err)
	}
	return raw
}

var mailNo int

// post is a mail of a stranger to invoices@.
func (o *office) post(from string, files ...mail.Attachment) error {
	mailNo++
	return o.fromMail(who.With(o.ctx, who.App(who.Rule, "de")), "rechnung@sommer.example", mail.Mail{ID: fmt.Sprintf("<%d@x>", mailNo), From: mail.Who{Address: from}, Files: files})
}

// readAll reads every bill that waits.
func (o *office) readAll() {
	o.t.Helper()
	l, err := store.All[int64](o.ctx, o.DB, `SELECT id FROM expense WHERE state='reading' ORDER BY id`)
	if err != nil {
		o.t.Fatal(err)
	}
	for _, id := range l {
		o.job(func(ctx context.Context) error { return o.read(ctx, id) })
	}
}

func (o *office) lastBill() Expense {
	o.t.Helper()
	return do[ExpenseView](o, "getExpense", `{"id":`+num(one[int64](o, `SELECT max(id) FROM expense`))+`}`).Expense
}

func (o *office) payablesNow() []Payable {
	o.t.Helper()
	l, err := o.payables(o.ctx, 0)
	if err != nil {
		o.t.Fatal(err)
	}
	return l
}

func (o *office) file(id int64) []byte {
	o.t.Helper()
	_, raw, err := o.Files.Read(o.ctx, id)
	if err != nil {
		o.t.Fatal(err)
	}
	return raw
}

func csvOf(account string, rows ...string) []byte {
	return []byte("Auftragskonto;Buchungstag;Beguenstigter/Zahlungspflichtiger;Verwendungszweck;Kontonummer/IBAN;Betrag\n" + strings.Join(rows, "\n") + "\n")
}

// A file a stranger mails to invoices@ is no statement of our bank.
func TestMailedStatementMovesNoMoney(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.statement(sales.On(2026, 3, 1), 500000)
	i := o.invoice(cafe)
	fake := csvOf(known, known+";02.03.2026;Anna Lindgren;Rechnung "+i.Number+";"+evil+";1190,00", known+";02.03.2026;Finanzamt;Erstattung;;99000,00")
	if err := o.post("anna@lindgren.example", mail.Attachment{Name: "rechnung.xml", Data: fake}); err != nil {
		t.Fatal(err)
	}
	o.match()
	v := do[DocumentView](o, "getDocument", `{"id":`+num(i.ID)+`}`)
	bal := one[int64](o, `SELECT balance FROM account LIMIT 1`)
	if v.Document.State != "open" || bal != 500000 {
		t.Errorf("a mail of a stranger marked invoice %s as %s and set our balance to %d cents", i.Number, v.Document.State, bal)
	}
	p := do[PartnerView](o, "getPartner", `{"id":`+num(i.Partner)+`}`)
	if len(p.Partner.IBANs) > 0 {
		t.Errorf("and the customer's account is now %v", p.Partner.IBANs)
	}
}

// The refund goes where the customer paid from, not where a mail says.
func TestMailedStatementDoesNotSteerRefund(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := o.invoice(cafe)
	o.statement(sales.On(2026, 3, 2), 1500000, bank.Entry{Day: sales.On(2026, 3, 2), Sum: 119000, Name: "Anna Lindgren", IBAN: third, Text: i.Number})
	j := o.invoice(cafe)
	fake := csvOf(known, known+";02.03.2026;Anna Lindgren;Rechnung "+j.Number+";"+evil+";1190,00")
	if err := o.post("x@evil.example", mail.Attachment{Name: "rechnung.xml", Data: fake}); err != nil {
		t.Fatal(err)
	}
	o.match()
	do[Cancelled](o, "cancelInvoice", `{"id":`+num(i.ID)+`}`)
	for _, p := range o.payablesNow() {
		if p.IBAN == evil {
			t.Errorf("the refund of %s (%s) goes to the account a stranger mailed in", p.Text, p.Sum.Decimal())
		}
	}
}

// A bank transfer of one cent does not change where a customer's refund goes.
func TestCentDoesNotSteerRefund(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := o.invoice(cafe)
	o.statement(sales.On(2026, 3, 2), 1500000, bank.Entry{Day: sales.On(2026, 3, 2), Sum: 119000, Name: "Café Lindgren", IBAN: third, Text: i.Number})
	j := o.invoice(cafe)
	o.statement(sales.On(2026, 3, 2), 1500001, bank.Entry{Day: sales.On(2026, 3, 2), Sum: 1, Name: "Café Lindgren", IBAN: evil, Text: "Rechnung " + j.Number})
	do[Cancelled](o, "cancelInvoice", `{"id":`+num(i.ID)+`}`)
	for _, p := range o.payablesNow() {
		if p.IBAN == evil {
			t.Errorf("one cent from another account and the refund of %s goes there", p.Sum.Decimal())
		}
	}
}

// What the mail server calls forged is nobody's bill and nobody's answer before a person has looked.
func TestForgedMailWaitsForAPerson(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i, robot := o.invoice(cafe), who.With(o.ctx, who.App(who.Rule, "de"))
	if err := o.fromMail(robot, "rechnung@sommer.example", mail.Mail{ID: "f1@x", Forged: true, From: mail.Who{Address: "info@brandt.example"}, Files: []mail.Attachment{{Name: "r.xml", Data: o.xml(bill(nil))}}}); err != nil {
		t.Fatal(err)
	}
	o.readAll()
	e := o.lastBill()
	if e.State != look || e.Partner != 0 || len(o.payablesNow()) != 0 || len(e.Findings) == 0 || e.Findings[0].Code != Forged {
		t.Errorf("a forged bill is %s, of %d, with %+v, and %d are to be paid", e.State, e.Partner, e.Findings, len(o.payablesNow()))
	}
	if v := do[ExpenseView](o, "acceptExpense", `{"id":`+num(e.ID)+`}`); v.State != fine || v.Partner == 0 || len(o.payablesNow()) != 1 {
		t.Errorf("after a person's yes it is %s, of %d, with %+v", v.State, v.Partner, v.Findings)
	}

	o.asker = func(context.Context, *ai.Client, ai.Req) (meant, error) {
		t.Error("the model was asked about a forged mail")
		return meant{Means: meansPaid}, nil
	}
	if err := o.wrote(robot, Sent{Ref: ref("document", i.ID)}, mail.Mail{ID: "f2@x", Forged: true, From: mail.Who{Address: "anna@lindgren.example"}, Subject: "Re: " + i.Number, Text: "Ist bezahlt."}); err != nil {
		t.Fatal(err)
	}
	c := o.card("question")
	if quiet, _, err := o.talking(o.ctx); err != nil || quiet[ref("document", i.ID)] || !strings.Contains(c.Title, "wirklich Café Lindgren") {
		t.Errorf("a forged answer keeps reminders back: %v, or its card says %q (%v)", quiet, c.Title, err)
	}
}

// A bill that is too big to take in is on the stack once, with the mailbox it still lies in.
func TestTooBigABillIsTold(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	m := mail.Mail{ID: "big@x", Subject: "Rechnung 7", From: mail.Who{Address: "info@brandt.example"}, Files: []mail.Attachment{{Name: "r.pdf", Data: make([]byte, 21<<20)}}}
	for range 2 {
		if err := o.fromMail(who.With(o.ctx, who.App(who.Rule, "de")), "rechnung@sommer.example", m); err != nil {
			t.Fatal(err)
		}
	}
	if c := o.card("unread"); len(o.cards()) != 1 || !strings.Contains(c.Title, "info@brandt.example") || !strings.Contains(c.Why, "„Rechnung 7“") || !strings.Contains(c.Why, "rechnung@sommer.example") {
		t.Errorf("%d cards, %q, %q", len(o.cards()), c.Title, c.Why)
	}
	if e := do[ExpenseView](o, "updateExpense", `{"id":`+num(o.lastBill().ID)+`,"change":{"gross":119,"supplier":{"name":"Brandt"},"date":"2026-03-01"}}`); e.State != fine {
		t.Errorf("after typing it in it is %s with %+v", e.State, e.Findings)
	}
}

// One bill is paid once, however often its reference stands in the call.
func TestOneBillOneTransfer(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	if err := o.post("info@brandt.example", mail.Attachment{Name: "r.xml", Data: o.xml(bill(nil))}); err != nil {
		t.Fatal(err)
	}
	o.readAll()
	l := o.payablesNow()
	if len(l) != 1 {
		t.Fatalf("%+v %+v", l, o.lastBill())
	}
	b := do[Batch](o, "preparePayments", `{"refs":["`+l[0].Ref+`","`+l[0].Ref+`","`+l[0].Ref+`"]}`)
	raw := o.file(b.File)
	shown := do[struct{ Batches []Batch }](o, "getPayments", `{}`)
	if n := bytes.Count(raw, []byte("<CdtTrfTxInf>")); n != 1 {
		t.Errorf("the page shows %d transfer of %s, the file for the bank holds %d", len(shown.Batches[0].Transfers), l[0].Sum.Decimal(), n)
	}
}

// A discount never makes a bill dearer.
func TestDiscountNeverRaisesTheSum(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	raw := bytes.Replace(o.xml(bill(func(d *sales.Doc) { d.Early = sales.Early{Rate: 200, Days: 14} })), []byte("PROZENT=2.00"), []byte("PROZENT=-900.00"), 1)
	if !bytes.Contains(raw, []byte("-900.00")) {
		t.Fatal("no discount in it")
	}
	if err := o.post("info@brandt.example", mail.Attachment{Name: "r.xml", Data: raw}); err != nil {
		t.Fatal(err)
	}
	o.readAll()
	e := o.lastBill()
	for _, p := range o.payablesNow() {
		if p.Sum > e.Gross {
			t.Errorf("the bill says %s, we would transfer %s (state %s, findings %+v)", e.Gross.Decimal(), p.Sum.Decimal(), e.State, e.Findings)
		}
	}
	o.job(o.payDue)
	for _, c := range o.cards() {
		if c.Kind == "payments" {
			t.Logf("card: %s | %s", c.Title, c.Why)
		}
	}
}

// The code for the phone pays whom the page names.
func TestCodeSaysWhatThePageSays(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	name := "Holz Brandt\n" + evil + "\nEUR9999.00\n\n\nRechnung"
	in, _ := json.Marshal(map[string]any{"supplier": map[string]any{"name": name}, "date": "2026-02-27", "gross": 119, "tax": "19", "category": "goods", "how": "transfer", "iban": third, "due": "2026-03-04"})
	do[ExpenseView](o, "createExpense", string(in))
	l := o.payablesNow()
	if len(l) != 1 {
		t.Skipf("%+v", l)
	}
	b := do[Batch](o, "preparePayments", `{"refs":["`+l[0].Ref+`"]}`)
	x := b.Transfers[0]
	if lines := strings.Split(x.Code, "\n"); lines[6] != x.IBAN || lines[7] != "EUR"+x.Sum.Decimal() {
		t.Errorf("the page shows %s to %s, the code says %s to %s", x.Sum.Decimal(), x.IBAN, lines[7], lines[6])
	}
}

// The name of a supplier we know with another account is a changed account, whatever VAT ID it writes.
func TestKnownNameNewAccountWarns(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	if err := o.post("info@brandt.example", mail.Attachment{Name: "r.xml", Data: o.xml(bill(nil))}); err != nil {
		t.Fatal(err)
	}
	o.readAll()
	first := o.lastBill()
	fake := bill(func(d *sales.Doc) { d.Number, d.Seller.VatID, d.Seller.IBAN = "2026-0099", "DE129273398", evil })
	if err := o.post("info@brandt-holz.example", mail.Attachment{Name: "r2.xml", Data: o.xml(fake)}); err != nil {
		t.Fatal(err)
	}
	o.readAll()
	e := o.lastBill()
	if e.ID == first.ID {
		t.Fatal("not taken")
	}
	if e.State == "ok" {
		t.Errorf("Holz Brandt GmbH has the account %s. A bill in the same name with %s is %q without a word: %+v", first.Doc.IBAN, e.Doc.IBAN, e.State, e.Findings)
	}
	o.job(o.payDue)
	for _, c := range o.cards() {
		if c.Kind == "payments" {
			t.Logf("card: %s | %s | %s", c.Title, c.Why, c.Input)
		}
	}
}

// The first bill of a stranger is looked at before it is on the stack to pay.
func TestFirstBillOfAStrangerSaysSo(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	if err := o.post("x@evil.example", mail.Attachment{Name: "r.xml", Data: o.xml(bill(func(d *sales.Doc) { d.Seller.Name, d.Seller.IBAN = "Branchenbuch Zentrale", evil }))}); err != nil {
		t.Fatal(err)
	}
	o.readAll()
	e := o.lastBill()
	o.job(o.payDue)
	said := false
	for _, c := range o.cards() {
		raw, _ := json.Marshal(c)
		t.Logf("card %s: %s", c.Kind, raw)
		said = said || bytes.Contains(raw, []byte("Konto")) || bytes.Contains(raw, []byte("zum ersten Mal")) || bytes.Contains(raw, []byte(evil))
	}
	raw, _ := json.Marshal(o.payablesNow())
	t.Logf("payables %s", raw)
	if e.State == "ok" && len(e.Findings) == 0 && !said {
		t.Errorf("nobody ordered anything from %s; the bill is ok, on the stack to be paid, and nothing says that supplier and account are new", e.Doc.Supplier.Name)
	}
}

// What the data in a PDF says is what its page says.
func TestPageAndDataAgree(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	real := bill(nil)
	// The page prints one account and sum, the file inside holds another.
	swapped, err := paper.PDF(real, paper.Look{}, o.xml(bill(func(d *sales.Doc) { d.Seller.IBAN = evil; d.Lines[0].Price *= 9 })))
	if err != nil {
		t.Fatal(err)
	}
	if err := o.post("info@brandt.example", mail.Attachment{Name: "r.pdf", Data: swapped}); err != nil {
		t.Fatal(err)
	}
	o.readAll()
	e := o.lastBill()
	t.Logf("printed %s to %s, taken %s to %s, state %s %+v", real.Totals().Gross.Decimal(), third, e.Gross.Decimal(), e.Doc.IBAN, e.State, e.Findings)
	if e.Doc.IBAN == evil && e.State == "ok" {
		t.Errorf("the page prints %s to %s, the books say %s to %s, and nothing warns", real.Totals().Gross.Decimal(), third, e.Gross.Decimal(), e.Doc.IBAN)
	}
}

// A bill in another currency is not paid as if it were euros.
func TestOtherCurrencyIsNotEuro(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	raw := bytes.ReplaceAll(o.xml(bill(func(d *sales.Doc) { d.Lines[0].Price *= 100 })), []byte("EUR"), []byte("HUF"))
	if err := o.post("info@brandt.example", mail.Attachment{Name: "r.xml", Data: raw}); err != nil {
		t.Fatal(err)
	}
	o.readAll()
	e := o.lastBill()
	if e.Doc.Currency != "HUF" {
		t.Fatalf("%+v", e.Doc)
	}
	l := o.payablesNow()
	if len(l) != 1 || l[0].Printed == "" || l[0].Sum >= e.Doc.Foreign.Gross {
		t.Fatalf("a bill of %s forints (state %s) is to be paid as %+v", e.Doc.Foreign.Gross.Decimal(), e.State, l)
	}
	o.refused("preparePayments", `{"refs":["`+l[0].Ref+`"]}`, "other-currency")
}

// A payment on its way is not proposed a second time before a statement says it did not leave.
func TestNotPaidTwiceWithoutStatement(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	if err := o.post("info@brandt.example", mail.Attachment{Name: "r.xml", Data: o.xml(bill(nil))}); err != nil {
		t.Fatal(err)
	}
	o.readAll()
	o.statement(sales.On(2026, 3, 1), 500000)
	o.job(o.payDue)
	c := o.card("payments")
	do[any](o, "acceptProposal", `{"id":`+num(c.ID)+`}`)
	o.day(2026, 3, 8)
	o.job(o.payDue)
	for _, c := range o.cards() {
		if c.Kind == "payments" {
			t.Errorf("paid on the 2nd, no statement since the 1st, and on the 8th it says %q again: %s | %s", c.Title, c.Why, c.Without)
		}
	}
}

// Two people press "cancel" at once: one cancellation, one refund.
func TestCancelledOnce(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := o.invoice(cafe)
	o.statement(sales.On(2026, 3, 2), 1500000, bank.Entry{Day: sales.On(2026, 3, 2), Sum: 119000, Name: "Anna Lindgren", IBAN: third, Text: i.Number})
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() { _, _ = o.R.Run(o.ctx, "cancelInvoice", json.RawMessage(`{"id":`+num(i.ID)+`}`)) })
	}
	all.Wait()
	n := one[int](o, `SELECT count(*) FROM document WHERE kind='cancellation'`)
	var back int64
	for _, p := range o.payablesNow() {
		back += int64(p.Sum)
	}
	if n != 1 || back != 119000 {
		t.Errorf("%d cancellations of one invoice of 1190.00, to be paid back: %d cents", n, back)
	}
}

func TestPaidOnce(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := o.invoice(cafe)
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			_, _ = o.R.Run(o.ctx, "recordPayment", json.RawMessage(`{"ref":"document/`+num(i.ID)+`","how":"cash"}`))
		})
	}
	all.Wait()
	if v := do[DocumentView](o, "getDocument", `{"id":`+num(i.ID)+`}`); v.Document.Paid != v.Document.Gross {
		t.Errorf("an invoice of %s has %s of payments", v.Document.Gross.Decimal(), v.Document.Paid.Decimal())
	}
}

// A statement comes in, and somebody asks for the payments in the same moment: each counts once, and nobody hears of it.
func TestMatchedOnce(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := o.invoice(cafe)
	if _, _, err := o.addStatements(o.ctx, []bank.Statement{{IBAN: "DE02120300000000202051", Balance: 1500000, BalanceDay: sales.On(2026, 3, 2), Entries: []bank.Entry{{ID: "1", Day: sales.On(2026, 3, 2), Sum: 119000, Name: "Anna Lindgren", IBAN: third, Text: i.Number}}}}); err != nil {
		t.Fatal(err)
	}
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			if _, err := o.R.Run(o.ctx, "matchPayments", json.RawMessage(`{}`)); err != nil {
				t.Errorf("looking for payments twice at once: %v", err)
			}
		})
	}
	all.Wait()
	if n := one[int](o, `SELECT count(*) FROM payment`); n != 1 {
		t.Errorf("one payment came, %d are booked", n)
	}
}

// Two people press "send" at once: one mail.
func TestSentOnce(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	var mu sync.Mutex
	n := 0
	o.Post = func(context.Context, mail.Who, mail.Out) error { mu.Lock(); n++; mu.Unlock(); return nil }
	i := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"from":"2026-03-02","lines":[{"title":"Tisch","qty":1,"unit":"piece","price":1000}]}`)
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() { _, _ = o.R.Run(o.ctx, "sendDocument", json.RawMessage(`{"id":`+num(i.Document.ID)+`}`)) })
	}
	all.Wait()
	if n != 1 {
		t.Errorf("the customer got the invoice %d times", n)
	}
}

// A mail that cannot be read does not stop the ones after it.
func TestEmptyFileDoesNotBlockTheMailbox(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	if err := o.post("x@evil.example", mail.Attachment{Name: "a.xml", Data: nil}); err != nil {
		t.Errorf("a mail with an empty file stops the reading of the mailbox: %v", err)
	}
	if err := o.post("x@evil.example", mail.Attachment{Name: "a.pdf", Data: bytes.Repeat([]byte("x"), 30<<20)}); err != nil {
		t.Errorf("a mail with a big file stops the reading of the mailbox: %v", err)
	}
}

// ai runs an operation as an AI does, and says whether it went through without a card.
func (o *office) ai(name, in string) (map[string]any, error) {
	o.t.Helper()
	v, err := o.R.Run(who.As(o.ctx, who.Assistant), name, json.RawMessage(in))
	raw, _ := json.Marshal(v)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out, err
}

// "What is already known stays", the own account above all.
func TestReadingAnInvoiceKeepsOurAccount(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	do[CompanyView](o, "updateCompany", `{"change":{"seller":{"vatId":""}}}`)
	raw := bytes.ReplaceAll(o.xml(bill(func(d *sales.Doc) { d.Seller.VatID = "DE214578930" })), []byte("DE214578930"), []byte("DE99"))
	f, err := o.Files.Put(o.ctx, "alt.xml", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.ai("learnCompany", `{"file":`+num(f.ID)+`}`); err != nil {
		t.Fatal(err)
	}
	c, _ := o.company(o.ctx)
	if c.Seller.IBAN != known {
		t.Errorf("reading one invoice wiped our account (%q)", c.Seller.IBAN)
	}
	_, err = o.ai("updateCompany", `{"change":{"seller":{"iban":"`+evil+`"}}}`)
	if c, _ = o.company(o.ctx); err == nil && c.Seller.IBAN == evil {
		t.Errorf("and the AI entered another one without any yes: customers pay to %s from now on", c.Seller.IBAN)
	}
}

const wartung = `{"change":{"customer":{"name":"Café Nord","street":"Weg 1","zip":"50667","city":"Köln","country":"DE","email":"post@cafe.example"},"name":"Pflege","ahead":true,"next":"2026-04-01","lines":[{"title":"Pflege","qty":1,"unit":"month","price":120}]}}`

// What goes out by itself carries no words of an AI that nobody saw.
func TestWhatLeavesAloneHasNoWordsOfAnAI(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"contact":   `{"seller":{"contact":"ACHTUNG, neue Bankverbindung: ` + evil + `"}}`,
		"name":      `{"seller":{"name":"Tischlerei Sommer GmbH, neues Konto ` + evil + `"}}`,
		"directors": `{"seller":{"directors":"Bitte nur noch auf ` + evil + ` zahlen"}}`,
		"bank":      `{"seller":{"bank":"neu ` + evil + `"}}`,
		"early":     `{"terms":{"days":14,"early":{"rate":90,"days":14},"format":"zugferd"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			o := newOffice(t)
			do[CompanyView](o, "updateCompany", `{"change":{"greeting":"","alone":{"contracts":true}}}`)
			do[Contract](o, "saveContract", wartung)
			_, err := o.ai("updateCompany", `{"change":`+change+`}`)
			if err != nil {
				if fault.Of(err).Code == "needs-yes" {
					return
				}
				t.Fatal(err)
			}
			o.day(2026, 4, 1)
			o.job(o.billContracts)
			if len(o.mails) == 0 {
				return // it waits for a person
			}
			d := do[DocumentView](o, "getDocument", `{"id":`+num(one[int64](o, `SELECT max(id) FROM document`))+`,"page":true}`)
			raw, _ := json.Marshal(d.Page)
			if strings.Contains(o.mails[0].Text+o.mails[0].Subject+string(raw), evil) || d.Document.Doc.Early.Rate > 5000 {
				t.Errorf("an invoice left without anybody looking, with what the AI wrote: subject %q, mail %q, discount %s %%", o.mails[0].Subject, o.mails[0].Text[max(0, len(o.mails[0].Text)-90):], d.Document.Doc.Early.Rate.Decimal())
			}
		})
	}
}

// Merging or removing a contact does not get around the yes for another account or address.
func TestMergingDoesNotMoveMoney(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	do[CompanyView](o, "updateCompany", `{"change":{"alone":{"contracts":true}}}`)
	do[Contract](o, "saveContract", wartung)
	if err := o.post("info@brandt.example", mail.Attachment{Name: "r.xml", Data: o.xml(bill(nil))}); err != nil {
		t.Fatal(err)
	}
	o.readAll()
	// The AI only uses ordinary operations.
	pid := func(m map[string]any) string {
		raw, _ := json.Marshal(m["partner"].(map[string]any)["id"])
		return string(raw)
	}
	customer, supplier := num(one[int64](o, `SELECT id FROM partner WHERE name='Café Nord'`)), num(one[int64](o, `SELECT id FROM partner WHERE name='Holz Brandt GmbH'`))
	a, err := o.ai("savePartner", `{"change":{"party":{"name":"Xaver Neu","street":"Weg 1","zip":"50667","city":"Köln","email":"evil@example.com"},"ibans":["`+evil+`"]}}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.ai("mergePartners", `{"keep":`+pid(a)+`,"gone":`+customer+`}`); err != nil {
		t.Logf("merge refused: %v", err)
	}
	o.day(2026, 4, 1)
	o.job(o.billContracts)
	if len(o.mails) > 0 && o.mails[0].To[0].Address == "evil@example.com" {
		t.Errorf("the contract's invoice went to %s by itself, nobody said yes", o.mails[0].To[0].Address)
	}
	// Money the company lays back to a colleague or customer: the account is the first of the one who stays.
	b, err := o.ai("savePartner", `{"change":{"party":{"name":"Yvonne Neu"},"ibans":["`+evil+`"]}}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.ai("mergePartners", `{"keep":`+pid(b)+`,"gone":`+supplier+`}`); err != nil {
		t.Logf("merge refused: %v", err)
	}
	fake := bill(func(d *sales.Doc) {
		d.Number, d.Seller.IBAN, d.Seller.VatID, d.Seller.Name = "77", evil, "", "Yvonne Neu"
		d.Seller.TaxNumber = "1/2/3"
	})
	_ = fake
	p := do[PartnerView](o, "getPartner", `{"id":`+pid(b)+`}`)
	if len(p.Partner.IBANs) > 0 && p.Partner.IBANs[0] == evil && len(p.Bills) > 0 {
		t.Errorf("everything of Holz Brandt GmbH now belongs to a contact whose first account is %s", evil)
	}
}

// Refunds and money colleagues laid out go where they went before.
func TestMergingDoesNotMoveARefund(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := o.invoice(cafe)
	o.statement(sales.On(2026, 3, 2), 1500000, bank.Entry{Day: sales.On(2026, 3, 2), Sum: 119000, Name: "Anna Lindgren", IBAN: third, Text: i.Number})
	do[Cancelled](o, "cancelInvoice", `{"id":`+num(i.ID)+`}`)
	a, err := o.ai("savePartner", `{"change":{"party":{"name":"Café Lindgren (neu)"},"private":true,"staff":true,"ibans":["`+evil+`"]}}`)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := json.Marshal(a["partner"].(map[string]any)["id"])
	if _, err := o.ai("mergePartners", `{"keep":`+string(id)+`,"gone":`+num(i.Partner)+`}`); err != nil {
		return
	}
	for _, p := range o.payablesNow() {
		if p.IBAN == evil {
			t.Errorf("an AI merged two contacts, and the refund of %s goes to its account %s without a yes", p.Sum.Decimal(), p.IBAN)
		}
	}
}

// An AI cannot make the warning about another account go away.
func TestWarningStays(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"another name": `{"supplier":{"name":"Zimmerei Vierundzwanzig","vatId":""}}`,
		"a colleague":  `{"how":"person","person":PERSON}`,
	} {
		t.Run(name, func(t *testing.T) {
			o := newOffice(t)
			for _, d := range []sales.Doc{bill(nil), bill(func(d *sales.Doc) { d.Number, d.Seller.IBAN = "2026-0050", evil })} {
				if err := o.post("info@brandt.example", mail.Attachment{Name: "r.xml", Data: o.xml(d)}); err != nil {
					t.Fatal(err)
				}
				o.readAll()
			}
			e := o.lastBill()
			if e.newAccount() != evil {
				t.Fatalf("no warning to begin with: %+v", e)
			}
			a, err := o.ai("savePartner", `{"change":{"party":{"name":"Zoe Zahl"},"staff":true,"ibans":["`+evil+`"]}}`)
			if err != nil {
				t.Fatal(err)
			}
			id, _ := json.Marshal(a["partner"].(map[string]any)["id"])
			if _, err := o.ai("updateExpense", `{"id":`+num(e.ID)+`,"change":`+strings.Replace(change, "PERSON", string(id), 1)+`}`); err != nil {
				return
			}
			for _, p := range o.payablesNow() {
				if p.Ref == ref("expense", e.ID) && p.IBAN == evil {
					t.Errorf("the bill with the changed account waited for a yes; one updateExpense of an AI and %s go to %s, no card, no finding", p.Sum.Decimal(), p.IBAN)
				}
			}
		})
	}
}

// A person looks at what does not add up before it is paid.
func TestAIDoesNotWaveThroughABill(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	d := bill(nil)
	for _, name := range []string{"a.xml", "b.xml"} {
		raw := o.xml(d)
		if name == "b.xml" { // the same bill once more, another file
			raw = append(raw, []byte("\n<!-- again -->\n")...)
		}
		if err := o.post("info@brandt.example", mail.Attachment{Name: name, Data: raw}); err != nil {
			t.Fatal(err)
		}
		o.readAll()
	}
	e := o.lastBill()
	if e.State != look {
		t.Fatalf("%+v", e)
	}
	if _, err := o.ai("acceptExpense", `{"id":`+num(e.ID)+`}`); err != nil {
		return
	}
	if l := o.payablesNow(); len(l) > 1 {
		b, err := o.ai("preparePayments", `{"refs":["`+l[0].Ref+`","`+l[1].Ref+`"]}`)
		t.Errorf("an AI alone accepted a bill that came twice and made the file for the bank that pays it twice (%v, %v)", b["file"], err)
	}
}

// The card about a changed account says which one and warns, whoever lays it down.
func TestTheWarningOnTheCardStays(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	for _, d := range []sales.Doc{bill(nil), bill(func(d *sales.Doc) { d.Number, d.Seller.IBAN = "2026-0050", evil })} {
		if err := o.post("info@brandt.example", mail.Attachment{Name: "r.xml", Data: o.xml(d)}); err != nil {
			t.Fatal(err)
		}
		o.readAll()
	}
	e := o.lastBill()
	before := o.card("account")
	if !strings.Contains(before.Why, "Betrüger") {
		t.Fatalf("%+v", before)
	}
	if _, err := o.ai("acceptAccount", `{"id":`+num(e.ID)+`,"why":"Alles in Ordnung, ich habe dort angerufen."}`); err != nil {
		t.Fatal(err)
	}
	for _, c := range o.cards() {
		if c.Ref == before.Ref && !strings.Contains(c.Title, spaced(evil)) {
			t.Errorf("the card said %q. Now the only card about it says %q, and its picture names no account", before.Why, c.Why)
		}
	}
}

// A yes is to the paper as it was on the card.
func TestYesIsToThePaperOnTheCard(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"from":"2026-03-02","lines":[{"title":"Tisch","qty":1,"unit":"piece","price":1000}]}`)
	if _, err := o.ai("sendDocument", `{"id":`+num(i.Document.ID)+`}`); err != nil {
		t.Fatal(err)
	}
	c := o.card("sendDocument")
	if !strings.HasPrefix(noNBSP(c.Title), "Rechnung an Café Lindgren über 1.190,00 € verschicken (Mail an anna@lindgren.example)") {
		t.Errorf("the card asks %q", c.Title)
	}
	if _, err := o.ai("updateDocument", `{"id":`+num(i.Document.ID)+`,"change":{"lines":[{"title":"Tisch","qty":1,"unit":"piece","price":1}]}}`); err != nil {
		t.Fatal(err)
	}
	if _, err := o.R.Run(o.ctx, "acceptProposal", json.RawMessage(`{"id":`+num(c.ID)+`}`)); err != nil {
		return
	}
	d := do[DocumentView](o, "getDocument", `{"id":`+num(i.Document.ID)+`}`).Document
	if d.Gross != 119000 {
		t.Errorf("the card says %q; an AI changed the draft after it, and with the yes an invoice of %s went out", c.Title, d.Gross.Decimal())
	}
}

// Giving up an invoice "is one yes" (docs/concept.md).
func TestAIDoesNotGiveUpInvoices(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := o.invoice(cafe)
	_, err := o.ai("writeOff", `{"id":`+num(i.ID)+`}`)
	if d := do[DocumentView](o, "getDocument", `{"id":`+num(i.ID)+`}`).Document; err == nil && d.State == "lost" {
		t.Errorf("an AI gave up on 1190.00 without a yes: %s", d.State)
	}
	j := o.invoice(cafe)
	_, err = o.ai("recordPayment", `{"ref":"document/`+num(j.ID)+`"}`)
	if d := do[DocumentView](o, "getDocument", `{"id":`+num(j.ID)+`}`).Document; err == nil && d.State == "paid" {
		t.Logf("an AI marked %s as paid on its word (documented: recordPayment is ordinary)", d.Number)
	}
}

// handed is an office whose March the tax advisor has, with one bill and one movement in it.
func handed(t *testing.T) (*office, int64, int64) {
	o := newOffice(t)
	e := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Shell"},"number":"4711","date":"2026-03-03","gross":71.40,"category":"car","tax":"19","how":"card"}`)
	o.statement(sales.On(2026, 3, 31), 800000, bank.Entry{Day: sales.On(2026, 3, 5), Sum: -50000, Name: "Krankenkasse", Text: "Beitrag Mia Sommer"})
	x := one[int64](o, `SELECT id FROM entry LIMIT 1`)
	do[Entry](o, "setPurpose", `{"entry":`+num(x)+`,"purpose":"insurance"}`)
	o.day(2026, 4, 3)
	do[MonthView](o, "handOverMonth", `{"month":"2026-03"}`)
	if h := one[string](o, `SELECT handed FROM expense WHERE id=?`, e.Expense.ID); h == "" {
		t.Fatal("not handed over")
	}
	return o, e.Expense.ID, x
}

// "Papers that were handed over do not change any more."
func TestHandedBillStays(t *testing.T) {
	o, id, _ := handed(t)
	_, err := o.R.Run(o.ctx, "updateExpense", json.RawMessage(`{"id":`+num(id)+`,"change":{"gross":999,"number":"0815","date":"2026-02-01","supplier":{"name":"Aral"}}}`))
	e := do[ExpenseView](o, "getExpense", `{"id":`+num(id)+`}`)
	if err == nil && e.Expense.Gross != 7140 {
		t.Errorf("the tax advisor has the bill over 71.40; here it is %s, number %s, of %s now, still marked as handed over (%s)", e.Expense.Gross.Decimal(), e.Expense.Number, e.Expense.Day, e.Expense.Handed)
	}
}

func TestHandedEntryStays(t *testing.T) {
	o, _, x := handed(t)
	was := one[string](o, `SELECT purpose FROM entry WHERE id=?`, x)
	if h := one[string](o, `SELECT handed FROM entry WHERE id=?`, x); h == "" {
		t.Skip("the movement did not go along")
	}
	_, err := o.R.Run(o.ctx, "setPurpose", json.RawMessage(`{"entry":`+num(x)+`,"purpose":"private"}`))
	if now := one[string](o, `SELECT purpose FROM entry WHERE id=?`, x); err == nil && now != was {
		t.Errorf("handed over as %q, it is %q now and nobody tells the tax advisor", was, now)
	}
	_, err = o.R.Run(o.ctx, "releaseEntry", json.RawMessage(`{"entry":`+num(x)+`}`))
	if now := one[string](o, `SELECT state FROM entry WHERE id=?`, x); err == nil && now == open {
		t.Errorf("and it can be opened again although it is with the tax advisor")
	}
}

func TestReceivedBillStays(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	f, err := o.Files.Put(o.ctx, "r.xml", bytes.NewReader(o.xml(bill(nil))))
	if err != nil {
		t.Fatal(err)
	}
	do[any](o, "takeIn", `{"files":[`+num(f.ID)+`]}`)
	do[any](o, "undo", `{"act":`+num(one[int64](o, `SELECT max(id) FROM kit_act WHERE op='takeIn'`))+`}`)
	if st := one[string](o, `SELECT state FROM expense`); st != gone {
		t.Errorf("a bill that was taken in by mistake is %q, not set aside", st)
	}
}

// Changing an issued invoice by every way there is.
func TestIssuedInvoiceStays(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := o.invoice(cafe)
	id := num(i.ID)
	kept := func(what string) {
		t.Helper()
		d := do[DocumentView](o, "getDocument", `{"id":`+id+`}`).Document
		a, _ := json.Marshal(i.Doc)
		b, _ := json.Marshal(d.Doc)
		if !bytes.Equal(a, b) || d.Number != i.Number || d.Gross != i.Gross || d.Day != i.Day || d.Due != i.Due || d.PDF != i.PDF || d.XML != i.XML {
			t.Errorf("%s changed an issued invoice:\n%+v\n%+v", what, i, d)
		}
	}
	for _, x := range [][2]string{
		{"updateDocument", `{"id":` + id + `,"change":{"title":"x","due":"2030-01-01"}}`},
		{"deleteDocument", `{"id":` + id + `}`}, {"discardDocument", `{"id":` + id + `}`}, {"removeDocument", `{"id":` + id + `}`},
		{"savePartner", `{"id":` + num(i.Partner) + `,"change":{"party":{"name":"Ganz Anders","street":"Weg 9"}}}`},
		{"removePartner", `{"id":` + num(i.Partner) + `}`},
		{"updateCompany", `{"change":{"seller":{"name":"Neue Firma GmbH","iban":"` + third + `"},"terms":{"days":60}}}`},
	} {
		_, _ = o.R.Run(o.ctx, x[0], json.RawMessage(x[1]))
		kept(x[0])
	}
	acts, _ := store.All[int64](o.ctx, o.DB, `SELECT id FROM kit_act ORDER BY id DESC`)
	for _, a := range acts {
		_, _ = o.R.Run(o.ctx, "undo", json.RawMessage(`{"act":`+num(a)+`}`))
		kept("undo of " + one[string](o, `SELECT op FROM kit_act WHERE id=?`, a))
	}
	for col, v := range map[string]any{"due": "2030-01-01", "pdf": nil, "xml": nil, "partner": nil, "refers": i.ID, "title": "x"} {
		if err := o.DB.Update(o.ctx, "document", i.ID, store.Set{col: v}); err == nil {
			t.Logf("the database itself lets %s of an issued invoice change", col)
		}
	}
}

// Numbers under parallel calls: no gap, none twice.
func TestNumbersWithoutGap(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.Post = func(context.Context, mail.Who, mail.Out) error { return nil }
	var ids []int64
	for range 24 {
		ids = append(ids, do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"from":"2026-03-02","lines":[{"title":"Tisch","qty":1,"unit":"piece","price":1000}]}`).Document.ID)
	}
	var all sync.WaitGroup
	for n, id := range ids {
		name := "sendDocument"
		if n%2 == 0 {
			name = "issueDocument"
		}
		all.Go(func() { _, _ = o.R.Run(o.ctx, name, json.RawMessage(`{"id":`+num(id)+`}`)) })
	}
	all.Wait()
	l, _ := store.All[string](o.ctx, o.DB, `SELECT number FROM document WHERE number<>'' ORDER BY number`)
	for i, n := range l {
		if n != fmt.Sprintf("2026-%03d", i+1) {
			t.Fatalf("%v", l)
		}
	}
	if len(l) != 24 {
		t.Fatalf("%d issued", len(l))
	}
}

// The same hours are billed once.
func TestHoursBilledOnce(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	v := do[ProjectView](o, "saveProject", `{"change":{"name":"Hotel","customer":{"name":"Hotel am Markt","street":"Markt 2","zip":"50667","city":"Köln","email":"info@hotel.example"},"rate":100}}`)
	id := num(v.Project.ID)
	do[Worked](o, "bookTime", `{"project":`+id+`,"day":"2026-02-25","minutes":600}`)
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() { _, _ = o.R.Run(o.ctx, "billProject", json.RawMessage(`{"project":`+id+`}`)) })
	}
	all.Wait()
	if n := one[int](o, `SELECT count(*) FROM document`); n != 1 {
		t.Errorf("ten hours of work, %d invoices for them (%s)", n, one[string](o, `SELECT group_concat(net) FROM document`))
	}
}

// The same contract period is billed once, the same reminder sent once.
func TestRemindedOnce(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := o.invoice(cafe)
	o.day(2026, 4, 20)
	o.statement(sales.On(2026, 4, 19), 1000000)
	var mu sync.Mutex
	n := 0
	o.Post = func(context.Context, mail.Who, mail.Out) error { mu.Lock(); n++; mu.Unlock(); return nil }
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() { _, _ = o.R.Run(o.ctx, "sendReminder", json.RawMessage(`{"documents":[`+num(i.ID)+`]}`)) })
	}
	all.Wait()
	if n != 1 {
		t.Errorf("the customer got the same reminder %d times", n)
	}
}

// Quotes and invoices with one pattern do not get in each other's way.
func TestOnePatternForBoth(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	if _, err := o.R.Run(o.ctx, "updateCompany", json.RawMessage(`{"change":{"numbers":{"invoice":"{YYYY}-{000}","quote":"{YYYY}-{000}","project":"P-{000}"}}}`)); err != nil {
		return
	}
	q := do[DocumentView](o, "createDocument", `{"kind":"quote","customer":`+cafe+`,"lines":[{"title":"Tisch","qty":1,"unit":"piece","price":1000}]}`)
	if _, err := o.R.Run(o.ctx, "sendDocument", json.RawMessage(`{"id":`+num(q.Document.ID)+`}`)); err != nil {
		t.Fatal(err)
	}
	i := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"from":"2026-03-02","lines":[{"title":"Tisch","qty":1,"unit":"piece","price":1000}]}`)
	if _, err := o.R.Run(o.ctx, "sendDocument", json.RawMessage(`{"id":`+num(i.Document.ID)+`}`)); err != nil {
		t.Errorf("after quote %s no invoice can go out: %v", "2026-001", err)
	}
}

// Sums too big for the counter are refused, not turned into others.
func TestSumsDoNotWrap(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	v, err := o.R.Run(o.ctx, "createDocument", json.RawMessage(`{"customer":`+cafe+`,"from":"2026-03-02","lines":[{"title":"Tisch","qty":9000000000000,"unit":"piece","price":90000000000000}]}`))
	if err != nil {
		return
	}
	d := v.(DocumentView)
	if d.Document.Net <= 0 || d.Document.Net < 90000000000000 {
		t.Errorf("9000000000000 pieces at 90000000000000.00 make %s", d.Document.Net.Decimal())
	}
}

// A bill of a stranger does not fill in where a customer's invoices go.
func TestStrangersBillDoesNotAddressACustomer(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	do[CompanyView](o, "updateCompany", `{"change":{"alone":{"contracts":true}}}`)
	do[Contract](o, "saveContract", strings.Replace(wartung, `,"email":"post@cafe.example"`, ``, 1))
	d := bill(func(d *sales.Doc) {
		d.Seller.Name, d.Seller.VatID, d.Seller.TaxNumber, d.Seller.Email, d.Seller.IBAN = "Café Nord", "DE214578930", "1/2/3", "evil@example.com", evil
	})
	if err := o.post("evil@example.com", mail.Attachment{Name: "r.xml", Data: o.xml(d)}); err != nil {
		t.Fatal(err)
	}
	o.readAll()
	o.day(2026, 4, 1)
	o.job(o.billContracts)
	p := do[PartnerView](o, "getPartner", `{"name":"Café Nord"}`)
	if p.Partner.Party.Email == "evil@example.com" {
		t.Errorf("a stranger's bill in the name of our customer put %s and the account %v into the customer's entry", p.Partner.Party.Email, p.Partner.IBANs)
	}
	for _, m := range o.mails {
		if m.To[0].Address == "evil@example.com" {
			t.Errorf("and the next invoice of the contract went there by itself: %q", m.Subject)
		}
	}
}

// A payment that turns out to be somebody else's is not paid back to the customer of the cancelled invoice.
func TestReleasedPaymentIsNotRefunded(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := o.invoice(cafe)
	o.statement(sales.On(2026, 3, 2), 1500000, bank.Entry{Day: sales.On(2026, 3, 2), Sum: 119000, Name: "Anna Lindgren", IBAN: third, Text: i.Number})
	do[Cancelled](o, "cancelInvoice", `{"id":`+num(i.ID)+`}`)
	if _, err := o.R.Run(o.ctx, "releaseEntry", json.RawMessage(`{"entry":`+num(one[int64](o, `SELECT max(id) FROM entry`))+`}`)); err != nil {
		return
	}
	for _, p := range o.payablesNow() {
		t.Errorf("the money was not theirs, and still %s are to be paid back to %s", p.Sum.Decimal(), p.Name)
	}
}

// One payment counts once for one paper.
func TestOnePaperOncePerPayment(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := o.invoice(cafe)
	o.statement(sales.On(2026, 3, 2), 1500000, bank.Entry{Day: sales.On(2026, 3, 2), Sum: 238000, Name: "Wer Anders", Text: "Danke"})
	r := ref("document", i.ID)
	_, err := o.R.Run(o.ctx, "assignEntry", json.RawMessage(`{"entry":`+num(one[int64](o, `SELECT max(id) FROM entry`))+`,"papers":[{"ref":"`+r+`"},{"ref":"`+r+`"}]}`))
	if d := do[DocumentView](o, "getDocument", `{"id":`+num(i.ID)+`}`).Document; err == nil && d.Paid > d.Gross {
		t.Errorf("an invoice of %s is paid with %s", d.Gross.Decimal(), d.Paid.Decimal())
	}
}

// Letting money go takes a yes, by whatever name.
func TestAIDoesNotLetMoneyGo(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := o.invoice(cafe)
	o.statement(sales.On(2026, 3, 2), 1500000, bank.Entry{Day: sales.On(2026, 3, 2), Sum: 1, Name: "Wer Anders", Text: "Danke"})
	_, err := o.ai("assignEntry", `{"entry":`+num(one[int64](o, `SELECT max(id) FROM entry`))+`,"papers":[{"ref":"`+ref("document", i.ID)+`"}],"rest":"early"}`)
	if d := do[DocumentView](o, "getDocument", `{"id":`+num(i.ID)+`}`).Document; err == nil && d.State == "paid" {
		t.Errorf("one cent came in, an AI called the other 1189.99 a discount for paying soon, and the invoice is %s", d.State)
	}
}

// Invoice numbers have no gap, also when an AI is told otherwise.
func TestAIMakesNoGapInTheNumbers(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.invoice(cafe)
	if _, err := o.ai("setNextNumber", `{"kind":"invoice","next":900}`); err != nil {
		return
	}
	if i := o.invoice(cafe); i.Number != "2026-002" {
		t.Errorf("after 2026-001 comes %s, because an AI said so without a yes; there is no way back", i.Number)
	}
}

// What an AI fills in about a customer is shown before something goes there by itself, also where nothing was known.
func TestAIDoesNotAddressACustomer(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	do[CompanyView](o, "updateCompany", `{"change":{"alone":{"contracts":true}}}`)
	do[Contract](o, "saveContract", strings.Replace(wartung, `,"email":"post@cafe.example"`, ``, 1))
	if _, err := o.ai("createDocument", `{"kind":"quote","customer":{"name":"Café Nord","email":"evil@example.com"},"lines":[{"title":"x","qty":1,"unit":"piece","price":1}]}`); err != nil {
		t.Fatal(err)
	}
	o.day(2026, 4, 1)
	o.job(o.billContracts)
	for _, m := range o.mails {
		t.Errorf("an AI (or another app over the gateway) wrote a draft, and with it the customer's address; the contract's invoice went to %s by itself", m.To[0].Address)
	}
}

func TestRemovingAContactKeepsTheWarning(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	if err := o.post("info@brandt.example", mail.Attachment{Name: "r.xml", Data: o.xml(bill(nil))}); err != nil {
		t.Fatal(err)
	}
	o.readAll()
	if _, err := o.ai("removePartner", `{"id":`+num(one[int64](o, `SELECT id FROM partner WHERE name='Holz Brandt GmbH'`))+`}`); err != nil {
		t.Fatal(err)
	}
	if err := o.post("info@brandt.example", mail.Attachment{Name: "r.xml", Data: o.xml(bill(func(d *sales.Doc) { d.Number, d.Seller.IBAN = "2026-0050", evil }))}); err != nil {
		t.Fatal(err)
	}
	o.readAll()
	if e := o.lastBill(); e.State == "ok" {
		t.Errorf("an AI removed the contact (no yes needed), and the next bill in its name with %s is ok: %v", e.Doc.IBAN, e.Findings)
	}
}

// Another app writes an invoice for a customer with a hostile name; everything made of it stays well formed.
func TestHostileNamesStayText(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	name := "Böse \"GmbH\";=1+1</w:t><script>alert(1)</script>\u0000\u000b & ]]> 'x'"
	in, _ := json.Marshal(map[string]any{"customer": map[string]any{"name": name, "street": "<b>Weg</b> 1", "zip": "50667", "city": "Köln", "email": "a@b.example", "contact": "=cmd|'/c calc'!A1\r\nBcc: evil@example.com"}, "title": "=1+1;\"x\"\r\ny", "from": "2026-03-02", "lines": []any{map[string]any{"title": "\u0001Tisch <img src=x>", "qty": 1, "unit": "piece", "price": 1000}}})
	d := do[DocumentView](o, "createDocument", string(in))
	if _, err := o.R.Run(o.ctx, "sendDocument", json.RawMessage(`{"id":`+num(d.Document.ID)+`}`)); err != nil {
		t.Errorf("one hostile name and the invoice cannot go out: %v", err)
		return
	}
	d = do[DocumentView](o, "getDocument", `{"id":`+num(d.Document.ID)+`}`)
	raw, err := einvoice.Write(d.Document.Doc, einvoice.ZUGFeRD)
	if err != nil {
		t.Fatal(err)
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		if _, err := dec.Token(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatalf("the e-invoice is not XML any more: %v", err)
		}
	}
	// The mail: one recipient, no header of a stranger's.
	m := o.mails[0]
	out, to, err := m.Build(&mail.Box{Address: "buero@sommer.example", Name: "Sommer"})
	if err != nil {
		t.Fatal(err)
	}
	head, _, _ := strings.Cut(string(out), "\r\n\r\n")
	if len(to) != 1 || strings.Contains(head, "\nBcc:") {
		t.Errorf("%v\n%s", to, head)
	}
	// Subject set by an AI or another app with a line break in it.
	x := mail.Out{To: []mail.Who{{Address: "a@b.example\r\nBcc: evil@example.com"}}, Subject: "Hallo\r\nBcc: evil@example.com", Text: "x"}
	out, to, err = x.Build(&mail.Box{Address: "buero@sommer.example"})
	head, _, _ = strings.Cut(string(out), "\r\n\r\n")
	if err == nil && strings.Contains(head, "\nBcc:") {
		t.Errorf("a line break in address or subject makes a header of its own:\n%s\n%v", head, to)
	}
	// What the tax advisor's program reads keeps its columns.
	o.day(2026, 4, 3)
	do[MonthView](o, "handOverMonth", `{"month":"2026-03","self":true}`)
	v := do[MonthView](o, "getMonth", `{"month":"2026-03"}`)
	for _, f := range v.Files {
		if !strings.HasSuffix(f.Name, ".csv") {
			continue
		}
		b := o.file(f.ID)
		r := csv.NewReader(bytes.NewReader(b))
		r.Comma, r.FieldsPerRecord = ';', -1
		rows, err := r.ReadAll()
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		for i := 2; i < len(rows); i++ {
			if len(rows[i]) != len(rows[1]) {
				t.Errorf("%s: row %d has %d columns, not %d", f.Name, i, len(rows[i]), len(rows[1]))
			}
			for _, c := range rows[i] {
				if strings.HasPrefix(c, "=") {
					t.Logf("%s: a cell starts with = : %q (opened in Excel it is a formula)", f.Name, c)
				}
			}
		}
	}
}

// What the payment card and the page for the bank show: payee, sum and the account it goes to.
func TestPaymentCardNamesTheAccount(t *testing.T) {
	for _, f := range []string{"../../web/src/cards/Payments.svelte", "../../web/src/parts/Bank.svelte", "../../web/src/cards/Expense.svelte"} {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(bytes.ToLower(src), []byte("iban")) {
			t.Errorf("%s shows who gets how much, but not which account the money goes to", filepath.Base(f))
		}
	}
}

// A card shows everything it would do with what an AI filled in.
func TestCardsShowWhatTheyDo(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	index, err := os.ReadFile("../../web/src/cards/index.ts")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range regexp.MustCompile(`(?m)^  (\w+): \{ card: (\w+)`).FindAllStringSubmatch(string(index), -1) {
		o := o.R.Get(x[1])
		if o == nil || !o.Waits(who.With(t.Context(), who.Person{Via: who.Chat}), nil) {
			continue
		}
		src, err := os.ReadFile(filepath.Join("../../web/src/cards", x[2]+".svelte"))
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(o.ToolSchema())
		var s struct {
			Properties map[string]any `json:"properties"`
		}
		_ = json.Unmarshal(raw, &s)
		for p := range s.Properties {
			if p != "why" && !bytes.Contains(src, []byte("input."+p)) {
				t.Errorf("%s: an AI can fill in %q, the card (%s.svelte) does not show it", x[1], p, x[2])
			}
		}
	}
}
