package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/table"
	"github.com/eigen-hq/eigen-kit/words"
)

// heard is a model that keeps what it was asked.
type heard struct{ asked chan string }

func (h heard) RoundTrip(r *http.Request) (*http.Response, error) {
	b, _ := io.ReadAll(r.Body)
	h.asked <- string(b)
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(`data: {"choices":[{"delta":{"content":"Gelesen."}}]}` + "\n\ndata: [DONE]\n\n")), Request: r}, nil
}

func TestTable(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	asked := make(chan string, 1)
	a := App{Name: "notes", Title: "Notes", Version: "1", Migrations: fstest.MapFS{"001_notes.sql": {Data: []byte(`CREATE TABLE note (id INTEGER PRIMARY KEY);`)}},
		DemoModel: func(*Kit) http.RoundTripper { return heard{asked} },
		Setup: func(k *Kit) error {
			type in struct {
				Q string `json:"q,omitempty"`
			}
			answer := func(_ context.Context, in in) (table.Sheet, error) {
				return table.Sheet{Name: "Kunden: Köln/Bonn", Head: []string{"Firma", "Umsatz"}, Rows: [][]any{{"Müller " + in.Q, table.Amount(123450)}}}, nil
			}
			op.Add(k.R, op.Op{Name: "exportNotes", Kind: op.Read, Title: words.T{De: "Als Tabelle", En: "As a table"}, About: "All notes as a table."}, answer)
			op.Add(k.R, op.Op{Name: "changeNotes", Kind: op.Write, Title: words.T{De: "Ändern", En: "Change"}, About: "Changes them."}, answer)
			return nil
		}}
	k, err := New(ctx, a, slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	s := httptest.NewServer(k.Handler())
	defer s.Close()
	get := func(path string) (*http.Response, []byte) {
		t.Helper()
		r, _ := http.NewRequest("GET", s.URL+path, nil)
		r.Header.Set("X-Lang", "de")
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res, b
	}
	today := time.Now().In(k.Config.Zone).Format(time.DateOnly)
	res, file := get("/api/table/exportNotes.xlsx?in=" + url.QueryEscape(`{"q":"Bau"}`))
	if d := res.Header.Get("Content-Disposition"); res.StatusCode != 200 || !strings.Contains(d, "K%C3%B6ln%20Bonn%20"+today+".xlsx") {
		t.Fatal(res.StatusCode, d)
	}
	tab, ok, err := table.Open("x.xlsx", file)
	if !ok || err != nil || tab.Rows[1][0] != "Müller Bau" || tab.Rows[1][1] != "1234.5" {
		t.Fatalf("%q %v %v", tab.Rows, ok, err)
	}
	if res, b := get("/api/table/exportNotes.csv"); res.StatusCode != 200 || string(b) != "\ufeffFirma;Umsatz\r\nMüller ;1234,50\r\n" {
		t.Errorf("%d %q", res.StatusCode, b)
	}
	if es, err := k.DB.Log(ctx, store.LogQuery{}, "de"); err != nil || len(es) != 2 || es[0].Op != "exportNotes" || es[0].Note != "Kunden: Köln/Bonn: 1" || es[0].Lasting == "" {
		t.Errorf("who took it along: %+v %v", es, err)
	}
	for path, code := range map[string]string{"changeNotes.xlsx": "no-table", "say.csv?in=%7B%22text%22:%22x%22%7D": "no-table", "getMe.xlsx": "no-table", "exportNotes.pdf": "no-table", "exportNotes": "no-table", "nothing.csv": "no-such-operation", "exportNotes.csv?in=%7B": "input", "exportNotes.csv?in=%7B%22x%22:1%7D": "input"} {
		var f map[string]string
		if res, b := get("/api/table/" + path); res.StatusCode < 400 || json.Unmarshal(b, &f) != nil || f["code"] != code || f["error"] == "" || res.Header.Get("Content-Disposition") != "" {
			t.Errorf("%s: %d %s", path, res.StatusCode, b)
		}
	}
	// An AI gets the same as it is.
	if out, err := k.R.Run(ctx, "exportNotes", nil); err != nil {
		t.Error(err)
	} else if b, _ := json.Marshal(out); string(b) != `{"name":"Kunden: Köln/Bonn","head":["Firma","Umsatz"],"rows":[["Müller ",1234.50]]}` {
		t.Errorf("%s", b)
	}

	// The agent reads the table somebody drops into the talk.
	var form bytes.Buffer
	m := multipart.NewWriter(&form)
	w, _ := m.CreateFormFile("file", "Kunden.xlsx")
	_, _ = w.Write(file)
	_ = m.Close()
	up, err := http.Post(s.URL+"/api/files", m.FormDataContentType(), &form)
	if err != nil {
		t.Fatal(err)
	}
	defer up.Body.Close()
	var f struct{ ID int64 }
	if err := json.NewDecoder(up.Body).Decode(&f); err != nil || f.ID == 0 {
		t.Fatal(f, err)
	}
	raw, _ := json.Marshal(map[string]any{"text": "Was steht da?", "files": []int64{f.ID}})
	if res, err := http.Post(s.URL+"/api/say", "application/json", bytes.NewReader(raw)); err != nil || res.StatusCode != 200 {
		t.Fatal(res, err)
	}
	select {
	case q := <-asked:
		if !strings.Contains(q, `Firma\tUmsatz\nMüller Bau\t1234.5`) {
			t.Errorf("the model got %s", q)
		}
	case <-time.After(5 * time.Second):
		t.Error("the model was not asked")
	}
}
