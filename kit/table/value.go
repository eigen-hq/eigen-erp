package table

import (
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Writing is how a column writes numbers and days. One value may leave it open: 1.234 is a thousand
// or one and a bit, 03/04/2026 is in April or in March. The others in the column tell.
type Writing struct {
	comma bool // the decimal sign is a comma
	whole bool // money: three figures behind the only sign are a thousand
	month bool // the month comes first
	mixed bool // days are written both ways: one that leaves it open stays unread
}

// WritingOf looks at a column's values. Where they leave it open, German reads them the German way.
func WritingOf(values []string, lang string) Writing {
	w, _, _ := writing(values, lang, Number)
	return w
}

// writing also answers a number and a day that nothing in the column decides.
func writing(values []string, lang string, kind Kind) (w Writing, number, day string) {
	dots, commas, days, months := 0, 0, 0, 0
	for _, v := range values {
		if n, ok := figures(v); ok {
			switch sign, sure := decimal(n); {
			case sure && sign == '.':
				dots++
			case sure && sign == ',':
				commas++
			case !sure && number == "":
				number = v
			}
		}
		if g := slashDay.FindStringSubmatch(clean(v)); g != nil && g[2] != "." {
			a, b := atoi(g[1]), atoi(g[3])
			switch {
			case a > 12:
				days++
			case b > 12:
				months++
			case day == "" && a != b:
				day = v
			}
		}
	}
	w.comma = lang == "de"
	switch {
	case dots > 0 && commas == 0:
		w.comma, number = false, ""
	case commas > 0 && dots == 0:
		w.comma, number = true, ""
	default:
		w.whole = kind == Money
	}
	w.month, w.mixed = months > 0 && days == 0, months > 0 && days > 0
	if days+months > 0 {
		day = ""
	}
	return w, number, day
}

var (
	sides    = regexp.MustCompile(`(?i)^(?:€|\$|£|Euro|EUR|USD|CHF|GBP|Fr\.?|US\$)\s*|\s*(?:€|\$|£|EUR|USD|CHF|GBP|Euro|Fr\.?)$`)
	unit     = regexp.MustCompile(`^(.*\d)\s*(?:%|[hglmt]|kg|km|cm|mm|Std\.?|Stk\.?)$|^(.*\d)\s+([\p{L}€$/².]{1,14}(?: \p{L}{1,10})?)$`)
	times    = regexp.MustCompile(`(?i)^(?:Mio|Mrd|Mill|Tsd|Tausend|thousand|bn|T€|K$)|^[TM]$`) // a million is no unit
	empty    = regexp.MustCompile(`[.,]\s?[-–—]+$`)                                             // 12,- and 12.–
	clock    = regexp.MustCompile(`^([+-]?)(\d{1,5}):([0-5]\d)(?::[0-5]\d)?$`)
	grouped  = regexp.MustCompile(`^\d{1,3}(?:[ ']\d{3})+(?:[.,]\d*)?$`)
	numeric  = regexp.MustCompile(`^(?:\d*[.,]?\d+|\d+[.,]|\d{1,3}(?:\.\d{3})+(?:,\d*)?|\d{1,3}(?:,\d{3})+(?:\.\d*)?)$`)
	oneBlank = strings.NewReplacer("\u00a0", " ", "\u202f", " ", "\u2009", " ", "−", "-", "’", "'", "´", "'", "`", "'")
)

// figures leaves only a number's figures and signs: -1.234,50 of "(1.234,50 €)". ok is false for what
// is no number, such as "20-25" or "ca. 20".
func figures(s string) (n string, ok bool) {
	s = strings.TrimSpace(oneBlank.Replace(s))
	if len(s) == 0 || len(s) > 40 {
		return "", false
	}
	minus := false
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") { // how accountants write less than nothing
		s, minus = strings.TrimSpace(s[1:len(s)-1]), true
	}
	for range 2 { // the sign stands outside the currency or inside: -€5, € -5, 5-€
		s = strings.TrimSpace(sides.ReplaceAllString(s, ""))
		s = empty.ReplaceAllString(s, "")
		if t := strings.TrimSuffix(strings.TrimPrefix(s, "-"), "-"); t != s && !minus {
			s, minus = strings.TrimSpace(t), true
		}
		s = strings.TrimPrefix(s, "+")
	}
	if g := unit.FindStringSubmatch(s); g != nil {
		if times.MatchString(g[3]) {
			return "", false
		}
		s = strings.TrimSpace(g[1] + g[2])
	}
	if strings.ContainsAny(s, " '") {
		if !grouped.MatchString(s) {
			return "", false
		}
		s = strings.NewReplacer(" ", "", "'", "").Replace(s)
		if i := strings.IndexAny(s, ".,"); i >= 0 && len(s)-i == 4 {
			s += "0" // the thousands are said already: what comes now is a fraction
		}
	}
	if !numeric.MatchString(s) {
		return "", false
	}
	if minus {
		s = "-" + s
	}
	return s, true
}

