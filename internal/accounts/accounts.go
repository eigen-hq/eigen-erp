// Package accounts knows where a cost or a sale goes in the books of a German company, in the two
// charts of accounts nearly every tax advisor uses. People see the names, never the numbers.
package accounts

import (
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/vat"
)

// Chart is SKR03 or SKR04.
type Chart string

const (
	SKR03 Chart = "03"
	SKR04 Chart = "04"
)

// Pair is one account in both charts.
type Pair struct{ A03, A04 int }

// In is its number in a chart.
func (p Pair) In(c Chart) int {
	if c == SKR04 {
		return p.A04
	}
	return p.A03
}

// Category is a kind of cost, in words people use.
type Category struct {
	Key  string            `json:"key"`
	Name map[string]string `json:"name"`
	// Group puts it with its like in a picture.
	Group string `json:"group"`
	Pair  `json:"-"`
	// words that give it away on a paper or a bank statement.
	words string
}

func both(de, en string) map[string]string { return map[string]string{"de": de, "en": en} }

// Categories, in the order of a list.
var Categories = []Category{
	{"goods", both("Waren und Material", "Goods and materials"), "work", Pair{3200, 5200}, "großhandel wareneingang rohstoff material metro mehl"},
	{"services", both("Fremdleistungen", "Subcontractors"), "work", Pair{3100, 5900}, "freelance honorar subunternehmer freie mitarbeit"},
	{"software", both("Software und IT", "Software and IT"), "office", Pair{4806, 6495}, "software saas cloud hosting domain lizenz license subscription github adobe microsoft google workspace hetzner ionos strato openai anthropic slack notion figma atlassian aws dropbox zoom"},
	{"equipment", both("Geräte und Ausstattung", "Equipment"), "office", Pair{420, 650}, "laptop notebook monitor macbook drucker schreibtisch stuhl apple thinkpad dell lenovo cyberport notebooksbilliger ikea kaffeemaschine"},
	{"office", both("Büromaterial", "Office supplies"), "office", Pair{4930, 6815}, "büro papier toner stifte ordner staples viking schreibwaren"},
	{"phone", both("Telefon", "Phone"), "office", Pair{4920, 6805}, "telekom vodafone telefonica o2 mobilfunk festnetz handy sipgate congstar"},
	{"internet", both("Internet", "Internet"), "office", Pair{4925, 6810}, "internet dsl glasfaser 1&1 kabel"},
	{"postage", both("Porto und Versand", "Postage and shipping"), "office", Pair{4910, 6800}, "porto deutsche post dhl hermes ups gls dpd versand briefmarke fedex"},
	{"books", both("Bücher und Zeitschriften", "Books and magazines"), "office", Pair{4940, 6820}, "buch zeitschrift verlag abo thalia fachliteratur"},
	{"rent", both("Miete", "Rent"), "place", Pair{4210, 6310}, "miete coworking büroraum wework vermietung nebenkosten"},
	{"energy", both("Strom, Gas, Wasser", "Power, gas, water"), "place", Pair{4240, 6325}, "strom gas wasser stadtwerke vattenfall eon enbw lichtblick energie naturstrom"},
	{"cleaning", both("Reinigung", "Cleaning"), "place", Pair{4250, 6330}, "reinigung gebäudereinigung putz"},
	{"repair", both("Reparatur und Wartung", "Repairs and maintenance"), "place", Pair{4805, 6470}, "reparatur wartung instandhaltung"},
	{"travel", both("Reisen", "Travel"), "road", Pair{4660, 6650}, "bahn db vertrieb lufthansa eurowings flug taxi uber bolt freenow flixbus bvg hvv mvg ticket reise"},
	{"hotel", both("Übernachtung", "Hotels"), "road", Pair{4666, 6660}, "hotel übernachtung booking airbnb motel pension"},
	{"meals", both("Verpflegung auf Reisen", "Meals while travelling"), "road", Pair{4664, 6664}, "verpflegungsmehraufwand"},
	{"mileage", both("Kilometergeld", "Mileage"), "road", Pair{4668, 6668}, "kilometergeld"},
	{"car", both("Auto, laufende Kosten", "Car, running costs"), "road", Pair{4530, 6530}, "tankstelle aral shell esso jet total kraftstoff diesel super parken parkhaus parkuhr parkschein parkplatz maut ladestation autowäsche"},
	{"car-repair", both("Auto, Reparatur", "Car, repairs"), "road", Pair{4540, 6540}, "werkstatt autohaus tüv dekra reifen atu inspektion"},
	{"car-insurance", both("Auto, Versicherung", "Car, insurance"), "road", Pair{4520, 6520}, "kfz-versicherung"},
	{"leasing", both("Leasing Auto", "Car leasing"), "road", Pair{4570, 6560}, "leasing leasingrate"},
	{"entertainment", both("Bewirtung", "Business meals"), "people", Pair{4650, 6640}, "restaurant bewirtung gaststätte café pizzeria trattoria bistro"},
	{"gifts", both("Geschenke", "Gifts"), "people", Pair{4630, 6610}, "geschenk blumen präsent"},
	{"training", both("Weiterbildung", "Training"), "people", Pair{4945, 6821}, "schulung seminar kurs weiterbildung konferenz workshop udemy"},
	{"ads", both("Werbung", "Advertising"), "people", Pair{4600, 6600}, "werbung google ads facebook meta linkedin anzeige druckerei flyer messe instagram"},
	{"insurance", both("Versicherungen", "Insurance"), "duties", Pair{4360, 6400}, "versicherung allianz axa haftpflicht hdi ergo hiscox"},
	{"fees", both("Beiträge und Gebühren", "Memberships and fees"), "duties", Pair{4380, 6420}, "ihk handwerkskammer berufsgenossenschaft beitrag rundfunk gebühr verband"},
	{"legal", both("Rechtsberatung", "Legal advice"), "duties", Pair{4950, 6825}, "rechtsanwalt notar kanzlei amtsgericht handelsregister"},
	{"bookkeeping", both("Steuerberatung und Buchhaltung", "Tax advisor and bookkeeping"), "duties", Pair{4955, 6830}, "steuerberat steuerkanzlei buchführung datev jahresabschluss"},
	{"bank", both("Bankgebühren", "Bank fees"), "duties", Pair{4970, 6855}, "kontoführung entgelt bankgebühr abschluss kartengebühr paypal stripe sumup klarna gebühren"},
	{"interest", both("Zinsen", "Interest"), "duties", Pair{2120, 7320}, "zinsen darlehen"},
	{"other", both("Sonstiges", "Other"), "other", Pair{4900, 6300}, ""},
}

