// Package expense is a bill or a receipt the company got: who wants what, for what, by when, and
// how the tax in it counts. It checks a paper before anyone has to.
package expense

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/pay"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/trip"
	"github.com/eigen-hq/eigen-erp/internal/vat"
)

// Tax is how the tax of a purchase counts.
type Tax string

const (
	Full    Tax = "19"
	Reduced Tax = "7"
	// None: no tax on it, or none we get back.
	None Tax = "none"
	// Reverse: we owe the tax ourselves (§ 13b UStG), such as for software from abroad.
	Reverse Tax = "reverse"
	// EUGoods: goods from another EU country, we owe the tax as well.
	EUGoods Tax = "eu-goods"
	// Import: what customs took for goods from outside the EU. All of the sum is tax, and it comes back
	// (§ 15 Abs. 1 Nr. 2 UStG). It stands on the paper from customs or on the bill of whoever brought the parcel.
	Import Tax = "import"
)

// Taxes is every way, the most common first.
var Taxes = []Tax{Full, Reduced, None, Reverse, EUGoods, Import}

// Rate is the tax printed on the paper.
func (t Tax) Rate() amount.Rate {
	switch t {
	case Full:
		return 1900
	case Reduced:
		return 700
	}
	return 0
}

// Split is one part of an expense: one kind of cost with one kind of tax.
type Split struct {
	Category string       `json:"category,omitempty"`
	Text     string       `json:"text,omitempty"`
	Tax      Tax          `json:"tax"`
	Net      amount.Cents `json:"net"`
	Vat      amount.Cents `json:"vat"`
	// With is said in place of Net and Vat, and never kept: Parted works the two out.
	With amount.Cents `json:"gross,omitzero" jsonschema:"in place of net and vat: the part with its tax, and the two are worked out. The one part that says no sum at all gets what is left of the whole"`
	// Owner: the owner of the company drove or was away, who has accounts apart from the people who
	// work there.
	Owner bool `json:"owner,omitempty"`
}

// Gross is net and tax together.
func (s Split) Gross() amount.Cents { return s.Net + s.Vat }

// Item is a line as it stands on the paper, for people to read.
type Item struct {
	Title string       `json:"title"`
	Qty   amount.Qty   `json:"qty,omitempty"`
	Net   amount.Cents `json:"net"`
}

// Doc is what the paper says.
type Doc struct {
	Supplier sales.Party `json:"supplier"`
	// TaxNumber of the supplier, when it shows no VAT ID.
	TaxNumber string `json:"taxNumber,omitempty"`
	IBAN      string `json:"iban,omitempty"`
	BIC       string `json:"bic,omitempty"`
	Number    string `json:"number,omitempty"`
	// Buyer is whom the paper is made out to.
	Buyer string    `json:"buyer,omitempty"`
	Date  sales.Day `json:"date,omitzero"`
	From  sales.Day `json:"from,omitzero"`
	To    sales.Day `json:"to,omitzero"`
	Due   sales.Day `json:"due,omitzero"`
	// Text says in a few words what it is for.
	Text     string `json:"text,omitempty"`
	Currency string `json:"currency,omitempty"`
	// OnPage is what the page of an e-invoice says where its data says something else: an account or a sum.
	OnPage string       `json:"printed,omitempty"`
	Gross  amount.Cents `json:"gross"`
	Splits []Split      `json:"splits"`
	// Before was asked for on earlier invoices and is taken off on this one: every other sum here is the rest.
	Before amount.Cents `json:"before,omitempty" jsonschema:"what this final invoice takes off because it was asked for or paid earlier, with tax; the other sums are the rest"`
	// ForeignTax is in the net of the splits: tax of another country, which we do not get back here.
	ForeignTax amount.Cents `json:"foreignTax,omitempty"`
	Items      []Item       `json:"items,omitempty"`
	Early      sales.Early  `json:"early,omitzero"`
	// Credit: money comes back to us. The sums stay positive.
	Credit bool `json:"credit,omitempty"`
	// Debit: the supplier collects the money itself.
	Debit bool `json:"debit,omitempty"`
	// Paid: it was paid on the spot, as most receipts are.
	Paid bool `json:"paid,omitempty"`
	// Cash: and in cash, so it never shows on an account.
	Cash bool `json:"cash,omitempty"`
	// Customer is our number there, Refers the invoice a credit note is about.
	Customer string `json:"customer,omitempty"`
	Refers   string `json:"refers,omitempty"`
	// NoReceipt: there was none, and we wrote the paper for it ourselves. No tax in it comes back (§ 15
	// Abs. 1 Nr. 1 UStG wants an invoice).
	NoReceipt bool `json:"noReceipt,omitempty" jsonschema:"there was no receipt, so the app wrote a paper of its own and no tax in it comes back"`
	// Foreign is what is printed on a paper in another currency. All other sums here are in euros.
	Foreign *Foreign `json:"foreign,omitempty"`
	// Meal is what a business meal was about.
	Meal *Meal `json:"meal,omitempty"`
	// Trip is one made for the company, and Money what the traveller gets back for it.
	Trip  *trip.Trip `json:"trip,omitempty"`
	Money *trip.Sums `json:"money,omitempty"`
}

