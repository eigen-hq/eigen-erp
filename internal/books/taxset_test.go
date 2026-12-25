package books

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
)

// work is an invoice for work of a day.
func (o *office) work(day, price string) Document {
	o.t.Helper()
	d := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"from":"`+day+`","lines":[{"title":"Bank","qty":1,"unit":"piece","price":`+price+`}]}`)
	return do[DocumentView](o, "sendDocument", `{"id":`+num(d.Document.ID)+`}`).Document
}

func (o *office) reports(period string) {
	o.t.Helper()
	do[VatView](o, "fileVat", `{"period":"`+period+`"}`)
}

// toTaxOffice is a movement on the statement.
func toTaxOffice(y int, m time.Month, d int, sum amount.Cents, text string) bank.Entry {
	return bank.Entry{Day: sales.On(y, m, d), Sum: -sum, Name: "Finanzamt Köln-Mitte", IBAN: taxHouse, Text: text}
}

// owes says what is open towards the tax office, stretch by stretch.
func (o *office) owes() string {
	o.t.Helper()
	var out []string
	for _, p := range o.payablesNow() {
		if period, ok := strings.CutPrefix(p.Ref, "vat/"); ok {
			out = append(out, period+" "+p.Sum.Decimal())
		}
	}
	return strings.Join(out, ", ")
}

// asks are the returns on the stack.
func (o *office) asksVat() string {
	o.t.Helper()
	o.job(o.whoReports)
	var out []string
	for _, c := range o.cards() {
		if c.Kind == "vat" {
			out = append(out, strings.TrimPrefix(c.Ref, "vat/"))
		}
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

// A change to how the tax works counts from a day on: what is reported stays, and nothing is reported twice or never.
func TestTaxSettingsCountFromADay(t *testing.T) {
	t.Parallel()
	months := func(tax string) *office {
		o := newOffice(t)
		o.own(tax)
		return o
	}
	t.Run("every month, then every quarter", func(t *testing.T) {
		o := months("")
		o.t = t
		for i, m := range []time.Month{time.October, time.November, time.December} {
			o.day(2026, m, 5)
			o.invoice(cafe, num(int64(i+1)*1000))
			if m < time.December {
				o.now = o.now.AddDate(0, 1, 0)
				o.reports(sales.On(2026, m, 1).Format("2006-01"))
			}
		}
		o.day(2027, 1, 4)
		c := do[CompanyView](o, "updateCompany", `{"change":{"tax":{"every":"quarter"}}}`)
		if c.Company.Tax.Every != "quarter" || c.Soon != nil {
			t.Errorf("%+v", c.Company.Tax)
		}
		if got := o.asksVat(); got != "2026-12" {
			t.Errorf("December is still a month: %q", got)
		}
		o.vat("2026-12", "81=3000", 57000)
		o.vat("2026-11", "81=2000", 38000)
		o.day(2027, 2, 5)
		o.invoice(cafe)
		if v := o.vat("2027-02", "81=1000", 19000); v.Period != "2027-Q1" {
			t.Errorf("the new year goes by quarters: %s", v.Period)
		}
	})
	t.Run("said in the old year, begins with the new one", func(t *testing.T) {
		o := months("")
		o.t = t
		o.day(2026, 11, 5)
		o.invoice(cafe)
		o.day(2026, 12, 5)
		o.reports("2026-11")
		c := do[CompanyView](o, "updateCompany", `{"change":{"tax":{"every":"quarter"}}}`)
		if c.Company.Tax.Every != "month" || c.Soon == nil || c.Soon.From != "2027-01-01" || c.Soon.Every != "quarter" {
			t.Errorf("%+v %+v", c.Company.Tax, c.Soon)
		}
		// Another detail leaves it alone, and saying the old thing again takes it back.
		if c = do[CompanyView](o, "updateCompany", `{"change":{"tax":{"later":true}}}`); c.Soon == nil {
			t.Error("the change got lost")
		}
		if c = do[CompanyView](o, "updateCompany", `{"change":{"tax":{"every":"month"}}}`); c.Soon != nil || len(c.Company.Tax.Past) != 0 {
			t.Errorf("%+v %+v", c.Company.Tax, c.Soon)
		}
	})
	t.Run("every quarter, then every month", func(t *testing.T) {
		o := months(`"every":"quarter"`)
		o.t = t
		o.day(2026, 5, 5)
		o.invoice(cafe, "500")
		o.day(2026, 7, 5)
		o.reports("2026-Q2")
		for i, m := range []time.Month{time.October, time.November, time.December} {
			o.day(2026, m, 5)
			o.invoice(cafe, num(int64(i+1)*1000))
		}
		o.day(2027, 1, 4)
		do[CompanyView](o, "updateCompany", `{"change":{"tax":{"every":"month"}}}`)
		if got := o.asksVat(); got != "2026-Q3 2026-Q4" {
			t.Errorf("the old year stays in quarters: %q", got)
		}
		o.vat("2026-Q4", "81=6000", 114000)
	})
	t.Run("owed once billed, then once paid", func(t *testing.T) {
		o := months("")
		o.t = t
		old := o.invoice(cafe) // of 2 March, reported with March
		o.day(2026, 4, 5)
		o.reports("2026-03")
		o.day(2026, 5, 2)
		do[CompanyView](o, "updateCompany", `{"change":{"tax":{"paid":true}}}`)
		fresh := o.invoice(cafe, "500")
		do[Paid](o, "recordPayment", `{"ref":"document/`+num(old.ID)+`","day":"2026-05-02","how":"cash"}`)
		o.day(2026, 6, 3)
		do[Paid](o, "recordPayment", `{"ref":"document/`+num(fresh.ID)+`","day":"2026-06-03","how":"cash"}`)
		if v := o.vat("2026-03", "81=1000", 19000); v.State != "filed" {
			t.Errorf("what is reported stays: %s", v.State)
		}
		o.vat("2026-05", "", 0)
		o.vat("2026-06", "81=500", 9500)
		// An old one that is taken back goes the way it came.
		do[Cancelled](o, "cancelInvoice", `{"id":`+num(old.ID)+`}`)
		o.vat("2026-06", "81=-500", -9500)
	})
	t.Run("a small business again", func(t *testing.T) {
		o := months("")
		o.t = t
		o.day(2026, 11, 5)
		o.invoice(cafe)
		o.day(2026, 12, 5)
		o.reports("2026-11")
		o.invoice(cafe, "3000")
		o.day(2027, 1, 4)
		o.refused("updateCompany", `{"change":{"tax":{"small":true,"from":"2026-11-15"}}}`, "reported-already")
		do[CompanyView](o, "updateCompany", `{"change":{"tax":{"small":true,"from":"2027-01-01"}}}`)
		if got := o.asksVat(); got != "2026-12" {
			t.Errorf("December is still owed: %q", got)
		}
		o.vat("2026-12", "81=3000", 57000)
		if d := o.invoice(cafe); d.Gross != 100000 {
			t.Errorf("no VAT any more: %s", d.Gross.Decimal())
		}
	})
}

// Work after the end of a small business carries VAT and is reported with the work, also when the invoice went
// out before; and one that went out without it is found.
func TestInvoicesAheadOfTheChange(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.own(`"small":true`)
	o.day(2026, 12, 10)
	bare := o.work("2027-01-10", "1000")
	o.day(2026, 12, 20)
	if out := do[LeftSmall](o, "leaveSmallBusiness", `{"from":"2027-01-01"}`); !slices.Equal(out.Again, []int64{bare.ID}) || bare.Gross != 100000 {
		t.Errorf("%+v", out)
	}
	if d := o.work("2027-01-04", "2000"); d.Gross != 238000 {
		t.Errorf("work of the new year: %s", d.Gross.Decimal())
	}
	o.day(2027, 4, 2)
	if v := o.vat("2026-Q4", "", 0); v.State != "nothing" {
		t.Errorf("the old year: %s", v.State)
	}
	if v := o.vat("2027-Q1", "81=2000", 38000); v.Missing != 1 || !strings.Contains(strings.Join(v.Notes, " "), "Kennzahl 70") || !strings.Contains(strings.Join(v.Notes, " "), "Ohne Umsatzsteuer hinausgegangen") {
		t.Errorf("of one's own accord, so the form wants the day; and one is to be written again: %d %q", v.Missing, v.Notes)
	}
}

// What counts for the limits is what came in at home and carries VAT by its nature.
func TestWhatCountsForASmallBusiness(t *testing.T) {
	t.Parallel()
	o, d := smallOffice(t, sales.On(2026, 5, 4), "20000")
	c := do[Cancelled](o, "cancelInvoice", `{"id":`+num(d.ID)+`}`)
	o.day(2026, 5, 20)
	do[Paid](o, "recordPayment", `{"ref":"document/`+num(c.Cancellation.Document.ID)+`","day":"2026-05-20","how":"cash"}`)
	if v := do[SmallView](o, "getSmallBusiness", `{}`); v.Came != 0 {
		t.Errorf("what went back does not count: %s", v.Came.Decimal())
	}
	for _, line := range []string{`"price":10000,"vat":"eu-service"`, `"price":500,"vat":"exempt"`, `"price":100,"vat":"small"`} {
		q := do[DocumentView](o, "createDocument", `{"customer":{"name":"Atelier Duval","street":"14 rue Mercière","zip":"69002","city":"Lyon","country":"FR","vatId":"FR40303265045","email":"claire@duval.example"},"from":"2026-05-05","lines":[{"title":"Arbeit","qty":1,"unit":"flat",`+line+`}]}`)
		x := do[DocumentView](o, "sendDocument", `{"id":`+num(q.Document.ID)+`}`)
		do[Paid](o, "recordPayment", `{"ref":"document/`+num(x.Document.ID)+`","day":"2026-05-21","how":"cash"}`)
	}
	if v := do[SmallView](o, "getSmallBusiness", `{}`); v.Came != 10000 || v.Open != 0 {
		t.Errorf("only the chair counts: %s", v.Came.Decimal())
	}
}

// Every stretch is asked for until somebody reports it, but none from before the books are kept here.
func TestNoReturnIsForgotten(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.own(`"later":true`)
	o.day(2026, 5, 5)
	o.invoice(cafe)
	// A gap keeps May back until just before it is due on 10 July, when June is the stretch that ended last.
	o.statement(sales.On(2026, 5, 31), 0, bank.Entry{Day: sales.On(2026, 5, 12), Sum: -5000, Name: "Holzhandel Weiß", Text: "Rechnung 4711"})
	o.day(2026, 7, 2)
	if got := o.asksVat(); strings.Contains(got, "2026-05") {
		t.Errorf("too early: %q", got)
	}
	o.day(2026, 7, 8)
	if got := o.asksVat(); got != "2026-05" {
		t.Errorf("May is due in two days: %q", got)
	}
	// With another rhythm the question for the month goes.
	do[CompanyView](o, "updateCompany", `{"change":{"tax":{"every":"quarter"}}}`)
	if got := o.asksVat(); got != "" {
		t.Errorf("by quarters there is time until August: %q", got)
	}
	o.day(2026, 8, 7)
	if got := o.asksVat(); got != "2026-Q2" {
		t.Errorf("by quarters: %q", got)
	}
	// What went to the tax advisor is theirs, also once there is none any more.
	o = newOffice(t)
	o.invoice(cafe)
	o.day(2026, 4, 5)
	do[any](o, "handOverMonth", `{"month":"2026-03"}`)
	o.own("")
	o.day(2026, 4, 6)
	if v := o.vat("2026-03", "81=1000", 19000); !v.Handed || !strings.Contains(strings.Join(v.Notes, " "), "Steuerberatung") {
		t.Errorf("%+v", v)
	}
	o.day(2026, 5, 6)
	if got := o.asksVat(); got != "2026-04" {
		t.Errorf("March is theirs: %q", got)
	}
	// So is what went along with a later month.
	o = newOffice(t)
	o.invoice(cafe)
	o.day(2026, 4, 2)
	o.invoice(cafe)
	o.day(2026, 5, 5)
	do[any](o, "handOverMonth", `{"month":"2026-04"}`)
	o.own("")
	o.day(2026, 5, 20)
	if v := o.vat("2026-03", "81=1000", 19000); !v.Handed {
		t.Errorf("went along: %+v", v)
	}
}

// A correction reports what belongs into that time, and leaves the bills where they were reported.
func TestCorrectingAReturn(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.own("")
	o.invoice(cafe)
	o.day(2026, 4, 5)
	o.reports("2026-03")
	o.day(2026, 4, 20)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Lack Maier"},"date":"2026-03-09","gross":119,"tax":"19","category":"goods","how":"transfer"}`)
	o.day(2026, 5, 5)
	o.reports("2026-04")
	o.work("2026-03-20", "100")
	o.vat("2026-03", "81=1100", 20900)
	o.reports("2026-03")
	if v := o.vat("2026-03", "81=1100", 20900); v.State != "filed" {
		t.Errorf("March: %s", v.State)
	}
	if v := o.vat("2026-04", "66=19.00", -1900); v.State != "filed" {
		t.Errorf("April keeps the late bill: %s", v.State)
	}
	// Saying it once more changes nothing.
	o.reports("2026-03")
	if n := one[string](o, `SELECT asked FROM vat_return WHERE period='2026-03'`); n != "[190.00,19.00]" {
		t.Errorf("asked: %s", n)
	}
	// A bill of the first hour of a month belongs to that month here, though the clock of the server is behind.
	o.now = time.Date(2026, 5, 31, 22, 30, 0, 0, time.UTC)
	do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Lack Maier"},"date":"2026-03-10","gross":238,"tax":"19","category":"goods","how":"transfer"}`)
	o.vat("2026-06", "66=38.00", -3800)
	// A no was for the first question, a change is a new one.
	o.day(2026, 6, 2)
	o.job(o.remindVat)
	do[any](o, "declineProposal", `{"id":`+num(o.card("vat").ID)+`}`)
	if _, _, err := o.DB.Exec(o.ctx, `UPDATE proposal SET decided_at=? WHERE state='no'`, "2026-06-02T07:00:00Z"); err != nil { // decisions go by the real clock
		t.Fatal(err)
	}
	o.day(2026, 6, 3)
	o.reports("2026-05")
	o.work("2026-05-20", "300")
	if got := o.asksVat(); got != "2026-05" {
		t.Errorf("the change is asked about: %q", got)
	}
}

