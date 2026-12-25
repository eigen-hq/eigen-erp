package books

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/store"
)

// ledger adds up what the tax advisor got so far: each account with what is left on it.
func (o *office) ledger() map[int]amount.Cents {
	o.t.Helper()
	out := map[int]amount.Cents{}
	ids, err := store.All[int64](o.ctx, o.DB, `SELECT id FROM kit_file WHERE name LIKE 'EXTF_Buchungen%'`)
	if err != nil {
		o.t.Fatal(err)
	}
	for _, id := range ids {
		for _, line := range strings.Split(string(o.file(id)), "\r\n")[2:] {
			f := strings.Split(line, ";")
			if len(f) < 8 {
				continue
			}
			sum, err := amount.Parse(f[0])
			if err != nil {
				o.t.Fatal(line, err)
			}
			if f[1] == `"H"` {
				sum = -sum
			}
			a, _ := strconv.Atoi(f[6])
			c, _ := strconv.Atoi(f[7])
			out[a] += sum
			out[c] -= sum
		}
	}
	for a, sum := range out {
		if sum == 0 {
			delete(out, a)
		}
	}
	return out
}

func (o *office) paper(id int64) DocumentView {
	o.t.Helper()
	return do[DocumentView](o, "getDocument", `{"id":`+num(id)+`}`)
}

func (o *office) monthOf(m string) MonthView {
	o.t.Helper()
	return do[MonthView](o, "getMonth", `{"month":"`+m+`"}`)
}

