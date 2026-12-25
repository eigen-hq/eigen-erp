package table

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
)

// book1 packs a workbook's parts the way Excel names them.
func book1(sheets map[string]string, more ...string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	put := func(n, s string) { w, _ := z.Create(n); _, _ = io.WriteString(w, s) }
	list, rels := "", ""
	i := 0
	for _, name := range []string{"Notizen", "Kunden", "Alt"} {
		if s, ok := sheets[name]; ok {
			i++
			list += fmt.Sprintf(`<sheet name="%s" sheetId="%d" r:id="r%d"/>`, name, i, i)
			rels += fmt.Sprintf(`<Relationship Id="r%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i, i)
			put(fmt.Sprintf("xl/worksheets/sheet%d.xml", i), `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`+s+`</sheetData><mergeCells><mergeCell ref="A1:D1"/></mergeCells></worksheet>`)
		}
	}
	put("xl/workbook.xml", `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`+list+`</sheets></workbook>`)
	put("xl/_rels/workbook.xml.rels", `<Relationships>`+rels+`</Relationships>`)
	put("xl/styles.xml", `<styleSheet><numFmts><numFmt numFmtId="164" formatCode="[h]:mm"/><numFmt numFmtId="165" formatCode="#,##0.00\ &quot;€&quot;"/></numFmts><cellXfs><xf numFmtId="0"/><xf numFmtId="14"/><xf numFmtId="164"/><xf numFmtId="165"/><xf numFmtId="22"/></cellXfs></styleSheet>`)
	for j := 0; j+1 < len(more); j += 2 {
		put(more[j], more[j+1])
	}
	_ = z.Close()
	return b.Bytes()
}

// What Excel really writes: a merged title, empty columns, formulas without a result, texts in parts.
func TestWorkbook(t *testing.T) {
	cols := Columns{{Field: "name", Names: []string{"Name"}}, {Field: "since", Names: []string{"Kunde seit"}, Kind: Day}, {Field: "sum", Names: []string{"Umsatz"}, Kind: Money}, {Field: "kg", Names: []string{"Gewicht"}, Kind: Number}, {Field: "hours", Names: []string{"Stunden"}, Kind: Number}, {Field: "phone", Names: []string{"Telefon"}, Kind: Phone}, {Field: "paid", Names: []string{"Bezahlt"}, Kind: YesNo}}
	data := book1(map[string]string{
		"Notizen": `<row r="1"><c r="A1" t="s"><v>0</v></c></row>`,
		"Kunden": `<row r="1"><c r="A1" t="s"><v>1</v></c></row><row r="2" spans="1:9"/>
<row r="4"><c r="A4" t="s"><v>2</v></c><c r="C4" t="inlineStr"><is><t>Kunde seit</t></is></c><c r="D4" t="str"><v>Umsatz [€]</v></c><c r="E4" t="str"><v>Gewicht (kg)</v></c><c r="F4" t="str"><v>Stunden</v></c><c r="G4" t="str"><v>Telefon</v></c><c r="H4" t="str"><v>Bezahlt</v></c></row>
<row r="5"><c r="A5" t="s"><v>3</v></c><c r="B5" s="3"/><c r="C5" s="1"><v>46112</v></c><c r="D5" s="3"><f>SUM(X1)</f><v>1234.5049999999999</v></c><c r="E5"><v>1.125</v></c><c r="F5" s="2"><v>1.6041666666666667</v></c><c r="G5"><v>4.930123456E+10</v></c><c r="H5" t="b"><v>1</v></c></row>
<row r="6"><c r="A6" t="inlineStr"><is><r><t>Mia </t></r><r><rPr><b/></rPr><t>Novak</t></r></is></c><c r="C6" s="1" t="str"><f>IF(X="","",X)</f><v></v></c><c r="D6" t="str"><v>1.234,50 €</v></c><c r="E6" t="e"><v>#DIV/0!</v></c><c r="F6" s="2"><v>0.33333333333333331</v></c></row>
<row><c t="inlineStr"><is><t>ohne Bezug</t></is></c><c/><c s="4"><v>46112.604166666664</v></c></row>`,
		"Alt": `<row r="1"><c r="A1" t="str"><v>Name</v></c><c r="B1" t="str"><v>Umsatz</v></c></row><row r="2"><c r="A2" t="str"><v>Früher</v></c></row>`,
	}, "xl/sharedStrings.xml", `<sst count="99999999999" uniqueCount="4"><si><t>Einkauf &amp; Co</t></si><si><t>Kundenliste 2026</t></si><si><t>Name</t></si><si><r><t>Tom </t></r><r><t xml:space="preserve">Brandt</t></r></si></sst>`)
	l := read(t, "Kunden.xlsx", string(data), cols)
	if l.Sheet != "Kunden" || strings.Join(l.Others, "") != "Alt" || len(l.Rows) != 3 || l.Head.Row != 1 {
		t.Fatalf("%q, others %q, %d rows, %+v", l.Sheet, l.Others, len(l.Rows), l.Head)
	}
	tom, mia, last := l.Rows[0], l.Rows[1], l.Rows[2]
	since, _ := tom.Day("since")
	sum, _ := tom.Cents("sum")
	kg, _ := tom.Number("kg")
	hours, _ := tom.Number("hours")
	paid, _ := tom.YesNo("paid")
	if s := strings.Trim(fmt.Sprintln(tom.Line, tom.Text("name"), since, sum, kg, hours, tom.Text("phone"), paid, len(tom.Unclear)), "\n"); s != "5 Tom Brandt 2026-03-31 123451 1.125 38.5 49301234560 true 0" {
		t.Error(s)
	}
	sum, _ = mia.Cents("sum")
	hours, _ = mia.Number("hours")
	if mia.Text("name") != "Mia Novak" || sum != 123450 || hours != 8 || len(mia.Unclear) != 1 || mia.Unclear[0] != (Unclear{"kg", "Gewicht (kg)", "#DIV/0!"}) {
		t.Errorf("%q %d %v %+v", mia.Text("name"), sum, hours, mia.Unclear)
	}
	if d, _ := last.Day("since"); d != "2026-03-31" || last.Line != 7 {
		t.Error(d, last.Line)
	}
	if s, more, ok, err := AsText("Kunden.xlsx", data, 1000); !ok || more || err != nil || !strings.HasPrefix(s, "Sheet \"Notizen\":\nEinkauf & Co\n\nSheet \"Kunden\":\nKundenliste 2026\nName\t\tKunde seit\t") || !strings.Contains(s, "2026-03-31 14:30") {
		t.Errorf("%v %v %q", ok, err, s)
	}
}

// Files that would end the program or fill its memory, if somebody meant to.
func TestHostile(t *testing.T) {
	one := func(cell string) map[string]string {
		return map[string]string{"Kunden": `<row r="1"><c r="A1" t="inlineStr"><is><t>Name</t></is></c>` + cell + `</row>`}
	}
	tab, ok, err := Open("x.xlsx", book1(one(`<c r="B1" t="s"><v>-1</v></c><c r="ZZZZZZZZ1"><v>1</v></c><c r="C1" s="-7"><v>5</v></c>`), "xl/sharedStrings.xml", `<sst count="-5"><si><t>x</t></si></sst>`))
	if !ok || err != nil || fmt.Sprint(tab.Rows) != "[[Name  5]]" {
		t.Errorf("%q %v %v", tab.Rows, ok, err)
	}
	for name, data := range map[string][]byte{
		"table-broken": book1(one(`<c r="B1" t="s"><v>7</v></c>`), "xl/sharedStrings.xml", `<sst><si><t>x</t></si></sst>`),
		"cut":          book1(map[string]string{"Kunden": `<row r="1"><c r="A1"><v>1</v></c>`}),
	} {
		if _, ok, err := Open("x.xlsx", data); !ok || err == nil || fault.Of(err).Code != "table-broken" {
			t.Errorf("%s: %v %v", name, ok, err)
		}
	}
	text := func(s string) string { return `<c r="B1" t="inlineStr"><is><t>` + s + `</t></is></c>` }
	for name, data := range map[string][]byte{
		"a bomb":        book1(one(strings.Repeat(text(strings.Repeat("0", 1000)), maxBytes/1000))),
		"a long text":   book1(one(text(strings.Repeat("0", 2<<20)))),
		"a long row":    book1(one(strings.Repeat(text(strings.Repeat(`"`, 100_000)), 100))),
		"deep":          book1(one(strings.Repeat("<a>", 2000))),
		"deep texts":    book1(one(""), "xl/sharedStrings.xml", "<sst><si>"+strings.Repeat("<a>", 2000)),
		"long texts":    book1(one(""), "xl/sharedStrings.xml", "<sst><si><t>"+strings.Repeat("a", maxTexts)+"</t></si></sst>"),
		"empty texts":   book1(one(""), "xl/sharedStrings.xml", "<sst>"+strings.Repeat("<si/>", maxTags)+"</sst>"),
		"too many rows": book1(map[string]string{"Kunden": strings.Repeat(`<row><c><v>1</v></c></row>`, maxRows+1)}),
	} {
		if _, ok, err := Open("x.xlsx", data); !ok || err == nil || fault.Of(err).Code != "table-too-big" {
			t.Errorf("%s: %v %v", name, ok, err)
		}
	}
	// Rows that only carry a format are not rows.
	if tab, _, err := Open("x.xlsx", book1(map[string]string{"Kunden": strings.Repeat(`<row s="1"><c s="1"/></row>`, maxRows+1) + `<row r="30000"><c><v>1</v></c></row>`})); err != nil || len(tab.Rows) != 1 {
		t.Error(len(tab.Rows), err)
	}
	// Any broken file is a fault or a table, never the end.
	good := book1(one(`<c r="B1"><v>1</v></c>`))
	for i := range len(good) {
		bad := bytes.Clone(good)
		bad[i] ^= 0x55
		_, _, _ = Open("x.xlsx", bad)
	}
}

type status string

func example() Sheet {
	when, none := time.Date(2026, 3, 31, 14, 30, 0, 0, time.UTC), (*int)(nil)
	return Sheet{Name: "Kunden: Köln/Bonn", Head: []string{"Firma", "Telefon", "Umsatz", "Kunde seit", "Notiz", "Anzahl", "Gewicht", "Aktiv", "Zuletzt"}, Rows: [][]any{
		{"Müller & <Söhne>", "+49 30 1234-5", Amount(123450), Date("2026-03-31"), `=HYPERLINK("http://x.example","Klick")`, 12, 1.125, true, when},
		{"-Bindestrich", "0171 22", Amount(-5), Date(""), "Zeile 1\nZeile \"2\"\x01", int64(9007199254740993), nil, false, nil},
		{status("offen"), "@summe", Amount(1000000), Date("1890-01-01"), "\t=1+1", none, 0.1 + 0.2, nil, time.Time{}},
	}}
}

func TestWriteAndRead(t *testing.T) {
	cols := Columns{{Field: "name", Names: []string{"Firma"}}, {Field: "phone", Names: []string{"Telefon"}, Kind: Phone}, {Field: "sum", Names: []string{"Umsatz"}, Kind: Money}, {Field: "since", Names: []string{"Kunde seit"}, Kind: Day}, {Field: "note", Names: []string{"Notiz"}}, {Field: "n", Names: []string{"Anzahl"}, Kind: Number}, {Field: "kg", Names: []string{"Gewicht"}, Kind: Number}, {Field: "on", Names: []string{"Aktiv"}, Kind: YesNo}, {Field: "last", Names: []string{"Zuletzt"}, Kind: Day}}
	var x, de, en bytes.Buffer
	first := example()
	first.More = []Sheet{{Name: "kunden köln bonn"}}
	if err := XLSX(&x, first, Sheet{}); err != nil {
		t.Fatal(err)
	}
	if err := CSV(&de, example(), "de"); err != nil {
		t.Fatal(err)
	}
	if err := CSV(&en, example(), "en"); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"a.xlsx": x.String(), "de.csv": de.String(), "en.csv": en.String()} {
		l := read(t, name, data, cols)
		if len(l.Rows) != 3 || len(l.Strange) != 0 {
			t.Fatalf("%s: %d rows, %q", name, len(l.Rows), l.Strange)
		}
		r := l.Rows[0]
		sum, _ := r.Cents("sum")
		since, _ := r.Day("since")
		kg, _ := r.Number("kg")
		n, _ := r.Number("n")
		on, _ := r.YesNo("on")
		last, _ := r.Day("last")
		if s := strings.Trim(fmt.Sprintln(r.Text("name"), r.Text("phone"), sum, since, kg, n, on, last), "\n"); s != "Müller & <Söhne> +49 30 1234-5 123450 2026-03-31 1.125 12 true 2026-03-31" {
			t.Errorf("%s: %s", name, s)
		}
		if minus, _ := l.Rows[1].Cents("sum"); minus != -5 {
			t.Errorf("%s: %d", name, minus)
		}
		if !strings.HasPrefix(strings.TrimPrefix(r.Text("note"), "'"), "=HYPERLINK") || (r.Text("note")[0] == '=') != (name == "a.xlsx") {
			t.Errorf("%s: %q", name, r.Text("note"))
		}
	}
	// No text is a formula, in no file.
	z, _ := zip.NewReader(bytes.NewReader(x.Bytes()), int64(x.Len()))
	for _, f := range z.File {
		r, _ := f.Open()
		b, _ := io.ReadAll(r)
		if bytes.Contains(b, []byte("<f>")) {
			t.Error(f.Name, "holds a formula")
		}
		if f.Name == "xl/workbook.xml" && !strings.Contains(string(b), `name="Kunden Köln Bonn" sheetId="1"`) || f.Name == "xl/workbook.xml" && !strings.Contains(string(b), `name="kunden köln bonn 2"`) {
			t.Errorf("%s", b)
		}
	}
	if s := de.String(); regexp.MustCompile(`(?m)(^|;)"?[=@\t]`).MatchString(s) || !strings.Contains(s, ";1234,50;31.03.2026;") || !strings.Contains(s, "'-Bindestrich") || !strings.HasPrefix(s, "\ufeffFirma;") {
		t.Error(s)
	}
	raw, err := json.Marshal(Sheet{Name: "Kunden", Head: []string{"Firma", "Umsatz", "seit"}, Rows: [][]any{{"A", Amount(123450), Date("2026-03-31")}, {"B", Amount(-5), nil}}})
	if want := `{"name":"Kunden","head":["Firma","Umsatz","seit"],"rows":[["A",1234.50,"2026-03-31"],["B",-0.05,null]]}`; err != nil || string(raw) != want {
		t.Errorf("%s %v", raw, err)
	}
}

func TestMany(t *testing.T) {
	s := Sheet{Name: "Artikel", Head: []string{"Firma", "E-Mail", "Umsatz"}}
	for i := range 5000 {
		s.Rows = append(s.Rows, []any{fmt.Sprintf("Firma %d", i), fmt.Sprintf("a%d@x.example", i), Amount(i * 101)})
	}
	var x bytes.Buffer
	if err := XLSX(&x, s); err != nil {
		t.Fatal(err)
	}
	l := read(t, "x.xlsx", x.String(), append(contacts, Column{Field: "sum", Names: []string{"Umsatz"}, Kind: Money}))
	if n, _ := l.Rows[4999].Cents("sum"); len(l.Rows) != 5000 || n != 4999*101 || l.Rows[4999].Text("mail") != "a4999@x.example" || l.Rows[4999].Line != 5001 {
		t.Error(len(l.Rows), n)
	}
}

func BenchmarkOpen(b *testing.B) {
	s := Sheet{Head: make([]string, 20)}
	for i := range 20000 - 1 {
		r := make([]any, 20)
		for j := range r {
			r[j] = fmt.Sprintf("Zelle %d %d", i, j)
		}
		s.Rows = append(s.Rows, r)
	}
	var x bytes.Buffer
	_ = XLSX(&x, s)
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := Open("x.xlsx", x.Bytes()); err != nil {
			b.Fatal(err)
		}
	}
}
