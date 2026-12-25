package einvoice

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
	"time"

	lib "github.com/speedata/einvoice"

	"github.com/shopspring/decimal"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// ErrNone says that a file is no e-invoice.
var ErrNone = errors.New("not an e-invoice")

// Is says whether a file looks like an e-invoice in XML.
func Is(b []byte) bool {
	head := b[:min(len(b), 64<<10)] // some start with a long comment
	return bytes.Contains(head, []byte("CrossIndustryInvoice")) || bytes.Contains(head, []byte("oasis:names:specification:ubl:schema:xsd"))
}

// File is something a supplier put into the invoice, such as a timesheet.
type File struct {
	Name, Type string
	Data       []byte
}

// Read reads an e-invoice of either syntax (CII, which ZUGFeRD and Factur-X use, or UBL). Nothing
// is guessed: every number stands in the file.
func Read(b []byte) (expense.Doc, []File, error) {
	if !Is(b) || crowded(b) {
		return expense.Doc{}, nil, ErrNone
	}
	inv, err := lib.ParseReader(bytes.NewReader(b))
	if err != nil {
		return expense.Doc{}, nil, errors.Join(ErrNone, err)
	}
	d := expense.Doc{
		Supplier: partyOf(inv.Seller), TaxNumber: inv.Seller.FCTaxRegistration, Buyer: inv.Buyer.Name,
		Number: inv.InvoiceNumber, Date: day(inv.InvoiceDate), Currency: inv.InvoiceCurrencyCode,
		From: day(inv.BillingSpecifiedPeriodStart), To: day(inv.BillingSpecifiedPeriodEnd),
	}
	if len(inv.Buyer.ID) > 0 {
		d.Customer = inv.Buyer.ID[0]
	}
	if d.From.IsZero() {
		d.From = day(inv.OccurrenceDateTime)
	}
	gross := centsOf(inv.GrandTotal)
	sign := amount.Cents(1)
	if inv.InvoiceTypeCode == 381 || gross < 0 {
		d.Credit = true
		if gross < 0 {
			sign = -1
		}
	}
	d.Gross = sign * gross
	for _, t := range inv.TradeTaxes {
		p := expense.Split{Tax: taxOf(t), Net: sign * centsOf(t.BasisAmount), Vat: sign * centsOf(t.CalculatedAmount)}
		if p.Tax == expense.None { // tax of another country is a cost here
			d.ForeignTax += p.Vat
			p.Net, p.Vat = p.Net+p.Vat, 0
		}
		d.Splits = append(d.Splits, p)
	}
	if len(d.Splits) == 0 {
		net := sign * centsOf(inv.TaxBasisTotal)
		one := expense.Split{Tax: expense.None, Net: d.Gross}
		for _, t := range []expense.Tax{expense.Full, expense.Reduced} { // the smallest profile names no rate
			if tax := d.Gross - net; tax > 0 && (net.Percent(t.Rate())-tax).Abs() <= 2 {
				one = expense.Split{Tax: t, Net: net, Vat: tax}
			}
		}
		d.Splits = []expense.Split{one}
	}
	for _, l := range inv.InvoiceLines {
		if l.LineStatusReasonCode == "GROUP" {
			continue
		}
		d.Items = append(d.Items, expense.Item{Title: l.ItemName, Qty: amount.Qty(l.BilledQuantity.Shift(3).Round(0).IntPart()), Net: sign * centsOf(l.Total)})
	}
	for _, t := range inv.SpecifiedTradePaymentTerms {
		if d.Due.IsZero() {
			d.Due = day(t.DueDate)
		}
		if e := early(t.Description); !e.IsZero() {
			d.Early = e
		}
		if t.DirectDebitMandateID != "" {
			d.Debit = true
		}
	}
	for _, m := range inv.PaymentMeans {
		if d.IBAN == "" && m.PayeePartyCreditorFinancialAccountIBAN != "" {
			d.IBAN = strings.ReplaceAll(m.PayeePartyCreditorFinancialAccountIBAN, " ", "")
			d.BIC = m.PayeeSpecifiedCreditorFinancialInstitutionBIC
		}
		switch m.TypeCode {
		case 59, 49:
			d.Debit = true
		case 10:
			d.Paid, d.Cash = true, true
		case 48, 54, 55:
			d.Paid = true
		}
	}
	if inv.GrandTotal.IsPositive() && inv.DuePayableAmount.IsZero() && inv.TotalPrepaid.Equal(inv.GrandTotal) {
		d.Paid = true
	}
	d = d.ByLines()
	if !d.Credit && !d.Paid {
		d = d.Less(centsOf(inv.TotalPrepaid))
	}
	if len(inv.InvoiceReferencedDocument) > 0 {
		d.Refers = inv.InvoiceReferencedDocument[0].ID
	}
	d.Text = about(d.Items)
	var files []File
	for _, f := range inv.AdditionalReferencedDocument {
		if len(f.AttachmentBinaryObject) > 0 {
			files = append(files, File{f.AttachmentFilename, f.AttachmentMimeCode, f.AttachmentBinaryObject})
		}
	}
	return d, files, nil
}

