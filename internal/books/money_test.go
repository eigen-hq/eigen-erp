package books

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/store"
)

// Where money can go wrong: each test is a way people really take, and asks whether every cent is where
// it belongs.

// moved is one movement on the account.
func (o *office) moved(day sales.Day, sum amount.Cents, name, text string) int64 {
	o.t.Helper()
	o.statement(day, 1000000, bank.Entry{Day: day, Sum: sum, Name: name, Text: text})
	return one[int64](o, `SELECT max(id) FROM entry`)
}

// handed compares the accounts after the month was handed over with what they should say.
func (o *office) handed(month string, want map[int]amount.Cents) {
	o.t.Helper()
	do[MonthView](o, "handOverMonth", `{"month":"`+month+`","self":true}`)
	if got := o.ledger(); !maps.Equal(got, want) {
		o.t.Errorf("after %s the books say %v, want %v", month, got, want)
	}
}

func (o *office) undoLast(op string) error {
	o.t.Helper()
	act := one[int64](o, `SELECT min(id) FROM kit_act WHERE op=? AND id NOT IN (SELECT undo_of FROM kit_act WHERE undo_of IS NOT NULL)`, op)
	_, err := o.R.Run(o.ctx, "undo", json.RawMessage(`{"act":`+num(act)+`}`))
	return err
}

// soon waits for what follows a change on its own.
func (o *office) soon(what string, ok func() bool) {
	o.t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	o.t.Errorf("never happened: %s", what)
}

// theke is a quote over 10,000 the customer said yes to, and the draft of its first part, 40 per cent.
func (o *office) agreed() (quote, part int64) {
	o.t.Helper()
	q := do[DocumentView](o, "createDocument", `{"kind":"quote","customer":`+cafe+`,"title":"Neue Theke","down":40,"lines":[{"title":"Theke","qty":1,"unit":"piece","price":10000}]}`).Document
	do[DocumentView](o, "sendDocument", `{"id":`+num(q.ID)+`}`)
	return q.ID, do[DocumentView](o, "answerQuote", `{"id":`+num(q.ID)+`,"yes":true}`).Related[0].ID
}

func (o *office) send(id int64) DocumentView {
	o.t.Helper()
	return do[DocumentView](o, "sendDocument", `{"id":`+num(id)+`}`)
}

func TestAJobIsBilledOnce(t *testing.T) {
	t.Parallel()
	billed := `SELECT coalesce(sum(gross),0) FROM document WHERE kind='invoice' AND issued_at<>'' AND state<>'cancelled'`
	o := newOffice(t)
	q, part := o.agreed()
	all := do[DocumentView](o, "billQuote", `{"id":`+num(q)+`}`).Document
	do[DocumentView](o, "updateDocument", `{"id":`+num(all.ID)+`,"change":{"from":"2026-03-02"}}`)
	o.send(part)
	o.moved(sales.On(2026, 3, 5), 476000, "Café Lindgren", "2026-001")
	if w := o.send(all.ID); w.Document.Step != sales.Final || w.Totals.Due != 714000 || one[amount.Cents](o, billed) != 1190000 {
		t.Errorf("the whole was written while its part waited: step %q, due %v, billed %v", w.Document.Step, w.Totals.Due, one[amount.Cents](o, billed))
	}

	o = newOffice(t)
	q, part = o.agreed()
	all = do[DocumentView](o, "billQuote", `{"id":`+num(q)+`}`).Document
	do[DocumentView](o, "updateDocument", `{"id":`+num(all.ID)+`,"change":{"from":"2026-03-02"}}`)
	o.send(all.ID)
	o.refused("sendDocument", `{"id":`+num(part)+`}`, "gone")
	o.refused("billQuote", `{"id":`+num(q)+`,"share":20}`, "all-billed")
	if got := one[amount.Cents](o, billed); got != 1190000 {
		t.Errorf("billed %v", got)
	}

	o = newOffice(t)
	p := do[ProjectView](o, "saveProject", `{"change":{"name":"Umbau","customer":`+cafe+`,"price":10000}}`).Project
	bill := func(in string) Document {
		return do[DocumentView](o, "billProject", `{"project":`+num(p.ID)+in+`}`).Document
	}
	if a, b := bill(``), bill(``); a.ID != b.ID {
		t.Errorf("a fixed price has two drafts: %d and %d", a.ID, b.ID)
	}
	o.refused("billProject", `{"project":`+num(p.ID)+`,"share":60}`, "draft-waits")
}