// Money finds its return: by our own name for it, by what the bank text says, and else by the day it was due.
func TestMoneyFindsItsReturn(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"St.-Nr. 214/5678/0123 USt 03/2026": "2026-03", "UMS.ST MÄRZ 26": "2026-03", "Umsatzsteuer Maerz 2026 190,00 EUR": "2026-03", "USt-VA 3/26, danke": "2026-03",
		"STNR 214/5678/0123 UMS.ST 1.VJ.26": "2026-Q1", "USt Q1/2026": "2026-Q1", "USt 4. Vierteljahr 2026": "2026-Q4", "USt-Sondervorauszahlung 2027": "2027-advance",
		"Umsatzsteuer 02/26 und 03/26": "", "Umsatzsteuer vom 10.04.2026": "", "Umsatzsteuer": "", "USt 1.190,00": "", "VAT December 2026": "2026-12", "USt Mai 26": "2026-05",
	} {
		if got := namedPeriod(text).Key; got != want {
			t.Errorf("%q names %q, want %q", text, got, want)
		}
	}
	// The same sum every month: what was paid for February is not March.
	for text, want := range map[string]string{"Umsatzsteuer 02/26": "2026-03 190.00", "Umsatzsteuer": "2026-03 190.00", "Umsatzsteuer 03/26": ""} {
		o := newOffice(t)
		o.own(`"later":true`)
		o.day(2026, 3, 20)
		o.invoice(cafe)
		o.day(2026, 4, 12)
		o.statement(sales.On(2026, 4, 11), 0, toTaxOffice(2026, 4, 10, 19000, text))
		o.day(2026, 5, 4)
		o.reports("2026-03")
		if got := o.owes(); got != want {
			t.Errorf("%q: open is %q, want %q", text, got, want)
		}
	}
}