// Untaxed is a paper whose tax does not come back: all of it is what the thing cost.
func (d Doc) Untaxed() Doc {
	d.Splits = slices.Clone(d.Splits)
	for i := range d.Splits {
		s := &d.Splits[i]
		s.Net, s.Vat, s.Tax = s.Gross(), 0, None
	}
	return d
}

// Entertainment is the kind of cost that needs a Meal.
const Entertainment = "entertainment"

// Meal is what the tax office wants to know about a business meal beside the bill of the restaurant,
// which says the rest: what it was about and who took part (§ 4 Abs. 5 Nr. 2 EStG).
type Meal struct {
	Occasion string `json:"occasion,omitempty"`
	Guests   string `json:"guests,omitempty"`
	// By and On: who said so, and when.
	By string    `json:"by,omitempty"`
	On sales.Day `json:"on,omitzero"`
}

// Entertains says whether a part of it is a business meal.
func (d Doc) Entertains() bool {
	return slices.ContainsFunc(d.Splits, func(s Split) bool { return s.Category == Entertainment })
}

// Missing says what is still to be said about a business meal: occasion, guests, both, or nothing.
func (d Doc) Missing() string {
	m := d.Meal
	switch {
	case !d.Entertains():
	case m == nil || m.Occasion == "" && m.Guests == "":
		return "both"
	case m.Occasion == "":
		return "occasion"
	case m.Guests == "":
		return "guests"
	}
	return ""
}

// Net and Vat add up the splits.
func (d Doc) Net() (n amount.Cents) {
	for _, s := range d.Splits {
		n += s.Net
	}
	return n
}

// Vat is the tax printed on the paper.
func (d Doc) Vat() (n amount.Cents) {
	for _, s := range d.Splits {
		n += s.Vat
	}
	return n
}

// SplitGross takes the tax out of a gross sum.
func SplitGross(gross amount.Cents, t Tax) Split {
	if t == Import {
		return Split{Tax: t, Vat: gross}
	}
	net := gross.Net(t.Rate())
	return Split{Tax: t, Net: net, Vat: gross - net}
}

// Parted works out the parts of which only the sum with tax was said, and gives what is left of the whole to
// the one that says nothing.
func (d Doc) Parted() Doc {
	var out []Split
	left, open := d.Gross, -1
	for _, s := range d.Splits {
		if s.With != 0 && s.Net == 0 && s.Vat == 0 {
			x := SplitGross(s.With, s.Tax)
			s.Net, s.Vat = x.Net, x.Vat
		} else if s.Gross() == 0 && open < 0 {
			open = len(out)
		}
		s.With = 0
		left -= s.Gross()
		out = append(out, s)
	}
	if open >= 0 {
		if left > 0 {
			x := SplitGross(left, out[open].Tax)
			out[open].Net, out[open].Vat = x.Net, x.Vat
		} else if len(out) > 1 {
			out = slices.Delete(out, open, open+1)
		}
	}
	d.Splits = out
	return d
}

// ByLines takes the tax of customs out of what stands among the untaxed sums, where a line of the paper names
// it: a carrier lays it out and writes it on its bill without tax of its own, and it would be a cost for good.
// A line that has the duty in it as well is left alone, nobody can tell the two apart.
func (d Doc) ByLines() Doc {
	var tax amount.Cents
	for _, x := range d.Items {
		if name := strings.ToLower(x.Title); importTax.MatchString(name) && !besideTax.MatchString(name) {
			tax += x.Net
		}
	}
	if tax <= 0 || slices.ContainsFunc(d.Splits, func(s Split) bool { return s.Tax == Import }) {
		return d
	}
	one := Split{Tax: Import, Vat: tax}
	for i, s := range d.Splits {
		if s.Tax == None && s.Net >= tax && s.Vat == 0 {
			d.Splits = slices.Clone(d.Splits)
			if d.Splits[i].Net -= tax; d.Splits[i].Net == 0 {
				d.Splits[i] = one
			} else {
				d.Splits = append(d.Splits, one)
			}
			return d
		}
	}
	if (d.Net() + d.Vat() + tax - d.Gross).Abs() <= 2 {
		d.Splits = append(slices.Clone(d.Splits), one)
	}
	return d
}

