package books

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// list is how bringList and readList are called with rows somebody copied.
func list(rows string, more ...string) string {
	raw, _ := json.Marshal(rows)
	return `{"words":` + string(raw) + strings.Join(more, "") + `}`
}

func (b Brought) String() string {
	var out []string
	for _, r := range b.Rows {
		s := r.State + " " + r.Name
		for _, w := range r.Says {
			s += " (" + w + ")"
		}
		out = append(out, s)
	}
	return fmt.Sprintf("%s %d+%d=%d-%d: %s", b.As, b.New, b.More, b.Same, b.Out, noNBSP(strings.Join(out, "; ")))
}

func TestCustomersComeAlong(t *testing.T) {
	o := newOffice(t)
	do[any](o, "savePartner", `{"change":{"party":{"name":"Café Krume GmbH","zip":"50667","city":"Köln","country":"DE"},"ibans":["DE89370400440532013000"]}}`)
	do[any](o, "savePartner", `{"change":{"party":{"name":"Weber Maler","zip":"10115","city":"Berlin","country":"DE"}}}`)
	rows := "Kundennummer;Firma;Vorname;Nachname;Straße;PLZ;Ort;E-Mail;IBAN\n" +
		"10007;Cafe Krume;Lena;Vogt;Markt 1;50667;Köln;lena@krume.example;DE02120300000000202051\n" +
		"10001;Weber;;;Weg 2;80331;München;info@weber.example;\n" +
		"10007;Holz Lang KG;;;Ring 3;50668;Köln;lang@holz.example;\n" +
		";Holz Lang KG;;;Ring 3;50668;Köln;;\n" +
		";;Can;Öztürk;;;;can@oeztuerk.example;\n"
	want := "customers 3+1=0-1: more Cafe Krume (Hier steht ein anderes Konto als bei uns. Ich lasse unseres, bis du nachgefragt hast.) (Kenne ich hier als Café Krume GmbH.) (Neu dazu: Ansprechpartner, E-Mail.); new Weber; new Holz Lang KG; out Holz Lang KG (Steht schon in Zeile 4.); new Can Öztürk"
	if got := do[Brought](o, "readList", list(rows)).String(); got != want {
		t.Errorf("read\n got %s\nwant %s", got, want)
	}
	if n := one[int](o, `SELECT count(*) FROM partner`); n != 2 {
		t.Fatal("reading added somebody")
	}
	if got := do[Brought](o, "bringList", list(rows)).String(); got != want {
		t.Errorf("brought\n got %s\nwant %s", got, want)
	}
	got := one[string](o, `SELECT group_concat(name||' '||coalesce(customer,0)||' '||private||' '||coalesce(party->>'email','')||' '||coalesce(ibans,''), '; ') FROM (SELECT * FROM partner ORDER BY id)`)
	if got != `Café Krume GmbH 10007 0 lena@krume.example ["DE89370400440532013000"]; Weber Maler 0 0  []; Weber 10001 0 info@weber.example []; Holz Lang KG 10008 0 lang@holz.example []; Can Öztürk 10009 1 can@oeztuerk.example []` {
		t.Error(got)
	}
	if l := do[struct{ Partners []PartnerLine }](o, "listPartners", `{"kind":"customer"}`); len(l.Partners) != 4 {
		t.Errorf("%d customers", len(l.Partners))
	}
	if again := do[Brought](o, "readList", list(rows)); again.New+again.More != 0 || again.Same != 5 {
		t.Errorf("a second time: %s", again)
	}
	o.refused("bringList", list(rows), "nothing-new")
	// Whoever goes on writing gets the next number, also once the last one there is was brought along.
	do[any](o, "bringList", list("Kundennummer;Firma\n69999;Letzter GmbH"))
	if d := o.invoice(`{"name":"Neu GmbH","street":"Weg 1","zip":"50667","city":"Köln","email":"a@neu.example"}`); d.Doc.Buyer.Number != "10002" {
		t.Error("their number is", d.Doc.Buyer.Number)
	}
	// All of it goes in one step.
	act := one[int64](o, `SELECT id FROM kit_act WHERE op='bringList' ORDER BY id LIMIT 1`)
	do[any](o, "undo", fmt.Sprintf(`{"act":%d}`, act))
	if n := one[int](o, `SELECT count(*) FROM partner WHERE name IN ('Weber','Holz Lang KG','Can Öztürk')`); n != 0 {
		t.Error("still there after the undo:", n)
	}
	// Suppliers stand on their page before their first bill.
	do[any](o, "bringList", list("Firma;Ort\nHolzhandel Süd;Ulm", `,"as":"suppliers"`))
	if l := do[struct{ Partners []PartnerLine }](o, "listPartners", `{"kind":"supplier"}`); len(l.Partners) != 1 || one[int](o, `SELECT supplier FROM partner WHERE name='Holzhandel Süd'`) != 70001 {
		t.Errorf("suppliers: %+v", l.Partners)
	}
}

