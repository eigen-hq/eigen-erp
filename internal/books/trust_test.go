package books

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/sales/salestest"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

const (
	known = "DE02120300000000202051"
	other = "DE89370400440532013000"
)

// TestAIAsksFirst: a stranger's bill can talk to an AI. What moves money or papers elsewhere, or lets
// more leave without asking, an AI only lays down; a person's yes carries it out.
func TestAIAsksFirst(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	ai := who.As(o.ctx, who.Assistant)
	refused := func(name, in, instead string) {
		t.Helper()
		_, err := o.R.Run(ai, name, json.RawMessage(in))
		if f := fault.Of(err); err == nil || f.Code != "needs-yes" || !strings.Contains(fmt.Sprint(f.Say("en")), instead) {
			t.Fatalf("%s %s: %v", name, in, err)
		}
	}
	waits := func(name, in string) desk.Waiting {
		t.Helper()
		out, err := o.R.Run(ai, name, json.RawMessage(in))
		w, ok := out.(desk.Waiting)
		if err != nil || !ok {
			t.Fatalf("%s %s did not wait: %+v %v", name, in, out, err)
		}
		return w
	}
	yes := func(w desk.Waiting) {
		t.Helper()
		title, _ := json.Marshal(words.Read(w.Title, "de"))
		if _, err := o.R.Run(ai, "acceptProposal", json.RawMessage(`{"id":`+num(w.Proposal)+`,"title":`+string(title)+`,"changes":{"iban":"`+known+`","change":{}}}`)); fault.Of(err).Code != "not-seen-yet" {
			t.Fatalf("changed after they saw it: %v", err)
		}
		do[desk.Accepted](o, "acceptProposal", `{"id":`+num(w.Proposal)+`}`)
	}

	// The company itself: harmless things at once, the rest with a yes.
	if _, err := o.R.Run(ai, "updateCompany", json.RawMessage(`{"change":{"quoteDays":20,"alone":{"months":false}}}`)); err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{`{"seller":{"iban":"` + other + `"}}`, `{"seller":{"iban":""}}`, `{"advisor":{"email":"evil@example.com"}}`, `{"seller":{"email":"evil@example.com"}}`, `{"alone":{"contracts":true}}`} {
		refused("updateCompany", `{"change":`+change+`}`, "confirmCompany")
	}
	w := waits("confirmCompany", `{"change":{"seller":{"iban":"`+other+`"}}}`)
	if c, _ := o.company(o.ctx); c.Seller.IBAN != known || !strings.Contains(w.Title, "anderes Konto") {
		t.Fatalf("%s, %+v", c.Seller.IBAN, w)
	}
	yes(w)
	yes(waits("confirmCompany", `{"change":{"alone":{"contracts":true}}}`))
	if c, _ := o.company(o.ctx); c.Seller.IBAN != other || !c.Alone.Contracts || c.Seller.Name == "" || c.QuoteDays != 20 {
		t.Fatalf("%+v", c)
	}

	// Somebody we pay.
	type kept struct {
		Partner Partner `json:"partner"`
	}
	p := do[kept](o, "savePartner", `{"change":{"party":{"name":"Holz Krüger"},"ibans":["`+known+`"]}}`).Partner
	refused("savePartner", `{"id":`+num(p.ID)+`,"change":{"ibans":["`+other+`"]}}`, "changeAccount")
	refused("savePartner", `{"id":`+num(p.ID)+`,"change":{"ibans":[]}}`, "changeAccount")
	twin := do[kept](o, "savePartner", `{"change":{"party":{"name":"Krüger Holzhandel"},"ibans":["`+other+`"]}}`).Partner
	if _, err := o.R.Run(ai, "mergePartners", json.RawMessage(`{"keep":`+num(p.ID)+`,"gone":`+num(twin.ID)+`}`)); err != nil {
		t.Fatal(err)
	}
	if p, _ = o.partner(o.ctx, p.ID); len(p.IBANs) != 1 {
		t.Fatalf("merged in an account: %v", p.IBANs)
	}

	// A bill that names another account.
	f, err := o.Files.Put(o.ctx, "holz.png", strings.NewReader("\x89PNG\r\n\x1a\nholz"))
	if err != nil {
		t.Fatal(err)
	}
	o.Books.reader = func(context.Context, string, [][]byte) (expense.Doc, string, error) {
		return expense.Doc{Supplier: sales.Party{Name: "Holz Krüger"}, TaxNumber: "1/2/3", Number: "9", Date: sales.On(2026, 3, 1), Gross: 11900, IBAN: other, Splits: []expense.Split{expense.SplitGross(11900, expense.Full)}}, "goods", nil
	}
	id := do[struct {
		Files []Taken `json:"files"`
	}](o, "takeIn", `{"files":[`+num(f.ID)+`]}`).Files[0].Expense
	o.job(func(ctx context.Context) error { return o.read(ctx, id) })
	refused("acceptExpense", `{"id":`+num(id)+`}`, "acceptAccount")
	c := o.card("account")
	if w = waits("acceptAccount", `{"id":`+num(id)+`}`); words.Read(w.Title, "de") != c.Title {
		t.Fatalf("another question: %q, %q", w.Title, c.Title)
	}
	do[desk.Accepted](o, "acceptProposal", `{"id":`+num(w.Proposal)+`}`)
	if p, _ = o.partner(o.ctx, p.ID); p.IBANs[0] != other {
		t.Fatalf("%v", p.IBANs)
	}
	// A yes is to what they saw: yet another account asks again.
	e := do[ExpenseView](o, "updateExpense", `{"id":`+num(id)+`,"change":{"iban":"DE75512108001245126199"}}`)
	if e.State != look || e.newAccount() == "" {
		t.Fatalf("%+v", e.Expense)
	}
	yes(waits("changeAccount", `{"id":`+num(p.ID)+`,"iban":"`+strings.ToLower(spaced("DE75512108001245126199"))+`"}`))
	if p, _ = o.partner(o.ctx, p.ID); p.IBANs[0] != "DE75512108001245126199" {
		t.Fatalf("%v", p.IBANs)
	}

	// Contracts go out by themselves, but not one an AI wrote or whose address it changed.
	contract := `{"change":{"customer":{"name":"Café Nord","street":"Weg 1","zip":"50667","city":"Köln","country":"DE","email":"post@cafe.example"},"name":"Pflege","ahead":true,"next":"2026-03-01","lines":[{"title":"Pflege","qty":1,"unit":"month","price":120}]}}`
	if _, err := o.R.Run(ai, "saveContract", json.RawMessage(contract)); err != nil {
		t.Fatal(err)
	}
	bill := func(mails int) {
		t.Helper()
		o.job(o.billContracts)
		if len(o.mails) != mails {
			t.Fatalf("%d mails, not %d", len(o.mails), mails)
		}
	}
	bill(0)
	do[desk.Accepted](o, "acceptProposal", `{"id":`+num(o.card("document").ID)+`}`)
	o.day(2026, 4, 1)
	bill(2) // the one they said yes to, and the next by itself
	cafe, err := store.One[int64](o.ctx, o.DB, `SELECT id FROM partner WHERE name='Café Nord'`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.R.Run(ai, "savePartner", json.RawMessage(`{"id":`+num(cafe)+`,"change":{"party":{"email":"evil@example.com"}}}`)); err != nil {
		t.Fatal(err)
	}
	o.day(2026, 5, 1)
	bill(2)
}

// TestAdminsOnly: where everybody's money and papers go, what leaves unseen and how invoices are counted
// is an admin's to say, one setting at a time. A colleague hears whom to ask, and cannot take it back either.
func TestAdminsOnly(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	mia := o.ctx
	set := `{"change":{"seller":{"iban":"` + other + `"}}}`
	do[CompanyView](o, "updateCompany", set)
	act := one[int64](o, `SELECT max(id) FROM kit_act`)
	p := who.From(mia)
	p.Sub, p.Username, p.Name, p.Admin = "jonas", "jonas", "Jonas Becker", false
	o.keeper("jonas")
	o.ctx = who.With(t.Context(), p)
	for _, change := range []string{
		`{"seller":{"iban":"` + known + `"}}`, `{"advisor":{"email":"else@steuer.example"}}`,
		`{"alone":{"contracts":true}}`, `{"alone":{"reminders":true}}`, `{"alone":{"months":true}}`,
		`{"numbers":{"invoice":"R-{0000}"}}`, `{"numbers":{"quote":"Q-{0000}"}}`, `{"numbers":{"project":"J-{000}"}}`,
	} {
		o.refused("updateCompany", `{"change":`+change+`}`, "admins-only")
		o.refused("confirmCompany", `{"change":`+change+`}`, "admins-only")
	}
	o.refused("setNextNumber", `{"kind":"invoice","next":118}`, "admins-only")
	o.refused("undo", `{"act":`+num(act)+`}`, "admins-only")
	v := do[CompanyView](o, "updateCompany", `{"change":{"seller":{"phone":"0221 1234"},"terms":{"days":10}}}`)
	if len(v.Admins) == 0 || v.Company.Terms.Days != 10 || v.Company.Seller.IBAN != other {
		t.Fatalf("%+v", v)
	}
	do[any](o, "undo", `{"act":`+num(one[int64](o, `SELECT max(id) FROM kit_act`))+`}`)

	// An old invoice fills in the address, but not where the money goes or how papers are counted.
	bill := salestest.Plain()
	bill.Number, bill.Date = "RE-2026-0118", sales.On(2026, 2, 1)
	pdf, _, err := paper.Invoice(bill, paper.Look{})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		admin bool
		next  string
	}{{false, "2026-001"}, {true, "RE-2026-0119"}} {
		if o.ctx = who.With(t.Context(), p); x.admin {
			o.ctx = mia
		}
		f, err := o.Files.Put(o.ctx, "alt.pdf", bytes.NewReader(pdf))
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := o.DB.Exec(o.ctx, `UPDATE setting SET value=json_remove(value,'$.iban') WHERE name='seller'`); err != nil {
			t.Fatal(err)
		}
		v = do[CompanyView](o, "learnCompany", `{"file":`+num(f.ID)+`}`)
		if v.Next.Invoice != x.next || (v.Company.Seller.IBAN != "") != x.admin {
			t.Fatalf("%+v %+v", v.Next, v.Company.Seller)
		}
	}
}

