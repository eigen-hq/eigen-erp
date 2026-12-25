// Package bring reads the lists a company takes along from the program it used before: customers and
// suppliers, prices, and invoices that are not paid yet. Rules find what is in them; what they cannot
// read is said and never guessed. It knows no database and no page.
package bring

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/pay"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/table"
	"github.com/eigen-hq/eigen-kit/words"
)

// Kind is what a list is of.
type Kind string

const (
	Customers Kind = "customers"
	Suppliers Kind = "suppliers"
	Prices    Kind = "prices"
	Invoices  Kind = "invoices"
)

// List is one that was understood. Only one of the three is filled.
type List struct {
	Kind Kind
	// Sheet is where in a workbook it stood, Others are sheets left aside that hold such a list too.
	Sheet  string
	Others []string
	// Columns are what the list calls the fields that were found, Strange the ones nothing here understood.
	Columns map[string]string
	Strange []string
	Notes   []words.T

	Contacts []Contact
	Prices   []Price
	Invoices []Invoice
}

// Row is what every line has: where it stood, what could not be read in it, and why it stays out.
type Row struct {
	Line int
	Says []words.T
	Out  words.T
}

func (r *Row) say(de, en string) { r.Says = append(r.Says, words.T{De: de, En: en}) }
func (r *Row) out(de, en string) {
	if r.Out == (words.T{}) {
		r.Out = words.T{De: de, En: en}
	}
}

// Contact is a customer or a supplier.
type Contact struct {
	Row
	Party sales.Party
	// Private: a person without a company.
	Private   bool
	TaxNumber string
	IBAN      string
	Lang      string
	Note      string
	// Number is theirs in the books of the program before, 0 when it is none for a tax advisor.
	Number int
	// Days they have to pay.
	Days int
	// Supplier or customer, where the list says so for each.
	Kind Kind
}

// Price is something the company sells.
type Price struct {
	Row
	Title, Text, Unit string
	// Price without tax.
	Price amount.Cents
	Vat   vat.Key // empty: the list does not say
}

// Invoice is one that went out from the program before.
type Invoice struct {
	Row
	Number string
	// Name of the customer, Customer their number there, Partner the one here, for who knows it.
	Name     string
	Customer int
	Partner  int64
	// File is its paper, where we have it.
	File     int64
	Email    string
	Day, Due sales.Day
	Title    string
	Gross    amount.Cents
	// Open is what is still to come of it.
	Open amount.Cents
	// Groups are the taxes in what is open.
	Groups []sales.Group
	// Settled ones only say how far the numbers have come.
	Settled bool
}

// column is a shorter way to write one.
func column(field string, kind table.Kind, join string, names ...string) table.Column {
	return table.Column{Field: field, Names: names, Kind: kind, Join: join}
}

var contacts = table.Columns{
	column("name", table.Words, "", "Firma", "Firmenname", "Name der Firma", "Unternehmen", "Organisation", "Kunde", "Kundenname", "Lieferant", "Lieferantenname", "Company", "Company name", "Organization", "Organization name", "Customer", "Customer name", "Supplier", "Supplier name", "Vendor", "Name"),
	column("first", table.Words, "", "Vorname", "First name", "Given name"),
	column("last", table.Words, "", "Nachname", "Last name", "Surname", "Family name", "Familienname"),
	column("contact", table.Words, "", "Ansprechpartner", "Kontaktperson", "Contact person", "Contact name", "Vor- und Nachname"),
	column("extra", table.Words, "", "Adresszusatz", "Zusatz", "Namenszusatz", "Abteilung", "Address line 2", "Department"),
	column("street", table.Words, " ", "Straße", "Straße und Hausnummer", "Straße Hausnummer", "Anschrift", "Street", "Address street", "Street address", "Address line 1", "Adresse", "Address", "Hausnummer", "House number"),
	column("zip", table.Words, "", "PLZ", "Postleitzahl", "Postal code", "Postcode", "Zip", "Zip code", "Address postal code"),
	column("city", table.Words, "", "Ort", "Stadt", "Wohnort", "City", "Town", "Address city"),
	column("place", table.Words, "", "PLZ Ort", "PLZ und Ort", "Postcode and town"),
	column("country", table.Words, "", "Land", "Ländercode", "Country", "Country code", "Address country"),
	column("mail", table.Mail, "", "E-Mail", "Rechnungs-E-Mail", "E-Mail für Rechnungen"),
	column("phone", table.Phone, "", "Telefon", "Telefonnummer", "Rufnummer", "Phone", "Phone number", "Mobil", "Mobiltelefon", "Handy", "Mobile"),
	column("vatId", table.Words, "", "USt-IdNr.", "USt-ID", "UStID", "USt-ID-Nr.", "Umsatzsteuer-ID", "Umsatzsteuer ID", "Umsatzsteuer-Identifikationsnummer", "Umsatzsteuer-IdNr.", "VAT ID", "VAT number", "VAT registration number"),
	column("taxNumber", table.Words, "", "Steuernummer", "Tax number"),
	column("iban", table.Words, "", "IBAN"),
	column("number", table.Words, "", "Kundennummer", "Kd-Nr.", "Kundennr", "Lieferantennummer", "Lief-Nr.", "Debitorennummer", "Debitor", "Debitorenkonto", "Kreditorennummer", "Kreditor", "Kreditorenkonto", "Customer number", "Supplier number"),
	column("days", table.Number, "", "Zahlungsziel", "Zahlungsziel in Tagen", "Zahlungsziel (Tage)", "Zahlungsfrist", "Payment terms", "Days to pay"),
	column("role", table.Words, "", "Rolle", "Kontaktart", "Kategorie", "Typ", "Role", "Type"),
	column("lang", table.Words, "", "Sprache", "Language"),
	column("note", table.Words, "", "Notiz", "Notizen", "Bemerkung", "Bemerkungen", "Beschreibung", "Note", "Notes"),
}