// Of finds a category, Other when it is unknown.
func Of(key string) Category {
	for _, c := range Categories {
		if c.Key == key {
			return c
		}
	}
	return Categories[len(Categories)-1]
}

// Known says whether there is such a category.
func Known(key string) bool { return key == "other" || Of(key).Key == key }

// Guess finds a category by the words on a paper. It says nothing rather than something wrong; what
// it leaves open the model decides, and what a person chose last for a supplier wins over both.
func Guess(texts ...string) (string, bool) {
	text := " " + strings.ToLower(strings.Join(texts, " ")) + " "
	best, score := "", 0
	for _, c := range Categories {
		n := 0
		for _, w := range strings.Fields(c.words) {
			switch {
			case len(w) <= 4 && strings.Contains(text, " "+w+" "):
				n += 2
			case len(w) > 4 && strings.Contains(text, w):
				n += 2
			}
		}
		if n > score {
			best, score = c.Key, n
		} else if n == score && n > 0 {
			best = "" // two fit equally well
		}
	}
	return best, best != ""
}

// First finds a category where somebody says in their own words what they paid for: the first thing they
// name is what it was, the rest where or for whom, as in "parking at the hotel".
func First(text string) string {
	words := strings.Fields(text)
	for i := range words {
		if c, ok := Guess(words[:i+1]...); ok {
			return c
		}
	}
	return ""
}

// LowValue is the net price up to which a thing is written off at once (§ 6 Abs. 2 EStG).
const LowValue amount.Cents = 80000

// A Posting is one half of a booking for a cost.
type Posting struct {
	Account int
	// Key is DATEV's tax key; empty on accounts that know their tax themselves.
	Key string
	// Share of the sum in hundredths of a percent.
	Share amount.Rate
	Text  string
}

// owner has the accounts for what the owner of a company gets back for a trip. The other ones are
// for the people who work there. DATEV's standard charts for 2026.
var owner = map[string]Pair{"mileage": {4590, 6590}, "meals": {4674, 6674}}