// decimal finds the sign before the fraction. sure is false for 1.234, which can be both; 0 where
// there is no sign at all.
func decimal(n string) (sign byte, sure bool) {
	n = strings.TrimPrefix(n, "-")
	i := strings.LastIndexAny(n, ".,")
	if i < 0 {
		return 0, true
	}
	other := byte('.' + ',' - n[i])
	switch {
	case strings.IndexByte(n, other) >= 0:
		return n[i], true
	case strings.IndexByte(n, n[i]) < i: // 1.234.567
		return other, true
	case len(n)-i-1 == 3 && i > 0 && i < 4 && n[0] != '0':
		return n[i], false
	}
	return n[i], true
}

// exact is a number the way a program writes it: -1234.5.
func (w Writing) exact(s string) (string, bool) {
	n, ok := figures(s)
	if !ok {
		return "", false
	}
	sign, sure := decimal(n)
	if !sure && (w.whole || (sign == ',') != w.comma) {
		sign = '.' + ',' - sign
	}
	if sign == ',' {
		return strings.ReplaceAll(strings.ReplaceAll(n, ".", ""), ",", "."), true
	}
	return strings.ReplaceAll(n, ",", ""), true
}

// Number reads 1.234,56 and 1,234.56, with a currency, a unit or a minus on either side. Hours may be
// 38:30. A percentage is the number as it stands: 19 % is 19.
func (w Writing) Number(s string) (float64, bool) {
	if g := clock.FindStringSubmatch(strings.TrimSpace(oneBlank.Replace(s))); g != nil {
		v := float64(atoi(g[2])) + float64(atoi(g[3]))/60
		if g[1] == "-" {
			v = -v
		}
		return v, true
	}
	n, ok := w.exact(s)
	if !ok {
		return 0, false
	}
	v, err := strconv.ParseFloat(n, 64)
	return v, err == nil
}

// Cents reads an amount as whole cents, whatever its currency.
func (w Writing) Cents(s string) (int64, bool) {
	n, ok := w.exact(s)
	if !ok {
		return 0, false
	}
	return cents(n)
}

// Cents reads one amount somebody wrote out, with no column to tell how they write: 3.200 is three
// thousand two hundred, in German and in English, since nobody writes money with three decimals.
func Cents(s string) (int64, bool) { return Writing{whole: true}.Cents(s) }

// cents rounds the way people do and never goes through a float: 1.005 is 101.
func cents(n string) (int64, bool) {
	r, ok := new(big.Rat).SetString(strings.TrimSuffix(n, "."))
	if !ok {
		return 0, false
	}
	v, err := strconv.ParseInt(strings.Replace(r.FloatString(2), ".", "", 1), 10, 64)
	return v, err == nil
}

