package bring

import (
	"fmt"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/table"
	"github.com/eigen-hq/eigen-kit/words"
)

func read(t *testing.T, as Kind, of map[string]string, s string) (List, bool) {
	t.Helper()
	tab, ok, err := table.Open("x.csv", []byte(s))
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	return Read(tab, as, of, Usual{Vat: vat.Full, Days: 14, Lang: "de"})
}

func (r Row) String() string {
	var s string
	for _, x := range r.Says {
		s += " | " + x.De
	}
	if r.Out != (words.T{}) {
		s += " | OUT " + r.Out.De
	}
	return s
}

func TestContacts(t *testing.T) {
	for _, x := range []struct {
		name, list string
		kind       Kind
		want       []string
	}{
		{"what Lexware Office writes", "Kundennummer;Firmenname;Umsatzsteuer ID;Anrede;Vorname;Nachname;Straße (Rechnungsadresse);Ort (Rechnungsadresse);PLZ (Rechnungsadresse);Land (Rechnungsadresse);Geschäftlich (E-Mail);IBAN;Vorname (Ansprechpartner);Nachname (Ansprechpartner)\n" +
			"10001;Bäckerei Weiß GmbH;DE123456788;;;;Mühlenstr. 4;Köln;50667;DE;info@weiss.example;DE89370400440532013000;Jana;Weiß\n10002;;;Herr;Can;Öztürk;Hafenstraße 12;Dresden;1067;;can@oeztuerk.example;;;\n", Customers,
			[]string{"10001 Bäckerei Weiß GmbH/Jana Weiß, Mühlenstr. 4, 50667 Köln DE, info@weiss.example DE123456788 DE89370400440532013000", "10002 Can Öztürk (private)/, Hafenstraße 12, 01067 Dresden DE, can@oeztuerk.example  "}},
		{"a list of one's own", "Name;Vorname;PLZ/Ort;USt-ID;IBAN;Land;Zahlungsziel\nVogt;Lena;10115 Berlin;falsch;DE12;Österreich;30\n;;;;;;\n", Customers,
			[]string{"0 Lena Vogt (private)/, , 10115 Berlin AT,    30 days | Die USt-IdNr. „falsch“ kann nicht stimmen, ich lasse sie weg. | Die IBAN „DE12“ kann nicht stimmen, ich lasse sie weg."}},
		{"suppliers", "Lieferantennummer;Firma;E-Mail\n70123;Holz Krause;post@krause.example\n12;;x@y.example", Suppliers,
			[]string{"70123 Holz Krause/, ,   DE, post@krause.example  ", "0 (private)/, ,   DE, x@y.example   | OUT Hier fehlt der Name."}},
	} {
		l, ok := read(t, "", nil, x.list)
		if !ok || l.Kind != x.kind || len(l.Contacts) != len(x.want) {
			t.Errorf("%s: %v %+v", x.name, ok, l)
			continue
		}
		for i, c := range l.Contacts {
			p := c.Party
			who := p.Name
			if c.Private {
				who = strings.TrimSpace(who + " (private)")
			}
			got := fmt.Sprintf("%d %s/%s, %s, %s %s %s, %s %s %s", c.Number, who, p.Contact, p.Street, p.Zip, p.City, p.Country, p.Email, p.VatID, c.IBAN)
			if c.Days != 0 {
				got += fmt.Sprintf(" %d days", c.Days)
			}
			if got += c.String(); got != x.want[i] {
				t.Errorf("%s:\n got %q\nwant %q", x.name, got, x.want[i])
			}
		}
	}
	// Each layout of the big programs: who is a person, whose number counts, who is which of the two.
	for list, want := range map[string]string{
		"Kunden-Nr.;Anrede;Firma;Name;Vorname\n10001;Firma;Weber GmbH;Weber;Anna\n1002;Herr;;Müller;Peter\n;;;Lang KG;\n":                                                   "customers: 10001 10001 Weber GmbH/Anna Weber, 1002 0 Peter Müller*, 0 Lang KG",
		"Kunden-Nr.;Organisation;Kategorie;Debitoren-Nr.;Kreditoren-Nr.;PLZ;Land\n1001;Holz AG;Kunde;10001;;1067;Deutschland\n1002;Lack AG;Lieferant;;70001;8001;Schweiz\n": "customers: 1001 10001 Holz AG 01067, 70001 70001 Lack AG 8001 (suppliers)",
		"Kundennummer;Lieferantennummer;Firmenname\n10001;;Holz AG\n;70001;Lack AG\n":                                                                                       "customers: 10001 10001 Holz AG, 70001 70001 Lack AG (suppliers)",
		"Name;Straße;PLZ;Ort;Stundensatz\nWeber;Weg 1;50667;Köln;95,00\n":                                                                                                   "customers: 0 Weber 50667",
		"Nummer;Firma;PLZ;Ort;E-Mail;Saldo\n10001;Weber;50667;Köln;a@b.example;0,00\n":                                                                                      "customers: 10001 10001 Weber 50667",
	} {
		l, ok := read(t, "", nil, list)
		var got []string
		for _, c := range l.Contacts {
			s := strings.TrimSpace(fmt.Sprint(c.Said, " ", c.Number)) + " " + c.Party.Name
			if c.Private {
				s += "*"
			}
			if c.Party.Contact != "" {
				s += "/" + c.Party.Contact
			}
			if s = strings.TrimSpace(s + " " + c.Party.Zip); c.Kind != l.Kind {
				s += " (" + string(c.Kind) + ")"
			}
			got = append(got, s)
		}
		if s := string(l.Kind) + ": " + strings.Join(got, ", "); !ok || s != want {
			t.Errorf("%s\n got %s\nwant %s", list, s, want)
		}
	}
	if l, ok := read(t, Suppliers, nil, "Firma;Ort\nKrause;Köln"); !ok || l.Kind != Suppliers || l.Contacts[0].Kind != Suppliers {
		t.Error("whoever gives the list knows what it is", l)
	}
}