var prices = table.Columns{
	column("title", table.Words, "", "Bezeichnung", "Artikelbezeichnung", "Artikelname", "Artikel", "Leistung", "Produkt", "Produktname", "Dienstleistung", "Name", "Titel", "Item", "Item name", "Product", "Product name", "Service", "Title"),
	column("text", table.Words, "", "Beschreibung", "Artikelbeschreibung", "Beschreibungstext", "Langtext", "Text", "Description"),
	column("unit", table.Words, "", "Einheit", "Mengeneinheit", "ME", "Unit", "Unit name"),
	column("price", table.Money, "", "Nettopreis", "Preis netto", "Preis (netto)", "Verkaufspreis netto", "Verkaufspreis (netto)", "Netto-Verkaufspreis", "VK netto", "VK-Preis netto", "Einzelpreis netto", "Netto", "Verkaufspreis", "VK", "VK-Preis", "Einzelpreis", "Preis", "Stundensatz", "Net price", "Price net", "Unit price", "Sales price", "Price", "Rate"),
	column("with", table.Money, "", "Bruttopreis", "Preis brutto", "Preis (brutto)", "Verkaufspreis brutto", "Verkaufspreis (brutto)", "Brutto-Verkaufspreis", "VK brutto", "VK-Preis brutto", "Einzelpreis brutto", "Brutto", "Gross price", "Price gross"),
	column("vat", table.Words, "", "Steuersatz", "Steuer", "USt", "USt-Satz", "Umsatzsteuer", "Umsatzsteuersatz", "MwSt", "MwSt-Satz", "Mehrwertsteuer", "VAT", "VAT rate", "Tax", "Tax rate"),
}

