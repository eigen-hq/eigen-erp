package books

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/xml"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/audit"
	"github.com/eigen-hq/eigen-erp/internal/audit/audittest"
	"github.com/eigen-hq/eigen-kit/store"
)

// audited is an export as an auditor's program has it after reading index.xml.
type audited struct {
	files  map[string][]byte
	tables map[string][]map[string]string
}

func readExport(t *testing.T, raw []byte) audited {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	a := audited{files: map[string][]byte{}, tables: map[string][]map[string]string{}}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		if a.files[f.Name], err = io.ReadAll(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := audittest.Check(a.files["index.xml"]); err != nil {
		t.Fatal(err)
	}
	type column struct {
		Name    string    `xml:"Name"`
		Numeric *struct{} `xml:"Numeric"`
		Date    *struct{} `xml:"Date"`
	}
	var index struct {
		Tables []struct {
			URL  string `xml:"URL"`
			Name string `xml:"Name"`
			Form struct {
				Keys    []column `xml:"VariablePrimaryKey"`
				Columns []column `xml:"VariableColumn"`
				Of      []struct {
					Name       string `xml:"Name"`
					References string `xml:"References"`
				} `xml:"ForeignKey"`
			} `xml:"VariableLength"`
		} `xml:"Media>Table"`
	}
	if err := xml.Unmarshal(a.files["index.xml"], &index); err != nil {
		t.Fatal(err)
	}
	keys := map[string]map[string]bool{}
	for _, x := range index.Tables {
		r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(a.files[x.URL], []byte("\ufeff"))))
		r.Comma = ';'
		rows, err := r.ReadAll()
		if err != nil || len(rows) == 0 {
			t.Fatalf("%s: %v", x.URL, err)
		}
		cols := slices.Concat(x.Form.Keys, x.Form.Columns)
		keys[x.Name] = map[string]bool{}
		a.tables[x.Name] = []map[string]string{}
		for i, row := range rows {
			m := map[string]string{}
			key := ""
			for n, c := range cols {
				switch {
				case i == 0:
					if row[n] != c.Name {
						t.Errorf("%s: %q stands over the column %q", x.URL, row[n], c.Name)
					}
				case c.Date != nil && row[n] != "":
					if _, err := time.Parse("02.01.2006", row[n]); err != nil {
						t.Errorf("%s: %v", x.URL, err)
					}
				case c.Numeric != nil && row[n] != "":
					if strings.Trim(row[n], "-0123456789,") != "" {
						t.Errorf("%s: %s is %q", x.URL, c.Name, row[n])
					}
				}
				m[c.Name] = row[n]
				if n < len(x.Form.Keys) {
					key += row[n] + "/"
				}
			}
			if i == 0 {
				continue
			}
			if keys[x.Name][key] {
				t.Errorf("%s has the key %s twice", x.URL, key)
			}
			keys[x.Name][key] = true
			a.tables[x.Name] = append(a.tables[x.Name], m)
		}
	}
	for _, x := range index.Tables {
		for _, f := range x.Form.Of {
			for _, row := range a.tables[x.Name] {
				if v := row[f.Name]; v != "" && !keys[f.References][v+"/"] {
					t.Errorf("%s: %s names %s, which is not in %s", x.URL, f.Name, v, f.References)
				}
			}
		}
	}
	return a
}

func (a audited) sum(t *testing.T, table, column string) (n amount.Cents) {
	t.Helper()
	for _, r := range a.tables[table] {
		if r[column] == "" {
			continue
		}
		var c amount.Cents
		if err := c.UnmarshalJSON([]byte(strings.ReplaceAll(r[column], ",", "."))); err != nil {
			t.Fatal(err)
		}
		n += c
	}
	return n
}

// export makes one, downloads it as the page does and opens it again.
func (o *office) export(in string) (Export, audited) {
	o.t.Helper()
	e := do[ExportView](o, "startExport", in).Export
	if e == nil || e.State != "waiting" {
		o.t.Fatalf("%+v", e)
	}
	o.job(func(ctx context.Context) error { return o.pack(ctx, e.ID) })
	if e = do[ExportView](o, "getExport", `{}`).Export; e.State != "ready" {
		o.t.Fatalf("%+v", e)
	}
	mux := http.NewServeMux()
	o.Download(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, strings.TrimPrefix(e.URL, o.Config.URL), nil).WithContext(o.ctx))
	if w.Code != http.StatusOK || int64(w.Body.Len()) != e.Size || !strings.Contains(w.Header().Get("Content-Disposition"), ".zip") {
		o.t.Fatalf("%d %s", w.Code, w.Body)
	}
	return *e, readExport(o.t, w.Body.Bytes())
}

