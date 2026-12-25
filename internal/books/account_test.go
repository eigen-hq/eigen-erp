package books

import (
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/who"
)

const (
	was = "DE89370400440532013000"
	now = "NL91ABNA0417164300"
)

// steel is an office that owes a supplier, who gets another account while the bill is open.
func steel(t *testing.T) (o *office, id, partner int64) {
	o = newOffice(t)
	o.ctx = who.As(o.ctx, who.Page)
	e := o.owe("S-77", was)
	return o, e.ID, e.Partner
}

func (o *office) owe(number, iban string) ExpenseView {
	o.t.Helper()
	return do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Stahlbau Probe"},"number":"`+number+`","date":"2026-03-01","due":"2026-03-04","gross":1190,"category":"goods","how":"transfer","iban":"`+iban+`"}`)
}

// yes is a person's to what an AI asked for.
func (o *office) yes(name, in string) desk.Accepted {
	o.t.Helper()
	v, err := o.ai(name, in)
	if err != nil || v["waits"] != true {
		o.t.Fatalf("%s %s did not wait: %v %v", name, in, v, err)
	}
	return do[desk.Accepted](o, "acceptProposal", `{"id":`+num(int64(v["proposal"].(float64)))+`}`)
}

// pays checks that page, code and file send the money for a bill to one account.
func (o *office) pays(b Batch, expense int64, iban string) {
	o.t.Helper()
	if b.File == 0 {
		o.t.Fatal("no file for the bank")
	}
	_, raw, err := o.Files.Read(o.ctx, b.File)
	if err != nil {
		o.t.Fatal(err)
	}
	for _, p := range o.payablesNow() {
		if p.Ref == ref("expense", expense) && (p.IBAN != iban || p.Accounts != nil || p.Ready == "") {
			o.t.Errorf("the list says %+v, want %s", p, iban)
		}
	}
	for _, t := range b.Transfers {
		if t.Expense == expense {
			if lines := strings.Split(t.Code, "\n"); t.IBAN != iban || lines[6] != iban || strings.Count(string(raw), "<IBAN>"+iban+"</IBAN>") != 1 {
				o.t.Errorf("the transfer goes to %s, the code to %s, want %s; the file: %s", t.IBAN, lines[6], iban, raw)
			}
			return
		}
	}
	o.t.Errorf("no transfer for %d in %+v", expense, b.Transfers)
}

func (o *office) toPay(id int64) Payable {
	o.t.Helper()
	for _, p := range o.payablesNow() {
		if p.Ref == ref("expense", id) {
			return p
		}
	}
	o.t.Fatalf("expense %d is not to be paid", id)
	return Payable{}
}

func (o *office) batches() []Batch {
	o.t.Helper()
	return do[struct{ Batches []Batch }](o, "getPayments", `{}`).Batches
}

