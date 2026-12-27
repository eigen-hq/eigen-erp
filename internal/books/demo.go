package books

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"slices"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// demoCRM is whom the example's CRM knows and nobody wrote an invoice for yet.
var demoCRM = []crmCompany{
	{ID: 31, Name: "Weingut Sonnenberg GbR", Street: "Am Hang 12", Zip: "53474", City: "Bad Neuenahr-Ahrweiler", Country: "DE", BillingMail: "buero@weingut-sonnenberg.example"},
	{ID: 32, Name: "Praxis Dr. Winter", Street: "Venloer Straße 210", Zip: "50823", City: "Köln", Country: "DE", BillingMail: "praxis@winter.example", Sole: true},
	{ID: 33, Name: "Hofgut Birkenau GmbH", Street: "Birkenau 1", Zip: "50259", City: "Pulheim", Country: "DE",
		people: []Contact{{"Ines Rahn", "Leitung Gastronomie", "rahn@hofgut-birkenau.example"}, {"Paul Birk", "Geschäftsführung", "birk@hofgut-birkenau.example"}}},
}

// DemoPeople work at the example's company.
var DemoPeople = []who.Person{
	{Sub: "mia", Name: "Mia Sommer", Username: "mia", Email: "mia@tischlerei-sommer.example", Admin: true},
	{Sub: "aylin", Name: "Aylin Demir", Username: "aylin", Email: "aylin@tischlerei-sommer.example"},
	{Sub: "jonas", Name: "Jonas Becker", Username: "jonas", Email: "jonas@tischlerei-sommer.example"},
	{Sub: "kern", Name: "Petra Kern", Username: "kern", Email: "kern@kanzlei-kern.example"}, // the tax advisor
}

// Play goes through four months of a small joinery through the same operations people use, up to today.
func (b *Books) Play(ctx context.Context) error {
	d := &demo{kinds: map[string]string{"wood": "goods", "fitting": "goods", "paint": "goods", "tools": "equipment", "power": "energy", "cloud": "software"}, Books: b, ctx: ctx, today: b.Today(), now: b.Now, reads: map[string]expense.Doc{}, ids: map[string]int64{}}
	b.Now = d.clock
	b.reader = func(_ context.Context, _ string, pictures [][]byte) (expense.Doc, string, error) {
		return d.reads[string(pictures[0])], "", nil
	}
	defer func() { b.Now, b.reader = d.now, nil }()
	d.plan()
	slices.SortStableFunc(d.steps, func(a, b step) int { return b.ago - a.ago })
	for i := 0; i < len(d.steps); i++ {
		d.at(d.steps[i].ago)
		d.steps[i].do()
		if d.err != nil {
			return fmt.Errorf("example, %d days ago: %w", d.steps[i].ago, d.err)
		}
	}
	return d.backdate()
}

type step struct {
	ago int
	do  func()
}

type demo struct {
	// kinds is where the bills of a supplier belong, until someone said it once.
	kinds map[string]string
	*Books
	ctx     context.Context
	today   sales.Day
	ago     int
	turn    int
	now     func() time.Time
	steps   []step
	moves   []bank.Entry
	balance amount.Cents
	reads   map[string]expense.Doc
	ids     map[string]int64
	marks   []mark
	err     error
}

// mark says from when the acts up to a number are.
type mark struct {
	act int64
	at  string
}

func (d *demo) day(ago int) sales.Day { return d.today.Plus(-ago) }

// clock is the day being played, a little later with every look at it; the last day is the real now.
func (d *demo) clock() time.Time {
	if d.ago == 0 {
		return d.now()
	}
	d.turn++
	t := d.day(d.ago)
	return time.Date(t.Year(), t.Month(), t.Day(), 8, 10, 0, 0, d.Config.Zone).Add(time.Duration(d.turn) * 7 * time.Second)
}

func (d *demo) at(ago int) {
	if ago != d.ago {
		if d.ago != 0 {
			n, err := store.One[int64](d.ctx, d.DB, `SELECT coalesce(max(id),0) FROM kit_act`)
			d.fail(err)
			d.marks = append(d.marks, mark{n, store.Time(d.clock())})
		}
		d.ago, d.turn = ago, 0
	}
}