var (
	importTax = regexp.MustCompile(`einfuhr-?\s?umsatzsteuer|einfuhr-?\s?ust\b|\be-?ust\b|\bimport vat\b`)
	besideTax = regexp.MustCompile(`provision|gebühr|pauschale|entgelt|\bzoll\b|zölle|\bfee\b|\bduty\b|\bduties\b|commission|charge`)
)

// Less takes off what was asked for earlier, from every part by its share: a final invoice repeats
// the whole job, but what the earlier ones asked for is in the books with them.
func (d Doc) Less(before amount.Cents) Doc {
	if before <= 0 || before >= d.Gross {
		return d
	}
	rest := d.Gross - before
	d.Splits, d.ForeignTax = scaled(d.Splits, d.Gross, rest), d.ForeignTax.Share(rest, d.Gross)
	d.Gross, d.Before = rest, before
	return d
}

// scaled brings parts of one sum to another sum. They add up to it to the cent.
func scaled(l []Split, from, to amount.Cents) []Split {
	out := make([]Split, len(l))
	left := to
	for i, s := range l {
		s.Vat = s.Vat.Share(to, from)
		if s.Net = s.Net.Share(to, from); i == len(l)-1 {
			s.Net = left - s.Vat
		}
		left -= s.Gross()
		out[i] = s
	}
	return out
}

// Known is what is already known when a paper comes in.
type Known struct {
	// Today is the day it is looked at.
	Today sales.Day
	// Name and VatID are our own.
	Name, VatID string
	// IBANs we paid this supplier at before, the latest first.
	IBANs []string
	// Twin is another expense that looks like the same paper. Alike is what that one is called when it
	// has no number in common with this one, only the day and the sum: then it may be another after all.
	Twin, Alike string
	// Usual is what this supplier usually costs, zero when there is no usual.
	Usual amount.Cents
	// Steady is what each bill of this supplier cost until now, zero when they differ or do not come regularly.
	Steady amount.Cents
	// Trip is another trip of the same person at the same time.
	Trip string
	// Before says that the invoices a final one takes off are in the books.
	Before bool
}

// Finding is one thing about a paper that someone should know. Stop means: do not pay it before a
// person has looked.
type Finding struct {
	Code string `json:"code"`
	Stop bool   `json:"stop,omitempty"`
	// Seen and Expected fill the sentence the screen makes of the code.
	Seen     string `json:"seen,omitempty"`
	Expected string `json:"expected,omitempty"`
}

// Findings of Check, by code. The words for people are in the messages of the app.
const (
	Ours          = "ours"           // we wrote it ourselves
	Twin          = "twin"           // we have this paper already
	NewIBAN       = "new-iban"       // the money goes to another account than before
	BadIBAN       = "bad-iban"       // the account number has a typing error
	SumOff        = "sum-off"        // the parts do not add up to the total
	TaxOff        = "tax-off"        // the tax does not fit its rate
	NotOurs       = "not-ours"       // made out to someone else
	NoTaxID       = "no-tax-id"      // no input tax without the supplier's tax number
	NoNumber      = "no-number"      // no input tax without an invoice number
	NoDate        = "no-date"        // no date on it
	NoSupplier    = "no-supplier"    // it does not say who it is from
	BadVatID      = "bad-vat-id"     // the VAT ID has a typing error
	Unusual       = "unusual"        // much more than usual
	Dearer        = "dearer"         // it comes regularly and costs more from now on
	ForeignTax    = "foreign-tax"    // foreign tax, not to be claimed here
	OtherCurrency = "other-currency" // not in euros, and what it cost is not certain
	OtherPage     = "other-page"     // the data in the file says something else than its page
	NoOccasion    = "no-occasion"    // a business meal without what it was about or who was there
	SameTrip      = "same-trip"      // this person was somewhere else at that time
	NoAllowance   = "no-allowance"   // a trip abroad without that country's sum for meals
	NoEarlier     = "no-earlier"     // a final invoice takes off one we do not have
	Overdue       = "overdue"        // the day to pay has passed
	Future        = "future"         // dated in the future
)