// A supplier has a new account, and a bill still names the old one: nothing goes anywhere until a person has
// said which one counts. We recommend the one a person confirmed last.
func TestTwoAccountsAreAsked(t *testing.T) {
	t.Parallel()
	for name, pick := range map[string]string{"the contact's": now, "the bill's": was} {
		t.Run(name, func(t *testing.T) {
			o, id, partner := steel(t)
			o.job(o.payDue)
			o.card("payments")
			o.yes("changeAccount", `{"id":`+num(partner)+`,"iban":"`+now+`"}`)

			p := o.toPay(id)
			if a := p.Accounts; p.IBAN != "" || a == nil || a.Since == "" || *a != (Accounts{Bill: was, Contact: now, Best: now, Since: a.Since, By: "Mia Sommer"}) {
				t.Fatalf("%+v %+v", p, p.Accounts)
			}
			o.refused("preparePayments", `{"refs":["expense/`+num(id)+`"]}`, "two-accounts")
			for _, c := range o.cards() {
				if c.Kind == "payments" {
					t.Errorf("the card about payments still pays it: %s", c.Input)
				}
			}
			c := o.card("chooseAccount")
			if !strings.Contains(string(c.Input), now) || !strings.Contains(c.Why, "S-77") || !strings.Contains(c.Why, "empfehle") {
				t.Fatalf("%s %s", c.Input, c.Why)
			}
			do[desk.Accepted](o, "acceptProposal", `{"id":`+num(c.ID)+`,"changes":{"iban":"`+pick+`"}}`)
			if p = o.toPay(id); p.IBAN != pick || p.Accounts != nil {
				t.Fatalf("%+v", p)
			}
			for _, c := range o.cards() {
				if c.Kind == "chooseAccount" {
					t.Error("asked once more")
				}
			}
			o.card("payments") // it is due, so it can go
			o.pays(do[Batch](o, "preparePayments", `{"refs":["expense/`+num(id)+`"]}`), id, pick)
			o.pays(o.batches()[0], id, pick)

			// The next bill with the old account is a question of its own.
			if e := o.owe("S-78", was); e.Pay == nil || e.Pay.Accounts == nil {
				t.Errorf("%+v", e.Pay)
			}
			if c := o.card("chooseAccount"); !strings.Contains(c.Why, "S-78") || strings.Contains(c.Why, "S-77") {
				t.Error(c.Why)
			}
		})
	}
}

// A transfer prepared before the account changed no longer counts, neither its code nor the file it is in.
func TestPreparedTransferAndAnotherAccount(t *testing.T) {
	t.Parallel()
	o, id, partner := steel(t)
	o.statement(sales.On(2026, 3, 1), 100000)
	other := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Lack Meier"},"number":"7","date":"2026-03-01","due":"2026-03-04","gross":50,"category":"goods","how":"transfer","iban":"`+third+`"}`)
	refs := `{"refs":["expense/` + num(id) + `","expense/` + num(other.ID) + `"]}`
	b := do[Batch](o, "preparePayments", refs)
	o.pays(b, id, was)
	o.pays(b, other.ID, third)
	do[Partner](o, "changeAccount", `{"id":`+num(partner)+`,"iban":"`+now+`"}`)

	l := o.batches()
	if len(l) != 1 || l[0].File != 0 || !l[0].Transfers[0].Stale || l[0].Transfers[0].Code != "" || l[0].Transfers[1].Stale || l[0].Transfers[1].Code == "" {
		t.Fatalf("%+v", l)
	}
	if p := o.toPay(id); p.Ready != "" || p.Stale != was || p.Accounts == nil {
		t.Fatalf("%+v", p)
	}
	if c := o.card("chooseAccount"); !strings.Contains(c.Why, "schon vorbereitet") {
		t.Error(c.Why)
	}
	// All of them together wait for the answer, and the one that is clear goes on alone.
	o.refused("preparePayments", refs, "two-accounts")
	do[struct{}](o, "sentPayments", `{"batch":`+num(b.Batch)+`}`)
	if !o.toPay(other.ID).Sent || o.toPay(id).Sent {
		t.Error("the one that no longer counts was noted as sent")
	}

	// Taken back, everything is as it was.
	act := one[int64](o, `SELECT max(id) FROM kit_act WHERE op='changeAccount'`)
	do[map[string]any](o, "undo", `{"act":`+num(act)+`}`)
	if p := o.toPay(id); p.IBAN != was || p.Ready == "" || p.Stale != "" || p.Accounts != nil {
		t.Errorf("%+v", p)
	}

	// They had sent it to the old account before: said so, nothing is asked or paid again.
	do[Partner](o, "changeAccount", `{"id":`+num(partner)+`,"iban":"`+now+`"}`)
	do[struct{}](o, "sentPayments", `{"batch":`+num(b.Batch)+`,"transfer":`+num(b.Transfers[0].ID)+`}`)
	if p := o.toPay(id); !p.Sent || p.IBAN != was || p.Accounts != nil {
		t.Errorf("%+v", p)
	}
	for _, c := range o.cards() {
		if c.Kind == "chooseAccount" {
			t.Error("asked about what is at the bank")
		}
	}
	o.refused("chooseAccount", `{"bills":[`+num(id)+`],"iban":"`+now+`"}`, "at-the-bank")
	o.refused("preparePayments", `{"refs":["expense/`+num(id)+`"]}`, "at-the-bank")
	o.statement(sales.On(2026, 3, 3), 0, bank.Entry{Day: sales.On(2026, 3, 3), Sum: -119000, Name: "Stahlbau Probe", IBAN: was, Ref: b.Transfers[0].Ref})
	if e := do[ExpenseView](o, "getExpense", `{"id":`+num(id)+`}`); e.Paid != 119000 {
		t.Errorf("%+v", e.Expense)
	}
}

