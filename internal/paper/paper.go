// Package paper is what the other side gets to see: the letter, laid out after DIN 5008 form B so
// that the address sits in the window of an envelope, as a PDF that still opens in ten years
// (PDF/A-3) and carries the e-invoice inside.
package paper

import (
	"bytes"
	"cmp"
	_ "embed"
	"fmt"
	"html/template"
	"path"
	"strings"
	"time"

	"github.com/boxesandglue/boxesandglue/backend/document"
	"github.com/boxesandglue/boxesandglue/frontend"
	"github.com/boxesandglue/htmlbag"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/einvoice"
	"github.com/eigen-hq/eigen-erp/internal/pay"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
)

var (
	//go:embed font/Figtree.ttf
	figtree []byte
	//go:embed letter.html
	letterHTML string
	//go:embed letter.css
	letterCSS string

	letter = template.Must(template.New("letter").Parse(letterHTML))
)

// Look is what a company gives its letters.
type Look struct {
	// Color of the headline and the lines, as #rrggbb; a calm black when empty.
	Color string `json:"color,omitempty"`
	// Logo is the path of a PNG or SVG file.
	Logo string `json:"-"`
}

// PDF writes a document. xml is the e-invoice to carry inside, nil for a quote or a plain invoice.
func PDF(d sales.Doc, look Look, xml []byte) ([]byte, error) {
	var html bytes.Buffer
	v := view(d, look)
	if err := letter.Execute(&html, v); err != nil {
		return nil, err
	}
	return render(html.String(), look, v.Name, d.Seller.Name, d.Lang, d.Date.Time, xml)
}