// SmallInvoice is the sum up to which a receipt needs neither our name nor a number (§ 33 UStDV).
const SmallInvoice amount.Cents = 25000

// Own says whether we are the supplier: one of our own invoices came back to us.
func (d Doc) Own(k Known) bool {
	if d.Supplier.VatID != "" && k.VatID != "" {
		return strings.EqualFold(strings.ReplaceAll(d.Supplier.VatID, " ", ""), strings.ReplaceAll(k.VatID, " ", ""))
	}
	name := strings.Join(words(d.Supplier.Name), " ")
	return name != "" && name == strings.Join(words(k.Name), " ")
}

// Check looks at a paper the way a careful bookkeeper would.
func Check(d Doc, k Known) []Finding {
	var out []Finding
	add := func(code string, stop bool, seen, expected string) {
		out = append(out, Finding{code, stop, seen, expected})
	}
	// What is printed has to fit together as it is printed, in its own currency.
	paper := d.Printed()
	money := func(c amount.Cents) string {
		if d.Abroad() {
			return c.Decimal() + " " + d.Currency
		}
		return c.Decimal()
	}
	if d.Own(k) { // nothing else about it matters
		add(Ours, true, "", "")
		return out
	}
	if k.Twin != "" {
		add(Twin, true, k.Twin, k.Alike)
	}
	if d.IBAN != "" && !d.Paid && !d.Debit {
		iban, err := pay.IBAN(d.IBAN)
		switch {
		case err != nil:
			add(BadIBAN, true, d.IBAN, "")
		case len(k.IBANs) > 0 && !has(k.IBANs, iban):
			add(NewIBAN, true, iban, k.IBANs[0])
		}
	}
	if d.OnPage != "" && !d.Paid && !d.Debit {
		add(OtherPage, true, d.OnPage, "")
	}
	if sum := paper.Net() + paper.Vat(); (sum - paper.Gross).Abs() > 2 {
		add(SumOff, true, money(sum), money(paper.Gross))
	}
	var customs amount.Cents // its proof is the paper of customs, not an invoice with everything on it
	for _, s := range d.Splits {
		if s.Tax == Import {
			customs += s.Vat
		}
	}
	for _, s := range paper.Splits {
		if s.Tax == Import {
			continue
		}
		want := s.Net.Percent(s.Tax.Rate())
		if (want - s.Vat).Abs() > max(2, amount.Cents(2*len(d.Items))) {
			add(TaxOff, false, money(s.Vat), money(want))
			break
		}
	}
	small := d.Gross <= SmallInvoice
	if d.Supplier.Name == "" && !d.NoReceipt { // a parking meter has no name
		add(NoSupplier, false, "", "")
	}
	if d.Date.IsZero() {
		add(NoDate, false, "", "")
	} else if k.Today.Until(d.Date) > 0 && !k.Today.IsZero() {
		add(Future, false, d.Date.String(), "")
	}
	if d.Vat() > customs && !small {
		if d.Number == "" {
			add(NoNumber, false, "", "")
		}
		if d.TaxNumber == "" && d.Supplier.VatID == "" {
			add(NoTaxID, false, "", "")
		}
		if d.Buyer != "" && k.Name != "" && !Same(d.Buyer, k.Name) {
			add(NotOurs, true, d.Buyer, k.Name)
		}
	}
	if id := strings.ToUpper(d.Supplier.VatID); len(id) > 2 && (vat.InEU(id[:2]) || id[:2] == "EL") {
		if _, ok := vat.Shape(d.Supplier.VatID); !ok {
			add(BadVatID, false, d.Supplier.VatID, "")
		}
	}
	if paper.ForeignTax > 0 {
		add(ForeignTax, false, money(paper.ForeignTax), "")
	}
	if d.Abroad() && (d.Foreign == nil || !d.Foreign.Final()) {
		add(OtherCurrency, true, money(paper.Gross), d.Gross.Decimal())
	}
	if what := d.Missing(); what != "" {
		add(NoOccasion, false, what, "")
	}
	if k.Trip != "" {
		add(SameTrip, true, k.Trip, "")
	}
	if d.Money != nil {
		for _, x := range d.Money.Days {
			if x.Why == trip.NoRate {
				add(NoAllowance, true, d.Trip.Country, "")
				break
			}
		}
	}
	if d.Before > 0 && !k.Before {
		add(NoEarlier, false, money(d.Before), "")
	}
	if k.Usual > 0 && d.Gross > 2*k.Usual && d.Gross-k.Usual > 10000 {
		add(Unusual, false, d.Gross.Decimal(), k.Usual.Decimal())
	} else if k.Steady > 0 && d.Gross > k.Steady {
		add(Dearer, false, d.Gross.Decimal(), k.Steady.Decimal())
	}
	if !d.Due.IsZero() && !k.Today.IsZero() && !d.Paid && !d.Debit && d.Due.Until(k.Today) > 0 {
		add(Overdue, false, d.Due.String(), "")
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Stop && !out[j].Stop })
	return out
}

