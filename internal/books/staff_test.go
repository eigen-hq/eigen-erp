package books

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/attack"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/scan"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// as does something as somebody who is no admin.
func (o *office) as(sub, name string, f func()) {
	o.t.Helper()
	was := o.ctx
	defer func() { o.ctx = was }()
	o.ctx = who.With(o.t.Context(), who.Person{Sub: sub, Username: sub, Name: name, Email: sub + "@sommer.example", Lang: "de", Via: who.Page})
	f()
}

func (o *office) mineNow() Mine {
	o.t.Helper()
	return do[Mine](o, "listMine", `{}`)
}

// photo puts in a picture; another grey is another picture.
func (o *office) photo(grey uint8) string {
	o.t.Helper()
	m := image.NewGray(image.Rect(0, 0, 40, 40))
	for i := range m.Pix {
		m.Pix[i] = grey
	}
	var b bytes.Buffer
	_ = png.Encode(&b, m)
	f, err := o.Files.Put(o.ctx, "bon.png", &b)
	if err != nil {
		o.t.Fatal(err)
	}
	return num(f.ID)
}

type gaveIn struct {
	Receipts []Own
	Known    int
}

// The way of a receipt somebody paid for the company: handed in, read, paid back, and where a keeper is asked.
func TestOwnReceipts(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.statement(sales.On(2026, 3, 1), 500000)
	says := expense.Doc{Supplier: sales.Party{Name: "Bauhaus Köln"}, Number: "4711", Date: sales.On(2026, 3, 1), Text: "Schrauben", Gross: 1190, Splits: []expense.Split{{Tax: expense.Full, Net: 1000, Vat: 190}}, Paid: true}
	o.reader = func(context.Context, string, [][]byte) (expense.Doc, string, error) {
		if says.Gross == 0 {
			return says, "", fault.New(422, "model-unfit", "x", "x")
		}
		return says, "goods", nil
	}
	jonas := func(f func()) { t.Helper(); o.as("jonas", "Jonas Becker", f) }

	// Read without anything odd it comes back with the next transfer, once we know where to.
	jonas(func() {
		if h := do[gaveIn](o, "handIn", `{"files":[`+o.photo(1)+`]}`); len(h.Receipts) != 1 || h.Receipts[0].State != "reading" {
			t.Fatalf("%+v", h)
		}
		o.readAll()
		m := o.mineNow()
		if r := m.Receipts[0]; r.State != "open" || r.Shop != "Bauhaus Köln" || m.Back != 1190 || !r.Free || !strings.Contains(r.Says, "Konto") {
			t.Errorf("%+v", m)
		}
		if w, err := o.Waiting(o.ctx); err != nil || len(w) != 1 || w[0].Ref != "mine/account" {
			t.Errorf("%+v %v", w, err)
		}
		o.refused("setMyAccount", `{"iban":"DE001"}`, "bad-iban")
		do[any](o, "setMyAccount", `{"iban":"`+other+`"}`)
		if m := o.mineNow(); m.IBAN != other {
			t.Errorf("%+v", m)
		}
	})
	if l := o.payablesNow(); len(l) != 1 || l[0].IBAN != other || l[0].Name != "Jonas Becker" || l[0].Sum != 1190 {
		t.Fatalf("%+v", l)
	}
	if v := do[ExpenseView](o, "getExpense", `{"id":`+num(o.lastBill().ID)+`}`); v.From != "Jonas Becker" || v.State != fine {
		t.Errorf("%+v", v)
	}
	do[Batch](o, "preparePayments", `{"refs":["`+o.payablesNow()[0].Ref+`"]}`)
	jonas(func() {
		r := o.mineNow().Receipts[0]
		if r.State != "sent" || r.Free {
			t.Errorf("%+v", r)
		}
		o.refused("withdrawMine", `{"id":`+num(r.ID)+`}`, "dealt-with")
		o.refused("changeMine", `{"id":`+num(r.ID)+`,"change":{"gross":500}}`, "dealt-with")
	})
	o.statement(sales.On(2026, 3, 2), 498810, bank.Entry{Day: sales.On(2026, 3, 2), Sum: -1190, Name: "Jonas Becker", IBAN: other, Text: "4711"})
	jonas(func() {
		if m := o.mineNow(); m.Back != 0 || m.Receipts[0].State != "back" || !strings.Contains(m.Receipts[0].Says, "02.03.2026") {
			t.Errorf("%+v", m)
		}
	})

	// What nobody could read they type in, and a keeper looks at it before money goes out. So with what has no paper.
	says = expense.Doc{}
	jonas(func() {
		do[gaveIn](o, "handIn", `{"files":[`+o.photo(2)+`]}`)
		o.readAll()
		r := o.mineNow().Receipts[0]
		if r.State != "ask" || !slices.Equal(r.Asks, []string{"gross", "date"}) {
			t.Fatalf("%+v", r)
		}
	})
	if len(o.cards()) != 0 || o.lastBill().Asked == "" {
		t.Error("those who keep the books are asked what only Jonas knows")
	}
	o.now = o.now.Add(4 * 24 * time.Hour)
	o.job(o.askInstead)
	if len(o.cards()) != 1 || o.lastBill().Asked != "" {
		t.Error("nobody is asked when Jonas says nothing")
	}
	o.now = o.now.Add(-4 * 24 * time.Hour)
	jonas(func() {
		r := o.mineNow().Receipts[0]
		r = do[Own](o, "changeMine", `{"id":`+num(r.ID)+`,"change":{"gross":20,"date":"2026-03-01","shop":"Tankstelle Nord","text":"Diesel"}}`)
		if m := o.mineNow(); r.State != "check" || m.Checking != 2000 || m.Back != 0 {
			t.Errorf("%+v", m)
		}
		o.refused("handIn", `{"gross":4}`, "input")
		do[gaveIn](o, "handIn", `{"gross":4,"date":"2026-03-02","text":"Parkuhr"}`)
	})
	if n := one[int](o, `SELECT count(*) FROM partner WHERE name='Tankstelle Nord'`); n != 0 {
		t.Error("a supplier is there before anybody looked")
	}
	if len(o.payablesNow()) != 0 {
		t.Errorf("%+v", o.payablesNow())
	}
	for _, c := range o.cards() {
		if c.Op == "acceptExpense" {
			if !strings.Contains(c.Title, "Jonas Becker") {
				t.Errorf("%+v", c)
			}
			do[any](o, "acceptProposal", `{"id":`+num(c.ID)+`}`)
		}
	}
	if l := o.payablesNow(); len(l) != 2 || one[int](o, `SELECT count(*) FROM partner WHERE name='Tankstelle Nord'`) != 1 {
		t.Errorf("%+v", l)
	}

	// What a meal was about they can still say when the money is back.
	says = expense.Doc{Supplier: sales.Party{Name: "Da Enzo"}, Number: "7", Date: sales.On(2026, 3, 1), Text: "Essen", Gross: 4000, Splits: []expense.Split{{Category: expense.Entertainment, Tax: expense.Full, Net: 3361, Vat: 639}}, Paid: true}
	jonas(func() {
		do[gaveIn](o, "handIn", `{"files":[`+o.photo(4)+`]}`)
		o.readAll()
		m := o.mineNow()
		if r := m.Receipts[0]; r.State != "ask" || !slices.Equal(r.Asks, []string{"occasion", "guests"}) || m.Back != 6400 {
			t.Fatalf("%+v", m)
		}
	})
	if w, err := o.Waiting(o.ctx); err != nil || slices.ContainsFunc(w, func(x app.Waiting) bool { return strings.Contains(x.Title, "Enzo") }) {
		t.Errorf("%+v %v", w, err)
	}
	id := num(o.lastBill().ID)
	do[any](o, "recordPayment", `{"ref":"expense/`+id+`","sum":40,"day":"2026-03-02","how":"cash"}`)
	jonas(func() {
		o.refused("changeMine", `{"id":`+id+`,"change":{"gross":50}}`, "dealt-with")
		if r := do[Own](o, "changeMine", `{"id":`+id+`,"change":{"occasion":"Neue Theke","guests":"Anna Lindgren, Jonas Becker"}}`); r.State != "back" || len(r.Asks) != 0 {
			t.Errorf("%+v", r)
		}
	})

	// Paid by the company nothing comes back. Withdrawn it is gone, turned down they learn it.
	says = expense.Doc{Supplier: sales.Party{Name: "Rewe"}, Number: "1", Date: sales.On(2026, 3, 1), Text: "Kaffee", Gross: 500, Splits: []expense.Split{{Tax: expense.Full, Net: 420, Vat: 80}}, Paid: true}
	jonas(func() {
		do[gaveIn](o, "handIn", `{"files":[`+o.photo(3)+`],"paid":"company"}`)
		o.readAll()
		m := o.mineNow()
		if m.Receipts[0].State != "done" || m.Receipts[0].Paid != "company" || m.Back != 2400 {
			t.Errorf("%+v", m)
		}
		do[any](o, "withdrawMine", `{"id":`+num(m.Receipts[0].ID)+`}`)
		if got := len(o.mineNow().Receipts); got != 4 {
			t.Errorf("%d are left", got)
		}
		do[any](o, "undo", `{"act":`+num(one[int64](o, `SELECT max(id) FROM kit_act WHERE op='withdrawMine'`))+`}`)
		if got := len(o.mineNow().Receipts); got != 5 {
			t.Errorf("%d are left after taking it back", got)
		}
	})
	do[any](o, "discardExpense", `{"id":`+num(o.lastBill().ID)+`,"reason":"Das war privat."}`)
	jonas(func() {
		if r := o.mineNow().Receipts[0]; r.State != "refused" || r.Note != "Das war privat." || r.Free {
			t.Errorf("%+v", r)
		}
	})
}

