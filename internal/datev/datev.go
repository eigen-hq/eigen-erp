// Package datev writes what a tax advisor imports: the bookings of a month, the customers and
// suppliers in them, and the papers they belong to. Nearly every tax office in Germany works with
// DATEV, and most other bookkeeping programs read the same files.
package datev

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/accounts"
	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

//go:embed bookings.txt
var bookingHead string

//go:embed contacts.txt
var contactHead string

// Office is what the tax advisor's program wants to know about the company.
type Office struct {
	Chart accounts.Chart
	// Advisor and Client are the numbers the tax advisor gives out. Without them the file still
	// imports, the office picks the client by hand.
	Advisor, Client int
	// YearStart is the first day of the business year.
	YearStart sales.Day
	Name      string
	Made      time.Time
}

// Booking is one line: Sum goes from Contra to Account (debit), or the other way round with
// Credit.
type Booking struct {
	Sum     amount.Cents
	Credit  bool
	Account int
	Contra  int
	Key     string
	Day     sales.Day
	// Paper is the number of the invoice, which ties an invoice and its payment together.
	Paper string
	Due   sales.Day
	Text  string
	// File is the paper this booking belongs to, as GUID makes it.
	File string
	// VatID of a customer elsewhere in the EU, for the summary report.
	VatID string
}

// Contact is a customer or supplier with an account of their own.
type Contact struct {
	Account   int
	Party     sales.Party
	IBAN, BIC string
}

// GUID names a paper by its content, so the same paper keeps its name in every hand-over.
func GUID(sha string) string {
	h := sha256.Sum256([]byte("paper:" + sha))
	h[6], h[8] = h[6]&0x0f|0x50, h[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

func header(o Office, kind, version int, name, title string, from, to sales.Day) string {
	day := func(d sales.Day) string {
		if d.IsZero() {
			return ""
		}
		return d.Format("20060102")
	}
	number := func(n int) string {
		if n == 0 {
			return ""
		}
		return strconv.Itoa(n)
	}
	f := []string{`"EXTF"`, "700", strconv.Itoa(kind), quote(name, 30), strconv.Itoa(version), o.Made.UTC().Format("20060102150405") + "000", "", `"RE"`, `""`, `""`,
		number(o.Advisor), number(o.Client), day(o.YearStart), "4", day(from), day(to), quote(title, 30), `""`, "", "", "", `"EUR"`, "", `""`, "", "", quote(string(o.Chart), 4), "", "", `""`, `""`}
	if kind == 21 {
		f[18], f[19], f[20] = "1", "0", "0"
	}
	return strings.Join(f, ";")
}

var notPaper = regexp.MustCompile(`[^a-zA-Z0-9$&%*+\-/]`)

func quote(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return `"` + strings.ReplaceAll(string(r), `"`, `""`) + `"`
}

// PaperNumber is an invoice number with the signs DATEV takes.
func PaperNumber(s string) string {
	s = notPaper.ReplaceAllString(s, "")
	return s[:min(len(s), 36)]
}

// Bookings writes the bookings of a span of days (EXTF, category 21).
func Bookings(o Office, title string, from, to sales.Day, list []Booking) []byte {
	var b strings.Builder
	b.WriteString(header(o, 21, 13, "Buchungsstapel", title, from, to) + "\r\n" + bookingHead + "\r\n")
	columns := strings.Count(bookingHead, ";") + 1
	for _, k := range list {
		sum, credit := k.Sum, k.Credit
		if sum == 0 {
			continue
		}
		if sum < 0 {
			sum, credit = -sum, !credit
		}
		f := make([]string, columns)
		f[0], f[1], f[2] = sum.Comma(), `"S"`, `"EUR"`
		if credit {
			f[1] = `"H"`
		}
		f[6], f[7] = strconv.Itoa(k.Account), strconv.Itoa(k.Contra)
		if k.Key != "" {
			f[8] = `"` + k.Key + `"`
		}
		f[9] = k.Day.Format("0201")
		f[10] = quote(PaperNumber(k.Paper), 36)
		if !k.Due.IsZero() {
			f[11] = `"` + k.Due.Format("020106") + `"`
		}
		f[13] = quote(k.Text, 60)
		if k.File != "" {
			f[19] = `"BEDI ""` + k.File + `"""`
		}
		if k.VatID != "" {
			f[39] = quote(k.VatID, 15)
		}
		f[113] = "0"
		b.WriteString(strings.Join(f, ";") + "\r\n")
	}
	return cp1252(b.String())
}

// Contacts writes customers and suppliers (EXTF, category 16).
func Contacts(o Office, list []Contact) []byte {
	var b strings.Builder
	b.WriteString(header(o, 16, 5, "Debitoren/Kreditoren", "Kunden und Lieferanten", sales.Day{}, sales.Day{}) + "\r\n" + contactHead + "\r\n")
	heads := strings.Split(contactHead, ";")
	at := map[string]int{}
	for i, h := range heads {
		at[h] = i
	}
	for _, c := range list {
		f := make([]string, len(heads))
		set := func(name, v string, n int) {
			if i, ok := at[name]; ok && v != "" {
				f[i] = quote(v, n)
			}
		}
		p := c.Party
		country := strings.ToUpper(p.Country)
		if country == "" {
			country = "DE"
		}
		f[0] = strconv.Itoa(c.Account)
		set("Name (Adressatentyp Unternehmen)", p.Name, 50)
		set("Adressatentyp", "2", 1)
		set("Kurzbezeichnung", p.Name, 15)
		if id := strings.ReplaceAll(p.VatID, " ", ""); len(id) > 4 {
			set("EU-Land", id[:2], 2)
			set("EU-USt-IdNr.", id[2:], 13)
		}
		set("Adressart", "STR", 3)
		set("Straße", p.Street, 36)
		set("Postleitzahl", p.Zip, 10)
		set("Ort", p.City, 30)
		set("Land", country, 2)
		set("Adresszusatz", p.Extra, 36)
		set("Telefon", p.Phone, 60)
		set("E-Mail", p.Email, 60)
		if c.IBAN != "" {
			set("Länderkennzeichen 1", c.IBAN[:2], 2)
			set("IBAN 1", c.IBAN, 34)
			set("SWIFT-Code 1", c.BIC, 11)
		}
		set("Kundennummer", p.Number, 15)
		b.WriteString(strings.Join(f, ";") + "\r\n")
	}
	return cp1252(b.String())
}

// cp1252 is the encoding DATEV expects.
func cp1252(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r < 0x80 || r >= 0xa0 && r <= 0xff:
			out = append(out, byte(r))
		case r == '€':
			out = append(out, 0x80)
		case r == '–':
			out = append(out, 0x96)
		case r == '—':
			out = append(out, 0x97)
		case r == '„':
			out = append(out, 0x84)
		case r == '“':
			out = append(out, 0x93)
		case r == '”':
			out = append(out, 0x94)
		case r == '’':
			out = append(out, 0x92)
		case r == '…':
			out = append(out, 0x85)
		case r == 'Š':
			out = append(out, 0x8a)
		case r == 'š':
			out = append(out, 0x9a)
		case r == 'Ž':
			out = append(out, 0x8e)
		case r == 'ž':
			out = append(out, 0x9e)
		case r == 'Œ':
			out = append(out, 0x8c)
		case r == 'œ':
			out = append(out, 0x9c)
		case r == 'Ÿ':
			out = append(out, 0x9f)
		default:
			out = append(out, '?')
		}
	}
	return out
}

