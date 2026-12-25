// Package audit writes data the way the tax office reads it: tables as text, and an index.xml that
// says which columns they have and how they belong together. That is the "Beschreibungsstandard für
// die Datenträgerüberlassung", which auditors' programs such as IDEA import. The tables open in any
// spreadsheet as well.
package audit

import (
	"bufio"
	_ "embed"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// Kind is what a column holds.
type Kind int

const (
	Text Kind = iota
	// Day is given as 2026-03-31.
	Day
	Whole
	// Money and rates are given in hundredths, quantities in thousandths, all of them as int64.
	Money
	Fine
)

// Column of a table. Names are words without spaces, which every program takes.
type Column struct {
	Name, About string
	Kind        Kind
	// Key columns come first and tell the rows apart.
	Key bool
	// Of names the table whose key stands here.
	Of string
}

// Table is one file.
type Table struct {
	File, Name, About string
	Columns           []Column
}

// Set is everything handed over at once.
type Set struct {
	Company, Place, Comment, Name string
	Tables                        []Table
}

// DTDFile is the name the standard gives to the file index.xml is checked with.
const DTDFile = "gdpdu-01-08-2002.dtd"

// DTD describes the elements Index uses. It is written for this app: the publisher's own file may not
// be passed on without its permission.
//
//go:embed gdpdu.dtd
var DTD []byte

// Index writes the index.xml. The order of the elements is binding.
func (s Set) Index(to io.Writer) error {
	w := bufio.NewWriter(to)
	el := func(depth int, name, text string) {
		fmt.Fprintf(w, "%s<%s>", strings.Repeat("  ", depth), name)
		_ = xml.EscapeText(w, []byte(text))
		fmt.Fprintf(w, "</%s>\n", name)
	}
	fmt.Fprintf(w, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!DOCTYPE DataSet SYSTEM %q>\n<DataSet>\n", DTDFile)
	el(1, "Version", "1.0")
	fmt.Fprint(w, "  <DataSupplier>\n")
	el(2, "Name", s.Company)
	el(2, "Location", s.Place)
	el(2, "Comment", s.Comment)
	fmt.Fprint(w, "  </DataSupplier>\n  <Media>\n")
	el(2, "Name", s.Name)
	for _, t := range s.Tables {
		fmt.Fprint(w, "    <Table>\n")
		el(3, "URL", t.File)
		el(3, "Name", t.Name)
		el(3, "Description", t.About)
		fmt.Fprint(w, "      <UTF8/>\n")
		el(3, "DecimalSymbol", ",")
		el(3, "DigitGroupingSymbol", ".")
		fmt.Fprint(w, "      <Range><From>2</From></Range>\n      <VariableLength>\n") // the first line holds the names
		el(4, "ColumnDelimiter", ";")
		el(4, "RecordDelimiter", "\r\n")
		el(4, "TextEncapsulator", `"`)
		for _, c := range t.Columns {
			tag := "VariableColumn"
			if c.Key {
				tag = "VariablePrimaryKey"
			}
			fmt.Fprintf(w, "        <%s>\n", tag)
			el(5, "Name", c.Name)
			if c.About != "" {
				el(5, "Description", c.About)
			}
			fmt.Fprintf(w, "          %s\n        </%s>\n", map[Kind]string{Text: "<AlphaNumeric/>", Day: "<Date><Format>DD.MM.YYYY</Format></Date>", Whole: "<Numeric/>",
				Money: "<Numeric><Accuracy>2</Accuracy></Numeric>", Fine: "<Numeric><Accuracy>3</Accuracy></Numeric>"}[c.Kind], tag)
		}
		for _, c := range t.Columns {
			if c.Of != "" {
				fmt.Fprint(w, "        <ForeignKey>\n")
				el(5, "Name", c.Name)
				el(5, "References", c.Of)
				fmt.Fprint(w, "        </ForeignKey>\n")
			}
		}
		fmt.Fprint(w, "      </VariableLength>\n    </Table>\n")
	}
	fmt.Fprint(w, "  </Media>\n</DataSet>\n")
	return w.Flush()
}

// Rows writes one table, row by row.
type Rows struct {
	t Table
	w *bufio.Writer
	// Count is how many rows there are, Sums what the money in each column comes to.
	Count int
	Sums  []int64
}

// Start writes the first line, which holds the names of the columns.
func (t Table) Start(w io.Writer) *Rows {
	r := &Rows{t: t, w: bufio.NewWriter(w), Sums: make([]int64, len(t.Columns))}
	_, _ = r.w.WriteString("\ufeff") // so that a spreadsheet reads the umlauts
	for i, c := range t.Columns {
		if i > 0 {
			_ = r.w.WriteByte(';')
		}
		_, _ = r.w.WriteString(quote(c.Name))
	}
	_, _ = r.w.WriteString("\r\n")
	return r
}

// Add writes a row; nil leaves a column empty.
func (r *Rows) Add(row ...any) error {
	if len(row) != len(r.t.Columns) {
		return fmt.Errorf("%s: %d values for %d columns", r.t.Name, len(row), len(r.t.Columns))
	}
	for i, v := range row {
		if i > 0 {
			_ = r.w.WriteByte(';')
		}
		s, err := r.t.Columns[i].Kind.write(v)
		if err != nil {
			return fmt.Errorf("%s, %s: %w", r.t.Name, r.t.Columns[i].Name, err)
		}
		if n, ok := v.(int64); ok && r.t.Columns[i].Kind == Money {
			r.Sums[i] += n
		}
		_, _ = r.w.WriteString(s)
	}
	r.Count++
	_, err := r.w.WriteString("\r\n")
	return err
}

// End writes what is left.
func (r *Rows) End() error { return r.w.Flush() }

func (k Kind) write(v any) (string, error) {
	switch x := v.(type) {
	case nil:
		return "", nil
	case string:
		switch k {
		case Text:
			return quote(x), nil
		case Day:
			if x == "" {
				return "", nil
			}
			t, err := time.Parse(time.DateOnly, x)
			return t.Format("02.01.2006"), err
		}
	case int64:
		switch k {
		case Whole:
			return strconv.FormatInt(x, 10), nil
		case Money:
			return decimal(x, 2), nil
		case Fine:
			return decimal(x, 3), nil
		}
	}
	return "", fmt.Errorf("%T does not fit", v)
}

func decimal(n int64, places int) string {
	minus := ""
	if n < 0 {
		minus, n = "-", -n
	}
	s := fmt.Sprintf("%0*d", places+1, n)
	return minus + s[:len(s)-places] + "," + s[len(s)-places:]
}

// quote keeps a text in one line: the programs that read this count lines.
func quote(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, strings.ReplaceAll(s, "\r\n", "\n"))
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}