// Whatever somebody says and the statement shows later counts once.
func TestSaidAndSeenCountOnce(t *testing.T) {
	t.Parallel()
	start := func() *office {
		o := newOffice(t)
		o.own(`"office":{"iban":"` + taxHouse + `"}`)
		o.invoice(cafe)
		o.day(2026, 4, 8)
		o.reports("2026-03")
		return o
	}
	more := func(o *office, price, want string) {
		t.Helper()
		o.work("2026-03-10", price)
		o.reports("2026-03")
		if got := o.owes(); got != want {
			t.Errorf("after a correction: open is %q, want %q", got, want)
		}
	}
	t.Run("sent by word, and the bank leaves our name out", func(t *testing.T) {
		o := start()
		b := do[Batch](o, "preparePayments", `{"refs":["vat/2026-03"]}`)
		do[atBank](o, "sentPayments", `{"batch":`+num(b.Batch)+`}`)
		o.day(2026, 5, 2)
		o.statement(sales.On(2026, 4, 30), 0, toTaxOffice(2026, 4, 9, 19000, "Umsatzsteuer"))
		if got := o.owes(); got != "" {
			t.Errorf("paid: %q", got)
		}
		more(o, "500", "2026-03 95.00")
	})
	t.Run("settled by word, and seen later", func(t *testing.T) {
		o := start()
		do[Batch](o, "preparePayments", `{"refs":["vat/2026-03"]}`)
		do[VatView](o, "settleVat", `{"period":"2026-03"}`)
		if got := o.owes(); got != "" || len(o.batches()) != 0 {
			t.Errorf("settled: %q, %d for the bank", got, len(o.batches()))
		}
		o.day(2026, 4, 20)
		more(o, "500", "2026-03 95.00")
		o.statement(sales.On(2026, 4, 18), 0, toTaxOffice(2026, 4, 9, 19000, "USt 03/2026"))
		if got := o.owes(); got != "2026-03 95.00" {
			t.Errorf("the money takes the place of the word: %q", got)
		}
		more(o, "1000", "2026-03 285.00")
	})
	t.Run("less than what lies ready", func(t *testing.T) {
		o := start()
		do[Batch](o, "preparePayments", `{"refs":["vat/2026-03"]}`)
		more(o, "500", "2026-03 285.00")
		if l := o.batches(); len(l) != 0 {
			t.Errorf("the old sum is not offered any more: %+v", l)
		}
	})
	t.Run("never left the account", func(t *testing.T) {
		o := start()
		o.statement(sales.On(2026, 4, 7), 0)
		b := do[Batch](o, "preparePayments", `{"refs":["vat/2026-03"]}`)
		_ = b
		o.day(2026, 5, 4)
		o.statement(sales.On(2026, 4, 30), 0)
		if v := do[VatView](o, "getVat", `{"period":"2026-03"}`); v.Pay.Ready != "" || v.Pay.Missed != "2026-04-08" || v.Pay.Sum != 19000 {
			t.Errorf("%+v", v.Pay)
		}
	})
}