func TestPricesComeAlong(t *testing.T) {
	o := newOffice(t)
	do[any](o, "savePrices", `{"prices":[{"title":"Montage","unit":"hour","price":62},{"title":"Anfahrt","unit":"flat","price":35}]}`)
	in := list("Bezeichnung;Einheit;Nettopreis;USt\nMontage;Std.;68,00;19\nAnfahrt;pauschal;35,00;19\nFachbuch;Stk;20,00;7\nLack;l;;19\n")
	if got, want := do[Brought](o, "bringList", in).String(), "prices 1+1=1-1: more Montage; same Anfahrt; new Fachbuch; out Lack (Hier fehlt der Preis.)"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if got := one[string](o, `SELECT group_concat(title||' '||unit||' '||price||' '||vat, '; ') FROM price`); got != "Montage hour 6800 ; Anfahrt flat 3500 ; Fachbuch piece 2000 7" {
		t.Error(got)
	}
}

func TestOpenInvoicesComeAlong(t *testing.T) {
	o := newOffice(t)
	do[any](o, "updateCompany", `{"change":{"tax":{"paid":true}}}`) // tax once the customer paid
	do[any](o, "bringList", list("Kundennummer;Firma;E-Mail\n10042;Café Krume GmbH;post@krume.example\n"))
	rows := "Rechnungsnummer;Kunde;Datum;Fällig am;Rechnungsbetrag;Offen\n" +
		"RE-2026-0011;Café Krume;12.01.2026;26.01.2026;1.190,00;690,00\nRE-2026-0014;Neu & Co;20.02.2026;06.03.2026;238,00;238,00\nRE-2026-0016;Neu & Co;21.02.2026;;50,00;0,00\nRE-2019-0003;Neu & Co;21.02.2019;07.03.2019;50,00;50,00\n"
	r := do[Brought](o, "readList", list(rows))
	want := "invoices 2+0=0-2: new RE-2026-0011; new RE-2026-0014; out RE-2026-0016 (Wann sie fällig war, steht nicht da. Ich nehme 7. März 2026, nach eurer üblichen Frist.) (Schon bezahlt.); out RE-2019-0003 (Sie ist seit mehr als vier Jahren fällig und vermutlich verjährt.)"
	if r.String() != want || r.Sum != 92800 || r.Late != 69000 || r.Next != "RE-2026-0017" {
		t.Errorf("%v %v %s\n got %s\nwant %s", r.Sum, r.Late, r.Next, r, want)
	}
	do[any](o, "bringList", list(rows))
	id := one[int64](o, `SELECT id FROM document WHERE number='RE-2026-0011'`)
	v := do[DocumentView](o, "getDocument", byID(id))
	if !v.Brought || v.Gross != 69000 || v.State != open || v.Doc.Buyer.Number != "10042" || v.Link != nil || !strings.Contains(noNBSP(v.Doc.Lines[0].Text), "Über 1.190,00 €, davon 500,00 € schon vorher bezahlt") {
		t.Errorf("%+v", v.Document)
	}
	// It is no revenue, no tax and no booking of ours, and there is nothing of it before.
	y := do[Year](o, "getYear", `{"year":2026}`)
	if y.In != 0 || len(y.Customers) != 0 || y.Open.Count != 2 {
		t.Errorf("in the year: %v, %+v, %+v", y.In, y.Customers, y.Open)
	}
	if m := do[MonthView](o, "getMonth", `{"month":"2026-02"}`); m.In != 0 || m.Papers != 0 || m.Fresh != 0 || m.Tax != 0 {
		t.Errorf("in the month: %+v", m)
	}

	// What one does with an own paper is not done here.
	for _, x := range []string{"sendDocument", "copyDocument", "cancelInvoice", "writeDelivery", "openLink"} {
		o.refused(x, byID(id), "brought-along")
	}
	// A reminder is asked for, also where the first one goes out alone, and has no link and no paper.
	do[any](o, "updateCompany", `{"change":{"alone":{"reminders":true}}}`)
	o.job(o.chase)
	if len(o.mails) != 0 {
		t.Error("a reminder went out without asking")
	}
	p := o.card("reminder")
	do[any](o, "acceptProposal", byID(p.ID))
	if len(o.mails) != 1 || len(o.mails[0].Files) != 1 || !strings.Contains(noNBSP(o.mails[0].Text), "Rechnung RE-2026-0011 vom 12.01.2026, fällig am 26.01.2026: 690,00 €") || strings.Contains(o.mails[0].Text, "/p/") {
		t.Errorf("%+v", o.mails)
	}

	// The money finds it, and its tax is due now.
	o.statement(sales.On(2026, time.March, 2), 100000, bank.Entry{Day: sales.On(2026, time.March, 2), Sum: 69000, Name: "Cafe Krume GmbH", Text: "RE-2026-0011"})
	o.job(func(ctx context.Context) error { _, err := o.matchAll(ctx); return err })
	if st := one[string](o, `SELECT state FROM document WHERE id=?`, id); st != paid {
		t.Error("it is", st)
	}
	if m := do[MonthView](o, "getMonth", `{"month":"2026-03"}`); m.In != 0 || m.Tax != 11001 { // the form takes whole euros: of 579.83 it is 579, and so 110.01 of tax
		t.Errorf("the month it was paid: %v %v", m.In, m.Tax)
	}
	o.refused("removeBrought", byID(id), "brought-used")

	// The other one is corrected, and can go again. A paper of our own never does.
	other := one[int64](o, `SELECT id FROM document WHERE number='RE-2026-0014'`)
	b := do[Brought](o, "bringInvoices", `{"invoices":[{"number":"RE-2026-0014","customer":"Neu & Co","day":"2026-02-20","due":"2026-03-20","gross":238}]}`)
	if b.More != 1 || one[string](o, `SELECT due FROM document WHERE id=?`, other) != "2026-03-20" {
		t.Errorf("%s", b)
	}
	o.refused("bringInvoices", `{"invoices":[{"number":"X","customer":"Neu & Co","day":"2026-02-20","gross":10,"open":11}]}`, "input")
	own := o.invoice(cafe)
	if own.Number != "RE-2026-0017" {
		t.Error("our first one is", own.Number)
	}
	o.refused("removeBrought", byID(own.ID), "issued")
	o.refused("updateDocument", `{"id":`+num(other)+`,"change":{"title":"x"}}`, "brought-along")
	do[any](o, "removeBrought", byID(other))
	if n := one[int](o, `SELECT count(*) FROM document WHERE id=?`, other); n != 0 {
		t.Error("it is still there")
	}
	if _, _, err := o.DB.Exec(o.ctx, `UPDATE document SET brought=1 WHERE id=?`, own.ID); err == nil {
		t.Error("an own invoice can be made one of the program before")
	}
	if b := do[Brought](o, "readList", list("Rechnungsnummer;Kunde;Datum;Betrag\nRE-2026-0017;X;01.03.2026;5,00")); b.Out != 1 || b.Next != "" {
		t.Errorf("%s", b)
	}
}

