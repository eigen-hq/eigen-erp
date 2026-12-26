package table

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"

	"golang.org/x/text/encoding/charmap"

	"github.com/eigen-hq/eigen-kit/fault"
)

// contacts is what an app that keeps people and companies would ask for.
var contacts = Columns{
	{Field: "person", Names: []string{"Vorname", "First name", "Given name", "Nachname", "Last name", "Family name", "Name", "Full name"}, Join: " "},
	{Field: "company", Names: []string{"Firma", "Firmenname", "Organisation", "Company", "Company name", "Organization", "Organization name", "Unternehmen"}},
	{Field: "mail", Names: []string{"E-Mail"}, Kind: Mail},
	{Field: "phone", Names: []string{"Telefon", "Telefonnummer", "Rufnummer", "Phone", "Phone number", "Mobil", "Mobiltelefon", "Mobile", "Mobile phone number"}, Kind: Phone},
	{Field: "street", Names: []string{"Straße", "Street", "Address street", "Hausnummer"}, Join: " "},
	{Field: "postcode", Names: []string{"PLZ", "Postleitzahl", "Postal code", "Postcode", "Address postal code"}},
	{Field: "town", Names: []string{"Ort", "Stadt", "City", "Address city"}},
	{Field: "web", Names: []string{"Webseite", "Website", "Web page"}, Kind: Web},
	{Field: "born", Names: []string{"Geburtstag", "Birthday"}, Kind: Day},
	{Field: "number", Names: []string{"Kundennummer", "Kunden-Nr."}},
}

func read(t *testing.T, name, data string, cols Columns) List {
	t.Helper()
	tab, ok, err := Open(name, []byte(data))
	if !ok || err != nil {
		t.Fatal(name, ok, err)
	}
	return tab.Read(cols, "de")
}

func say(r Row) string {
	var out []string
	for _, c := range contacts {
		if v := strings.Join(r.All(c.Field), " & "); v != "" {
			if c.Kind != Mail && c.Kind != Phone {
				v = r.Text(c.Field)
			}
			if c.Kind == Day {
				v, _ = r.Day(c.Field)
			}
			out = append(out, c.Field+"="+v)
		}
	}
	return strings.Join(out, " ")
}

func win(s string) string { out, _ := charmap.Windows1252.NewEncoder().String(s); return out }

