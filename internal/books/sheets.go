package books

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/accounts"
	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/audit"
	"github.com/eigen-hq/eigen-erp/internal/datev"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
)

// The tables an auditor gets, in German as they are read there. Each holds what belongs to the years
// asked for, and what that points to: an invoice of December paid in January is in both years.

// sheet is a table with where its rows come from. row turns what was read into rows of the table;
// without it they are written as they are. ?1 and ?2 are the first and the last day.
type sheet struct {
	audit.Table
	sql string
	row func(v []any, put func(...any) error) error
}

const (
	within    = ` BETWEEN ?1 AND ?2`
	yearDocs  = `SELECT id FROM document WHERE issued_at<>'' AND brought=0 AND day` + within
	yearBills = `SELECT id FROM expense WHERE state<>'gone' AND (day` + within + ` OR day='' AND substr(at,1,10)` + within + `)`
	// and with a paper every other one it stands for or is accounted for in
	docs = `WITH RECURSIVE d(id) AS (
	  SELECT id FROM document WHERE issued_at<>'' AND (brought=0 AND day` + within + ` OR id IN (SELECT document FROM payment WHERE document IS NOT NULL AND day` + within + `)
	    OR id IN (SELECT document FROM reminder WHERE day` + within + `) OR id IN (SELECT document FROM loss WHERE day` + within + `))
	  UNION SELECT x.refers FROM document x JOIN d ON x.id=d.id WHERE x.refers IS NOT NULL
	  UNION SELECT x.merged FROM document x JOIN d ON x.id=d.id WHERE x.merged IS NOT NULL
	  UNION SELECT x.replaces FROM document x JOIN d ON x.id=d.id WHERE x.replaces IS NOT NULL
	  UNION SELECT x.id FROM document x JOIN d ON x.merged=d.id) SELECT id FROM d`
	bills     = `SELECT id FROM expense WHERE id IN (` + yearBills + `) OR state<>'gone' AND id IN (SELECT expense FROM payment WHERE expense IS NOT NULL AND day` + within + `)`
	dropped   = `SELECT id FROM expense WHERE state='gone' AND (day` + within + ` OR day='' AND substr(at,1,10)` + within + `)`
	pays      = `SELECT id FROM payment WHERE day` + within + ` OR document IN (` + yearDocs + `) OR expense IN (` + yearBills + `)`
	losses    = `SELECT id FROM loss WHERE day` + within + ` OR document IN (` + yearDocs + `)`
	moves     = `SELECT id FROM entry WHERE day` + within + ` OR id IN (SELECT entry FROM payment WHERE id IN (` + pays + `))`
	contracts = `SELECT id FROM contract WHERE id IN (SELECT contract FROM document WHERE id IN (` + docs + `)) OR substr(at,1,10)<=?2 AND state<>'ended' AND (until='' OR until>=?1)`
	timeSpent = `SELECT id FROM worked WHERE day` + within + ` OR document IN (` + yearDocs + `)`
	jobsDone  = `SELECT id FROM project WHERE id IN (SELECT project FROM document WHERE id IN (` + docs + `)) OR id IN (SELECT project FROM expense WHERE id IN (` + bills + `))
	  OR id IN (SELECT project FROM contract WHERE id IN (` + contracts + `)) OR id IN (SELECT project FROM worked WHERE id IN (` + timeSpent + `))`
	people = `SELECT id FROM partner WHERE id IN (SELECT partner FROM document WHERE id IN (` + docs + `)) OR id IN (SELECT partner FROM expense WHERE id IN (` + bills + `)) OR id IN (SELECT person FROM expense WHERE id IN (` + bills + `))
	  OR id IN (SELECT partner FROM contract WHERE id IN (` + contracts + `)) OR id IN (SELECT partner FROM project WHERE id IN (` + jobsDone + `))`
)

// changes are the changes of the log that belong to what is handed over. Hours are in it only when
// they are handed over with names: the log would give them away.
func changes(names bool) string {
	s := `SELECT c.id FROM kit_change c JOIN kit_act a ON a.id=c.act WHERE c.tbl='document' AND c.rid IN (` + docs + `) OR c.tbl='expense' AND (c.rid IN (` + bills + `) OR c.rid IN (` + dropped + `))
	  OR c.tbl='entry' AND c.rid IN (` + moves + `) OR c.tbl='payment' AND c.rid IN (` + pays + `) OR c.tbl='loss' AND c.rid IN (` + losses + `)
	  OR substr(a.at,1,10)` + within + ` AND (c.tbl IN ('setting','account','month','reminder','lost_paper','howto','vat_return') OR c.tbl='payment' AND c.kind='d'
	    OR c.tbl='partner' AND c.rid IN (` + people + `) OR c.tbl='contract' AND c.rid IN (` + contracts + `))`
	if names {
		s += ` OR c.tbl='worked' AND (c.rid IN (` + timeSpent + `) OR c.kind='d' AND substr(a.at,1,10)` + within + `)`
	}
	return s
}

func yesNo(col string) string { return `CASE WHEN ` + col + ` THEN 'ja' ELSE 'nein' END` }