// Someone who pays tax with the invoice paid it in the program before, and gets it back here when the money never comes.
func TestBroughtInvoiceGivenUp(t *testing.T) {
	o := newOffice(t)
	do[any](o, "bringInvoices", `{"invoices":[{"number":"77","customer":"Weg GmbH","day":"2026-01-05","gross":1190}]}`)
	do[any](o, "writeOff", byID(one[int64](o, `SELECT max(id) FROM document`)))
	if m := do[MonthView](o, "getMonth", `{"month":"2026-03"}`); m.Tax != -19000 {
		t.Error(m.Tax)
	}
	// Our numbers go on from it, and jump over one that is taken.
	if d := o.invoice(cafe); d.Number != "78" {
		t.Error(d.Number)
	}
	do[any](o, "bringInvoices", `{"invoices":[{"number":"79","customer":"Weg GmbH","day":"2026-01-05","gross":1190}]}`)
	if d := o.invoice(cafe); d.Number != "80" {
		t.Error(d.Number)
	}
}

// Taking a list of invoices back takes the numbers back that went on from it: that is for an admin, and only
// before one of our own has such a number.
func TestTakeBackNumbers(t *testing.T) {
	o := newOffice(t)
	do[any](o, "bringInvoices", `{"invoices":[{"number":"R-41","customer":"Weg GmbH","day":"2026-01-05","gross":1190}]}`)
	act := store.Entry{ID: one[int64](o, `SELECT max(id) FROM kit_act WHERE op='bringInvoices'`), Op: "bringInvoices", Ref: "list/invoices"}
	mia := o.ctx
	o.keeper("tom")
	o.ctx = who.With(mia, who.Person{Sub: "tom", Name: "Tom", Lang: "de"})
	if o.MayUndo(o.ctx, act) == nil {
		t.Error("someone who may not set the numbers takes them back")
	}
	if o.ctx = mia; o.MayUndo(o.ctx, act) != nil {
		t.Error("an admin cannot take it back")
	}
	if d := o.invoice(cafe); d.Number != "R-42" || o.MayUndo(o.ctx, act) == nil {
		t.Error("taken back although", d.Number, "is out")
	}
}

