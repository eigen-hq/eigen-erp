package table

import (
	"cmp"
	"io"
	"mime/quotedprintable"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// cardHead is the columns of contacts from a phone, in this order. What somebody has more than once
// gets a number: "Email 2".
var cardHead = []string{"Name", "First name", "Last name", "Company", "Department", "Title", "Email", "Phone", "Mobile", "Fax", "Street", "Postcode", "City", "Region", "Country", "Website", "Birthday", "Note"}

func isCards(s string) bool {
	s = strings.TrimSpace(s)
	return len(s) > 11 && strings.EqualFold(s[:11], "BEGIN:VCARD")
}

// cards makes a table of vCards, versions 2.1 to 4.0.
func cards(s string, rows int) (t Table, more bool) {
	type column struct{ kind, nth int }
	var all []map[column]string
	var card map[column]string
	many := map[int]int{} // how often this card has it
	put := func(name, v string) {
		if v = strings.TrimSpace(v); v == "" {
			return
		}
		k := slices.Index(cardHead, name)
		many[k]++
		card[column{k, many[k]}] = v
	}
	for _, l := range unfold(s) {
		name, params, v, ok := property(l)
		switch {
		case !ok:
		case name == "BEGIN" && strings.EqualFold(v, "VCARD"):
			if len(all) == rows {
				more = true
				break
			}
			card, many = map[column]string{}, map[int]int{}
		case card == nil || more:
		case name == "END":
			if v := cmp.Or(card[column{0, 1}], strings.TrimSpace(card[column{1, 1}]+" "+card[column{2, 1}]), card[column{3, 1}]); v != "" {
				card[column{0, 1}] = v
			}
			if len(card) > 0 {
				all = append(all, card)
			}
			card = nil
		case name == "FN" && many[0] == 0:
			put("Name", plain(v))
		case name == "N":
			p := parts(v, ';', 2)
			put("Last name", p[0])
			put("First name", p[1])
		case name == "ORG":
			p := parts(v, ';', 2)
			put("Company", p[0])
			put("Department", p[1])
		case name == "TITLE":
			put("Title", plain(v))
		case name == "EMAIL":
			put("Email", plain(v))
		case name == "TEL":
			v = strings.TrimPrefix(plain(v), "tel:")
			switch {
			case strings.Contains(params, "FAX"):
				put("Fax", v)
			case strings.Contains(params, "CELL"), strings.Contains(params, "IPHONE"):
				put("Mobile", v)
			default:
				put("Phone", v)
			}
		case name == "ADR":
			p, k := parts(v, ';', 7), slices.Index(cardHead, "Street")
			many[k]++ // the parts of one address keep one number, also where one is missing
			for i, x := range []string{strings.TrimSpace(p[2] + " " + p[1]), p[5], p[3], p[4], p[6]} {
				if x != "" {
					card[column{k + i, many[k]}] = x
				}
			}
			if p[2] == "" && p[1] == "" && p[0] != "" { // a post box
				card[column{k, many[k]}] = p[0]
			}
		case name == "URL":
			put("Website", plain(v))
		case name == "BDAY":
			put("Birthday", birthday(plain(v)))
		case name == "NOTE":
			put("Note", plain(v))
		}
	}
	// Only the columns somebody has something in.
	var cols []column
	seen := map[column]int{}
	for _, c := range all {
		for k := range c {
			if _, ok := seen[k]; !ok {
				seen[k] = 0
				cols = append(cols, k)
			}
		}
	}
	slices.SortFunc(cols, func(a, b column) int { return cmp.Or(cmp.Compare(a.kind, b.kind), cmp.Compare(a.nth, b.nth)) })
	cols = cols[:min(len(cols), maxWidth)]
	head := make([]string, len(cols))
	for i, k := range cols {
		seen[k] = i
		if head[i] = cardHead[k.kind]; k.nth > 1 {
			head[i] += " " + strconv.Itoa(k.nth)
		}
	}
	t.Rows = append(t.Rows, head)
	for _, c := range all {
		row := make([]string, len(cols))
		for i, k := range cols {
			row[i] = c[k]
		}
		t.Rows = append(t.Rows, row)
	}
	return t, more
}

// unfold joins the lines a long value was broken into, in both ways vCards do that.
func unfold(s string) []string {
	var out []string
	soft := false // the last line ended with the sign that it goes on
	for l := range strings.SplitSeq(s, "\n") {
		l = strings.TrimSuffix(l, "\r")
		n := len(out) - 1
		on := n >= 0 && (strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t"))
		switch {
		case !soft && !on:
			out = append(out, l)
			n++
		case len(out[n]) > 1<<16: // a picture is not read, and would only cost
		case soft:
			out[n] += l
		default:
			out[n] += l[1:]
		}
		if soft = strings.HasSuffix(l, "=") && printable(out[n]); soft {
			out[n] = strings.TrimSuffix(out[n], "=")
		}
	}
	return out
}

func printable(l string) bool {
	head, _, _ := strings.Cut(l, ":")
	return strings.Contains(strings.ToUpper(head), "QUOTED-PRINTABLE")
}

// property takes apart item1.TEL;TYPE="voice,home";VALUE=uri:tel:+49. The parameters come in capitals.
func property(l string) (name, params, value string, ok bool) {
	quoted := false
	for i, c := range l {
		switch {
		case c == '"':
			quoted = !quoted
		case c == ':' && !quoted:
			name, params, _ = strings.Cut(strings.ToUpper(l[:i]), ";")
			if j := strings.LastIndexByte(name, '.'); j >= 0 {
				name = name[j+1:]
			}
			value = l[i+1:]
			if strings.Contains(params, "QUOTED-PRINTABLE") {
				if b, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(value))); err == nil {
					value = string(b)
				}
				if !utf8.ValidString(value) {
					value, _ = charmap.Windows1252.NewDecoder().String(value)
				}
				value = strings.ReplaceAll(value, "\r\n", "\n")
			}
			return name, params, value, true
		}
	}
	return "", "", "", false
}

// parts splits a value at sep where it is not escaped, into at least n pieces.
func parts(v string, sep byte, n int) []string {
	var out []string
	from := 0
	for i := 0; i < len(v); i++ {
		switch v[i] {
		case '\\':
			i++
		case sep:
			out = append(out, strings.TrimSpace(plain(v[from:i])))
			from = i + 1
		}
	}
	out = append(out, strings.TrimSpace(plain(v[from:])))
	for len(out) < n {
		out = append(out, "")
	}
	return out
}

var unescape = strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\N`, "\n", `\,`, ",", `\;`, ";", `\:`, ":")

func plain(v string) string { return unescape.Replace(v) }

// birthday writes 19790505 as 1979-05-05. One without a year stays as it is.
func birthday(v string) string {
	d, _, _ := strings.Cut(v, "T")
	for _, f := range []string{"20060102", time.DateOnly} {
		if t, err := time.Parse(f, d); err == nil && t.Year() != 1604 { // Apple's year for none
			return t.Format(time.DateOnly)
		}
	}
	return strings.TrimPrefix(v, "1604-")
}