func TestPrices(t *testing.T) {
	l, ok := read(t, "", nil, "Artikelnummer;Bezeichnung;Beschreibung;Einheit;Verkaufspreis (netto);Verkaufspreis (brutto);Steuersatz\n"+
		"A1;Montage;vor Ort;Std.;68,00;80,92;19 %\nA2;Fachbuch;;Stk;;21,40;7,00\nA3;Anfahrt;;Zone;35,00;;16\nA4;Rabatt;;psch.;;;\n")
	want := []string{"Montage/vor Ort hour 68.00 19", "Fachbuch/ piece 20.00 7 | Aus dem Preis mit Umsatzsteuer ausgerechnet.",
		"Anfahrt/ piece 35.00  | Die Einheit „Zone“ kenne ich nicht, ich nehme Stück. | Den Steuersatz „16“ kenne ich nicht, ich nehme den üblichen.", "Rabatt/ flat 0.00  | OUT Hier fehlt der Preis."}
	if !ok || l.Kind != Prices || len(l.Prices) != len(want) || strings.Join(l.Strange, " ") != "Artikelnummer" {
		t.Fatalf("%v %+v", ok, l)
	}
	for i, p := range l.Prices {
		if got := fmt.Sprintf("%s/%s %s %s %s", p.Title, p.Text, p.Unit, p.Price.Decimal(), p.Vat) + p.String(); got != want[i] {
			t.Errorf("got %q, want %q", got, want[i])
		}
	}
	if l, ok = read(t, "", nil, "Leistung;Preis\nStunde Beratung;95\n"); !ok || l.Prices[0].Price != 9500 {
		t.Errorf("%v %+v", ok, l)
	}
	l, _ = read(t, "", nil, "Bezeichnung;VK netto;USt;Währung\nKilometer;0,125;19;EUR\nSchraube;0,004;19;\nHeilbehandlung;50,00;steuerfrei;\nPorto;5,00;0;\nSkript;9,00;7;CHF\n")
	want = []string{"Kilometer 0.13 19 false | Auf ganze Cent gerundet, in der Liste stehen 0,125.", "Schraube 0.00 19 false | OUT Der Preis ist kleiner als ein Cent. Schreib ihn für mehr auf einmal auf, etwa für 100 Stück.",
		"Heilbehandlung 50.00  true", "Porto 5.00  true", "Skript 9.00 7 false | OUT Der Preis ist in Schweizer Franken. Ich kann hier nur Preise in Euro mitnehmen."}
	for i, p := range l.Prices {
		if got := fmt.Sprintf("%s %s %s %v", p.Title, p.Price.Decimal(), p.Vat, p.None) + p.String(); got != want[i] {
			t.Errorf("got %q, want %q", got, want[i])
		}
	}
}