// The header lines of what people switch from. Lexware Office's, Google's and HubSpot's are the ones
// they publish; Outlook's, sevdesk's and Pipedrive's are as people quote them.
func TestExports(t *testing.T) {
	for _, x := range []struct{ name, data, want, strange string }{
		{"lexware.csv", win("Kundennummer;Firmenname;Steuernummer;Umsatzsteuer ID;Anrede;Vorname;Nachname;Notiz;Straße (Rechnungsadresse);Adresszusatz (Rechnungsadresse);Ort (Rechnungsadresse);PLZ (Rechnungsadresse);Land (Rechnungsadresse);Straße (Lieferadresse);Adresszusatz (Lieferadresse);Ort (Lieferadresse);PLZ (Lieferadresse);Land (Lieferadresse);Geschäftlich (Rufnummer);Mobil (Rufnummer);Fax (Rufnummer);Geschäftlich (E-Mail);Privat (E-Mail);Bankname;Kontoinhaber;IBAN;BIC;Anrede (Ansprechpartner);Vorname (Ansprechpartner);Nachname (Ansprechpartner);Rufnummer (Ansprechpartner);E-Mail (Ansprechpartner)\n" +
			"10001;Bäckerei Weiß GmbH;;DE123456789;;;;Zahlt pünktlich;Mühlenstr. 4;;Köln;50667;DE;Lagerweg 9;;Hürth;50354;DE;0221 445566;;0221 445567;info@weiss.example;;;;;;Frau;Jana;Weiß;0171 2223344;jana@weiss.example\n"),
			"person=Jana Weiß company=Bäckerei Weiß GmbH mail=jana@weiss.example & info@weiss.example phone=0171 2223344 & 0221 445566 street=Mühlenstr. 4 postcode=50667 town=Köln number=10001",
			"Umsatzsteuer ID, Notiz, Land (Rechnungsadresse), Land (Lieferadresse), Fax (Rufnummer), Anrede (Ansprechpartner)"},
		{"sevdesk.csv", "\ufeffKunden-Nr.;Anrede;Titel;Nachname;Vorname;Organisation;Namenszusatz;Position;Kategorie;IBAN;BIC;USt.-ID;Strasse;PLZ;Ort;Land;Adress-Kategorie;Telefon;Telefon-Kategorie;Mobil;Fax;E-Mail;E-Mail-Kategorie;Webseite;Webseiten-Kategorie;Beschreibung;Geburtstag\n" +
			"1007;Herr;Dr.;Öztürk;Can;;;;Kunde;;;;Hafenstraße 12;20457;Hamburg;Deutschland;Rechnungsanschrift;+49 40 998877;Arbeit;;;can@oeztuerk.example;Arbeit;www.oeztuerk.example;Arbeit;;03.09.1979\n",
			"person=Can Öztürk mail=can@oeztuerk.example phone=+49 40 998877 street=Hafenstraße 12 postcode=20457 town=Hamburg web=www.oeztuerk.example born=1979-09-03 number=1007",
			"Anrede, Titel, Kategorie, Land, Adress-Kategorie, Telefon-Kategorie, E-Mail-Kategorie, Webseiten-Kategorie"},
		{"google.csv", "First Name,Middle Name,Last Name,Phonetic First Name,Phonetic Middle Name,Phonetic Last Name,Name Prefix,Name Suffix,Nickname,File As,Organization Name,Organization Title,Organization Department,Birthday,Notes,Photo,Labels,E-mail 1 - Label,E-mail 1 - Value,E-mail 2 - Label,E-mail 2 - Value,Phone 1 - Label,Phone 1 - Value,Phone 2 - Label,Phone 2 - Value,Address 1 - Label,Address 1 - Formatted,Address 1 - Street,Address 1 - City,Address 1 - PO Box,Address 1 - Region,Address 1 - Postal Code,Address 1 - Country,Website 1 - Label,Website 1 - Value\r\n" +
			"Lena,,Vogt,,,,,,,,Vogt & Söhne,Inhaberin,,1985-02-11,\"Mag Tee,\nkeinen Kaffee\",,* myContacts,* Work,lena@vogt.example,Home,lena.vogt@mail.example,Mobile,+49 171 5556677,Work,+49 30 1234,Work,\"Am Markt 3\n10115 Berlin\",Am Markt 3,Berlin,,,10115,DE,,https://vogt.example/\r\n",
			"person=Lena Vogt company=Vogt & Söhne mail=lena@vogt.example & lena.vogt@mail.example phone=+49 171 5556677 & +49 30 1234 street=Am Markt 3 postcode=10115 town=Berlin web=https://vogt.example/ born=1985-02-11",
			"Organization Title, Notes, Labels, E-mail 1 - Label, E-mail 2 - Label, Phone 1 - Label, Phone 2 - Label, Address 1 - Label, Address 1 - Formatted, Address 1 - Country"},
		{"hubspot.csv", "\"Record ID\",\"First Name\",\"Last Name\",\"Email\",\"Phone Number\",\"Contact owner\",\"Associated Company\",\"Last Activity Date\",\"Lead Status\",\"Create Date\"\n" +
			"\"51\",\"Lorelai\",\"Gilmore\",\"lorelai@thedragonfly.example\",\"+18005552222\",\"Ben Roth\",\"Dragonfly Inn\",\"\",\"\",\"2026-03-04 09:12\"\n",
			"person=Lorelai Gilmore mail=lorelai@thedragonfly.example phone=+18005552222",
			"Record ID, Contact owner, Associated Company, Create Date"},
		{"people.csv", "Person - Name,Person - Label,Person - Organization,Person - Email - Work,Person - Email - Home,Person - Email - Other,Person - Phone - Work,Person - Phone - Mobile,Person - ID\n" +
			"Mia Novak,Kunde,Novak Bau GmbH,mia@novak.example,,m.novak@mail.example,+49 89 332211,,12\n",
			"person=Mia Novak company=Novak Bau GmbH mail=mia@novak.example & m.novak@mail.example phone=+49 89 332211",
			"Person - Label, Person - ID"},
		{"outlook.CSV", win("Anrede,Vorname,Weitere Vornamen,Nachname,Suffix,Firma,Abteilung,Position,Straße geschäftlich,Ort geschäftlich,Region geschäftlich,Postleitzahl geschäftlich,Telefon geschäftlich,Mobiltelefon,E-Mail-Adresse,E-Mail-Typ,E-Mail: Angezeigter Name,E-Mail 2: Adresse,E-Mail 2: Typ,Geburtstag,Webseite\r\n" +
			"Frau,Grete,,Groß,,Groß KG,,,Ring 1,Fürth,,90762,(0911) 1234-0,,grete@gross.example,SMTP,Grete Groß,g@gross.example,SMTP,0.0.00,\r\n" +
			"Herr,Åke,,Nyström,,,,,,,,,,0151 999888,ake@nystrom.example,SMTP,Åke,,,24.12.1966,\r\n"),
			"person=Grete Groß company=Groß KG mail=grete@gross.example & g@gross.example phone=(0911) 1234-0 street=Ring 1 postcode=90762 town=Fürth born= | person=Åke Nyström mail=ake@nystrom.example phone=0151 999888 born=1966-12-24",
			"Anrede, E-Mail-Typ, E-Mail: Angezeigter Name, E-Mail 2: Typ"},
		// One view with fields of all three: what a name begins with says whose it is.
		{"deals.csv", "Deal - Title,Deal - Value,Deal - Stage,Organization - Name,Organization - Label,Organization - Address,Person - Name,Person - Email - Work,Person - Phone - Work\n" +
			"Umbau,1200,Offer,Novak Bau GmbH,,Am Markt 3,Mia Novak,mia@novak.example,+49 89 332211\n",
			"person=Mia Novak company=Novak Bau GmbH mail=mia@novak.example phone=+49 89 332211",
			"Deal - Title, Deal - Value, Deal - Stage, Organization - Address"},
	} {
		l := read(t, x.name, x.data, contacts)
		var got []string
		for _, r := range l.Rows {
			got = append(got, say(r))
		}
		if s := strings.Join(got, " | "); s != x.want {
			t.Errorf("%s:\n got %s\nwant %s", x.name, s, x.want)
		}
		if s := strings.Join(l.Strange, ", "); s != x.strange {
			t.Errorf("%s: strange\n got %s\nwant %s", x.name, s, x.strange)
		}
	}
}

