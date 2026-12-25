// Package expense is a bill or a receipt the company got: who wants what, for what, by when, and
// how the tax in it counts. It checks a paper before anyone has to.
package expense

import (
	"sort"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/pay"
	"github.com/eigen-hq/eigen-erp/internal/sales"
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
)

// Taxes is every way, the most common first.
var Taxes = []Tax{Full, Reduced, None, Reverse, EUGoods}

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
	// Printed is what the page of an e-invoice says where its data says something else: an account or a sum.
	Printed string       `json:"printed,omitempty"`
	Gross   amount.Cents `json:"gross"`
	Splits  []Split      `json:"splits"`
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
	// Customer is our number there, Refers the invoice a credit note is about.
	Customer string `json:"customer,omitempty"`
	Refers   string `json:"refers,omitempty"`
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
	net := gross.Net(t.Rate())
	return Split{Tax: t, Net: net, Vat: gross - net}
}

// Known is what is already known when a paper comes in.
type Known struct {
	// Today is the day it is looked at.
	Today sales.Day
	// Name and VatID are our own.
	Name, VatID string
	// IBANs we paid this supplier at before, the latest first.
	IBANs []string
	// Twin is another expense that looks like the same paper.
	Twin string
	// Usual is what this supplier usually costs, zero when there is no usual.
	Usual amount.Cents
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
	ForeignTax    = "foreign-tax"    // foreign tax, not to be claimed here
	OtherCurrency = "other-currency" // not in euros
	OtherPage     = "other-page"     // the data in the file says something else than its page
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
	if d.Own(k) { // nothing else about it matters
		add(Ours, true, "", "")
		return out
	}
	if k.Twin != "" {
		add(Twin, true, k.Twin, "")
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
	if d.Printed != "" && !d.Paid && !d.Debit {
		add(OtherPage, true, d.Printed, "")
	}
	if sum := d.Net() + d.Vat(); (sum - d.Gross).Abs() > 2 {
		add(SumOff, true, sum.Decimal(), d.Gross.Decimal())
	}
	for _, s := range d.Splits {
		want := s.Net.Percent(s.Tax.Rate())
		if (want - s.Vat).Abs() > max(2, amount.Cents(2*len(d.Items))) {
			add(TaxOff, false, s.Vat.Decimal(), want.Decimal())
			break
		}
	}
	small := d.Gross <= SmallInvoice
	if d.Supplier.Name == "" {
		add(NoSupplier, false, "", "")
	}
	if d.Date.IsZero() {
		add(NoDate, false, "", "")
	} else if k.Today.Until(d.Date) > 0 && !k.Today.IsZero() {
		add(Future, false, d.Date.String(), "")
	}
	if d.Vat() > 0 && !small {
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
	if d.ForeignTax > 0 {
		add(ForeignTax, false, d.ForeignTax.Decimal(), "")
	}
	if d.Currency != "" && d.Currency != "EUR" {
		add(OtherCurrency, true, d.Currency, "")
	}
	if k.Usual > 0 && d.Gross > 2*k.Usual && d.Gross-k.Usual > 10000 {
		add(Unusual, false, d.Gross.Decimal(), k.Usual.Decimal())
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

// Same says whether two names mean the same company or person: "Baeckerei Mueller" on a bank
// statement is the "Bäckerei Müller GmbH" of an invoice.
func Same(a, b string) bool {
	x, y := words(a), words(b)
	if len(x) == 0 || len(y) == 0 {
		return false
	}
	if len(x) > len(y) {
		x, y = y, x
	}
	joined := strings.Join(y, "")
	hit := 0
	for _, w := range x {
		for _, v := range y {
			if w == v || len(w) > 4 && strings.HasPrefix(v, w) || len(v) > 4 && strings.HasPrefix(w, v) {
				hit++
				break
			}
		}
	}
	if len(x) > 0 && strings.Join(x, "") == joined {
		return true
	}
	long := false
	for _, w := range x {
		long = long || len(w) > 3
	}
	return long && hit*3 >= len(x)*2
}
