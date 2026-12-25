package books

import (
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/amount"
)

// A yes on the phone: what they took counts for the confirmation, the delivery note and the invoice.
func TestOrderAndDelivery(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	q := o.quote(theke)
	id := num(q.ID)
	o.refused("confirmOrder", `{"id":`+id+`}`, "no-order")
	o.refused("writeDelivery", `{"id":`+id+`}`, "nothing-to-deliver")
	o.refused("answerQuote", `{"id":`+id+`,"yes":true,"chosen":[1]}`, "input")
	v := do[DocumentView](o, "answerQuote", `{"id":`+id+`,"yes":true,"chosen":[3]}`)
	if v.Agreed == nil || v.Agreed.Net != 110010 || v.Gross != 119000 {
		t.Fatalf("%+v of %d", v.Agreed, v.Gross)
	}
	if len(o.cards()) != 0 {
		t.Fatal("nobody asked for confirmations yet")
	}
	x := do[OrderView](o, "getOrder", `{"id":`+id+`}`)
	if x.Page.Name != "Auftragsbestätigung zu Angebot "+q.Number || len(x.Page.Lines) != 2 || x.Page.Lines[1].No != "3" || x.Page.Total.Value != amount.Cents(130912).Text("de", "EUR") || !strings.Contains(x.Mail.Text, "1.309,12") {
		t.Fatalf("%+v", x)
	}
	sent := len(o.mails)
	v = do[DocumentView](o, "confirmOrder", `{"id":`+id+`}`)
	if len(o.mails) != sent+1 || len(o.mails[sent].Files) != 1 || len(v.Letters) != 1 || v.Letters[0].SentTo != q.SentTo {
		t.Fatalf("%+v", v.Letters)
	}
	o.refused("confirmOrder", `{"id":`+id+`}`, "confirmed-today")

	// All that is carried in, or just a part of it.
	v = do[DocumentView](o, "writeDelivery", `{"id":`+id+`}`)
	v = do[DocumentView](o, "writeDelivery", `{"id":`+id+`,"lines":[{"no":3,"qty":1}]}`)
	if len(v.Letters) != 3 || v.Letters[2].Kind != letterDelivery || !strings.HasPrefix(v.Letters[2].Name, "Lieferschein zu Angebot "+q.Number) {
		t.Fatalf("%+v", v.Letters)
	}
	o.refused("writeDelivery", `{"id":`+id+`,"lines":[{"no":9}]}`, "input")

	// The invoice bills the same, and the next yes finds its confirmation ready.
	if i := do[DocumentView](o, "billQuote", `{"id":`+id+`}`); i.Gross != 130912 {
		t.Fatal(i.Gross)
	}
	q = o.quote(theke)
	do[DocumentView](o, "answerQuote", `{"id":`+num(q.ID)+`,"yes":true}`)
	do[any](o, "acceptProposal", `{"id":`+num(o.card("order").ID)+`}`)
	if len(o.mails) != sent+3 {
		t.Fatal("the confirmation did not go out")
	}
}

// One person with a trade needs nothing but a tax number, and whoever says no quantity means one.
func TestOnlyATaxNumber(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	do[CompanyView](o, "updateCompany", `{"change":{"seller":{"name":"Mia Sommer","vatId":"","register":"","directors":""}}}`)
	d := do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"from":"2026-03-02","lines":[{"title":"Tisch","price":1000}]}`)
	if d.Document.Gross != 119000 || len(d.Gaps) != 0 {
		t.Fatalf("%s, %+v", d.Document.Gross.Decimal(), d.Gaps)
	}
	if d = do[DocumentView](o, "sendDocument", `{"id":`+num(d.Document.ID)+`}`); d.Document.State != open || len(o.mails) != 1 {
		t.Fatalf("%+v", d.Document)
	}
	// Into the EU without tax goes only with our own VAT ID, which is said before and not by the paper failing.
	d = do[DocumentView](o, "createDocument", `{"customer":{"name":"Atelier Lyon","street":"Rue 1","zip":"69001","city":"Lyon","country":"FR","vatId":"FR40303265045","email":"a@lyon.example"},"from":"2026-03-02","lines":[{"title":"Beratung","price":500},{"title":"Entwurf","price":300}]}`)
	if len(d.Gaps) != 1 || d.Gaps[0].Name != "seller-vat-id" {
		t.Fatalf("%+v", d.Gaps)
	}
	// An AI hears it too, before anybody is asked for a yes that would do nothing.
	if _, err := o.ai("sendDocument", `{"id":`+num(d.Document.ID)+`}`); err == nil || !strings.Contains(err.Error(), "Your VAT ID is missing") || one[int](o, `SELECT count(*) FROM proposal WHERE op='sendDocument'`) != 0 {
		t.Fatal(err)
	}
}