// Somebody says the money is there: the tax on an advance is due, and the movement takes the word's place.
func TestAWordAndThenTheMoney(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	_, part := o.agreed()
	o.send(part)
	do[Paid](o, "recordPayment", `{"ref":"document/`+num(part)+`"}`)
	o.day(2026, 4, 2)
	o.statement(sales.On(2026, 3, 31), 0)
	o.handed("2026-03", map[int]amount.Cents{1360: 476000, 1718: -476000})
	o.moved(sales.On(2026, 4, 1), 476000, "Café Lindgren", "2026-001")
	o.day(2026, 5, 2)
	o.handed("2026-04", map[int]amount.Cents{1200: 476000, 1718: -476000})

	o = newOffice(t)
	i := o.invoice(cafe)
	do[Paid](o, "recordPayment", `{"ref":"document/`+num(i.ID)+`"}`)
	e := o.moved(sales.On(2026, 3, 9), 119000, "Café Lindgren", "Danke")
	if x := one[string](o, `SELECT state FROM entry WHERE id=?`, e); x != done || o.paper(i.ID).Document.Paid != 119000 || one[int](o, `SELECT count(*) FROM payment`) != 1 {
		t.Errorf("the money somebody saw did not find its invoice: %s", x)
	}

	// In cash is another matter: only a person knows whether that was wrong.
	o = newOffice(t)
	i = o.invoice(cafe)
	do[Paid](o, "recordPayment", `{"ref":"document/`+num(i.ID)+`","how":"cash"}`)
	x := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Baumarkt Süd"},"number":"77","date":"2026-03-02","gross":119,"category":"goods","tax":"19","how":"cash"}`)
	o.moved(sales.On(2026, 3, 4), 119000, "Café Lindgren", "2026-001")
	o.moved(sales.On(2026, 3, 4), -11900, "Baumarkt Süd", "Kartenzahlung")
	for _, c := range o.cards() {
		if c.Kind == "entry" {
			do[any](o, "acceptProposal", `{"id":`+num(c.ID)+`}`)
		}
	}
	if x = do[ExpenseView](o, "getExpense", `{"id":`+num(x.ID)+`}`); x.How != "card" || x.Paid != x.Gross {
		t.Errorf("the receipt is still %s, paid %v", x.How, x.Paid)
	}
	o.day(2026, 4, 2)
	o.statement(sales.On(2026, 3, 31), 0)
	o.handed("2026-03", map[int]amount.Cents{1200: 107100, 3400: 11900, 8400: -119000})
}

func TestMoneyGoesBackTheRightWay(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := o.invoice(cafe)
	do[Paid](o, "recordPayment", `{"ref":"document/`+num(i.ID)+`","how":"cash"}`)
	c := do[Cancelled](o, "cancelInvoice", `{"id":`+num(i.ID)+`}`)
	do[Paid](o, "recordPayment", `{"ref":"document/`+num(c.Cancellation.Document.ID)+`","how":"cash"}`)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Holz Meyer"},"number":"G-7","date":"2026-03-02","gross":119,"credit":true,"category":"goods","tax":"19","how":"cash"}`)
	o.day(2026, 4, 2)
	o.handed("2026-03", map[int]amount.Cents{1000: 11900, 3400: -11900})

	// What was let off for paying soon never came, so it does not go back, and its tax neither.
	o = newOffice(t)
	i = do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"from":"2026-03-02","early":{"rate":2,"days":14},"lines":[{"title":"Tisch","qty":1,"unit":"piece","price":1000}]}`).Document
	o.send(i.ID)
	o.moved(sales.On(2026, 3, 5), 116620, "Café Lindgren", "2026-001 Skonto")
	if c = do[Cancelled](o, "cancelInvoice", `{"id":`+num(i.ID)+`}`); c.Refund != 116620 {
		t.Errorf("%v goes back, 1166.20 came", c.Refund)
	}
	o.moved(sales.On(2026, 3, 9), -116620, "Café Lindgren", c.Cancellation.Document.Number)
	if d := o.paper(c.Cancellation.Document.ID).Document; d.State != paid {
		t.Errorf("the cancellation is %s with %v of %v", d.State, d.Paid, d.Gross)
	}
	o.day(2026, 4, 2)
	o.statement(sales.On(2026, 3, 31), 0)
	o.handed("2026-03", map[int]amount.Cents{})
}

func TestUndoKeepsTheSumsRight(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := o.invoice(cafe)
	o.moved(sales.On(2026, 3, 5), 50000, "Café Lindgren", "2026-001 Teil")
	o.moved(sales.On(2026, 3, 6), 69000, "Café Lindgren", "2026-001 Rest")
	if err := o.undoLast("matchPayment"); err != nil {
		t.Fatal(err)
	}
	o.soon("only the second payment counts, and the invoice is open again", func() bool {
		d := o.paper(i.ID).Document
		return d.Paid == 69000 && d.State == open
	})

	// What the tax advisor has, nobody takes back alone.
	e := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Holz Meyer"},"number":"7","date":"2026-03-02","gross":119,"category":"goods","tax":"19","how":"transfer"}`)
	do[ExpenseView](o, "updateExpense", `{"id":`+num(e.ID)+`,"change":{"gross":238}}`)
	o.day(2026, 4, 2)
	o.statement(sales.On(2026, 3, 31), 0)
	do[MonthView](o, "handOverMonth", `{"month":"2026-03","self":true}`)
	for _, op := range []string{"matchPayment", "updateExpense"} {
		if err := o.undoLast(op); err == nil || !strings.Contains(err.Error(), "Newer things") {
			t.Errorf("%s was taken back after the month went out: %v", op, err)
		}
	}
}

