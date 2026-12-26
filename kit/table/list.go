package table

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/words"
)

// List is a table understood.
type List struct {
	// Sheet is the one it stands in, Others are sheets left aside that hold such a list too.
	Sheet  string
	Others []string
	Head   Head
	Rows   []Row
	// Strange are the columns nothing here understood, as the file calls them.
	Strange []string
	// Notes say how a value was read that could mean something else, for the person to look at.
	Notes []words.T
}

// Row is one line of a list. Its values are read by the app's fields.
type Row struct {
	// Line is where it stands in the file, from 1.
	Line int
	// Unclear are the values that could not be read. They count as not there.
	Unclear []Unclear

	at int
	l  *reading
}

// Unclear is a value nobody could read: "bald" in a column of days.
type Unclear struct {
	Field  string `json:"field"`
	Column string `json:"column" jsonschema:"what the file calls the column"`
	Said   string `json:"said" jsonschema:"what stands there"`
}

type reading struct {
	t      Table
	of     map[string][]int
	kinds  map[string]Column
	writes map[int]Writing
	ranks  map[int]int // which of the field's names a column goes by, where columns are joined
}

// Read finds the app's columns and reads the rows below them, from the sheet where most of them are.
// lang decides what the list leaves open.
func (t Table) Read(cols Columns, lang string) List {
	sheets := append([]Table{t}, t.More...)
	heads, best := make([]Head, len(sheets)), 0
	for i, s := range sheets {
		s = s.Flat(cols)
		sheets[i] = s
		if heads[i] = s.Head(cols); len(heads[i].Of) > len(heads[best].Of) {
			best = i
		}
	}
	l := sheets[best].With(heads[best], cols, lang)
	for i, s := range sheets {
		if i != best && len(heads[i].Of) > 1 && len(s.Rows) > heads[i].Row+1 {
			l.Others = append(l.Others, s.Name)
		}
	}
	return l
}

// With reads the rows by a head the app knows or changed.
func (t Table) With(h Head, cols Columns, lang string) List {
	l := List{Sheet: t.Name, Head: h}
	r := &reading{t: t, of: h.Of, kinds: map[string]Column{}, writes: map[int]Writing{}, ranks: map[int]int{}}
	for _, j := range h.Strange {
		l.Strange = append(l.Strange, r.name(h, j))
	}
	for _, c := range cols {
		r.kinds[c.Field] = c
		if slices.Contains(h.Seen, c.Field) && len(h.Of[c.Field]) > 0 {
			l.Notes = append(l.Notes, sight(c.Kind, r.name(h, h.Of[c.Field][0])))
		}
		if c.Join != "" && h.Row >= 0 {
			names, head := Columns{c}.names(), common(t.Rows[h.Row])
			for _, j := range h.Of[c.Field] {
				r.ranks[j] = -1 - j
				if j < len(head) {
					if s, _, ok := meant(t.Rows[h.Row][j], head[j], names); ok {
						r.ranks[j] = s.rank
					}
				}
			}
		}
		if c.Kind != Number && c.Kind != Money && c.Kind != Day && c.Kind != Since {
			continue
		}
		for _, j := range h.Of[c.Field] {
			var vs, all []string
			for i := h.Row + 1; i < len(t.Rows); i++ {
				if v := r.cell(i, j); v != "" {
					if all = append(all, v); !r.real(i, j) {
						vs = append(vs, v)
					}
				}
			}
			w, number, day := writing(vs, lang, c.Kind)
			r.writes[j] = w
			days := c.Kind == Day || c.Kind == Since
			if n, ok := w.Number(number); ok && !days {
				l.Notes = append(l.Notes, asNumber(r.name(h, j), number, n))
			}
			if d, ok := w.Day(day); ok && days {
				l.Notes = append(l.Notes, asDay(r.name(h, j), day, d))
			}
			if said, d, ok := w.roughest(all); ok && c.Kind == Since {
				l.Notes = append(l.Notes, asSince(r.name(h, j), said, d))
			}
		}
	}
	for i := h.Row + 1; i < len(t.Rows); i++ {
		if h.Row >= 0 && slices.Equal(t.Rows[i], t.Rows[h.Row]) { // printed again on the next page
			continue
		}
		x, some := Row{Line: i + 1, at: i, l: r}, false
		if i < len(t.lines) {
			x.Line = t.lines[i]
		}
		for _, c := range cols {
			said, j := "", 0
			for _, k := range h.Of[c.Field] {
				if v := r.cell(i, k); v != "" {
					some = true
					if said == "" {
						said, j = v, k
					}
				}
			}
			if said != "" && !x.can(c) {
				x.Unclear = append(x.Unclear, Unclear{c.Field, r.name(h, j), said})
			}
		}
		if some {
			l.Rows = append(l.Rows, x)
		}
	}
	return l
}

func (r *reading) name(h Head, j int) string {
	if h.Row >= 0 && j < len(r.t.Rows[h.Row]) && r.t.Rows[h.Row][j] != "" {
		return r.t.Rows[h.Row][j]
	}
	return letters(j)
}

func (r *reading) cell(i, j int) string {
	if j >= len(r.t.Rows[i]) || nothing(r.t.Rows[i][j]) {
		return ""
	}
	return r.t.Rows[i][j]
}

func (r *reading) real(i, j int) bool {
	return i < len(r.t.real) && j < len(r.t.real[i]) && r.t.real[i][j]
}

