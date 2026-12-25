package books

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

func has(e ExpenseView, code string) bool { return e.asks(code) }

func TestTrip(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	const munich = `"name":"Jonas Becker","where":"München","purpose":"Aufmaß bei Weber","from":"2026-02-23","until":"2026-02-25","km":64.5`
	if v := do[TripView](o, "previewTrip", `{`+munich+`}`); v.Total != 1935+5600 || len(v.Lines) != 4 {
		t.Fatalf("%+v", v)
	}
	e := do[ExpenseView](o, "createTrip", `{`+munich+`,"meals":[{"day":"2026-02-24","breakfast":true}]}`)
	if e.State != fine || e.Gross != 1935+5040 || e.Payer != "Jonas Becker" || len(e.Pages) != 1 || e.Doc.Splits[0].Owner {
		t.Fatalf("%+v", e.Expense)
	}
	_, pdf, err := o.Files.Read(o.ctx, e.File)
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatalf("no slip: %v", err)
	}
	id := num(e.ID)
	// The sum follows from the trip: only the trip can change, and the slip with it.
	o.refused("updateExpense", `{"id":`+id+`,"change":{"gross":100}}`, "is-trip")
	do[ExpenseView](o, "updateExpense", `{"id":`+id+`,"change":{"note":"mit Anhänger"}}`)
	c := do[ExpenseView](o, "updateTrip", `{"id":`+id+`,"change":{"vehicle":"motorcycle","meals":[]}}`)
	if c.Gross != 1290+5600 || c.Note != "mit Anhänger" || c.File == e.File || c.Payer != "Jonas Becker" {
		t.Fatalf("%+v", c.Expense)
	}
	// It comes back like any other money someone laid out.
	do[PartnerView](o, "savePartner", `{"id":`+num(c.Person)+`,"change":{"ibans":["DE75512108001245126199"]}}`)
	b := do[Batch](o, "preparePayments", `{"refs":["expense/`+id+`"]}`)
	if b.Transfers[0].Sum != 6890 || b.Transfers[0].Name != "Jonas Becker" || b.Transfers[0].Text != "Reise "+id {
		t.Fatalf("%+v", b.Transfers)
	}
	// The same trip a second time waits for a look, and its days bring nothing twice.
	if x := do[ExpenseView](o, "createTrip", `{`+munich+`}`); x.State != look || !has(x, expense.SameTrip) || x.Gross != 1935 {
		t.Fatalf("%+v", x.Expense)
	}
	o.refused("createTrip", `{"where":"Bonn","purpose":"Aufmaß","from":"2026-02-27"}`, "input")
	// Nobody knows the sum of another country here, so it says so instead of taking ours.
	x := do[ExpenseView](o, "createTrip", `{"where":"Wien","purpose":"Messe","from":"2026-02-26","until":"2026-02-27","country":"at"}`)
	if x.State != look || !has(x, expense.NoAllowance) || x.Gross != 0 || x.Payer != "Mia Sommer" {
		t.Fatalf("%+v", x.Expense)
	}
	if x = do[ExpenseView](o, "updateTrip", `{"id":`+num(x.ID)+`,"change":{"whole":50,"part":33}}`); x.State != fine || x.Gross != 6600 {
		t.Fatalf("%+v", x.Expense)
	}
	// Whoever owns a company that is no corporation has accounts of their own.
	do[CompanyView](o, "updateCompany", `{"change":{"seller":{"name":"Tischlerei Sommer","contact":"Eva Sommer"}}}`)
	if x = do[ExpenseView](o, "createTrip", `{"name":"Eva Sommer","where":"Bonn","purpose":"Aufmaß","from":"2026-02-27","leave":"7:00","back":"18:00","km":60}`); !x.Doc.Splits[0].Owner || x.Gross != 1800+1400 {
		t.Fatalf("%+v", x.Expense)
	}
}