func TestInvoices(t *testing.T) {
	for _, x := range []struct {
		name, list string
		want       []string
		note       string
	}{
		{"with what is open", "Kunde;Belegnummer;Datum;Fälligkeit;Rechnungsbetrag;Zahlungen;Offen\nMüller GmbH;RE-17;03.11.2026;17.11.2026;1.190,00;500,00;690,00\n;RE-18;05.11.2026;;119,00;;119,00\nVogt;RE-19;06.11.2026;20.11.2026;50,00;50,00;0,00\nSumme;;;;1.359,00;550,00;809,00\n",
			[]string{"RE-17 Müller GmbH 2026-11-03 2026-11-17 1190.00 690.00 19:579.83+110.17", "RE-18 Müller GmbH 2026-11-05 2026-11-19 119.00 119.00 19:100.00+19.00 | Wann sie fällig war, steht nicht da. Ich nehme 19. November 2026, nach eurer üblichen Frist.",
				"RE-19 Vogt 2026-11-06 2026-11-20 50.00 0.00 19:42.02+7.98 | OUT Schon bezahlt."}, ""},
		{"with a state, net and gross", "Rechnungsnummer,Status,Rechnungsdatum,Fällig am,Kunde,Betrag netto,Betrag brutto\nR1,Überfällig,2026-10-01,2026-10-15,A,100.00,107.00\nR2,Bezahlt,2026-10-01,2026-10-15,B,100.00,119.00\nR3,Entwurf,2026-10-01,2026-10-15,C,100.00,119.00\nR4,Offen,2026-10-01,2026-10-15,D,200.00,226.00\nR5,Offen,2026-10-01,2026-10-15,E,80.00,80.00\nR6,Storniert,2026-10-01,2026-10-15,E,80.00,80.00\n",
			[]string{"R1 A 2026-10-01 2026-10-15 107.00 107.00 7:100.00+7.00", "R2 B 2026-10-01 2026-10-15 119.00 119.00 19:100.00+19.00 | OUT Schon bezahlt.", "R3 C 2026-10-01 2026-10-15 119.00 119.00 19:100.00+19.00 | OUT Das ist noch ein Entwurf.",
				"R4 D 2026-10-01 2026-10-15 226.00 226.00 19:100.00+19.00 7:100.00+7.00", "R5 E 2026-10-01 2026-10-15 80.00 80.00 :80.00+0.00", "R6 E 2026-10-01 2026-10-15 80.00 80.00 :80.00+0.00 | OUT Sie ist storniert."}, ""},
		{"only sums", "Rechnung;Firma;Datum;Betrag\n2026-04;Weber;24.12.2026;-20,00\n2026-05;Weber;24.12.2026;12,34\n2026-06;;24.12.2026;bald\n",
			[]string{"2026-04 Weber 2026-12-24 2027-01-07 -20.00 -20.00 19:-16.81+-3.19 | Wann sie fällig war, steht nicht da. Ich nehme 7. Januar 2027, nach eurer üblichen Frist. | OUT Hier bekommt der Kunde Geld. Das nehme ich nicht mit.",
				"2026-05 Weber 2026-12-24 2027-01-07 12.34 12.34 19:10.37+1.97 | Wann sie fällig war, steht nicht da. Ich nehme 7. Januar 2027, nach eurer üblichen Frist.",
				"2026-06 Weber 2026-12-24 2027-01-07 0.00 0.00 19:0.00+0.00 | Bei „Betrag“ steht „bald“, das verstehe ich nicht. | Wann sie fällig war, steht nicht da. Ich nehme 7. Januar 2027, nach eurer üblichen Frist. | OUT Hier fehlt der Betrag."}, "nicht, welche Rechnungen schon bezahlt sind"},
		{"paid or not", "Invoice number;Customer;Invoice date;Total;Paid\n1;A;2026-01-02;10,00;yes\n2;A;2026-01-02;10,00;no\n3;A;2026-01-02;10,00;4,00\n4;A;2026-01-02;10,00;03.02.2026\n",
			[]string{"1 OUT", "2 A 2026-01-02 2026-01-16 10.00 10.00", "3 A 2026-01-02 2026-01-16 10.00 6.00", "4 OUT"}, ""},
	} {
		l, ok := read(t, "", nil, x.list)
		if !ok || l.Kind != Invoices || len(l.Invoices) != len(x.want) {
			t.Errorf("%s: %v %+v", x.name, ok, l)
			continue
		}
		for i, v := range l.Invoices {
			var g []string
			for _, x := range v.Groups {
				g = append(g, fmt.Sprintf("%s:%s+%s", x.Vat, x.Net.Decimal(), x.Tax.Decimal()))
			}
			got := fmt.Sprintf("%s %s %s %s %s %s %s", v.Number, v.Name, v.Day, v.Due, v.Gross.Decimal(), v.Open.Decimal(), strings.Join(g, " ")) + v.String()
			if n, out, _ := strings.Cut(x.want[i], " "); out == "OUT" {
				if v.Number != n || v.Out == (words.T{}) {
					t.Errorf("%s: %s comes along: %s", x.name, n, got)
				}
			} else if !strings.HasPrefix(got, x.want[i]) || x.note == "" && i == 0 && got != x.want[i] {
				t.Errorf("%s:\n got %q\nwant %q", x.name, got, x.want[i])
			}
		}
		if notes := fmt.Sprint(l.Notes); !strings.Contains(notes, x.note) || x.note == "" && len(l.Notes) > 0 {
			t.Errorf("%s: notes %s", x.name, notes)
		}
	}
}

