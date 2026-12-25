// Package elster writes what the website of the tax offices takes: the file of an advance VAT return. Uploaded
// there it fills in the form; sending it stays with the person who is signed in.
//
// https://www.elster.de/eportal/helpGlobal?themaGlobal=ustva_upload
package elster

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
)

// Form is where the advance return is filled in and the file is uploaded; Ahead is the form for the special
// advance of those who report every month and have a month longer for it. It takes no file.
const (
	Form  = "https://www.elster.de/eportal/formulare-leistungen/alleformulare/ustvaeru"
	Ahead = "https://www.elster.de/eportal/formulare-leistungen/alleformulare/ustsveru"
)

// A Land has its own way to write tax numbers.
type Land struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// front stands before the number of the tax office in the long form, and office is how that number starts
	// on letters.
	front, office string
}

// Lands in the order people look for them.
var Lands = []Land{
	{"BW", "Baden-Württemberg", "28", ""},
	{"BY", "Bayern", "9", ""},
	{"BE", "Berlin", "11", ""},
	{"BB", "Brandenburg", "3", "0"},
	{"HB", "Bremen", "24", ""},
	{"HH", "Hamburg", "22", ""},
	{"HE", "Hessen", "26", "0"},
	{"MV", "Mecklenburg-Vorpommern", "4", "0"},
	{"NI", "Niedersachsen", "23", ""},
	{"NW", "Nordrhein-Westfalen", "5", ""},
	{"RP", "Rheinland-Pfalz", "27", ""},
	{"SL", "Saarland", "1", "0"},
	{"SN", "Sachsen", "3", "2"},
	{"ST", "Sachsen-Anhalt", "3", "1"},
	{"SH", "Schleswig-Holstein", "21", ""},
	{"TH", "Thüringen", "4", "1"},
}

// Known says whether there is such a Land.
func Known(key string) bool {
	return slices.ContainsFunc(Lands, func(l Land) bool { return l.Key == key })
}

// Number writes a tax number the long way the website wants it: thirteen digits, the same all over Germany.
// It is not ok when the number does not look like one of this Land.
func Number(number, land string) (string, bool) {
	i := slices.IndexFunc(Lands, func(l Land) bool { return l.Key == land })
	digits := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, number)
	if i < 0 {
		return "", false
	}
	l := Lands[i]
	if len(digits) == 13 {
		return digits, strings.HasPrefix(digits, l.front) && digits[4] == '0'
	}
	// The office has as many digits as are left: two where the front has two, three where it has one.
	n := 4 - len(l.front)
	if land == "HE" { // the only one that drops its zero
		if len(digits) == 11 && digits[0] == '0' {
			digits = digits[1:]
		}
	} else if !strings.HasPrefix(digits, l.office) {
		return "", false
	}
	if len(digits) != n+8 {
		return "", false
	}
	return l.front + digits[:n] + "0" + digits[n:], true
}

// zips says by the first digits of a postcode where it lies, longer ones first. Near borders it may be wrong, so
// it is only ever a suggestion.
var zips = []struct{ from, to, land string }{
	{"01945", "01998", "BB"}, {"01", "02", "SN"}, {"03", "03", "BB"}, {"04600", "04639", "TH"}, {"04895", "04938", "BB"}, {"04", "04", "SN"},
	{"065", "065", "ST"}, {"06", "06", "ST"}, {"07919", "07952", "SN"}, {"07", "07", "TH"}, {"08", "09", "SN"},
	{"10", "13", "BE"}, {"140", "141", "BE"}, {"14", "16", "BB"}, {"17258", "17291", "BB"}, {"17", "18", "MV"}, {"19300", "19357", "BB"}, {"19", "19", "MV"},
	{"212", "214", "NI"}, {"21450", "21529", "SH"}, {"216", "217", "NI"}, {"228", "229", "SH"}, {"20", "22", "HH"}, {"23923", "23999", "MV"}, {"23", "25", "SH"},
	{"27568", "27580", "HB"}, {"26", "27", "NI"}, {"28784", "28879", "NI"}, {"28", "28", "HB"}, {"29", "31", "NI"}, {"32", "33", "NW"},
	{"34346", "34355", "NI"}, {"34414", "34439", "NW"}, {"34", "35", "HE"}, {"364", "364", "TH"}, {"36", "36", "HE"},
	{"37201", "37299", "HE"}, {"37301", "37359", "TH"}, {"37671", "37699", "NW"}, {"37", "37", "NI"}, {"38481", "38489", "ST"}, {"388", "388", "ST"}, {"38", "38", "NI"}, {"39", "39", "ST"},
	{"48455", "48531", "NI"}, {"40", "48", "NW"}, {"49477", "49549", "NW"}, {"49", "49", "NI"}, {"53424", "53579", "RP"}, {"50", "53", "NW"}, {"54", "56", "RP"},
	{"57518", "57648", "RP"}, {"57", "59", "NW"}, {"63739", "63939", "BY"}, {"60", "65", "HE"}, {"66482", "66509", "RP"}, {"66841", "66999", "RP"}, {"66", "66", "SL"}, {"67", "67", "RP"},
	{"68519", "68649", "HE"}, {"68", "69", "BW"}, {"76726", "76891", "RP"}, {"70", "79", "BW"}, {"88101", "88179", "BY"}, {"892", "894", "BY"}, {"88", "89", "BW"}, {"80", "87", "BY"},
	{"97861", "97999", "BW"}, {"90", "97", "BY"}, {"98", "99", "TH"},
}