var (
	isoDay   = regexp.MustCompile(`^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})$`)
	flatDay  = regexp.MustCompile(`^((?:19|20)\d\d)(\d\d)(\d\d)$`)
	slashDay = regexp.MustCompile(`^(\d{1,2})\s?([./-])\s?(\d{1,2})\s?[./-]\s?(\d{4}|\d{2})$`)
	dayWord  = regexp.MustCompile(`^(\d{1,2})(?:\.|st|nd|rd|th)?[\s-]*(\p{L}{3,9})\.?,?[\s-]*(\d{4}|\d{2})$`)
	wordDay  = regexp.MustCompile(`^(\p{L}{3,9})\.?\s+(\d{1,2})(?:st|nd|rd|th)?,?\s+(\d{4})$`)
	onlyYear = regexp.MustCompile(`^((?:19|20)\d\d)$`)
	yearly   = regexp.MustCompile(`^(\d{1,2})\s?[./-]\s?((?:19|20)\d\d)$|^((?:19|20)\d\d)[./-](\d{1,2})$`)
	monthly  = regexp.MustCompile(`^(\p{L}{3,9})\.?,?\s+((?:19|20)\d\d)$`)
	about    = regexp.MustCompile(`(?i)^(?:(?:schon )?seit|ab|since|from|ca\.?|circa|etwa|about|around|anfang|early)\s+`)
	serial   = regexp.MustCompile(`^([1-7]\d{4})(?:[.,]\d+)?$`)
	weekday  = regexp.MustCompile(`(?i)^(?:mo|di|mi|do|fr|sa|so|mon|tue|wed|thu|sat|sun|(?:mon|diens|donners|frei|sams|sonn)tag|mittwoch|sonnabend|(?:mon|tues|wednes|thurs|fri|satur|sun)day)\b[.,]*\s*`)
	hour     = regexp.MustCompile(`(\d)(?:T|,?\s+(?:um\s+)?)\d{1,2}:\d{2}.*$`)
	months   = map[string]int{"jan": 1, "feb": 2, "mar": 3, "mrz": 3, "mae": 3, "apr": 4, "mai": 5, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "okt": 10, "oct": 10, "nov": 11, "dez": 12, "dec": 12}
)

// clean leaves the day of "Di, 31.03.2026 14:30 Uhr".
func clean(s string) string {
	s = strings.TrimSpace(oneBlank.Replace(s))
	if len(s) > 60 {
		return ""
	}
	return strings.TrimSpace(hour.ReplaceAllString(weekday.ReplaceAllString(s, ""), "$1"))
}

// Day reads a day the way people and programs write it, as 2026-03-31: 31.3.26, 3/31/2026 where the
// column puts the month first, 3. März 2026, a spreadsheet's 46112. A time behind it is left out.
func (w Writing) Day(s string) (string, bool) {
	s = clean(s)
	if g := isoDay.FindStringSubmatch(s); g != nil {
		return date(atoi(g[1]), atoi(g[2]), atoi(g[3]))
	}
	if g := flatDay.FindStringSubmatch(s); g != nil {
		return date(atoi(g[1]), atoi(g[2]), atoi(g[3]))
	}
	if g := slashDay.FindStringSubmatch(s); g != nil {
		d, m := atoi(g[1]), atoi(g[3])
		if g[2] != "." && (m > 12 || w.month && d <= 12) {
			d, m = m, d
		} else if g[2] != "." && w.mixed && d <= 12 && d != m {
			return "", false
		}
		return date(year(g[4]), m, d)
	}
	if g := dayWord.FindStringSubmatch(s); g != nil {
		return date(year(g[3]), months[Fold(g[2])[:3]], atoi(g[1]))
	}
	if g := wordDay.FindStringSubmatch(s); g != nil {
		return date(atoi(g[3]), months[Fold(g[1])[:3]], atoi(g[2]))
	}
	if g := serial.FindStringSubmatch(s); g != nil {
		return time.Date(1899, 12, 30+atoi(g[1]), 0, 0, 0, 0, time.UTC).Format(time.DateOnly), true
	}
	return "", false
}

// rough reads what names no day, such as "seit 2021", 03/2026 or März 2026, as the first day of it.
func rough(s string) (string, bool) {
	s = about.ReplaceAllString(about.ReplaceAllString(clean(s), ""), "") // "seit ca. 2019"
	if g := onlyYear.FindStringSubmatch(s); g != nil {
		return date(atoi(g[1]), 1, 1)
	}
	if g := yearly.FindStringSubmatch(s); g != nil {
		return date(atoi(g[2]+g[3]), atoi(g[1]+g[4]), 1)
	}
	if g := monthly.FindStringSubmatch(s); g != nil {
		return date(atoi(g[2]), months[Fold(g[1])[:3]], 1)
	}
	return "", false
}

// roughest is a value that names no day, for the note that says how it was read: a year before a month.
func (w Writing) roughest(vs []string) (said, day string, ok bool) {
	for _, v := range vs {
		if _, exact := w.Day(v); exact {
			continue
		}
		if d, some := rough(v); some && (!ok || onlyYear.MatchString(v)) {
			said, day, ok = v, d, true
			if onlyYear.MatchString(v) {
				break
			}
		}
	}
	return said, day, ok
}

