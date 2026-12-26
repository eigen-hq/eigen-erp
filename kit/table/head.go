package table

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Kind is what the values of a column are.
type Kind string

const (
	Words  Kind = "words"
	Mail   Kind = "mail"
	Phone  Kind = "phone"
	Number Kind = "number"
	Money  Kind = "money"
	Day    Kind = "day"
	Since  Kind = "since" // a day of which people often know only the year or the month: its first one counts
	Web    Kind = "web"
	YesNo  Kind = "yes/no"
)

// Column is one the app wants.
type Column struct {
	// Field is the app's name for it.
	Field string
	// Names are how lists call it, in German and English. Capitals, accents, signs, numbers and units
	// do not matter: "email" is also E-Mail-Adresse, E-Mail 2 and E-mail 1 - Value.
	Names []string
	Kind  Kind
	// Join puts what several columns say into one value, in the order of Names: " " makes a name of
	// first and last name, a street of street and house number. Empty: the first one with a value counts.
	Join string
}

type Columns []Column

// Head is which column of a table is what.
type Head struct {
	// Row is the one with the names, -1 when the table has none.
	Row int
	// Of are the columns of a field, the best one first.
	Of map[string][]int
	// Strange are the columns with values nothing here understood.
	Strange []int
	// Seen are fields found by what the values look like, not by a name.
	Seen []string
}

// Head finds the row that names the columns, also below a title, and which column is which: by its
// name, then by its values where only one column can be it. Read does this by itself; an app that
// knows more, such as from a model, changes the answer and passes it to With.
func (t Table) Head(cols Columns) Head {
	names := cols.names()
	h, first := Head{Row: -1, Of: map[string][]int{}}, true
	for i, r := range t.Rows[:min(len(t.Rows), 20)] {
		type hit struct {
			spot
			loose, col int
		}
		var hits []hit
		fields, cells := map[int]bool{}, 0
		short := common(r)
		for j, c := range r {
			if c != "" {
				cells++
			}
			if s, loose, ok := meant(c, short[j], names); ok {
				hits, fields[s.field] = append(hits, hit{s, loose, j}), true
			}
		}
		// One name alone may be a word in a title, unless the list begins with it.
		if n := len(fields); n > len(h.Of) && (n > 1 || first && cells > 1 && hits[0].loose == 0) {
			slices.SortFunc(hits, func(a, b hit) int {
				return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(a.loose, b.loose), cmp.Compare(a.col, b.col))
			})
			h = Head{Row: i, Of: map[string][]int{}}
			for _, x := range hits {
				f := cols[x.field].Field
				h.Of[f] = append(h.Of[f], x.col)
			}
		}
		first = first && cells < 2
	}
	known, filled := map[int]bool{}, map[int]bool{}
	for _, js := range h.Of {
		for _, j := range js {
			known[j] = true
		}
	}
	for _, r := range t.Rows[h.Row+1:] {
		for j, c := range r {
			if c != "" && !known[j] {
				filled[j] = true
			}
		}
	}
	for j := range filled {
		h.Strange = append(h.Strange, j)
	}
	slices.Sort(h.Strange)
	t.look(&h, cols)
	return h
}

// Flat makes one row of names of two: where "Contact" stands over "Name", "Phone" and "Mail", as cells
// joined in a spreadsheet, the lower row becomes Contact Name, Contact Phone and Contact Mail.
func (t Table) Flat(cols Columns) Table {
	names := cols.names()
	h := t.Head(cols)
	for _, i := range []int{h.Row, h.Row - 1} {
		if i < 0 || i+1 >= len(t.Rows) {
			continue
		}
		if one, ok := stacked(t.Rows[i], t.Rows[i+1], names); ok {
			t.Rows = slices.Clone(t.Rows)
			t.Rows[i], t.Rows[i+1] = make([]string, len(t.Rows[i])), one
			return t
		}
	}
	return t
}

var fullYear = regexp.MustCompile(`^(?:19|20)\d\d(?:$|\s*\()`)

// stacked puts two rows of names together. ok is false where they are no such rows: each cell of the lower
// one has to stand below a name that reaches over several columns, and both have names one knows. A title
// over the whole table is none.
func stacked(top, low []string, names map[string]spot) (out []string, ok bool) {
	at := func(r []string, j int) string {
		if j < len(r) {
			return strings.TrimSpace(r[j])
		}
		return ""
	}
	over, below, ups, known, above := "", 0, 0, false, false
	for j := range max(len(top), len(low)) {
		up, down := at(top, j), at(low, j)
		if up != "" {
			over = up
			ups++
			if _, _, ok := match(up, names); ok {
				above = true
			}
		}
		if down == "" {
			out = append(out, up)
			continue
		}
		if up != "" && at(top, j+1) != "" || over == "" || len(down) > 30 || strings.ContainsAny(down, "0123456789@") && !fullYear.MatchString(down) {
			return nil, false
		}
		if up == "" {
			below++
		}
		name := over + " " + down
		_, _, whole := match(name, names)
		if _, _, alone := match(down, names); alone {
			if known = true; !whole {
				name = down
			}
		}
		out = append(out, name)
	}
	return out, below > 0 && known && above && ups > 1
}

