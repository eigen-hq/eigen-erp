// Package einvoice turns a document into the data other companies' software reads (EN 16931, as
// ZUGFeRD and XRechnung), and reads what comes in the same way. The norm itself is the work of
// github.com/speedata/einvoice; here is only what our documents mean in it.
package einvoice

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/shopspring/decimal"
	lib "github.com/speedata/einvoice"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
)

// Kind is the type of a file that may go along with an e-invoice, by its name; empty: it may not.
func Kind(name string) string {
	return map[string]string{
		".pdf": "application/pdf", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".csv": "text/csv",
		".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", ".ods": "application/vnd.oasis.opendocument.spreadsheet",
	}[strings.ToLower(path.Ext(name))]
}

// Profile is how the data is written.
type Profile string

const (
	// ZUGFeRD goes inside the PDF: people read the page, software the data.
	ZUGFeRD Profile = "zugferd"
	// XRechnung is the data alone, as German authorities want it.
	XRechnung Profile = "xrechnung"
)

func cents(c amount.Cents) decimal.Decimal { return decimal.New(int64(c), -2) }
func rate(r amount.Rate) decimal.Decimal   { return decimal.New(int64(r), -2) }

// Problems is what the norm does not accept, each with the rule it breaks.
type Problems []string

func (p Problems) Error() string { return strings.Join(p, "; ") }