// TestExport opens what the tax office gets and holds it against the database.
func TestExport(t *testing.T) {
	o := twoYears(t)
	o.Auth.Demo = DemoPeople
	// What a year also holds: hours, a contract, a quote, a draft, a photo, a bill thrown away, a reminder, a month handed over.
	p := do[ProjectView](o, "saveProject", `{"change":{"name":"Hotel am Markt","customer":`+weber+`,"rate":68}}`)
	do[Worked](o, "bookTime", `{"project":`+num(p.Project.ID)+`,"day":"2026-02-25","minutes":450,"note":"mit Jonas","person":"Jonas Becker"}`)
	do[Worked](o, "bookTime", `{"project":`+num(p.Project.ID)+`,"day":"2026-02-26","minutes":60}`)
	do[Contract](o, "saveContract", `{"change":{"customer":`+cafe+`,"name":"Pflege","next":"2026-04-01","lines":[{"title":"Pflege","qty":1,"unit":"month","price":120}]}}`)
	q := do[DocumentView](o, "createDocument", `{"kind":"quote","customer":`+cafe+`,"lines":[{"title":"Regal","qty":1.5,"unit":"piece","price":900}]}`)
	do[DocumentView](o, "sendDocument", `{"id":`+num(q.Document.ID)+`}`)
	do[DocumentView](o, "createDocument", `{"customer":`+cafe+`,"title":"Nur ein Entwurf","lines":[]}`)
	photo, err := o.keep(o.ctx, "Quittung.jpg", bytes.Repeat([]byte("kein echtes Foto "), 200))
	if err != nil {
		t.Fatal(err)
	}
	b := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Trattoria; \"Roma\""},"date":"2026-03-04","gross":119,"category":"entertainment","tax":"19","how":"card"}`)
	if err := o.DB.Update(o.ctx, "expense", b.Expense.ID, store.Set{"file": photo.ID, "sha": photo.SHA256}); err != nil {
		t.Fatal(err)
	}
	gone := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Etwas Privates"},"date":"2026-03-05","gross":10,"category":"other","tax":"none","how":"cash"}`)
	if _, err := o.R.Run(o.ctx, "discardExpense", []byte(`{"id":`+num(gone.Expense.ID)+`}`)); err != nil {
		t.Fatal(err)
	}
	csv, err := o.keep(o.ctx, "Umsätze.csv", []byte("Buchungstag;Name;Verwendungszweck;Betrag\r\n05.03.2026;Stadtwerke;Abschlag;-80,00\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // the same file again is the same statement
		do[struct{}](o, "takeIn", `{"files":[`+num(csv.ID)+`]}`)
	}
	do[struct{}](o, "sendReminder", `{"documents":[2],"level":2}`)
	do[MonthView](o, "handOverMonth", `{"month":"2026-01","self":true}`)

	e, a := o.export(`{"first":2026}`)
	if e.Lost != 0 || e.Total != 14 || e.Done != 14 {
		t.Errorf("%+v", e)
	}
	count := func(table, sql string) {
		t.Helper()
		n, err := store.One[int](o.ctx, o.DB, sql)
		if err != nil || n != len(a.tables[table]) || n == 0 {
			t.Errorf("%s has %d rows, the database %d (%v)", table, len(a.tables[table]), n, err)
		}
	}
	// The invoice of November 2025 is in it because of its reminder, nothing else of that year.
	count("Ausgangsbelege", `SELECT count(*) FROM document WHERE issued_at<>'' AND (day>='2026' OR id=2)`)
	count("Ausgangspositionen", `SELECT count(*) FROM document d, json_each(d.doc->'lines') WHERE d.issued_at<>'' AND (d.day>='2026' OR d.id=2)`)
	count("Eingangsbelege", `SELECT count(*) FROM expense WHERE day>='2026'`)
	count("Eingangspositionen", `SELECT count(*) FROM expense e, json_each(e.doc->'splits') WHERE e.state<>'gone' AND e.day>='2026'`)
	count("Kontobewegungen", `SELECT count(*) FROM entry WHERE day>='2026'`)
	count("Kontoauszuege", `SELECT 1`)
	count("Zahlungen", `SELECT count(*) FROM payment WHERE day>='2026' AND (expense IS NULL OR expense<>`+num(gone.Expense.ID)+`)`)
	for _, x := range []string{"Firma", "Kontakte", "Vertraege", "Projekte", "Konten", "Mahnungen", "Uebergaben", "Protokoll", "Aenderungen"} {
		if len(a.tables[x]) == 0 {
			t.Errorf("%s is empty", x)
		}
	}
	y := do[Year](o, "getYear", `{"year":2026}`)
	var in amount.Cents
	for _, r := range a.tables["Ausgangsbelege"] {
		if r["Art"] != "Angebot" && strings.HasSuffix(r["Datum"], "2026") {
			var c amount.Cents
			_ = c.UnmarshalJSON([]byte(strings.ReplaceAll(r["Netto"], ",", ".")))
			in += c
		}
	}
	lines, want := a.sum(t, "Ausgangspositionen", "Netto"), a.sum(t, "Ausgangsbelege", "Netto")
	if in != y.In || lines != want || a.sum(t, "Eingangspositionen", "Netto") != a.sum(t, "Eingangsbelege", "Netto") || a.sum(t, "Kontobewegungen", "Betrag") != 238000+71400-150000-4990-8000-8000 {
		t.Errorf("%v earned, %v in the year; lines %v of %v", in, y.In, lines, want)
	}

	// Every paper is there as it came, and nothing that is not named by a row.
	named := map[string]bool{}
	for _, x := range slices.Collect(maps.Values(a.tables)) {
		for _, r := range x {
			for _, c := range []string{"Datei", "Datei_XML", "Dateien"} {
				for p := range strings.SplitSeq(r[c], ", ") {
					named[p] = true
				}
			}
			if s := sha256.Sum256(a.files[r["Datei"]]); r["SHA256"] != "" && r["SHA256"] != hex.EncodeToString(s[:]) {
				t.Errorf("%s is not the paper it was", r["Datei"])
			}
		}
	}
	for name := range a.files {
		if strings.HasPrefix(name, "belege/") && !named[name] {
			t.Errorf("no row names %s", name)
		}
	}
	bill := a.tables["Eingangsbelege"][slices.IndexFunc(a.tables["Eingangsbelege"], func(r map[string]string) bool { return r["Lieferant"] == `Trattoria; "Roma"` })]
	if !bytes.HasPrefix(a.files[bill["Datei"]], []byte("kein echtes Foto")) || !strings.HasSuffix(bill["Datei"], ".jpg") {
		t.Errorf("%+v", bill)
	}
	if !bytes.Equal(a.files[audit.DTDFile], audit.DTD) || !strings.Contains(string(a.files["LIESMICH.txt"]), "Alle sind unverändert") || !strings.Contains(string(a.files["LIESMICH.txt"]), "4  netto 2.600,00 €, brutto 3.094,00 €") {
		t.Error(string(a.files["LIESMICH.txt"]))
	}
	keepExport(t, a)

	// Nobody's hours carry a name unless someone chose that, the log included. What was thrown away
	// or never sent stays here.
	all := func(a audited, names ...string) string {
		var s string
		for _, n := range names {
			s += string(a.files[n])
		}
		return s
	}
	if s := all(a, "stunden.csv"); !strings.Contains(s, "Person 2") || strings.Contains(s, "Jonas") || strings.Contains(all(a, "protokoll.csv", "aenderungen.csv"), "Zeit gebucht") {
		t.Error("the hours give a name away")
	}
	for name, data := range a.files {
		if bytes.Contains(data, []byte("Etwas Privates")) || bytes.Contains(data, []byte("Nur ein Entwurf")) || name == "kontakte.csv" && bytes.Contains(data, []byte("lindgren.example")) {
			t.Errorf("%s holds what nobody asked for", name)
		}
	}
	first := e.ID
	if e, a = o.export(`{"first":2025,"last":2026,"names":true}`); !strings.Contains(all(a, "stunden.csv"), "Jonas Becker") || len(a.tables["Stunden"]) != 2 {
		t.Error("the hours are without names")
	}
	// Only the newest is kept, and that not for long.
	left := func() int { l, _ := os.ReadDir(filepath.Join(o.Config.Dir, "export")); return len(l) }
	if e.ID == first || left() != 1 {
		t.Errorf("%d files are left", left())
	}
	o.day(2026, 3, 24)
	o.job(o.sweep)
	if v := do[ExportView](o, "getExport", `{}`); v.Export != nil || left() != 0 {
		t.Errorf("%+v, %d files are left", v.Export, left())
	}
	o.refused("startExport", `{"first":2019}`, "input")
}

// keepExport writes the files where OUT says, to look at them.
func keepExport(t *testing.T, a audited) {
	t.Helper()
	dir := os.Getenv("OUT")
	if dir == "" {
		return
	}
	for name, data := range a.files {
		p := filepath.Join(dir, "export", name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