func (x Row) can(c Column) (ok bool) {
	switch c.Kind {
	case Number:
		_, ok = x.Number(c.Field)
	case Money:
		_, ok = x.Cents(c.Field)
	case Day, Since:
		_, ok = x.Day(c.Field)
	case YesNo:
		_, ok = x.YesNo(c.Field)
	default:
		ok = len(x.All(c.Field)) > 0
	}
	return ok
}

// Cells are all values of the line as they stand there, also in columns nothing here understood.
func (x Row) Cells() []string {
	var out []string
	for j := range x.l.t.Rows[x.at] {
		if v := x.l.cell(x.at, j); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// All are the values of a field, from all its columns, each once: every mail address, every number.
func (x Row) All(field string) []string {
	var out []string
	for _, j := range x.l.of[field] {
		v := x.l.cell(x.at, j)
		if v == "" {
			continue
		}
		vs := []string{v}
		switch x.l.kinds[field].Kind {
		case Mail:
			vs = mails(v)
		case Phone:
			vs = phones(v)
		case Web:
			if !isWeb(v) {
				vs = nil
			}
		}
		for _, v := range vs {
			if !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
	}
	return out
}

// Text is a field's value as words: the first one there is, or all its columns joined.
func (x Row) Text(field string) string {
	c := x.l.kinds[field]
	if c.Join == "" || c.Kind != Words && c.Kind != "" {
		if all := x.All(field); len(all) > 0 {
			return all[0]
		}
		return ""
	}
	// Each name counts once: a street for the bill and one for the goods are not one address.
	var vs []string
	had := map[int]bool{}
	for _, j := range x.l.of[field] {
		if v := x.l.cell(x.at, j); v != "" && !had[x.l.ranks[j]] {
			had[x.l.ranks[j]] = true
			vs = append(vs, v)
		}
	}
	// "Tom Brandt" beside "Tom" and "Brandt" says it all.
	out := vs[:0:0]
	for i, v := range vs {
		said := slices.ContainsFunc(vs[:i], func(o string) bool { return within(v, o) }) ||
			slices.ContainsFunc(vs[i+1:], func(o string) bool { return within(v, o) && !within(o, v) })
		if !said {
			out = append(out, v)
		}
	}
	return strings.Join(out, c.Join)
}

func within(v, o string) bool {
	return strings.Contains(" "+strings.ToLower(o)+" ", " "+strings.ToLower(v)+" ")
}

// first goes through a field's columns to the first value that can be read.
func first[T any](x Row, field string, read func(v string, real bool, w Writing) (T, bool)) (T, bool) {
	for _, j := range x.l.of[field] {
		if v := x.l.cell(x.at, j); v != "" {
			if out, ok := read(v, x.l.real(x.at, j), x.l.writes[j]); ok {
				return out, true
			}
		}
	}
	var none T
	return none, false
}

// Number is a field's value; ok is false when there is none or it cannot be read.
func (x Row) Number(field string) (n float64, ok bool) {
	return first(x, field, func(v string, real bool, w Writing) (float64, bool) {
		if real {
			n, err := strconv.ParseFloat(v, 64)
			return n, err == nil
		}
		return w.Number(v)
	})
}

// Cents is an amount in whole cents, whatever its currency.
func (x Row) Cents(field string) (n int64, ok bool) {
	return first(x, field, func(v string, real bool, w Writing) (int64, bool) {
		if real {
			return cents(v)
		}
		return w.Cents(v)
	})
}

// Day is a day as 2026-03-31.
func (x Row) Day(field string) (day string, ok bool) {
	return first(x, field, func(v string, _ bool, w Writing) (string, bool) {
		if day, ok := w.Day(v); ok || x.l.kinds[field].Kind != Since {
			return day, ok
		}
		return rough(v)
	})
}

// YesNo is what a field says to a question.
func (x Row) YesNo(field string) (yes, ok bool) {
	return first(x, field, func(v string, _ bool, _ Writing) (bool, bool) { return YesOrNo(v) })
}

func asNumber(column, said string, n float64) words.T {
	en := strconv.FormatFloat(n, 'f', -1, 64)
	return words.T{
		De: "In „" + column + "“ habe ich " + said + " als " + strings.Replace(en, ".", ",", 1) + " gelesen. Aus der Spalte allein geht es nicht hervor.",
		En: "In \"" + column + "\" I read " + said + " as " + en + ". The column alone does not say.",
	}
}

func asDay(column, said, day string) words.T {
	t, _ := time.Parse(time.DateOnly, day)
	return words.T{
		De: "In „" + column + "“ habe ich " + said + " als " + t.Format("2.1.2006") + " gelesen, also den Tag vor dem Monat.",
		En: "In \"" + column + "\" I read " + said + " as " + t.Format("2 January 2006") + ", the day before the month.",
	}
}

func asSince(column, said, day string) words.T {
	t, _ := time.Parse(time.DateOnly, day)
	return words.T{
		De: "In „" + column + "“ steht nicht überall ein Tag. " + said + " habe ich als " + t.Format("2.1.2006") + " genommen.",
		En: "\"" + column + "\" does not always name a day. I took " + said + " as " + t.Format("2 January 2006") + ".",
	}
}

func sight(k Kind, column string) words.T {
	what := map[Kind]words.T{Mail: {De: "Mailadressen", En: "mail addresses"}, Web: {De: "Webadressen", En: "web addresses"}, Phone: {De: "Telefonnummern", En: "phone numbers"}}[k]
	return words.T{
		De: "In „" + column + "“ stehen " + what.De + ", also habe ich die Spalte so genommen.",
		En: "\"" + column + "\" holds " + what.En + ", so I took the column as that.",
	}
}