// crowded says whether a file would take far more memory than it is long: the parser gives every element a
// copy of all namespaces above it.
func crowded(b []byte) bool {
	names := map[string]bool{}
	for _, m := range space.FindAll(b, -1) {
		if names[string(m)] = true; len(names) > 64 {
			return true
		}
	}
	return bytes.Count(b, []byte("<"))*len(names) > 3_000_000
}

var space = regexp.MustCompile(`xmlns[:\w.\-]*`)

// about is what an invoice is for: its biggest lines.
func about(items []expense.Item) string {
	best := make([]expense.Item, 0, 2)
	for _, i := range items {
		if i.Title == "" {
			continue
		}
		switch {
		case len(best) == 0 || i.Net > best[0].Net:
			best = append([]expense.Item{i}, best...)
		case len(best) == 1 || i.Net > best[1].Net:
			best = append(best[:1:1], i)
		}
		if len(best) > 2 {
			best = best[:2]
		}
	}
	var out []string
	for _, i := range best {
		out = append(out, i.Title)
	}
	if all := strings.Join(out, ""); strings.Contains(all, ",") {
		return strings.Join(out, "; ")
	}
	return strings.Join(out, ", ")
}

func centsOf(d decimal.Decimal) amount.Cents { return amount.Cents(d.Shift(2).Round(0).IntPart()) }

func day(t time.Time) sales.Day {
	if t.IsZero() {
		return sales.Day{}
	}
	return sales.DayOf(t)
}

func taxOf(t lib.TradeTax) expense.Tax {
	switch t.CategoryCode {
	case "AE":
		return expense.Reverse
	case "K":
		return expense.EUGoods
	case "S":
		switch centsOf(t.Percent) {
		case 1900:
			return expense.Full
		case 700:
			return expense.Reduced
		}
	}
	return expense.None
}

func partyOf(p lib.Party) sales.Party {
	out := sales.Party{Name: strings.Join(strings.Fields(p.Name), " "), VatID: p.VATaxRegistration, Email: p.URIUniversalCommunication}
	if !strings.Contains(out.Email, "@") {
		out.Email = ""
	}
	if a := p.PostalAddress; a != nil {
		out.Street, out.Extra, out.Zip, out.City, out.Country = a.Line1, a.Line2, a.PostcodeCode, a.City, a.CountryID
	}
	if len(p.DefinedTradeContact) > 0 {
		c := p.DefinedTradeContact[0]
		out.Contact, out.Phone = c.PersonName, c.PhoneNumber
		if strings.EqualFold(strings.TrimSpace(out.Contact), out.Name) {
			out.Contact = ""
		}
		if c.EMail != "" {
			out.Email = c.EMail
		}
	}
	return out
}

// early reads the discount for paying soon in the way XRechnung writes it down:
// #SKONTO#TAGE=14#PROZENT=2.00#
func early(s string) sales.Early {
	var e sales.Early
	_, rest, ok := strings.Cut(strings.ToUpper(s), "#SKONTO#")
	if !ok {
		return e
	}
	rest, _, _ = strings.Cut(rest, "\n")
	for _, part := range strings.Split(rest, "#") {
		k, v, _ := strings.Cut(part, "=")
		switch k {
		case "TAGE":
			for _, r := range v {
				if r >= '0' && r <= '9' {
					e.Days = e.Days*10 + int(r-'0')
				}
			}
		case "PROZENT":
			if p, err := decimal.NewFromString(v); err == nil {
				e.Rate = amount.Rate(centsOf(p))
			}
		}
	}
	if e.Rate <= 0 || e.Rate >= 5000 || e.Days <= 0 || e.Days > 365 {
		return sales.Early{} // no discount anybody means
	}
	return e
}
