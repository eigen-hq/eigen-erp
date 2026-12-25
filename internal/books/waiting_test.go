package books

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

type waitingTask struct {
	UID         string `json:"uid"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Priority    int    `json:"priority"`
	Due         string `json:"due"`
	Links       map[string]struct{ Href string }
	Actions     []struct {
		Title     string         `json:"title"`
		Tool      string         `json:"tool"`
		Arguments map[string]any `json:"arguments"`
	} `json:"cell.internal:actions"`
}

func (o *office) waiting() map[string]waitingTask {
	o.t.Helper()
	out := map[string]waitingTask{}
	for _, x := range do[struct{ Tasks []waitingTask }](o, "listWaiting", `{}`).Tasks {
		key := x.UID
		if strings.HasPrefix(key, "proposal/") {
			key = one[string](o, `SELECT kind FROM proposal WHERE 'proposal/'||coalesce(nullif(first,0),id)=? ORDER BY id DESC LIMIT 1`, x.UID)
		}
		out[key] = x
	}
	return out
}

// What waits for a person is told away from the app as well: once for one matter, in words that are
// enough, and with buttons only where nobody has to look at anything first.
func TestWaitingAwayFromTheApp(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	bill := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Holz Brandt"},"date":"2026-02-20","due":"2026-03-04","gross":100,"category":"goods","how":"transfer","iban":"`+third+`"}`)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Glas Kern"},"date":"2026-02-20","due":"2026-03-05","gross":80,"category":"goods","how":"transfer"}`)
	inv := o.invoice(cafe)
	o.statement(sales.On(2026, 2, 27), 500000,
		bank.Entry{Day: sales.On(2026, 2, 25), Sum: -4990, Name: "Adobe"},
		bank.Entry{Day: sales.On(2026, 2, 26), Sum: -7000, Name: "Tankhof"},
		bank.Entry{Day: sales.On(2026, 2, 26), Sum: 33300, Name: "Unbekannt GmbH"},
		bank.Entry{Day: sales.On(2026, 2, 27), Sum: inv.Gross, Name: "Ein anderer Name"})
	b := do[Batch](o, "preparePayments", `{"refs":["`+ref("expense", bill.ID)+`"]}`)

	l := o.waiting()
	if x := l["account/papers"]; x.Title != "Zu 2 Zahlungen fehlt der Beleg" || !strings.Contains(x.Description, "Adobe, Tankhof") && !strings.Contains(x.Description, "Tankhof, Adobe") || len(x.Actions) != 0 {
		t.Errorf("%+v", x)
	}
	if x := l["account/unclear"]; noNBSP(x.Title) != "Wofür sind die 333,00 € von Unbekannt GmbH?" {
		t.Errorf("what a card asks about is not asked twice: %+v", x)
	}
	if x := l["account/statement"]; !strings.Contains(x.Title, "28. Februar 2026") {
		t.Errorf("%+v", x)
	}
	if x := l["expense/2"]; !strings.HasPrefix(x.Title, "Glas Kern bezahlen") || x.Due != "2026-03-05T00:00:00" || x.Priority == 1 {
		t.Errorf("nobody asks for the account: %+v", x)
	}
	if _, now := l["transfers"]; now {
		t.Error("they have just prepared it")
	}
	if x := l["entry"]; len(x.Actions) != 2 || x.Actions[0].Tool != "acceptProposal" || x.Actions[1].Tool != "declineProposal" {
		t.Errorf("%+v", x)
	}
	if v := do[Today](o, "getToday", `{}`); len(v.Todo) != 4 {
		t.Errorf("the first page says something else: %+v", v.Todo)
	}

	// The next day the transfer still lies there, and the button is the call that settles it.
	o.day(2026, 3, 4)
	x := o.waiting()["transfers"]
	if !strings.Contains(x.Title, "Holz Brandt") || x.Priority != 1 || len(x.Actions) != 1 || x.Actions[0].Tool != "sentPayments" || !strings.HasSuffix(x.Links["open"].Href, "/to/transfers") {
		t.Fatalf("%+v", x)
	}
	do[atBank](o, x.Actions[0].Tool, `{"batch":`+num(b.Batch)+`}`)
	if x, still := o.waiting()["transfers"]; still {
		t.Errorf("%+v", x)
	}
	do[struct{ Proposal map[string]any }](o, "acceptProposal", `{"id":`+num(o.card("entry").ID)+`}`)
	if d := o.paper(inv.ID); d.State != "paid" {
		t.Errorf("%s", d.State)
	}

	// What goes to a customer is read first.
	draft := do[DocumentView](o, "createDocument", bill1)
	if _, err := o.ai("sendDocument", `{"id":`+num(draft.ID)+`}`); err != nil {
		t.Fatal(err)
	}
	if x := o.waiting()["sendDocument"]; x.Title == "" || len(x.Actions) != 0 {
		t.Errorf("%+v", x)
	}
}