// inGerman puts German words for what a column holds; what has none stays as it is.
func inGerman(col string, m map[string]string) string {
	s := `CASE ` + col
	for _, k := range slices.Sorted(maps.Keys(m)) {
		s += ` WHEN '` + k + `' THEN '` + m[k] + `'`
	}
	return s + ` ELSE ` + col + ` END`
}

func purposes() map[string]string {
	m := map[string]string{}
	for _, c := range accounts.Categories {
		m[c.Key] = c.Name["de"]
	}
	for _, p := range accounts.Purposes {
		m[p.Key] = p.Name["de"]
	}
	return m
}

func str(v any) string { s, _ := v.(string); return s }

func num64(v any) int64 { n, _ := v.(int64); return n }

// or leaves a column empty where there is nothing.
func or(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func taxName(k vat.Key) (string, int64) {
	t, _ := vat.Of(k)
	return t.Short["de"], int64(t.Rate)
}

var costTax = map[expense.Tax]string{expense.Full: "19 % Vorsteuer", expense.Reduced: "7 % Vorsteuer", expense.None: "ohne Vorsteuer", expense.Reverse: "Steuer schulden wir selbst (Paragraf 13b UStG)", expense.EUGoods: "Ware aus der EU, Steuer schulden wir selbst", expense.Import: "Einfuhrumsatzsteuer vom Zoll"}

// sheets are the tables of an export.
func (x *pack) sheets() []sheet {
	key := func(about string) audit.Column {
		return audit.Column{Name: "Nr", About: about, Kind: audit.Whole, Key: true}
	}
	txt := func(name, about string) audit.Column { return audit.Column{Name: name, About: about} }
	day := func(name, about string) audit.Column {
		return audit.Column{Name: name, About: about, Kind: audit.Day}
	}
	eur := func(name, about string) audit.Column {
		return audit.Column{Name: name, About: about, Kind: audit.Money}
	}
	num := func(name, about string) audit.Column {
		return audit.Column{Name: name, About: about, Kind: audit.Whole}
	}
	to := func(name, of string) audit.Column {
		return audit.Column{Name: name, About: "Nr in der Tabelle " + of, Kind: audit.Whole, Of: of}
	}
	stamp := "Zeit in UTC"
	table := func(file, about string, c ...audit.Column) audit.Table {
		return audit.Table{File: file + ".csv", Name: strings.ToUpper(file[:1]) + file[1:], About: about, Columns: c}
	}

	return []sheet{
		{Table: table("firma", "Die Firma, wie sie heute eingestellt ist", key(""), txt("Name", ""), txt("Strasse", ""), txt("PLZ", ""), txt("Ort", ""), txt("Land", ""), txt("Steuernummer", ""), txt("USt_IdNr", ""), txt("IBAN", "Konto auf den Rechnungen"),
			txt("Register", ""), txt("Kleinunternehmer", "ja oder nein"), txt("Umsatzsteuer", "nach vereinbarten oder vereinnahmten Entgelten"), txt("Voranmeldung", ""), txt("Kontenrahmen", ""), txt("Steuerberatung", ""))},
		{Table: table("kontakte", "Kunden, Lieferanten und Mitarbeitende, die etwas ausgelegt haben", key(""), txt("Name", ""), num("Kundennummer", ""), num("Lieferantennummer", ""), txt("Zusatz", ""), txt("Strasse", ""), txt("PLZ", ""), txt("Ort", ""), txt("Land", ""),
			txt("USt_IdNr", ""), txt("Steuernummer", ""), txt("IBAN", "bekannte Konten, das neueste zuerst"), txt("Privatperson", "ja oder nein"), txt("Angelegt", stamp)),
			sql: `SELECT id, name, customer, supplier, party->>'extra', party->>'street', party->>'zip', party->>'city', party->>'country', party->>'vatId', tax_number, (SELECT group_concat(value,', ') FROM json_each(ibans)), ` + yesNo("private") + `, at FROM partner WHERE id IN (` + people + `) ORDER BY id`},
		{Table: table("vertraege", "Was regelmäßig berechnet wird", key(""), to("Kontakt", "Kontakte"), to("Projekt", "Projekte"), txt("Name", ""), eur("Netto", "je Rechnung, ohne Umsatzsteuer"), num("Monate", "alle wie viele Monate"), day("Naechste", "Beginn der Zeit, die als nächstes berechnet wird"), day("Bis", "letzter Tag"), txt("Stand", ""), txt("Angelegt", stamp)),
			sql: `SELECT id, partner, project, name, lines, months, next, until, ` + inGerman("state", map[string]string{"on": "läuft", "paused": "ruht", "ended": "beendet"}) + `, at FROM contract WHERE id IN (` + contracts + `) ORDER BY id`,
			row: func(v []any, put func(...any) error) error {
				var lines []sales.Line
				if err := json.Unmarshal([]byte(str(v[4])), &lines); err != nil {
					return err
				}
				v[4] = int64(sales.Doc{Lines: lines}.Totals().Net)
				return put(v...)
			}},
		{Table: table("projekte", "Aufträge, auf die gebucht und abgerechnet wird", key(""), txt("Projektnummer", ""), txt("Name", ""), to("Kontakt", "Kontakte"), txt("Abrechnung", ""), eur("Stundensatz", "ohne Umsatzsteuer"), eur("Festpreis", "ohne Umsatzsteuer"), num("Geplante_Minuten", ""), txt("Stand", ""), txt("Angelegt", stamp)),
			sql: `SELECT id, number, name, partner, ` + inGerman("billing", map[string]string{"hours": "nach Stunden", "fixed": "Festpreis", "none": "wird nicht berechnet"}) + `, rate, price, minutes, ` + inGerman("state", map[string]string{"open": "offen", "done": "fertig"}) + `, at FROM project WHERE id IN (` + jobsDone + `) ORDER BY id`},
		{Table: table("ausgangsbelege", "Rechnungen, Stornos und Angebote, die verschickt wurden", key(""), txt("Art", "Rechnung, Abschlagsrechnung, Schlussrechnung, Storno oder Angebot. Aus dem Programm davor: nur, was darauf noch bezahlt wurde, mit dem offenen Betrag; das Papier und seine Steuer stehen dort"), txt("Belegnummer", ""), day("Datum", ""), day("Leistung_von", ""), day("Leistung_bis", ""), day("Faellig", "bei Angeboten: gültig bis"), to("Kontakt", "Kontakte"), txt("Empfaenger", "Name auf dem Papier"), txt("Betreff", ""),
			to("Projekt", "Projekte"), to("Vertrag", "Vertraege"), to("Storniert", "Ausgangsbelege"), to("Ersetzt", "Ausgangsbelege"), to("Schlussrechnung", "Ausgangsbelege"), txt("Aus_Angebot", "Nummer des Angebots"), eur("Netto", "wie auf dem Papier"), eur("Steuer", ""), eur("Brutto", ""),
			eur("Abschlaege_netto", "auf einer Schlussrechnung abgezogen, weil es auf Abschlagsrechnungen bezahlt wurde"), eur("Abschlaege_Steuer", ""), eur("Bezahlt", "Zahlungen und gewährtes Skonto"), txt("Stand", "heute"),
			txt("Ausgestellt", stamp), txt("Verschickt", stamp), txt("Verschickt_an", ""), txt("Uebergeben_mit", "Monat, mit dem die Steuerberatung es bekam"), txt("Datei", "das Papier in diesem Paket"), txt("Datei_XML", "die E-Rechnung als Daten"), txt("SHA256", "Prüfsumme der Datei"), txt("Anlagen", "was mitging, in diesem Paket")),
			sql: `SELECT d.id, ` + inGerman("CASE WHEN d.brought THEN 'brought' WHEN d.kind='invoice' THEN d.kind||d.step ELSE d.kind END", map[string]string{"brought": "Rechnung aus dem Programm davor", "invoice": "Rechnung", "invoicepart": "Abschlagsrechnung", "invoicefinal": "Schlussrechnung", "cancellation": "Storno", "quote": "Angebot"}) + `, d.number, d.day, d.doc->>'from', d.doc->>'to', d.due, d.partner, d.doc->'buyer'->>'name', d.title, d.project, d.contract, d.refers, d.replaces, d.merged, (SELECT number FROM document q WHERE q.id=d.quote),
				d.doc, 0, 0, 0, 0, d.paid, ` + inGerman("d.state", map[string]string{"open": "offen", "paid": "bezahlt", "cancelled": "storniert", "lost": "aufgegeben", "sent": "verschickt", "accepted": "angenommen", "declined": "abgelehnt", merged: "in der Schlussrechnung"}) + `, d.issued_at, d.sent_at, d.sent_to, d.handed, p.name, p.size, p.sha256, q.name, q.size, q.sha256,
				(SELECT json_group_array(json_object('name', w.value->>'name', 'size', f.size, 'sha', f.sha256)) FROM json_each(d.doc, '$.with') w JOIN kit_file f ON f.id=w.value->>'file')
				FROM document d LEFT JOIN kit_file p ON p.id=d.pdf LEFT JOIN kit_file q ON q.id=d.xml WHERE d.id IN (` + docs + `) ORDER BY d.id`,
			row: func(v []any, put func(...any) error) error {
				dir := "rechnungen"
				if v[1] == "Angebot" {
					dir = "angebote"
				}
				name := str(v[2]) + " " + str(v[8])
				var d sales.Doc
				if err := json.Unmarshal([]byte(str(v[16])), &d); err != nil {
					return err
				}
				t := d.Totals()
				for i, sum := range []amount.Cents{t.Net, t.Tax, t.Gross, t.Before - t.BeforeTax, t.BeforeTax} {
					v[16+i] = int64(sum)
				}
				pdf := x.paper(dir, name, v[27], v[28], v[29])
				xml := x.paper(dir, name, v[30], v[31], v[32])
				if pdf == nil {
					v[29] = v[32]
				}
				var with []struct {
					Name, SHA string
					Size      int64
				}
				if err := json.Unmarshal([]byte(str(v[33])), &with); err != nil {
					return err
				}
				var along []string
				for _, w := range with {
					along = append(along, str(x.paper(dir, str(v[2])+" "+strings.TrimSuffix(w.Name, path.Ext(w.Name)), w.Name, w.Size, w.SHA)))
				}
				return put(append(v[:27:27], pdf, xml, v[29], strings.Join(along, "; "))...)
			}},
		{Table: table("ausgangspositionen", "Die Zeilen der Ausgangsbelege", audit.Column{Name: "Beleg", About: "Nr in der Tabelle Ausgangsbelege", Kind: audit.Whole, Key: true, Of: "Ausgangsbelege"}, audit.Column{Name: "Zeile", Kind: audit.Whole, Key: true},
			txt("Leistung", ""), txt("Beschreibung", ""), audit.Column{Name: "Menge", Kind: audit.Fine}, txt("Einheit", ""), eur("Einzelpreis", "ohne Umsatzsteuer"), eur("Rabatt", "Prozent"), eur("Netto", ""), txt("Steuer", ""), eur("Steuersatz", "Prozent"), txt("Zaehlt", "nein: wahlweise angeboten, nicht in der Summe")),
			sql: `SELECT id, doc FROM document WHERE id IN (` + docs + `) ORDER BY id`,
			row: func(v []any, put func(...any) error) error {
				var d sales.Doc
				if err := json.Unmarshal([]byte(str(v[1])), &d); err != nil {
					return err
				}
				for i, l := range d.Lines {
					name, rate := taxName(l.Vat)
					unit := l.Unit
					for _, u := range sales.Units {
						if u.Key == l.Unit {
							unit = u.One["de"]
						}
					}
					counts := "ja"
					if l.Optional {
						counts = "nein"
					}
					if err := put(v[0], int64(i+1), l.Title, l.Text, int64(l.Qty), unit, int64(l.Price), int64(l.Discount), int64(l.Net()), name, rate, counts); err != nil {
						return err
					}
				}
				return nil
			}},
		{Table: table("antworten", "Was Kunden auf der Seite zu einem Beleg geantwortet haben, so wie sie es schrieben", key(""), to("Beleg", "Ausgangsbelege"), txt("Art", "Zusage, Absage, Frage oder Widerruf"), txt("Name", "wie eingetippt"), txt("Text", ""), eur("Netto", "bei einer Zusage"), eur("Brutto", "bei einer Zusage"), txt("SHA256", "Prüfsumme des Papiers, zu dem es gesagt wurde"), txt("Zeit", stamp)),
			sql: `SELECT id, document, ` + inGerman("kind", map[string]string{"accepted": "Zusage", "declined": "Absage", "question": "Frage", "withdrawn": "Widerruf"}) + `, name, text, net, gross, sha256, at FROM reply WHERE document IN (` + docs + `) ORDER BY id`},
		{Table: table("eingangsbelege", "Rechnungen und Quittungen, die wir bekommen haben", key("fehlt eine Zahl, wurde der Beleg vor diesem Zeitraum oder danach erfasst"), txt("Lieferant", "Name auf dem Beleg"), to("Kontakt", "Kontakte"), txt("Belegnummer", "Nummer des Lieferanten"), day("Datum", ""), day("Leistung_von", ""), day("Leistung_bis", ""), day("Faellig", ""), txt("Wofuer", ""), txt("Anlass", "der Bewirtung"), txt("Teilnehmer", "der Bewirtung"),
			txt("Gutschrift", "ja: das Geld kommt zurück"), eur("Netto", ""), eur("Steuer", ""), eur("Brutto", ""), txt("Waehrung", "leer: Euro"), eur("Betrag_Waehrung", "wie auf dem Beleg, wenn er nicht in Euro ist"), eur("Bezahlt", ""), txt("Zahlweg", ""), to("Ausgelegt_von", "Kontakte"), to("Projekt", "Projekte"), txt("Stand", ""), txt("Gelesen", "wodurch die Angaben erfasst wurden"), txt("Eingang", "wie der Beleg kam"), txt("Absender", ""),
			txt("Erfasst", stamp), txt("Uebergeben_mit", "Monat, mit dem die Steuerberatung ihn bekam"), txt("Datei", "der Beleg in diesem Paket"), txt("SHA256", "Prüfsumme der Datei")),
			sql: `SELECT e.id, e.doc, e.partner, e.number, e.day, e.due, e.gross, e.paid, ` + inGerman("e.how", map[string]string{"transfer": "Überweisung", "card": "Karte oder Lastschrift", "cash": "bar", "person": "ausgelegt"}) + `, e.person, e.project, ` + inGerman("e.state", map[string]string{"ok": "geprüft", "look": "wartet auf Durchsicht", "reading": "wird gelesen", "gone": "verworfen"}) + `,
				` + inGerman("e.read_by", map[string]string{"data": "Daten der E-Rechnung", "model": "KI-Modell", "person": "von Hand", "staff": "von dem, der ihn abgegeben hat"}) + `, ` + inGerman("e.source", map[string]string{"upload": "hochgeladen", "hand": "von Hand eingetragen", "staff": "vom Mitarbeiter selbst abgegeben", "trip": "Reise, daraus errechnet"}) + `, e.sender, e.at, e.handed, f.name, f.size, f.sha256
				FROM expense e LEFT JOIN kit_file f ON f.id=e.file WHERE e.id IN (` + bills + `) OR e.id IN (` + dropped + `) ORDER BY e.id`,
			row: func(v []any, put func(...any) error) error {
				if v[11] == "verworfen" { // only that there was one: it may have been anything
					return put(v[0], nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, v[11], nil, v[13], nil, v[15], nil, nil, nil)
				}
				var d expense.Doc
				if err := json.Unmarshal([]byte(str(v[1])), &d); err != nil {
					return err
				}
				credit, sign := "nein", int64(1)
				if d.Credit {
					credit, sign = "ja", -1
				}
				meal := expense.Meal{}
				if d.Meal != nil {
					meal = *d.Meal
				}
				var coin, abroad any
				if d.Abroad() {
					coin, abroad = d.Currency, sign*int64(d.Printed().Gross)
				}
				file := x.paper("eingang", str(v[4])+" "+d.Supplier.Name+" "+itoa(int(num64(v[0]))), v[17], v[18], v[19])
				return put(v[0], d.Supplier.Name, v[2], v[3], v[4], or(d.From.String()), or(d.To.String()), v[5], d.Text, or(meal.Occasion), or(meal.Guests), credit, sign*int64(d.Net()), sign*int64(d.Vat()), v[6], coin, abroad, v[7], v[8], v[9], v[10], v[11], v[12], v[13], v[14], v[15], v[16], file, v[19])
			}},
		{Table: table("eingangspositionen", "Wofür ein Eingangsbeleg war, nach Art der Kosten und Steuer", audit.Column{Name: "Beleg", About: "Nr in der Tabelle Eingangsbelege", Kind: audit.Whole, Key: true, Of: "Eingangsbelege"}, audit.Column{Name: "Teil", Kind: audit.Whole, Key: true},
			txt("Kostenart", ""), num("Konto", "im eingestellten Kontenrahmen, bei geteilter Buchung das erste"), txt("Text", ""), txt("Steuer", ""), eur("Netto", ""), eur("Steuerbetrag", ""), eur("Brutto", "")),
			sql: `SELECT id, doc FROM expense WHERE id IN (` + bills + `) ORDER BY id`,
			row: func(v []any, put func(...any) error) error {
				var d expense.Doc
				if err := json.Unmarshal([]byte(str(v[1])), &d); err != nil {
					return err
				}
				sign := int64(1)
				if d.Credit {
					sign = -1
				}
				for i, s := range d.Splits {
					if err := put(v[0], int64(i+1), accounts.Of(s.Category).Name["de"], int64(accounts.Cost(x.company.Advisor.Chart, s)[0].Account), s.Text, costTax[s.Tax], sign*int64(s.Net), sign*int64(s.Vat), sign*int64(s.Gross())); err != nil {
						return err
					}
				}
				return nil
			}},
		{Table: table("konten", "Bankkonten der Firma", key(""), txt("Name", ""), txt("IBAN", ""), eur("Kontostand", "auf dem letzten Auszug, der hier ist"), day("Stand_vom", ""), txt("Angelegt", stamp)),
			sql: `SELECT id, name, iban, balance, balance_day, at FROM account ORDER BY id`},
		{Table: table("kontoauszuege", "Die Auszüge, wie die Bank sie geliefert hat", key(""), day("Von", ""), day("Bis", ""), txt("Eingelesen", stamp), txt("Datei", "in diesem Paket"), txt("SHA256", "Prüfsumme der Datei")),
			sql: `SELECT s.id, s.first, s.last, s.at, f.name, f.size, f.sha256 FROM statement s JOIN kit_file f ON f.id=s.file WHERE s.last>=?1 AND s.first<=?2 ORDER BY s.id`,
			row: func(v []any, put func(...any) error) error {
				sha := str(v[6])
				return put(v[0], v[1], v[2], v[3], x.paper("kontoauszuege", str(v[1])+" bis "+str(v[2]), str(v[4]), num64(v[5]), sha), sha)
			}},
		{Table: table("kontobewegungen", "Was auf den Bankkonten geschah, wie es auf den Auszügen steht", key(""), to("Konto", "Konten"), day("Datum", ""), eur("Betrag", "unter null: Geld ging ab"), txt("Name", "Gegenseite"), txt("IBAN", "Gegenseite"), txt("Verwendungszweck", ""), txt("Referenz", ""),
			txt("Stand", ""), txt("Zweck", "wofür, wenn kein Beleg dazugehört"), txt("Ohne_Beleg", "Grund, warum es keinen gibt"), txt("Zuordnung", "wie der Beleg dazu gefunden wurde"), txt("Uebergeben_mit", "Monat"), txt("Eingelesen", stamp)),
			sql: `SELECT e.id, e.account, e.day, e.sum, e.name, e.iban, e.text, e.ref, ` + inGerman("e.state", map[string]string{"open": "offen", "done": "erklärt"}) + `, ` + inGerman("e.purpose", purposes()) + `, CASE WHEN l.id IS NULL THEN '' WHEN l.reason='' THEN 'Beleg fehlt' ELSE l.reason END,
				` + inGerman("e.why", map[string]string{"number": "Nummer im Text", "transfer": "eigene Überweisung", "person": "Person und Betrag", "several": "mehrere Belege zusammen", "part": "Teilzahlung", "sum": "Betrag", "words": "Text", "before": "wie beim letzten Mal", "hand": "von Hand"}) + `, e.handed, e.at
				FROM entry e LEFT JOIN lost_paper l ON l.entry=e.id WHERE e.id IN (` + moves + `) ORDER BY e.id`},
		{Table: table("zahlungen", "Welche Zahlung welchen Beleg bezahlt hat", key(""), to("Bewegung", "Kontobewegungen"), to("Ausgangsbeleg", "Ausgangsbelege"), to("Eingangsbeleg", "Eingangsbelege"), day("Datum", ""), eur("Betrag", ""), eur("Skonto", ""), txt("Weg", ""), txt("Uebergeben_mit", "Monat"), txt("Erfasst", stamp)),
			sql: `SELECT id, entry, document, expense, day, sum, early, ` + inGerman("how", map[string]string{"bank": "Bank", "cash": "bar", "word": "auf Zuruf"}) + `, handed, at FROM payment WHERE id IN (` + pays + `) ORDER BY id`},
		{Table: table("ausfaelle", "Was von einer Rechnung nicht mehr bezahlt wird, und unter null, was danach doch noch kam", key(""), to("Beleg", "Ausgangsbelege"), day("Datum", ""), eur("Betrag", "mit Umsatzsteuer"), txt("Uebergeben_mit", "Monat"), txt("Erfasst", stamp)),
			sql: `SELECT id, document, day, sum, handed, at FROM loss WHERE id IN (` + losses + `) ORDER BY id`},
		{Table: table("mahnungen", "Erinnerungen an unbezahlte Rechnungen", key(""), to("Beleg", "Ausgangsbelege"), num("Stufe", ""), day("Datum", ""), day("Frist", ""), eur("Zuschlag", "Zinsen, Pauschale und Gebühr"), txt("Datei", "der Brief in diesem Paket"), txt("Erfasst", stamp)),
			sql: `SELECT r.id, r.document, r.level, r.day, r.until, r.extra, r.at, d.number, f.name, f.size, f.sha256 FROM reminder r JOIN document d ON d.id=r.document LEFT JOIN kit_file f ON f.id=r.file WHERE r.day` + within + ` OR r.document IN (` + yearDocs + `) ORDER BY r.id`,
			row: func(v []any, put func(...any) error) error {
				return put(append(v[:6:6], x.paper("mahnungen", fmt.Sprintf("%s Stufe %d", str(v[7]), num64(v[2])), v[8], v[9], v[10]), v[6])...)
			}},
		{Table: table("schreiben", "Auftragsbestätigungen und Lieferscheine", key(""), to("Beleg", "Ausgangsbelege"), txt("Art", ""), day("Datum", ""), txt("Verschickt_an", "leer: nicht als Mail verschickt"), txt("Datei", "das Schreiben in diesem Paket"), txt("SHA256", "Prüfsumme der Datei"), txt("Erfasst", stamp)),
			sql: `SELECT l.id, l.document, ` + inGerman("l.kind", map[string]string{letterOrder: "Auftragsbestätigung", letterDelivery: "Lieferschein"}) + `, l.day, l.sent_to, l.at, f.name, f.size, f.sha256 FROM letter l LEFT JOIN kit_file f ON f.id=l.file WHERE l.document IN (` + docs + `) ORDER BY l.id`,
			row: func(v []any, put func(...any) error) error {
				return put(append(v[:5:5], x.paper("schreiben", strings.TrimSuffix(str(v[6]), ".pdf")+" "+itoa(int(num64(v[0]))), v[6], v[7], v[8]), v[8], v[5])...)
			}},
		{Table: table("stunden", "Gebuchte Arbeitszeit auf Projekten", key(""), to("Projekt", "Projekte"), txt("Person", x.whose()), day("Datum", ""), num("Minuten", ""), txt("Taetigkeit", ""), txt("Notiz", x.noted()), txt("Berechenbar", "ja oder nein"), to("Ausgangsbeleg", "Ausgangsbelege"), txt("Quelle", "leer: hier gebucht"), txt("Erfasst", stamp)),
			sql: `SELECT id, project, person, day, minutes, activity, note, ` + yesNo("billable") + `, CASE WHEN document IN (` + docs + `) THEN document END, source, at FROM worked WHERE id IN (` + timeSpent + `) ORDER BY id`,
			row: func(v []any, put func(...any) error) error {
				if !x.names {
					v[2], v[6] = x.pseudonym(str(v[2])), nil
				}
				return put(v...)
			}},
		{Table: table("uebergaben", "Monate, die an die Steuerberatung gingen", key(""), txt("Monat", ""), txt("Uebergeben", stamp), txt("An", "leer: selbst weitergegeben"), txt("Dateien", "die Buchungen in diesem Paket")),
			sql: `SELECT id, month, handed_at, sent_to, files FROM month WHERE month BETWEEN substr(?1,1,7) AND substr(?2,1,7) ORDER BY id`,
			row: func(v []any, put func(...any) error) error {
				var l []struct {
					Name string `json:"name"`
					Size int64  `json:"size"`
					SHA  string `json:"sha256"`
				}
				if err := json.Unmarshal([]byte(str(v[4])), &l); err != nil {
					return err
				}
				var paths []string
				for _, f := range l {
					if path.Ext(f.Name) == ".zip" { // the papers in it are here already
						continue
					}
					if p := x.paper("uebergaben", str(v[1])+" "+strings.TrimSuffix(f.Name, path.Ext(f.Name)), f.Name, f.Size, f.SHA); p != nil {
						paths = append(paths, p.(string))
					}
				}
				v[4] = strings.Join(paths, ", ")
				return put(v...)
			}},
		{Table: table("protokoll", "Wer wann was getan hat. Dieses Protokoll wächst nur, das Programm ändert darin nichts", key(""), txt("Zeit", stamp), txt("Vorgang", ""), txt("Worum", ""), txt("Bezug", "Tabelle und Nr"), txt("Person", "leer: das Programm"), txt("Weg", ""), num("Nimmt_zurueck", "Nr des Vorgangs, der damit rückgängig wurde")),
			sql: `SELECT a.id, a.at, CASE WHEN a.title_de='' THEN 'Vom Programm' ELSE a.title_de END, CASE WHEN a.id IN (SELECT act FROM kit_change WHERE tbl='expense' AND rid IN (` + dropped + `)) THEN 'verworfener Beleg' ELSE a.note END, a.ref, CASE WHEN a.via='rule' THEN '' ELSE a.by_name END, ` + inGerman("a.via", map[string]string{"page": "selbst auf der Seite", "chat": "Assistent im Gespräch, im Auftrag", "assistant": "eigener Assistent der Person", "auto": "Assistent von sich aus", "rule": "feste Regel des Programms"}) + `, a.undo_of
				FROM kit_act a WHERE a.id IN (SELECT act FROM kit_change WHERE id IN (` + changes(x.names) + `)) ORDER BY a.id`,
			row: func(v []any, put func(...any) error) error {
				if kind, id, ok := strings.Cut(str(v[4]), "/"); ok && tableNames[kind] != "" {
					v[4] = tableNames[kind] + " " + id
				}
				return put(v...)
			}},
		{Table: table("aenderungen", "Was ein Vorgang des Protokolls geändert hat, Feld für Feld. Was auf einem Ausgangsbeleg steht, ändert sich nach dem Ausstellen nicht mehr und steht deshalb nur in den Ausgangspositionen", key(""), audit.Column{Name: "Feld", About: "leer: neu angelegt", Key: true}, to("Vorgang", "Protokoll"), txt("Tabelle", ""), num("Datensatz", "Nr in dieser Tabelle"), txt("Art", "neu, geändert oder gelöscht"), txt("Vorher", ""), txt("Nachher", "")),
			sql: `SELECT c.id, c.act, c.tbl, c.rid, c.kind, c.before, c.after, coalesce(s.name,''), c.tbl='expense' AND c.rid IN (` + dropped + `) FROM kit_change c LEFT JOIN setting s ON c.tbl='setting' AND s.id=c.rid WHERE c.id IN (` + changes(x.names) + `) ORDER BY c.id`,
			row: changed},
	}
}

var tableNames = map[string]string{"document": "Ausgangsbelege", "expense": "Eingangsbelege", "entry": "Kontobewegungen", "payment": "Zahlungen", "loss": "Ausfaelle", "contract": "Vertraege", "partner": "Kontakte", "account": "Konten", "month": "Uebergaben",
	"reminder": "Mahnungen", "worked": "Stunden", "setting": "Einstellungen", "lost_paper": "Ohne Beleg", "howto": "Verfahrensdokumentation", "statement": "Kontoauszuege", "reply": "Antworten", "vat_return": "Umsatzsteuermeldungen"}

var fieldNames = map[string]string{"state": "Stand", "day": "Datum", "due": "Faellig", "net": "Netto", "gross": "Brutto", "paid": "Bezahlt", "number": "Belegnummer", "partner": "Kontakt", "project": "Projekt", "merged": "Schlussrechnung", "replaces": "Ersetzt", "carried": "Uebernommen", "step": "Schritt", "brought": "Aus_dem_Programm_davor", "handed": "Uebergeben_mit", "purpose": "Zweck",
	"sum": "Betrag", "early": "Skonto", "how": "Zahlweg", "name": "Name", "balance": "Kontostand", "balance_day": "Stand_vom", "sent_at": "Verschickt", "sent_to": "Verschickt_an", "issued_at": "Ausgestellt", "why": "Zuordnung", "person": "Person", "minutes": "Minuten", "note": "Notiz", "title": "Betreff",
	"customer": "Kundennummer", "supplier": "Lieferantennummer", "category": "Kostenart", "sha": "SHA256", "iban": "IBAN", "level": "Stufe", "until": "Frist", "sender": "Absender", "source": "Eingang", "read_by": "Gelesen", "period": "Zeitraum", "first": "Von", "last": "Bis", "lines": "Gemeldete_Zahlen"}

var stateNames = map[string]string{"draft": "Entwurf", "open": "offen", "paid": "bezahlt", "cancelled": "storniert", "lost": "aufgegeben", merged: "in der Schlussrechnung", "sent": "verschickt", "accepted": "angenommen", "declined": "abgelehnt",
	"ok": "geprüft", "look": "wartet auf Durchsicht", "reading": "wird gelesen", "gone": "verworfen", "done": "erledigt", "on": "läuft", "paused": "ruht", "ended": "beendet"}

// unasked fields say nothing about the books, or something nobody asked for, such as a phone number.
var unasked = map[string]bool{"pages": true, "file": true, "pdf": true, "xml": true, "hint": true, "crm": true, "unsure": true, "party.email": true, "party.phone": true, "party.contact": true, "wait_until": true}

// changed writes a row for every field a change touched. Fields that hold a document are opened one step.
func changed(v []any, put func(...any) error) error {
	table, kind := str(v[2]), map[string]string{"i": "neu", "u": "geändert", "d": "gelöscht"}[str(v[4])]
	if kind == "neu" {
		return put(v[0], "", v[1], tableNames[table], v[3], kind, nil, nil)
	}
	before, after := opened(str(v[5])), opened(str(v[6]))
	all := maps.Clone(before)
	maps.Copy(all, after)
	for _, f := range slices.Sorted(maps.Keys(all)) {
		switch {
		case before[f] == after[f], unasked[f], table == "partner" && f == "note", table == "document" && strings.HasPrefix(f, "doc."):
			continue
		case num64(v[8]) == 1 && f != "state": // of what was thrown away only that it was
			continue
		}
		name := fieldNames[f]
		if name == "" {
			name = f
		}
		if set := str(v[7]); set != "" { // the name of the setting stands for the field
			name = set + strings.TrimPrefix(name, "value")
		}
		if err := put(v[0], name, v[1], tableNames[table], v[3], kind, before[f], after[f]); err != nil {
			return err
		}
	}
	return nil
}

var inCents = map[string]bool{"net": true, "gross": true, "paid": true, "sum": true, "early": true, "balance": true, "extra": true, "rate": true, "price": true}

func opened(raw string) map[string]string {
	out := map[string]string{}
	var m map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &m) != nil {
		return out
	}
	plain := func(v json.RawMessage) string {
		var s string
		if json.Unmarshal(v, &s) == nil {
			return s
		}
		return string(v)
	}
	for k, v := range m {
		s := plain(v)
		var in map[string]json.RawMessage
		n, err := strconv.ParseInt(s, 10, 64)
		switch {
		case k == "state" && stateNames[s] != "":
			out[k] = stateNames[s]
		case inCents[k] && err == nil:
			out[k] = amount.Cents(n).Comma()
		case strings.HasPrefix(s, "{") && json.Unmarshal([]byte(s), &in) == nil:
			for f, x := range in {
				out[k+"."+f] = plain(x)
			}
		default:
			out[k] = s
		}
	}
	return out
}