// LandOf guesses the Land of a German postcode, empty when it is none.
func LandOf(zip string) string {
	if len(zip) != 5 {
		return ""
	}
	for _, z := range zips {
		if zip[:len(z.from)] >= z.from && zip[:len(z.to)] <= z.to {
			return z.land
		}
	}
	return ""
}

// Return is one advance VAT return.
type Return struct {
	// From and To are its first and its last day: a month or a quarter.
	From, To sales.Day
	Number   string // the long tax number
	By       sales.Party
	Lines    []vat.Line
	Due      amount.Cents
	Again    bool // it corrects one that was sent
	Written  time.Time
}

type kz struct {
	XMLName xml.Name
	Value   string `xml:",chardata"`
}

type upload struct {
	XMLName xml.Name `xml:"Anmeldungssteuern"`
	NS      string   `xml:"xmlns,attr"`
	Version int      `xml:"version,attr"`
	Written string   `xml:"Erstellungsdatum"`
	By      struct {
		Name   string `xml:"Name"`
		Street string `xml:"Strasse,omitempty"`
		ZIP    string `xml:"PLZ,omitempty"`
		City   string `xml:"Ort,omitempty"`
	} `xml:"DatenLieferant"`
	Case struct {
		Year   int    `xml:"Jahr"`
		Period string `xml:"Zeitraum"`
		Number string `xml:"Steuernummer"`
		Fields []kz
	} `xml:"Steuerfall>Umsatzsteuervoranmeldung"`
}

// maker stands where a program that sends returns itself names its maker. The schema wants the field, this is the
// number set aside for tests, and the website does not take it over.
const maker = "74931"

// File writes the return as the website takes it.
func (r Return) File() ([]byte, error) {
	var u upload
	year := r.From.Year()
	u.NS, u.Version = fmt.Sprintf("http://finkonsens.de/elster/elsteranmeldung/ustva/v%d", year), year
	u.Written = r.Written.Format("20060102")
	u.By.Name, u.By.Street, u.By.ZIP, u.By.City = cut(r.By.Name, 45), cut(r.By.Street, 30), cut(r.By.Zip, 12), cut(r.By.City, 29)
	u.Case.Year, u.Case.Number = year, r.Number
	u.Case.Period = fmt.Sprintf("%02d", int(r.From.Month()))
	if r.From.Month() != r.To.Month() {
		u.Case.Period = strconv.Itoa(41 + (int(r.From.Month())-1)/3)
	}
	put := func(box vat.Box, value string) {
		u.Case.Fields = append(u.Case.Fields, kz{xml.Name{Local: "Kz" + string(box)}, value})
	}
	put("09", maker)
	if r.Again {
		put("10", "1")
	}
	for _, l := range r.Lines {
		if l.Base != 0 {
			put(l.Box, strconv.FormatInt(int64(l.Base)/100, 10))
			if l.TaxBox != "" {
				put(l.TaxBox, l.Tax.Decimal())
			}
		} else {
			put(cmp.Or(l.TaxBox, l.Box), l.Tax.Decimal())
		}
	}
	put(vat.Due, r.Due.Decimal())
	slices.SortFunc(u.Case.Fields, func(a, b kz) int { return cmp.Compare(a.XMLName.Local, b.XMLName.Local) })
	raw, err := xml.MarshalIndent(u, "", "  ")
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.WriteString(`<?xml version="1.0" encoding="ISO-8859-15"?>` + "\n")
	w := encoding.HTMLEscapeUnsupported(charmap.ISO8859_15.NewEncoder()).Writer(&out)
	if _, err = w.Write(append(raw, '\n')); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n]))
	}
	return s
}