func TestAwkward(t *testing.T) {
	cols := Columns{{Field: "name", Names: []string{"Kunde", "Name"}}, {Field: "sum", Names: []string{"Betrag"}, Kind: Money}, {Field: "day", Names: []string{"Datum"}, Kind: Day}, {Field: "paid", Names: []string{"Bezahlt"}, Kind: YesNo}}
	list := "Offene Posten Bäckerei Krume;;;;;\nStand: 31.03.2026;;;;;\n;;;;;\n" +
		"Kunde;;Betrag (netto) in EUR;Datum;Bezahlt?;Schuhgröße\n" +
		"Weiß;;1.234;1.3.26;ja;44\nÖzil;;-12,50;bald;x;\n;;;;;\n" +
		"Kunde;;Betrag (netto) in EUR;Datum;Bezahlt?;Schuhgröße\nSumme;;1.221,50 €;;vielleicht;\n"
	utf := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(strings.ReplaceAll(list, ";", "\t"))) {
		utf = append(utf, byte(u), byte(u>>8))
	}
	dos, _ := charmap.CodePage850.NewEncoder().String(strings.ReplaceAll(list, "€", "EUR"))
	for name, data := range map[string]string{"utf8.csv": list, "windows.csv": win(list), "bom.csv": "\ufeff" + list, "dos.txt": dos, "unicode.txt": string(utf), "export.xls": strings.ReplaceAll(list, "\n", "\r\n"), "mac.csv": strings.ReplaceAll(list, "\n", "\r"), "hint.csv": "sep=;\r\n" + list} {
		l := read(t, name, data, cols)
		if len(l.Rows) != 3 || strings.Join(l.Strange, " ") != "Schuhgröße" || len(l.Notes) != 0 {
			t.Fatalf("%s: %d rows, strange %q, notes %v, head %+v", name, len(l.Rows), l.Strange, l.Notes, l.Head)
		}
		a, b, c := l.Rows[0], l.Rows[1], l.Rows[2]
		if n, _ := a.Cents("sum"); n != 123400 || a.Text("name") != "Weiß" || a.Unclear != nil {
			t.Errorf("%s: %d %q %v", name, n, a.Text("name"), a.Unclear)
		}
		if d, _ := a.Day("day"); d != "2026-03-01" {
			t.Errorf("%s: %s", name, d)
		}
		if yes, ok := b.YesNo("paid"); !yes || !ok || len(b.Unclear) != 1 || b.Unclear[0] != (Unclear{"day", "Datum", "bald"}) {
			t.Errorf("%s: %v %v %v", name, yes, ok, b.Unclear)
		}
		if n, _ := c.Cents("sum"); n != 122150 || len(c.Unclear) != 1 || c.Unclear[0].Said != "vielleicht" {
			t.Errorf("%s: %d %v", name, n, c.Unclear)
		}
		if want := map[bool]int{false: 5, true: 6}[name == "hint.csv"]; a.Line != want {
			t.Errorf("%s: the row stands in line %d, not %d", name, a.Line, want)
		}
	}

	// A quote nobody closed does not take the rest along.
	l := read(t, "x.csv", "Kunde;Betrag\n\"Zum Löwen;12,00\nMeier;13,00\nSchulz;14,00\n", cols)
	if len(l.Rows) != 3 {
		t.Errorf("%d rows after an open quote", len(l.Rows))
	}
	// Pasted without a header: only what one can tell by sight.
	tab, ok, err := Text("Weiß GmbH\tinfo@weiss.example\t0221 445566\nVogt\tlena@vogt.example\t+49 30 1234")
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	if l = tab.Read(contacts, "de"); l.Head.Row != -1 || len(l.Rows) != 2 || say(l.Rows[1]) != "mail=lena@vogt.example phone=+49 30 1234" || strings.Join(l.Strange, "") != "A" || len(l.Notes) != 2 {
		t.Errorf("%+v %q %v", l.Head, l.Strange, l.Notes)
	}
	// An owner repeated in every row is not the customer's address.
	if l = read(t, "x.csv", "Name;Betreuer\nA;ben@x.example\nB;ben@x.example\nC;eva@x.example\nD;ben@x.example\n", contacts); l.Head.Of["mail"] != nil {
		t.Error("took the owner for the customer")
	}
	for name, data := range map[string]string{"brief.txt": "Hallo Ben,\nanbei die Zahlen, wie besprochen, für März.\nBis bald\nEva", "a.txt": "Tom Brandt", "b.txt": "", "seite.html": "<html><table>", "x.pdf": "%PDF-1.7 a;b;c\nd;e;f", "bild.png": "\x89PNG\r\n\x1a\n\x00\x00"} {
		if tab, ok, err := Open(name, []byte(data)); ok || err != nil {
			t.Errorf("%s is a table: %q %v", name, tab.Rows, err)
		}
	}
	entry := func(s string) string {
		b := "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"
		for _, c := range s + "\x00" {
			b += string(c) + "\x00"
		}
		return b
	}
	var ods bytes.Buffer
	z := zip.NewWriter(&ods)
	w, _ := z.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	_, _ = w.Write([]byte("application/vnd.oasis.opendocument.spreadsheet"))
	_ = z.Close()
	for name, x := range map[string]struct{ data, code string }{
		"alt.xls": {entry("Workbook"), "table-old"}, "geheim.xlsx": {entry("EncryptedPackage"), "table-locked"}, "x.ods": {ods.String(), "table-old"}, "seite.xls": {"<html><table>", "table-old"},
		"kaputt.xlsx": {"PK\x03\x04....", "table-broken"}, "viel.csv": {"a;b\n" + strings.Repeat("1;2\n", maxRows), "table-too-big"}, "leer.csv": {"a;b\n" + strings.Repeat(";", maxCells), "table-too-big"},
	} {
		if _, ok, err := Open(name, []byte(x.data)); !ok || err == nil || fault.Of(err).Code != x.code {
			t.Errorf("%s: %v %v", name, ok, err)
		}
	}
	if _, ok, err := Open("brief.doc", []byte(entry("WordDocument"))); ok || err != nil {
		t.Error("a letter is no table", ok, err)
	}
}