// look finds a missing column by its values: one full of mail addresses is the mail. Only kinds one
// can tell by sight, and only where one column can be it: a day may be any day.
func (t Table) look(h *Head, cols Columns) {
	for _, kind := range []Kind{Mail, Web, Phone} {
		missing := []string{}
		for _, c := range cols {
			if c.Kind == kind && h.Of[c.Field] == nil {
				missing = append(missing, c.Field)
			}
		}
		can := []int{}
		for _, j := range h.Strange {
			n, fit, all := 0, 0, map[string]bool{}
			for _, r := range t.Rows[h.Row+1:] {
				if n == 200 {
					break
				}
				if j < len(r) && !nothing(r[j]) {
					n++
					all[r[j]] = true
					if looks(kind, r[j]) {
						fit++
					}
				}
			}
			// The same few over and over are who looks after them, not theirs.
			if n > 0 && fit*5 >= n*4 && len(all)*2 > n {
				can = append(can, j)
			}
		}
		if len(missing) == 1 && len(can) == 1 {
			h.Of[missing[0]] = can
			h.Seen = append(h.Seen, missing[0])
			h.Strange = slices.DeleteFunc(h.Strange, func(j int) bool { return j == can[0] })
		}
	}
}

func looks(k Kind, v string) bool {
	switch k {
	case Mail:
		return len(mails(v)) > 0
	case Web:
		return isWeb(v) && !strings.Contains(v, "@")
	}
	_, day := WritingOf(nil, "de").Day(v)
	return !day && phoneLook.MatchString(v)
}

var phoneLook = regexp.MustCompile(`^(?:\+|\(?0)[\d\s()/.-]*[\s()/.-][\d\s()/.-]*\d$|^\+\d{7,}$`)

// spot is a name in the app's columns: the first name of a field is its best.
type spot struct{ field, rank int }

func (cols Columns) names() map[string]spot {
	names := map[string]spot{}
	for i, c := range cols {
		for j, n := range c.Names {
			if k := heading(n); k != "" {
				if _, ok := names[k]; !ok {
					names[k] = spot{i, j}
				}
			}
		}
	}
	return names
}

var (
	inBrackets = regexp.MustCompile(`\(([^)]*)\)|\[([^\]]*)\]`)
	units      = regexp.MustCompile(`(?i)\s+in\s+\S+\s*$|[€$£%*:]|\b(?:EUR|USD|CHF|GBP|Euro)\b`)
	numbers    = regexp.MustCompile(`\d+`)
	// asides say which of several it is, never what.
	asides = " value wert work arbeit business geschaeftlich dienstlich firma buero office home privat private personal mobil mobile other andere sonstige alternativ weitere main haupt primary "
)

// match finds what a column's name means, from the exact name to what is left of it without
// brackets and units, numbers, and words such as "work". loose says how far it had to go.
func match(cell string, names map[string]spot) (s spot, loose int, ok bool) {
	if cell == "" || len(cell) > 80 {
		return s, 0, false
	}
	bare := units.ReplaceAllString(inBrackets.ReplaceAllString(cell, " "), " ")
	single := numbers.ReplaceAllString(bare, " ")
	short := aside(single)
	for i, w := range []string{cell, bare, single, short} {
		if s, ok = names[heading(w)]; ok {
			if n := numbers.FindString(bare); i > 1 && len(n) == 1 && n > "1" { // Name 2 comes after Name 1, whatever else it is called
				s.rank += 1000 * int(n[0]-'0')
			}
			return s, i, true
		}
	}
	if g := inBrackets.FindStringSubmatch(cell); g != nil && Fold(short) == "" { // Geschäftlich (E-Mail)
		s, ok = names[heading(g[1]+g[2])]
		return s, 4, ok
	}
	return s, 0, false
}

// meant is match for a name that may begin with what the row is about, "Deal - Title". The whole name
// says more than its end: a title alone is Dr.
func meant(cell, short string, names map[string]spot) (spot, int, bool) {
	s, loose, ok := match(cell, names)
	if short == cell {
		return s, loose, ok
	}
	if s2, loose2, ok2 := match(short, names); ok2 && (!ok || loose2 < loose) {
		return s2, loose2, true
	}
	return s, loose, ok
}

func aside(s string) string {
	var out []string
	for _, w := range strings.Fields(s) {
		if f := Fold(w); f != "" && !strings.Contains(asides, " "+f+" ") {
			out = append(out, w)
		}
	}
	return strings.Join(out, " ")
}

// common drops what names begin with to say whose they are, such as "Person - ". An export may mix
// them, and a number in it counts instead: "Phone 1 - Value".
func common(row []string) []string {
	n := map[string]int{}
	for _, c := range row {
		if p, _, ok := strings.Cut(c, " - "); ok && !strings.ContainsAny(p, "0123456789") {
			n[p]++
		}
	}
	out := slices.Clone(row)
	for i, c := range row {
		if p, rest, ok := strings.Cut(c, " - "); ok && n[p] > 2 {
			out[i] = rest
		}
	}
	return out
}

// Titles are the names of the columns in a row, without what they begin with again and again.
func (t Table) Titles(row int) []string {
	if row < 0 || row >= len(t.Rows) {
		return nil
	}
	return common(t.Rows[row])
}

var (
	umlauts = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "ø", "o", "ł", "l", "ı", "i", "æ", "ae", "œ", "oe")
	same    = strings.NewReplacer("emailadresse", "mail", "emailaddress", "mail", "mailadresse", "mail", "mailaddress", "mail", "email", "mail")
	brief   = map[string]string{"str": "strasse", "tel": "telefon", "nr": "nummer", "no": "number"}
)

// Fold makes two ways to write a word the same: small, without accents, blanks and signs. "Müller
// GmbH" and "MUELLER G.m.b.H." are both muellergmbh.
func Fold(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, norm.NFD.String(umlauts.Replace(norm.NFC.String(strings.ToLower(s)))))
}

// heading is a column's name folded, with the ways to write mail, number and street made one.
func heading(s string) string {
	f := same.Replace(Fold(s))
	if w := brief[f]; w != "" {
		return w
	}
	if w, ok := strings.CutSuffix(f, "nr"); ok {
		return w + "nummer"
	}
	return f
}