var invoices = table.Columns{
	column("number", table.Words, "", "Rechnungsnummer", "Rechnungs-Nr.", "Rechnungsnr", "RE-Nr.", "Rechnung", "Belegnummer", "Beleg-Nr.", "Belegnr", "Dokumentnummer", "Nummer", "Invoice number", "Invoice no.", "Invoice", "Document number", "Number"),
	column("name", table.Words, "", "Kunde", "Kundenname", "Name des Kunden", "Debitor", "Debitorenname", "Rechnungsempfänger", "Empfänger", "Geschäftspartner", "Kontakt", "Firma", "Firmenname", "Name", "Customer", "Customer name", "Client", "Company", "Contact"),
	column("first", table.Words, "", "Vorname", "First name"),
	column("last", table.Words, "", "Nachname", "Last name"),
	column("customer", table.Words, "", "Kundennummer", "Kd-Nr.", "Kundennr", "Debitorennummer", "Debitorenkonto", "Customer number"),
	column("mail", table.Mail, "", "E-Mail", "Rechnungs-E-Mail"),
	column("day", table.Day, "", "Rechnungsdatum", "Belegdatum", "Datum", "Ausgestellt am", "Invoice date", "Issue date", "Date"),
	column("due", table.Day, "", "Fälligkeitsdatum", "Fälligkeit", "Fällig am", "Fällig", "Zahlbar bis", "Zahlungsziel", "Due date", "Due", "Due on"),
	column("gross", table.Money, "", "Rechnungsbetrag", "Rechnungsbetrag brutto", "Bruttobetrag", "Betrag brutto", "Betrag (brutto)", "Gesamtbetrag", "Gesamtbetrag brutto", "Summe brutto", "Gesamt brutto", "Brutto", "Umsatz brutto", "Endbetrag", "Betrag", "Summe", "Gesamt", "Gross amount", "Gross", "Total", "Total amount", "Invoice total", "Amount"),
	column("net", table.Money, "", "Nettobetrag", "Betrag netto", "Betrag (netto)", "Rechnungsbetrag netto", "Gesamtbetrag netto", "Summe netto", "Gesamt netto", "Netto", "Umsatz netto", "Net amount", "Net", "Subtotal"),
	column("tax", table.Money, "", "Umsatzsteuer", "Umsatzsteuerbetrag", "USt", "USt-Betrag", "MwSt", "MwSt-Betrag", "Mehrwertsteuer", "Steuerbetrag", "Steuer", "VAT", "VAT amount", "Tax", "Tax amount"),
	column("open", table.Money, "", "Offener Betrag", "Offen", "Betrag offen", "Noch offen", "Restbetrag", "Offener Restbetrag", "Offener Posten", "Saldo", "Open amount", "Outstanding", "Outstanding amount", "Amount due", "Balance", "Balance due"),
	column("paid", table.Money, "", "Bezahlter Betrag", "Bezahlt (Betrag)", "Betrag bezahlt", "Bereits bezahlt", "Gezahlt", "Zahlungen", "Zahlbetrag", "Zahlungseingang", "Amount paid", "Paid amount", "Payments"),
	column("settled", table.Words, "", "Bezahlt", "Beglichen", "Paid"),
	column("paidOn", table.Day, "", "Bezahlt am", "Zahldatum", "Zahlungsdatum", "Bezahldatum", "Paid on", "Payment date"),
	column("state", table.Words, "", "Status", "Zustand", "Zahlungsstatus", "State", "Payment status"),
	column("kind", table.Words, "", "Belegart", "Belegtyp", "Dokumentart", "Dokumenttyp", "Art", "Typ", "Document type", "Type"),
	column("title", table.Words, "", "Betreff", "Titel", "Leistung", "Projekt", "Bezeichnung", "Beschreibung", "Subject", "Title", "Description"),
}

// Of are the fields a kind of list has, for whoever says by hand which column is what.
func Of(k Kind) table.Columns {
	switch k {
	case Prices:
		return prices
	case Invoices:
		return invoices
	}
	return contacts
}

// Usual is what the list leaves open and the company knows.
type Usual struct {
	// Vat is what most of its sales have.
	Vat vat.Key
	// Days its customers have to pay.
	Days int
	// Lang decides whether 1.234 is a thousand.
	Lang string
}

// Read finds out what a table is a list of and reads it. as says whether contacts are customers or
// suppliers where the list does not. of names columns by hand, a field with what the list calls it.
// ok is false when it is none of these lists; List then holds only the columns it has.
func Read(t table.Table, as Kind, of map[string]string, u Usual) (l List, ok bool) {
	kinds := []Kind{Invoices, Prices, Customers}
	if len(of) > 0 && as != "" { // whoever names the columns knows what it is
		kinds = []Kind{as}
	}
	for _, k := range kinds {
		cols := Of(k)
		x := t.Read(cols, u.Lang)
		if len(of) > 0 {
			x = named(t, x, cols, of, u.Lang)
		}
		has := func(f string) bool { return len(x.Head.Of[f]) > 0 }
		l = List{Kind: k, Sheet: x.Sheet, Others: x.Others, Columns: map[string]string{}, Strange: x.Strange, Notes: x.Notes}
		head := headOf(t, x)
		for f, js := range x.Head.Of {
			if head != nil && js[0] < len(head) {
				l.Columns[f] = head[js[0]]
			}
		}
		switch k {
		case Invoices:
			if !has("number") || !has("gross") && !has("open") && !has("net") || !has("name") && !has("last") && !has("customer") {
				continue
			}
			l.Invoices = readInvoices(x, u)
			if !has("open") && !has("paid") && !has("paidOn") && !has("settled") && !has("state") {
				l.Notes = append(l.Notes, words.T{De: "In der Liste steht nicht, welche Rechnungen schon bezahlt sind. Nimm die bezahlten heraus.", En: "The list does not say which invoices are paid already. Take the paid ones out."})
			}
		case Prices:
			if !has("title") || !has("price") && !has("with") {
				continue
			}
			l.Prices = readPrices(x, u)
		default:
			if !has("name") && !has("last") && !has("contact") {
				continue
			}
			if as == Suppliers || as == "" && supplies(l.Columns) {
				l.Kind = Suppliers
			}
			l.Contacts = readContacts(x, head, l.Kind)
		}
		return l, true
	}
	return List{Columns: l.Columns, Strange: columnsOf(t)}, false
}