// One yes prepares it, also for several bills at once, each to the account that was picked.
func TestPickAndPrepare(t *testing.T) {
	t.Parallel()
	o, id, partner := steel(t)
	two := o.owe("S-78", was).ID
	other := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Lack Meier"},"number":"7","date":"2026-03-01","due":"2026-03-04","gross":50,"category":"goods","how":"transfer","iban":"`+third+`"}`).ID
	do[Partner](o, "changeAccount", `{"id":`+num(partner)+`,"iban":"`+now+`"}`)
	if c := o.card("chooseAccount"); !strings.Contains(c.Why, "S-77, S-78") {
		t.Error(c.Why)
	}
	o.yes("chooseAccount", `{"bills":[`+num(id)+`,`+num(two)+`],"iban":"`+now+`","prepare":true}`)
	b := do[Batch](o, "preparePayments", `{"refs":["expense/`+num(id)+`","expense/`+num(other)+`"]}`)
	o.pays(b, id, now)
	o.pays(b, other, third)
	if l := o.batches(); len(l) != 2 || l[1].Transfers[0].Expense != two || l[1].Transfers[0].IBAN != now {
		t.Errorf("%+v", l)
	}

	// Yet another account later: what was picked was between two others.
	do[Partner](o, "changeAccount", `{"id":`+num(partner)+`,"iban":"`+third+`"}`)
	if p := o.toPay(id); p.Accounts == nil || p.Accounts.Contact != third || p.Stale != now {
		t.Errorf("%+v", p)
	}
	for _, x := range o.batches() {
		if x.File != 0 {
			t.Errorf("a file with an old account is still there: %+v", x)
		}
	}
	o.refused("chooseAccount", `{"bills":[`+num(id)+`],"iban":"`+now+`"}`, "another-account")
	o.refused("chooseAccount", `{"bills":[`+num(id)+`],"iban":""}`, "no-account")
}

// Who says "they have a new account, pay the open bill there too" is asked once.
func TestNewAccountAndItsBills(t *testing.T) {
	t.Parallel()
	o, id, partner := steel(t)
	two := o.owe("S-78", was).ID
	v, err := o.ai("changeAccount", `{"id":`+num(partner)+`,"iban":"`+now+`","bills":[`+num(id)+`]}`)
	if title, _ := v["title"].(string); err != nil || v["waits"] != true || !strings.Contains(noNBSP(title), "auch die offenen 1.190,00 €? NL91 ABNA 0417 1643 00") {
		t.Fatalf("%v %v", v, err)
	}
	o.yes("changeAccount", `{"id":`+num(partner)+`,"iban":"`+now+`","bills":[`+num(id)+`]}`)
	if p, q := o.toPay(id), o.toPay(two); p.IBAN != now || p.Accounts != nil || q.IBAN != "" || q.Accounts == nil {
		t.Errorf("%+v %+v", p, q)
	}
	if c := o.card("chooseAccount"); !strings.Contains(c.Why, "S-78") || strings.Contains(c.Why, "S-77") {
		t.Error(c.Why)
	}
	// One of somebody else's changes nothing at all.
	other := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Lack Meier"},"number":"7","date":"2026-03-01","gross":50,"category":"goods","how":"transfer","iban":"`+third+`"}`).ID
	o.refused("changeAccount", `{"id":`+num(partner)+`,"iban":"`+was+`","bills":[`+num(other)+`]}`, "another-account")
	if l := do[PartnerView](o, "getPartner", `{"id":`+num(partner)+`}`).Partner.IBANs; l[0] != now {
		t.Errorf("%v", l)
	}
}