func render(html string, look Look, title, author, lang string, when time.Time, xml []byte) ([]byte, error) {
	var out bytes.Buffer
	fe, err := frontend.NewForWriter(&out)
	if err != nil {
		return nil, err
	}
	fe.Doc.Format = document.Format{PDFA: &document.PDFAConf{Part: 3, Level: document.PDFALevelB}, PDFUA: &document.PDFUAConf{Part: 1, Rev: "2014"}}
	fe.Doc.LoadSRGBColorprofile()
	// The same document gives the same file, byte for byte: what was sent can be made again.
	fe.Doc.CreationDate = when
	fe.Doc.PDFWriter.InfoDict["CreationDate"] = when.Format("(D:20060102150405+00'00')")
	fe.Doc.SuppressInfo = true
	if xml != nil {
		carry(fe.Doc, xml)
	}
	font := fe.NewFontFamily("paper")
	font.AddMemberRange(&frontend.FontSource{Data: figtree, Name: "Figtree"}, 300, 900, frontend.FontStyleNormal)
	b, err := htmlbag.New(fe, htmlbag.NewCSSParserWithDefaults())
	if err != nil {
		return nil, err
	}
	color := look.Color
	if color == "" {
		color = "#17181c"
	}
	if err := b.AddCSS(strings.NewReplacer("$accent", color, "$name", strings.NewReplacer(`"`, "", `\`, "", "\n", " ").Replace(title), "$page", wordsFor(lang).Page).Replace(letterCSS)); err != nil {
		return nil, err
	}
	text, err := b.HTMLToText(html)
	if err != nil {
		return nil, err
	}
	fe.Doc.Title, fe.Doc.Author, fe.Doc.DefaultLanguageTag = title, author, lang
	if err := b.OutputPagesFromText(text); err != nil {
		return nil, err
	}
	if err := fe.Doc.Finish(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// carry puts the e-invoice into the PDF the way Factur-X 1.0 and ZUGFeRD 2 want it.
func carry(doc *document.PDFDocument, xml []byte) {
	doc.AttachFile(document.Attachment{Name: "factur-x.xml", Description: "Factur-X/ZUGFeRD", MimeType: "text/xml", Data: xml, AFRelationship: "Alternative"})
	text := func(name, what string) document.XMPExtensionProperty {
		return document.XMPExtensionProperty{Name: name, ValueType: "Text", Category: "external", Description: what}
	}
	doc.AddXMPExtension(document.XMPExtension{
		Schema: "Factur-X PDFA Extension Schema", NamespaceURI: "urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#", Prefix: "fx",
		Properties: []document.XMPExtensionProperty{
			text("DocumentFileName", "The name of the embedded XML document"), text("DocumentType", "The type of the hybrid document"),
			text("Version", "The version of the standard of the embedded XML document"), text("ConformanceLevel", "The conformance level of the embedded XML document"),
		},
		Values: map[string]string{"ConformanceLevel": "EN 16931", "DocumentFileName": "factur-x.xml", "DocumentType": "INVOICE", "Version": "1.0"},
	})
}

// Field is a label with what it says.
type Field struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Position is one line as it stands on the paper.
type Position struct {
	No       string `json:"no"`
	Title    string `json:"title"`
	Text     string `json:"text,omitempty"`
	Qty      string `json:"qty,omitempty"`
	Unit     string `json:"unit,omitempty"`
	Price    string `json:"price,omitempty"`
	Discount string `json:"discount,omitempty"`
	Vat      string `json:"vat"`
	Net      string `json:"net"`
	Optional bool   `json:"optional,omitempty"`
}

// OwedLine is an unpaid invoice as it stands on a reminder.
type OwedLine struct {
	Number string `json:"number"`
	Date   string `json:"date"`
	Due    string `json:"due"`
	Rest   string `json:"rest"`
}

// Page is a letter as it reads, before it is drawn: the PDF and the app's page
// show the same words, because both take them from here.
type Page struct {
	Name     string       `json:"name" jsonschema:"what it is, such as Rechnung 2026-0042"`
	Sender   string       `json:"sender"`
	Seller   sales.Seller `json:"-"`
	Brand    string       `json:"brand" jsonschema:"the company's name at the top"`
	Color    string       `json:"color,omitempty"`
	To       []string     `json:"to"`
	Facts    []Field      `json:"facts"`
	Title    string       `json:"title,omitempty"`
	Salute   string       `json:"salute"`
	Intro    string       `json:"intro,omitempty"`
	Heads    []string     `json:"heads" jsonschema:"the heads of the columns"`
	Lines    []Position   `json:"lines,omitempty"`
	Owed     []OwedLine   `json:"owed,omitempty"`
	ManyVats bool         `json:"manyVats,omitempty"`
	Sums     []Field      `json:"sums"`
	Total    Field        `json:"total"`
	TaxLeft  *Field       `json:"taxLeft,omitempty" jsonschema:"the tax in what is left to pay, on a final invoice"`
	Notes    []string     `json:"notes,omitempty"`
	Pay      []string     `json:"pay,omitempty"`
	Code     string       `json:"code,omitempty" jsonschema:"what the QR code for a banking app says"`
	CodeHint string       `json:"codeHint,omitempty"`
	Outro    string       `json:"outro,omitempty"`
	Close    string       `json:"close"`
	Signed   string       `json:"signed"`
	With     string       `json:"with,omitempty" jsonschema:"what goes along"`
	Foot     [][]string   `json:"foot"`
	Logo     string       `json:"-"`
	LogoFile int64        `json:"logo,omitempty" jsonschema:"the logo's file, shown in place of the name"`
	W        words        `json:"-"`
}

// Read is a document as it reads on paper.
func Read(d sales.Doc, look Look) Page { return view(d, look) }

func view(d sales.Doc, look Look) Page {
	w := wordsFor(d.Lang)
	money := func(c amount.Cents) string { return c.Text(d.Lang, "EUR") }
	t := d.Totals()
	s := d.Seller
	v := Page{
		Name:   strings.TrimSpace(w.name(d.Kind, d.Step) + " " + d.Number),
		Sender: strings.Join(filled(s.Name, s.Street, strings.TrimSpace(s.Zip+" "+s.City)), " · "),
		Seller: s, Brand: s.Name, Color: look.Color, Title: d.Title, Intro: d.Intro, Outro: d.Outro, Logo: look.Logo, W: w,
		Heads: []string{w.No, w.What, w.Amount, w.Price, w.VatHead, w.Sum},
	}
	country := ""
	if c := strings.ToUpper(d.Buyer.Country); c != "" && c != "DE" {
		country = countryName(c)
	}
	v.To = filled(d.Buyer.Name, d.Buyer.Extra, d.Buyer.Contact, d.Buyer.Street, strings.TrimSpace(d.Buyer.Zip+" "+d.Buyer.City), country)

	v.Facts = append(v.Facts, Field{w.Date, d.Date.Text(d.Lang)})
	switch {
	case d.From.IsZero():
	case d.To.IsZero() || d.To == d.From:
		v.Facts = append(v.Facts, Field{w.DoneOn, d.From.Text(d.Lang)})
	default:
		v.Facts = append(v.Facts, Field{w.Done, d.From.TextTo(d.To, d.Lang)})
	}
	for _, f := range []Field{{w.Customer, d.Buyer.Number}, {w.Reference, d.Buyer.Reference}, {w.Order, d.Order}, {w.TheirVat, d.Buyer.VatID}} {
		if f.Value != "" {
			v.Facts = append(v.Facts, f)
		}
	}
	if d.Kind == sales.Quote && !d.Due.IsZero() {
		v.Facts = append(v.Facts, Field{w.GoodUntil, d.Due.Text(d.Lang)})
	}

	v.Salute = w.salute(d)
	if d.Kind == sales.Cancellation {
		v.Intro = fmt.Sprintf(w.TakesBack, d.Refers, d.RefersDate.Text(d.Lang))
	}
	rates := map[vat.Key]bool{}
	for i, l := range d.Lines {
		u := sales.UnitOf(l.Unit)
		p := Position{No: fmt.Sprint(i + 1), Title: l.Title, Text: l.Text, Price: money(l.Price), Net: money(l.Net()), Optional: l.Optional}
		tr, _ := vat.Of(l.Vat)
		p.Vat = amount.Group(tr.Rate.Decimal(), d.Lang) + "\u00a0%"
		rates[l.Vat] = true
		if u.Key == "flat" && (l.Qty == amount.One || l.Qty == -amount.One) {
			if p.Unit = vat.Text(u.One, d.Lang); !l.Optional {
				p.Price = "" // it says the same as the sum
			}
		} else {
			p.Qty = amount.Group(l.Qty.Decimal(), d.Lang)
			p.Unit = vat.Text(u.Many, d.Lang)
			if l.Qty == amount.One || l.Qty == -amount.One {
				p.Unit = vat.Text(u.One, d.Lang)
			}
		}
		if l.Discount != 0 {
			p.Discount = fmt.Sprintf(w.Less, amount.Group(l.Discount.Decimal(), d.Lang)+"\u00a0%")
		}
		if l.Optional {
			p.Net = w.OnRequest
		}
		v.Lines = append(v.Lines, p)
	}
	v.ManyVats = len(rates) > 1
	if t.Tax != 0 || len(t.Groups) > 1 {
		v.Sums = append(v.Sums, Field{w.Net, money(t.Net)})
	}
	for _, g := range t.Groups {
		tr, _ := vat.Of(g.Vat)
		if tr.Rate > 0 {
			label := fmt.Sprintf(w.Tax, amount.Group(tr.Rate.Decimal(), d.Lang)+"\u00a0%")
			if len(t.Groups) > 1 {
				label += " " + fmt.Sprintf(w.On, money(g.Net))
			}
			v.Sums = append(v.Sums, Field{label, money(g.Tax)})
		}
		if n := vat.Text(tr.Note, d.Lang); n != "" {
			v.Notes = append(v.Notes, n)
		}
	}
	if d.Paid != 0 || t.Before != 0 {
		v.Sums = append(v.Sums, Field{w.Gross, money(t.Gross)})
	}
	// Each part with the tax in it, as § 14 (5) UStG wants it on the last invoice.
	var unpaid []string
	for _, e := range d.Before {
		if e.Gross() != 0 {
			v.Sums = append(v.Sums, Field{earlier(w, d.Lang, e), money(-e.Gross())})
		}
		if e.Open {
			unpaid = append(unpaid, e.Number)
		}
	}
	if d.Paid != 0 {
		v.Sums = append(v.Sums, Field{w.AlreadyPaid, money(-d.Paid)})
	}
	v.Total = Field{w.Total[d.Kind], money(t.Due)}
	if t.Before != 0 && t.Tax != 0 {
		v.TaxLeft = &Field{w.TaxLeft, money(t.Tax - t.BeforeTax)}
	}
	switch {
	case d.Kind == sales.Quote && d.Down > 0:
		v.Notes = append(v.Notes, fmt.Sprintf(w.Down, amount.Group(d.Down.Decimal(), d.Lang)+"\u00a0%", money(t.Gross.Percent(d.Down))))
	case d.Kind == sales.Invoice && d.Step == sales.Part:
		v.Notes = append(v.Notes, w.NotDone)
	case d.Kind == sales.Invoice && len(unpaid) > 0: // or they pay it twice
		v.Notes = append(v.Notes, fmt.Sprintf(w.InHere, strings.Join(unpaid, ", ")))
	}
	if d.Kind == sales.Invoice && d.Refers != "" {
		v.Notes = append(v.Notes, fmt.Sprintf(w.InsteadOf, d.Refers, d.RefersDate.Text(d.Lang)))
	}

	if d.Kind == sales.Invoice && t.Due > 0 {
		if !d.Due.IsZero() {
			v.Pay = append(v.Pay, fmt.Sprintf(w.PayBy, money(t.Due), d.Due.Text(d.Lang), cmp.Or(d.Number, w.ItsNumber)))
		}
		if !d.Early.IsZero() {
			off := t.Due.Percent(d.Early.Rate)
			v.Pay = append(v.Pay, fmt.Sprintf(w.PayEarly, d.Date.Plus(d.Early.Days).Text(d.Lang), amount.Group(d.Early.Rate.Decimal(), d.Lang)+"\u00a0%", money(t.Due-off)))
		}
		// A draft has no number yet, so there is nothing to pay by phone.
		if code, err := pay.GiroCode(s.Name, s.IBAN, s.BIC, t.Due, d.Number); err == nil && d.Number != "" {
			v.Code, v.CodeHint = code, w.Scan
		}
	}
	v.Close, v.Signed = w.Close, cmp.Or(s.Contact, s.Name)
	v.With = along(w, d)
	v.Foot = [][]string{
		filled(s.Name, s.Street, strings.TrimSpace(s.Zip+" "+s.City)),
		filled(s.Phone, s.Email, s.Website),
		filled(s.Register, s.Directors, label(w.VatID, s.VatID), label(w.TaxNo, s.TaxNumber)),
		filled(s.Bank, iban(s.IBAN), label("BIC", s.BIC)),
	}
	return v
}

// along names what goes along, without the ends of the files' names.
func along(w words, d sales.Doc) string {
	var l []string
	made := false
	for _, e := range d.With {
		l, made = append(l, strings.TrimSuffix(e.Name, path.Ext(e.Name))), made || e.Made
	}
	if d.Sheet != "" && !made {
		l = append(l, w.HoursList)
	}
	switch len(l) {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf(w.With, l[0])
	}
	return fmt.Sprintf(w.WithMany, strings.Join(l, ", "))
}

// earlier is the line about a part invoice, with the tax in what was paid on it.
func earlier(w words, lang string, e sales.Earlier) string {
	s := fmt.Sprintf(w.Earlier, e.Number, e.Date.Text(lang))
	if tax := e.Tax(); tax != 0 {
		s += ", " + fmt.Sprintf(w.TaxIn, tax.Text(lang, "EUR"))
	}
	return s
}

func label(l, v string) string {
	if v == "" {
		return ""
	}
	return l + " " + v
}

func iban(s string) string {
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return ""
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && i%4 == 0 {
			b.WriteString("\u00a0")
		}
		b.WriteRune(r)
	}
	return b.String()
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

// Invoice writes the PDF of an invoice with its data inside.
func Invoice(d sales.Doc, look Look) (pdf, xml []byte, err error) {
	if xml, err = einvoice.Write(d, einvoice.ZUGFeRD); err != nil {
		return nil, nil, err
	}
	pdf, err = PDF(d, look, xml)
	return pdf, xml, err
}