// Cost says where a part of an expense goes.
func Cost(c Chart, s expense.Split) []Posting {
	cat := Of(s.Category)
	key := map[expense.Tax]string{expense.Full: "9", expense.Reduced: "8", expense.Reverse: "94", expense.EUGoods: "19"}[s.Tax]
	one := func(p Pair, key string) []Posting { return []Posting{{Account: p.In(c), Key: key, Share: 10000}} }
	if p, ok := owner[cat.Key]; ok && s.Owner {
		return one(p, key)
	}
	if s.Tax == expense.Import {
		return one(Pair{1588, 1433}, "")
	}
	switch cat.Key {
	case "goods":
		switch s.Tax {
		case expense.Full:
			return one(Pair{3400, 5400}, "")
		case expense.Reduced:
			return one(Pair{3300, 5300}, "")
		}
	case "equipment":
		if s.Net <= LowValue {
			return one(Pair{480, 670}, key)
		}
	case expense.Entertainment: // 70 % count as a cost, the tax counts in full (§ 4 Abs. 5 Nr. 2 EStG)
		return []Posting{
			{Account: Pair{4650, 6640}.In(c), Key: key, Share: 7000},
			{Account: Pair{4654, 6644}.In(c), Key: key, Share: 3000},
		}
	}
	return one(cat.Pair, key)
}

var income = map[vat.Key]Pair{
	vat.Full: {8400, 4400}, vat.Reduced: {8300, 4300}, vat.Zero: {8290, 4290}, vat.Reverse: {8337, 4337}, vat.EUService: {8336, 4336},
	vat.EUGoods: {8125, 4125}, vat.Export: {8120, 4120}, vat.Abroad: {8338, 4338}, vat.Exempt: {8100, 4100}, vat.SmallTrade: {8195, 4185},
}

// Income is where a sale goes.
func Income(c Chart, k vat.Key) int { return income[k].In(c) }

// Advance is where money goes that came in before the work was done, until the final invoice takes it
// up. The accounts know their tax, which is due with the money.
func Advance(c Chart, k vat.Key) int {
	switch k {
	case vat.Full:
		return Pair{1718, 3272}.In(c)
	case vat.Reduced:
		return Pair{1711, 3260}.In(c)
	case vat.Zero:
		return Pair{1714, 3264}.In(c)
	}
	return Pair{1719, 3280}.In(c)
}

// BadDebt is the account for an invoice nobody will pay. It brings the tax back.
func BadDebt(c Chart, k vat.Key) int {
	switch k {
	case vat.Full:
		return Pair{2406, 6936}.In(c)
	case vat.Reduced:
		return Pair{2401, 6931}.In(c)
	case vat.EUGoods, vat.EUService:
		return Pair{2402, 6932}.In(c)
	}
	return Pair{2400, 6930}.In(c)
}

// EarlyGiven is the account for a discount a customer took for paying soon.
func EarlyGiven(c Chart, k vat.Key) int {
	switch k {
	case vat.Full:
		return Pair{8736, 4736}.In(c)
	case vat.Reduced:
		return Pair{8731, 4731}.In(c)
	}
	return Pair{8730, 4730}.In(c)
}

// EarlyTaken is the account for a discount we took.
func EarlyTaken(c Chart, t expense.Tax) int {
	switch t {
	case expense.Full:
		return Pair{3736, 5736}.In(c)
	case expense.Reduced:
		return Pair{3731, 5731}.In(c)
	}
	return Pair{3730, 5730}.In(c)
}

// Purpose is what a movement on the bank account is for when no paper belongs to it.
type Purpose struct {
	Key  string            `json:"key"`
	Name map[string]string `json:"name"`
	Pair `json:"-"`
	// In: money that comes in, otherwise it goes out.
	In    bool `json:"in"`
	words string
}