// The papers themselves do as well: an e-invoice says it all without a model.
func TestOldPapersComeAlong(t *testing.T) {
	o := newOffice(t)
	keep := func(name string, raw []byte) string {
		id, err := o.keep(o.ctx, name, raw)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(id.ID)
	}
	ours := bill(func(d *sales.Doc) {
		d.Number, d.Seller.Name, d.Seller.VatID, d.Buyer.Name = "A-311", "Tischlerei Sommer", "DE136695976", "Hotel Rheinblick GmbH"
		d.Date, d.Due = sales.On(2026, 2, 3), sales.On(2026, 2, 17)
	})
	ids := keep("A-311.pdf", o.pdf(ours)) + "," + keep("Holz.pdf", o.pdf(bill(nil))) + "," + keep("kaputt.pdf", []byte("%PDF-1.7 nichts"))
	r := do[OldInvoices](o, "readInvoices", `{"files":[`+ids+`]}`)
	if got, want := r.String(), "invoices 1+0=0-2: new A-311; out 2026-0042 (Sie ist nicht von euch, sondern von Holz Brandt GmbH. Gib sie bei den Ausgaben ab.); out kaputt.pdf (Die Datei ist beschädigt oder kein richtiges PDF.)"; got != want || len(r.Invoices) != 1 {
		t.Errorf("read\n got %s\nwant %s", got, want)
	}
	raw, _ := json.Marshal(r.Invoices)
	do[any](o, "bringInvoices", `{"invoices":`+string(raw)+`}`)
	id := one[int64](o, `SELECT max(id) FROM document`)
	v := do[DocumentView](o, "getDocument", byID(id))
	if v.Gross != ours.Totals().Due || v.Net != ours.Totals().Net || v.Due != "2026-02-17" || fmt.Sprint(v.PDF) != strings.Split(ids, ",")[0] || v.Doc.Buyer.Name != "Hotel Rheinblick GmbH" {
		t.Errorf("%+v", v.Document)
	}
	do[any](o, "sendReminder", `{"documents":[`+fmt.Sprint(id)+`],"to":"buchhaltung@rheinblick.example"}`)
	if len(o.mails) != 1 || len(o.mails[0].Files) != 2 {
		t.Errorf("the reminder goes without the paper: %+v", o.mails)
	}
	// Another paper for it changes nothing else, and may come later too.
	other := keep("besser.pdf", o.pdf(ours))
	b := do[Brought](o, "bringInvoices", fmt.Sprintf(`{"invoices":[{"number":"A-311","partner":%d,"day":"%s","due":"%s","gross":%s,"net":%s,"title":%q,"file":%s}]}`, v.Partner, v.Day, v.Due, v.Gross.Decimal(), v.Net.Decimal(), v.Title, other))
	if w := do[DocumentView](o, "getDocument", byID(id)); b.More != 1 || fmt.Sprint(w.PDF) != other || w.Gross != v.Gross {
		t.Errorf("%s: %+v", b, w.Document)
	}
}

