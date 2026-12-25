package books

import (
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/files"
)

// fieldsOf writes a return as "81=1000 66=19" for a look at once.
func fieldsOf(v VatView) string {
	var out []string
	for _, l := range v.Lines {
		s := string(l.Box) + "="
		if l.Base != 0 {
			s += itoa(int(l.Base / 100))
			if l.TaxBox != "" {
				s += "/" + l.Tax.Decimal()
			}
		} else {
			s += l.Tax.Decimal()
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

// noNBSP writes a sum with a usual space.
func noNBSP(s string) string { return strings.ReplaceAll(s, "\u00a0", " ") }

func (o *office) vat(period, fields string, due amount.Cents) VatView {
	o.t.Helper()
	v := do[VatView](o, "getVat", `{"period":"`+period+`"}`)
	if got := fieldsOf(v); got != fields || v.Due != due {
		o.t.Errorf("%s: %s, %s to pay; want %s, %s", period, got, v.Due.Decimal(), fields, due.Decimal())
	}
	return v
}

// A return holds what counts in its time: by the day of the work, with the tax on parts when they are paid, less
// what was let off or given up, and with what we owe for others.
func TestVatReturn(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	d := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"from":"2026-03-02","early":{"rate":2,"days":60},"lines":[{"title":"Tisch","qty":1,"unit":"piece","price":1000}]}`)
	do[DocumentView](o, "sendDocument", `{"id":`+num(d.Document.ID)+`}`) // 1190
	o.invoice(weber, "500")
	buy := func(name, country, tax string, gross string) {
		do[ExpenseView](o, "createExpense", `{"supplier":{"name":"`+name+`","country":"`+country+`"},"date":"2026-03-05","gross":`+gross+`,"tax":"`+tax+`","category":"software","how":"transfer"}`)
	}
	buy("Holz Brandt", "DE", "19", "119")
	buy("Cloud Dublin", "IE", "reverse", "50")
	buy("Tools Inc.", "US", "reverse", "20.50")
	buy("Bois SARL", "FR", "eu-goods", "300")
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Express Fracht"},"date":"2026-03-05","gross":41.90,"splits":[{"tax":"none","category":"goods"},{"tax":"19","gross":11.90},{"tax":"import","gross":20}],"how":"transfer"}`)
	o.vat("2026-03", "81=1500 89=300 46=50/9.50 84=20/3.90 66=20.90 61=57.00 62=20.00 67=13.40", 28500-1900-190-2000)

	// The customer takes 2 per cent off, which takes tax back; the other one will never pay.
	o.statement(sales.On(2026, 4, 8), 0, bank.Entry{Day: sales.On(2026, 4, 8), Sum: 116620, Name: "Café Lindgren", IBAN: "DE75512108001245126199", Text: o.paper(d.Document.ID).Document.Number})
	o.day(2026, 4, 20)
	w := one[int64](o, `SELECT id FROM document WHERE gross=59500`)
	do[DocumentView](o, "writeOff", `{"id":`+num(w)+`}`)
	v := o.vat("2026-04", "81=-520 50=500", -9880)
	if v.State != "running" {
		t.Error(v.State)
	}
	o.refused("fileVat", `{"period":"2026-04"}`, "still-running")

	// Billed in May for work done in April.
	o.day(2026, 5, 4)
	l := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"from":"2026-04-10","to":"2026-04-24","lines":[{"title":"Bank","qty":1,"unit":"piece","price":2000}]}`)
	do[DocumentView](o, "sendDocument", `{"id":`+num(l.Document.ID)+`}`)
	v = o.vat("2026-04", "81=1480 50=500", 28120)
	if len(v.Notes) != 1 || !strings.Contains(v.Notes[0], "Café Lindgren") {
		t.Errorf("%q", v.Notes)
	}
	o.vat("2026-05", "", 0)
	if b := do[VatView](o, "getVat", `{"period":"2026-04","box":"81"}`).Behind; len(b) != 3 || b[2].Net != 200000 || b[2].Number == "" || b[0].What != "early" || b[1].What != "lost" {
		t.Errorf("%+v", b)
	}
	if m := do[MonthView](o, "getMonth", `{"month":"2026-04"}`); m.Tax != 28120 {
		t.Errorf("the month says %s", m.Tax.Decimal())
	}
	for _, m := range do[struct{ Months []Month }](o, "listMonths", `{}`).Months {
		if m.Month == "2026-04" && m.Tax != 28120 {
			t.Errorf("the list of months says %s", m.Tax.Decimal())
		}
	}
}

// Whoever pays the tax once customers have paid owes it then, on every share, and nothing before.
func TestVatOnceItIsPaid(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	do[CompanyView](o, "updateCompany", `{"change":{"tax":{"paid":true,"every":"quarter"}}}`)
	d := o.invoice(cafe)
	l := do[DocumentView](o, "createDocument", `{"customer":{"name":"Atelier Duval SARL","street":"14 rue Mercière","zip":"69002","city":"Lyon","country":"FR","vatId":"FR40303265045","email":"claire@duval.example"},"from":"2026-03-02","lines":[{"title":"Entwurf","qty":1,"unit":"hour","price":700.50}]}`)
	eu := do[DocumentView](o, "sendDocument", `{"id":`+num(l.Document.ID)+`}`).Document
	if v := o.vat("2026-02", "21=700", 0); v.Period != "2026-Q1" || v.Name != "Januar bis März 2026" || v.Until != "2026-04-10" {
		t.Errorf("%+v", v)
	}
	o.day(2026, 4, 2)
	do[Paid](o, "recordPayment", `{"ref":"document/`+num(d.ID)+`","sum":595,"day":"2026-03-20","how":"cash"}`)
	do[Paid](o, "recordPayment", `{"ref":"document/`+num(d.ID)+`","day":"2026-04-02","how":"cash"}`)
	do[Paid](o, "recordPayment", `{"ref":"document/`+num(eu.ID)+`","day":"2026-04-02","how":"cash"}`)
	v := o.vat("2026-Q1", "81=500 21=700", 9500)
	o.vat("2026-Q2", "81=500", 9500)
	if len(v.EU) != 1 || len(v.EU[0].Rows) != 1 || v.EU[0].Rows[0].Sum != 70000 || v.EU[0].Rows[0].Kind != "S" || v.EU[0].Until != "2026-04-27" {
		t.Errorf("%+v", v.EU)
	}
}

// A part has its tax when it is paid, the final invoice only the rest; without a tax all of it counts at the end.
func TestVatOnParts(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	q := o.quote(theke)
	do[DocumentView](o, "answerQuote", `{"id":`+num(q.ID)+`,"yes":true}`)
	p := do[DocumentView](o, "billQuote", `{"id":`+num(q.ID)+`,"share":30}`)
	do[DocumentView](o, "sendDocument", `{"id":`+num(p.Document.ID)+`}`)
	o.vat("2026-03", "", 0)
	o.day(2026, 4, 2)
	do[Paid](o, "recordPayment", `{"ref":"document/`+num(p.Document.ID)+`","day":"2026-04-02","how":"cash"}`)
	first := do[VatView](o, "getVat", `{"period":"2026-04"}`)
	o.day(2026, 5, 6)
	f := do[DocumentView](o, "billQuote", `{"id":`+num(q.ID)+`}`)
	do[DocumentView](o, "updateDocument", `{"id":`+num(f.Document.ID)+`,"change":{"from":"2026-05-04"}}`)
	do[DocumentView](o, "sendDocument", `{"id":`+num(f.Document.ID)+`}`)
	last := do[VatView](o, "getVat", `{"period":"2026-05"}`)
	whole := do[DocumentView](o, "getDocument", `{"id":`+num(q.ID)+`}`).Totals
	if a, b := first.Lines[0].Base, last.Lines[0].Base; first.Lines[0].Box != vat.SoldFull || (whole.Net-a-b).Abs() > 200 || a < whole.Net/4 {
		t.Errorf("%s and %s of %s", a.Decimal(), b.Decimal(), whole.Net.Decimal())
	}
}

// A small business owes the tax on what it buys abroad, though nobody told it, and gets none of it back.
func TestVatOfASmallBusiness(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	do[CompanyView](o, "updateCompany", `{"change":{"tax":{"small":true},"advisor":{"email":""}}}`)
	o.invoice(cafe)
	if v := o.vat("2026-Q1", "", 0); v.State != "nothing" {
		t.Error(v.State)
	}
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Cloud Dublin","country":"IE"},"date":"2026-03-05","gross":100,"tax":"reverse","category":"software","how":"transfer"}`)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Hauptzollamt"},"date":"2026-03-05","gross":20,"tax":"import","category":"goods","how":"cash"}`)
	o.day(2026, 4, 7)
	o.job(o.remindVat)
	if c := o.card("vat"); noNBSP(c.Title) != "Umsatzsteuer für Januar bis März 2026 melden: 19,00 €" {
		t.Error(c.Title)
	}
	if v := o.vat("2026-Q1", "48=1000 46=100/19.00", 1900); len(v.Notes) != 1 || !strings.Contains(v.Notes[0], "Cloud Dublin") {
		t.Errorf("%q", v.Notes)
	}
}