const bill1 = `{"kind":"invoice","customer":{"name":"Hof Lindgren","email":"hof@lindgren.example","street":"Am Feld 2","zip":"50667","city":"Köln","country":"DE"},"from":"2026-03-02","lines":[{"title":"Regal","qty":1,"unit":"piece","price":100}]}`

// A transfer that was prepared or sent and never left the account is neither forgotten nor paid twice in silence.
func TestTransferThatNeverLeft(t *testing.T) {
	t.Parallel()
	for _, sent := range []bool{false, true} {
		o := newOffice(t)
		o.statement(sales.On(2026, 3, 1), 500000)
		e := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Holz Brandt"},"date":"2026-02-20","due":"2026-03-04","gross":100,"category":"goods","how":"transfer","iban":"`+third+`"}`)
		b := do[Batch](o, "preparePayments", `{"refs":["`+ref("expense", e.ID)+`"]}`)
		if sent {
			do[atBank](o, "sentPayments", `{"batch":`+num(b.Batch)+`}`)
		}
		// Without a newer statement nobody can know, however long it takes.
		o.day(2026, 3, 20)
		if p := o.toPay(e.ID); p.Ready == "" || p.Sent != sent || p.Missed != "" {
			t.Fatalf("sent %v: %+v", sent, p)
		}
		if n := len(o.batches()); n != map[bool]int{false: 1, true: 0}[sent] {
			t.Errorf("sent %v: %d lie there", sent, n)
		}
		o.statement(sales.On(2026, 3, 18), 500000)
		if p := o.toPay(e.ID); p.Ready != "" || p.Sent || p.Missed != "2026-03-02" {
			t.Fatalf("sent %v: %+v", sent, p)
		}
		o.job(o.payDue)
		if c := o.card("payments"); !strings.Contains(c.Why, "Schau vorher bei deiner Bank nach") || !strings.Contains(c.Why, "Holz Brandt") {
			t.Errorf("sent %v: %s", sent, c.Why)
		}
		b = do[Batch](o, "preparePayments", `{"refs":["`+ref("expense", e.ID)+`"]}`)
		if p := o.toPay(e.ID); p.Ready != "2026-03-20" || p.Sent || len(b.Transfers) != 1 {
			t.Errorf("sent %v: %+v", sent, p)
		}
	}
}

// Where nobody hands in statements, the person's word is all there is: what they sent is paid, with the
// discount it took, and a first statement later finds it.
func TestSentWithoutStatements(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	e := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Holz Brandt"},"number":"HB-9","date":"2026-02-28","due":"2026-03-14","gross":100,"early":{"days":7,"rate":2},"category":"goods","how":"transfer","iban":"`+third+`"}`)
	b := do[Batch](o, "preparePayments", `{"refs":["`+ref("expense", e.ID)+`"]}`)
	if b.Transfers[0].Sum != 9800 {
		t.Fatalf("%+v", b.Transfers)
	}
	if r := do[atBank](o, "sentPayments", `{"batch":`+num(b.Batch)+`}`); !r.Paid {
		t.Error("nobody is told that it counts as paid")
	}
	if v := do[ExpenseView](o, "getExpense", `{"id":`+num(e.ID)+`}`); v.Paid != v.Gross {
		t.Errorf("%s of %s", v.Paid.Decimal(), v.Gross.Decimal())
	}
	if s := one[amount.Cents](o, `SELECT sum FROM payment`); s != 9800 {
		t.Error(s.Decimal())
	}
	o.statement(sales.On(2026, 3, 4), 90000, bank.Entry{Day: sales.On(2026, 3, 3), Sum: -9800, Name: "Holz Brandt", IBAN: third, Text: "HB-9"})
	if n := one[int](o, `SELECT count(*) FROM payment WHERE entry IS NOT NULL`); n != 1 || one[int](o, `SELECT count(*) FROM payment`) != 1 {
		t.Errorf("the statement did not find it, or paid it twice")
	}
}