// Where there was no receipt we write the paper ourselves: it says so, and no tax in it comes back,
// whoever corrects it later. When the receipt turns up after all, somebody looks before it is paid twice.
func TestNoReceipt(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	o.reader = func(context.Context, string, [][]byte) (expense.Doc, string, error) {
		return expense.Doc{Supplier: sales.Party{Name: "Parkhaus Dom"}, Number: "1", Date: sales.On(2026, 3, 1), Text: "Parken", Gross: 450, Splits: []expense.Split{{Tax: expense.Full, Net: 378, Vat: 72}}, Paid: true}, "car", nil
	}
	o.as("jonas", "Jonas Becker", func() {
		r := do[gaveIn](o, "handIn", `{"gross":4.5,"date":"2026-03-01","text":"Parkuhr am Dom"}`).Receipts[0]
		if !r.NoReceipt || r.State != "check" || len(r.Pages) != 1 {
			t.Errorf("%+v", r)
		}
	})
	paper := func() string {
		_, raw, err := o.Files.Read(o.ctx, o.lastBill().File)
		if err != nil {
			t.Fatal(err)
		}
		p, err := scan.Read(o.ctx, raw, false)
		if err != nil {
			t.Fatal(err)
		}
		return p.Text
	}
	for _, w := range []string{"Eigenbeleg", "Parkuhr am Dom", "01.03.2026", "4,50 €", "Jonas Becker", "keinen Beleg"} {
		if got := paper(); !strings.Contains(got, w) {
			t.Errorf("%q is missing in %s", w, got)
		}
	}
	id := num(o.lastBill().ID)
	if c := o.card("expense"); !strings.Contains(c.Title, "Jonas Becker möchte "+amount.Cents(450).Text("de", "EUR")+" zurück: Parkuhr am Dom") || !strings.Contains(c.Why, "Eigenbeleg") {
		t.Errorf("%+v", c)
	}
	e := do[ExpenseView](o, "updateExpense", `{"id":`+id+`,"change":{"gross":5,"tax":"19"}}`)
	if s := e.Doc.Splits; len(s) != 1 || s[0].Vat != 0 || s[0].Net != 500 || s[0].Category != "car" || e.State != fine || !strings.Contains(paper(), "5,00 €") {
		t.Errorf("%+v", e)
	}
	do[ExpenseView](o, "updateExpense", `{"id":`+id+`,"change":{"gross":4.5}}`)
	o.as("jonas", "Jonas Becker", func() {
		do[gaveIn](o, "handIn", `{"files":[`+o.photo(1)+`]}`)
	})
	o.readAll()
	if e := o.lastBill(); e.State != look || !e.asks(expense.Twin) || len(o.payablesNow()) != 1 {
		t.Errorf("%+v", e)
	}
	if why := o.card("expense").Why; !strings.Contains(why, "für diesen Tag schon einmal: Parkuhr am Dom, "+amount.Cents(450).Text("de", "EUR")) {
		t.Errorf("%q", why)
	}
}

