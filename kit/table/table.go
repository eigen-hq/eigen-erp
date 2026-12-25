// Package table reads the lists people have, a spreadsheet, an export, copied rows or the contacts of
// a phone, and writes what the app has as Excel and CSV. The app says which columns it wants; rules
// find them and read their values. What they do not understand is said, never guessed.
package table

import (
	"bytes"
	"encoding/csv"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"

	"github.com/eigen-hq/eigen-kit/fault"
)

// Table is rows of cells as they stand in the file.
type Table struct {
	// Name is the sheet's; a text has none.
	Name string
	Rows [][]string
	// More are the other sheets of a workbook that hold something.
	More []Table

	lines []int    // where each row stands in the file, from 1
	real  [][]bool // cells a spreadsheet keeps as numbers: there 1.125 is never a thousand
}

const (
	maxRows  = 20_000
	maxWidth = 400       // columns
	maxCells = 2_000_000 // separators in a text: a line of nothing else would fill the memory
)

var (
	errOld = fault.New(415, "table-old",
		"Diese Tabelle kann ich so nicht öffnen. | Sie ist in einem Format gespeichert, das ich nicht lese, etwa altes Excel, OpenOffice oder Numbers. | Öffne sie, speichere sie als Excel-Datei (.xlsx) oder CSV und gib sie mir noch einmal.",
		"I cannot open this table as it is. | It is saved in a format I do not read, such as old Excel, OpenOffice or Numbers. | Open it, save it as an Excel file (.xlsx) or CSV and give it to me again.")
	errLocked = fault.New(415, "table-locked",
		"Diese Tabelle ist mit einem Passwort geschützt. | Ohne das Passwort komme ich nicht hinein. | Speichere sie ohne Passwort und gib sie mir noch einmal.",
		"This table is locked with a password. | Without it I cannot get in. | Save it without a password and give it to me again.")
	errBroken = fault.New(422, "table-broken",
		"Diese Tabelle ist beschädigt. | Beim Speichern oder Übertragen ist etwas verloren gegangen. | Öffne sie in Excel, speichere sie neu und gib sie mir noch einmal.",
		"This table is damaged. | Something was lost when it was saved or sent. | Open it in Excel, save it anew and give it to me again.")
	errBig = fault.New(413, "table-too-big",
		"Diese Tabelle ist mir zu groß. | Ich lese bis zu 20.000 Zeilen auf einmal, und in dieser steht mehr. Es ist nichts übernommen. | Teil sie auf und gib mir einen Teil nach dem anderen.",
		"This table is too big for me. | I read up to 20,000 rows at a time, and this one holds more. Nothing was taken over. | Split it and give me one part after the other.")
)

// Open reads a list by what is in the file, and by its name where that leaves it open. ok is false
// for what is no list, such as a letter or a picture; an error is a list that cannot be read.
func Open(name string, data []byte) (t Table, ok bool, err error) {
	t, more, ok, err := open(name, data, maxRows)
	if more && err == nil {
		return Table{}, true, errBig
	}
	return t, ok, err
}

// Text reads rows somebody copied from a spreadsheet, or the words of an export.
func Text(s string) (t Table, ok bool, err error) { return Open("", []byte(s)) }

// open reads as many rows; more says that the file goes on.
func open(name string, data []byte, rows int) (t Table, more, ok bool, err error) {
	ext := strings.ToLower(path.Ext(name))
	switch {
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		return workbook(ext, data, rows)
	case bytes.HasPrefix(data, []byte("\xd0\xcf\x11\xe0")): // Office before 2007, and a locked file of today
		switch {
		case slices.Contains([]string{".doc", ".ppt", ".msg"}, ext):
		case holds(data, "EncryptedPackage"):
			return t, false, true, errLocked
		case holds(data, "Workbook") || holds(data, "Book"):
			return t, false, true, errOld
		}
		return t, false, false, nil
	}
	s, ok := Decode(data)
	if !ok {
		return t, false, false, nil
	}
	if isCards(s) {
		t, more = cards(s, rows)
		return t, more, true, nil
	}
	if strings.HasPrefix(strings.TrimSpace(s), "<") { // some programs write a web page and call it .xls
		if ext == ".xls" {
			return t, false, true, errOld
		}
		return t, false, false, nil
	}
	if !slices.Contains([]string{"", ".csv", ".tsv", ".tab", ".txt", ".asc", ".xls"}, ext) {
		return t, false, false, nil
	}
	return text(s, rows)
}

