package sales

import (
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/vat"
)

// Small invoices need less on them (§ 33 UStDV): up to 250 euros with tax.
const smallInvoice = 25000

// Gap is one thing that is missing or wrong before a document may go out, by a name the page and
// the agent put into words, with where it is fixed.
type Gap struct {
	Name string `json:"name"`
	// Where is "company", "customer" or "document".
	Where string `json:"where"`
	// Line counts from 1, 0 for the whole document.
	Line int `json:"line,omitempty"`
}

// Authority checks what an XRechnung needs on top: whom to ask, where to answer electronically, and
// both places with their postal code.
func (d Doc) Authority() []Gap {
	var g []Gap
	for _, x := range []struct{ is, name, where string }{{d.Seller.Phone, "seller-phone", "company"}, {d.Seller.Email, "seller-email", "company"}, {d.Buyer.Email, "buyer-email", "customer"},
		{d.Seller.Zip, "seller-address", "company"}, {d.Buyer.Zip, "buyer-address", "customer"}, {d.Buyer.City, "buyer-address", "customer"}} {
		if x.is == "" && !slices.ContainsFunc(g, func(o Gap) bool { return o.Name == x.name }) {
			g = append(g, Gap{Name: x.name, Where: x.where})
		}
	}
	return g
}

// Gaps checks what § 14 UStG wants on an invoice. An invoice with gaps never gets a number.
func (d Doc) Gaps() []Gap {
	var g []Gap
	add := func(name, where string, line int) { g = append(g, Gap{name, where, line}) }
	once := func(name, where string) {
		if !slices.ContainsFunc(g, func(o Gap) bool { return o.Name == name }) {
			add(name, where, 0)
		}
	}
	t := d.Totals()
	invoice := d.Kind != Quote
	if d.Seller.Name == "" || d.Seller.Street == "" || d.Seller.City == "" {
		add("seller-address", "company", 0)
	}
	if invoice && d.Seller.VatID == "" && d.Seller.TaxNumber == "" {
		add("seller-tax", "company", 0)
	}
	if invoice && t.Due > 0 && d.Seller.IBAN == "" {
		add("seller-iban", "company", 0)
	}
	if d.Buyer.Name == "" {
		add("buyer-name", "customer", 0)
	} else if invoice && t.Gross.Abs() > smallInvoice && (d.Buyer.Street == "" || d.Buyer.City == "") {
		add("buyer-address", "customer", 0)
	}
	if invoice && d.From.IsZero() && d.Step != Part { // a part asks for money before the work is done
		add("when-done", "document", 0)
	}
	if len(d.Lines) == 0 {
		add("no-lines", "document", 0)
	}
	small := 0
	for i, l := range d.Lines {
		if strings.TrimSpace(l.Title) == "" {
			add("line-title", "document", i+1)
		}
		if l.Qty == 0 {
			add("line-qty", "document", i+1)
		}
		tr, ok := vat.Of(l.Vat)
		if !ok {
			add("line-vat", "document", i+1)
			continue
		}
		if tr.Key == vat.SmallTrade {
			small++
		}
		// § 14a UStG wants both VAT IDs on what goes to a business in the EU, the norm (BR-G-02, BR-AE-02) ours
		// on an export and theirs where the customer pays the tax.
		eu := tr.Key == vat.EUService || tr.Key == vat.EUGoods
		if invoice && d.Seller.VatID == "" && (eu || tr.Key == vat.Export) {
			once("seller-vat-id", "company")
		}
		if invoice && d.Buyer.VatID == "" && eu {
			once("buyer-vat-id", "customer")
		}
		if invoice && d.Buyer.VatID == "" && tr.Key == vat.Reverse {
			once("buyer-vat-id-reverse", "customer")
		}
		if d.Kind == Invoice && l.Optional {
			add("line-optional", "document", i+1)
		}
	}
	if small > 0 && small < len(d.Lines) {
		add("small-mixed", "document", 0)
	}
	switch {
	case d.Kind != Invoice || len(d.Lines) == 0:
	case t.Gross < 0:
		add("negative", "document", 0)
	case t.Gross < t.Before:
		add("less-than-paid", "document", 0)
	}
	return g
}