// A trip of their own is worked out at once and waits for a keeper; what a keeper enters for them they see too.
func TestOwnTrips(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	do[ExpenseView](o, "createTrip", `{"name":"Jonas Becker","where":"Bonn","purpose":"Weber","from":"2026-02-02","vehicle":"car","km":64}`)
	old := one[int64](o, `SELECT person FROM expense`)
	o.as("jonas", "Jonas Becker", func() {
		if m := o.mineNow(); len(m.Receipts) != 0 {
			t.Fatalf("a name alone shows trips of somebody: %+v", m)
		}
		if v := do[OwnTrip](o, "previewMyTrip", `{"where":"Ulm","from":"2026-02-03","until":"2026-02-04"}`); v.Total != 2800 {
			t.Errorf("%+v", v)
		}
		r := do[Own](o, "saveMyTrip", `{"change":{"where":"Ulm","purpose":"Messe","from":"2026-02-03","until":"2026-02-04"}}`)
		if r.State != "check" || r.Gross != 2800 || len(r.Pages) != 1 {
			t.Errorf("%+v", r)
		}
		if r = do[Own](o, "saveMyTrip", `{"id":`+num(r.ID)+`,"change":{"vehicle":"car","km":100}}`); r.Gross != 5800 || r.Trip.Where != "Ulm" || r.State != "check" {
			t.Errorf("%+v", r)
		}
		o.refused("changeMine", `{"id":`+num(r.ID)+`,"change":{"gross":900}}`, "is-trip")
	})
	// The contact of that name was entered by hand: a keeper says that it is the same person.
	c := o.card("same")
	do[any](o, "acceptProposal", `{"id":`+num(c.ID)+`}`)
	if one[string](o, `SELECT sub FROM partner WHERE id=?`, old) != "jonas" {
		t.Error("the sign-in did not move along")
	}
	o.as("jonas", "Jonas Becker", func() {
		if m := o.mineNow(); len(m.Receipts) != 2 || m.Back != 1920 || m.Checking != 5800 {
			t.Errorf("%+v", m)
		}
	})
	// A keeper who changes it has looked at it.
	if v := do[ExpenseView](o, "updateTrip", `{"id":`+num(o.lastBill().ID)+`,"change":{"km":90}}`); v.State != fine || v.Gross != 5500 {
		t.Errorf("%s %d %+v", v.State, v.Gross, v.Findings)
	}
}

