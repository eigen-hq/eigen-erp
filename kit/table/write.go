package table

import (
	"archive/zip"
	"bufio"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-kit/fault"
)

// Sheet is a table an operation answers: an AI reads it as it is, a person gets it as a file from
// /api/table/<operation>.xlsx. A cell is a text, a number, a bool, an Amount, a Date or a time.Time;
// nil is empty.
type Sheet struct {
	Name string   `json:"name" jsonschema:"what the table holds"`
	Head []string `json:"head" jsonschema:"the names of the columns"`
	Rows [][]any  `json:"rows" jsonschema:"the rows, each with its cells in the order of the columns. A day is 2026-03-31, an amount is in whole units such as 1234.50, null is an empty cell"`
	// More sheets of the same Excel file. An AI and a CSV get the first alone.
	More []Sheet `json:"-"`
}

// Amount is money in whole cents. An AI reads 1234.50, Excel shows it with the thousands set apart.
type Amount int64

func (a Amount) String() string {
	sign, n := "", uint64(a)
	if a < 0 {
		sign, n = "-", -n
	}
	return fmt.Sprintf("%s%d.%02d", sign, n/100, n%100)
}

func (a Amount) MarshalJSON() ([]byte, error) { return []byte(a.String()), nil }

func (a *Amount) UnmarshalJSON(b []byte) error {
	n, ok := cents(string(b))
	if *a = Amount(n); !ok {
		return fmt.Errorf("%s is no amount", b)
	}
	return nil
}

// Date is a day as 2026-03-31, for Excel a real one.
type Date string

// Flat makes one of a few types of whatever an app puts into a cell: a text, a bool, a float64, an int64, an
// Amount, a Date, a time.Time or nil.
func Flat(v any) any {
	switch x := v.(type) {
	case nil, string, bool, float64, int64, Amount, Date:
		return x
	case time.Time:
		if x.IsZero() {
			return nil
		}
		return x
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return f
		}
		return x.String()
	case fmt.Stringer:
		return x.String()
	}
	r := reflect.ValueOf(v)
	switch {
	case r.Kind() == reflect.Pointer:
		if r.IsNil() {
			return nil
		}
		return Flat(r.Elem().Interface())
	case r.CanInt():
		return r.Int()
	case r.CanUint() && r.Uint() <= math.MaxInt64:
		return int64(r.Uint())
	case r.CanFloat():
		return r.Float()
	case r.Kind() == reflect.String:
		return r.String()
	case r.Kind() == reflect.Bool:
		return r.Bool()
	}
	return fmt.Sprint(v)
}

// The formats of cells, by their place in styles.
const (
	asIs = iota
	asHead
	asDate
	asMoney
	asTime
	asText // stays a text also when somebody edits it, so nothing in it becomes a formula
)

const (
	contentTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`
	rootRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`
	bookRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId0" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`
	book = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><bookViews><workbookView/></bookViews><sheets>`
	// The numbers 4, 14 and 22 are formats Excel shows the way of its own country.
	styles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="2"><font><sz val="11"/><name val="Calibri"/><family val="2"/></font><font><b/><sz val="11"/><name val="Calibri"/><family val="2"/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="6"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/><xf numFmtId="14" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/><xf numFmtId="4" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/><xf numFmtId="22" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0" quotePrefix="1"/></cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`
)