// headOf is the row with the names, nil when there is none.
func headOf(t table.Table, l table.List) []string {
	for _, s := range append([]table.Table{t}, t.More...) {
		if s.Name == l.Sheet && l.Head.Row >= 0 && l.Head.Row < len(s.Rows) {
			return s.Rows[l.Head.Row]
		}
	}
	return nil
}

// columnsOf is the first row that could name columns.
func columnsOf(t table.Table) []string {
	for _, r := range t.Rows[:min(len(t.Rows), 20)] {
		var out []string
		for _, c := range r {
			if c != "" {
				out = append(out, c)
			}
		}
		if len(out) > 1 {
			return out
		}
	}
	return nil
}

// named puts the columns someone named by hand in the place of what the rules found.
func named(t table.Table, l table.List, cols table.Columns, of map[string]string, lang string) table.List {
	h, sheet := l.Head, t
	for _, s := range t.More {
		if s.Name == l.Sheet {
			sheet = s
		}
	}
	at := func(row []string, name string) int {
		return slices.IndexFunc(row, func(c string) bool { return c != "" && table.Fold(c) == table.Fold(name) })
	}
	if h.Row < 0 || !slices.ContainsFunc(sheet.Rows[h.Row], func(c string) bool {
		for _, name := range of {
			if table.Fold(c) == table.Fold(name) {
				return true
			}
		}
		return false
	}) { // the rules saw no names, or in another row: it is the one with most of them
		best := 0
		for i, r := range sheet.Rows[:min(len(sheet.Rows), 20)] {
			n := 0
			for _, name := range of {
				if at(r, name) >= 0 {
					n++
				}
			}
			if n > best {
				best, h = n, table.Head{Row: i, Of: map[string][]int{}}
			}
		}
	}
	if h.Row < 0 {
		return l
	}
	if h.Of == nil {
		h.Of = map[string][]int{}
	}
	for field, name := range of {
		j := at(sheet.Rows[h.Row], name)
		if j < 0 || !slices.ContainsFunc(cols, func(c table.Column) bool { return c.Field == field }) {
			continue
		}
		for f, js := range h.Of {
			if h.Of[f] = slices.DeleteFunc(slices.Clone(js), func(x int) bool { return x == j }); len(h.Of[f]) == 0 {
				delete(h.Of, f)
			}
		}
		h.Of[field] = []int{j}
		h.Strange = slices.DeleteFunc(slices.Clone(h.Strange), func(x int) bool { return x == j })
	}
	out := sheet.With(h, cols, lang)
	out.Others = l.Others
	return out
}

func supplies(columns map[string]string) bool {
	for _, c := range columns {
		f := table.Fold(c)
		if strings.HasPrefix(f, "lief") || strings.HasPrefix(f, "kreditor") || strings.HasPrefix(f, "supplier") || strings.HasPrefix(f, "vendor") {
			return true
		}
	}
	return false
}

// unread says what could not be read in a row.
func unread(r *Row, x table.Row, but ...string) {
	for _, u := range x.Unclear {
		if !slices.Contains(but, u.Field) {
			r.say("Bei „"+u.Column+"“ steht „"+u.Said+"“, das verstehe ich nicht.", "\""+u.Column+"\" says \""+u.Said+"\", which I do not understand.")
		}
	}
}

var (
	zipCity  = regexp.MustCompile(`^(?:([A-Z]{1,2})[- ])?(\d{4,5})\s+(\D.*)$`)
	allSpace = regexp.MustCompile(`\s+`)
)