func TestStrangeList(t *testing.T) {
	o := newOffice(t)
	rows := "Auftraggeber;Wohin damit\nKrause;post@krause.example\n"
	o.refused("readList", list("Farbe;Form\nrot;rund\n"), "list-strange")
	o.refused("readList", list("Hallo"), "no-list")
	o.sorter = func(_ context.Context, _ *ai.Client, r ai.Req) (sorted, error) {
		if !strings.Contains(r.Msgs[1].Text, `["Auftraggeber","Wohin damit"]`) {
			t.Error(r.Msgs[1].Text)
		}
		var s sorted
		_ = json.Unmarshal([]byte(`{"kind":"customers","columns":[{"field":"name","column":"Auftraggeber"},{"field":"mail","column":"Wohin damit"},{"field":"evil","column":"x"}]}`), &s)
		return s, nil
	}
	r := do[Brought](o, "readList", list(rows))
	if r.New != 1 || r.Columns["name"] != "Auftraggeber" || !strings.Contains(strings.Join(r.Notes, " "), "„Auftraggeber“ als Name") {
		t.Errorf("%s %v %v", r, r.Columns, r.Notes)
	}
	o.sorter = nil // what was found once is passed on
	raw, _ := json.Marshal(r.Columns)
	if r = do[Brought](o, "bringList", list(rows, `,"as":"customers","columns":`, string(raw))); r.New != 1 || one[string](o, `SELECT party->>'email' FROM partner`) != "post@krause.example" {
		t.Errorf("%s", r)
	}
}

func byID(id int64) string { return fmt.Sprintf(`{"id":%d}`, id) }

// A list as long as one gets is read in a moment, also beside as many we know.
func TestLongList(t *testing.T) {
	o := newOffice(t)
	var s strings.Builder
	s.WriteString("Kundennummer;Firma;PLZ;Ort;E-Mail\n")
	for i := range 3000 {
		fmt.Fprintf(&s, "%d;Firma %s Nr%d GmbH;%05d;Ort;kunde%d@x.example\n", 10001+i, []string{"Holz", "Bau", "Metall", "Garten"}[i%4], i, 10000+i, i)
	}
	start := time.Now()
	if r := do[Brought](o, "bringList", list(s.String())); r.New != 3000 {
		t.Fatalf("%d new, %d out", r.New, r.Out)
	}
	if r := do[Brought](o, "readList", list(s.String())); r.Same != 3000 {
		t.Fatalf("%d known", r.Same)
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("took %s", d)
	}
}