// No AI decides it: not by picking, not by changing what the bill says, not by taking a person's answer back.
func TestNoAIPicksTheAccount(t *testing.T) {
	t.Parallel()
	o, id, partner := steel(t)
	do[Partner](o, "changeAccount", `{"id":`+num(partner)+`,"iban":"`+now+`"}`)
	for _, change := range []string{`{"iban":"` + now + `"}`, `{"iban":""}`, `{"supplier":{"name":"Lack Meier"}}`, `{"how":"card"}`} {
		if _, err := o.ai("updateExpense", `{"id":`+num(id)+`,"change":`+change+`}`); err == nil {
			t.Errorf("an AI got around the question with %s", change)
		}
	}
	if v, err := o.ai("chooseAccount", `{"bills":[`+num(id)+`],"iban":"`+was+`"}`); err != nil || v["waits"] != true || o.toPay(id).IBAN != "" {
		t.Fatalf("%v %v", v, err)
	}
	// Their own card stays while it asks the same, and is gone once it is answered elsewhere.
	o.job(o.payDue)
	if c := o.card("chooseAccount"); !strings.Contains(string(c.Input), was) {
		t.Errorf("%s", c.Input)
	}
	do[chosen](o, "chooseAccount", `{"bills":[`+num(id)+`],"iban":"`+now+`"}`)
	act := one[int64](o, `SELECT max(id) FROM kit_act WHERE op='chooseAccount'`)
	if _, err := o.ai("undo", `{"act":`+num(act)+`}`); err == nil {
		t.Error("an AI took a person's answer back")
	}
	if p := o.toPay(id); p.IBAN != now {
		t.Errorf("%+v", p)
	}
}

// An account nobody of us confirmed is not recommended.
func TestUnconfirmedAccountIsNotRecommended(t *testing.T) {
	t.Parallel()
	o, id, partner := steel(t)
	do[PartnerView](o, "savePartner", `{"id":`+num(partner)+`,"change":{"ibans":[]}}`)
	if _, err := o.ai("savePartner", `{"id":`+num(partner)+`,"change":{"ibans":["`+now+`"]}}`); err != nil {
		t.Fatal(err)
	}
	if p := o.toPay(id); p.IBAN != "" || p.Accounts == nil || p.Accounts.Best != "" {
		t.Fatalf("%+v %+v", p, p.Accounts)
	}
	c := o.card("chooseAccount")
	if strings.Contains(c.Why, "empfehle") {
		t.Error(c.Why)
	}
	o.refused("acceptProposal", `{"id":`+num(c.ID)+`}`, "no-account")
}

// Money a colleague laid out has one account only. When it changes, what was prepared is made out anew.
func TestColleagueWithAnotherAccount(t *testing.T) {
	t.Parallel()
	o, _, _ := steel(t)
	jonas := do[struct{ Partner Partner }](o, "savePartner", `{"change":{"party":{"name":"Jonas Becker"},"staff":true,"ibans":["`+third+`"]}}`).Partner.ID
	e := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Baumarkt"},"date":"2026-03-01","gross":20,"category":"goods","how":"person","person":`+num(jonas)+`}`)
	in := `{"refs":["expense/` + num(e.ID) + `"]}`
	do[Batch](o, "preparePayments", in)
	do[Partner](o, "changeAccount", `{"id":`+num(jonas)+`,"iban":"`+now+`"}`)
	if p := o.toPay(e.ID); p.Ready != "" || p.Stale != third || p.IBAN != now || p.Accounts != nil {
		t.Errorf("%+v", p)
	}
	o.pays(do[Batch](o, "preparePayments", in), e.ID, now)
}