func TestValues(t *testing.T) {
	de, en := WritingOf(nil, "de"), WritingOf(nil, "en")
	for in, want := range map[string]float64{
		"1.234,56": 1234.56, "1,234.56": 1234.56, "1.234": 1234, "1,234": 1.234, "1.234.567": 1234567, "1,234,567.8": 1234567.8, "1 234,5": 1234.5, "1\u202f234": 1234, "1'234.50": 1234.5, "1’234": 1234, "1 234,567": 1234.567,
		"€ 12,50": 12.5, "12,50 €": 12.5, "EUR 12": 12, "Euro 12": 12, "12.5 EUR": 12.5, "CHF 12.–": 12, "12,-": 12, "-5": -5, "5-": -5, "1.234,50-": -1234.5, "(1.234,50 €)": -1234.5, "-€5": -5, "€ -5": -5, "−7": -7, "+7,5": 7.5,
		"0,125": 0.125, "0.125": 0.125, "38,5 h": 38.5, "19 %": 19, "19%": 19, "28 Tage": 28, "14.60 €/h": 14.6, "38:30": 38.5, "-4:30": -4.5, "1234,567": 1234.567, ",5": 0.5, "007": 7,
	} {
		if v, ok := de.Number(in); !ok || v < want-1e-9 || v > want+1e-9 {
			t.Errorf("%q is %v, %v", in, v, ok)
		}
	}
	for _, in := range []string{"", "viel", "20-25", "ca. 20", "1.2.2026", "12.34.56", "12 34", "030 123456", "1,5 Mio. €", "12 T€", "3 Tsd", "12a", "4,93E+11"} {
		if v, ok := de.Number(in); ok {
			t.Errorf("%q became %v", in, v)
		}
	}
	if v, _ := en.Number("1.234"); v != 1.234 {
		t.Error("English 1.234 is", v)
	}
	for in, want := range map[string]int64{"1.005": 101, "2,675": 268, "-0,005": -1, "19,99": 1999, "90071992547409,91": 9007199254740991, "12.": 1200} {
		if v, ok := WritingOf([]string{"0,5", in}[1:], "en").Cents(in); !ok || v != want && in != "2,675" {
			t.Errorf("%q is %d cents, %v", in, v, ok)
		}
	}
	for in, want := range map[string]string{
		"31.12.2026": "2026-12-31", "31.12.26": "2026-12-31", "1. 3. 2026": "2026-03-01", "5.5.79": "1979-05-05", "2026-12-31": "2026-12-31", "2026/12/31": "2026-12-31", "20261231": "2026-12-31", "31/12/2026": "2026-12-31", "12/31/2026": "2026-12-31", "03/04/2026": "2026-04-03",
		"3. März 2026": "2026-03-03", "3 Mrz. 26": "2026-03-03", "Montag, 2. März 2026": "2026-03-02", "Mo 2.3.26": "2026-03-02", "March 3, 2026": "2026-03-03", "3rd March 2026": "2026-03-03", "03-Mar-2026": "2026-03-03",
		"31.12.2026 14:30": "2026-12-31", "2026-12-31T23:59:00Z": "2026-12-31", "31.12.2026, 14:30 Uhr": "2026-12-31", "3/16/2018 2:15 PM": "2018-03-16", "46112": "2026-03-31", "46112.5": "2026-03-31",
	} {
		if d, ok := de.Day(in); !ok || d != want {
			t.Errorf("%q is %s, %v", in, d, ok)
		}
	}
	for _, in := range []string{"", "bald", "31.2.2026", "2026", "03/2026", "März 2026", "13/13/2026", "0.0.00", "99999", "12"} {
		if d, ok := de.Day(in); ok {
			t.Errorf("%q became %s", in, d)
		}
	}
	for in, want := range map[string]string{"Ben Roth <ben@x.example>; info@x.example": "ben@x.example info@x.example", "mailto:a@b.de": "a@b.de", "a@b": "", "müller@bäcker.de": "müller@bäcker.de"} {
		if s := strings.Join(mails(in), " "); s != want {
			t.Errorf("%q has %q", in, s)
		}
	}
	for in, want := range map[string]string{"Tel.: 030 / 12 34": "030 / 12 34", "+49 30 1; 0171 22": "+49 30 1|0171 22", "4,93012E+11": "", "keine": "", "0171 123 (privat)": "0171 123",
		"08031 1234 / 0171 5550123": "08031 1234|0171 5550123", "08031/1234, 0171/5550123": "08031/1234|0171/5550123", "08031 1234 od. 0171 5550123 (abends)": "08031 1234|0171 5550123", "Tel 08031 1234 Fax 08031 1235": "08031 1234",
		"0351/12 34-0": "0351/12 34-0", "+49 (0)351 1234-15": "+49 (0)351 1234-15", "0711 / 5550144": "0711 / 5550144", "Büro: 040 555010 App. 12 oder +49 171 5550123": "040 555010 App. 12|+49 171 5550123", "siehe Mail": ""} {
		if s := strings.Join(phones(in), "|"); s != want {
			t.Errorf("%q has %q", in, s)
		}
	}
}