func TestABillFromAbroadInTwoTransfers(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	p := do[ProjectView](o, "saveProject", `{"change":{"name":"Umbau","customer":`+cafe+`,"rate":100}}`).Project
	x := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Oakwood Ltd"},"number":"77","date":"2026-03-02","gross":1000,"currency":"USD","category":"goods","tax":"none","how":"transfer","project":`+num(p.ID)+`}`)
	costs := func() []Cost { return do[ProjectView](o, "getProject", `{"id":`+num(p.ID)+`}`).Costs }
	if l := costs(); len(l) != 0 {
		t.Errorf("an estimate is billed on: %+v", l)
	}
	for _, sum := range []amount.Cents{-46000, -47000} {
		do[Entry](o, "assignEntry", `{"entry":`+num(o.moved(sales.On(2026, 3, 4), sum, "Devisen", "Auslandsüberweisung "+sum.Decimal()))+`,"papers":[{"ref":"expense/`+num(x.ID)+`"}]}`)
	}
	if x = do[ExpenseView](o, "getExpense", `{"id":`+num(x.ID)+`}`); x.Gross != 93000 || x.Paid != 93000 {
		t.Errorf("it cost %v and %v is paid, 930.00 left the account", x.Gross, x.Paid)
	}
	if l := costs(); len(l) != 1 || l[0].Sum != 93000 {
		t.Errorf("costs to bill on: %+v", l)
	}
}

// What an older version left behind, and the update that puts it right.
func TestAfterTheUpdateFromBefore(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	i := o.invoice(cafe)
	x := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Oakwood Ltd"},"number":"77","date":"2026-03-02","gross":100,"category":"software","tax":"reverse","how":"transfer"}`)
	if err := o.DB.Do(o.ctx, func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE document SET state='lost' WHERE id=?`, i.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE expense SET doc=json_remove(json_set(doc,'$.currency','USD'),'$.foreign') WHERE id=?`, x.ID); err != nil {
			return err
		}
		raw, err := os.ReadFile("migrations/013_before.sql")
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, string(raw[:strings.Index(string(raw), "-- What the tax advisor has")]))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if v := o.paper(i.ID); v.Given != 119000 {
		t.Errorf("given up: %v", v.Given)
	}
	for _, p := range o.payablesNow() {
		if p.Printed == "" {
			t.Errorf("a bill in dollars is offered as euros: %+v", p)
		}
	}
	o.job(func(ctx context.Context) error { return o.worthOf(ctx, documentID{x.ID}) })
	if x = do[ExpenseView](o, "getExpense", `{"id":`+num(x.ID)+`}`); x.Doc.Foreign == nil || x.Doc.Foreign.Gross != 10000 || x.Gross == 10000 {
		t.Errorf("100 dollars are %v euros: %+v", x.Gross, x.Doc.Foreign)
	}
}

func TestAYearWithoutWhatNeverCame(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.invoice(cafe)
	i := o.invoice(cafe)
	do[DocumentView](o, "writeOff", `{"id":`+num(i.ID)+`}`)
	y := do[Year](o, "getYear", `{"year":2026}`)
	if y.In != 100000 || len(y.Customers) != 1 || y.Customers[0].Sum != 100000 || y.Customers[0].Share != 100 {
		t.Errorf("earned %v, best customer %+v", y.In, y.Customers)
	}
	for _, n := range y.Notes {
		if n.Kind == "lost" {
			t.Errorf("it says %q", n.Says)
		}
	}
	// Given up in the next year, it counts there, and the year before says so.
	i = o.invoice(cafe)
	o.day(2027, 2, 1)
	do[DocumentView](o, "writeOff", `{"id":`+num(i.ID)+`}`)
	if y = do[Year](o, "getYear", `{"year":2026}`); y.In != 200000 || !strings.Contains(y.Notes[0].Says+y.Notes[len(y.Notes)-1].Says, "erst danach aufgegeben") {
		t.Errorf("earned %v, notes %+v", y.In, y.Notes)
	}
}

// A part was paid with the wrong tax, and the month went out. The right one moves the advance.
func TestAnAdvanceWithAnotherTax(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	p := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"step":"part","lines":[{"title":"Abschlag","qty":1,"unit":"flat","price":1000,"vat":"19"}]}`).Document
	p = o.send(p.ID).Document
	o.moved(sales.On(2026, 3, 5), 119000, "Café Lindgren", p.Number)
	o.day(2026, 4, 2)
	o.statement(sales.On(2026, 3, 31), 0)
	o.handed("2026-03", map[int]amount.Cents{1200: 119000, 1718: -119000})
	c := do[Cancelled](o, "cancelInvoice", `{"id":`+num(p.ID)+`,"again":true}`)
	do[DocumentView](o, "updateDocument", `{"id":`+num(c.Draft)+`,"change":{"lines":[{"title":"Abschlag","qty":1,"unit":"flat","price":1112.15,"vat":"7"}]}}`)
	o.send(c.Draft)
	o.day(2026, 5, 2)
	o.statement(sales.On(2026, 4, 30), 0)
	o.handed("2026-04", map[int]amount.Cents{1200: 119000, 1711: -119000})
}