// The account of the tax office comes from money that went to one, never from the words of a supplier, and an
// AI cannot turn the payment off.
func TestTaxOfficeIsNoSupplier(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.own("")
	o.invoice(cafe)
	o.day(2026, 4, 8)
	o.reports("2026-03")
	o.statement(sales.On(2026, 4, 7), 0, bank.Entry{Day: sales.On(2026, 4, 7), Sum: -119000, Name: "Dachdecker Krause", IBAN: taxHouse, Text: "Rechnung 4711 inkl. USt"})
	if s := one[string](o, `SELECT purpose FROM entry`); s != "" {
		t.Errorf("a bill of the roofer is no VAT: %q", s)
	}
	if _, err := o.ai("setPurpose", `{"entry":`+num(one[int64](o, `SELECT id FROM entry`))+`,"purpose":"vat"}`); err != nil {
		t.Fatal(err)
	}
	if p, _ := o.tax("2026-03"); p.IBAN != "" {
		t.Errorf("the money for the tax office would go to %s", p.IBAN)
	}
	if _, err := o.ai("updateCompany", `{"change":{"tax":{"office":{"debit":true}}}}`); err == nil {
		t.Error("an AI turned the payment off")
	}
}

// What the account said by itself and a person took back stays taken back.
func TestTakenBackStays(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.own("")
	o.invoice(cafe)
	o.day(2026, 4, 12)
	o.statement(sales.On(2026, 4, 11), 0, toTaxOffice(2026, 4, 10, 19000, "Umsatzsteuer"))
	o.job(o.remindVat)
	if v := o.vat("2026-03", "81=1000", 19000); v.State != "filed" {
		t.Fatalf("the money says it: %s", v.State)
	}
	if err := o.undoLast("fileVat"); err != nil {
		t.Fatal(err)
	}
	o.job(o.remindVat)
	if v := o.vat("2026-03", "81=1000", 19000); v.State != "open" {
		t.Errorf("noted again: %s", v.State)
	}
}