func (x *pack) whose() string {
	if x.names {
		return "wer gearbeitet hat"
	}
	return "eine Zahl statt des Namens, für jede Person immer dieselbe"
}

func (x *pack) noted() string {
	if x.names {
		return ""
	}
	return "weggelassen, weil Namen darin stehen können"
}

// pseudonym gives everyone a number in the order they first appear.
func (x *pack) pseudonym(name string) string {
	n, ok := x.persons[name]
	if !ok {
		n = len(x.persons) + 1
		x.persons[name] = n
	}
	return "Person " + itoa(n)
}

// paper notes a file to pack and answers where it will lie.
func (x *pack) paper(dir, name string, file, size, sha any) any {
	if str(sha) == "" {
		return nil
	}
	ext := strings.ToLower(path.Ext(str(file)))
	if r := []rune(name); len(r) > 80 {
		name = string(r[:80])
	}
	at := "belege/" + dir + "/" + datev.FileName(name)
	for n := 1; ; n++ {
		p := at + ext
		if n > 1 {
			p = fmt.Sprintf("%s (%d)%s", at, n, ext)
		}
		switch old, taken := x.at[p]; {
		case !taken:
			x.at[p] = str(sha)
			x.papers = append(x.papers, packed{p, str(sha), num64(size)})
			x.bytes += num64(size)
			return p
		case old == str(sha): // one letter about several invoices
			return p
		}
	}
}
