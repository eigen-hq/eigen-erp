package paper

import (
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// reminderWords is how one letter sounds: %s in Text is the day to pay by.
type reminderWords struct{ Name, One, Many, End string }

type words struct {
	Kind, Total                                                         map[sales.Kind]string
	Step                                                                map[sales.Step]string
	Earlier, TaxIn, TaxLeft, NotDone, InHere, InsteadOf, Down           string
	Date, Done, DoneOn, Customer, Reference, Order, TheirVat, GoodUntil string
	No, What, Amount, Price, VatHead, Sum, Less, OnRequest              string
	Net, Tax, On, Gross, AlreadyPaid, PayBy, PayEarly, Scan, Close      string
	TakesBack, VatID, TaxNo, Page, Dear, DearAll                        string
	Paper, Of, WasDue, Open, Interest, Lump, Fee, All, ItsNumber        string
	With, WithMany, HoursList, HoursFor, Hours, HoursAll, Who, Other    string
	OrderFor, OrderIntro, Delivery, DeliveryFor, DeliveryIntro          string
	Received, SignDay, SignName                                         string
	Remind                                                              []reminderWords
}

func wordsFor(lang string) words {
	if lang == "en" {
		return words{
			Kind:    map[sales.Kind]string{sales.Quote: "Quote", sales.Invoice: "Invoice", sales.Cancellation: "Cancellation invoice"},
			Total:   map[sales.Kind]string{sales.Quote: "Total", sales.Invoice: "Amount due", sales.Cancellation: "Amount credited"},
			Step:    map[sales.Step]string{sales.Part: "Progress invoice", sales.Final: "Final invoice"},
			Earlier: "Paid on progress invoice %s of %s", TaxIn: "including %s VAT", TaxLeft: "VAT in it", NotDone: "This is a progress payment for work that is not finished yet. The final invoice will take it off.",
			InHere:    "What was still open on progress invoice %s is included here. Please pay only this amount.",
			InsteadOf: "This invoice replaces invoice %s of %s, which is cancelled.", Down: "%s of the total, %s, are due with the order, the rest when the work is done.",
			Date: "Date", Done: "Supplied", DoneOn: "Date of supply", Customer: "Customer no.", Reference: "Your reference", Order: "Your order", TheirVat: "Your VAT ID", GoodUntil: "Valid until",
			No: "No.", What: "Description", Amount: "Quantity", Price: "Unit price", VatHead: "VAT", Sum: "Amount", Less: "less %s discount", OnRequest: "optional",
			Net: "Net", Tax: "VAT %s", On: "on %s", Gross: "Gross", AlreadyPaid: "Already paid",
			PayBy: "Please pay %s by %s, stating %s.", PayEarly: "If you pay by %s, you may deduct %s and pay %s.", Scan: "Pay by banking app",
			Close: "Kind regards", TakesBack: "This cancels our invoice %s of %s in full.", VatID: "VAT ID", TaxNo: "Tax no.", Page: "Page", Dear: "Dear %s,", DearAll: "Dear Sir or Madam,",
			Paper: "Invoice", Of: "Date", WasDue: "Due", Open: "Open", Interest: "Interest on arrears until %s", Lump: "Lump sum under section 288 (5) BGB", Fee: "Reminder fee", All: "Total due", ItsNumber: "the invoice number",
			With: "Enclosed: %s", WithMany: "Enclosed: %s", HoursList: "Timesheet", HoursFor: "Timesheet for %s", Hours: "Hours", HoursAll: "Hours in all", Who: "By", Other: "Other",
			OrderFor: "Order confirmation for %s", OrderIntro: "thank you for your order, which we hereby confirm:", Delivery: "Delivery note", DeliveryFor: "Delivery note for %s", DeliveryIntro: "This is what we bring you today:",
			Received: "Everything has arrived, without any visible damage.", SignDay: "Place, date", SignName: "Signature",
			Remind: []reminderWords{
				{"Payment reminder", "you may simply have missed it: we have not received a payment for this invoice yet.", "you may simply have missed it: we have not received a payment for these invoices yet.", "Please transfer the amount by %s. If you have paid in the meantime, please ignore this letter."},
				{"Second reminder", "the invoice below is still unpaid.", "the invoices below are still unpaid.", "Please transfer the amount by %s. If something about it is unclear, just call us, we will sort it out."},
				{"Final reminder", "despite our letters the invoice below is still unpaid.", "despite our letters the invoices below are still unpaid.", "Please transfer the full amount by %s. After that we will have to take legal steps, which would cost you more."},
			},
		}
	}
	return words{
		Kind:    map[sales.Kind]string{sales.Quote: "Angebot", sales.Invoice: "Rechnung", sales.Cancellation: "Stornorechnung"},
		Total:   map[sales.Kind]string{sales.Quote: "Gesamt", sales.Invoice: "Zu zahlen", sales.Cancellation: "Gutgeschrieben"},
		Step:    map[sales.Step]string{sales.Part: "Abschlagsrechnung", sales.Final: "Schlussrechnung"},
		Earlier: "Bezahlt auf Abschlagsrechnung %s vom %s", TaxIn: "darin %s Umsatzsteuer", TaxLeft: "Darin Umsatzsteuer", NotDone: "Das ist ein Abschlag für eine Leistung, die noch nicht abgeschlossen ist. Die Schlussrechnung zieht ihn wieder ab.",
		InHere:    "Was auf Abschlagsrechnung %s noch offen war, ist hier enthalten. Bitte zahlen Sie nur noch diesen Betrag.",
		InsteadOf: "Diese Rechnung ersetzt die stornierte Rechnung %s vom %s.", Down: "%s der Summe, also %s, sind bei Auftrag fällig, der Rest nach Fertigstellung.",
		Date: "Datum", Done: "Leistungszeitraum", DoneOn: "Leistungsdatum", Customer: "Kundennummer", Reference: "Ihr Zeichen", Order: "Ihre Bestellung", TheirVat: "Ihre USt-IdNr.", GoodUntil: "Gültig bis",
		No: "Pos.", What: "Leistung", Amount: "Menge", Price: "Einzelpreis", VatHead: "USt.", Sum: "Betrag", Less: "abzüglich %s Rabatt", OnRequest: "auf Wunsch",
		Net: "Netto", Tax: "Umsatzsteuer %s", On: "auf %s", Gross: "Brutto", AlreadyPaid: "Schon bezahlt",
		PayBy: "Bitte überweisen Sie %s bis zum %s. Als Verwendungszweck genügt %s.", PayEarly: "Bei Zahlung bis zum %s ziehen Sie %s Skonto ab und zahlen %s.", Scan: "Mit der Banking-App bezahlen",
		Close: "Freundliche Grüße", TakesBack: "hiermit nehmen wir unsere Rechnung %s vom %s vollständig zurück.", VatID: "USt-IdNr.", TaxNo: "Steuernummer", Page: "Seite", Dear: "Guten Tag %s,", DearAll: "Guten Tag,",
		Paper: "Rechnung", Of: "Vom", WasDue: "Fällig am", Open: "Offen", Interest: "Verzugszinsen bis %s", Lump: "Pauschale nach § 288 Abs. 5 BGB", Fee: "Mahnkosten", All: "Zu zahlen", ItsNumber: "die Rechnungsnummer",
		With: "Anlage: %s", WithMany: "Anlagen: %s", HoursList: "Stundennachweis", HoursFor: "Stundennachweis zu %s", Hours: "Stunden", HoursAll: "Stunden zusammen", Who: "Wer", Other: "Sonstiges",
		OrderFor: "Auftragsbestätigung zu %s", OrderIntro: "vielen Dank für Ihren Auftrag, den wir hiermit bestätigen:", Delivery: "Lieferschein", DeliveryFor: "Lieferschein zu %s", DeliveryIntro: "Das bringen wir Ihnen:",
		Received: "Alles ist vollständig und ohne sichtbare Schäden angekommen.", SignDay: "Ort, Datum", SignName: "Unterschrift",
		Remind: []reminderWords{
			{"Zahlungserinnerung", "vielleicht ist es nur untergegangen: Zu dieser Rechnung haben wir noch keine Zahlung erhalten.", "vielleicht ist es nur untergegangen: Zu diesen Rechnungen haben wir noch keine Zahlung erhalten.", "Bitte überweisen Sie den Betrag bis zum %s. Falls Sie inzwischen bezahlt haben, betrachten Sie dieses Schreiben als erledigt."},
			{"Mahnung", "die folgende Rechnung ist weiterhin offen.", "die folgenden Rechnungen sind weiterhin offen.", "Bitte überweisen Sie den Betrag bis zum %s. Falls etwas unklar ist, rufen Sie uns gern an, wir finden eine Lösung."},
			{"Letzte Mahnung", "trotz unserer Schreiben ist die folgende Rechnung noch offen.", "trotz unserer Schreiben sind die folgenden Rechnungen noch offen.", "Bitte überweisen Sie den gesamten Betrag bis zum %s. Danach müssen wir rechtliche Schritte einleiten, die für Sie weitere Kosten bedeuten."},
		},
	}
}

// Name is what a document is called, without its number.
func Name(d sales.Doc) string { return wordsFor(d.Lang).name(d.Kind, d.Step) }

// NameOf is the same in a language of one's own choice.
func NameOf(k sales.Kind, s sales.Step, lang string) string { return wordsFor(lang).name(k, s) }

func (w words) name(k sales.Kind, s sales.Step) string {
	if n := w.Step[s]; n != "" && k == sales.Invoice {
		return n
	}
	return w.Kind[k]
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