// year puts 26 into 2026 and 79 into 1979: up to ten years from now, else in the last century.
func year(s string) int {
	y := atoi(s)
	if len(s) == 2 {
		if y += 2000; y > time.Now().Year()+10 {
			y -= 100
		}
	}
	return y
}

func date(y, m, d int) (string, bool) {
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	return t.Format(time.DateOnly), m >= 1 && m <= 12 && t.Day() == d && y >= 1800 && y < 2300
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// YesOrNo reads ja, no, x, true, 0. ok is false for anything else.
func YesOrNo(s string) (yes, ok bool) {
	f := strings.ToLower(strings.Trim(s, " ."))
	if slices.Contains([]string{"ja", "j", "yes", "y", "true", "wahr", "1", "x", "✓", "✔", "on", "an"}, f) {
		return true, true
	}
	return false, slices.Contains([]string{"nein", "n", "no", "false", "falsch", "0", "off", "aus"}, f)
}

var (
	mailLike = regexp.MustCompile(`[\p{L}\d.!#$%&'*+/=?^_{|}~-]+@[\p{L}\d](?:[\p{L}\d.-]*[\p{L}\d])?\.\p{L}{2,}`)
	webLike  = regexp.MustCompile(`(?i)^(?:https?://)?(?:[\p{L}\d-]+\.)+\p{L}{2,}(?::\d+)?(?:[/?#]\S*)?$`)
)

// mails are the addresses in a cell: "Ben Roth <ben@example.com>; info@example.com" has two.
func mails(s string) []string { return mailLike.FindAllString(s, -1) }

func isWeb(s string) bool { return webLike.MatchString(s) }

var (
	crushed = regexp.MustCompile(`(?i)^\d[.,]\d+E\+?\d+$`) // 4,93012E+11: a spreadsheet lost the rest
	// Two in one cell: "08031 1234 od. 0171 5550123", "08031 1234 / 0171 5550123", "Tel 08031 1234 Fax 08031 1235".
	between = regexp.MustCompile(`(?i)[;,|\n&]|:::|\b(?:oder|od|bzw|und|or|and)\b\.?|\su\.`)
	another = regexp.MustCompile(`(\d)\s*/\s*(\+|00?[1-9])`)
	called  = regexp.MustCompile(`(?i)\b(?:tele?fax|fax|telefon|tel|fon|phone|mobile?|handy|cell|privat|priv|gesch(?:äftlich)?|dienstl(?:ich)?|büro|office)\b`)
	faxed   = regexp.MustCompile(`(?i)^\s*(?:tele?)?fax`)
	remark  = regexp.MustCompile(`\s*[(\[]?\p{L}[\p{L}\s.:-]*[)\]]?\s*$`) // (abends), nur vormittags
)

// phones are the numbers in a cell, as somebody wrote them. A fax is none.
func phones(s string) []string {
	if crushed.MatchString(strings.TrimSpace(s)) {
		return nil
	}
	var out []string
	for _, p := range between.Split(called.ReplaceAllString(s, ";$0"), -1) {
		if faxed.MatchString(p) {
			continue
		}
		// 0351/12 34 is one number, a second one begins with a zero or a plus after enough of the first.
		for from := 0; ; {
			at := another.FindStringSubmatchIndex(p[from:])
			if at == nil {
				break
			}
			if at = []int{from + at[3], from + at[4]}; count(p[:at[0]]) >= 6 && count(p[at[1]:]) >= 6 {
				out, p, from = dialled(out, p[:at[0]]), p[at[1]:], 0
			} else {
				from = at[1]
			}
		}
		out = dialled(out, p)
	}
	return out
}

func dialled(out []string, p string) []string {
	if i := strings.IndexAny(p, "0123456789+("); i > 0 {
		p = p[i:]
	}
	p = strings.TrimRight(strings.Join(strings.Fields(remark.ReplaceAllString(p, "")), " "), " ([-–/")
	if count(p) >= 3 && len(p) <= 60 {
		out = append(out, p)
	}
	return out
}

func count(s string) (n int) {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

// nothing are the ways to write that there is no value.
func nothing(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "-", "–", "—", "--", "/", "?", "k.a.", "k. a.", "n/a", "na", "null", "#nv", "#n/a", "00.00.0000", "0/0/00", "0000-00-00", "00.01.1900":
		return true
	}
	return false
}
