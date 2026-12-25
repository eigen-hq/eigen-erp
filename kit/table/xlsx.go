package table

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/internal/markup"
	"github.com/thedatashed/xlsxreader"
)

const (
	maxBytes = 64 << 20 // of a workbook, unpacked
	maxTexts = 32 << 20 // of that, the shared texts: they are in memory several times
	maxTags  = 2 << 20  // in the shared texts: empty ones cost memory and hardly any bytes
	maxRow   = 8 << 20
	maxPlan  = 4 << 20 // of the list of sheets and the styles: the reader compares every style with every format
)

// workbook reads the sheets of an Excel file.
func workbook(ext string, data []byte, rows int) (t Table, more, ok bool, err error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		if strings.HasPrefix(ext, ".xls") {
			return t, false, true, errBroken.With(err)
		}
		return t, false, false, nil
	}
	switch {
	case has(z, "xl/workbook.xml"):
	case has(z, "xl/workbook.bin"), has(z, "Index/Document.iwa") && has(z, "Index/CalculationEngine.iwa"), bytes.Contains(data[:min(len(data), 200)], []byte("opendocument.spreadsheet")):
		return t, false, true, errOld
	default:
		return t, false, false, nil
	}
	copied, since1904, more, err := tame(z, rows)
	if errors.Is(err, errBig) {
		return t, false, true, errBig
	}
	if err != nil {
		return t, false, true, errBroken.With(err)
	}
	x, err := xlsxreader.NewReader(copied)
	if err != nil {
		return t, false, true, errBroken.With(err)
	}
	var all []Table
	for _, name := range x.Sheets {
		s := Table{Name: name}
		for r := range x.ReadRows(name) { // to the end, or its reader never stops
			if err = errors.Join(err, r.Error); err != nil {
				continue
			}
			row, real, some := []string{}, []bool{}, false
			for _, c := range r.Cells {
				i := c.ColumnIndex()
				for len(row) <= i {
					row, real = append(row, ""), append(real, false)
				}
				switch c.Type {
				case xlsxreader.TypeNumerical:
					row[i], real[i] = number(c.Value), true
				case xlsxreader.TypeDateTime:
					row[i] = moment(c.Value, since1904)
				default:
					row[i] = strings.TrimSpace(c.Value)
				}
				some = some || row[i] != ""
			}
			if !some {
				continue
			}
			s.Rows, s.real, s.lines = append(s.Rows, row), append(s.real, real), append(s.lines, r.Index)
		}
		if err != nil {
			return t, false, true, errBroken.With(err)
		}
		if len(s.Rows) > 0 {
			all = append(all, s)
		}
	}
	if len(all) > 0 {
		t = all[0]
		t.More = all[1:]
	}
	return t, more, true, nil
}

func has(z *zip.Reader, name string) bool { return find(z, name) != nil }