func TestOtherCurrency(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	bill := func(id int64) ExpenseView { return do[ExpenseView](o, "getExpense", `{"id":`+num(id)+`}`) }
	// By card: an estimate that says so, until the account tells what it cost.
	e := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Linear Orbit, Inc.","country":"US"},"number":"INV-77","date":"2026-02-24","gross":20,"currency":"usd","rate":0.9,"category":"software","tax":"reverse","how":"card"}`)
	if f := e.Doc.Foreign; e.State != fine || len(e.Findings) != 0 || e.Gross != 1800 || f.Gross != 2000 || f.By != expense.Quoted || !e.guessed() {
		t.Fatalf("%+v %+v", e.Expense, f)
	}
	o.statement(sales.On(2026, 2, 27), 500000, bank.Entry{Day: sales.On(2026, 2, 26), Sum: -1869, Name: "LINEAR ORBIT INC", Text: "Kartenzahlung"}, bank.Entry{Day: sales.On(2026, 2, 26), Sum: -1799, Name: "Kiosk", Text: "Kartenzahlung"})
	e = bill(e.ID)
	if e.Gross != 1869 || e.Paid != 1869 || e.guessed() || e.Doc.Splits[0].Net != 1869 || e.Doc.Splits[0].Tax != expense.Reverse || e.Doc.Foreign.Gross != 2000 {
		t.Fatalf("%+v %+v", e.Expense, e.Doc.Foreign)
	}
	// Taken off again it is an estimate again, and a person can put it back.
	do[Entry](o, "releaseEntry", `{"entry":`+num(e.Payments[0].Entry)+`}`)
	if x := bill(e.ID); x.Gross != 1800 || x.Paid != 0 || !x.guessed() {
		t.Fatalf("%+v", x.Expense)
	}
	do[Entry](o, "assignEntry", `{"entry":`+num(e.Payments[0].Entry)+`,"papers":[{"ref":"expense/`+num(e.ID)+`"}]}`)
	if x := bill(e.ID); x.Gross != 1869 || x.Paid != 1869 {
		t.Fatalf("%+v", x.Expense)
	}
	// The next one is estimated at what the last one cost. It cannot be paid with a transfer in euros.
	n := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Figma, Inc."},"date":"2026-02-28","gross":45,"currency":"USD","category":"software","tax":"reverse","how":"transfer"}`)
	if n.Gross != 4205 || n.Doc.Foreign.By != expense.Last || n.Pay == nil || n.Pay.Printed == "" {
		t.Fatalf("%+v %+v", n.Expense, n.Doc.Foreign)
	}
	o.refused("preparePayments", `{"refs":["expense/`+num(n.ID)+`"]}`, "other-currency")
	o.refused("recordPayment", `{"ref":"expense/`+num(n.ID)+`"}`, "needs-euros")
	do[Paid](o, "recordPayment", `{"ref":"expense/`+num(n.ID)+`","sum":43.10}`)
	if n = bill(n.ID); n.Gross != 4310 || n.Paid != 4310 {
		t.Fatalf("%+v", n.Expense)
	}
	// Laid out by someone there is no account to look at: a person says whether the estimate is right.
	p := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Taxi Zürich"},"date":"2026-02-28","gross":40,"currency":"CHF","category":"travel","tax":"none","person":1}`)
	if p.State != look || !has(p, expense.OtherCurrency) || p.Gross != 4289 {
		t.Fatalf("%+v", p.Expense)
	}
	if p = do[ExpenseView](o, "acceptExpense", `{"id":`+num(p.ID)+`}`); p.State != fine || p.Gross != 4289 || p.Doc.Foreign.By != expense.Said {
		t.Fatalf("%+v %+v", p.Expense, p.Doc.Foreign)
	}
}

// TestLaidOutToTheAdvisor follows a trip, a business meal and a bill in dollars to the tax advisor.
func TestLaidOutToTheAdvisor(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	do[ExpenseView](o, "createTrip", `{"name":"Jonas Becker","where":"Bonn","purpose":"Aufmaß bei Weber","from":"2026-03-02","leave":"07:00","back":"18:00","km":64}`)
	m := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Trattoria"},"number":"88","date":"2026-03-04","gross":119,"category":"entertainment","tax":"19","how":"cash"}`)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Gasthof"},"date":"2026-03-05","gross":11.90,"category":"meals","tax":"19","how":"cash"}`)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Linear Orbit, Inc."},"number":"INV-77","date":"2026-03-10","gross":20,"currency":"USD","category":"software","tax":"reverse","how":"card"}`)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Figma, Inc."},"date":"2026-03-10","gross":45,"currency":"USD","category":"software","tax":"reverse","how":"card"}`)
	o.statement(sales.On(2026, 3, 31), 500000, bank.Entry{Day: sales.On(2026, 3, 11), Sum: -1869, Name: "LINEAR ORBIT INC", Text: "Kartenzahlung"})
	o.day(2026, 4, 12)
	v := do[MonthView](o, "getMonth", `{"month":"2026-03"}`)
	if len(v.Gaps) != 2 || v.Gaps[0].Kind != "meal" || v.Gaps[1].Kind != "abroad" {
		t.Fatalf("%+v", v.Gaps)
	}
	e := do[ExpenseView](o, "updateExpense", `{"id":`+num(m.ID)+`,"change":{"occasion":"Neue Theke","guests":"Anna Lindgren, Mia Sommer"}}`)
	if has(e, expense.NoOccasion) || e.Doc.Meal.By != "Mia Sommer" || e.Doc.Meal.On.String() != "2026-04-12" {
		t.Fatalf("%+v", e.Expense)
	}
	v = do[MonthView](o, "handOverMonth", `{"month":"2026-03","self":true}`)
	var csv, papers string
	for _, x := range v.Files {
		_, raw, err := o.Files.Read(o.ctx, x.ID)
		if err != nil {
			t.Fatal(err)
		}
		if z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw))); err == nil {
			for _, f := range z.File {
				papers += f.Name + "\n"
			}
		} else if csv == "" {
			for _, c := range raw { // DATEV reads the old encoding
				csv += string(rune(c))
			}
		}
	}
	for _, want := range []string{
		`19,20;"S";"EUR";;;;4668;70001;;`, `14,00;"S";"EUR";;;;4664;70001;;`, "Jonas Becker, Reise nach Bonn, Aufmaß bei Weber",
		`83,30;"S";"EUR";;;;4650;`, `35,70;"S";"EUR";;;;4654;`, "Trattoria, Neue Theke, Anna Lindgren, Mia Sommer",
		`18,69;"S";"EUR";;;;4806;`, "Linear Orbit, Inc., 20,00 $ zum Kurs 1,07009", `18,69;"H";"EUR";;;;1200;`,
	} {
		if !strings.Contains(csv, want) {
			t.Errorf("no %s in\n%s", want, csv[strings.Index(csv, "\n19,20"):])
		}
	}
	if strings.Contains(csv, "Figma") {
		t.Error("a bill went out with an estimate")
	}
	if n := strings.Count(papers, ".pdf"); n != 2 {
		t.Errorf("the slips of the trip and of the meal belong with it: %d in\n%s", n, papers)
	}
}