// Without a tax advisor the return lies on the stack in time, once, and comes back only when the numbers change.
func TestVatIsRemembered(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.invoice(cafe)
	about := func(month string) (n int, title, why string) {
		for _, c := range o.cards() {
			if c.Kind == "vat" && strings.Contains(c.Title, month) {
				n, title, why = n+1, noNBSP(c.Title), noNBSP(c.Why)
			}
		}
		return
	}
	o.day(2026, 4, 2)
	o.job(o.remindVat)
	if n, _, _ := about("März"); n != 0 {
		t.Fatal("the tax advisor does it")
	}
	o.job(o.closeMonths)
	if o.card("month").Title == "" {
		t.Fatal("the month is not on the stack")
	}
	do[CompanyView](o, "updateCompany", `{"change":{"advisor":{"email":""}}}`)
	o.job(o.whoReports)
	for _, c := range o.cards() {
		if c.Kind == "month" {
			t.Error("a month waits for a tax advisor who is gone")
		}
	}
	n, title, why := about("März")
	if n != 1 || title != "Umsatzsteuer für März 2026 melden: 190,00 €" || !strings.Contains(why, "10. April 2026") {
		t.Fatal(n, title, why)
	}
	// Something came in before the yes: the card must not note a sum nobody saw.
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Holz Brandt"},"date":"2026-03-05","gross":119,"category":"goods","how":"transfer"}`)
	o.refused("acceptProposal", `{"id":`+num(o.card("vat").ID)+`}`, "numbers-changed")
	o.job(o.remindVat)
	if n, title, _ = about("März"); n != 1 || !strings.HasSuffix(title, "171,00 €") {
		t.Fatal(n, title)
	}
	// The file for ELSTER has the same numbers, and the tax number as the Land writes it.
	file := func() string {
		f := do[files.File](o, "writeVatFile", `{"period":"2026-03"}`)
		_, raw, err := o.Files.Read(o.ctx, f.ID)
		if err != nil || !strings.HasSuffix(f.Name, ".xml") {
			t.Fatal(f.Name, err)
		}
		return string(raw)
	}
	if x := file(); !strings.Contains(x, "<Steuernummer>5214056780123<") || !strings.Contains(x, "<Kz81>1000<") || !strings.Contains(x, "<Kz83>171.00<") || strings.Contains(x, "<Kz10>") {
		t.Error(x)
	}
	do[CompanyView](o, "updateCompany", `{"change":{"tax":{"land":"BE"}}}`)
	o.refused("writeVatFile", `{"period":"2026-03"}`, "tax-number-land")
	do[CompanyView](o, "updateCompany", `{"change":{"tax":{"land":""},"seller":{"taxNumber":""}}}`)
	o.refused("writeVatFile", `{"period":"2026-03"}`, "no-tax-number")
	do[CompanyView](o, "updateCompany", `{"change":{"seller":{"taxNumber":"214/5678/0123"}}}`)
	do[struct{}](o, "acceptProposal", `{"id":`+num(o.card("vat").ID)+`}`)
	if v := o.vat("2026-03", "81=1000 66=19.00", 17100); v.State != "filed" || v.Filed.Due != 17100 {
		t.Errorf("%+v", v)
	}
	o.job(o.remindVat)
	if n, _, _ = about("März"); n != 0 {
		t.Error("asked again about what is reported")
	}
	o.day(2026, 4, 6)
	// A bill that comes after that counts with the month it is here. An invoice for work of that time does not.
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Lack Meier"},"date":"2026-03-09","gross":11.90,"category":"goods","how":"transfer"}`)
	if v := o.vat("2026-03", "81=1000 66=19.00", 17100); v.State != "filed" {
		t.Errorf("%+v", v)
	}
	d := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"from":"2026-03-10","lines":[{"title":"Bank","qty":1,"unit":"piece","price":100}]}`)
	do[DocumentView](o, "sendDocument", `{"id":`+num(d.Document.ID)+`}`)
	if v := o.vat("2026-03", "81=1100 66=19.00", 19000); v.State != "changed" || !strings.Contains(v.Notes[0], "Kennzahl 10") {
		t.Errorf("%+v", v)
	}
	if !strings.Contains(file(), "<Kz10>1<") {
		t.Error("the file does not say that it corrects one")
	}
	o.job(o.remindVat)
	if _, title, why = about("März"); title != "Umsatzsteuer für März 2026 berichtigen: 190,00 €" || !strings.Contains(why, "171,00 €") {
		t.Error(title, why)
	}

	// The next month was reported without a word here: the money that left says so.
	o.day(2026, 4, 20)
	o.invoice(cafe)
	o.day(2026, 5, 9)
	o.job(o.remindVat)
	if _, title, _ = about("April"); title != "Umsatzsteuer für April 2026 melden: 188,10 €" {
		t.Error(title)
	}
	o.statement(sales.On(2026, 5, 11), 0, bank.Entry{Day: sales.On(2026, 5, 11), Sum: -18810, Name: "Finanzamt Köln-Mitte", Text: "Umsatzsteuer 04/26"})
	o.job(o.remindVat)
	if v := o.vat("2026-04", "81=1000 66=1.90", 18810); v.State != "filed" || len(v.Notes) != 1 {
		t.Error(v.State)
	}
	if n, title, _ = about("April"); n != 0 {
		t.Error("April is still on the stack", n, title)
	}
}

// The last day is a working day, and a standing extension moves it by a month.
func TestVatDays(t *testing.T) {
	t.Parallel()
	c := Company{Tax: Tax{Every: "month"}}
	for _, x := range []struct {
		day   sales.Day
		later bool
		want  string
	}{{sales.On(2026, 11, 3), false, "2026-12-10"}, {sales.On(2026, 12, 3), false, "2027-01-11"}, {sales.On(2026, 12, 3), true, "2027-02-10"}, {sales.On(2026, 3, 3), true, "2026-05-11"}} {
		c.Tax.Later = x.later
		if got := c.taxDay(c.taxPeriod(x.day)).String(); got != x.want {
			t.Errorf("%s: %s, want %s", x.day, got, x.want)
		}
	}
}