// Write makes the XML. It refuses what a recipient's software would refuse. What goes along is named in
// it; with an XRechnung, which comes alone, the files themselves are inside.
func Write(d sales.Doc, p Profile, along ...File) ([]byte, error) {
	inv := build(d, p)
	for _, e := range d.With {
		doc := lib.Document{IssuerAssignedID: e.Name, TypeCode: "916", Name: strings.TrimSuffix(e.Name, path.Ext(e.Name))}
		if i := slices.IndexFunc(along, func(f File) bool { return f.Name == e.Name }); i >= 0 && p == XRechnung {
			doc.AttachmentFilename, doc.AttachmentMimeCode, doc.AttachmentBinaryObject = e.Name, Kind(e.Name), along[i].Data
		}
		inv.AdditionalReferencedDocument = append(inv.AdditionalReferencedDocument, doc)
	}
	if err := inv.Validate(); err != nil {
		var v *lib.ValidationError
		if !errors.As(err, &v) {
			return nil, err
		}
		var out Problems
		for _, s := range v.Violations() {
			out = append(out, fmt.Sprintf("%s: %s", s.Rule.Code, s.Text))
		}
		return nil, out
	}
	var b bytes.Buffer
	if err := inv.Write(&b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func build(d sales.Doc, p Profile) *lib.Invoice {
	t := d.Totals()
	inv := &lib.Invoice{
		SchemaType:          lib.CII,
		InvoiceNumber:       d.Number,
		InvoiceTypeCode:     lib.DocumentCommercialInvoice,
		InvoiceDate:         d.Date.Time,
		InvoiceCurrencyCode: "EUR",
		TaxCurrencyCode:     "",
		TaxTotalCurrency:    "EUR",
		BuyerReference:      d.Buyer.Reference,

		BuyerOrderReferencedDocument: d.Order,
		PaymentReference:             d.Number,
	}
	inv.GuidelineSpecifiedDocumentContextParameter = lib.SpecEN16931
	if p == XRechnung {
		inv.GuidelineSpecifiedDocumentContextParameter = lib.SpecXRechnung30
		inv.BPSpecifiedDocumentContextParameter = lib.BPPEPPOLBilling01
	}
	if d.Kind == sales.Cancellation {
		inv.InvoiceTypeCode = lib.DocumentCorrectedInvoice
	} else if d.Step == sales.Part {
		inv.InvoiceTypeCode = partialInvoice
	}
	if d.Refers != "" {
		inv.InvoiceReferencedDocument = append(inv.InvoiceReferencedDocument, lib.ReferencedDocument{ID: d.Refers, Date: d.RefersDate.Time})
	}
	if !d.From.IsZero() {
		if d.To.IsZero() || d.To == d.From {
			inv.OccurrenceDateTime = d.From.Time
		} else {
			inv.BillingSpecifiedPeriodStart, inv.BillingSpecifiedPeriodEnd = d.From.Time, d.To.Time
		}
	}
	outside := false // category O allows no VAT ID on either side
	for _, g := range t.Groups {
		outside = outside || g.Vat == vat.Abroad
	}
	inv.Seller = party(d.Seller.Party, outside)
	inv.Seller.FCTaxRegistration = d.Seller.TaxNumber
	if d.Seller.Register != "" {
		inv.Seller.SpecifiedLegalOrganization = &lib.SpecifiedLegalOrganization{ID: d.Seller.Register}
	}
	if inv.Seller.SpecifiedLegalOrganization == nil && inv.Seller.VATaxRegistration == "" {
		// The norm wants one number to know a company by (BR-CO-26) and takes no tax number for it where the
		// tax number belongs. Whoever has only that, or may not show the VAT ID here, is known by it.
		inv.Seller.ID = []string{cmp.Or(d.Seller.TaxNumber, d.Seller.VatID)}
	}
	inv.Seller.Description = strings.Join(filled(d.Seller.Register, d.Seller.Directors), "\n")
	contact := d.Seller.Contact
	if contact == "" {
		contact = d.Seller.Name
	}
	inv.Seller.DefinedTradeContact = []lib.DefinedTradeContact{{PersonName: contact, EMail: d.Seller.Email, PhoneNumber: d.Seller.Phone}}
	inv.Buyer = party(d.Buyer, outside)
	if d.Buyer.Contact != "" {
		inv.Buyer.DefinedTradeContact = []lib.DefinedTradeContact{{PersonName: d.Buyer.Contact, EMail: d.Buyer.Email, PhoneNumber: d.Buyer.Phone}}
	}
	if d.Buyer.Number != "" {
		inv.Buyer.ID = []string{d.Buyer.Number}
	}
	if p == XRechnung && inv.BuyerReference == "" {
		inv.BuyerReference = d.Buyer.Number
	}
	for _, s := range filled(d.Title, d.Intro, d.Outro) {
		inv.Notes = append(inv.Notes, lib.Note{Text: s})
	}
	// What was paid on the parts goes off in one sum, and a note says it for each with its tax: the
	// ministry of finance accepts that (letter of 15 October 2026).
	for _, e := range d.Before {
		if d.Kind != sales.Cancellation {
			inv.InvoiceReferencedDocument = append(inv.InvoiceReferencedDocument, lib.ReferencedDocument{ID: e.Number, Date: e.Date.Time})
		}
		inv.Notes = append(inv.Notes, lib.Note{Text: paidBefore(d.Lang, e)})
	}
	for i, l := range d.Lines {
		tr, _ := vat.Of(l.Vat)
		line := lib.InvoiceLine{
			LineID: fmt.Sprint(i + 1), ItemName: l.Title, Description: l.Text,
			BilledQuantity: decimal.New(int64(l.Qty), -3), BilledQuantityUnit: sales.UnitOf(l.Unit).Code,
			NetPrice: cents(l.Price), TaxTypeCode: "VAT", TaxCategoryCode: tr.Category, TaxRateApplicablePercent: rate(tr.Rate), Total: cents(l.Net()),
		}
		if l.Discount != 0 {
			whole := l.Price.Times(l.Qty)
			line.InvoiceLineAllowances = []lib.AllowanceCharge{{CalculationPercent: rate(l.Discount), BasisAmount: cents(whole),
				ActualAmount: cents(whole - l.Net()), ReasonCode: "95", Reason: map[bool]string{true: "Discount", false: "Rabatt"}[d.Lang == "en"]}}
		}
		inv.InvoiceLines = append(inv.InvoiceLines, line)
		if l.Vat == vat.EUGoods {
			inv.ShipTo = &lib.Party{Name: d.Buyer.Name, PostalAddress: address(d.Buyer)}
			if inv.OccurrenceDateTime.IsZero() && inv.BillingSpecifiedPeriodStart.IsZero() {
				inv.OccurrenceDateTime = d.Date.Time
			}
		}
	}
	for _, g := range t.Groups {
		tr, _ := vat.Of(g.Vat)
		tax := lib.TradeTax{CalculatedAmount: cents(g.Tax), BasisAmount: cents(g.Net), TypeCode: "VAT", CategoryCode: tr.Category, Percent: rate(tr.Rate)}
		if tr.Category != "S" && tr.Category != "Z" {
			tax.ExemptionReason, tax.ExemptionReasonCode = vat.Text(tr.Note, d.Lang), tr.Code
		}
		inv.TradeTaxes = append(inv.TradeTaxes, tax)
	}
	inv.LineTotal, inv.TaxBasisTotal, inv.TaxTotal = cents(t.Net), cents(t.Net), cents(t.Tax)
	inv.GrandTotal, inv.TotalPrepaid, inv.DuePayableAmount = cents(t.Gross), cents(t.Before+d.Paid), cents(t.Due)
	if d.Seller.IBAN != "" {
		inv.PaymentMeans = []lib.PaymentMeans{{TypeCode: 58, PayeePartyCreditorFinancialAccountIBAN: strings.ReplaceAll(d.Seller.IBAN, " ", ""),
			PayeePartyCreditorFinancialAccountName: d.Seller.Name, PayeeSpecifiedCreditorFinancialInstitutionBIC: d.Seller.BIC}}
	}
	terms := lib.SpecifiedTradePaymentTerms{DueDate: d.Due.Time}
	if !d.Early.IsZero() {
		// How XRechnung writes a discount for paying early, readable by software.
		terms.Description = fmt.Sprintf("#SKONTO#TAGE=%d#PROZENT=%s#\n", d.Early.Days, rate(d.Early.Rate).StringFixed(2))
	}
	if !d.Due.IsZero() || terms.Description != "" {
		inv.SpecifiedTradePaymentTerms = []lib.SpecifiedTradePaymentTerms{terms}
	}
	return inv
}

// partialInvoice is a part of a job billed ahead (UNTDID 1001, allowed by EN 16931 and XRechnung).
const partialInvoice = 326

// paidBefore says what was paid on a part invoice, and the tax in it by its rate.
func paidBefore(lang string, e sales.Earlier) string {
	say := func(de, en string) string {
		if lang == "en" {
			return en
		}
		return de
	}
	if e.Gross() == 0 {
		return fmt.Sprintf(say("Abschlagsrechnung %s vom %s: nicht bezahlt, in dieser Rechnung enthalten", "Progress invoice %s of %s: not paid, included in this invoice"), e.Number, e.Date.Text(lang))
	}
	out := fmt.Sprintf(say("Abschlagsrechnung %s vom %s: bezahlt %s", "Progress invoice %s of %s: paid %s"), e.Number, e.Date.Text(lang), e.Gross().Text(lang, "EUR"))
	for _, g := range e.Groups {
		if tr, _ := vat.Of(g.Vat); g.Tax != 0 {
			out += fmt.Sprintf(say(", netto %s, Umsatzsteuer %s %% %s", ", net %s, VAT %s %% %s"), g.Net.Text(lang, "EUR"), amount.Group(tr.Rate.Decimal(), lang), g.Tax.Text(lang, "EUR"))
		}
	}
	return out
}

func party(p sales.Party, outside bool) lib.Party {
	out := lib.Party{Name: p.Name, PostalAddress: address(p), VATaxRegistration: p.VatID}
	if outside {
		out.VATaxRegistration = ""
	}
	if p.Email != "" {
		out.URIUniversalCommunication, out.URIUniversalCommunicationScheme = p.Email, "EM"
	}
	return out
}

func address(p sales.Party) *lib.PostalAddress {
	c := strings.ToUpper(p.Country)
	if c == "" {
		c = "DE"
	}
	return &lib.PostalAddress{CountryID: c, PostcodeCode: p.Zip, Line1: p.Street, Line2: p.Extra, City: p.City}
}

func filled(s ...string) []string {
	var out []string
	for _, v := range s {
		if strings.TrimSpace(v) != "" {
			out = append(out, v)
		}
	}
	return out
}