// Two who sound alike are two until something that is only theirs says otherwise.
func TestWhoIsWho(t *testing.T) {
	o := newOffice(t)
	for _, p := range []string{`"name":"Müller GmbH","zip":"50667","city":"Köln","email":"info@mueller.example"`, `"name":"Stadtwerke Köln","zip":"50667","city":"Köln"`, `"name":"Meier & Schmidt","zip":"50667"`,
		`"name":"Markt Köln oHG","zip":"50667","vatId":"DE123456788"`, `"name":"Café Krume Köln GmbH","zip":"50667"`} {
		do[any](o, "savePartner", `{"change":{"party":{`+p+`,"country":"DE"}}}`)
	}
	got := do[Brought](o, "bringList", list("Kundennummer;Firma;Vorname;Nachname;PLZ;Ort;E-Mail;USt-ID\n1001;;Peter;Müller;50667;Köln;peter@web.example;\n1002;;Peter;Müller;50667;Köln;p.m@post.example;\n1003;Stadt Köln;;;50667;Köln;;\n1004;Schmidt;;;50667;Köln;;\n"+
		"1005;Müller Metallbau;;;50667;Köln;INFO@mueller.example;\n1006;Markt Bonn oHG;;;53111;Bonn;;DE123456788\n1007;Neu AG;;;50667;Köln;;DE123456788\n")).String()
	if want := "customers 6+1=0-0: new Peter Müller (Klingt wie Müller GmbH am selben Ort. Ist es dieselbe Firma, führ die beiden danach zusammen.); new Peter Müller (Klingt wie Müller GmbH am selben Ort. Ist es dieselbe Firma, führ die beiden danach zusammen.); " +
		"new Stadt Köln (Klingt wie Stadtwerke Köln am selben Ort. Ist es dieselbe Firma, führ die beiden danach zusammen.); new Schmidt (Klingt wie Meier & Schmidt am selben Ort. Ist es dieselbe Firma, führ die beiden danach zusammen.); " +
		"more Müller Metallbau (Kenne ich hier als Müller GmbH.); new Markt Bonn oHG (Hat dieselbe USt-IdNr. wie Markt Köln oHG. Ist es dieselbe Firma, führ die beiden danach zusammen.); new Neu AG (Hat dieselbe USt-IdNr. wie Markt Köln oHG. Ist es dieselbe Firma, führ die beiden danach zusammen.)"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	// Their invoices find them by the number they had there, by the name, or by all the words of it.
	r := do[Brought](o, "readList", list("Rechnung;Datum;Kundennummer;Kunde;Betrag\n1;01.03.2026;1002;;1\n2;01.03.2026;1003;Stadt Köln;1\n3;01.03.2026;;Krume Café;1\n4;01.03.2026;;Müller;1\n5;01.03.2026;;Köln;1\n6;01.03.2026;1099;;1\n7;01.03.2026;1005;Müller Metallbau;1\n"))
	var who []string
	for _, x := range r.Rows {
		who = append(who, x.State+" "+x.About)
	}
	if s := strings.Join(who, "; "); s != "new Peter Müller; new Stadt Köln; new Café Krume Köln GmbH; new Müller GmbH; new Köln; out ; new Müller GmbH" || !strings.Contains(fmt.Sprint(r.Rows[5].Says), "Kundennummer 1099 kenne ich noch nicht, und ein Name steht nicht dabei. Bring zuerst eure Kunden mit, dann passt es.") {
		t.Error(s, r.Rows[5].Says)
	}
	if l := do[struct{ Partners []PartnerLine }](o, "listPartners", `{"text":"1003"}`); len(l.Partners) != 1 || l.Partners[0].Name != "Stadt Köln" {
		t.Errorf("by the number of before: %+v", l.Partners)
	}
	// Invoices first, customers after: the tax advisor knows them by the numbers of the list.
	o = newOffice(t)
	do[any](o, "bringList", list("Rechnung;Datum;Kundennummer;Name;Vorname;Betrag\n1;01.03.2026;10042;Vogt;Lena;1\n2;01.03.2026;;Neu AG;;1\n3;01.03.2026;10007;Holz KG;;1\n4;01.03.2026;10007;Lack KG;;1\n"))
	if s := one[string](o, `SELECT group_concat(name||' '||customer||' '||customer_was||' '||private, '; ') FROM (SELECT * FROM partner ORDER BY id)`); s != "Lena Vogt 10042 10042 1; Neu AG 10043  0; Holz KG 10007 10007 0; Lack KG 10044 10007 0" {
		t.Error(s)
	}
	if r := do[Brought](o, "bringList", list("Kundennummer;Firma;Vorname;Nachname;Ort\n10042;;Lena;Vogt;Ulm\n10050;Neu AG;;;Bonn\n")); r.More != 2 || one[string](o, `SELECT group_concat(customer||' '||customer_was, '; ') FROM partner WHERE id<3`) != "10042 10042; 10043 10050" {
		t.Errorf("%s", r)
	}
	if r := do[Brought](o, "readList", list("Rechnung;Datum;Kundennummer;Kunde;Betrag\n9;01.03.2026;10051;Lena Vogt;1\n8;01.03.2026;10050;Neu AG;1\n")).String(); strings.Count(r, "Dieser Kunde") != 1 || !strings.Contains(r, "Dieser Kunde hat in der Liste die Nummer 10050 und hier die 10043.)") {
		t.Error("another number is another Lena Vogt, and Neu AG has two:", r)
	}
}