func find(z *zip.Reader, name string) *zip.File {
	for _, f := range z.File {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// limited stops a file that unpacks to more than it may.
type limited struct {
	r    io.Reader
	left *int64
}

func (l limited) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	if *l.left -= int64(n); *l.left < 0 {
		return 0, errBig
	}
	return n, err
}

var (
	rootOfTexts = regexp.MustCompile(`<((?:\w+:)?sst)\b[^>]*>`)
	from1904    = regexp.MustCompile(`date1904="(1|true)"`)
)

// tame copies a workbook for the reader, with no more rows than we take and plain cells only. The
// reader needs it: a formula without a result in a column of dates costs it the whole row, and a
// cell that points to text number -1 ends the program, which a file from outside must never do.
func tame(z *zip.Reader, rows int) (out []byte, since1904, more bool, err error) {
	left := int64(maxBytes)
	part := func(name string, most int64) ([]byte, error) {
		f := find(z, name)
		if f == nil {
			return nil, nil
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		b, err := io.ReadAll(limited{io.LimitReader(r, most+1), &left})
		if err == nil && int64(len(b)) > most {
			err = errBig
		}
		return b, err
	}
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	w.RegisterCompressor(zip.Deflate, func(o io.Writer) (io.WriteCloser, error) { return flate.NewWriter(o, flate.BestSpeed) })
	put := func(name string, b []byte) error {
		p, err := w.Create(name)
		if err == nil {
			_, err = p.Write(b)
		}
		return err
	}
	book, err := part("xl/workbook.xml", maxPlan)
	if err != nil {
		return nil, false, false, err
	}
	links, err := part("xl/_rels/workbook.xml.rels", maxPlan)
	if err != nil {
		return nil, false, false, err
	}
	styles, err := part("xl/styles.xml", maxPlan)
	if err != nil {
		return nil, false, false, err
	}
	if styles == nil {
		styles = []byte(`<styleSheet/>`)
	}
	var texts []byte
	for _, name := range []string{"xl/sharedStrings.xml", "xl/SharedStrings.xml"} {
		if texts == nil {
			if texts, err = part(name, maxTexts); err != nil {
				return nil, false, false, err
			}
		}
	}
	tags := bytes.Count(texts, []byte("<"))
	open := tags - 2*bytes.Count(texts, []byte("</")) - bytes.Count(texts, []byte("/>"))
	if tags > maxTags || open > 1000 { // elements inside each other without an end cost the most
		return nil, false, false, errBig
	}
	// The root says how many texts there are, and the reader would make room for as many.
	texts = rootOfTexts.ReplaceAll(texts, []byte("<$1>"))
	done := map[string]bool{}
	for name, b := range map[string][]byte{"xl/workbook.xml": book, "xl/_rels/workbook.xml.rels": links, "xl/styles.xml": styles, "xl/sharedStrings.xml": texts} {
		done[name] = true
		if b == nil {
			continue
		}
		if err := put(name, b); err != nil {
			return nil, false, false, err
		}
	}
	var rels struct {
		All []struct {
			Type   string `xml:"Type,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := xml.Unmarshal(links, &rels); err != nil {
		return nil, false, false, err
	}
	for _, l := range rels.All {
		name, whole := strings.CutPrefix(l.Target, "/")
		if !whole {
			name = "xl/" + l.Target
		}
		if done[name] {
			continue
		}
		done[name] = true
		p, err := w.Create(name)
		if err != nil {
			return nil, false, false, err
		}
		f := find(z, path.Clean(name))
		if f == nil || !strings.HasSuffix(l.Type, "/worksheet") { // a chart, colors: nothing to read
			if _, err := io.WriteString(p, "<none/>"); err != nil {
				return nil, false, false, err
			}
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, false, false, err
		}
		cut, err := tameSheet(limited{r, &left}, p, rows)
		_ = r.Close()
		if err != nil {
			return nil, false, false, fmt.Errorf("%s: %w", name, err)
		}
		more = more || cut
	}
	err = w.Close()
	return b.Bytes(), from1904.Match(book), more, err
}

func tameSheet(r io.Reader, w io.Writer, rows int) (more bool, err error) {
	d := markup.New(r)
	var row, val bytes.Buffer
	var kind, style string
	line, col, n, in := 0, -1, 0, false
	if _, err := io.WriteString(w, "<worksheet><sheetData>"); err != nil {
		return false, err
	}
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if errors.Is(err, markup.ErrBig) || row.Len()+val.Len() > maxRow {
			return false, errBig
		}
		if err != nil {
			return false, err
		}
		switch x := tok.(type) {
		case xml.CharData:
			if in {
				val.Write(x)
			}
		case xml.StartElement:
			switch x.Name.Local {
			case "row":
				line, col = line+1, -1
				if at, err := strconv.Atoi(attr(x, "r")); err == nil && at > 0 {
					line = at
				}
				row.Reset()
			case "c":
				kind, style = attr(x, "t"), attr(x, "s")
				if col++; attr(x, "r") != "" {
					col = column(attr(x, "r"))
				}
				val.Reset()
			case "v", "t":
				in = true
			}
		case xml.EndElement:
			switch x.Name.Local {
			case "v", "t":
				in = false
			case "c":
				if col >= 0 && col < maxWidth && val.Len() > 0 {
					cell(&row, letters(col)+strconv.Itoa(line), kind, style, val.String())
				}
			case "row":
				if row.Len() == 0 {
					continue
				}
				if n++; n > rows {
					_, err := io.WriteString(w, "</sheetData></worksheet>")
					return true, err
				}
				if _, err := fmt.Fprintf(w, `<row r="%d">%s</row>`, line, row.Bytes()); err != nil {
					return false, err
				}
			case "sheetData": // what comes after are formats and pictures
				_, err := io.WriteString(w, "</sheetData></worksheet>")
				return false, err
			}
		}
	}
	_, err = io.WriteString(w, "</sheetData></worksheet>")
	return false, err
}

// cell writes a cell as one of the three the reader takes well: a number, a shared text, a text.
func cell(w *bytes.Buffer, at, kind, style, v string) {
	switch kind {
	case "", "n":
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			if _, err := strconv.Atoi(style); err != nil {
				style = "0"
			}
			fmt.Fprintf(w, `<c r="%s" s="%s"><v>%s</v></c>`, at, style, strconv.FormatFloat(f, 'g', -1, 64))
			return
		}
	case "s":
		if i, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && i >= 0 {
			fmt.Fprintf(w, `<c r="%s" t="s"><v>%d</v></c>`, at, i)
		}
		return
	case "b":
		v = map[string]string{"1": "TRUE"}[v]
		if v == "" {
			v = "FALSE"
		}
	}
	fmt.Fprintf(w, `<c r="%s" t="inlineStr"><is><t>`, at)
	_ = xml.EscapeText(w, []byte(v)) // a buffer takes everything
	w.WriteString(`</t></is></c>`)
}

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name && a.Name.Space == "" {
			return a.Value
		}
	}
	return ""
}

// column is the index of a cell such as AB12.
func column(at string) int {
	n := 0
	for _, c := range strings.ToUpper(at) {
		if c < 'A' || c > 'Z' || n > maxWidth {
			break
		}
		n = n*26 + int(c-'A') + 1
	}
	return n - 1
}

func letters(col int) string {
	s := ""
	for col++; col > 0; col = (col - 1) / 26 {
		s = string(rune('A'+(col-1)%26)) + s
	}
	return s
}

// number is a cell's number as Excel shows it: 38.5 and not 38.500000000000004, and no exponent.
func number(v string) string {
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return v
	}
	f, _ = strconv.ParseFloat(strconv.FormatFloat(f, 'g', 15, 64), 64)
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// moment is a cell's day, day with a time, or hours: 2026-03-31, 2026-03-31 14:30, 38:30.
func moment(v string, since1904 bool) string {
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		if t, err = time.Parse(time.DateOnly, v); err != nil {
			return v
		}
	}
	if t.Second() == 59 { // eight o'clock is a fraction of a day that falls just short of it
		t = t.Add(time.Second)
	}
	if t.Year() < 1900 || t.Year() == 1900 && t.Month() < 3 {
		h := t.Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC))
		return fmt.Sprintf("%d:%02d", int(h.Hours()), int(h.Minutes())%60)
	}
	if since1904 {
		t = t.AddDate(0, 0, 1462)
	}
	if t.Hour() == 0 && t.Minute() == 0 {
		return t.Format(time.DateOnly)
	}
	return t.Format("2006-01-02 15:04")
}