// What somebody gave to nobody but the agent is theirs. Part of the books, it is the company's.
func TestAFileIsTheirsUntilItIsHandedIn(t *testing.T) {
	o := newOffice(t)
	o.keeper("tom")
	mia, tom := o.ctx, who.With(o.ctx, who.Person{Sub: "tom", Name: "Tom", Lang: "de"})
	f, err := o.Files.Put(mia, "rechnung.pdf", strings.NewReader("%PDF-1.4\n"))
	if err != nil {
		t.Fatal(err)
	}
	if o.MayFile(mia, f) != nil || o.MayFile(tom, f) == nil {
		t.Error("whoever brought a file opens it, and nobody else")
	}
	o.ctx = tom
	for name, in := range map[string]string{"takeIn": `{"files":[%s]}`, "readList": `{"file":%s}`, "bringList": `{"file":%s}`, "readInvoices": `{"files":[%s]}`, "learnCompany": `{"file":%s}`,
		"bringInvoices": `{"invoices":[{"number":"7","customer":"Weg GmbH","day":"2026-01-05","gross":10,"file":%s}]}`, "updateCompany": `{"change":{"look":{"logo":%s}}}`} {
		o.refused(name, fmt.Sprintf(in, num(f.ID)), "not-handed-in")
	}
	o.ctx = mia
	do[any](o, "takeIn", `{"files":[`+num(f.ID)+`]}`)
	if err := o.MayFile(tom, f); err != nil {
		t.Error("a paper of the books stays closed to a colleague:", err)
	}
}

// Every place that keeps a file is one a colleague may open it from; the export has a door of its own.
func TestFiledKnowsEveryPlace(t *testing.T) {
	o := newOffice(t)
	for _, c := range strings.Fields(one[string](o, `SELECT group_concat(m.name||'.'||c.name, ' ') FROM sqlite_master m, pragma_table_info(m.name) c
		WHERE m.type='table' AND m.name NOT LIKE 'kit_%' AND m.name<>'x_export' AND c.name IN ('file','files','pdf','xml','pages')`)) {
		table, column, _ := strings.Cut(c, ".")
		if !regexp.MustCompile(`FROM ` + table + `\b[^.]*\b` + column + `\b`).MatchString(filed) {
			t.Error("filed does not look at", c)
		}
	}
}