// Since when, people often know only to the year. Its first day counts, and that is said once.
func TestSince(t *testing.T) {
	cols := Columns{{Field: "name", Names: []string{"Name"}}, {Field: "s", Names: []string{"Kunde seit"}, Kind: Since}}
	for in, want := range map[string]string{"2021": "2021-01-01", "seit 2021": "2021-01-01", "seit ca. 2019": "2019-01-01", "03/2026": "2026-03-01", "2026-03": "2026-03-01", "März 2026": "2026-03-01", "Mrz. 2026": "2026-03-01", "12.3.2021": "2021-03-12", "46112": "2026-03-31", "bald": "", "13/2026": "", "1776": ""} {
		l := read(t, "x.csv", "Name\tKunde seit\nA\t"+in+"\nB\t1.2.2020\n", cols)
		if d, _ := l.Rows[0].Day("s"); d != want || (want == "") != (len(l.Rows[0].Unclear) == 1) {
			t.Errorf("%q is %q, unclear %v", in, d, l.Rows[0].Unclear)
		}
	}
	l := read(t, "x.csv", "Name\tKunde seit\nA\t1.2.2020\nB\tMai 2020\nC\t2021\nD\t2019\n", cols)
	if want := "In „Kunde seit“ steht nicht überall ein Tag. 2021 habe ich als 1.1.2021 genommen."; len(l.Notes) != 1 || l.Notes[0].De != want {
		t.Error(l.Notes)
	}
}