// What stays out says why, and what comes along is worth what the list says.
func TestWhichInvoicesWait(t *testing.T) {
	head := "Rechnungsnummer;Kunde;Datum;Fälligkeit;Betrag;"
	for _, x := range []struct{ more, row, want string }{
		{"Bezahlt", "119,00", "81.00"},
		{"Zahlungseingang", "03.02.2026", "Schon bezahlt."}, {"Zahlungseingang", "03.02.26", "Schon bezahlt."}, {"Zahlungseingang", "", "200.00"}, {"Bezahlt", "am 03.02.2026", "Schon bezahlt."},
		{"Status", "Bezahlt am 03.03.2026", "Schon bezahlt."}, {"Status", "Vollständig bezahlt", "Schon bezahlt."}, {"Status", "überwiesen", "Schon bezahlt."}, {"Status", "nicht bezahlt", "200.00"}, {"Status", "Überfällig", "200.00"},
		{"Status", "Teilbezahlt", "Ein Teil"}, {"Status", "teilweise bezahlt", "Ein Teil"}, {"Status;Offen", "Teilbezahlt;50,00", "50.00"},
		{"Status", "Uneinbringlich", "Das alte Programm hat sie schon aufgegeben."}, {"Status", "ausgebucht", "Das alte Programm hat sie schon aufgegeben."}, {"Status", "Inkasso", "Sie liegt schon beim Inkasso."},
		{"Belegstatus;Zahlungsstatus", "Entwurf;offen", "Das ist noch ein Entwurf."}, {"Zahlungsstatus;Belegstatus", "offen;Entwurf", "Das ist noch ein Entwurf."},
		{"Belegart", "Mahnung", "Das ist eine Mahnung"}, {"Belegart", "Proforma-Rechnung", "Das ist keine Rechnung von euch."},
		{"Währung", "USD", "Sie ist in US-Dollar."}, {"Währung", "EUR", "200.00"}, {"Offen", "$50.00", "Sie ist in US-Dollar."}, {"Offen", "50,00 CHF", "Sie ist in Schweizer Franken."}, {"Offen (GBP)", "50,00", "Sie ist in britischen Pfund."},
		{"Offen", "205,00", "200.00 mehr offen"},
	} {
		l, ok := read(t, "", nil, head+x.more+"\n1;A;01.02.2026;15.02.2026;200,00;"+x.row+"\n")
		if !ok || len(l.Invoices) != 1 {
			t.Errorf("%s %s: %+v", x.more, x.row, l)
			continue
		}
		i := l.Invoices[0]
		got := i.Out.De
		if got == "" {
			if got = i.Open.Decimal(); len(i.Says) > 0 {
				got += i.String()
			}
		}
		want, says, _ := strings.Cut(x.want, " mehr")
		if !strings.HasPrefix(got, want) || says != "" && !strings.Contains(got, says) {
			t.Errorf("%s %q: %s, want %s", x.more, x.row, got, x.want)
		}
	}
	// The number of a day in a spreadsheet looks like 11900 too.
	if l, _ := read(t, "", nil, head+"Bezahlt\n1;A;01.02.2026;15.02.2026;20000,00;11900,00\n"); l.Invoices[0].Open != 810000 {
		t.Error("open is", l.Invoices[0].Open.Decimal())
	}
	// Whose it is: by the name, by the number where the row has only that, or as in the row above.
	l, _ := read(t, "", nil, "Nr.;Datum;Kundennummer;Kunde;Zahlbar;Netto\n1;01.02.2026;1005;Weber;14 Tage netto;100\n2;01.02.2026;1006;;sofort;100\n3;01.02.2026;1005;;30;100\n4;01.02.2026;;;;100\n")
	var got []string
	for _, i := range l.Invoices {
		got = append(got, fmt.Sprintf("%s %s/%s", i.Number, i.Said, i.Name))
	}
	if s := strings.Join(got, ", "); s != "1 1005/Weber, 2 1006/, 3 1005/Weber, 4 1005/Weber" || !strings.Contains(fmt.Sprint(l.Notes), "eure üblichen 19 % dazugerechnet") {
		t.Error(s, l.Notes)
	}
	if l, _ = read(t, "", nil, "Rechnung;Datum;Name;Vorname;Zahlungsziel;Betrag\n1;01.02.2026;Müller;Peter;14 Tage netto;1\n2;01.02.2026;Weber KG;;sofort;1\n"); l.Invoices[0].Name != "Peter Müller" || !l.Invoices[0].Private || l.Invoices[1].Private ||
		l.Invoices[0].Due.String() != "2026-02-15" || l.Invoices[1].Due.String() != "2026-02-01" {
		t.Errorf("%+v", l.Invoices)
	}
	// What suppliers want is not what customers owe.
	for _, s := range []string{"Belegnummer;Lieferant;Belegdatum;Betrag\n1;Holz;01.02.2026;119,00\n", "Belegnummer;Kreditor;Name;Belegdatum;Betrag\n1;70001;Holz;01.02.2026;119,00\n"} {
		if l, ok := read(t, "", nil, s); !ok || l.Kind != Bills || len(l.Invoices) != 0 {
			t.Errorf("%v %+v", ok, l)
		}
	}
	if l, _ := read(t, Suppliers, nil, "Nummer;Name;Datum;Betrag\n1;Holz;01.02.2026;119,00\n"); l.Kind != Bills {
		t.Error("given with the suppliers it is", l.Kind)
	}
}