// A yes for later is kept by the rules that look every day, and holds only for what was seen.
func TestYesForLater(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.Desk.Person = func(context.Context, string) (who.Person, error) { return who.From(o.ctx), nil }
	later := func(kind string) int64 {
		t.Helper()
		c := o.card(kind)
		do[map[string]any](o, "acceptProposal", `{"id":`+num(c.ID)+`,"at":"`+store.Time(time.Now().Add(time.Hour))+`"}`)
		return c.ID
	}
	wake := func(id int64) desk.Proposal {
		t.Helper()
		if err := o.DB.Update(o.ctx, "proposal", id, store.Set{"until": store.Time(time.Now().Add(-time.Second))}); err != nil {
			t.Fatal(err)
		}
		if err := o.Desk.Wake(who.With(t.Context(), who.App(who.Rule, "de"))); err != nil {
			t.Fatal(err)
		}
		return do[desk.Proposal](o, "getProposal", `{"id":`+num(id)+`}`)
	}

	o.invoice(cafe)
	o.statement(sales.On(2026, 4, 1), 100000)
	o.day(2026, 4, 2)
	o.job(o.chase)
	mails := len(o.mails)
	id := later("reminder")
	o.day(2026, 4, 3)
	o.job(o.chase)
	if p := do[desk.Proposal](o, "getProposal", `{"id":`+num(id)+`}`); p.State != "timed" {
		t.Fatalf("the rule took back what was agreed: %s", p.State)
	}
	if p := wake(id); p.State != "done" || len(o.mails) != mails+1 {
		t.Fatalf("%s %s, %d mails", p.State, p.Result, len(o.mails)-mails)
	}

	draft := do[DocumentView](o, "createDocument", bill1)
	for i, change := range []string{
		`"updateDocument" {"id":` + num(draft.ID) + `,"change":{"lines":[{"title":"Regal","qty":1,"unit":"piece","price":900}]}}`,
		`"savePartner" {"id":` + num(draft.Partner) + `,"change":{"party":{"email":"jemand@anders.example"}}}`,
		`"updateCompany" {"change":{"seller":{"iban":"DE75512108001245126199"}}}`,
	} {
		if _, err := o.ai("sendDocument", `{"id":`+num(draft.ID)+`}`); err != nil {
			t.Fatal(err)
		}
		mails = len(o.mails)
		id = later("sendDocument")
		name, in, _ := strings.Cut(change, " ")
		do[map[string]any](o, strings.Trim(name, `"`), in)
		p := wake(id)
		if p.State != "failed" || !strings.Contains(p.Result, "Nach deinem Ja hat sich daran etwas geändert") || len(o.mails) != mails {
			t.Fatalf("change %d went out unseen: %s %s", i, p.State, p.Result)
		}
	}
	do[map[string]any](o, "acceptProposal", `{"id":`+num(id)+`}`)
	if d := o.paper(draft.ID); d.State != "open" || len(o.mails) != mails+1 {
		t.Errorf("%s, %d mails", d.State, len(o.mails)-mails)
	}
}

// Who does not hand in a statement now says so for this month, not for good.
func TestNoStatementNow(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.invoice(cafe)
	o.statement(sales.On(2026, 3, 2), 1000000)
	asks := func() (n int) {
		o.job(o.chase)
		for _, c := range o.cards() {
			if c.Kind == "statement" {
				n++
			}
		}
		return n
	}
	o.day(2026, 4, 1)
	if asks() != 1 || asks() != 1 {
		t.Fatal("asks once")
	}
	do[any](o, "declineProposal", `{"id":`+num(o.card("statement").ID)+`}`)
	if _, _, err := o.DB.Exec(o.ctx, `UPDATE proposal SET at='2026-04-01T09:00:00Z' WHERE kind='statement'`); err != nil {
		t.Fatal(err)
	}
	o.day(2026, 4, 20)
	if _, still := o.waiting()["account/statement"]; still || asks() != 0 {
		t.Error("a no holds this month")
	}
	o.day(2026, 5, 4)
	if _, again := o.waiting()["account/statement"]; !again {
		t.Error("nobody asks for April's statement")
	}
	if asks() != 1 {
		t.Error("nobody would ever be reminded again")
	}
}