func readContacts(l table.List, head []string, kind Kind) []Contact {
	// "Name; Vorname" is a person's family name, "Firma; Vorname; Nachname" is not.
	family := false
	if js := l.Head.Of["name"]; len(js) > 0 && len(l.Head.Of["first"]) > 0 && len(l.Head.Of["last"]) == 0 && head != nil {
		family = table.Fold(head[js[0]]) == "name"
	}
	var out []Contact
	for _, x := range l.Rows {
		c := Contact{Row: Row{Line: x.Line}, Kind: kind}
		unread(&c.Row, x)
		name, first, last := x.Text("name"), x.Text("first"), x.Text("last")
		if family {
			name, last = "", name
		}
		who := cmp.Or(strings.TrimSpace(first+" "+last), x.Text("contact"))
		p := &c.Party
		if p.Name = name; name == "" {
			p.Name, c.Private = who, true
		} else if who != name {
			p.Contact = who
		}
		p.Extra, p.Street, p.Zip, p.City = x.Text("extra"), x.Text("street"), x.Text("zip"), x.Text("city")
		if m := zipCity.FindStringSubmatch(cmp.Or(x.Text("place"), p.City)); m != nil && p.Zip == "" {
			p.Zip, p.City = m[2], m[3]
		} else if p.City == "" {
			p.City = x.Text("place")
		}
		if n := len(p.Zip); n == 4 && strings.Trim(p.Zip, "0123456789") == "" && x.Text("country") == "" {
			p.Zip = "0" + p.Zip // a spreadsheet takes 01067 for a number
		}
		p.Email, p.Phone = x.Text("mail"), x.Text("phone")
		if said := x.Text("country"); said != "" {
			if code, ok := country(said); ok {
				p.Country = code
			} else {
				c.say("Das Land „"+said+"“ kenne ich nicht.", "I do not know the country \""+said+"\".")
			}
		} else {
			p.Country = "DE"
		}
		if said := x.Text("vatId"); said != "" {
			if id, ok := vat.Shape(said); ok {
				p.VatID, c.Private = id, false
			} else {
				c.say("Die USt-IdNr. „"+said+"“ kann nicht stimmen, ich lasse sie weg.", "The VAT ID \""+said+"\" cannot be right, I leave it out.")
			}
		}
		if said := x.Text("iban"); said != "" {
			if id, err := pay.IBAN(said); err == nil {
				c.IBAN = id
			} else {
				c.say("Die IBAN „"+said+"“ kann nicht stimmen, ich lasse sie weg.", "The IBAN \""+said+"\" cannot be right, I leave it out.")
			}
		}
		c.TaxNumber, c.Note = x.Text("taxNumber"), x.Text("note")
		if n, ok := x.Number("days"); ok && n >= 0 && n <= 365 {
			c.Days = int(n)
		}
		if f := table.Fold(x.Text("lang")); strings.HasPrefix(f, "en") {
			c.Lang = "en"
		}
		switch f := table.Fold(x.Text("role")); {
		case strings.HasPrefix(f, "kund") || strings.HasPrefix(f, "customer") || strings.HasPrefix(f, "debitor"):
			c.Kind = Customers
		case strings.HasPrefix(f, "lief") || strings.HasPrefix(f, "supplier") || strings.HasPrefix(f, "vendor") || strings.HasPrefix(f, "kreditor"):
			c.Kind = Suppliers
		}
		c.Number = account(x.Text("number"), c.Kind)
		if p.Name == "" {
			c.out("Hier fehlt der Name.", "The name is missing here.")
		}
		out = append(out, c)
	}
	return out
}

// account is a number a tax advisor's books can carry on with: customers from 10000, suppliers from 70000.
func account(said string, k Kind) int {
	n := digits(said)
	if k == Suppliers && n >= 70000 && n <= 99999 || k != Suppliers && n >= 10000 && n <= 69999 {
		return n
	}
	return 0
}