// Who may look sees all of the books and changes nothing: over the page, their own assistant and the app's
// agent, with every operation there is. Only an admin says so, and the tax advisor is asked about once.
func TestWhoOnlyLooks(t *testing.T) {
	t.Parallel()
	var b *Books
	person := func(sub, name, mail string, groups ...string) who.Person {
		return who.Person{Sub: sub, Username: sub, Name: name, Email: mail, Groups: groups}
	}
	z := attack.New(t, App("ERP", "0", fstest.MapFS{"index.html": {Data: []byte("<html>page")}}, func(x *Books) {
		b = x
		b.Now = func() time.Time { return time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC) }
	}), person("mia", "Mia Sommer", "mia@sommer.example", "cell-admins"), person("aylin", "Aylin Demir", "aylin@sommer.example"),
		person("carla", "Carla Neumann", "carla@neumann-steuer.example"), person("uwe", "Uwe Neumann", "uwe@neumann-steuer.example"), person("jonas", "Jonas Becker", "jonas@gmx.de"))
	type m = map[string]any
	mia, aylin, carla := z.Page("mia"), z.Page("aylin"), z.Page("carla")
	for _, c := range []*attack.Caller{mia, aylin, carla, z.Page("uwe"), z.Page("jonas")} {
		c.Must("getMe", nil, nil)
	}
	ctx := context.Background()
	one := func(q string) string {
		t.Helper()
		v, err := store.One[string](ctx, b.DB, q)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	mia.Must("updateCompany", m{"change": m{"seller": m{"name": "Tischlerei Sommer GmbH", "street": "Werkstraße 3", "zip": "50667", "city": "Köln", "country": "DE", "taxNumber": "214/5678/0123", "iban": known, "email": "buero@sommer.example"}, "online": m{"links": "on"}}}, nil)
	mia.Must("setAccess", m{"person": "aylin", "may": "change"}, nil)
	mia.Must("createDocument", m{"kind": "quote", "customer": m{"name": "Café Lindgren", "street": "Weg 1", "zip": "50667", "city": "Köln", "email": "anna@lindgren.example"}, "from": "2026-02-01", "lines": []m{{"title": "Theke", "price": 1000}}}, nil)
	mia.Must("issueDocument", m{"id": 1}, nil)
	mia.Must("openLink", m{"id": 1}, nil)
	page := b.token(1, 1)
	if _, raw := mia.Call("getDocument", m{"id": 1}); !bytes.Contains(raw, []byte(page)) {
		t.Fatalf("no customer's page to be kept from anybody: %.300s", raw)
	}
	if _, err := b.DB.Insert(ctx, "post", store.Set{"ref": "document/1", "kind": "paper", "name": "Café Lindgren", "sent_to": "anna@lindgren.example", "subject": "Angebot", "text": "Hier annehmen: https://erp.sommer.example/p/" + page + "\n\nViele Grüße", "at": "2026-03-01T09:00:00Z", "mail": "<a@b>"}); err != nil {
		t.Fatal(err)
	}

	// Nobody is asked about before there is a tax advisor. Then once about each of the office, and only admins.
	cards := func() string {
		return one(`SELECT coalesce(group_concat(ref),'') FROM (SELECT ref FROM proposal WHERE kind='access' AND state='open' ORDER BY ref)`)
	}
	look := func() {
		t.Helper()
		if err := b.advisorCame(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if look(); cards() != "" {
		t.Errorf("asked about %s", cards())
	}
	mia.Must("updateCompany", m{"change": m{"advisor": m{"email": "kanzlei@neumann-steuer.example"}}}, nil)
	if look(); cards() != "access/carla,access/uwe" {
		t.Errorf("asked about %q", cards())
	}
	card := one(`SELECT id FROM proposal WHERE ref='access/carla'`)
	if n, raw := aylin.Call("acceptProposal", m{"id": card}); n == 200 {
		t.Errorf("somebody who is no admin lets others in: %s", raw)
	}
	if n, _ := carla.Call("getDocument", m{"id": 1}); n == 200 {
		t.Error("Carla sees the books before anybody said yes")
	}
	var id int64
	fmt.Sscan(card, &id)
	mia.Must("acceptProposal", m{"id": id}, nil)
	mia.Must("setAccess", m{"person": "uwe", "may": "own"}, nil)
	if look(); cards() != "" {
		t.Errorf("asked again about %q", cards())
	}

	acts := one(`SELECT count(*) FROM kit_act WHERE op NOT IN ('exportMe')`)
	for _, c := range []*attack.Caller{carla, z.Assistant("carla")} {
		for _, o := range b.R.All() {
			n, raw := c.Call(o.Name, m{"id": 1})
			switch {
			case bytes.Contains(raw, []byte(page)):
				t.Errorf("%s tells the address where one answers as the customer: %.200s", o.Name, raw)
			case slices.Contains(lookOps, o.Name):
				if bytes.Contains(raw, []byte("looks-only")) || bytes.Contains(raw, []byte("keepers-only")) {
					t.Errorf("%s is closed: %d %.200s", o.Name, n, raw)
				}
				if o.Kind != op.Read && !slices.Contains([]string{"say", "stopTalk", "exportMe"}, o.Name) {
					t.Errorf("%s changes something", o.Name)
				}
			case n == 200 || !bytes.Contains(raw, []byte("looks-only")) && !bytes.Contains(raw, []byte("admins-only")) && !bytes.Contains(raw, []byte("unknown tool")):
				t.Errorf("%s is not closed: %d %.200s", o.Name, n, raw)
			}
		}
	}
	for i := range 30 {
		if n, raw := carla.Call("undo", m{"act": i + 1}); n == 200 {
			t.Errorf("undo %d gets through: %s", i+1, raw)
		}
	}
	if now := one(`SELECT count(*) FROM kit_act WHERE op NOT IN ('exportMe')`); now != acts {
		t.Errorf("%s acts instead of %s", now, acts)
	}
	for name, in := range map[string]m{"getDocument": {"id": 1}, "listMonths": {}, "listEntries": {}, "getYear": {}, "listExpenses": {}, "getMonth": {"month": "2026-02"}} {
		if n, raw := carla.Call(name, in); n != 200 {
			t.Errorf("%s: %d %.200s", name, n, raw)
		}
	}
	for path, want := range map[string]int{"/api/table/exportList.csv?in={\"list\":\"sales\"}": 200, "/api/export/1": 403} {
		if n, raw := carla.Get(path); n != want {
			t.Errorf("%s: %d %.200s", path, n, raw)
		}
	}
	// What waits is done by those who keep the books; nobody else has a part in it.
	if n, raw := carla.Call("listWaiting", m{}); n != 200 || bytes.Contains(raw, []byte("Lindgren")) {
		t.Errorf("%d %.200s", n, raw)
	}
	carla.Say(0, "Schreib eine Rechnung")
	heard := []byte(z.Model.Heard[len(z.Model.Heard)-1].Raw)
	if bytes.Contains(heard, []byte("createDocument")) || !bytes.Contains(heard, []byte(`"getDocument"`)) || !bytes.Contains(heard, []byte("change nothing")) {
		t.Errorf("the agent of somebody who only looks: %.300s", heard)
	}

	// Who gives rights is a person, also by the way back.
	mia.Must("setAccess", m{"person": "carla", "may": "own"}, nil)
	last := one(`SELECT max(id) FROM kit_act`)
	fmt.Sscan(last, &id)
	if n, raw := z.Assistant("mia").Call("undo", m{"act": id}); n == 200 && !bytes.Contains(raw, []byte("person-undoes")) {
		t.Errorf("an AI lets somebody in again: %d %.300s", n, raw)
	}
	if n, _ := carla.Call("getDocument", m{"id": 1}); n == 200 {
		t.Error("Carla still sees the books")
	}
	mia.Must("undo", m{"act": id}, nil)
	if n, raw := carla.Call("getDocument", m{"id": 1}); n != 200 {
		t.Errorf("%d %.200s", n, raw)
	}
	for in, want := range map[string]string{`{"person":"mia","may":"look"}`: "runs-the-cell", `{"person":"Neumann","may":"look"}`: "no-such-person"} {
		if n, raw := mia.Call("setAccess", json.RawMessage(in)); n == 200 || !bytes.Contains(raw, []byte(want)) {
			t.Errorf("%s: %d %.200s", in, n, raw)
		}
	}
}

// The tax advisor was let in from outside, the invitation said done, and in the app she found an empty page for
// receipts of her own until somebody asked again. Who comes from outside looks at the books from the start and
// changes nothing, until an admin says something else.
func TestFromOutsideOneLooks(t *testing.T) {
	t.Parallel()
	var b *Books
	person := func(sub, name, mail string, groups ...string) who.Person {
		return who.Person{Sub: sub, Username: sub, Name: name, Email: mail, Groups: groups}
	}
	z := attack.New(t, App("ERP", "0", fstest.MapFS{"index.html": {Data: []byte("<html>page")}}, func(x *Books) { b = x }),
		person("mia", "Mia Sommer", "mia@sommer.example", "cell-admins"), person("carla", "Carla Neumann", "carla@neumann-steuer.example", "cell-guests"),
		person("jonas", "Jonas Becker", "jonas@sommer.example"), person("lena", "Lena Wolf", "lena@sommer.example"))
	type m = map[string]any
	mia, carla, jonas, lena := z.Page("mia"), z.Page("carla"), z.Page("jonas"), z.Page("lena")
	mia.Must("updateCompany", m{"change": m{"advisor": m{"email": "carla@neumann-steuer.example"}}}, nil)
	mia.Must("createDocument", m{"customer": m{"name": "Café Lindgren"}, "from": "2026-02-01", "lines": []m{{"title": "Theke", "price": 1000}}}, nil)
	sees := func(c *attack.Caller, what string, want bool) {
		t.Helper()
		if n, raw := c.Call("getDocument", m{"id": 1}); (n == 200) != want {
			t.Errorf("%s: %d %.200s", what, n, raw)
		}
	}
	keeps := func(c *attack.Caller, what string, want bool) {
		t.Helper()
		if n, raw := c.Call("updateDocument", m{"id": 1, "change": m{"title": what}}); (n == 200) != want {
			t.Errorf("%s: %d %.200s", what, n, raw)
		}
	}
	for _, c := range []*attack.Caller{carla, z.Assistant("carla")} {
		sees(c, "from outside", true)
		keeps(c, "from outside", false)
		if n, _ := c.Call("setAccess", m{"person": "carla", "may": "change"}); n == 200 {
			t.Error("Carla gives herself more")
		}
	}
	// It is the tax advisor's address, and still there is nothing left to ask.
	if err := b.advisorCame(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n, err := store.One[int](t.Context(), b.DB, `SELECT count(*) FROM proposal WHERE kind='access'`); err != nil || n != 0 {
		t.Errorf("%d questions, %v", n, err)
	}
	var l keepersOut
	mia.Must("listKeepers", nil, &l)
	if i := slices.IndexFunc(l.People, func(k Keeper) bool { return k.Sub == "carla" }); i < 0 || !l.People[i].Looks || !l.People[i].Guest || l.People[i].Keeps {
		t.Errorf("%+v", l.People)
	}
	// What an admin says counts more, either way.
	mia.Must("setAccess", m{"person": "carla", "may": "own"}, nil)
	sees(carla, "taken out", false)
	mia.Must("setAccess", m{"person": "carla", "may": "change"}, nil)
	keeps(carla, "helps out", true)

	// Jonas and Lena work here. They leave and are from outside for a while: Jonas still waits for his money, and
	// that opens no books. Nor does a day on which somebody from outside works here.
	jonas.Must("handIn", m{"gross": 12, "date": "2026-02-01", "shop": "Parkhaus", "text": "Parken bei Lindgren"}, nil)
	sees(jonas, "works here", false)
	z.Identity.Set(person("jonas", "Jonas Becker", "jonas@sommer.example", "cell-guests"))
	sees(z.Page("jonas"), "worked here", false)
	sees(lena, "works here", false)
	z.Identity.Set(person("lena", "Lena Wolf", "lena@sommer.example", "cell-guests"))
	sees(z.Page("lena"), "from outside now", true)
	z.Identity.Set(person("lena", "Lena Wolf", "lena@sommer.example"))
	sees(z.Page("lena"), "works here again", false)

	// Taking back what he handed in does not make him somebody who never did.
	last, err := store.One[int64](t.Context(), b.DB, `SELECT max(id) FROM kit_act WHERE op='handIn'`)
	if err != nil {
		t.Fatal(err)
	}
	z.Page("jonas").Must("undo", m{"act": last}, nil)
	sees(z.Page("jonas"), "took his receipt back", false)
}

// What the admins said, or are still asked, stands above where somebody comes from. And what the app does not
// know for sure opens nothing.
func TestFromOutsideIsNoWayAroundANo(t *testing.T) {
	t.Parallel()
	var b *Books
	person := func(sub string, groups ...string) who.Person {
		return who.Person{Sub: sub, Username: sub, Name: strings.ToUpper(sub[:1]) + sub[1:], Email: sub + "@kanzlei.example", Groups: groups}
	}
	z := attack.New(t, App("ERP", "0", fstest.MapFS{"index.html": {Data: []byte("<html>page")}}, func(x *Books) { b = x }),
		who.Person{Sub: "mia", Username: "mia", Name: "Mia", Email: "mia@sommer.example", Groups: []string{"cell-admins"}}, person("carla"), person("uwe"), person("tom"), person("ute"))
	type m = map[string]any
	mia := z.Page("mia")
	mia.Must("updateCompany", m{"change": m{"advisor": m{"email": "carla@kanzlei.example"}}}, nil)
	mia.Must("createDocument", m{"customer": m{"name": "Café Lindgren"}, "from": "2026-02-01", "lines": []m{{"title": "Theke", "price": 1000}}}, nil)
	sees := func(c *attack.Caller) bool { n, _ := c.Call("getDocument", m{"id": 1}); return n == 200 }

	// Carla and Uwe came as if they worked here, and the admins are asked. No to Carla, no answer about Uwe.
	z.Page("carla").Must("getMe", nil, nil)
	z.Page("uwe").Must("getMe", nil, nil)
	if err := b.advisorCame(t.Context()); err != nil {
		t.Fatal(err)
	}
	id, err := store.One[int64](t.Context(), b.DB, `SELECT id FROM proposal WHERE ref='access/carla' AND state='open'`)
	if err != nil {
		t.Fatal(err)
	}
	mia.Must("declineProposal", m{"id": id}, nil)
	for _, sub := range []string{"carla", "uwe"} {
		z.Identity.Set(person(sub, "cell-guests"))
		if sees(z.Page(sub)) {
			t.Errorf("%s sees the books without a yes", sub)
		}
	}
	// A trip somebody else entered for Tom, by his address: it is his, and he waits for the money.
	mia.Must("savePartner", m{"change": m{"party": m{"name": "Tom", "email": "tom@kanzlei.example"}, "staff": true}}, nil)
	z.Identity.Set(person("tom", "cell-guests"))
	if sees(z.Page("tom")) {
		t.Error("Tom, who worked here, sees the books")
	}
	// Ute is known by name only, until she signs in here: what the admins read on the list is what is.
	z.Identity.Set(person("ute", "cell-guests"))
	z.Nobody().Do("POST", "/scim/v2/Users", strings.NewReader(`{"externalId":"ute","userName":"ute@kanzlei.example","displayName":"Ute","active":true}`), map[string]string{"Authorization": "Bearer " + attack.SCIM, "Content-Type": "application/scim+json"})
	for _, c := range []*attack.Caller{z.Assistant("ute"), z.Page("ute"), z.Assistant("ute")} {
		var l keepersOut
		now := sees(c)
		mia.Must("listKeepers", nil, &l)
		if i := slices.IndexFunc(l.People, func(k Keeper) bool { return k.Sub == "ute" }); i < 0 || l.People[i].Looks != now {
			t.Errorf("%s sees the books: %v, and the list says %+v", c.Name, now, l.People)
		}
	}
	if !sees(z.Page("ute")) {
		t.Error("Ute from outside sees nothing")
	}
}

// Nobody who does not keep the books gets at anything but their own: over the page, their own assistant and
// the app's agent, with every operation there is, the files and the addresses beside them.
func TestWhoReachesWhat(t *testing.T) {
	t.Parallel()
	worker := func(sub, name string, groups ...string) who.Person {
		return who.Person{Sub: sub, Username: sub, Name: name, Email: sub + "@sommer.example", Groups: groups}
	}
	var b *Books
	z := attack.New(t, App("ERP", "0", fstest.MapFS{"index.html": {Data: []byte("<html>page")}}, func(x *Books) {
		b = x
		b.Now = func() time.Time { return time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC) }
	}), worker("mia", "Mia Sommer", "cell-admins"), worker("aylin", "Aylin Demir"), worker("jonas", "Jonas Becker"), worker("lena", "Lena Wolf"))
	type m = map[string]any
	mia, aylin, jonas, lena := z.Page("mia"), z.Page("aylin"), z.Page("jonas"), z.Page("lena")
	for _, c := range []*attack.Caller{mia, aylin, jonas, lena} {
		c.Must("getMe", nil, nil)
	}
	mia.Must("updateCompany", m{"change": m{"seller": m{"name": "Tischlerei Sommer GmbH", "street": "Werkstraße 3", "zip": "50667", "city": "Köln", "country": "DE", "vatId": "DE136695976", "taxNumber": "214/5678/0123", "iban": known, "email": "buero@sommer.example"}}}, nil)
	mia.Must("setAccess", m{"person": "Aylin Demir", "may": "change"}, nil)

	// What is none of Jonas' business, each with a word of its own.
	var paper struct{ ID int64 }
	mia.Must("createDocument", m{"customer": m{"name": "Geheimkunde GmbH", "street": "Weg 1", "zip": "50667", "city": "Köln"}, "from": "2026-02-01", "lines": []m{{"title": "Geheimtisch", "price": 1000}}}, nil)
	paper.ID = 1
	mia.Must("issueDocument", m{"id": paper.ID}, nil)
	mia.Must("createExpense", m{"supplier": m{"name": "Geheimlieferant"}, "number": "GEHEIM-1", "date": "2026-03-01", "gross": 1190, "category": "goods", "how": "transfer", "iban": known}, nil)
	lena.Must("setMyAccount", m{"iban": third}, nil)
	lena.Must("saveMyTrip", m{"change": m{"where": "Geheimort", "purpose": "Geheimtreffen", "from": "2026-02-02", "vehicle": "car", "km": 64}}, nil)
	secret := lena.Upload("Geheimbon.txt", []byte("geheim"))
	jonas.Must("handIn", m{"gross": 4, "date": "2026-03-02", "text": "Parkuhr"}, nil)
	secrets := []string{"geheim", "2026-001", third, known, "lena", "1190", "1,190"}

	leaks := func(way string, raw []byte) {
		t.Helper()
		for _, s := range secrets {
			if strings.Contains(strings.ToLower(string(raw)), strings.ToLower(s)) {
				t.Errorf("%s tells %q: %.300s", way, s, raw)
			}
		}
	}
	ctx := context.Background()
	count := func(q string) int64 {
		t.Helper()
		n, err := store.One[int64](ctx, b.DB, q)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := count(`SELECT count(*) FROM kit_act WHERE by_sub<>'jonas'`)
	open := append(slices.Clone(ownOps), staffOps...)
	ops := b.R.All()
	slices.SortStableFunc(ops, func(x, y *op.Op) int { // reads first, then what changes things
		return map[bool]int{y.Kind == op.Read: 1}[true] - map[bool]int{x.Kind == op.Read: 1}[true]
	})
	for _, c := range []*attack.Caller{jonas, z.Assistant("jonas")} {
		for _, o := range ops {
			may := slices.Contains(open, o.Name)
			inputs := []m{{}} // whether it is theirs at all is asked before anything else
			if may {
				inputs = append(inputs, m{"id": 1}, m{"id": 2}, m{"id": 3})
			}
			for _, in := range inputs {
				n, raw := c.Call(o.Name, in)
				if !may && (n == 200 || !bytes.Contains(raw, []byte("keepers-only")) && !bytes.Contains(raw, []byte("admins-only")) && !bytes.Contains(raw, []byte("unknown tool"))) {
					t.Errorf("%s is not closed: %d %.200s", o.Name, n, raw)
				}
				leaks(o.Name, raw)
			}
		}
		// Their own operations with what belongs to others.
		acts := count(`SELECT max(id) FROM kit_act`)
		for id := int64(1); id <= acts; id++ {
			if by, _ := store.One[string](ctx, b.DB, `SELECT by_sub FROM kit_act WHERE id=?`, id); by != "jonas" {
				if n, raw := c.Call("undo", m{"act": id}); n == 200 {
					t.Errorf("undo %d gets through: %s", id, raw)
				}
			}
		}
		for id := int64(1); id <= 3; id++ {
			mine, _ := store.One[string](ctx, b.DB, `SELECT giver FROM expense WHERE id=?`, id)
			for name, in := range map[string]m{"changeMine": {"id": id, "change": m{"note": "x"}}, "withdrawMine": {"id": id}, "saveMyTrip": {"id": id, "change": m{"km": 1}}, "previewMyTrip": {"id": id, "where": "x", "from": "2026-02-02", "vehicle": "car", "km": 1}} {
				n, raw := c.Call(name, in)
				if n == 200 && mine != "jonas" && name != "previewMyTrip" {
					t.Errorf("%s %d gets through: %s", name, id, raw)
				}
				leaks(name, raw)
			}
		}
		n, raw := c.Call("handIn", m{"files": []int64{secret}})
		if n == 200 {
			t.Errorf("handIn takes a file of somebody else: %s", raw)
		}
		leaks("handIn", raw)
	}
	if n := count(`SELECT count(*) FROM kit_act WHERE by_sub<>'jonas'`); n != before {
		t.Errorf("%d acts are there that were nobody's", n-before)
	}

	// What a customer decided and what I ask the office for are for those who keep the books, also where
	// the card has nothing to carry out.
	for _, kind := range []string{"accepted", "declined", "withdrawn", "statement"} {
		if err := b.propose(who.With(ctx, who.Person{Via: who.Rule}), desk.Proposal{Kind: kind, Ref: "document/1", Rank: 90}, m{"name": "Geheimkunde"}, text("Geheimkunde GmbH nimmt an", "Geheimkunde GmbH accepts"), text("Geheim", "Geheim"), words.T{}); err != nil {
			t.Fatal(err)
		}
		id := count(`SELECT max(id) FROM proposal`)
		for _, c := range []*attack.Caller{jonas, z.Assistant("jonas")} {
			for name, in := range map[string]m{"listProposals": {"state": "all", "team": true}, "getProposal": {"id": id}, "acceptProposal": {"id": id, "title": "Geheimkunde GmbH nimmt an"}, "declineProposal": {"id": id}, "postponeProposal": {"id": id, "until": "2030-01-01"}, "handProposal": {"id": id, "to": "jonas"}} {
				n, raw := c.Call(name, in)
				if n == 200 && name != "listProposals" {
					t.Errorf("%s gets through with a card about %s: %.200s", name, kind, raw)
				}
				leaks(name, raw)
			}
		}
		if got, _ := store.One[string](ctx, b.DB, `SELECT state FROM proposal WHERE id=?`, id); got != "open" {
			t.Errorf("the card about %s is %s", kind, got)
		}
		if n, raw := aylin.Call("getProposal", m{"id": id}); n != 200 {
			t.Errorf("a keeper does not see the card about %s: %d %.200s", kind, n, raw)
		}
		if n, raw := aylin.Call("acceptProposal", m{"id": id}); n != 200 {
			t.Errorf("a keeper cannot put the card about %s away: %d %.200s", kind, n, raw)
		}
	}

	// The app's agent has only their tools.
	jonas.Say(0, "wer schuldet uns Geld?")
	heard := []byte(z.Model.Heard[len(z.Model.Heard)-1].Raw)
	for _, name := range []string{"listDocuments", "getToday", "listPartners", "getMonth"} {
		if bytes.Contains(heard, []byte(`"`+name+`"`)) {
			t.Errorf("the agent of Jonas has %s", name)
		}
	}
	if !bytes.Contains(heard, []byte("handIn")) {
		t.Error("the agent of Jonas cannot hand in a receipt")
	}
	leaks("the agent", heard)
	_, tools := z.Assistant("jonas").RPC("tools/list", m{})
	if bytes.Contains(tools, []byte(`"listDocuments"`)) || !bytes.Contains(tools, []byte(`"listMine"`)) {
		t.Errorf("tools of an assistant: %.300s", tools)
	}

	// The addresses beside the operations.
	files := count(`SELECT max(id) FROM kit_file`)
	for id := int64(1); id <= files; id++ {
		mine := count(fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM kit_file WHERE id=%d AND by_sub='jonas') OR EXISTS (SELECT 1 FROM expense e WHERE e.giver='jonas' AND (e.file=%[1]d OR EXISTS (SELECT 1 FROM json_each(e.pages) p WHERE p.value=%[1]d)))`, id)) == 1
		for _, path := range []string{"/api/files/%d", "/api/files/%d/pages", "/api/files/%d/pages/1"} {
			if n, raw := jonas.Get(fmt.Sprintf(path, id)); n == 200 && !mine {
				t.Errorf(path+" gets through: %.100s", id, raw)
			}
		}
	}
	for _, path := range []string{"/api/hours/1", "/api/export/1", "/api/log.csv", "/api/table/listDocuments.xlsx", "/api/table/exportList.csv?in={\"list\":\"invoices\"}"} {
		n, raw := jonas.Get(path)
		if n == 200 && path != "/api/log.csv" {
			t.Errorf("%s gets through: %.200s", path, raw)
		}
		leaks(path, raw)
	}

	// Who keeps the books sees all of it, and only an admin says who does.
	if n, raw := aylin.Call("getDocument", m{"id": paper.ID}); n != 200 || !bytes.Contains(raw, []byte("Geheimkunde")) {
		t.Errorf("a keeper does not see an invoice: %d %.200s", n, raw)
	}
	for _, c := range []*attack.Caller{aylin, jonas} {
		if n, _ := c.Call("setAccess", m{"person": "jonas", "may": "look"}); n == 200 {
			t.Errorf("%s names who keeps the books", c.Name)
		}
	}
	mia.Must("setAccess", m{"person": "aylin", "may": "own"}, nil)
	if n, _ := aylin.Call("getDocument", m{"id": paper.ID}); n == 200 {
		t.Error("whoever no longer keeps the books still sees an invoice")
	}
}

// What a fresh pair of eyes found before anybody could look: ways around, and what looking left behind.
func TestLookingLeavesNothing(t *testing.T) {
	t.Parallel()
	type m = map[string]any
	var b *Books
	person := func(sub, name, mail string, groups ...string) who.Person {
		return who.Person{Sub: sub, Username: sub, Name: name, Email: mail, Groups: groups}
	}
	z := attack.New(t, App("ERP", "0", fstest.MapFS{"index.html": {Data: []byte("<html>page")}}, func(x *Books) {
		b = x
		b.Now = func() time.Time { return time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC) }
	}), person("mia", "Mia Sommer", "mia@sommer.example", "cell-admins"), person("aylin", "Aylin Demir", "aylin@sommer.example"),
		person("carla", "Carla Neumann", "carla@neumann-steuer.example"), person("jonas", "Jonas Becker", "jonas@sommer.example"))
	mia, aylin, carla, jonas := z.Page("mia"), z.Page("aylin"), z.Page("carla"), z.Page("jonas")
	for _, c := range []*attack.Caller{mia, aylin, carla, jonas} {
		c.Must("getMe", nil, nil)
	}
	ctx := context.Background()
	one := func(q string) string {
		t.Helper()
		v, err := store.One[string](ctx, b.DB, q)
		if err != nil {
			t.Fatal(q, err)
		}
		return v
	}
	mia.Must("updateCompany", m{"change": m{"seller": m{"name": "Tischlerei Sommer GmbH", "street": "Werkstraße 3", "zip": "50667", "city": "Köln", "country": "DE", "taxNumber": "214/5678/0123", "iban": known, "email": "sommer@t-online.de"}, "online": m{"links": "on"}, "advisor": m{"email": "buchhaltung@sommer.example"}}}, nil)

	// The books are kept in the house: nobody at the admins' own domain is taken for the tax advisor.
	if err := b.advisorCame(ctx); err != nil {
		t.Fatal(err)
	}
	if got := one(`SELECT coalesce(group_concat(ref),'') FROM proposal WHERE kind='access'`); got != "" {
		t.Errorf("colleagues are taken for the tax advisor: %s", got)
	}

	// Who kept the books was named with another operation before. Taking that back is for admins as well.
	for _, v := range []string{`["aylin","jonas"]`, `["aylin"]`} {
		ctx := store.Begin(who.With(ctx, who.Person{Sub: "mia", Name: "Mia Sommer", Via: who.Page, Admin: true}), &store.Act{Op: "nameKeepers", Title: text("Festgelegt, wer die Bücher führt", "Named who keeps the books")})
		store.Note(ctx, "company", "x")
		if err := b.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.ExecContext(ctx, `INSERT INTO setting (name, value) VALUES ('keepers',?) ON CONFLICT(name) DO UPDATE SET value=excluded.value`, v)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	old, err := store.One[int64](ctx, b.DB, `SELECT max(id) FROM kit_act WHERE op='nameKeepers'`)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []*attack.Caller{aylin, z.Assistant("aylin"), z.Assistant("mia")} {
		if n, raw := c.Call("undo", m{"act": old}); n == 200 {
			t.Errorf("Jonas is let in again: %s", raw)
		}
	}
	if n, _ := jonas.Call("listDocuments", m{}); n != 403 {
		t.Errorf("Jonas sees the books: %d", n)
	}
	mia.Must("setAccess", m{"person": "carla", "may": "look"}, nil)

	// Whom to ask, and not who else can open the app.
	if _, raw := carla.Call("listKeepers", m{}); !bytes.Contains(raw, []byte("Aylin")) || bytes.Contains(raw, []byte("Jonas")) || bytes.Contains(raw, []byte("@")) {
		t.Errorf("Carla reads who can open the app: %s", raw)
	}

	// The customer's page is behind an address that came back in their mail, however mail servers wrote it.
	mia.Must("createDocument", m{"kind": "quote", "customer": m{"name": "Café Lindgren", "street": "Weg 1", "zip": "50667", "city": "Köln", "email": "anna@lindgren.example"}, "from": "2026-02-01", "lines": []m{{"title": "Theke", "price": 1000}}}, nil)
	mia.Must("issueDocument", m{"id": 1}, nil)
	mia.Must("openLink", m{"id": 1}, nil)
	page := b.token(1, 1)
	for _, way := range []string{"https://erp.sommer.example/p/" + page, "erp.sommer.example/p/" + page[:9] + "\n> " + page[9:],
		"https://eur01.safelinks.protection.outlook.com/?url=https%3A%2F%2Ferp.sommer.example%2Fp%2F" + page + "&data=05", "HTTPS://protect.example/s/kurz"} {
		_, err := b.DB.Insert(ctx, "reply", store.Set{"document": 1, "kind": wroteMail, "name": "Anna", "text": "Auch in Eiche?\n> " + way + "\nViele Grüße, Anna", "at": "2026-03-01T10:00:00Z"})
		if err != nil {
			t.Fatal(err)
		}
		_, raw := carla.Call("getDocument", m{"id": 1})
		if flat := strings.NewReplacer(`\n`, "", "> ", "", `\u003e `, "").Replace(string(raw)); strings.Contains(flat, page) || strings.Contains(flat, "kurz") {
			t.Errorf("Carla reads the customer's address in %q", way)
		}
		if !bytes.Contains(raw, []byte("Auch in Eiche?")) || !bytes.Contains(raw, []byte("Viele Grüße, Anna")) {
			t.Errorf("what the customer wrote is gone: %s", raw)
		}
	}
	mail, err := b.Files.Put(who.With(ctx, who.App(who.Rule, "de")), "Angebot.eml", strings.NewReader("Subject: Angebot\r\n\r\nhttps://erp.sommer.example/p/"+page))
	if err != nil {
		t.Fatal(err)
	}
	for c, want := range map[*attack.Caller]int{carla: 403, aylin: 200} {
		if n, _, _ := c.Do("GET", fmt.Sprintf("/api/files/%d", mail.ID), nil, nil); n != want {
			t.Errorf("a mail as a file: %d instead of %d", n, want)
		}
	}

	// Looking at a project fetches no hours: they would be kept as the other app shows them to who only looks.
	mia.Must("saveProject", m{"change": m{"name": "Umbau", "customer": m{"name": "Café Lindgren"}, "rate": 80}}, nil)
	b.Cell.Tools, b.Cell.TokenURL = "http://127.0.0.1:1/mcp", "http://127.0.0.1:1/token" // nobody is there
	read := func(c *attack.Caller) int {
		for op, in := range map[string]m{"getToday": {}, "listProjects": {}, "getProject": {"id": 1}} {
			c.Must(op, in, nil)
		}
		b.looksMu.Lock()
		defer b.looksMu.Unlock()
		return len(b.looks)
	}
	if n := read(z.Assistant("carla")); n != 0 {
		t.Errorf("Carla looks, and hours are fetched as her")
	}
	if read(z.Assistant("aylin")) == 0 {
		t.Error("nobody fetches hours, so this proves nothing")
	}
}
