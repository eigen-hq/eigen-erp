package books

import (
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// own takes the tax advisor away, so the company reports its VAT itself.
func (o *office) own(tax string) {
	o.t.Helper()
	do[CompanyView](o, "updateCompany", `{"change":{"advisor":{"email":""},"tax":{`+tax+`}}}`)
}

// tax is what we have to transfer to the tax office for a stretch.
func (o *office) tax(period string) (Payable, bool) {
	o.t.Helper()
	l := o.payablesNow()
	i := slices.IndexFunc(l, func(p Payable) bool { return p.Ref == "vat/"+period })
	if i < 0 {
		return Payable{}, false
	}
	return l[i], true
}

const taxHouse = "DE75512108001245126199"

// Once it is reported the VAT stands among what we have to pay, goes to the bank like a bill, and the statement
// says when it is through.
func TestVatIsPaid(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.own("")
	o.invoice(cafe)
	o.day(2026, 4, 8)
	if v := o.vat("2026-03", "81=1000", 19000); v.Pay == nil || v.Pay.Ref != "" || v.Pay.IBAN != "" || v.Pay.Sum != 19000 {
		t.Fatalf("%+v", v.Pay)
	}
	if _, there := o.tax("2026-03"); there {
		t.Fatal("nobody has reported it yet")
	}
	do[VatView](o, "fileVat", `{"period":"2026-03","due":190}`)
	if p, _ := o.tax("2026-03"); p.Sum != 19000 || p.Due != "2026-04-10" || p.IBAN != "" || p.What != "Umsatzsteuer für März 2026" {
		t.Fatalf("%+v", p)
	}
	o.refused("preparePayments", `{"refs":["vat/2026-03"]}`, "no-iban")
	if x := o.waiting()["vat/2026-03"]; !strings.Contains(x.Description, "auf jedem Brief") {
		t.Errorf("%+v", x)
	}
	// An AI may have the account from a letter somebody forged.
	if _, err := o.ai("updateCompany", `{"change":{"tax":{"office":{"iban":"`+taxHouse+`"}}}}`); err == nil {
		t.Error("an AI set where the tax goes")
	}
	o.refused("updateCompany", `{"change":{"tax":{"office":{"iban":"DE00"}}}}`, "bad-iban")
	do[CompanyView](o, "updateCompany", `{"change":{"tax":{"office":{"name":"Finanzamt Köln-Mitte","iban":"`+taxHouse+`"}}}}`)
	o.job(o.payDue)
	if c := o.card("payments"); noNBSP(c.Title) != "Finanzamt Köln-Mitte bezahlen: 190,00 €" || strings.Contains(c.Why, "bestellt") {
		t.Error(c.Title, c.Why)
	}
	b := do[Batch](o, "preparePayments", `{"refs":["vat/2026-03"]}`)
	if x := b.Transfers[0]; x.Text != "St.-Nr. 214/5678/0123 USt 03/2026" || x.Vat != "2026-03" || x.IBAN != taxHouse || !strings.Contains(x.Code, taxHouse) || b.File == 0 {
		t.Fatalf("%+v", b)
	}
	if v := o.vat("2026-03", "81=1000", 19000); v.Pay.Ready == "" || v.Pay.Sent || v.Pay.Ref != "vat/2026-03" {
		t.Errorf("%+v", v.Pay)
	}
	do[atBank](o, "sentPayments", `{"batch":`+num(b.Batch)+`}`)

	// It comes back under the name we gave it, whatever stands on it.
	o.statement(sales.On(2026, 4, 9), 0, bank.Entry{Day: sales.On(2026, 4, 9), Sum: -19000, Name: "Finanzkasse", IBAN: taxHouse, Text: "214/5678/0123", Ref: b.Transfers[0].Ref})
	if v := o.vat("2026-03", "81=1000", 19000); v.Pay == nil || v.Pay.Sum != 0 || v.Pay.Paid != "2026-04-09" {
		t.Errorf("%+v", v.Pay)
	}
	if _, there := o.tax("2026-03"); there {
		t.Error("it is paid")
	}

	// A correction asks for the difference only.
	d := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"from":"2026-03-10","lines":[{"title":"Bank","qty":1,"unit":"piece","price":100}]}`)
	do[DocumentView](o, "sendDocument", `{"id":`+num(d.Document.ID)+`}`)
	do[VatView](o, "fileVat", `{"period":"2026-03"}`)
	if p, _ := o.tax("2026-03"); p.Sum != 1900 || p.IBAN != taxHouse {
		t.Errorf("%+v", p)
	}
	// Paid from another account: a person's word has to do, and it can be taken back.
	do[VatView](o, "settleVat", `{"period":"2026-03"}`)
	if _, there := o.tax("2026-03"); there {
		t.Error("they said it is paid")
	}
	if err := o.undoLast("settleVat"); err != nil {
		t.Fatal(err)
	}
	if p, _ := o.tax("2026-03"); p.Sum != 1900 {
		t.Errorf("%+v", p)
	}
	o.refused("settleVat", `{"period":"2026-04"}`, "not-reported")
}

// How it went the last time says how it goes: by transfer to the same account, or the tax office takes it itself.
func TestVatGoesAsBefore(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.own("")
	o.invoice(cafe)
	pay := func(m int, sum amount.Cents, text string) {
		day := sales.On(2026, 4, 9)
		if m == 5 {
			day = sales.On(2026, 5, 9)
		}
		o.statement(day, 0, bank.Entry{Day: day, Sum: -sum, Name: "Finanzamt Köln", IBAN: taxHouse, Text: text})
	}
	o.day(2026, 4, 10)
	pay(4, 5000, "Umsatzsteuer 2025")
	do[VatView](o, "fileVat", `{"period":"2026-03"}`)
	if p, _ := o.tax("2026-03"); p.IBAN != taxHouse || p.Name != "Finanzamt Köln" || p.Sum != 19000 {
		t.Errorf("%+v", p)
	}
	o.invoice(cafe, "500")
	o.day(2026, 5, 9)
	do[VatView](o, "fileVat", `{"period":"2026-04"}`)
	// Both at once, and by the tax office itself.
	pay(5, 28500, "SEPA-Lastschrift Umsatzsteuer")
	for _, m := range []string{"2026-03", "2026-04"} {
		if v := do[VatView](o, "getVat", `{"period":"`+m+`"}`); v.Pay == nil || v.Pay.Sum != 0 || v.Pay.Paid != "2026-05-09" || !v.Pay.Debit {
			t.Errorf("%s: %+v", m, v.Pay)
		}
	}
	o.invoice(cafe, "300")
	o.day(2026, 6, 2)
	do[VatView](o, "fileVat", `{"period":"2026-05"}`)
	if p, there := o.tax("2026-05"); there {
		t.Errorf("nobody has to transfer what is taken: %+v", p)
	}
	c, err := o.company(o.ctx)
	if err != nil {
		t.Fatal(err)
	}
	l, err := o.taxDue(o.ctx, c, o.Today(), o.Today().Plus(60))
	if err != nil || len(l) != 1 || l[0].Sum != -5700 || l[0].Day.String() != "2026-06-10" {
		t.Errorf("%+v %v", l, err)
	}
}

// Whoever has a month longer pays an eleventh of last year ahead, in time, and gets it back in December.
func TestSpecialAdvance(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.own(`"later":true`)
	o.day(2026, 1, 12)
	o.invoice(cafe, "9000") // 1710
	o.day(2026, 7, 6)
	o.invoice(cafe, "3500") // 665
	o.day(2027, 1, 4)
	o.job(o.remindVat)
	about := func(period string) (title string) {
		for _, c := range o.cards() {
			if c.Ref == "vat/"+period {
				title = noNBSP(c.Title)
			}
		}
		return title
	}
	// 2375 / 11 = 215.90, in whole euros.
	if s := about("2027-advance"); s != "Sondervorauszahlung für 2027 melden: 215,00 €" {
		t.Fatal(s)
	}
	c, err := o.company(o.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if l, err := o.taxDue(o.ctx, c, o.Today(), o.Today().Plus(60)); err != nil || len(l) != 1 || l[0].Sum != -21500 || l[0].Day.String() != "2027-02-10" {
		t.Errorf("%+v %v", l, err)
	}
	v := o.vat("2027-advance", "38=215", 21500)
	if v.State != "open" || !v.Ahead.Known || v.Ahead.Before != 237500 || v.Until != "2027-02-10" || v.File != nil {
		t.Errorf("%+v %+v", v, v.Ahead)
	}
	do[VatView](o, "fileVat", `{"period":"2027-advance","due":215}`)
	if s := about("2027-advance"); s != "" {
		t.Error("asked again", s)
	}
	if p, _ := o.tax("2027-advance"); p.Sum != 21500 || p.Text != "St.-Nr. 214/5678/0123 USt-Sondervorauszahlung 2027" || p.Due != "2027-02-10" {
		t.Errorf("%+v", p)
	}
	o.statement(sales.On(2027, 2, 8), 0, bank.Entry{Day: sales.On(2027, 2, 8), Sum: -21500, Name: "Finanzamt", IBAN: taxHouse, Text: "USt-Sondervorauszahlung 2027"})
	if v := o.vat("2027-advance", "38=215", 21500); v.State != "filed" || v.Pay.Paid == "" {
		t.Errorf("%+v", v.Pay)
	}

	o.day(2027, 12, 6)
	o.invoice(cafe)
	o.day(2028, 1, 5)
	if v := o.vat("2027-12", "81=1000 39=215.00", -2500); len(v.Notes) != 0 {
		t.Error(v.Notes)
	}
	// The next one counts what was paid before it was taken off.
	if v := o.vat("2028-advance", "38=17", 1700); v.Ahead.Before != 19000 {
		t.Errorf("%+v", v.Ahead)
	}
	if v := do[VatView](o, "getVat", `{"period":"2027-advance"}`); v.State != "filed" {
		t.Error(v.State)
	}
}

// Books that start later do not know last year, so it is asked and never guessed.
func TestSpecialAdvanceIsAskedFor(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.own(`"later":true`)
	o.day(2027, 1, 11)
	o.invoice(cafe)
	o.job(o.remindVat)
	c := o.card("vat")
	if c.Title != "Sondervorauszahlung für 2027 melden" || !strings.Contains(c.Why, "eine Zahl von dir") {
		t.Fatal(c.Title, c.Why)
	}
	o.refused("acceptProposal", `{"id":`+num(c.ID)+`}`, "year-before-unknown")
	if v := do[VatView](o, "getVat", `{"period":"2027-advance","before":12000}`); v.Due != 109000 || !v.Ahead.Known {
		t.Errorf("%+v", v)
	}
	if _, err := o.R.Run(o.ctx, "acceptProposal", []byte(`{"id":`+num(c.ID)+`,"changes":{"before":12000}}`)); err != nil {
		t.Fatal(err)
	}
	if v := o.vat("2027-advance", "38=1090", 109000); v.State != "filed" {
		t.Error(v.State)
	}
	// By the quarter nobody pays ahead.
	do[CompanyView](o, "updateCompany", `{"change":{"tax":{"every":"quarter"}}}`)
	if v := do[VatView](o, "getVat", `{"period":"2028-advance"}`); v.State != "nothing" {
		t.Error(v.State)
	}
}
