package form

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/table"
)

// What people say in every form, read by a rule: a mail address, a number to call, an amount, a day. Each
// comes with the words it was read from.

// word finds a pattern that stands as words of its own; its groups count from 1. Go's \b knows no umlauts.
func word(p string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(?:^|[^\p{L}\d])(` + p + `)(?:$|[^\p{L}\d])`)
}

// each goes through all places of a word, also where two share the blank between them.
func each(re *regexp.Regexp, s string, f func(g []string, from, to int)) {
	for at := 0; at <= len(s); {
		m := re.FindStringSubmatchIndex(s[at:])
		if m == nil {
			return
		}
		var g []string
		for i := 2; i < len(m); i += 2 {
			if m[i] < 0 {
				g = append(g, "")
			} else {
				g = append(g, s[at+m[i]:at+m[i+1]])
			}
		}
		f(g, at+m[2], at+m[3])
		at += max(m[3], m[0]+1)
	}
}

var (
	mailAt = regexp.MustCompile(`[\p{L}\d._%+-]*[\p{L}\d_]@[\p{L}\d-]+(?:\.[\p{L}\d-]+)*\.\p{L}{2,}`)
	callAt = regexp.MustCompile(`(?:\+\d|\b0)[\d /().-]{5,20}\d`)
	siteAt = word(`(?:https?://|www\.)[^\s,;]+[^\s,;.!?)]|(?:[\p{L}\d-]+\.)+(?:de|com|net|org|eu|at|ch|info|io|app|shop|berlin|hamburg|koeln|cologne|bayern|store|online|cafe|coffee|example)`)
	digit  = regexp.MustCompile(`\D`)
)

// Mails are the mail addresses in a text.
func Mails(s string) []string {
	var out []string
	for _, m := range mailAt.FindAllString(s, -1) {
		if !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}

// Phone is a number to call.
type Phone struct {
	Number string // as they wrote it
	Mobile bool
}

// Phones are the telephone numbers in a text. A day is none, though 01.03.2027 looks like one.
func Phones(s string, today time.Time) (l []Phone) {
	days := Days(s, today)
	for _, m := range callAt.FindAllStringIndex(s, -1) {
		q := s[m[0]:m[1]]
		n := digit.ReplaceAllString(q, "")
		if len(n) < 6 || len(n) > 15 || slices.ContainsFunc(days, func(d Span) bool { return d.at < m[1] && m[0] < d.at+len(d.Quote) }) {
			continue
		}
		n = strings.TrimPrefix(n, "00")
		if strings.HasPrefix(q, "+") || !strings.HasPrefix(n, "0") {
			n = strings.TrimLeft(strings.TrimPrefix(n, "49"), "0")
		} else {
			n = strings.TrimLeft(n, "0")
		}
		l = append(l, Phone{Number: q, Mobile: len(n) > 8 && (strings.HasPrefix(n, "15") || strings.HasPrefix(n, "16") || strings.HasPrefix(n, "17"))})
	}
	return l
}

// Sites are the addresses of websites in a text; the part behind the @ of a mail address is none.
func Sites(s string) (l []string) {
	each(siteAt, mailAt.ReplaceAllStringFunc(s, func(m string) string { return strings.Repeat("_", len(m)) }), func(g []string, _, _ int) { l = append(l, g[0]) })
	return l
}

// Sum is an amount somebody named.
type Sum struct {
	Cents int64
	// Per is hour, month, quarter or year, once where they said that it is one time, and "" where they said nothing.
	Per   string
	Quote string
	at    int
}

// Where is the byte the quote begins at: what stands before it says whose it is.
func (s Sum) Where() int { return s.at }

const (
	figure = `(\d{1,3}(?:[.' ]\d{3})+(?:,\d{1,2})?|\d{1,3}(?:,\d{3})+(?:\.\d{1,2})?|\d+(?:[.,]\d{1,2})?)`
	times  = `\s*(k|tsd\.?|tausend|thousand|mio\.?|million(?:en)?)?`
)

var (
	sumAt  = word(`(?:` + figure + times + `\s*(?:€|eur\b|euros?\b|brutto|netto|gross\b)|(?:€|eur\b)\s*` + figure + times + `)`)
	bareAt = word(`(?:` + figure + times + `(?:\s*(?:€|eur\b|euros?\b))?|(?:€|eur\b)\s*` + figure + times + `)`)
	aYear  = regexp.MustCompile(`^20\d\d$`)
	// How often it comes stands behind it, or before it: "monatlich 400 €".
	perAt = map[string]*regexp.Regexp{
		"hour":    word(`(?:netto\s+|brutto\s+|gross\s+)?(?:(?:die|pro|je|per|a|an|in der|jede)\s+(?:stunde|hour)|/\s*(?:h|std\.?|stunde|hour)|stündlich|hourly)`),
		"month":   word(`(?:netto\s+|brutto\s+|plus\s+)?(?:(?:im|pro|je|per|a|an|each|every|jeden)\s+(?:monat|month)|/\s*(?:monat|month|mo)|monatlich|monthly)`),
		"quarter": word(`(?:im|pro|je|per|a|jedes)\s+(?:quartal|quarter|vierteljahr)|vierteljährlich|quarterly|(?:alle|every)\s+(?:3|drei|three)\s+(?:monate|months)`),
		"year":    word(`(?:netto\s+|brutto\s+|plus\s+)?(?:(?:im|pro|je|per|a|an|each|every|jedes)\s+(?:jahr|year)|/\s*(?:jahr|year)|jährlich|yearly|p\.\s?a\.|(?:alle|every)\s+(?:12|zwölf|twelve)\s+(?:monate|months))`),
		"once":    word(`einmalig|einmal|once|one-off|one-time`),
	}
)

// Euros are the amounts in a text. A bare number is none: 20 may be kilos.
func Euros(s string) []Sum { return sums(s, sumAt, func(int, int) bool { return true }) }

// Figures are Euros where it is clear that money is meant, so a number may stand alone: "60.000, Ben 20.000".
// A year and a day are none.
func Figures(s string, today time.Time) []Sum {
	days := Days(s, today)
	return sums(s, bareAt, func(from, to int) bool {
		return !aYear.MatchString(s[from:to]) && !slices.ContainsFunc(days, func(d Span) bool { return d.at < to && from < d.at+len(d.Quote) })
	})
}

func sums(s string, re *regexp.Regexp, money func(from, to int) bool) (l []Sum) {
	each(re, s, func(g []string, from, to int) {
		n, ok := table.Cents(strings.TrimSpace(cmp.Or(g[1], g[3])))
		if !ok || !money(from, to) {
			return
		}
		switch k := strings.ToLower(cmp.Or(g[2], g[4])); {
		case strings.HasPrefix(k, "k"), strings.HasPrefix(k, "t"):
			n *= 1000
		case strings.HasPrefix(k, "m"):
			n *= 1_000_000
		}
		x := Sum{Cents: n, Quote: s[from:to], at: from}
		for per, re := range perAt {
			each(re, s[to:], func(_ []string, a, b int) {
				if a <= 2 && x.Per == "" {
					x.Per, x.Quote = per, s[from:to+b]
				}
			})
			each(re, s[:from], func(_ []string, a, b int) {
				if from-b <= 2 && x.Per == "" {
					x.Per, x.Quote, x.at = per, s[a:to], a
				}
			})
		}
		l = append(l, x)
	})
	return l
}

// Often is how often something comes, wherever it is said: "20 kilos a month" is month.
func Often(s string) (per, quote string) {
	at := len(s)
	for p, re := range perAt {
		each(re, s, func(g []string, from, _ int) {
			if from < at {
				per, quote, at = p, g[0], from
			}
		})
	}
	return per, quote
}

// Span is what somebody meant by a day, a week or a month: "Friday" is one day, "end of March" its last ten.
type Span struct {
	First, Last string // 2026-12-29
	Quote       string
	at          int
}

// Where is the byte the quote begins at: what stands before it says what the day is for.
func (s Span) Where() int { return s.at }

var (
	monthNo = map[string]time.Month{"jan": 1, "feb": 2, "mär": 3, "mae": 3, "mar": 3, "apr": 4, "mai": 5, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "okt": 10, "oct": 10, "nov": 11, "dez": 12, "dec": 12}
	weekNo  = map[string]int{"mo": 0, "di": 1, "tu": 1, "mi": 2, "we": 2, "do": 3, "th": 3, "fr": 4, "sa": 5, "so": 6, "su": 6}
	countNo = map[string]int{"ein": 1, "a": 1, "on": 1, "zw": 2, "tw": 2, "dr": 3, "th": 3, "vi": 4, "fo": 4, "fü": 5, "fi": 5, "se": 6, "si": 6, "ac": 8, "ei": 8, "ne": 9, "ni": 9, "ze": 10, "te": 10}
)

const (
	aMonth = `(jan(?:uar|uary)?|feb(?:ruar|ruary)?|märz|maerz|march|april|apr|mai|may|juni?|june|juli?|july|aug(?:ust)?|sept?(?:ember)?|okt(?:ober)?|oct(?:ober)?|nov(?:ember)?|de[zc](?:ember)?)\.?`
	aDay   = `(montag|dienstag|mittwoch|donnerstag|freitag|samstag|sonnabend|sonntag|monday|tuesday|wednesday|thursday|friday|saturday|sunday)`
	aCount = `(\d{1,3}|einem|einer|ein|a|one|zwei|two|drei|three|vier|four|fünf|five|sechs|six|sieben|seven|acht|eight|neun|nine|zehn|ten)`
	next   = `(nächste[nrs]?|kommende[nrs]?|diese[nrsm]?|übernächste[nrs]?|letzte[nrs]?|vorige[nrs]?|next|this|last|coming)`
)

type rule struct {
	re *regexp.Regexp
	f  func(g []string, today time.Time) (first, last time.Time, ok bool)
}

// named says that they left no doubt which one they mean: the year, or a word for next.
var named = regexp.MustCompile(`(?i)\d{4}|\.\s?\d\d$|^` + next + `\s`)

func date(y int, m time.Month, d int) (time.Time, bool) {
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return t, t.Day() == d && t.Month() == m
}

// on is a day of the year they named, or the next one there is.
func on(year string, m time.Month, d int, today time.Time) (first, last time.Time, ok bool) {
	y, _ := strconv.Atoi(strings.TrimSpace(year))
	if y > 0 && y < 100 {
		y += 2000
	}
	t, ok := date(cmp.Or(y, today.Year()), m, d)
	if ok && y == 0 && t.Before(today) {
		t, ok = date(today.Year()+1, m, d)
	}
	return t, t, ok
}

func monthOf(s string) time.Month { return monthNo[string([]rune(strings.ToLower(s))[:3])] }
func monday(t time.Time) time.Time {
	return t.AddDate(0, 0, -(int(t.Weekday())+6)%7)
}
func two(s string) string { return string([]rune(strings.ToLower(s))[:2]) }

// step is how far "next" reaches: 0 for this one, -1 for the last.
func step(s string) int {
	switch s = strings.ToLower(s); {
	case strings.HasPrefix(s, "über"):
		return 2
	case strings.HasPrefix(s, "nä"), strings.HasPrefix(s, "ko"), strings.HasPrefix(s, "ne"), strings.HasPrefix(s, "co"):
		return 1
	case strings.HasPrefix(s, "le"), strings.HasPrefix(s, "vo"), strings.HasPrefix(s, "la"):
		return -1
	}
	return 0
}

// part cuts a month: its first ten days, the middle or the end.
func part(s string, first time.Time) (time.Time, time.Time) {
	end := first.AddDate(0, 1, -1)
	switch s = strings.ToLower(s); {
	case strings.HasPrefix(s, "a"), strings.HasPrefix(s, "ea"), strings.HasPrefix(s, "be"):
		return first, first.AddDate(0, 0, 9)
	case strings.HasPrefix(s, "m"):
		return first.AddDate(0, 0, 10), first.AddDate(0, 0, 19)
	case s != "":
		return first.AddDate(0, 0, 20), end
	}
	return first, end
}

// The longer way to say a day stands before the shorter: "Tuesday next week" is no "Tuesday".
var rules = []rule{
	{word(`(\d{4})-(\d{2})-(\d{2})`), func(g []string, today time.Time) (a, b time.Time, ok bool) {
		m, _ := strconv.Atoi(g[2])
		d, _ := strconv.Atoi(g[3])
		return on(g[1], time.Month(m), d, today)
	}},
	{regexp.MustCompile(`(?:^|[^\p{L}\d.])((\d{1,2})\.\s?(\d{1,2})\.(?:\s?(\d{4})|(\d{2})\b)?)`), func(g []string, today time.Time) (a, b time.Time, ok bool) {
		d, _ := strconv.Atoi(g[1])
		m, _ := strconv.Atoi(g[2])
		return on(g[3]+g[4], time.Month(m), d, today)
	}},
	{word(`(\d{1,2})(?:\.|st|nd|rd|th)?\s*(?:of\s+)?` + aMonth + `(?:\s+(\d{4}))?`), func(g []string, today time.Time) (a, b time.Time, ok bool) {
		d, _ := strconv.Atoi(g[1])
		return on(g[3], monthOf(g[2]), d, today)
	}},
	{word(aMonth + `\s+(\d{1,2})(?:st|nd|rd|th)?(?:,?\s+(\d{4}))?`), func(g []string, today time.Time) (a, b time.Time, ok bool) {
		d, _ := strconv.Atoi(g[2])
		return on(g[3], monthOf(g[1]), d, today)
	}},
	{word(`(?:(anfang|mitte|ende|early|mid|beginning of|middle of|end of|the end of)\s+)?` + aMonth + `(?:\s+(\d{4}))?`), func(g []string, today time.Time) (a, b time.Time, ok bool) {
		// "Mai", "Jan" and "May" are people, too: a month alone needs its year, or a word that says it is one (below).
		if g[1] == "" && g[3] == "" {
			return a, b, false
		}
		first, _, ok := on(g[3], monthOf(g[2]), 1, monthStart(today))
		a, b = part(strings.TrimPrefix(g[1], "the "), first)
		return a, b, ok
	}},
	{word(`(?:(anfang|mitte|ende|early|mid|beginning of|middle of|end of|the end of)\s+)(20\d\d)`), func(g []string, _ time.Time) (a, b time.Time, ok bool) {
		y, _ := strconv.Atoi(g[2])
		switch at := strings.TrimPrefix(strings.ToLower(g[1]), "the "); {
		case strings.HasPrefix(at, "m"):
			a = time.Date(y, 6, 1, 0, 0, 0, 0, time.UTC)
			return a, a.AddDate(0, 1, -1), true
		case strings.HasPrefix(at, "en"):
			a, b = part("ende", time.Date(y, 12, 1, 0, 0, 0, 0, time.UTC))
		default:
			a, b = part("anfang", time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC))
		}
		return a, b, true
	}},
	{word(`(?:im|in|bis|until|by|ab|from)\s+(?:zum\s+)?` + aMonth), func(g []string, today time.Time) (a, b time.Time, ok bool) {
		first, _, ok := on("", monthOf(g[1]), 1, monthStart(today))
		return first, first.AddDate(0, 1, -1), ok
	}},
	{word(`(?:(anfang|mitte|ende|early|middle of|end of|the end of)\s+)(?:(?:der|des|dieser|dieses|diesen|the|this)\s+|` + next + `\s+)?(woche|monats?|quartals|jahres|week|month|quarter|year)`), func(g []string, today time.Time) (a, b time.Time, ok bool) {
		n := step(g[2])
		switch two(g[3]) {
		case "wo", "we":
			mon := monday(today).AddDate(0, 0, 7*n)
			if strings.HasPrefix(strings.ToLower(g[1]), "a") {
				return mon, mon.AddDate(0, 0, 1), true
			}
			return mon.AddDate(0, 0, 3), mon.AddDate(0, 0, 4), true
		case "mo":
			a, b = part(strings.TrimPrefix(g[1], "the "), monthStart(today).AddDate(0, n, 0))
		case "qu":
			q := time.Date(today.Year(), (today.Month()-1)/3*3+1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 3*n+2, 0)
			a, b = part("ende", q)
		default:
			a, b = part("ende", time.Date(today.Year()+n, 12, 1, 0, 0, 0, 0, time.UTC))
		}
		return a, b, true
	}},
	{word(`(?:in|for|für)\s+` + aCount + `\s+(tag|tagen|tage|days?|wochen?|weeks?|monate?n?|months?|jahre?n?|years?)`), func(g []string, today time.Time) (a, b time.Time, ok bool) {
		n, err := strconv.Atoi(g[1])
		if err != nil {
			if n = countNo[two(g[1]+" ")]; strings.HasPrefix(strings.ToLower(g[1]), "ein") {
				n = 1
			} else if strings.HasPrefix(strings.ToLower(g[1]), "sieb") || strings.HasPrefix(strings.ToLower(g[1]), "sev") {
				n = 7
			}
		}
		if n == 0 {
			n = 1 // "a week"
		}
		switch two(g[2]) {
		case "ta", "da":
			a = today.AddDate(0, 0, n)
		case "wo", "we":
			a = today.AddDate(0, 0, 7*n)
		case "mo":
			a = later(today, n)
		default:
			a = later(today, 12*n)
		}
		return a, a, true
	}},
	{word(aDay + `\s+(?:in\s+(?:der\s+)?)?` + next + `\s+(?:woche|week)`), func(g []string, today time.Time) (a, b time.Time, ok bool) {
		a = monday(today).AddDate(0, 0, 7*step(g[2])+weekNo[two(g[1])])
		return a, a, true
	}},
	{word(next + `\s+(?:woche|week)\s+(?:am\s+|on\s+)?` + aDay), func(g []string, today time.Time) (a, b time.Time, ok bool) {
		a = monday(today).AddDate(0, 0, 7*step(g[1])+weekNo[two(g[2])])
		return a, a, true
	}},
	{word(next + `\s+(woche|week|monats?|month|jahr|year)`), func(g []string, today time.Time) (a, b time.Time, ok bool) {
		n := step(g[1])
		switch two(g[2]) {
		case "wo", "we":
			a = monday(today).AddDate(0, 0, 7*n)
			return a, a.AddDate(0, 0, 4), true
		case "mo":
			a, b = part("", monthStart(today).AddDate(0, n, 0))
			return a, b, true
		}
		a = time.Date(today.Year()+n, 1, 1, 0, 0, 0, 0, time.UTC)
		return a, a.AddDate(1, 0, -1), true
	}},
	{word(`(?:kw|kalenderwoche)\s*(\d{1,2})`), func(g []string, today time.Time) (a, b time.Time, ok bool) {
		n, _ := strconv.Atoi(g[1])
		at := func(y int) time.Time {
			return monday(time.Date(y, 1, 4, 0, 0, 0, 0, time.UTC)).AddDate(0, 0, 7*(n-1))
		}
		if a = at(today.Year()); a.AddDate(0, 0, 6).Before(today) {
			a = at(today.Year() + 1)
		}
		return a, a.AddDate(0, 0, 4), n > 0 && n < 54
	}},
	{word(`(?:` + next + `\s+)?` + aDay), func(g []string, today time.Time) (a, b time.Time, ok bool) {
		n := (weekNo[two(g[2])] - (int(today.Weekday())+6)%7 + 7) % 7
		if n == 0 {
			n = 7
		}
		if step(g[1]) < 0 {
			n -= 7
		} else if step(g[1]) > 1 {
			n += 7
		}
		a = today.AddDate(0, 0, n)
		return a, a, true
	}},
	// "zum 15.", but not "am 2. Termin": what follows is no thing with a number.
	{regexp.MustCompile(`(?:^|[^\p{L}\d])((?:[Aa]b dem|[Bb]is zum|[Zz]um|[Vv]om|[Aa]m|[Dd]en|[Oo]n the|[Bb]y the) (\d{1,2})(?:\.|st|nd|rd|th))(\s*$|[,;!?)]|\s+[\p{Ll}\d(][\p{Ll}]*)`), func(g []string, today time.Time) (a, b time.Time, ok bool) {
		if slices.Contains([]string{"bis", "to", "und", "and", "oder", "or"}, strings.TrimSpace(g[2])) {
			return a, b, false // "vom 8. bis 12. März": its month stands behind the other one
		}
		n, _ := strconv.Atoi(g[1])
		for i := range 62 {
			if a = today.AddDate(0, 0, i); a.Day() == n {
				return a, a, true
			}
		}
		return a, a, false
	}},
	{word(`ab sofort|ab jetzt|sofort|from now on|right away|immediately`), func(_ []string, today time.Time) (a, b time.Time, ok bool) { return today, today, true }},
	{word(`(?:the\s+)?day after tomorrow|übermorgen|vorgestern|gestern|yesterday|heute|today|(?:guten\s+|good\s+|am\s+)?morgen|tomorrow`), func(g []string, today time.Time) (a, b time.Time, ok bool) {
		n, ok := map[string]int{"übermorgen": 2, "vorgestern": -2, "gestern": -1, "yesterday": -1, "heute": 0, "today": 0, "morgen": 1, "tomorrow": 1}[strings.ToLower(g[0])]
		if strings.Contains(strings.ToLower(g[0]), "after") {
			n, ok = 2, true
		}
		a = today.AddDate(0, 0, n)
		return a, a, ok // "am Morgen" and "Guten Morgen" are no day
	}},
}

var (
	weekly   = regexp.MustCompile(`(?i)` + aDay)
	monthly  = regexp.MustCompile(`(?i)` + aMonth + `|\d\.\s?\d`)
	numbered = regexp.MustCompile(`(?i)^[\p{L} ]+ \d{1,2}(?:\.|st|nd|rd|th)$`)
)

func monthStart(t time.Time) time.Time { return t.AddDate(0, 0, 1-t.Day()) }

// later is some months on, on the last day where the month is too short.
func later(t time.Time, months int) time.Time {
	m := monthStart(t).AddDate(0, months, 0)
	return m.AddDate(0, 0, min(t.Day(), m.AddDate(0, 1, -1).Day())-1)
}

// Days are the days, weeks and months in a text, in its order. A day without a year is the next one there is.
func Days(s string, today time.Time) []Span { return days(s, today, false) }

// Past are Days in a sentence about what was: "on Monday" is the last one there was, and so is "3 March".
func Past(s string, today time.Time) []Span { return days(s, today, true) }

func days(s string, today time.Time, past bool) (l []Span) {
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	for _, r := range rules {
		each(r.re, s, func(g []string, from, to int) {
			if slices.ContainsFunc(l, func(d Span) bool { return d.at < to && from < d.at+len(d.Quote) }) {
				return
			}
			if a, b, ok := r.f(g, today); ok {
				if q := s[from:to]; past && a.After(today) && !named.MatchString(q) {
					if numbered.MatchString(q) { // "am 15." is the last 15th
						for d := a.Day(); a.After(today) || a.Day() != d; {
							a = a.AddDate(0, 0, -1)
						}
						b = a
					} else if back := a.AddDate(0, 0, -7); !monthly.MatchString(q) && weekly.MatchString(q) {
						a, b = back, b.AddDate(0, 0, -7)
					} else if monthly.MatchString(q) {
						whole := b.AddDate(0, 0, 1).Day() == 1
						if a, b = a.AddDate(-1, 0, 0), b.AddDate(-1, 0, 0); whole { // the end of February
							b = monthStart(a).AddDate(0, 1, -1)
						}
					}
				}
				l = append(l, Span{First: a.Format(time.DateOnly), Last: b.Format(time.DateOnly), Quote: s[from:to], at: from})
			}
		})
	}
	slices.SortFunc(l, func(a, b Span) int { return a.at - b.at })
	return l
}

// Until is a day something is due by, for Field.As: the last one they meant. "End of March" is the 31st.
func Until(said string, today time.Time) (any, bool) {
	if l := Days(said, today); len(l) > 0 {
		return l[0].Last, true
	}
	return nil, false
}

// From is a day something begins, for Field.As: the first one they meant.
func From(said string, today time.Time) (any, bool) {
	if l := Days(said, today); len(l) > 0 {
		return l[0].First, true
	}
	return nil, false
}

// Cents is an amount, for Field.As.
func Cents(said string, _ time.Time) (any, bool) {
	if l := Euros(said); len(l) > 0 {
		return l[0].Cents, true
	}
	return nil, false
}

// Hours are a time of the day, or from one to another: "8 bis 16:30 Uhr". To is empty where only one was said.
type Hours struct {
	From, To string // 08:00
	Quote    string
	at       int
}

// Where is the byte the quote begins at.
func (h Hours) Where() int { return h.at }

// Length is how long something takes.
type Length struct {
	Minutes int
	Quote   string
	at      int
}

// Where is the byte the quote begins at: what stands after it says what it is.
func (l Length) Where() int { return l.at }

// Percent is a share, as they said it: 5, or 2.5.
type Percent struct {
	Value float64
	Quote string
	at    int
}

// Where is the byte the quote begins at.
func (p Percent) Where() int { return p.at }

const aTime = `([01]?\d|2[0-4])(?:[:.]([0-5]\d))?(?:\s*(?:uhr|h|o'clock))?(?:\s*(am|pm))?`

var (
	// "8 bis halb 5": one of the two is said by its half.
	toHalf  = word(`(?:(?:von|zwischen)\s+)?` + aTime + `\s*(?:bis|und|-|–)\s*halb\s+(1[0-2]|[1-9])(?:\s*uhr)?`)
	bareTo  = regexp.MustCompile(`(?i)^(?:von|from|zwischen|between)\s`)
	fromTo  = word(`(?:(?:von|from|zwischen|between)\s+)?` + aTime + `\s*(?:bis|to|till|until|und|and|-|–)\s*` + aTime)
	oneTime = word(`(?:(?:um|at|ab|from|gegen|around)\s+)?` + aTime)
	isTime  = regexp.MustCompile(`(?i)uhr|o'clock|\d\s*(?:am|pm|h)\b|\d:\d\d`)
	// "Thursday at 10", with nothing after it that one could count: "um 10 bei ihnen", but "um 10 Kilo".
	atNumber = regexp.MustCompile(`(?i)^(?:um|at|gegen|around)\s+\d{1,2}$`)
	noCount  = regexp.MustCompile(`(?i)^\s*(?:$|[,;!?|]|\.(?:\s|$)|(?:bei|beim|mit|in|im|am|zu|zum|zur|vor|dort|hier|und|oder|per|with|at|on|by|and|or|there|here|for|für)(?:\s|$))`)
	halfTo   = word(`(?:(?:um|gegen|ab)\s+)?halb\s+(1[0-2]|[1-9])(?:\s*uhr)?`)
	aLength  = word(`(?:(?:eine[rn]?|a)\s+)?(\d{1,3}(?:[.,]\d{1,2})?|eine[nr]?|an?|one|eineinhalb|anderthalb|zweieinhalb|dreieinhalb|dreiviertel|viertel|zwei|two|drei|three|vier|four|fünf|five|sechs|six|sieben|seven|acht|eight|neun|nine|zehn|ten|halbe[n]?|half an)\s*(stunden?|std\.?|hours?|hrs?|h|minuten?|min\.?|minutes?|mins?)(?:\s*(?:und|and)?\s*(\d{1,2})\s*(?:minuten?|min\.?|minutes?|mins?))?`)
	aShare   = word(`(\d{1,3}(?:[.,]\d{1,2})?)\s*(?:%|prozent|percent)`)
)

var howMany = map[string]float64{
	"eine": 1, "einer": 1, "einen": 1, "a": 1, "an": 1, "one": 1, "zwei": 2, "two": 2, "drei": 3, "three": 3, "vier": 4, "four": 4, "fünf": 5, "five": 5,
	"sechs": 6, "six": 6, "sieben": 7, "seven": 7, "acht": 8, "eight": 8, "neun": 9, "nine": 9, "zehn": 10, "ten": 10,
	"viertel": 0.25, "halbe": 0.5, "halben": 0.5, "half an": 0.5, "dreiviertel": 0.75, "eineinhalb": 1.5, "anderthalb": 1.5, "zweieinhalb": 2.5, "dreieinhalb": 3.5,
}

func clock(h, m, half string) string {
	n, _ := strconv.Atoi(h)
	if half = strings.ToLower(half); half == "pm" && n < 12 {
		n += 12
	} else if half == "am" && n == 12 {
		n = 0
	}
	k, _ := strconv.Atoi(m)
	return time.Date(0, 1, 1, n%24, k, 0, 0, time.UTC).Format("15:04")
}

// Times are the times of the day in a text. A bare number is none: one of the two needs its "Uhr", its minutes,
// or an "um" before it and nothing after it that one could count.
func Times(s string) (l []Hours) {
	taken := func(from, to int) bool {
		return slices.ContainsFunc(l, func(h Hours) bool { return h.at < to && from < h.at+len(h.Quote) })
	}
	each(toHalf, s, func(g []string, from, to int) {
		a, _ := strconv.Atoi(g[1])
		b, _ := strconv.Atoi(g[4])
		if b--; b < a { // from 8 to half past 4 is until the afternoon
			b += 12
		}
		l = append(l, Hours{From: clock(g[1], g[2], g[3]), To: clock(strconv.Itoa(b), "30", ""), Quote: s[from:to], at: from})
	})
	each(halfTo, s, func(g []string, from, to int) {
		if taken(from, to) {
			return
		}
		n, _ := strconv.Atoi(g[1])
		l = append(l, Hours{From: clock(strconv.Itoa((n+11)%12), "30", ""), Quote: s[from:to], at: from})
	})
	each(fromTo, s, func(g []string, from, to int) {
		if q := s[from:to]; !taken(from, to) && (isTime.MatchString(q) || bareTo.MatchString(q) && noCount.MatchString(s[to:])) {
			a, _ := strconv.Atoi(g[1])
			switch b, _ := strconv.Atoi(g[4]); {
			case g[3] == "" && g[6] != "" && a < b: // "2 to 5 pm", but "9 to 5 pm"
				g[3] = g[6]
			case g[3]+g[6] == "" && len(g[4]) == 1 && b < a && a < b+12: // "8 bis 5" is until the afternoon
				g[4] = strconv.Itoa(b + 12)
			}
			l = append(l, Hours{From: clock(g[1], g[2], g[3]), To: clock(g[4], g[5], g[6]), Quote: q, at: from})
		}
	})
	each(oneTime, s, func(g []string, from, to int) {
		if q := s[from:to]; (isTime.MatchString(q) || atNumber.MatchString(q) && noCount.MatchString(s[to:])) && !taken(from, to) {
			l = append(l, Hours{From: clock(g[1], g[2], g[3]), Quote: q, at: from})
		}
	})
	slices.SortFunc(l, func(a, b Hours) int { return a.at - b.at })
	return l
}

// Lengths are how long something takes: "3,5 Stunden", "45 Minuten", "1 Stunde 30 Minuten".
func Lengths(s string) (l []Length) {
	each(aLength, s, func(g []string, from, to int) {
		n, err := strconv.ParseFloat(strings.Replace(g[1], ",", ".", 1), 64)
		if err != nil {
			n = howMany[strings.ToLower(g[1])]
		}
		if !strings.HasPrefix(strings.ToLower(g[2]), "m") {
			n *= 60
		}
		more, _ := strconv.Atoi(g[3])
		l = append(l, Length{Minutes: int(n+0.5) + more, Quote: s[from:to], at: from})
	})
	return l
}

// Percents are the shares in a text.
func Percents(s string) (l []Percent) {
	each(aShare, s, func(g []string, from, _ int) {
		n, err := strconv.ParseFloat(strings.Replace(g[1], ",", ".", 1), 64)
		if err == nil {
			l = append(l, Percent{Value: n, Quote: g[0], at: from})
		}
	})
	return l
}