func digits(s string) int {
	n := 0
	if s == "" || len(s) > 9 {
		return 0
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func readPrices(l table.List, u Usual) []Price {
	var out []Price
	for _, x := range l.Rows {
		p := Price{Row: Row{Line: x.Line}, Title: x.Text("title"), Text: x.Text("text"), Unit: "piece"}
		unread(&p.Row, x)
		if said := x.Text("unit"); said != "" {
			if unit, ok := sales.FindUnit(said); ok {
				p.Unit = unit.Key
			} else {
				p.say("Die Einheit „"+said+"“ kenne ich nicht, ich nehme Stück.", "I do not know the unit \""+said+"\", I take piece.")
			}
		}
		rate := u.Vat
		if said := x.Text("vat"); said != "" {
			if key, ok := rateOf(said); ok {
				p.Vat = key
				if key != "" {
					rate = key
				}
			} else {
				p.say("Den Steuersatz „"+said+"“ kenne ich nicht, ich nehme den üblichen.", "I do not know the tax rate \""+said+"\", I take the usual one.")
			}
		}
		if n, ok := x.Cents("price"); ok {
			p.Price = amount.Cents(n)
		} else if n, ok := x.Cents("with"); ok {
			p.Price = without(amount.Cents(n), rate)
			p.say("Aus dem Preis mit Umsatzsteuer ausgerechnet.", "Worked out from the price with VAT.")
		}
		switch {
		case p.Title == "":
			p.out("Hier fehlt der Name.", "The name is missing here.")
		case p.Price <= 0:
			p.out("Hier fehlt der Preis.", "The price is missing here.")
		}
		out = append(out, p)
	}
	return out
}

// rateOf reads "19 %", "19,00", 0.19 or "Umsatzsteuerpflichtig 7%". Other rates are no answer; none is the
// empty key, which leaves it to the sale.
func rateOf(said string) (vat.Key, bool) {
	m := regexp.MustCompile(`\d+(?:[.,]\d+)?`).FindString(said)
	if m == "" {
		return "", false
	}
	switch strings.TrimRight(strings.TrimRight(strings.Replace(m, ",", ".", 1), "0"), ".") {
	case "19", "0.19":
		return vat.Full, true
	case "7", "0.07":
		return vat.Reduced, true
	case "", "0":
		return "", true
	}
	return "", false
}

func rate(k vat.Key) amount.Rate { t, _ := vat.Of(k); return t.Rate }

// without takes the tax out of a sum. Where a whole cent does it, the tax on the answer gives the sum again.
func without(gross amount.Cents, k vat.Key) amount.Cents {
	net := gross.Net(rate(k))
	for _, n := range []amount.Cents{net, net - 1, net + 1} {
		if n+n.Percent(rate(k)) == gross {
			return n
		}
	}
	return net
}

func readInvoices(l table.List, u Usual) []Invoice {
	var out []Invoice
	group := "" // some lists name the customer once, above or beside their first invoice
	for _, x := range l.Rows {
		i := Invoice{Row: Row{Line: x.Line}, Number: allSpace.ReplaceAllString(x.Text("number"), " "), Email: x.Text("mail"), Title: x.Text("title"), Customer: account(x.Text("customer"), Customers)}
		i.Name = cmp.Or(x.Text("name"), strings.TrimSpace(x.Text("first")+" "+x.Text("last")))
		if sum := table.Fold(cmp.Or(i.Number, i.Name)); strings.HasPrefix(sum, "summe") || strings.HasPrefix(sum, "gesamt") || strings.HasPrefix(sum, "total") || strings.HasPrefix(sum, "saldo") {
			continue
		}
		if i.Number == "" {
			if i.Name != "" {
				group = i.Name
			}
			if _, some := x.Cents("gross"); !some {
				continue // a heading
			}
			i.out("Hier fehlt die Rechnungsnummer.", "The invoice number is missing here.")
		}
		if i.Name == "" {
			i.Name = group
		} else {
			group = i.Name
		}
		unread(&i.Row, x, "due", "settled")
		if s, ok := x.Day("day"); ok {
			i.Day, _ = sales.ParseDay(s)
		}
		if s, ok := x.Day("due"); ok {
			i.Due, _ = sales.ParseDay(s)
		} else if n := digits(strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(x.Text("due")), "tage"), "days"))); n > 0 && n <= 365 && !i.Day.IsZero() {
			i.Due = i.Day.Plus(n)
		} else if !i.Day.IsZero() {
			i.Due = i.Day.Plus(u.Days)
			i.say("Wann sie fällig war, steht nicht da. Ich nehme "+i.Due.Text("de")+", nach eurer üblichen Frist.", "It does not say when it was due. I take "+i.Due.Text("en")+", by your usual terms.")
		}
		i.sums(x, u)
		i.stays(x)
		out = append(out, i)
	}
	return out
}

