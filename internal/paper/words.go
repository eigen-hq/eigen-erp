package paper

import (
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/sales"
)

type words struct {
	Kind, Total                                                         map[sales.Kind]string
	Date, Done, DoneOn, Customer, Reference, Order, TheirVat, GoodUntil string
	No, What, Amount, Price, VatHead, Sum, Less, OnRequest              string
	Net, Tax, On, Gross, AlreadyPaid, PayBy, PayEarly, Scan, Close      string
	TakesBack, VatID, TaxNo, Page, Dear, DearAll                        string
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