// Paper is a file that goes along.
type Paper struct {
	GUID, Name string
	Data       func() ([]byte, error)
}

type xmlFile struct {
	Type string `xml:"xsi:type,attr"`
	Name string `xml:"name,attr"`
}

type xmlDocument struct {
	GUID string  `xml:"guid,attr"`
	File xmlFile `xml:"extension"`
}

type xmlArchive struct {
	XMLName   xml.Name      `xml:"archive"`
	NS        string        `xml:"xmlns,attr"`
	XSI       string        `xml:"xmlns:xsi,attr"`
	Location  string        `xml:"xsi:schemaLocation,attr"`
	Version   string        `xml:"version,attr"`
	System    string        `xml:"generatingSystem,attr"`
	Date      string        `xml:"header>date"`
	Text      string        `xml:"header>description"`
	Documents []xmlDocument `xml:"content>document"`
}

// Papers writes the papers as a ZIP that DATEV's document transfer takes. The bookings point to
// them by their GUID.
func Papers(w io.Writer, o Office, title string, list []Paper) error {
	z := zip.NewWriter(w)
	a := xmlArchive{NS: "http://xml.datev.de/bedi/tps/document/v06.0", XSI: "http://www.w3.org/2001/XMLSchema-instance",
		Location: "http://xml.datev.de/bedi/tps/document/v06.0 Document_v060.xsd", Version: "6.0", System: o.Name, Date: o.Made.UTC().Format("2006-01-02T15:04:05"), Text: title}
	names := map[string]bool{"document.xml": true}
	for _, p := range list {
		name := FileName(p.Name)
		for i := 2; names[strings.ToLower(name)]; i++ {
			dot := strings.LastIndex(name, ".")
			if dot < 0 {
				dot = len(name)
			}
			name = name[:dot] + "-" + strconv.Itoa(i) + name[dot:]
		}
		names[strings.ToLower(name)] = true
		b, err := p.Data()
		if err != nil {
			return err
		}
		if err := put(z, name, b, o.Made); err != nil {
			return err
		}
		a.Documents = append(a.Documents, xmlDocument{p.GUID, xmlFile{"File", name}})
	}
	b, err := xml.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	if err := put(z, "document.xml", append([]byte(xml.Header), b...), o.Made); err != nil {
		return err
	}
	return z.Close()
}

func put(z *zip.Writer, name string, b []byte, at time.Time) error {
	f, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: at.UTC()})
	if err != nil {
		return err
	}
	_, err = io.Copy(f, bytes.NewReader(b))
	return err
}

var notName = regexp.MustCompile(`[^\p{L}\p{N}._\- ]+`)

// FileName keeps what every system takes in a file name.
func FileName(s string) string {
	s = strings.Join(strings.Fields(notName.ReplaceAllString(s, " ")), " ")
	r := []rune(s)
	if len(r) > 90 {
		r = r[len(r)-90:]
	}
	return strings.TrimLeft(string(r), ". ")
}