// A job of 9000 euros at two rates: a part with the order, one on the way that nobody pays, the rest at the end.
func TestPartsAndFinal(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	q := do[DocumentView](o, "createDocument", `{"kind":"quote","customer":`+cafe+`,"title":"Neue Theke","down":40,"lines":[{"title":"Theke","qty":1,"unit":"piece","price":8000},{"title":"Bildband","qty":10,"unit":"piece","price":100,"vat":"7"}]}`).Document
	do[DocumentView](o, "sendDocument", `{"id":`+num(q.ID)+`}`)
	v := do[DocumentView](o, "answerQuote", `{"id":`+num(q.ID)+`,"yes":true}`)
	if len(v.Related) != 1 || v.Related[0].Step != sales.Part || v.Related[0].Gross != 423600 || v.Job == nil || v.Job.Whole != 1059000 || v.Job.Drafts != 423600 {
		t.Fatalf("%+v %+v", v.Related, v.Job)
	}
	first := v.Related[0].ID
	d := do[DocumentView](o, "sendDocument", `{"id":`+num(first)+`}`).Document
	if d.Number != "2026-001" || d.State != open || !strings.Contains(o.mails[1].Subject, "Abschlagsrechnung 2026-001") || !strings.Contains(o.mails[1].Text, "zieht diesen Abschlag wieder ab") {
		t.Fatalf("%+v %s", d, o.mails[1].Text)
	}
	// Nothing is owed to the tax office before the money comes.
	if m := o.monthOf("2026-03"); m.In != 360000 || m.Tax != 0 {
		t.Fatalf("%+v", m.Month)
	}
	pay := func(day sales.Day, sum amount.Cents, text string) {
		t.Helper()
		o.statement(day, 1000000, bank.Entry{Day: day, Sum: sum, Name: "Café Lindgren", IBAN: "DE75512108001245126199", Text: text})
	}
	pay(sales.On(2026, 3, 10), 200001, "2026-001")
	pay(sales.On(2026, 3, 12), 223599, "2026-001 Rest")
	if d = o.paper(first).Document; d.State != paid {
		t.Fatalf("%+v", d)
	}
	if m := o.monthOf("2026-03"); m.Tax != 63600 {
		t.Fatalf("%+v", m.Month)
	}
	o.refused("billQuote", `{"id":`+num(q.ID)+`,"share":70}`, "too-much-asked")
	two := do[DocumentView](o, "billQuote", `{"id":`+num(q.ID)+`,"sum":900}`).Document
	if two.Net != 90000 || two.Doc.Lines[0].Title != "Abschlag: Neue Theke" || !strings.Contains(two.Doc.Lines[0].Text, "A-2026-001") {
		t.Fatalf("%+v", two)
	}
	do[DocumentView](o, "sendDocument", `{"id":`+num(two.ID)+`}`)

	o.day(2026, 4, 20)
	do[MonthView](o, "handOverMonth", `{"month":"2026-03","self":true}`)
	if l := o.ledger(); l[1200] != 423600 || l[1718] != -380800 || l[1711] != -42800 || len(l) != 3 {
		t.Fatalf("%+v", l)
	}
	f := do[DocumentView](o, "billQuote", `{"id":`+num(q.ID)+`}`)
	if again := do[DocumentView](o, "copyDocument", `{"id":`+num(q.ID)+`,"kind":"invoice"}`); again.Document.ID != f.Document.ID {
		t.Fatal("a second draft for the same quote")
	}
	if f.Document.Step != sales.Final || f.Totals.Gross != 1059000 || f.Totals.Before != 423600 || f.Totals.Due != 635400 || f.Document.Gross != 635400 || len(f.Document.Doc.Before) != 2 || !f.Document.Doc.Before[1].Open {
		t.Fatalf("%+v %+v", f.Document, f.Totals)
	}
	if j := f.Job; j == nil || j.Whole != 1059000 || j.Billed != 423600 || j.Paid != 423600 || j.Drafts != 635400 || j.Final {
		t.Fatalf("the draft asks for the unpaid part too: %+v", f.Job)
	}
	do[DocumentView](o, "updateDocument", `{"id":`+num(f.Document.ID)+`,"change":{"from":"2026-03-02","to":"2026-04-17"}}`)
	f = do[DocumentView](o, "sendDocument", `{"id":`+num(f.Document.ID)+`}`)
	if m := o.mails[len(o.mails)-1]; f.Document.Number != "2026-003" || !strings.Contains(m.Text, "Es bleiben 6.354,00\u00a0€") {
		t.Fatalf("%+v %s", f.Document, m.Text)
	}
	// The part nobody paid is no longer owed by itself, and all papers together are the whole job.
	if x := o.paper(two.ID).Document; x.State != merged || x.Merged != f.Document.ID || x.Gross != 0 {
		t.Fatalf("%+v", x)
	}
	if x := o.paper(first).Document; x.State != paid || x.Merged != f.Document.ID || x.Net != 360000 {
		t.Fatalf("%+v", x)
	}
	if n := one[amount.Cents](o, `SELECT sum(net) FROM document WHERE kind='invoice'`); n != 900000 {
		t.Fatal(n)
	}
	if v := do[Today](o, "getToday", `{}`); v.Owed.Sum != 635400 || v.Owed.Count != 1 {
		t.Fatalf("%+v", v.Owed)
	}
	if m := o.monthOf("2026-04"); m.Tax != 159000-63600 {
		t.Fatalf("%+v", m.Month)
	}
	if err := o.DB.Update(o.ctx, "document", f.Document.ID, store.Set{"net": 1}); err == nil {
		t.Fatal("an issued invoice changed")
	}

	// What the final invoice counts stays where it is.
	o.refused("cancelInvoice", `{"id":`+num(first)+`}`, "in-final")
	e, _ := o.entries(o.ctx, `e.handed=''`)
	if len(e) != 0 {
		t.Fatalf("%+v", e)
	}
	visit := customer(o)
	for id, want := range map[int64][]string{two.ID: {"nichts mehr zu bezahlen", "steht jetzt auf der Schlussrechnung 2026-003", `class="go next"`}, f.Document.ID: {"6.354,00", "Bezahlt auf Abschlagsrechnung 2026-001", "Darin Umsatzsteuer"}} {
		w := visit("GET", o.paper(id).Link.URL, nil)
		for _, s := range want {
			if !strings.Contains(w.Body.String(), s) {
				t.Errorf("the customer's page of %d does not say %q", id, s)
			}
		}
	}
	// They pay with the number of the part nobody paid: it is for the final invoice.
	pay(sales.On(2026, 4, 25), 107100, "2026-002")
	if f = o.paper(f.Document.ID); f.Document.Paid != 107100 {
		t.Fatalf("%+v", f.Document)
	}
	pay(sales.On(2026, 4, 28), 528300, "Rechnung 2026-003")
	if f = o.paper(f.Document.ID); f.Document.State != paid || f.Job == nil || f.Job.Billed != 1059000 || f.Job.Paid != 1059000 || !f.Job.Final {
		t.Fatalf("%+v %+v", f.Document, f.Job)
	}
	o.day(2026, 5, 4)
	o.statement(sales.On(2026, 4, 30), 1000000)
	do[MonthView](o, "handOverMonth", `{"month":"2026-04","self":true}`)
	if l := o.ledger(); l[1200] != 1059000 || l[8400] != -952000 || l[8300] != -107000 || len(l) != 3 {
		t.Fatalf("%+v", l)
	}

	// It was wrong after all: the parts stand for themselves, and the money for the rest waits on the new draft.
	c := do[Cancelled](o, "cancelInvoice", `{"id":`+num(f.Document.ID)+`,"again":true}`)
	if x := o.paper(two.ID).Document; x.State != open || x.Merged != 0 || x.Gross != two.Gross {
		t.Fatalf("%+v", x)
	}
	n := o.paper(c.Draft)
	if n.Document.Step != sales.Final || n.Totals.Before != 423600 || n.Totals.Due != 0 || n.Document.Doc.Paid != 635400 || n.Document.Doc.Refers != "2026-003" {
		t.Fatalf("%+v %+v", n.Document, n.Totals)
	}
	n = do[DocumentView](o, "sendDocument", `{"id":`+num(c.Draft)+`}`)
	if m := o.mails[len(o.mails)-1]; n.Document.State != paid || !strings.Contains(m.Text, "nichts mehr offen. Sie ersetzt die Rechnung 2026-003.") {
		t.Fatalf("%+v %s", n.Document, m.Text)
	}
	if o.day(2026, 6, 2); o.paper(two.ID).Document.State != merged {
		t.Fatal("the part is owed twice")
	}
	do[MonthView](o, "handOverMonth", `{"month":"2026-05","self":true}`)
	if l := o.ledger(); l[1200] != 1059000 || l[8400] != -952000 || l[8300] != -107000 || len(l) != 3 {
		t.Fatalf("%+v", l)
	}
}