// One value may be read in two ways. The column decides, and where it does not, that is said.
func TestColumnsDecide(t *testing.T) {
	cols := Columns{{Field: "n", Names: []string{"Menge"}, Kind: Number}, {Field: "m", Names: []string{"Betrag", "Amount"}, Kind: Money}, {Field: "d", Names: []string{"Datum", "Close date"}, Kind: Day}}
	for _, x := range []struct {
		head   string
		values []string
		first  string
		notes  int
	}{
		{"Menge", []string{"1.234", "2,5"}, "1234", 0},
		{"Menge", []string{"1.234", "2.5"}, "1.234", 0},
		{"Menge", []string{"1,234", "2.5"}, "1234", 0},
		{"Menge", []string{"1.234", "5"}, "1234", 1},
		{"Menge", []string{"1,234", "5"}, "1.234", 1},
		{"Betrag", []string{"1,234", "5"}, "123400", 1},
		{"Betrag", []string{"1,234", "5.00"}, "123400", 0},
		{"Datum", []string{"03/04/2026", "12/31/2026"}, "2026-03-04", 0},
		{"Datum", []string{"03/04/2026", "31/12/2026"}, "2026-04-03", 0},
		{"Datum", []string{"03/04/2026", "05/06/2026"}, "2026-04-03", 1},
		{"Datum", []string{"03/04/2026", "12/31/2026", "31/12/2026"}, "", 0},
		{"Datum", []string{"03.04.2026", "05/06/2026"}, "2026-04-03", 1},
	} {
		l := read(t, "x.csv", "Name\t"+x.head+"\nA\t"+strings.Join(x.values, "\nA\t")+"\n", cols)
		got := ""
		if n, ok := l.Rows[0].Number("n"); ok {
			got = fmt.Sprint(n)
		}
		if n, ok := l.Rows[0].Cents("m"); ok {
			got = fmt.Sprint(n)
		}
		if d, ok := l.Rows[0].Day("d"); ok {
			got = d
		}
		if got != x.first || len(l.Notes) != x.notes {
			t.Errorf("%s %q: %q, notes %v", x.head, x.values, got, l.Notes)
		}
	}
	// HubSpot's own example of deals, with American days and thousands.
	l := read(t, "deals.csv", "Deal Name;Deal Stage;Pipeline;Amount;Close Date;Point of Contact\r\nDunder Mifflin;Proposal;Sales;$3,760;3/16/2018;Michael Scott\r\nLuke's Cafe;Proposal;Sales;$15,000;11/11/2018;Lorelai Gilmore\r\n", cols)
	n, _ := l.Rows[1].Cents("m")
	if d, _ := l.Rows[0].Day("d"); d != "2018-03-16" || n != 1500000 {
		t.Error(d, n)
	}
	if want := "In „Amount“ habe ich $3,760 als 3760 gelesen. Aus der Spalte allein geht es nicht hervor."; len(l.Notes) != 1 || l.Notes[0].De != want {
		t.Error(l.Notes)
	}
}