// sums finds out what the invoice comes to, what of it is open, and the taxes in that.
func (i *Invoice) sums(x table.Row, u Usual) {
	get := func(f string) (amount.Cents, bool) { n, ok := x.Cents(f); return amount.Cents(n), ok }
	gross, hasGross := get("gross")
	net, hasNet := get("net")
	tax, hasTax := get("tax")
	open, hasOpen := get("open")
	switch {
	case hasGross && hasNet:
	case hasNet && hasTax:
		gross, hasGross = net+tax, true
	case hasGross && hasTax && tax < gross:
		net, hasNet = gross-tax, true
	case hasNet:
		gross, hasGross = net+net.Percent(rate(u.Vat)), true
	case !hasGross && hasOpen:
		gross, hasGross = open, true
	}
	i.Gross = gross
	if !hasOpen {
		open = gross
		if paid, ok := get("paid"); ok {
			open -= paid
		} else if n, ok := money(x.Text("settled")); ok {
			open -= n
		}
	}
	i.Open = open
	if !hasNet {
		net = 0
	}
	i.Split(net, u.Vat)
}

// Split finds the taxes in what is open: from what the whole came to without them, or by the usual rate where
// that is not known.
func (i *Invoice) Split(net amount.Cents, usual vat.Key) {
	groups, ok := taxes(net, i.Gross-net)
	if !ok {
		n := without(i.Gross, usual)
		groups = []sales.Group{{Vat: usual, Net: n, Tax: i.Gross - n}}
		if net != 0 && i.Gross > 0 {
			i.say("Die Steuer passt zu keinem Satz, den ich kenne. Ich rechne mit dem üblichen.", "The tax fits no rate I know. I take the usual one.")
		}
	}
	i.Groups = part(groups, i.Open, i.Gross)
}

// money reads a sum in a column that may as well say yes or no.
func money(s string) (amount.Cents, bool) {
	if _, yes := table.YesOrNo(s); yes || s == "" {
		return 0, false
	}
	n, ok := table.WritingOf([]string{s}, "de").Cents(s)
	return amount.Cents(n), ok
}

// taxes splits a net sum and its tax over the rates they must have come from. A cent for each line may be off.
func taxes(net, tax amount.Cents) ([]sales.Group, bool) {
	near := func(a, b amount.Cents) bool { return (a - b).Abs() <= 3 }
	full, less := net.Percent(rate(vat.Full)), net.Percent(rate(vat.Reduced))
	switch {
	case net <= 0 || tax < 0:
		return nil, false
	case tax == 0:
		return []sales.Group{{Net: net}}, true // which kind of none is up to who bought it
	case near(tax, full):
		return []sales.Group{{Vat: vat.Full, Net: net, Tax: tax}}, true
	case near(tax, less):
		return []sales.Group{{Vat: vat.Reduced, Net: net, Tax: tax}}, true
	case tax < full && tax > less:
		n := (tax - less).Share(100, 12)
		t := n.Percent(rate(vat.Full))
		return []sales.Group{{Vat: vat.Full, Net: n, Tax: t}, {Vat: vat.Reduced, Net: net - n, Tax: tax - t}}, true
	}
	return nil, false
}

// part shares what is open over the taxes of the whole.
func part(groups []sales.Group, open, gross amount.Cents) []sales.Group {
	if open == gross || gross <= 0 || open <= 0 {
		return groups
	}
	out, rest := slices.Clone(groups), open
	for i, g := range groups {
		p := rest
		if i < len(groups)-1 {
			p = open.Share(g.Net+g.Tax, gross)
		}
		rest -= p
		t := p.Share(g.Tax, g.Net+g.Tax)
		out[i].Net, out[i].Tax = p-t, t
	}
	return out
}