// The special advance: a part of a year counts as a whole one, and a typing error can be put right.
func TestSpecialAdvanceOfAPartYear(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.own(`"later":true`)
	for m := time.October; m <= time.December; m++ {
		o.day(2026, m, 5)
		o.invoice(cafe, "10000")
	}
	o.day(2027, 1, 11)
	if v := do[VatView](o, "getVat", `{"period":"2027-advance","before":5700,"since":"2026-10"}`); v.Due != 207200 { // 5700 / 3 * 12 / 11
		t.Errorf("%s", v.Due.Decimal())
	}
	do[CompanyView](o, "updateCompany", `{"change":{"tax":{"later":false}}}`)
	if v := do[VatView](o, "getVat", `{"period":"2027-advance","before":120000}`); v.State != "offer" || v.Due != 1090900 {
		t.Errorf("what the longer time costs: %s %s", v.State, v.Due.Decimal())
	}
	do[VatView](o, "fileVat", `{"period":"2027-advance","before":120000}`)
	if c := do[CompanyView](o, "getCompany", `{}`).Company; !c.Tax.Later {
		t.Error("it was asked for with the form")
	}
	v := do[VatView](o, "fileVat", `{"period":"2027-advance","before":12000}`)
	if v.State != "filed" || v.Due != 109000 || o.owes() != "2027-advance 1090.00" {
		t.Errorf("%s %s, open %q", v.State, v.Due.Decimal(), o.owes())
	}
}

