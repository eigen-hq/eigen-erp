package books

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// The desk says "all done" only when it is: work nobody was billed for comes first, with its step.
func TestNextBillsWork(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	next := func() *Next { return do[Today](o, "getToday", `{}`).Next }
	if n := next(); n != nil {
		t.Fatalf("%+v", n)
	}
	v := do[ProjectView](o, "saveProject", `{"change":{"name":"Umbau Empfang","customer":`+cafe+`,"rate":78}}`)
	id := num(v.Project.ID)
	do[Worked](o, "bookTime", `{"project":`+id+`,"day":"2026-02-20","minutes":840,"activity":"Montage"}`)
	n := next()
	if n == nil || n.Project != v.Project.ID || n.Until != "2026-02-28" || n.Do != "Rechnung vorbereiten" || !strings.Contains(n.Title, "1.092\u00a0€") || !strings.Contains(n.Why, "14 Stunden, zuletzt am 20. Februar.") {
		t.Fatalf("%+v", n)
	}
	// One press lays it out, ready to go with one yes.
	do[DocumentView](o, "billProject", `{"project":`+id+`,"until":"2026-02-28","offer":true}`)
	p := o.card("document")
	if !strings.Contains(p.Why, "14 Stunden") || !strings.Contains(p.Why, "Ende Februar") {
		t.Fatalf("%+v", p)
	}
	if n := next(); n != nil {
		t.Fatalf("%+v", n)
	}

	// Work of this month is not late. It says when the invoice comes, without a button.
	do[Worked](o, "bookTime", `{"project":`+id+`,"day":"2026-03-02","minutes":120,"activity":"Montage"}`)
	if n = next(); n == nil || n.Do != "" || !strings.Contains(n.Why, "156\u00a0€") || !strings.Contains(n.Why, "1. April") {
		t.Fatalf("%+v", n)
	}

	// Without a customer nobody can be billed: that is the step then.
	w := do[ProjectView](o, "saveProject", `{"change":{"name":"Messestand","billing":"hours","rate":100}}`)
	do[Worked](o, "bookTime", `{"project":`+num(w.Project.ID)+`,"day":"2026-02-10","minutes":600,"activity":"Montage"}`)
	if n = next(); n == nil || n.Project != 0 || n.Do != "Kunden eintragen" || n.Ref != ref("project", w.Project.ID) {
		t.Fatalf("%+v", n)
	}
}

// The invoice for work of the month before lies ready by itself on any day of the month, once.
func TestBillMonthLate(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	v := do[ProjectView](o, "saveProject", `{"change":{"name":"Umbau Empfang","customer":`+cafe+`,"rate":78}}`)
	id := num(v.Project.ID)
	o.day(2026, 3, 17)
	do[Worked](o, "bookTime", `{"project":`+id+`,"day":"2026-02-20","minutes":60,"activity":"Montage"}`)
	do[Worked](o, "bookTime", `{"project":`+id+`,"day":"2026-03-10","minutes":60,"activity":"Montage"}`)
	o.job(o.billMonth)
	d := do[ProjectView](o, "getProject", `{"id":`+id+`}`).Papers
	if len(d) != 1 || d[0].Net != 7800 {
		t.Fatalf("%+v", d)
	}
	if _, err := o.R.Run(o.ctx, "deleteDraft", json.RawMessage(`{"id":`+num(d[0].ID)+`}`)); err != nil {
		t.Fatal(err)
	}
	// Thrown away is thrown away: the next morning does not bring it back.
	o.day(2026, 3, 18)
	o.job(o.billMonth)
	if d = do[ProjectView](o, "getProject", `{"id":`+id+`}`).Papers; len(d) != 0 {
		t.Fatalf("%+v", d)
	}
	o.day(2026, 4, 1)
	o.job(o.billMonth)
	if d = do[ProjectView](o, "getProject", `{"id":`+id+`}`).Papers; len(d) != 1 || d[0].Net != 15600 {
		t.Fatalf("%+v", d)
	}
}

// Money will be missing: who owes them comes first, then what could be billed now, then the biggest bill.
func TestNextWhenTight(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	next := func() *Next { return do[Today](o, "getToday", `{}`).Next }
	o.statement(sales.On(2026, 3, 1), 50000, bank.Entry{Day: sales.On(2026, 3, 1), Sum: 50000, Name: "Einlage", Text: "Einlage"})
	e := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Holzhandel Krüger"},"date":"2026-02-25","due":"2026-03-12","gross":2900,"category":"goods","tax":"19","how":"transfer"}`)
	n := next()
	if n == nil || n.Ref != ref("expense", e.Expense.ID) || !strings.Contains(n.Title, "Holzhandel Krüger: 2.900\u00a0€") || !strings.Contains(n.Title, "Bis zum 12. März") {
		t.Fatalf("%+v", n)
	}
	v := do[ProjectView](o, "saveProject", `{"change":{"name":"Umbau Empfang","customer":`+cafe+`,"rate":78}}`)
	do[Worked](o, "bookTime", `{"project":`+num(v.Project.ID)+`,"day":"2026-03-02","minutes":600,"activity":"Montage"}`)
	if n = next(); n == nil || n.Project != v.Project.ID || n.Until != "2026-03-02" || !strings.Contains(n.Title, "780\u00a0€") {
		t.Fatalf("%+v", n)
	}
	i := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"from":"2026-02-27","lines":[{"title":"Tisch","qty":1,"unit":"piece","price":1000}]}`)
	do[DocumentView](o, "sendDocument", `{"id":`+num(i.Document.ID)+`}`)
	o.day(2026, 4, 2)
	if n = next(); n == nil || n.Until != "2026-03-31" { // the work of March first
		t.Fatalf("%+v", n)
	}
	do[DocumentView](o, "billProject", `{"project":`+num(v.Project.ID)+`}`)
	if n = next(); n == nil || n.Ref != ref("document", i.Document.ID) || !strings.Contains(n.Title, "schuldet euch noch 1.190\u00a0€") || !strings.Contains(n.Why, "überfällig") {
		t.Fatalf("%+v", n)
	}
}
