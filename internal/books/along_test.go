package books

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/einvoice"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// TestAlong: a project by the hour goes out with a list of its hours, with what was bought for it and
// with a file a person added. It holds for the next time, and nothing is billed twice.
func TestAlong(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	put := func(name, what string) string {
		t.Helper()
		f, err := o.Files.Put(o.ctx, name, strings.NewReader(what))
		if err != nil {
			t.Fatal(err)
		}
		return num(f.ID)
	}
	p := do[ProjectView](o, "saveProject", `{"change":{"name":"Empfang","customer":{"name":"Stadtbibliothek","street":"Markt 2","zip":"50667","city":"Köln","email":"info@bibliothek.example","reference":"04011000-12345-34"},"rate":60}}`).Project
	id := num(p.ID)
	do[PartnerView](o, "savePartner", `{"id":`+num(p.Partner)+`,"change":{"terms":{"format":"xrechnung"}}}`)
	book := func(day, who string, minutes string) {
		do[Worked](o, "bookTime", `{"project":`+id+`,"day":"`+day+`","minutes":`+minutes+`,"activity":"Montage","note":"Tresen","person":"`+who+`"}`)
	}
	buy := func(day, text, gross string) int64 {
		t.Helper()
		e := do[ExpenseView](o, "createExpense", `{"supplier":{"name":"Holz Fink"},"number":"`+text+`","date":"`+day+`","text":"`+text+`","gross":`+gross+`,"category":"goods","project":`+id+`}`)
		return e.ID
	}
	book("2026-02-24", "Jonas Becker", "450")
	book("2026-02-25", "Aylin Demir", "90")
	wood := buy("2026-02-20", "Nussbaum", "238")
	buy("2026-03-20", "Später gekauft", "119")

	// Nobody said that costs are billed on, so they are not. The project says that there are some.
	if s := do[ProjectView](o, "getProject", `{"id":`+id+`}`).Sum; s.OpenSum != 54000 || s.Costs != 30000 {
		t.Fatalf("%+v", s)
	}
	d := do[DocumentView](o, "billProject", `{"project":`+id+`,"until":"2026-02-28","sheet":"names","costs":true,"markup":10}`)
	if d.Costs != 1 || d.Hours != 9000 || len(d.Document.Doc.Lines) != 2 || d.Document.Doc.Lines[1].Title != "Nussbaum" || d.Document.Doc.Lines[1].Price != 22000 || d.Document.Net != 76000 {
		t.Fatalf("%+v", d)
	}
	if s := do[ProjectView](o, "getProject", `{"id":`+id+`}`).Sum; s.Costs != 10000 || s.OpenSum != 11000 || !said(s.PassOn) {
		t.Fatalf("%+v", s)
	}

	// An authority wants a phone number on it. That is said before the paper goes out, not after.
	if len(d.Gaps) != 1 || !strings.Contains(d.Gaps[0].Says, "Telefonnummer") {
		t.Fatalf("%+v", d.Gaps)
	}
	do[CompanyView](o, "updateCompany", `{"change":{"seller":{"phone":"+49 221 5550130"}}}`)

	plan := put("Aufmaß.pdf", "%PDF-1.7 Aufmaß")
	o.refused("updateDocument", `{"id":`+num(d.ID)+`,"change":{"with":[`+put("brief.docx", "PK\x03\x04")+`]}}`, "cannot-go-along")
	o.refused("updateDocument", `{"id":`+num(d.ID)+`,"change":{"with":[`+put("a.csv", strings.Repeat("1;2\n", 2<<20))+`,`+put("b.csv", strings.Repeat("3;4\n", 1<<20))+`]}}`, "too-much-along")
	do[DocumentView](o, "updateDocument", `{"id":`+num(d.ID)+`,"change":{"with":[`+plan+`,`+plan+`,`+put("Aufmaß.pdf", "%PDF-1.7 zweites")+`]}}`)
	if v := do[DocumentView](o, "getDocument", `{"id":`+num(d.ID)+`,"page":true}`); v.Page.With != "Anlagen: Aufmaß, Aufmaß 2, Stundennachweis" {
		t.Fatalf("%+v", v.Page.With)
	}
	mux := http.NewServeMux()
	o.Sheet(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/hours/"+num(d.ID), nil).WithContext(o.ctx))
	if w.Code != http.StatusOK || !bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF")) {
		t.Fatalf("%d", w.Code)
	}

	d = do[DocumentView](o, "sendDocument", `{"id":`+num(d.ID)+`}`)
	var names []string
	for _, f := range o.mails[0].Files {
		names = append(names, f.Name)
	}
	if strings.Join(names, ", ") != "Rechnung 2026-001.pdf, Rechnung 2026-001.xml, Aufmaß.pdf, Aufmaß.pdf, Stundennachweis 2026-001.pdf" {
		t.Fatal(names)
	}
	// An authority takes the data alone, so the files are in it.
	_, inside, err := einvoice.Read(o.file(d.XML))
	if err != nil || len(inside) != 3 || inside[0].Name != "Aufmaß.pdf" || string(inside[1].Data) != "%PDF-1.7 zweites" || inside[2].Name != "Stundennachweis 2026-001.pdf" || !bytes.HasPrefix(inside[2].Data, []byte("%PDF")) {
		t.Fatalf("%v %d", err, len(inside))
	}
	if page := customer(o)("GET", d.Link.URL, nil).Body.String(); !strings.Contains(page, "/with-3") {
		t.Error("the customer's page does not offer the list of hours")
	}
	if got := customer(o)("GET", d.Link.URL+"/with-1", nil); got.Body.String() != "%PDF-1.7 Aufmaß" {
		t.Errorf("%d %s", got.Code, got.Body)
	}
	if got := customer(o)("GET", d.Link.URL+"/with-4", nil); got.Code != http.StatusNotFound {
		t.Error(got.Code)
	}

	// Written again it bills the same once more, with a list of its own. Its cancellation carries nothing along.
	c := do[Cancelled](o, "cancelInvoice", `{"id":`+num(d.ID)+`,"again":true}`)
	n := o.paper(c.Draft)
	if len(c.Cancellation.Doc.With) != 0 || n.Costs != 1 || n.Hours != 9000 || len(n.Doc.With) != 2 || n.Doc.Sheet != sales.Names {
		t.Fatalf("%+v %+v", c.Cancellation.Doc, n)
	}
	if _, err := o.R.Run(o.ctx, "deleteDraft", json.RawMessage(`{"id":`+num(n.ID)+`}`)); err != nil {
		t.Fatal(err)
	}
	// The next time it goes the same way without a word, and costs alone are enough.
	n = do[DocumentView](o, "billProject", `{"project":`+id+`,"until":"2026-02-28"}`)
	if n.Costs != 1 || n.Hours != 9000 || n.Doc.Sheet != sales.Names || n.Document.Net != 76000 {
		t.Fatalf("%+v", n)
	}
	o.day(2026, 3, 21)
	n = do[DocumentView](o, "billProject", `{"project":`+id+`}`)
	if n.Costs != 1 || n.Hours != 0 || n.Doc.Sheet != "" || n.Document.Net != 11000 || n.Doc.From != sales.On(2026, 3, 20) {
		t.Fatalf("%+v", n)
	}
	o.refused("billProject", `{"project":`+id+`}`, "nothing-to-bill")

	// A bill that comes late can still go on the draft. Its line and the bill stay together: without the one the other is free.
	late := buy("2026-03-21", "Griffe", "59.50")
	if v := o.paper(n.ID); len(v.More) != 1 || v.More[0].Sum != 5000 {
		t.Fatalf("%+v", v.More)
	}
	n = do[DocumentView](o, "addCosts", `{"id":`+num(n.ID)+`}`)
	if n.Costs != 2 || len(n.More) != 0 || n.Document.Net != 16500 || n.Doc.Lines[1].Bill != late {
		t.Fatalf("%+v", n)
	}
	o.refused("addCosts", `{"id":`+num(n.ID)+`}`, "nothing-to-pass-on")
	o.refused("createDocument", `{"kind":"invoice","partner":`+num(p.Partner)+`,"lines":[{"title":"Griffe","qty":1,"unit":"flat","price":50,"bill":`+num(late)+`}]}`, "passed-on")
	if c := do[DocumentView](o, "copyDocument", `{"id":`+num(n.ID)+`}`); c.Costs != 0 || c.Document.Net != 16500 {
		t.Fatalf("%+v", c)
	}
	// Said once that purchases are never billed on, nobody is reminded of them any more.
	do[ProjectView](o, "saveProject", `{"id":`+id+`,"change":{"passOn":false}}`)
	line, _ := json.Marshal(n.Doc.Lines[1:])
	if n = do[DocumentView](o, "updateDocument", `{"id":`+num(n.ID)+`,"change":{"lines":`+string(line)+`}}`); n.Costs != 1 || len(n.More) != 0 {
		t.Fatalf("%+v", n)
	}
	if v := do[ProjectView](o, "getProject", `{"id":`+id+`}`); len(v.Costs) != 1 || v.Costs[0].Text != "Später gekauft" || v.Project.Sheet != sales.Names {
		t.Fatalf("%+v", v.Costs)
	}
	if e := do[ExpenseView](o, "getExpense", `{"id":`+num(wood)+`}`); e.Gross != 23800 {
		t.Fatalf("%+v", e)
	}

	_, x := o.export(`{"first":2026,"last":2026}`)
	if row := x.tables["Ausgangsbelege"][0]; !strings.Contains(row["Anlagen"], "Stundennachweis") {
		t.Errorf("%+v", row)
	}
}