// holds says whether an old Office file has a part of this name.
func holds(data []byte, name string) bool {
	var b []byte
	for _, c := range []byte(name + "\x00") {
		b = append(b, c, 0)
	}
	return bytes.Contains(data, b)
}

// Decode makes text of a file, whatever Windows program wrote it. ok is false when it is no text.
func Decode(b []byte) (s string, ok bool) {
	switch {
	case bytes.HasPrefix(b, []byte("\xff\xfe")) || bytes.HasPrefix(b, []byte("\xfe\xff")):
		out, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Bytes(b)
		return string(out), err == nil
	case bytes.IndexByte(b, 0) >= 0:
		return "", false
	case utf8.Valid(b):
		return strings.TrimPrefix(string(b), "\ufeff"), true
	}
	from := charmap.Windows1252
	for i := 1; i < len(b)-1; i++ {
		// What Excel calls CSV (MS-DOS): ü, ä or ö between two letters, where Windows has quotes.
		if c := b[i]; (c == 0x81 || c == 0x84 || c == 0x94) && letter(b[i-1]) && letter(b[i+1]) {
			from = charmap.CodePage850
			break
		}
	}
	out, err := from.NewDecoder().Bytes(b)
	return string(out), err == nil
}

func letter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

// text reads rows with a sign between their cells.
func text(s string, rows int) (t Table, more, ok bool, err error) {
	if !strings.Contains(s, "\n") {
		s = strings.ReplaceAll(s, "\r", "\n") // an old Mac
	}
	body := strings.TrimLeft(s, "\r\n")
	skipped := strings.Count(s[:len(s)-len(body)], "\n")
	sep := rune(0)
	if first, rest, _ := strings.Cut(body, "\n"); len(first) >= 5 && strings.EqualFold(first[:4], "sep=") { // a hint for Excel
		sep, body, skipped = rune(first[4]), rest, skipped+1
	} else if sep = separator(body); sep == 0 {
		return t, false, false, nil
	}
	if strings.Count(body, string(sep)) > maxCells {
		return t, false, true, errBig
	}
	t, more = split(body, sep, rows)
	if n := len(t.Rows); n > 0 && !more && strings.Count(body, `"`)%2 == 1 && strings.Contains(strings.Join(t.Rows[n-1], ""), "\n") {
		// A quote that is never closed took the rest of the file into one cell.
		t, more = split(strings.ReplaceAll(body, `"`, ""), sep, rows)
	}
	for i := range t.lines {
		t.lines[i] += skipped
	}
	return t, more, len(t.Rows) > 0, nil
}

func split(s string, sep rune, rows int) (t Table, more bool) {
	r := csv.NewReader(strings.NewReader(s))
	r.Comma, r.FieldsPerRecord, r.LazyQuotes, r.TrimLeadingSpace, r.ReuseRecord = sep, -1, true, sep != '\t', true
	for {
		rec, err := r.Read()
		if err != nil { // only its end: nothing else is wrong to a lazy reader
			return t, false
		}
		row := make([]string, min(len(rec), maxWidth))
		some := false
		for i := range row {
			row[i] = strings.TrimSpace(rec[i])
			some = some || row[i] != ""
		}
		if !some {
			continue
		}
		if len(t.Rows) == rows {
			return t, true
		}
		line, _ := r.FieldPos(0)
		t.Rows, t.lines = append(t.Rows, row), append(t.lines, line)
	}
}

// separator is the sign that gives most lines the same number of cells; 0: there is none. A letter
// has commas too, but not the same number in every line, and amounts have them between semicolons.
func separator(s string) rune {
	if len(s) > 64<<10 {
		s = s[:64<<10]
		s = s[:max(strings.LastIndexByte(s, '\n'), 0)]
	}
	best, share := rune(0), 0.0
	for _, sep := range "\t;|," {
		t, _ := split(s, sep, 50)
		wide, same := map[int]int{}, 0
		for _, r := range t.Rows {
			if wide[len(r)]++; len(r) > 1 {
				same = max(same, wide[len(r)])
			}
		}
		if x := float64(same) / float64(max(len(t.Rows), 1)); x > share {
			best, share = sep, x
		}
	}
	if share < 0.5 {
		return 0
	}
	return best
}