// Purposes, for money that moves without a bill.
var Purposes = []Purpose{
	{"wages", both("Löhne und Gehälter", "Wages"), Pair{1740, 3720}, false, "lohn gehalt salary"},
	{"social", both("Krankenkassen und Sozialversicherung", "Social security"), Pair{1742, 3740}, false, "aok barmer dak techniker krankenkasse bkk ikk knappschaft minijob sozialversicherung"},
	{"wage-tax", both("Lohnsteuer", "Wage tax"), Pair{1741, 3730}, false, "lohnsteuer lohnst"},
	{"vat-ahead", both("Sondervorauszahlung zur Umsatzsteuer", "Special advance on the VAT"), Pair{1781, 3830}, false, "sondervorauszahlung ust-sondervorauszahlung"},
	{"vat", both("Umsatzsteuer ans Finanzamt", "VAT to the tax office"), Pair{1780, 3820}, false, "umsatzsteuer umsatzst ust-va ust"},
	{"trade-tax", both("Gewerbesteuer", "Trade tax"), Pair{4320, 7610}, false, "gewerbesteuer"},
	{"income-tax", both("Körperschaftsteuer", "Corporation tax"), Pair{2200, 7600}, false, "körperschaftsteuer koerperschaftst"},
	{"bank", both("Bankgebühren", "Bank fees"), Pair{4970, 6855}, false, "kontoführung entgelt entgeltabrechnung abschluss kontofuehrung rechnungsabschluss"},
	{"interest", both("Zinsen", "Interest"), Pair{2120, 7320}, false, "zinsen"},
	{"loan", both("Rückzahlung Darlehen", "Loan repayment"), Pair{1705, 3560}, false, "tilgung darlehen"},
	{"transfer", both("Zwischen eigenen Konten", "Between own accounts"), Pair{1360, 1460}, false, "umbuchung übertrag uebertrag"},
	{"private", both("Privat entnommen", "Taken out privately"), Pair{1800, 2100}, false, "privatentnahme entnahme"},
	{"unclear-out", both("Mit der Steuerberatung klären", "Ask the tax advisor"), Pair{1590, 1370}, false, ""},
	{"private-in", both("Privat eingezahlt", "Paid in privately"), Pair{1890, 2180}, true, "privateinlage einlage"},
	{"loan-in", both("Darlehen erhalten", "Loan received"), Pair{1705, 3560}, true, "darlehen auszahlung"},
	{"tax-back", both("Steuer erstattet", "Tax refund"), Pair{1780, 3820}, true, "erstattung finanzamt"},
	{"interest-in", both("Zinsen erhalten", "Interest received"), Pair{2650, 7100}, true, "habenzinsen zinsgutschrift"},
	{"transfer-in", both("Zwischen eigenen Konten", "Between own accounts"), Pair{1360, 1460}, true, "umbuchung übertrag uebertrag"},
	{"unclear-in", both("Mit der Steuerberatung klären", "Ask the tax advisor"), Pair{1590, 1370}, true, ""},
}

// PurposeOf finds a purpose.
func PurposeOf(key string) (Purpose, bool) {
	for _, p := range Purposes {
		if p.Key == key {
			return p, true
		}
	}
	return Purpose{}, false
}

// Without explains money that moves without a paper of its own: a purpose, or for money that goes out
// also a kind of cost that a contract stands behind, such as rent.
func Without(key string, in bool) (Purpose, bool) {
	if p, ok := PurposeOf(key); ok {
		return p, p.In == in
	}
	if c := Of(key); !in && key != "" && Known(key) {
		return Purpose{Key: c.Key, Name: c.Name, Pair: c.Pair}, true
	}
	return Purpose{}, false
}

// CostOf says which kind of cost such money is; none when it is no cost, such as a repaid loan.
func CostOf(purpose string) (string, bool) {
	switch purpose {
	case "wages", "social", "wage-tax":
		return "wages", true
	}
	if purpose == "" || !Known(purpose) {
		return "", false
	}
	return purpose, true
}

// Wages is what the people here cost, which no bill says.
var Wages = Category{Key: "wages", Name: both("Löhne und Abgaben", "Wages and duties"), Group: "wages"}

// GuessPurpose finds it by the words on the statement.
func GuessPurpose(in bool, texts ...string) (string, bool) {
	text := strings.ToLower(strings.Join(texts, " "))
	split := func(r rune) bool { return strings.ContainsRune(" .,;:/()+", r) }
	have := " " + strings.Join(strings.FieldsFunc(text, split), " ") + " "
	for _, p := range Purposes {
		if p.In != in {
			continue
		}
		for _, w := range strings.Fields(p.words) {
			if strings.Contains(have, " "+w) && (len(w) > 4 || strings.Contains(have, " "+w+" ")) {
				return p.Key, true
			}
		}
	}
	return "", false
}

// Accounts for money.
var (
	Bank = Pair{1200, 1800}
	Cash = Pair{1000, 1600}
	// Under is money under way: it left one place and has not arrived at the other.
	Under = Pair{1360, 1460}
)

// FirstCustomer and FirstSupplier start the numbers of the people we deal with.
const (
	FirstCustomer = 10001
	LastCustomer  = 69999
	FirstSupplier = 70001
	LastSupplier  = 99999
)