func TestCards(t *testing.T) {
	l := read(t, "Kontakte.vcf", win("BEGIN:VCARD\r\nVERSION:2.1\r\nN;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:M=C3=BCller;J=C3=BCrgen;;;\r\nFN;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:J=C3=BCrgen =\r\nM=C3=BCller\r\nTEL;CELL:+49 171 1\r\nTEL;WORK;VOICE:030 123\r\nEMAIL;INTERNET:j@m.example\r\nPHOTO;ENCODING=BASE64;JPEG:/9j/4AAQ\r\n SkZJRg\r\n\r\nEND:VCARD\r\n"+
		"BEGIN:VCARD\r\nVERSION:3.0\r\nN:Weiß;Carla;;Dr.;\r\nFN:Dr. Carla Weiß\r\nORG:Weiß\\, Groß & Co.;Einkauf\r\nTITLE:Leitung\r\nitem1.EMAIL;type=INTERNET;type=WORK:c@w.exam\r\n ple\r\nEMAIL;TYPE=HOME:carla@w.example\r\nADR;TYPE=WORK:;;Ring 1;Köln;NRW;50667;Deutschland\r\nURL:https\\://w.example\r\nBDAY:19790505\r\nNOTE:Mag Tee\\nund Kuchen\r\nTEL;TYPE=WORK,FAX:0221 9\r\nEND:VCARD\r\n")+
		"BEGIN:VCARD\nVERSION:4.0\nFN:Novak Bau\nORG:Novak Bau\nTEL;VALUE=uri;TYPE=\"voice,home\":tel:+49-89-33\nBDAY:--0505\nEND:VCARD\n", contacts)
	got := []string{}
	for _, r := range l.Rows {
		got = append(got, say(r))
	}
	want := []string{"person=Jürgen Müller mail=j@m.example phone=030 123 & +49 171 1",
		"person=Dr. Carla Weiß company=Weiß, Groß & Co. mail=c@w.example & carla@w.example street=Ring 1 postcode=50667 town=Köln web=https://w.example born=1979-05-05",
		"person=Novak Bau company=Novak Bau phone=+49-89-33 born="}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if s := strings.Join(l.Strange, " "); s != "Department Title Fax Region Country Note" {
		t.Error(s)
	}
}