// Goods to the EU are reported by the month once there are many, and then for the months before as well.
func TestReportsOnTheEU(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.own(`"every":"quarter"`)
	sell := func(m time.Month, price string, key vat.Key) {
		o.day(2026, m, 5)
		d := do[DocumentView](o, "createDocument", `{"customer":{"name":"Atelier Duval SARL","street":"14 rue Mercière","zip":"69002","city":"Lyon","country":"FR","vatId":"FR40303265045","email":"claire@duval.example"},"from":"`+o.Today().String()+`","lines":[{"title":"Tisch","qty":1,"unit":"piece","price":`+price+`,"vat":"`+string(key)+`"}]}`)
		do[DocumentView](o, "sendDocument", `{"id":`+num(d.Document.ID)+`}`)
	}
	says := func(period string) (out []string) {
		for _, r := range do[VatView](o, "getVat", `{"period":"`+period+`"}`).EU {
			s := r.Period + " by " + r.Until
			for _, x := range r.Rows {
				s += fmt.Sprintf(" %s%s", x.Kind, strings.TrimSuffix(x.Sum.Decimal(), ".00"))
			}
			out = append(out, s)
		}
		return out
	}
	sell(time.March, "2000", vat.EUGoods)
	o.day(2026, 4, 2)
	if got := says("2026-Q1"); !slices.Equal(got, []string{"2026-Q1 by 2026-04-27 L2000"}) {
		t.Errorf("few goods: %q", got)
	}
	sell(time.April, "30000", vat.EUGoods)
	sell(time.April, "700", vat.EUService)
	sell(time.May, "30000", vat.EUGoods)
	sell(time.June, "1000", vat.EUGoods)
	o.day(2026, 7, 2)
	if got := says("2026-Q2"); !slices.Equal(got, []string{"2026-04 by 2026-06-25 L30000", "2026-05 by 2026-06-25 L30000", "2026-06 by 2026-07-27 L1000 S700"}) {
		t.Errorf("many goods from May on: %q", got)
	}
	sell(time.July, "2000", vat.EUGoods)
	o.day(2026, 10, 2)
	if got := says("2026-Q3"); !slices.Equal(got, []string{"2026-07 by 2026-08-25 L2000"}) {
		t.Errorf("and for a year after: %q", got)
	}
}
