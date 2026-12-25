package books

import (
	"archive/zip"
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// A customer asks to be forgotten. What nobody took goes at once, what the books need stays as long as the law
// says and not a day longer, and what belongs to others stays as it is.
func TestCustomerIsForgotten(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	// The offer behind the invoice is older than the law looks back; the invoice is not.
	o.day(2016, 3, 1)
	took := o.quote(`[{"title":"Theke","qty":1,"unit":"piece","price":1000}]`)
	do[DocumentView](o, "answerQuote", `{"id":`+num(took.Document.ID)+`,"yes":true}`)
	o.day(2026, 3, 2)
	other := o.invoice(`{"name":"Karl Weber","street":"Ringstraße 9","zip":"50676","city":"Köln","email":"karl@weber.example"}`)
	dropped := o.quote(`[{"title":"Regal","qty":1,"unit":"piece","price":300}]`)
	id := dropped.Document.Partner
	in := `{"ref":"partner/` + num(id) + `"}`

	bill := do[DocumentView](o, "copyDocument", `{"id":`+num(took.Document.ID)+`,"kind":"invoice"}`)
	do[DocumentView](o, "updateDocument", `{"id":`+num(bill.Document.ID)+`,"change":{"from":"2026-02-16"}}`)
	bill = do[DocumentView](o, "sendDocument", `{"id":`+num(bill.Document.ID)+`}`)
	open := o.invoice(cafe)
	do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"lines":[{"title":"Bank","qty":1,"unit":"piece","price":80}]}`) // a draft
	o.statement(o.Today(), 500000, bank.Entry{Day: o.Today(), Sum: bill.Document.Gross, Name: "Anna Lindgren", IBAN: known, Text: bill.Document.Number},
		bank.Entry{Day: o.Today(), Sum: other.Gross, Name: "Weber", IBAN: third, Text: other.Number})
	o.match()
	job := do[ProjectView](o, "saveProject", `{"change":{"name":"Umbau","customer":`+cafe+`,"rate":80}}`).Project.ID
	do[any](o, "bookTime", `{"project":`+num(job)+`,"day":"2026-02-20","minutes":120}`)
	do[any](o, "savePartner", `{"id":`+num(id)+`,"change":{"note":"Anna trinkt Tee","party":{"phone":"+49 221 555 0177"}}}`)
	do[Contract](o, "saveContract", `{"change":{"customer":`+cafe+`,"name":"Pflege","lines":[{"title":"Pflege","qty":1,"unit":"piece","price":50}],"months":1,"next":"2026-04-01"}}`)

	twin := do[struct{ Partner Partner }](o, "savePartner", `{"change":{"party":{"name":"Anna Maria Lindgren","street":"Am Rand 1","phone":"0221 777"}}}`).Partner.ID
	do[any](o, "mergePartners", `{"keep":`+num(id)+`,"gone":`+num(twin)+`}`)

	o.refused("forgetPerson", in, "contract-runs")
	if _, _, err := o.DB.Exec(o.ctx, `UPDATE contract SET state='ended', until='2017-06-30'`); err != nil {
		t.Fatal(err)
	}
	look := do[app.Forgetting](o, "lookAtForgetting", in)
	if got, want := portions(look.Goes), []string{"Contact, phone, mail address and notes", "Accepted offers of 2016 2022-12-31", "Offers without an order", "Drafts", "Mails and answers of 2016 2022-12-31",
		"Mails and answers about offers without an order", "Contracts 2023-12-31", "Projects with their hours", "Double entries you merged"}; !slices.Equal(got, want) {
		t.Errorf("goes %q", got)
	}
	if got, want := portions(look.Stays), []string{"Name, address and account 2034-12-31", "Invoices of 2026 2034-12-31", "Mails and answers of 2026 2032-12-31", "Bank transactions of 2026 2034-12-31"}; !slices.Equal(got, want) {
		t.Errorf("stays %q", got)
	}
	if len(look.First) != 2 || !strings.Contains(noNBSP(look.First[0]), "€1,190.00 are not paid yet") {
		t.Errorf("first %q", look.First)
	}

	_, raw, err := o.Files.Read(o.ctx, do[app.Copy](o, "exportPerson", in).File.ID)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, f := range z.File {
		files = append(files, f.Name)
	}
	if want := []string{"Dateien/Rechnung 2026-002.pdf", "Dateien/Rechnung 2026-003.pdf", "Dateien/Angebot A-2016-001.pdf", "Dateien/Angebot A-2026-001.pdf"}; !slices.Equal(files[2:], want) {
		t.Errorf("the copy holds %q", files)
	}

	do[app.Forgetting](o, "forgetPerson", in)
	o.sound()
	if p := one[string](o, `SELECT name||party||note||crm||gone FROM partner WHERE id=?`, id); !strings.HasPrefix(p, "Café Lindgren{") || strings.Contains(p, "anna@") || strings.Contains(p, "0177") || strings.Contains(p, "Tee") || !strings.HasSuffix(p, "1") {
		t.Errorf("of the contact there is still %s", p)
	}
	if n := one[int](o, `SELECT count(*) FROM kit_change WHERE tbl='partner' AND (coalesce(before,'')||coalesce(after,'') LIKE '%trinkt Tee%' OR coalesce(before,'')||coalesce(after,'') LIKE '%Am Rand%')`); n != 0 {
		t.Error("the log still knows the note or the double entry")
	}
	if n := one[int](o, `SELECT count(*) FROM partner WHERE id=?`, twin); n != 0 {
		t.Error("the double entry is still there")
	}
	if got := one[string](o, `SELECT group_concat(number, ' ') FROM (SELECT number FROM document WHERE partner=? ORDER BY number)`, id); got != bill.Document.Number+" "+open.Number {
		t.Errorf("papers left: %s", got)
	}
	if x := do[DocumentView](o, "getDocument", `{"id":`+num(bill.Document.ID)+`}`); x.Document.State != paid || x.Document.PDF == 0 {
		t.Errorf("the invoice became %+v", x.Document)
	}
	if x := do[DocumentView](o, "getDocument", `{"id":`+num(other.ID)+`}`); x.Document.State != paid || x.Document.Doc.Buyer.Email != "karl@weber.example" || len(x.Mails) != 1 {
		t.Errorf("somebody else's invoice became %+v", x.Document)
	}
	// The one way out for a paper is not open early: the database knows the law as well.
	if err := o.DB.Forget(o.ctx, map[string][]int64{"document": {bill.Document.ID}}); err == nil {
		t.Error("an invoice of this year can be deleted")
	}
	o.refused("forgetPerson", in, "all-gone")
}

// sound checks that nothing is left that belongs to something gone.
func (o *office) sound() {
	o.t.Helper()
	if bad, err := store.All[string](o.ctx, o.DB, `SELECT "table"||' '||rowid||' '||parent FROM pragma_foreign_key_check`); err != nil || len(bad) > 0 {
		o.t.Errorf("%v %q", err, bad)
	}
}

// Who was only taken off the lists is still found, because they may ask what there is about them, and comes back.
func TestRemovedIsFoundAgain(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	id := num(o.invoice(cafe).Partner)
	type found struct{ Partners, Removed []PartnerLine }
	look := func() string {
		l := do[found](o, "listPartners", `{"text":"lindgren"}`)
		return num(int64(len(l.Partners))) + num(int64(len(l.Removed)))
	}
	do[any](o, "removePartner", `{"id":`+id+`}`)
	if got := look(); got != "01" {
		t.Errorf("removed: %s", got)
	}
	do[any](o, "savePartner", `{"id":`+id+`,"change":{},"back":true}`)
	if got := look(); got != "10" {
		t.Errorf("back again: %s", got)
	}
	do[app.Forgetting](o, "forgetPerson", `{"ref":"partner/`+id+`"}`)
	if got := look(); got != "00" {
		t.Errorf("forgotten: %s", got)
	}
}

// Ten years on nothing of somebody has to stay, whatever happened back then.
func TestNothingStaysForEver(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.day(2016, 3, 1)
	quote, part := o.agreed()
	o.send(part)
	do[any](o, "recordPayment", `{"ref":"document/`+num(part)+`","how":"cash"}`)
	id := one[int64](o, `SELECT partner FROM document WHERE id=?`, quote)
	last := do[DocumentView](o, "copyDocument", `{"id":`+num(quote)+`,"kind":"invoice"}`).Document.ID
	do[DocumentView](o, "updateDocument", `{"id":`+num(last)+`,"change":{"from":"2016-02-16"}}`)
	o.send(last)
	lost, back := o.invoice(cafe), o.invoice(cafe)
	do[Cancelled](o, "cancelInvoice", `{"id":`+num(back.ID)+`}`)
	o.day(2016, 5, 2)
	do[any](o, "sendReminder", `{"documents":[`+num(lost.ID)+`]}`)
	do[any](o, "writeOff", `{"id":`+num(lost.ID)+`}`)
	// They sold us something too, and paid something for us.
	bon, err := o.Files.Put(o.ctx, "Bon.png", strings.NewReader("\x89PNG\r\n\x1a\nBon"))
	if err != nil {
		t.Fatal(err)
	}
	bill := `{"number":"7","date":"2016-03-01","gross":50,"category":"goods",`
	do[ExpenseView](o, "createExpense", bill+`"supplier":{"name":"Café Lindgren"},"how":"transfer","iban":"`+known+`"}`)
	do[any](o, "savePartner", `{"id":`+num(id)+`,"change":{"staff":true,"ibans":["`+known+`"]}}`)
	do[ExpenseView](o, "createExpense", bill+`"supplier":{"name":"Baumarkt"},"how":"person","person":`+num(id)+`}`)
	if _, _, err := o.DB.Exec(o.ctx, `UPDATE expense SET file=?`, bon.ID); err != nil {
		t.Fatal(err)
	}
	do[any](o, "preparePayments", `{"refs":["expense/1","expense/2"]}`)
	do[MonthView](o, "handOverMonth", `{"month":"2016-03","self":true}`)
	o.day(2026, 3, 2)

	look := do[app.Forgetting](o, "lookAtForgetting", `{"ref":"partner/`+num(id)+`"}`)
	if len(look.Stays) != 0 {
		t.Errorf("stays %q", portions(look.Stays))
	}
	do[app.Forgetting](o, "forgetPerson", `{"ref":"partner/`+num(id)+`"}`)
	o.sound()
	for _, tbl := range []string{"document", "expense", "payment", "transfer", "reminder", "loss", "reply", "post", "link", "letter", "partner"} {
		if n := one[int](o, `SELECT count(*) FROM "`+tbl+`" WHERE '`+tbl+`'<>'partner' OR id=?`, id); n != 0 {
			t.Errorf("%d left in %s", n, tbl)
		}
	}
	if _, err := o.Files.Get(o.ctx, bon.ID); err == nil {
		t.Error("the receipt is still there")
	}
}

// portions are parts as a person reads them, with their last day.
func portions(l []app.Portion) (out []string) {
	for _, p := range l {
		out = append(out, strings.TrimSpace(noNBSP(words.Read(p.What, "en")+" "+p.Until)))
	}
	return out
}