// XLSX writes sheets as an Excel file: numbers, days and money as such, the head in bold, held in
// place and with a filter.
func XLSX(w io.Writer, sheets ...Sheet) error {
	z := zip.NewWriter(w)
	put := func(name string, f func(w *bufio.Writer)) error {
		p, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()})
		if err != nil {
			return err
		}
		b := bufio.NewWriterSize(p, 32<<10)
		f(b)
		return b.Flush() // it keeps the first error of all that was written
	}
	var all []Sheet
	for _, s := range sheets {
		all = append(append(all, s), s.More...)
	}
	sheets = all
	names, had := make([]string, len(sheets)), map[string]bool{}
	for i, s := range sheets {
		if len(s.Rows) >= 1<<20 {
			return fault.New(413, "table-too-long",
				"So viele Zeilen passen nicht in eine Excel-Datei. | Bei gut einer Million ist dort Schluss. | Grenz die Auswahl ein oder nimm CSV.",
				"An Excel file does not hold this many rows. | It ends at about a million. | Narrow the selection, or take CSV.")
		}
		names[i] = sheetName(s.Name, i, had)
	}
	parts := []struct {
		name string
		f    func(w *bufio.Writer)
	}{
		{"[Content_Types].xml", func(w *bufio.Writer) {
			w.WriteString(contentTypes)
			for i := range sheets {
				fmt.Fprintf(w, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, i+1)
			}
			w.WriteString("</Types>")
		}},
		{"_rels/.rels", func(w *bufio.Writer) { w.WriteString(rootRels) }},
		{"xl/workbook.xml", func(w *bufio.Writer) {
			w.WriteString(book)
			for i, n := range names {
				fmt.Fprintf(w, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, escape(n), i+1, i+1)
			}
			w.WriteString("</sheets><definedNames>")
			for i, s := range sheets { // Excel keeps a filter's range under this name too
				if len(s.Head) > 0 {
					fmt.Fprintf(w, `<definedName name="_xlnm._FilterDatabase" localSheetId="%d" hidden="1">'%s'!$A$1:$%s$%d</definedName>`, i, escape(strings.ReplaceAll(names[i], "'", "''")), letters(len(s.Head)-1), len(s.Rows)+1)
				}
			}
			w.WriteString("</definedNames></workbook>")
		}},
		{"xl/_rels/workbook.xml.rels", func(w *bufio.Writer) {
			w.WriteString(bookRels)
			for i := range sheets {
				fmt.Fprintf(w, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i+1, i+1)
			}
			w.WriteString("</Relationships>")
		}},
		{"xl/styles.xml", func(w *bufio.Writer) { w.WriteString(styles) }},
	}
	for i, s := range sheets {
		parts = append(parts, struct {
			name string
			f    func(w *bufio.Writer)
		}{fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), func(w *bufio.Writer) { s.xlsx(w, i == 0) }})
	}
	for _, p := range parts {
		if err := put(p.name, p.f); err != nil {
			return err
		}
	}
	return z.Close()
}

func (s Sheet) xlsx(w *bufio.Writer, open bool) {
	w.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" + `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetViews><sheetView workbookViewId="0"`)
	if open {
		w.WriteString(` tabSelected="1"`)
	}
	w.WriteString(`><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/><selection pane="bottomLeft" activeCell="A2" sqref="A2"/></sheetView></sheetViews>`)
	wide := make([]int, len(s.Head))
	for j, h := range s.Head {
		wide[j] = utf8.RuneCountInString(h) + 3 // the filter's button stands there too
	}
	for _, r := range s.Rows {
		for j := range min(len(r), len(wide)) {
			wide[j] = max(wide[j], width(Flat(r[j])))
		}
	}
	if len(wide) > 0 {
		w.WriteString("<cols>")
		for j, n := range wide {
			fmt.Fprintf(w, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, j+1, j+1, min(max(n+1, 8), 60))
		}
		w.WriteString("</cols>")
	}
	w.WriteString(`<sheetData><row r="1">`)
	for j, h := range s.Head {
		textCell(w, letters(j)+"1", asHead, h)
	}
	w.WriteString("</row>")
	for i, r := range s.Rows {
		fmt.Fprintf(w, `<row r="%d">`, i+2)
		for j, v := range r {
			value(w, letters(j)+strconv.Itoa(i+2), Flat(v))
		}
		w.WriteString("</row>")
	}
	w.WriteString("</sheetData>")
	if len(s.Head) > 0 {
		fmt.Fprintf(w, `<autoFilter ref="A1:%s%d"/>`, letters(len(s.Head)-1), len(s.Rows)+1)
	}
	w.WriteString("</worksheet>")
}

func value(w *bufio.Writer, at string, v any) {
	num := func(style int, n string) { fmt.Fprintf(w, `<c r="%s" s="%d"><v>%s</v></c>`, at, style, n) }
	switch x := v.(type) {
	case string:
		style := asIs
		if x != "" && strings.ContainsRune("=+-@\t\r", rune(x[0])) {
			style = asText
		}
		textCell(w, at, style, x)
	case bool:
		n := 0
		if x {
			n = 1
		}
		fmt.Fprintf(w, `<c r="%s" t="b"><v>%d</v></c>`, at, n)
	case int64:
		if x > 1e15 || x < -1e15 { // Excel would round its last figures
			textCell(w, at, asIs, strconv.FormatInt(x, 10))
			return
		}
		num(asIs, strconv.FormatInt(x, 10))
	case float64:
		if !math.IsNaN(x) && !math.IsInf(x, 0) {
			num(asIs, strconv.FormatFloat(x, 'g', -1, 64))
		}
	case Amount:
		num(asMoney, x.String())
	case Date:
		if t, err := time.Parse(time.DateOnly, string(x)); err == nil && t.Year() >= 1901 {
			num(asDate, strconv.Itoa(days(t)))
		} else {
			textCell(w, at, asIs, string(x))
		}
	case time.Time:
		if x.Year() >= 1901 {
			num(asTime, strconv.FormatFloat(float64(days(x))+float64(x.Hour()*3600+x.Minute()*60+x.Second())/86400, 'f', 10, 64))
		}
	}
}