// What a list of open invoices cannot know is asked, and what it knows better than here counts.
func TestInvoicesGoOn(t *testing.T) {
	o := newOffice(t)
	rows := "Rechnungsnummer;Kunde;Rechnungsdatum;Fällig;Betrag;Offen\nRE-2025-0311;Café Krume;12.12.2025;26.12.2025;119,00;119,00\nRE-2026-0011;Café Krume;12.01.2026;26.01.2026;1.190,00;690,00\n"
	for last, want := range map[string]string{"": "RE-2026-0012", "RE-2026-0118": "RE-2026-0119", "RE-2025-0390": "RE-2026-0012", "2026-77": "2026-78", " 4711 ": "4712"} {
		if r := do[Brought](o, "readList", list(rows, `,"last":"`+last+`"`)); r.Next != want || !r.Numbers {
			t.Errorf("after %q comes %s, want %s", last, r.Next, want)
		}
	}
	o.refused("readList", list(rows, `,"last":"ohne"`), "input")
	// None of this year: nobody knows how many there were.
	if r := do[Brought](o, "readList", list("Rechnungsnummer;Kunde;Rechnungsdatum;Betrag\nRE-2025-0311;Café Krume;12.12.2025;119,00\n")); r.Next != "" || !r.Numbers {
		t.Errorf("made up %q", r.Next)
	}
	do[any](o, "bringList", list(rows, `,"last":"RE-2026-0118"`))
	id := one[int64](o, `SELECT id FROM document WHERE number='RE-2026-0011'`)
	// Its paper does not know that a part of it is paid.
	pdf, err := o.Files.Put(o.ctx, "RE-11.pdf", strings.NewReader("%PDF-1.7"))
	if err != nil {
		t.Fatal(err)
	}
	paper := fmt.Sprintf(`{"invoices":[{"number":"RE-2026-0011","customer":"Café Krume","day":"2026-01-12","due":"2026-01-26","gross":1190,"file":%d}]}`, pdf.ID)
	do[any](o, "bringInvoices", paper)
	if d := do[DocumentView](o, "getDocument", byID(id)); d.Gross != 69000 || d.PDF != pdf.ID || d.Whole != 119000 {
		t.Errorf("open %s of %s with paper %d", d.Gross.Decimal(), d.Whole.Decimal(), d.PDF)
	}
	// Reminders wait for a yes at once, and go with what they are about.
	o.job(o.chase)
	o.card("reminder")
	r := do[Brought](o, "bringList", list(strings.Replace(strings.Replace(rows, "690,00", "0,00", 1), "119,00;119,00", "119,00;100,00", 1)))
	if s := r.String(); s != "invoices 0+2=0-0: more RE-2025-0311; more RE-2026-0011 (Hat sich dort erledigt: Schon bezahlt. Ich nehme sie hier wieder heraus.)" || r.Rows[0].Was != 11900 || r.Sum != 10000 {
		t.Errorf("%s %+v", s, r)
	}
	if n := one[int](o, `SELECT count(*) FROM document`); n != 1 {
		t.Error(n, "invoices are here")
	}
	do[any](o, "undo", fmt.Sprintf(`{"act":%d}`, one[int64](o, `SELECT max(id) FROM kit_act WHERE op='bringList'`)))
	if n := one[int](o, `SELECT count(*) FROM document`); n != 2 {
		t.Error(n, "invoices after the undo")
	}
	if i := o.invoice(cafe); i.Number != "RE-2026-0119" {
		t.Error("ours is", i.Number)
	}
	// Taken back, nothing asks about them any more.
	o = newOffice(t)
	do[any](o, "bringList", list(rows))
	o.job(o.chase)
	o.card("reminder")
	if err := o.undoLast("bringList"); err != nil {
		t.Fatal(err)
	}
	o.soon("no reminder for what is gone", func() bool {
		return !slices.ContainsFunc(o.cards(), func(p desk.Proposal) bool { return p.Kind == "reminder" })
	})
}

