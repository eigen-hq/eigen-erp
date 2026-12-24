// Package vat knows how German value added tax treats a sale or a purchase: the rate, what the
// invoice has to say about it, and which treatment follows from who buys what where.
package vat

import (
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
)

// Key names one treatment. It is what is stored and what the API speaks.
type Key string

const (
	Full       Key = "19"         // 19 %
	Reduced    Key = "7"          // 7 %
	Zero       Key = "0"          // 0 %, small photovoltaic systems, § 12 Abs. 3 UStG
	Reverse    Key = "reverse"    // the buyer owes the tax, inside Germany, § 13b UStG
	EUService  Key = "eu-service" // a service to a company in the EU, the buyer owes the tax
	EUGoods    Key = "eu-goods"   // goods to a company in the EU, § 4 Nr. 1b UStG
	Export     Key = "export"     // goods to a country outside the EU, § 4 Nr. 1a UStG
	Abroad     Key = "abroad"     // a service to a company outside the EU, not taxable here
	Exempt     Key = "exempt"     // exempt by its kind, § 4 Nr. 8 to 29 UStG
	SmallTrade Key = "small"      // small business without tax, § 19 UStG
)

// A Treatment is what a key means on paper and in the e-invoice.
type Treatment struct {
	Key  Key
	Rate amount.Rate
	// Category is the code of EN 16931 (UNTDID 5305), Code the reason from the VATEX list.
	Category, Code string
	// Short names it in a list, Note is the sentence the law wants on the invoice.
	Short, Note map[string]string
}

func both(de, en string) map[string]string { return map[string]string{"de": de, "en": en} }

var all = []Treatment{
	{Full, 1900, "S", "", both("19 %", "19%"), nil},
	{Reduced, 700, "S", "", both("7 %", "7%"), nil},
	{Zero, 0, "Z", "", both("0 % (Photovoltaik)", "0% (photovoltaics)"),
		both("Umsatzsteuersatz 0 % nach § 12 Abs. 3 UStG.", "Zero VAT rate under section 12 (3) of the German VAT Act.")},
	{Reverse, 0, "AE", "VATEX-EU-AE", both("Kunde zahlt die Steuer (§ 13b)", "Customer pays the VAT (section 13b)"),
		both("Steuerschuldnerschaft des Leistungsempfängers (§ 13b UStG).", "Reverse charge: the recipient owes the VAT (section 13b of the German VAT Act).")},
	{EUService, 0, "AE", "VATEX-EU-AE", both("Leistung in die EU", "Service to the EU"),
		both("Steuerschuldnerschaft des Leistungsempfängers (Reverse Charge, Art. 196 MwStSystRL).", "Reverse charge: the recipient owes the VAT (Article 196 of the VAT Directive).")},
	{EUGoods, 0, "K", "VATEX-EU-IC", both("Lieferung in die EU", "Goods to the EU"),
		both("Steuerfreie innergemeinschaftliche Lieferung (§ 4 Nr. 1b UStG).", "VAT-exempt intra-Community supply (section 4 no. 1b of the German VAT Act).")},
	{Export, 0, "G", "VATEX-EU-G", both("Ausfuhr", "Export"),
		both("Steuerfreie Ausfuhrlieferung (§ 4 Nr. 1a UStG).", "VAT-exempt export (section 4 no. 1a of the German VAT Act).")},
	{Abroad, 0, "O", "VATEX-EU-O", both("Leistung außerhalb der EU", "Service outside the EU"),
		both("Nicht im Inland steuerbare Leistung.", "Not taxable in Germany.")},
	{Exempt, 0, "E", "", both("Steuerfrei (§ 4)", "Exempt (section 4)"),
		both("Umsatzsteuerfrei nach § 4 UStG.", "Exempt from VAT under section 4 of the German VAT Act.")},
	{SmallTrade, 0, "E", "", both("Kleinunternehmer", "Small business"),
		both("Kein Ausweis von Umsatzsteuer, da Kleinunternehmer nach § 19 UStG.", "No VAT is shown because the seller is a small business under section 19 of the German VAT Act.")},
}

// All lists every treatment, the most common first.
func All() []Treatment { return all }

// Of finds a treatment by its key.
func Of(k Key) (Treatment, bool) {
	for _, t := range all {
		if t.Key == k {
			return t, true
		}
	}
	return Treatment{}, false
}

// Text is a word in the language asked for, German when it lacks one.
func Text(m map[string]string, lang string) string {
	if s := m[lang]; s != "" {
		return s
	}
	return m["de"]
}

const eu = " AT BE BG CY CZ DE DK EE ES FI FR GR HR HU IE IT LT LU LV MT NL PL PT RO SE SI SK "

// InEU says whether a country is in the EU, by its two letters.
func InEU(country string) bool {
	return len(country) == 2 && strings.Contains(eu, " "+strings.ToUpper(country)+" ")
}

// A Sale is what the treatment follows from.
type Sale struct {
	// Small: the seller is a small business (§ 19 UStG).
	Small bool
	// Country and VatID are the buyer's; a buyer without a VAT ID counts as a private person.
	Country, VatID string
	// Goods, not a service.
	Goods bool
	// Usual is what this seller takes at home: 19 % unless it says otherwise.
	Usual Key
}

// For is the treatment a sale gets by rule. A person or the AI may choose another one: building
// work between builders, a service bound to a place, goods picked up here.
func For(s Sale) Key {
	usual := s.Usual
	if usual == "" {
		usual = Full
	}
	country := strings.ToUpper(s.Country)
	if s.Small {
		return SmallTrade
	}
	switch {
	case country == "" || country == "DE":
		return usual
	case InEU(country) && s.VatID == "":
		return usual
	case InEU(country) && s.Goods:
		return EUGoods
	case InEU(country):
		return EUService
	case s.Goods:
		return Export
	default:
		return Abroad
	}
}

// Shape is how a VAT ID looks in its country. It is no proof that the number exists: that is what
// the EU's own check is for.
func Shape(id string) (clean string, ok bool) {
	clean = strings.ToUpper(strings.NewReplacer(" ", "", ".", "", "-", "", "/", "").Replace(id))
	if len(clean) < 4 {
		return clean, false
	}
	country, rest := clean[:2], clean[2:]
	if country == "EL" {
		country = "GR"
	}
	if !InEU(country) && country != "XI" {
		return clean, false
	}
	if country == "DE" {
		return clean, len(rest) == 9 && digits(rest) && deCheck(rest)
	}
	if n, fixed := map[string]int{"AT": 9, "BE": 10, "DK": 8, "EE": 9, "FI": 8, "FR": 11, "GR": 9, "HR": 11, "HU": 8, "IT": 11,
		"LU": 8, "LV": 11, "MT": 8, "NL": 12, "PL": 10, "PT": 9, "SE": 12, "SI": 8, "SK": 10, "ES": 9, "CY": 9}[country]; fixed && len(rest) != n {
		return clean, false
	}
	return clean, len(rest) >= 2 && len(rest) <= 13
}

func digits(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

// deCheck is the check digit of a German VAT ID (ISO 7064, MOD 11,10).
func deCheck(s string) bool {
	p := 10
	for _, r := range s[:8] {
		sum := (int(r-'0') + p) % 10
		if sum == 0 {
			sum = 10
		}
		p = sum * 2 % 11
	}
	return (11-p)%10 == int(s[8]-'0')
}