// days is how a spreadsheet counts them.
func days(t time.Time) int {
	return int(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24)
}

func textCell(w *bufio.Writer, at string, style int, s string) {
	if s == "" {
		return
	}
	if r := []rune(s); len(s) > 32767 && len(r) > 32767 { // more does not fit into a cell
		s = string(r[:32766]) + "…"
	}
	fmt.Fprintf(w, `<c r="%s" s="%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, at, style, escape(s))
}

// escape makes text of an XML file, without the signs no such file may hold.
func escape(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' && r != '\n' && r != '\t' || r == 0xFFFE || r == 0xFFFF {
			return -1
		}
		return r
	}, s)
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s)) // a builder takes everything
	return b.String()
}

func width(v any) int {
	switch x := v.(type) {
	case nil:
		return 0
	case string:
		n := 0
		for l := range strings.SplitSeq(x, "\n") {
			n = max(n, utf8.RuneCountInString(l))
		}
		return n
	case Amount:
		n := len(x.String())
		return n + n/4 // the thousands are set apart
	case Date:
		return 10
	case time.Time:
		return 16
	}
	return len(fmt.Sprint(v))
}

var notInName = strings.NewReplacer("[", " ", "]", " ", ":", " ", "*", " ", "?", " ", "/", " ", `\`, " ")

// sheetName keeps what Excel allows: 31 letters, no brackets or slashes, each name once.
func sheetName(s string, i int, had map[string]bool) string {
	cut := func(s string, n int) string {
		r := []rune(s)
		return strings.Trim(string(r[:min(len(r), n)]), " '")
	}
	s = cut(strings.Join(strings.Fields(notInName.Replace(s)), " "), 31)
	if s == "" {
		s = "Sheet" + strconv.Itoa(i+1)
	}
	name := s
	for n := 2; had[strings.ToLower(name)]; n++ {
		name = cut(s, 27) + " " + strconv.Itoa(n)
	}
	had[strings.ToLower(name)] = true
	return name
}

// CSV writes a sheet the way Excel opens it in this language: German with semicolons, 1234,50 and
// 31.03.2026, English with commas, 1234.50 and 2026-03-31.
func CSV(w io.Writer, s Sheet, lang string) error {
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return err
	}
	c := csv.NewWriter(w)
	c.UseCRLF = true
	de := lang == "de"
	if de {
		c.Comma = ';'
	}
	row := make([]string, len(s.Head))
	for j, h := range s.Head {
		row[j] = Tame(h)
	}
	if err := c.Write(row); err != nil {
		return err
	}
	comma := func(n string) string {
		if de {
			return strings.Replace(n, ".", ",", 1)
		}
		return n
	}
	for _, r := range s.Rows {
		row = row[:0]
		for _, v := range r {
			t := ""
			switch x := Flat(v).(type) {
			case string:
				t = Tame(x)
			case bool:
				t = map[bool]string{true: "yes", false: "no"}[x]
				if de {
					t = map[bool]string{true: "ja", false: "nein"}[x]
				}
			case int64:
				t = strconv.FormatInt(x, 10)
			case float64:
				if !math.IsNaN(x) && !math.IsInf(x, 0) {
					t = comma(strconv.FormatFloat(x, 'f', -1, 64))
				}
			case Amount:
				t = comma(x.String())
			case Date:
				t = Tame(string(x))
				if d, err := time.Parse(time.DateOnly, t); de && err == nil {
					t = d.Format("02.01.2006")
				}
			case time.Time:
				if t = x.Format("2006-01-02 15:04"); de {
					t = x.Format("02.01.2006 15:04")
				}
			}
			row = append(row, t)
		}
		if err := c.Write(row); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}

var harmless = regexp.MustCompile(`^[+-][\d\s()/.,-]*$`)

// Tame puts an apostrophe before what a spreadsheet would run as a formula: the text may come
// from anybody. A phone number or a negative number runs nothing and stays as it is.
func Tame(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) && !harmless.MatchString(s) {
		return "'" + s
	}
	return s
}