// What another invoice counts is not taken away under it, not by hand and not by an undo.
func TestCountedMoneyStays(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	part := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"step":"part","lines":[{"title":"Abschlag","qty":1,"unit":"flat","price":1000}]}`).Document
	do[DocumentView](o, "sendDocument", `{"id":`+num(part.ID)+`}`)
	o.statement(sales.On(2026, 3, 2), 0, bank.Entry{Day: sales.On(2026, 3, 2), Sum: 119000, Name: "Café Lindgren", Text: "2026-001"})
	act := one[int64](o, `SELECT max(id) FROM kit_act WHERE op='matchPayment'`)
	small := do[DocumentView](o, "createDocument", `{"partner":`+num(part.Partner)+`,"step":"final","from":"2026-03-02","lines":[{"title":"Theke","qty":1,"unit":"piece","price":900}]}`)
	if len(small.Gaps) != 1 || small.Gaps[0].Name != "less-than-paid" {
		t.Fatalf("%+v", small.Gaps)
	}
	do[DocumentView](o, "updateDocument", `{"id":`+num(small.Document.ID)+`,"change":{"lines":[{"title":"Theke","qty":1,"unit":"piece","price":3000}]}}`)
	do[DocumentView](o, "sendDocument", `{"id":`+num(small.Document.ID)+`}`)
	o.refused("releaseEntry", `{"entry":1}`, "counted-already")
	o.refused("undo", `{"act":`+num(act)+`}`, "in-use")
	if x := o.paper(part.ID); x.Document.Paid != 119000 || len(x.Payments) != 1 {
		t.Fatalf("%+v", x.Document)
	}
}

// A paid invoice is written again: its money counts for the new one, and what is too much goes back.
func TestMoneyGoesAlong(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	d := o.invoice(cafe)
	o.statement(sales.On(2026, 3, 2), 0, bank.Entry{Day: sales.On(2026, 3, 2), Sum: 119000, Name: "Café Lindgren", IBAN: "DE75512108001245126199", Text: d.Number})
	c := do[Cancelled](o, "cancelInvoice", `{"id":`+num(d.ID)+`,"again":true}`)
	n := o.paper(c.Draft)
	if n.Document.Doc.Paid != 119000 || n.Totals.Due != 0 || n.Document.Replaces != d.ID {
		t.Fatalf("%+v", n.Document)
	}
	o.refused("releaseEntry", `{"entry":1}`, "counted-already")
	o.refused("updateDocument", `{"id":`+num(c.Draft)+`,"change":{"step":"part"}}`, "step-stays")
	do[DocumentView](o, "updateDocument", `{"id":`+num(c.Draft)+`,"change":{"lines":[{"title":"Tisch","qty":1,"unit":"piece","price":800}]}}`)
	n = do[DocumentView](o, "sendDocument", `{"id":`+num(c.Draft)+`}`)
	if w := customer(o)("GET", o.paper(d.ID).Link.URL, nil); !strings.Contains(w.Body.String(), "Dafür gilt jetzt die Rechnung 2026-003.") {
		t.Fatal("the cancelled one does not say which counts now")
	}
	if n.Document.State != paid || n.Document.Paid != 95200 || n.Document.Doc.Paid != 95200 {
		t.Fatalf("%+v", n.Document)
	}
	if l := o.payablesNow(); len(l) != 1 || l[0].Sum != 23800 {
		t.Fatalf("%+v", l)
	}
	o.day(2026, 4, 2)
	o.statement(sales.On(2026, 3, 31), 0, bank.Entry{Day: sales.On(2026, 3, 20), Sum: -23800, Name: "Café Lindgren", IBAN: "DE75512108001245126199", Text: "2026-002"})
	do[MonthView](o, "handOverMonth", `{"month":"2026-03","self":true}`)
	if l := o.ledger(); l[1200] != 95200 || l[8400] != -95200 || len(l) != 2 {
		t.Fatalf("%+v", l)
	}
}

// Giving up brings the tax back; money that comes after all takes that back again.
func TestLostAndFound(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	d := o.invoice(cafe)
	o.day(2026, 4, 1)
	o.statement(sales.On(2026, 3, 31), 0)
	do[MonthView](o, "handOverMonth", `{"month":"2026-03","self":true}`)
	o.day(2026, 4, 20)
	v := do[DocumentView](o, "writeOff", `{"id":`+num(d.ID)+`}`)
	if m := o.monthOf("2026-04"); v.Given != 119000 || m.In != -100000 || m.Tax != -19000 {
		t.Fatalf("%+v %+v", v.Given, m.Month)
	}
	o.day(2026, 5, 20)
	o.statement(sales.On(2026, 5, 20), 0, bank.Entry{Day: sales.On(2026, 5, 18), Sum: 59500, Name: "Insolvenzverwalter Roth", Text: "Quote auf " + d.Number})
	if v = o.paper(d.ID); v.Document.State != lost || v.Document.Paid != 0 {
		t.Fatalf("a stranger's part is asked about first: %+v", v.Document)
	}
	do[Entry](o, "assignEntry", `{"entry":1,"papers":[{"ref":"document/`+num(d.ID)+`"}]}`)
	if v, m := o.paper(d.ID), o.monthOf("2026-05"); v.Document.State != lost || v.Given != 59500 || m.In != 50000 || m.Tax != 9500 {
		t.Fatalf("%+v %+v", v.Document, m.Month)
	}
	o.day(2026, 6, 2)
	do[MonthView](o, "handOverMonth", `{"month":"2026-05","self":true}`)
	if l := o.ledger(); l[1200] != 59500 || l[8400] != -119000 || l[2406] != 59500 || len(l) != 3 {
		t.Fatalf("%+v", l)
	}
	// The rest comes too, then nothing is lost any more.
	do[Paid](o, "recordPayment", `{"ref":"document/`+num(d.ID)+`","how":"cash"}`)
	if v = o.paper(d.ID); v.Document.State != paid || v.Given != 0 {
		t.Fatalf("%+v", v.Document)
	}
	y := do[Year](o, "getYear", `{"year":2026}`)
	if y.In != 100000 {
		t.Fatalf("%+v", y.In)
	}
}

func TestProjectInParts(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	p := do[ProjectView](o, "saveProject", `{"change":{"name":"Küche","customer":`+cafe+`,"price":10000}}`)
	id := num(p.Project.ID)
	a := do[DocumentView](o, "billProject", `{"project":`+id+`,"share":30}`).Document
	if a.Step != sales.Part || a.Net != 300000 || a.Doc.Lines[0].Title != "Abschlag 30 %: Küche" {
		t.Fatalf("%+v", a)
	}
	do[DocumentView](o, "sendDocument", `{"id":`+num(a.ID)+`}`)
	do[Paid](o, "recordPayment", `{"ref":"document/`+num(a.ID)+`"}`)
	o.refused("billProject", `{"project":`+id+`,"share":80}`, "too-much-asked")
	f := do[DocumentView](o, "billProject", `{"project":`+id+`}`)
	if f.Document.Step != sales.Final || f.Totals.Net != 1000000 || f.Document.Net != 700000 {
		t.Fatalf("%+v %+v", f.Document, f.Totals)
	}
	do[DocumentView](o, "sendDocument", `{"id":`+num(f.Document.ID)+`}`)
	if p = do[ProjectView](o, "getProject", `{"id":`+id+`}`); p.Sum.Billed != 1000000 || p.Sum.OpenSum != 0 {
		t.Fatalf("%+v", p.Sum)
	}
	o.refused("billProject", `{"project":`+id+`}`, "nothing-to-bill")

	// By the hour: something in advance, then the hours take it off.
	h := do[ProjectView](o, "saveProject", `{"change":{"name":"Beratung","customer":`+cafe+`,"rate":100}}`)
	id = num(h.Project.ID)
	do[Worked](o, "bookTime", `{"project":`+id+`,"minutes":1200}`)
	a = do[DocumentView](o, "billProject", `{"project":`+id+`,"sum":500}`).Document
	do[DocumentView](o, "sendDocument", `{"id":`+num(a.ID)+`}`)
	do[Paid](o, "recordPayment", `{"ref":"document/`+num(a.ID)+`"}`)
	if f = do[DocumentView](o, "billProject", `{"project":`+id+`}`); f.Document.Step != sales.Final || f.Totals.Net != 200000 || f.Totals.Due != 178500 || f.Hours != 20000 {
		t.Fatalf("%+v %+v", f.Document, f.Totals)
	}
	raw, _ := json.Marshal(f.Document.Doc.Before)
	if !strings.Contains(string(raw), fmt.Sprintf(`"number":%q`, "2026-003")) {
		t.Fatal(string(raw))
	}
}