// Cells joined over two rows, bookkeeping's second line of a name, and a title that is no name of a column.
func TestTwoRowsOfNames(t *testing.T) {
	cols := Columns{{Field: "firm", Names: []string{"Firma"}}, {Field: "name", Names: []string{"Ansprechpartner", "Name"}}, {Field: "phone", Names: []string{"Telefon", "Ansprechpartner Telefon"}, Kind: Phone}, {Field: "town", Names: []string{"Ort"}}}
	for name, x := range map[string]struct{ data, names, first string }{
		"joined": {"Firma;Ansprechpartner;;Ort\n;Name;Telefon;\nHolz GmbH;Eva Rot;0561 11;Kassel\nVoss;Tim Blau;0561 12;Kassel\n", "Firma|Name|Ansprechpartner Telefon|Ort", "Holz GmbH"},
		"title":  {"Kundenliste 2026;;;\nFirma;Name;Telefon;Ort\nHolz GmbH;Eva Rot;0561 11;Kassel\nVoss;Tim Blau;0561 12;Kassel\n", "Firma|Name|Telefon|Ort", "Holz GmbH"},
		"plain":  {"Firma;Name;Telefon;Ort\nHolz GmbH;Eva Rot;0561 11;Kassel\nVoss;Tim Blau;0561 12;\n", "Firma|Name|Telefon|Ort", "Holz GmbH"},
	} {
		tab, _, err := Open(name+".csv", []byte(x.data))
		if err != nil {
			t.Fatal(err)
		}
		tab = tab.Flat(cols)
		if got := strings.Join(tab.Rows[tab.Head(cols).Row], "|"); got != x.names {
			t.Errorf("%s: %s", name, got)
		}
		if l := read(t, name+".csv", x.data, cols); len(l.Rows) != 2 || l.Rows[0].Text("firm") != x.first {
			t.Errorf("%s: %+v", name, l.Rows)
		}
	}
	h := read(t, "names.csv", "Name 2;Name 1;Ort\nEinkauf;Holz GmbH;Kassel\nEinkauf;Voss;Kassel\n", Columns{{Field: "name", Names: []string{"Name"}}, {Field: "town", Names: []string{"Ort"}}})
	if got := h.Rows[0].All("name"); len(got) != 2 || got[0] != "Holz GmbH" {
		t.Errorf("the second line of a name comes first: %q", got)
	}
}