func TestNamedByHand(t *testing.T) {
	s := "Für;Zettel;Geschrieben;Kommt noch\nWeber;77;01.12.2026;119,00\n"
	if l, ok := read(t, "", nil, s); ok || strings.Join(l.Strange, " ") != "Für Zettel Geschrieben Kommt noch" {
		t.Errorf("%v %+v", ok, l)
	}
	// One gap in a table of one's own is asked about, and the answer is all it takes.
	gap := "Wer;Rechnung;Geschrieben;Betrag;Rest\nWeber;77;01.12.2026;119,00;19,00\n"
	if l, ok := read(t, "", nil, gap); !ok || l.Kind != Invoices || l.Missing != "day" || strings.Join(l.Strange, " ") != "Geschrieben" || len(l.Invoices) != 0 {
		t.Errorf("%v %+v", ok, l)
	}
	if l, ok := read(t, Invoices, map[string]string{"day": "Geschrieben"}, gap); !ok || l.Missing != "" || len(l.Invoices) != 1 || l.Invoices[0].Open != 1900 || l.Invoices[0].Name != "Weber" {
		t.Errorf("%v %+v", ok, l)
	}
	l, ok := read(t, Invoices, map[string]string{"name": "Für", "number": "Zettel", "day": "geschrieben", "open": "Kommt noch", "nothing": "Geschrieben"}, s)
	if !ok || len(l.Invoices) != 1 || l.Invoices[0].Open != 11900 || l.Invoices[0].Name != "Weber" || l.Invoices[0].Day.String() != "2026-12-01" || l.Invoices[0].Out != (words.T{}) {
		t.Errorf("%v %+v", ok, l)
	}
	// One name is not enough to be a price list, and a letter is none at all.
	if _, ok := read(t, "", nil, "Farbe;Form\nrot;rund\n"); ok {
		t.Error("understood nonsense")
	}
}
