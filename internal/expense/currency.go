package expense

import (
	"math"

	"github.com/eigen-hq/eigen-erp/internal/amount"
)

// From says where the euros of a paper in another currency come from.
type From string

const (
	// Bank: what really left the account. It stands.
	Bank From = "bank"
	// Said: a person entered what it cost in euros. It stands as well.
	Said From = "said"
	// Quoted: an estimate at a rate the paper or a person gave.
	Quoted From = "quoted"
	// Last: an estimate at the rate of our last payment in this currency.
	Last From = "last"
	// Rough: an estimate at a rate that came with the app and may be old.
	Rough From = "rough"
)

// Foreign is a paper in another currency. The sums of the Doc are in euros, because the books are;
// here is what is printed.
//
// The law (§ 16 Abs. 6 UStG) turns tax into euros at the monthly average of the ministry of finance,
// or at the rate of the day where the tax office agrees, shown by the bank's statement. A small
// company takes what the bank took: it has proof of it, it is the cost in the books anyway, and for
// software from abroad the tax it owes and the tax it gets back are the same sum. What is printed
// and the rate go to the tax advisor with it, who can work it out the other way.
type Foreign struct {
	Gross  amount.Cents `json:"gross" jsonschema:"as printed, in the paper's currency"`
	Splits []Split      `json:"splits" jsonschema:"as printed"`
	Tax    amount.Cents `json:"tax,omitempty" jsonschema:"tax of another country in it, as printed"`
	// Rate is the one the euros stand at now.
	Rate amount.Course `json:"rate,omitempty" jsonschema:"how much of the currency one euro is, as the sums in euros stand"`
	By   From          `json:"by,omitempty" jsonschema:"where the euros come from: bank (what really left the account) and said (a person entered it) stand; quoted, last and rough are an estimate until the payment is found; empty: no idea yet"`
	// Euros and Quote are what a person or the paper said, to go back to when a payment is taken off.
	Euros amount.Cents  `json:"euros,omitempty"`
	Quote amount.Course `json:"quote,omitempty"`
}

// Final says whether the euros stand. Otherwise they are an estimate.
func (f Foreign) Final() bool { return f.By == Bank || f.By == Said }

// Spread is how far the euros on the bank account may be from the estimate, in hundredths of a per
// cent: the bank adds up to two or three per cent, the rate moves in a month, and a rate that came
// with the app moves further.
func (f Foreign) Spread() amount.Rate {
	if f.By == Rough {
		return 1500
	}
	return 600
}

// rough is about how much of a currency one euro is: good enough to say what a bill comes to until the
// bank knows, never for the books. Nothing is asked for outside, so it is looked over with a release.
// Reference rates of the European Central Bank of 16 December 2026,
// https://eur-lex.europa.eu/eli/C/2026/6427/oj/eng
var rough = map[string]amount.Course{
	"USD": 107040, "JPY": 17342000, "DKK": 747580, "GBP": 83885, "SEK": 1136850, "CHF": 93260, "ISK": 13660000, "NOK": 1083650,
	"CZK": 2451900, "HUF": 36748000, "PLN": 446830, "RON": 534710, "TRY": 5489290, "AUD": 167230, "CAD": 154610, "HKD": 838580,
	"NZD": 200580, "SGD": 139440, "KRW": 144665000, "ZAR": 1891760, "CNY": 718430, "IDR": 1970826000, "MYR": 447530, "PHP": 6854400,
	"THB": 3638300, "BRL": 615850, "MXN": 2126300, "INR": 9857850,
}

// RoughRate is about how much of a currency one euro is, nothing for one we do not know.
func RoughRate(currency string) amount.Course { return rough[currency] }

// Upright turns a rate around that someone gave as euros for one of the currency: "0.93" for a dollar
// is 1.07 dollars for a euro.
func Upright(currency string, r amount.Course) amount.Course {
	usual := rough[currency]
	if r <= 0 || usual == 0 {
		return max(r, 0)
	}
	far := func(x amount.Course) float64 { return math.Abs(math.Log(float64(x) / float64(usual))) }
	if t := r.Turned(); t > 0 && far(t) < far(r) {
		return t
	}
	return r
}

// Abroad says whether the paper is in another currency.
func (d Doc) Abroad() bool { return d.Currency != "" && d.Currency != "EUR" }

// Printed is the paper with the sums that stand on it, in its own currency.
func (d Doc) Printed() Doc {
	if f := d.Foreign; f != nil {
		d.Gross, d.Splits, d.ForeignTax = f.Gross, f.Splits, f.Tax
	}
	return d
}

// Euros puts the sums of a paper in another currency into euros: into what it cost, or at a rate.
// The parts add up to the whole to the cent.
func (d Doc) Euros(by From, cost amount.Cents, rate amount.Course) Doc {
	if d.Foreign == nil {
		d.Foreign = &Foreign{Gross: d.Gross, Splits: d.Splits, Tax: d.ForeignTax}
	}
	f := *d.Foreign
	if cost == 0 {
		cost = rate.Euros(f.Gross)
	} else {
		rate = amount.CourseOf(f.Gross, cost)
	}
	if f.By, f.Rate = by, rate; cost == 0 {
		f.By, f.Rate = "", 0
	}
	in := func(c amount.Cents) amount.Cents {
		if f.Gross == 0 {
			return 0
		}
		return amount.Cents(amount.MulDiv(int64(c), int64(cost), int64(f.Gross)))
	}
	d.Foreign, d.Gross, d.ForeignTax = &f, cost, in(f.Tax)
	d.Splits = make([]Split, len(f.Splits))
	left := cost
	for i, s := range f.Splits {
		s.Vat = in(s.Vat)
		if s.Net = in(s.Net); i == len(f.Splits)-1 {
			s.Net = left - s.Vat
		}
		left -= s.Gross()
		d.Splits[i] = s
	}
	return d
}