func has(list []string, s string) bool {
	for _, v := range list {
		if c, _ := pay.IBAN(v); c == s {
			return true
		}
	}
	return false
}

var forms = map[string]bool{"gmbh": true, "mbh": true, "ug": true, "haftungsbeschrankt": true, "ag": true, "kg": true, "ohg": true, "gbr": true, "ek": true, "ev": true, "eg": true, "se": true,
	"co": true, "inc": true, "ltd": true, "llc": true, "limited": true, "sarl": true, "bv": true, "sa": true, "srl": true, "spa": true, "kgaa": true, "partg": true, "partgmbb": true,
	"und": true, "and": true, "the": true, "der": true, "die": true, "das": true, "gesellschaft": true, "deutschland": true, "germany": true, "herr": true, "frau": true, "firma": true, "familie": true, "eheleute": true, "dr": true, "prof": true}

// words is a name without its legal form, spelled the same way whoever wrote it.
func words(name string) []string {
	name = strings.NewReplacer("ä", "a", "ö", "o", "ü", "u", "ß", "ss", "é", "e", "è", "e", "&", " ", "+", " ", ".", "", ",", " ", "-", " ", "/", " ", "(", " ", ")", " ", "*", " ").Replace(strings.ToLower(name))
	name = strings.NewReplacer("ae", "a", "oe", "o", "ue", "u").Replace(name)
	var out []string
	for _, w := range strings.Fields(name) {
		if !forms[w] {
			out = append(out, w)
		}
	}
	return out
}

// Plain is a name without its legal form, spelled the same way whoever wrote it and in one word, for
// finding the one that is meant among many.
func Plain(name string) string { return strings.Join(words(name), "") }

// Within says whether all the words of one name stand in the other, two of them at least: "Café Krume" in
// "Café Krume Köln GmbH", "Müller Peter" in "Peter Müller", and never "Müller" in "Peter Müller".
func Within(a, b string) bool {
	x, y := words(a), words(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	return len(x) > 1 && !slices.ContainsFunc(x, func(w string) bool { return !slices.Contains(y, w) })
}

// Same says whether two names can mean the same company or person: "Baeckerei Mueller" on a bank
// statement is the "Bäckerei Müller GmbH" of an invoice, and "Müller" too. All words of the shorter one
// have to stand in the other, or "Hotel Adler Bonn" would be "Hotel Adler Köln".
func Same(a, b string) bool {
	x, y := words(a), words(b)
	if len(x) == 0 || len(y) == 0 {
		return false
	}
	if len(x) > len(y) {
		x, y = y, x
	}
	if strings.Join(x, "") == strings.Join(y, "") {
		return true
	}
	return stand(x, y) && slices.ContainsFunc(x, func(w string) bool { return len(w) > 3 })
}

// Means says whether somebody who says a name can mean the one who is called so: they may leave words out, and
// add only what is known of them, such as the town. "Müller" and "Müller Köln" can be the "Bäckerei Müller" in
// Köln. "Müller Gartenbau" never is: that is somebody we do not know yet, and must not get what is theirs.
func Means(said, name string, more ...string) bool {
	return Same(said, name) && stand(words(said), words(name+" "+strings.Join(more, " ")))
}

// stand says whether each of some words is among others, written out or not.
func stand(some, others []string) bool {
	return !slices.ContainsFunc(some, func(w string) bool {
		return !slices.ContainsFunc(others, func(v string) bool {
			return w == v || len(w) > 4 && strings.HasPrefix(v, w) || len(v) > 4 && strings.HasPrefix(w, v)
		})
	})
}