// backdate gives the acts of the log the days they were played for. Only the example may do this.
func (d *demo) backdate() error {
	return d.DB.Do(d.ctx, func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE kit_now SET forget=1`); err != nil {
			return err
		}
		var from int64
		for _, m := range d.marks {
			if _, err := tx.ExecContext(ctx, `UPDATE kit_act SET at=? WHERE id>? AND id<=?`, m.at, from, m.act); err != nil {
				return err
			}
			from = m.act
		}
		_, err := tx.ExecContext(ctx, `UPDATE kit_now SET forget=0`)
		return err
	})
}

func (d *demo) fail(err error) {
	if d.err == nil {
		d.err = err
	}
}

func (d *demo) on(ago int, f func()) { d.steps = append(d.steps, step{ago, f}) }

func (d *demo) as(i int) context.Context {
	p := DemoPeople[i]
	p.Lang, p.Via = "de", who.Page
	return who.With(d.ctx, p)
}

type m = map[string]any

// do calls an operation the way the page does and answers the id in its answer.
func (d *demo) do(name string, in m) (id int64) { return d.by(0, name, in) }

// by does so as one of the others.
func (d *demo) by(person int, name string, in m) (id int64) {
	if d.err != nil {
		return 0
	}
	raw, err := json.Marshal(in)
	d.fail(err)
	out, err := d.R.Run(d.as(person), name, raw)
	if err != nil {
		d.fail(fmt.Errorf("%s %s: %w", name, raw, err))
		return 0
	}
	switch v := out.(type) {
	case DocumentView:
		return v.Document.ID
	case ProjectView:
		return v.Project.ID
	case ExpenseView:
		return v.Expense.ID
	case Own:
		return v.ID
	case PartnerView:
		return v.Partner.ID
	}
	return 0
}

func (d *demo) rule(f func(ctx context.Context) error) {
	if d.err == nil {
		d.fail(f(who.With(d.ctx, who.App(who.Rule, "de"))))
	}
}

func (d *demo) move(ago int, sum amount.Cents, name, iban, text string) {
	e := bank.Entry{Day: d.day(ago), Sum: sum, Name: name, IBAN: iban, Text: text}
	e.ID = fmt.Sprint(e.Day, sum, name, text)
	d.moves = append(d.moves, e)
}

// statement hands over what moved up to yesterday, as the bank would.
func (d *demo) statement() {
	var now, later []bank.Entry
	until := d.day(d.ago + 1)
	for _, e := range d.moves {
		if e.Day.After(until.Time) {
			later = append(later, e)
			continue
		}
		now = append(now, e)
		d.balance += e.Sum
	}
	d.moves = later
	slices.SortFunc(now, func(a, b bank.Entry) int { return a.Day.Compare(b.Day.Time) })
	d.rule(func(ctx context.Context) error {
		_, _, err := d.addStatements(ctx, []bank.Statement{{IBAN: "DE02120300000000202051", Entries: now, Balance: d.balance, BalanceDay: until}})
		if err == nil {
			_, err = d.matchAll(ctx)
		}
		return err
	})
}

// iban makes a German account number that adds up.
func iban(bankNo string, account int) string {
	bban := fmt.Sprintf("%s%010d", bankNo, account)
	n, _ := new(big.Int).SetString(bban+"131400", 10)
	return fmt.Sprintf("DE%02d%s", 98-new(big.Int).Mod(n, big.NewInt(97)).Int64(), bban)
}

func line(title string, qty amount.Qty, unit string, price amount.Cents) sales.Line {
	return sales.Line{Title: title, Qty: qty, Unit: unit, Price: price}
}

func flat(title string, price amount.Cents) sales.Line { return line(title, amount.One, "flat", price) }

var customers = map[string]sales.Party{
	"lindgren": {Name: "Café Lindgren", Contact: "Anna Lindgren", Street: "Brüsseler Platz 9", Zip: "50674", City: "Köln", Country: "DE", Email: "anna@cafe-lindgren.example"},
	"hotel":    {Name: "Hotel am Markt GmbH", Contact: "Peter Voss", Street: "Alter Markt 21", Zip: "50667", City: "Köln", Country: "DE", Email: "buchhaltung@hotel-am-markt.example", VatID: "DE811907980"},
	"weber":    {Name: "Architekturbüro Weber", Contact: "Tobias Weber", Street: "Lindenstraße 48", Zip: "50674", City: "Köln", Country: "DE", Email: "weber@architektur-weber.example"},
	"kaya":     {Name: "Familie Kaya", Contact: "Emre Kaya", Street: "Nußbaumerstraße 112", Zip: "50823", City: "Köln", Country: "DE", Email: "emre.kaya@post.example"},
	"library":  {Name: "Stadtbibliothek Köln", Extra: "Kinderbibliothek", Contact: "Dr. Helga Brandt", Street: "Josef-Haubrich-Hof 1", Zip: "50676", City: "Köln", Country: "DE", Email: "brandt@stadtbibliothek.example", Reference: "05315-01001-37"},
	"duval":    {Name: "Atelier Duval SARL", Contact: "Claire Duval", Street: "14 rue Mercière", Zip: "69002", City: "Lyon", Country: "FR", Email: "claire@atelier-duval.example", VatID: "FR40303265045"},
	"klee":     {Name: "Buchhandlung Klee", Contact: "Ines Klee", Street: "Severinstraße 77", Zip: "50678", City: "Köln", Country: "DE", Email: "ines@buchhandlung-klee.example"},
}

var suppliers = map[string]sales.Seller{
	"wood":    {Party: sales.Party{Name: "Holzhandel Krüger GmbH", Street: "Am Güterbahnhof 4", Zip: "51063", City: "Köln", Country: "DE", VatID: "DE129273398", Email: "rechnung@holz-krueger.example"}, IBAN: iban("37050198", 4711001), Bank: "Sparkasse KölnBonn"},
	"fitting": {Party: sales.Party{Name: "Beschläge Nord GmbH", Street: "Hafenstraße 30", Zip: "20457", City: "Hamburg", Country: "DE", VatID: "DE118509725", Email: "buchhaltung@beschlaege-nord.example"}, IBAN: iban("20050550", 1288340), Bank: "Haspa"},
	"paint":   {Party: sales.Party{Name: "Weiss Lacke und Öle", Street: "Ringstraße 8", Zip: "40210", City: "Düsseldorf", Country: "DE", VatID: "DE119376653", Email: "info@weiss-lacke.example"}, IBAN: iban("30050110", 90021), Bank: "Stadtsparkasse Düsseldorf"},
	"tools":   {Party: sales.Party{Name: "Werkzeug Maier KG", Street: "Industriestraße 17", Zip: "50735", City: "Köln", Country: "DE", VatID: "DE122779245", Email: "verkauf@werkzeug-maier.example"}, IBAN: iban("37040044", 5320130), Bank: "Commerzbank"},
	"power":   {Party: sales.Party{Name: "Stadtwerke Rheinland", Street: "Parkgürtel 24", Zip: "50823", City: "Köln", Country: "DE", VatID: "DE122790030", Email: "service@stadtwerke-rheinland.example"}, IBAN: iban("37050198", 2002), Bank: "Sparkasse KölnBonn"},
	"cloud":   {Party: sales.Party{Name: "Zeichenwerk Software GmbH", Street: "Torstraße 140", Zip: "10119", City: "Berlin", Country: "DE", VatID: "DE284610752", Email: "billing@zeichenwerk.example"}, IBAN: iban("10050000", 777123), Bank: "Berliner Sparkasse"},
}

var colors = map[string]string{"wood": "#7a4a21", "fitting": "#0f5c7a", "paint": "#8a1f4b", "tools": "#b3470f", "power": "#0b7a4b", "cloud": "#5b3fd6"}

// invoice writes one, sends it, and lets the customer pay after so many days; below zero: not yet.
func (d *demo) invoice(ago int, customer string, title string, after int, more m, lines ...sales.Line) {
	d.on(ago, func() {
		in := m{"customer": customers[customer], "title": title, "from": d.day(ago + 6), "to": d.day(ago + 1), "lines": lines}
		for k, v := range more {
			in[k] = v
		}
		id := d.do("createDocument", in)
		d.do("sendDocument", m{"id": id})
		d.pays(id, customer, ago-after, after >= 0)
	})
}

var accountOf = map[string]string{"lindgren": iban("37050198", 881200), "hotel": iban("37040044", 6123400), "weber": iban("37060193", 40400), "kaya": iban("37050198", 1907700), "library": iban("37050198", 1000), "duval": "FR7630006000011234567890189"}

func (d *demo) pays(id int64, customer string, ago int, really bool) {
	if d.err != nil || !really || ago < 1 {
		return
	}
	x, err := d.document(d.ctx, id)
	d.fail(err)
	sum := x.Gross
	if e := x.Doc.Early; !e.IsZero() && x.Doc.Date.Until(d.day(ago)) <= e.Days {
		sum -= sum.Percent(e.Rate)
	}
	d.move(ago, sum, customers[customer].Name, accountOf[customer], "Rechnung "+x.Number)
}

// bill lets a supplier send an e-invoice; after so many days it leaves the account, below zero: not yet.
func (d *demo) bill(ago int, supplier, number, title string, after int, change func(*sales.Doc), lines ...sales.Line) {
	d.on(ago, func() {
		for i := range lines {
			lines[i].Vat = vat.Full
		}
		us, err := d.company(d.ctx)
		d.fail(err)
		x := sales.Doc{Kind: sales.Invoice, Number: number, Lang: "de", Title: title, Seller: suppliers[supplier], Buyer: us.Seller.Party, Date: d.day(ago + 1), From: d.day(ago + 3), Due: d.day(ago - 14), Lines: lines, Intro: "vielen Dank für Ihren Auftrag. Wir berechnen Ihnen:"}
		x.Buyer.Contact, x.Buyer.Number = "", "K-20418"
		if change != nil {
			change(&x)
		}
		pdf, _, err := paper.Invoice(x, paper.Look{Color: colors[supplier]})
		d.fail(err)
		id := d.takes("Rechnung "+number+".pdf", pdf, nil)
		if c := d.kinds[supplier]; c != "" { // sorted once, and the next one goes there by itself
			d.do("updateExpense", m{"id": id, "change": m{"category": c}})
			delete(d.kinds, supplier)
		}
		if after >= 0 && ago-after > 0 {
			d.move(ago-after, -x.Totals().Gross, x.Seller.Name, x.Seller.IBAN, "Rechnung "+number)
		}
	})
}

func (d *demo) takes(name string, data []byte, more store.Set) int64 {
	if d.err != nil {
		return 0
	}
	ctx := d.as(0)
	f, err := d.Files.Put(ctx, name, bytes.NewReader(data))
	d.fail(err)
	ctx = store.Begin(ctx, &store.Act{Op: "takeIn", Title: text("Papiere angenommen", "Took in papers")})
	t, err := d.takeIn(ctx, f.ID, "upload", "", more)
	d.fail(err)
	if d.err != nil {
		return 0
	}
	_, err = d.Jobs.Drop(ctx, "read", itoa(int(t.Expense)))
	d.fail(err)
	d.rule(func(ctx context.Context) error { return d.read(ctx, t.Expense) })
	return t.Expense
}

// receipt is a photo of a slip, read the way the model would.
func (d *demo) receipt(ago int, x expense.Doc, more store.Set, slip ...string) {
	d.on(ago, func() {
		x.Date = d.day(ago)
		x.Paid = true
		var lines []string
		for _, l := range slip {
			lines = append(lines, l)
		}
		lines = append(lines, "", x.Date.Text("de")+"      "+"12:41", "", "Vielen Dank!")
		pic, err := slipPhoto(lines)
		d.fail(err)
		d.reads[string(pic)] = x
		d.takes("IMG_"+x.Date.Format("20060102")+".jpg", pic, more)
	})
}

// reply lets a customer answer the mail with a paper, and prepares our answer the way the model would.
func (d *demo) reply(customer, title, text, draft string) {
	ctx := d.as(0)
	on, err := store.One[Sent](ctx, d.DB, sentCols+`WHERE kind='paper' AND ref=(SELECT 'document/'||id FROM document WHERE title=?) ORDER BY id DESC LIMIT 1`, title)
	d.fail(err)
	d.asker = func(context.Context, *ai.Client, ai.Req) (meant, error) {
		return meant{Means: meansQuestion, Answer: draft}, nil
	}
	defer func() { d.asker = nil }()
	who := customers[customer]
	d.rule(func(ctx context.Context) error {
		return d.wrote(ctx, on, mail.Mail{ID: "1@" + customer + ".example", From: mail.Who{Name: who.Contact, Address: who.Email}, Subject: "Re: " + on.Subject, Text: text})
	})
	id, err := store.One[int64](ctx, d.DB, `SELECT max(id) FROM reply`)
	d.fail(err)
	_, err = d.Jobs.Drop(ctx, "answer", itoa(int(id)))
	d.fail(err)
	d.rule(func(ctx context.Context) error { return d.readAnswer(ctx, documentID{id}) })
}

// yes accepts every card of a kind.
func (d *demo) yes(kind string) {
	l, err := store.All[int64](d.ctx, d.DB, `SELECT id FROM proposal WHERE state='open' AND kind=? ORDER BY id`, kind)
	d.fail(err)
	for _, id := range l {
		d.do("acceptProposal", m{"id": id})
	}
}

func (d *demo) plan() {
	d.balance = 1684000
	rent, insurance := iban("37050198", 334455), iban("70020270", 660088)
	d.on(126, func() {
		d.do("updateCompany", m{"change": m{
			"seller": sales.Seller{Party: sales.Party{Name: "Tischlerei Sommer GmbH", Contact: "Mia Sommer", Street: "Werkstraße 3", Zip: "50825", City: "Köln", Country: "DE", VatID: "DE136695976", Email: "buero@tischlerei-sommer.example", Phone: "+49 221 5550130"},
				TaxNumber: "214/5678/0123", Register: "Amtsgericht Köln, HRB 90210", Directors: "Geschäftsführerin: Mia Sommer", Website: "tischlerei-sommer.example", Bank: "DKB", IBAN: "DE02120300000000202051", BIC: "BYLADEM1001"},
			"look": m{"color": "#1f5b46"}, "terms": m{"days": 14, "rate": 68}, "greeting": "Viele Grüße aus der Werkstatt\nMia Sommer",
			"advisor": m{"name": "Frau Kern", "email": "kern@kanzlei-kern.example", "chart": "03", "office": 29098, "client": 55003}}})
		d.do("setNextNumber", m{"kind": "invoice", "next": 41})
		d.do("openAnswers", m{})
		d.do("savePartner", m{"change": m{"party": sales.Party{Name: "Jonas Becker", City: "Köln", Country: "DE", Email: DemoPeople[2].Email}, "staff": true, "ibans": []string{jonasIBAN}}})
		d.do("setAccess", m{"person": "Aylin Demir", "may": "change"})
		d.do("setAccess", m{"person": "Petra Kern", "may": "look"})
		d.do("savePartner", m{"change": m{"party": customers["library"], "terms": m{"days": 30, "format": "xrechnung"}}})
		d.do("savePartner", m{"change": m{"party": customers["kaya"], "private": true}})
		d.do("savePartner", m{"change": m{"party": customers["lindgren"], "terms": m{"early": m{"rate": 2, "days": 7}}}})
	})

	d.invoice(119, "weber", "Einbauschrank Besprechungsraum", 12, nil, flat("Einbauschrank aus Esche, 5,20 m", 685000), line("Montage", 14000, "hour", 6800))
	d.invoice(104, "lindgren", "Sitzbank und Tische", 6, nil, flat("Sitzbank mit Polster, 4,10 m", 218000), line("Bistrotisch Eiche, geölt", 10000, "piece", 46000))
	d.invoice(90, "hotel", "Reparatur Drehtür", 24, nil, flat("Drehtür richten, Lager tauschen", 68000))
	d.invoice(76, "library", "Regale Kinderbibliothek, erster Teil", 25, nil, line("Regal Buche, 1,40 m, abgerundet", 12000, "piece", 41500), line("Aufbau", 18000, "hour", 6800))
	d.invoice(62, "duval", "Table en chêne", 10, m{"lang": "en"}, line("Oak table, 2.40 m", 3000, "piece", 145000))
	d.invoice(55, "hotel", "Nachttische", 23, nil, line("Nachttisch Nussbaum, eine Schublade", 14000, "piece", 39000))
	d.invoice(48, "weber", "Schreibtische", 11, nil, line("Schreibtisch Eiche mit Kabelkanal", 3000, "piece", 189000))
	d.invoice(34, "lindgren", "Regal hinter der Theke", 5, nil, flat("Wandregal Eiche, vier Böden", 234000))
	d.invoice(27, "hotel", "Garderobe im Foyer", -1, nil, flat("Garderobe mit 40 Haken, Messing", 278000))
	d.invoice(7, "library", "Regale Kinderbibliothek, zweiter Teil", -1, nil, line("Regal Buche, 1,40 m, abgerundet", 8000, "piece", 41500), line("Aufbau", 12000, "hour", 6800))
	d.invoice(3, "weber", "Tür Besprechungsraum", -1, nil, line("Schiebetür nachstellen", 2500, "hour", 6800), flat("Neue Laufrollen", 9500))

	d.on(126, func() { d.do("writeHowto", m{}) })
	d.on(118, func() { d.rule(d.keepHowto) })
	d.on(12, func() {
		id := d.do("createDocument", m{"kind": "quote", "customer": customers["lindgren"], "title": "Neue Theke", "down": 30, "lines": []sales.Line{flat("Theke aus Eiche mit Glasaufsatz", 640000), line("Einbau", 24000, "hour", 6800), {Title: "Beleuchtung unter der Platte", Qty: amount.One, Unit: "flat", Price: 58000, Optional: true}}})
		d.do("sendDocument", m{"id": id})
	})
	d.on(1, func() { // they simply answer the mail
		d.reply("lindgren", "Neue Theke", "Hallo Frau Sommer,\n\ndas Angebot gefällt uns sehr. Ginge die Theke auch in Nussbaum statt Eiche? Und bis wann müssten wir uns entscheiden?\n\nViele Grüße\nAnna Lindgren",
			"Ja, die Theke bauen wir Ihnen auch in Nussbaum. Der Preis ändert sich dadurch [? um wie viel ?]. An das Angebot halten wir uns bis zum "+d.day(-18).Text("de")+".")
	})
	d.on(9, func() { // nobody has answered it yet
		id := d.do("createDocument", m{"kind": "quote", "customer": customers["klee"], "title": "Lesetreppe", "lines": []sales.Line{flat("Lesetreppe mit Sitzkissen und Stauraum", 312000), line("Aufbau", 10000, "hour", 6800)}})
		d.do("sendDocument", m{"id": id})
	})

	// Two projects and our own work.
	d.on(112, func() {
		d.ids["kitchen"] = d.do("saveProject", m{"change": m{"name": "Küche Familie Kaya", "partner": d.known("kaya"), "about": "Küche in Eiche mit Arbeitsplatte aus Linoleum", "price": 14800, "minutes": 95 * 60, "activities": []string{"Planung", "Werkstatt", "Montage"}, "due": d.day(-19)}})
		d.ids["shop"] = d.do("saveProject", m{"change": m{"name": "Eigene Werkstatt", "billing": "none", "activities": []string{"Aufräumen", "Maschinen"}}})
	})
	d.part(97, 40, 3)
	d.part(20, 30, -1)
	d.move(4, -6390, "Baumarkt Köln-Süd", "", "Kartenzahlung, Danke für Ihren Einkauf") // the receipt is still in somebody's pocket
	d.move(2, 500000, "E. Kaya", iban("50010517", 5407324), "Küche")
	d.on(64, func() {
		id := d.do("createDocument", m{"kind": "quote", "customer": customers["hotel"], "title": "Empfang", "lines": []sales.Line{line("Empfangstresen bauen, nach Aufwand", 120000, "hour", 6800)}})
		d.do("sendDocument", m{"id": id})
	})
	d.on(58, func() {
		d.do("answerQuote", m{"id": d.last("quote"), "yes": true})
		d.ids["desk"] = d.do("saveProject", m{"change": m{"name": "Empfang Hotel am Markt", "partner": d.known("hotel"), "about": "Empfangstresen in Nussbaum, Abrechnung nach Stunden", "rate": 68, "minutes": 120 * 60, "activities": []string{"Werkstatt", "Montage"}, "due": d.day(-12), "sheet": "days"}})
	})
	d.hours()

	// What comes back every month.
	d.on(125, func() {
		d.do("saveContract", m{"change": m{"partner": 0, "customer": customers["hotel"], "name": "Wartung Türen und Möbel", "ahead": true, "months": 1, "next": sales.On(d.day(100).Year(), d.day(100).Month(), 1), "lines": []sales.Line{line("Wartung Türen und Möbel", amount.One, "month", 24000)}}})
		d.do("saveContract", m{"change": m{"customer": customers["weber"], "name": "Pflege der Holzböden", "months": 3, "ahead": true, "next": d.today, "lines": []sales.Line{line("Böden ölen, Fugen prüfen", amount.One, "flat", 39000)}}})
	})
	for ago := 125; ago >= 1; ago-- {
		day := d.day(ago)
		switch day.Day() {
		case 1:
			d.move(ago, -145000, "Rheinauer Grundstücks GbR", rent, "Miete Werkstatt Werkstraße 3")
			d.on(ago, func() {
				d.rule(d.billContracts)
				for _, x := range d.open("document") {
					d.do("acceptProposal", m{"id": x.ID})
					if id, ok := refID(x.Ref, "document"); ok {
						d.pays(id, "hotel", ago-22, true)
					}
				}
			})
		case 3:
			d.on(ago, func() { d.rule(d.billMonth); d.yes("document") })
		case 5:
			d.move(ago, -18900, "Handwerker Versicherung AG", insurance, "Betriebshaftpflicht 88-1203")
			d.on(ago-1, func() { d.look() })
		case 8:
			// The month before goes to the tax advisor, and what is missing follows. The last one waits for a yes;
			// in the first days of a month that is the one before, since the last days are still open.
			d.on(ago, func() {
				d.rule(d.closeMonths)
				if d.day(4).Format("2006-01") > day.Format("2006-01") {
					d.yes("month")
				}
			})
		case 10:
			d.move(ago, -87400, "Finanzamt Köln-West", iban("37000000", 1500), "Lohnsteuer "+day.AddDate(0, -1, 0).Format("01/06"))
			d.move(ago, -112000, "Finanzamt Köln-West", iban("37000000", 1500), "Umsatzsteuer "+day.AddDate(0, -1, 0).Format("01/06"))
		case 14:
			net, gross := amount.Cents(3277), amount.Cents(3900)
			if ago < 50 { // it became dearer
				net, gross = 3900, 4641
			}
			d.move(ago, -gross, "Zeichenwerk Software GmbH", suppliers["cloud"].IBAN, "Abo Zeichenwerk "+day.Format("01/2006"))
			d.bill(ago, "cloud", "ZW-"+day.Format("200601"), "Abo Zeichenwerk", -1, func(x *sales.Doc) { x.Date, x.Due = d.day(ago), d.day(ago) }, flat("Zeichenwerk Studio, ein Platz", net))
		case 18:
			d.bill(ago, "power", "SW-"+day.Format("0601")+"-7741", "Strom Werkstatt", 4, nil, flat("Abschlag Strom "+monthName(day.Format("2006-01"), "de"), 17983))
		case 27:
			d.move(ago, -196200, "AOK Rheinland", iban("37050198", 90909), "Beiträge "+day.Format("01/2006"))
		case 28:
			d.move(ago, -248000, "Jonas Becker", iban("37050198", 5551212), "Lohn "+day.Format("01/2006"))
			d.move(ago, -231000, "Aylin Demir", iban("37050198", 5553434), "Lohn "+day.Format("01/2006"))
		}
		if day.Plus(1).Day() == 1 {
			d.move(ago, -990, "", "", "Entgeltabrechnung Kontoführung")
		}
		if day.Weekday() == time.Monday {
			d.on(ago, d.statement)
			d.on(ago, d.look)
		}
	}

	wood := func(ago int, nr string, price amount.Cents, after int, change func(*sales.Doc)) {
		d.bill(ago, "wood", nr, "Eiche und Nussbaum", after, change, line("Eiche, 40 mm, besäumt", 1800, "m3", price/2), line("Nussbaum, 26 mm", 600, "m3", price))
	}
	wood(110, "26-10233", 142000, 11, nil)
	wood(82, "26-10871", 124000, 10, nil)
	wood(51, "26-11502", 157000, 12, nil)
	wood(24, "26-12188", 132000, 10, nil)
	wood(4, "26-12640", 147000, -1, func(x *sales.Doc) { x.Seller.IBAN, x.Seller.Bank = iban("50010517", 5433221), "" })
	d.bill(71, "fitting", "BN-88120", "Scharniere und Griffe", 9, nil, line("Topfscharnier 110°", 40000, "piece", 620), line("Griff Messing", 16000, "piece", 990))
	d.bill(30, "fitting", "BN-90417", "Auszüge", 12, nil, line("Vollauszug 500 mm, Paar", 14000, "piece", 2330))
	d.on(30, func() { // for the hotel's counter, and not billed on yet
		d.do("updateExpense", m{"id": d.newest("BN-90417"), "change": m{"project": d.ids["desk"]}})
	})
	d.bill(9, "tools", "R-55218", "Tauchsäge", -1, func(x *sales.Doc) { x.Due = d.day(-2) }, flat("Tauchsäge mit Führungsschiene", 54538))
	d.bill(6, "paint", "WL-3307", "Hartwachsöl", -1, func(x *sales.Doc) { x.Early = sales.Early{Rate: 300, Days: 10}; x.Due = d.day(-24) }, line("Hartwachsöl seidenmatt, 10 l", 3000, "piece", 11900))

	d.receipt(43, expense.Doc{Supplier: sales.Party{Name: "Tankhof Ehrenfeld"}, Text: "Diesel", Gross: 8213, Splits: full(8213, "car")}, store.Set{"how": "cash"}, "TANKHOF EHRENFELD", "Venloer Str. 601, 50827 Köln", "", "Säule 3  Diesel", "50,11 l x 1,639", "SUMME EUR           82,13", "enth. MwSt 19 %     13,11", "BAR")
	d.receipt(8, expense.Doc{Supplier: sales.Party{Name: "Tankhof Ehrenfeld"}, Text: "Diesel", Gross: 7644, Splits: full(7644, "car")}, store.Set{"how": "cash"}, "TANKHOF EHRENFELD", "Venloer Str. 601, 50827 Köln", "", "Säule 1  Diesel", "46,92 l x 1,629", "SUMME EUR           76,44", "enth. MwSt 19 %     12,20", "BAR")
	d.receipt(2, expense.Doc{Supplier: sales.Party{Name: "Bauhof Müngersdorf"}, Text: "Schrauben, Dübel, Schleifpapier", Gross: 4890, Splits: full(4890, "goods")}, byJonas, "BAUHOF MÜNGERSDORF", "Aachener Str. 700, 50933 Köln", "", "Schrauben 5x60     18,90", "Dübel SX 10        12,50", "Schleifpapier      17,50", "SUMME EUR           48,90", "enth. MwSt 19 %      7,81", "BAR")

	d.trips()
	d.on(0, func() {
		d.statement()
		d.rule(d.billContracts)
		d.rule(d.chase)
		d.rule(d.askAll)
		d.rule(d.payDue)
		d.rule(d.closeMonths)
		d.rule(d.keepHowto)
	})
}

// known finds a customer's number.
func (d *demo) known(customer string) int64 {
	p, err := d.meet(who.With(d.ctx, who.App(who.Rule, "de")), PartnerInfo{Party: customers[customer]})
	d.fail(err)
	return p.ID
}

// newest finds a bill by its number.
func (d *demo) newest(number string) int64 {
	id, err := store.One[int64](d.ctx, d.DB, `SELECT max(id) FROM expense WHERE number=?`, number)
	d.fail(err)
	return id
}

func (d *demo) last(kind string) int64 {
	id, err := store.One[int64](d.ctx, d.DB, `SELECT max(id) FROM document WHERE kind=?`, kind)
	d.fail(err)
	return id
}

func (d *demo) open(kind string) []desk.Proposal {
	l, err := store.All[struct {
		ID  int64  `json:"id"`
		Ref string `json:"ref"`
	}](d.ctx, d.DB, `SELECT id, ref FROM proposal WHERE state='open' AND kind=? ORDER BY id`, kind)
	d.fail(err)
	var out []desk.Proposal
	for _, x := range l {
		out = append(out, desk.Proposal{ID: x.ID, Ref: x.Ref})
	}
	return out
}

// part bills a share of the kitchen's fixed price.
func (d *demo) part(ago int, share, after int) {
	d.on(ago, func() {
		id := d.do("billProject", m{"project": d.ids["kitchen"], "share": share})
		d.do("sendDocument", m{"id": id})
		d.pays(id, "kaya", ago-after, after >= 0)
	})
}

// look says what the movements without a paper are for, once; after that the rule knows.
func (d *demo) look() {
	l, err := d.entries(d.as(0), `e.state='open' AND e.sum<0 AND l.id IS NULL`)
	d.fail(err)
	for _, e := range l {
		switch e.Name {
		case "Rheinauer Grundstücks GbR":
			d.do("setPurpose", m{"entry": e.ID, "purpose": "rent"})
		case "Handwerker Versicherung AG":
			d.do("setPurpose", m{"entry": e.ID, "purpose": "insurance"})
		}
	}
}

// hours are what Jonas and Aylin booked.
func (d *demo) hours() {
	jonas, aylin := DemoPeople[2], DemoPeople[1]
	book := func(ago int, p who.Person, project, activity, note string, minutes int) {
		d.on(ago, func() {
			if d.err != nil {
				return
			}
			p.Lang, p.Via, p.Admin = "de", who.Page, true // everybody books in the app for working time, which is not here
			_, err := op.Call[Worked](who.With(d.ctx, p), d.R, "bookTime", m{"project": d.ids[project], "day": d.day(ago), "minutes": minutes, "activity": activity, "note": note})
			d.fail(err)
		})
	}
	n := 0
	for ago := 109; ago >= 1; ago-- {
		if w := d.day(ago).Weekday(); w == time.Saturday || w == time.Sunday {
			continue
		}
		n++
		switch {
		case ago > 100 && n%2 == 0:
			book(ago, aylin, "kitchen", "Planung", "", 180)
		case ago > 30 && ago < 90 && n%7 == 0:
			book(ago, jonas, "kitchen", "Werkstatt", "Fronten und Korpusse", 420)
		case ago <= 18 && n%3 == 0:
			book(ago, jonas, "kitchen", "Montage", "Unterschränke gesetzt", 360)
		}
		if ago < 50 && n%3 == 1 {
			book(ago, jonas, "desk", "Werkstatt", "Tresen, Nussbaum", 330)
		}
		if ago < 40 && n%5 == 2 {
			book(ago, aylin, "desk", "Montage", "Aufmaß und Anschlüsse vor Ort", 210)
		}
		if n%9 == 0 {
			book(ago, jonas, "shop", "Maschinen", "", 90)
		}
	}
}
