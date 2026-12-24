package paper

import (
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// reminderWords is how one letter sounds: %s in Text is the day to pay by.
type reminderWords struct{ Name, One, Many, End string }

type words struct {
	Kind, Total                                                         map[sales.Kind]string
	Date, Done, DoneOn, Customer, Reference, Order, TheirVat, GoodUntil string
	No, What, Amount, Price, VatHead, Sum, Less, OnRequest              string
	Net, Tax, On, Gross, AlreadyPaid, PayBy, PayEarly, Scan, Close      string
	TakesBack, VatID, TaxNo, Page, Dear, DearAll                        string
	Paper, Of, WasDue, Open, Interest, Lump, Fee, All, ItsNumber        string
	Remind                                                              []reminderWords
}

func wordsFor(lang string) words {
	if lang == "en" {
		return words{
			Kind:  map[sales.Kind]string{sales.Quote: "Quote", sales.Invoice: "Invoice", sales.Cancellation: "Cancellation invoice"},
			Total: map[sales.Kind]string{sales.Quote: "Total", sales.Invoice: "Amount due", sales.Cancellation: "Amount credited"},
			Date:  "Date", Done: "Supplied", DoneOn: "Date of supply", Customer: "Customer no.", Reference: "Your reference", Order: "Your order", TheirVat: "Your VAT ID", GoodUntil: "Valid until",
			No: "No.", What: "Description", Amount: "Quantity", Price: "Unit price", VatHead: "VAT", Sum: "Amount", Less: "less %s discount", OnRequest: "optional",
			Net: "Net", Tax: "VAT %s", On: "on %s", Gross: "Gross", AlreadyPaid: "Already paid",
			PayBy: "Please pay %s by %s, stating %s.", PayEarly: "If you pay by %s, you may deduct %s and pay %s.", Scan: "Pay by banking app",
			Close: "Kind regards", TakesBack: "This cancels our invoice %s of %s in full.", VatID: "VAT ID", TaxNo: "Tax no.", Page: "Page", Dear: "Dear %s,", DearAll: "Dear Sir or Madam,",
			Paper: "Invoice", Of: "Date", WasDue: "Due", Open: "Open", Interest: "Interest on arrears until %s", Lump: "Lump sum under section 288 (5) BGB", Fee: "Reminder fee", All: "Total due", ItsNumber: "the invoice number",
			Remind: []reminderWords{
				{"Payment reminder", "you may simply have missed it: we have not received a payment for this invoice yet.", "you may simply have missed it: we have not received a payment for these invoices yet.", "Please transfer the amount by %s. If you have paid in the meantime, please ignore this letter."},
				{"Second reminder", "the invoice below is still unpaid.", "the invoices below are still unpaid.", "Please transfer the amount by %s. If something about it is unclear, just call us, we will sort it out."},
				{"Final reminder", "despite our letters the invoice below is still unpaid.", "despite our letters the invoices below are still unpaid.", "Please transfer the full amount by %s. After that we will have to take legal steps, which would cost you more."},
			},
		}
	}
	return words{
		Kind:  map[sales.Kind]string{sales.Quote: "Angebot", sales.Invoice: "Rechnung", sales.Cancellation: "Stornorechnung"},
		Total: map[sales.Kind]string{sales.Quote: "Gesamt", sales.Invoice: "Zu zahlen", sales.Cancellation: "Gutgeschrieben"},
		Date:  "Datum", Done: "Leistungszeitraum", DoneOn: "Leistungsdatum", Customer: "Kundennummer", Reference: "Ihr Zeichen", Order: "Ihre Bestellung", TheirVat: "Ihre USt-IdNr.", GoodUntil: "Gültig bis",
		No: "Pos.", What: "Leistung", Amount: "Menge", Price: "Einzelpreis", VatHead: "USt.", Sum: "Betrag", Less: "abzüglich %s Rabatt", OnRequest: "auf Wunsch",
		Net: "Netto", Tax: "Umsatzsteuer %s", On: "auf %s", Gross: "Brutto", AlreadyPaid: "Schon bezahlt",
		PayBy: "Bitte überweisen Sie %s bis zum %s. Als Verwendungszweck genügt %s.", PayEarly: "Bei Zahlung bis zum %s ziehen Sie %s Skonto ab und zahlen %s.", Scan: "Mit der Banking-App bezahlen",
		Close: "Freundliche Grüße", TakesBack: "hiermit nehmen wir unsere Rechnung %s vom %s vollständig zurück.", VatID: "USt-IdNr.", TaxNo: "Steuernummer", Page: "Seite", Dear: "Guten Tag %s,", DearAll: "Guten Tag,",
		Paper: "Rechnung", Of: "Vom", WasDue: "Fällig am", Open: "Offen", Interest: "Verzugszinsen bis %s", Lump: "Pauschale nach § 288 Abs. 5 BGB", Fee: "Mahnkosten", All: "Zu zahlen", ItsNumber: "die Rechnungsnummer",
		Remind: []reminderWords{
			{"Zahlungserinnerung", "vielleicht ist es nur untergegangen: Zu dieser Rechnung haben wir noch keine Zahlung erhalten.", "vielleicht ist es nur untergegangen: Zu diesen Rechnungen haben wir noch keine Zahlung erhalten.", "Bitte überweisen Sie den Betrag bis zum %s. Falls Sie inzwischen bezahlt haben, betrachten Sie dieses Schreiben als erledigt."},
			{"Mahnung", "die folgende Rechnung ist weiterhin offen.", "die folgenden Rechnungen sind weiterhin offen.", "Bitte überweisen Sie den Betrag bis zum %s. Falls etwas unklar ist, rufen Sie uns gern an, wir finden eine Lösung."},
			{"Letzte Mahnung", "trotz unserer Schreiben ist die folgende Rechnung noch offen.", "trotz unserer Schreiben sind die folgenden Rechnungen noch offen.", "Bitte überweisen Sie den gesamten Betrag bis zum %s. Danach müssen wir rechtliche Schritte einleiten, die für Sie weitere Kosten bedeuten."},
		},
	}
}

func (w words) salute(d sales.Doc) string {
	if d.Buyer.Contact == "" {
		return w.DearAll
	}
	return strings.Replace(w.Dear, "%s", d.Buyer.Contact, 1)
}

// The post wants the country in capitals, in German or in the language of the way there.
func countryName(code string) string {
	names := map[string]string{"AT": "ÖSTERREICH", "CH": "SCHWEIZ", "FR": "FRANKREICH", "NL": "NIEDERLANDE", "BE": "BELGIEN", "LU": "LUXEMBURG", "DK": "DÄNEMARK", "PL": "POLEN", "CZ": "TSCHECHIEN",
		"IT": "ITALIEN", "ES": "SPANIEN", "PT": "PORTUGAL", "SE": "SCHWEDEN", "FI": "FINNLAND", "NO": "NORWEGEN", "IE": "IRLAND", "GB": "VEREINIGTES KÖNIGREICH", "US": "USA", "LI": "LIECHTENSTEIN",
		"HU": "UNGARN", "RO": "RUMÄNIEN", "BG": "BULGARIEN", "GR": "GRIECHENLAND", "HR": "KROATIEN", "SI": "SLOWENIEN", "SK": "SLOWAKEI", "EE": "ESTLAND", "LV": "LETTLAND", "LT": "LITAUEN", "MT": "MALTA", "CY": "ZYPERN"}
	if n := names[code]; n != "" {
		return n
	}
	return code
}