// stays decides whether the invoice comes along: only one that still waits for money does.
func (i *Invoice) stays(x table.Row) {
	kind, state := table.Fold(x.Text("kind")), table.Fold(x.Text("state"))
	is := func(s string, any ...string) bool {
		return slices.ContainsFunc(any, func(w string) bool { return strings.HasPrefix(s, w) })
	}
	switch {
	case i.Out != (words.T{}):
	case is(state, "entwurf", "draft"):
		i.out("Das ist noch ein Entwurf.", "This is still a draft.")
	case is(state, "stornier", "storno", "cancel", "void", "geloescht", "deleted"):
		i.Settled = true
		i.out("Sie ist storniert.", "It is cancelled.")
	case is(kind, "angebot", "auftrag", "lieferschein", "quote", "offer", "estimate", "order", "delivery", "eingang", "ausgabe", "expense"):
		i.out("Das ist keine Rechnung von euch.", "This is no invoice of yours.")
	case is(kind, "gutschrift", "rechnungskorrektur", "storno", "credit") || i.Gross < 0 || i.Open < 0:
		i.Settled = true
		i.out("Hier bekommt der Kunde Geld. Das nehme ich nicht mit.", "Here the customer gets money. I do not take that along.")
	case i.paid(x, state):
		i.Settled = true
		i.out("Schon bezahlt.", "Paid already.")
	case i.Gross == 0:
		i.out("Hier fehlt der Betrag.", "The sum is missing here.")
	case i.Day.IsZero():
		i.out("Hier fehlt das Datum.", "The date is missing here.")
	case i.Name == "" && i.Customer == 0:
		i.out("Hier fehlt der Kunde.", "The customer is missing here.")
	}
}

func (i *Invoice) paid(x table.Row, state string) bool {
	if _, ok := x.Cents("open"); ok { // the list says to the cent what is open
		return i.Open == 0 && i.Gross != 0
	}
	if i.Gross > 0 && i.Open <= 0 {
		return true
	}
	if slices.Contains([]string{"bezahlt", "vollbezahlt", "vollstaendigbezahlt", "beglichen", "ausgeglichen", "erledigt", "abgeschlossen", "paid", "paidinfull", "closed", "settled"}, state) {
		return true
	}
	if _, on := x.Day("paidOn"); on && state == "" {
		return true
	}
	said := x.Text("settled")
	if yes, ok := table.YesOrNo(said); ok {
		return yes
	}
	_, day := table.WritingOf([]string{said}, "de").Day(said)
	return day
}

// countries are the ones customers of a small company in Germany are in most, by the names lists use.
var countries = map[string][]string{
	"DE": {"Deutschland", "Germany", "D", "BRD"}, "AT": {"Österreich", "Austria", "A"}, "CH": {"Schweiz", "Switzerland", "Suisse"}, "LI": {"Liechtenstein"},
	"FR": {"Frankreich", "France", "F"}, "NL": {"Niederlande", "Netherlands", "Holland", "The Netherlands"}, "BE": {"Belgien", "Belgium", "B"}, "LU": {"Luxemburg", "Luxembourg", "L"},
	"DK": {"Dänemark", "Denmark"}, "PL": {"Polen", "Poland"}, "CZ": {"Tschechien", "Tschechische Republik", "Czech Republic", "Czechia"}, "IT": {"Italien", "Italy", "I"}, "ES": {"Spanien", "Spain", "E"},
	"PT": {"Portugal"}, "SE": {"Schweden", "Sweden"}, "FI": {"Finnland", "Finland"}, "NO": {"Norwegen", "Norway"}, "IE": {"Irland", "Ireland"}, "GR": {"Griechenland", "Greece", "EL"}, "HU": {"Ungarn", "Hungary"},
	"SK": {"Slowakei", "Slovakia"}, "SI": {"Slowenien", "Slovenia"}, "HR": {"Kroatien", "Croatia"}, "RO": {"Rumänien", "Romania"}, "BG": {"Bulgarien", "Bulgaria"}, "EE": {"Estland", "Estonia"}, "LV": {"Lettland", "Latvia"},
	"LT": {"Litauen", "Lithuania"}, "MT": {"Malta"}, "CY": {"Zypern", "Cyprus"}, "TR": {"Türkei", "Turkey", "Türkiye"}, "UA": {"Ukraine"},
	"GB": {"Großbritannien", "Vereinigtes Königreich", "United Kingdom", "Great Britain", "England", "UK"}, "US": {"USA", "Vereinigte Staaten", "United States", "United States of America"},
}

func country(said string) (string, bool) {
	f := table.Fold(said)
	for code, names := range countries {
		if f == strings.ToLower(code) || slices.ContainsFunc(names, func(n string) bool { return table.Fold(n) == f }) {
			return code, true
		}
	}
	if len(f) == 2 && strings.ToUpper(said) == said { // written as a code: there are more countries than names here
		return said, true
	}
	return "", false
}