// What a list lacks is asked for in one question, and what it is not is said.
func TestListsWithAGap(t *testing.T) {
	o := newOffice(t)
	rows := "Wer;Rechnung;Geschrieben;Betrag\nWeber;77;01.03.2026;119,00\n"
	r := do[Brought](o, "readList", list(rows))
	if r.Asks == nil || r.Asks.Field != "day" || r.Asks.Question != "Mir fehlt noch das Datum der Rechnungen. In welcher Spalte steht es?" || len(r.Asks.Columns) != 1 || r.Asks.Columns[0] != (BroughtColumn{"Geschrieben", "01.03.2026"}) || r.As != "invoices" {
		t.Fatalf("%+v %+v", r, r.Asks)
	}
	o.refused("bringList", list(rows), "list-gap")
	if r = do[Brought](o, "bringList", list(rows, `,"as":"invoices","columns":{"day":"Geschrieben"}`)); r.New != 1 || r.Asks != nil {
		t.Errorf("%+v", r)
	}
	o.refused("readList", list("Belegnummer;Lieferant;Belegdatum;Betrag\n1;Holz;01.02.2026;119,00\n"), "list-bills")
}

// Who only just came over may not have said yet who they are: nobody gets a letter that does not say who
// writes and where the money goes, and a customer without an address is asked for.
func TestReminderNeedsASender(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	iban := do[CompanyView](o, "getCompany", `{}`).Company.Seller.IBAN
	do[CompanyView](o, "updateCompany", `{"change":{"seller":{"iban":"","taxNumber":"","vatId":""}}}`)
	do[Brought](o, "bringInvoices", `{"invoices":[{"number":"77","customer":"Neu & Co","day":"2026-01-05","due":"2026-01-20","gross":119}]}`)
	id := one[int64](o, `SELECT id FROM document WHERE brought`)
	cards := func() (l []desk.Proposal) {
		o.job(o.chase)
		for _, c := range o.cards() {
			if c.Kind == "reminder" {
				l = append(l, c)
			}
		}
		return l
	}
	if l := cards(); len(l) != 0 {
		t.Errorf("%+v", l)
	}
	if x := o.waiting()["start"]; !strings.Contains(x.Title, "Erinnerungen") || !strings.Contains(x.Description, "Bankkonto") {
		t.Errorf("%+v", x)
	}
	o.refused("sendReminder", `{"documents":[`+num(id)+`],"to":"neu@co.example"}`, "not-ready")
	do[CompanyView](o, "updateCompany", `{"change":{"seller":{"iban":"`+iban+`"}}}`) // the tax number is for invoices only
	l := cards()
	if len(l) != 1 || !strings.Contains(l[0].Why, "Mailadresse") {
		t.Fatalf("%+v", l)
	}
	do[any](o, "acceptProposal", `{"id":`+num(l[0].ID)+`,"changes":{"to":"neu@co.example"}}`)
	if at := one[string](o, `SELECT party->>'email' FROM partner WHERE name='Neu & Co'`); at != "neu@co.example" {
		t.Errorf("the first address is theirs: %q", at)
	}
}
