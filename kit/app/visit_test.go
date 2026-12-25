package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

type wish struct {
	Text string `json:"text"`
}

// shop is an app with a page for visitors.
func shop(t *testing.T, records io.Writer) (*Kit, http.Handler) {
	t.Helper()
	sent := 0
	a := notes(&sent)
	a.UI = fstest.MapFS{
		"index.html": {Data: []byte("<html>page")},
		"ask.html":   {Data: []byte("<!doctype html>\n<html lang=\"de\">\n<head><title>…</title></head><body></body></html>")},
	}
	a.House = func(context.Context, *Kit) House {
		return House{Website: "shop.example", Privacy: "https://shop.example/privacy", Imprint: "javascript:alert(1)"}
	}
	a.Public = func(k *Kit, mux *http.ServeMux) {
		mux.HandleFunc("GET /ask", k.Front(Front{File: "ask.html", Title: words.T{De: "Frage stellen", En: "Ask"}}))
		mux.HandleFunc("GET /ask/{token}", k.Front(Front{File: "ask.html", Inside: func(context.Context) []string {
			return []string{"www.müller.example", "https://a.example:8443/x", "b.example; script-src *", ""}
		}}))
		Visit(k, mux, Door{At: "POST /ask/api/new", PerMinute: 20, Title: words.T{De: "Frage über die Seite", En: "A question on the page"}},
			func(ctx context.Context, v Visitor, in wish) (note, error) {
				switch in.Text {
				case "":
					return note{}, fault.Bad("Worum geht es? | | Ein Satz genügt.", "What is it about? | | One sentence is enough.").With(errors.New("table note"))
				case "crash":
					return note{}, errors.New("no such column: secret_thing")
				case "key":
					return note{}, fault.New(502, "model", "Der Schlüssel des Modells ist abgelaufen. | | Trag einen neuen ein.", "The model's key has run out. | | Enter a new one.").Then("saveModel")
				case "send":
					return note{}, second(k.R.Run(ctx, "sendNote", []byte(`{"id":1}`)))
				case "admin":
					return note{Text: who.From(ctx).Sub}, second(k.R.Run(ctx, "adminThing", nil))
				}
				store.Note(ctx, "note/1", in.Text)
				id, err := k.DB.Insert(ctx, "note", store.Set{"text": in.Text})
				return note{id, v.Lang + " " + in.Text}, err
			})
		Visit(k, mux, Door{At: "GET /ask/api/at/{token}", PerMinute: 3}, func(ctx context.Context, v Visitor, _ None) (list, error) {
			if v.PathValue("token") != "good" {
				_, err := store.One[note](ctx, k.DB, `SELECT * FROM note WHERE id=-1`)
				return list{}, err
			}
			return list{}, nil
		})
	}
	setup := a.Setup
	a.Setup = func(k *Kit) error {
		op.Add(k.R, op.Op{Name: "adminThing", Kind: op.Write, Admin: true, Title: words.T{De: "x", En: "x"}, About: "x"}, func(context.Context, None) (None, error) { return None{}, nil })
		return setup(k)
	}
	k, err := New(t.Context(), a, slog.New(slog.NewTextHandler(records, nil)), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = k.DB.Close() })
	return k, k.Handler()
}

func second[T any](_ T, err error) error { return err }

func ask(h http.Handler, method, at, body string, head ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, at, strings.NewReader(body))
	if method == "POST" {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i < len(head); i += 2 {
		r.Header.Set(head[i], head[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestVisit(t *testing.T) {
	var records strings.Builder
	k, h := shop(t, &records)
	says := func(w *httptest.ResponseRecorder, status int, want string, not ...string) {
		t.Helper()
		if w.Code != status || !strings.Contains(w.Body.String(), want) {
			t.Errorf("want %d %q: %d %s", status, want, w.Code, w.Body)
		}
		for _, x := range not {
			if strings.Contains(w.Body.String(), x) {
				t.Errorf("a stranger read %q: %s", x, w.Body)
			}
		}
	}
	w := ask(h, "POST", "/ask/api/new", `{"text":"Hallo"}`, "X-Lang", "de")
	says(w, 200, `"de Hallo"`)
	if len(w.Result().Cookies()) != 0 || w.Header().Get("Cache-Control") != "no-store" {
		t.Error("cookies or a cache:", w.Header())
	}
	// It stands in the log as a visitor's, and undo takes it back like anything else.
	es, err := k.DB.Log(t.Context(), store.LogQuery{}, "de")
	if err != nil || len(es) != 1 || es[0].Via != string(who.Visitor) || es[0].BySub != "" || es[0].ByName != "" || es[0].Title != "Frage über die Seite" || es[0].Note != "Hallo" {
		t.Fatalf("log: %+v %v", es, err)
	}

	// What went wrong comes in their language, without anything of the inside.
	says(ask(h, "POST", "/ask/api/new", `{}`, "Accept-Language", "de-DE"), 400, "Worum geht es?", "table note", "raw")
	says(ask(h, "POST", "/ask/api/new", `{}`, "Accept-Language", "en-GB,de;q=0.5"), 400, "What is it about?")
	says(ask(h, "POST", "/ask/api/new", `{"text":"crash"}`, "X-Lang", "de"), 500, "Der Fehler liegt bei uns.", "secret_thing", "dir")
	says(ask(h, "POST", "/ask/api/new", `{"text":"key"}`, "X-Lang", "en"), 500, "The mistake is ours.", "key", "saveModel")
	says(ask(h, "POST", "/ask/api/new", `{"text":`), 400, "in full")
	says(ask(h, "POST", "/ask/api/new", `{"text":"`+strings.Repeat("x", 70<<10)+`"}`), 413, "a little shorter")
	says(ask(h, "POST", "/ask/api/new", `text=Hallo`, "Content-Type", "application/x-www-form-urlencoded"), 400, "in full")
	if !strings.Contains(records.String(), "secret_thing") {
		t.Error("the reason is lost:", records.String())
	}

	// A visitor may not do what is an admin's, and their word sends nothing: it waits for someone here.
	says(ask(h, "POST", "/ask/api/new", `{"text":"admin"}`), 403, "")
	says(ask(h, "POST", "/ask/api/new", `{"text":"send"}`), 200, "")
	if ps, err := k.Desk.Open(t.Context(), "anyone"); err != nil || len(ps) != 1 || ps[0].Op != "sendNote" {
		t.Errorf("cards: %+v %v", ps, err)
	}

	// Other websites get nothing, not even to read.
	for _, from := range []string{"cross-site", "same-site"} {
		if w := ask(h, "POST", "/ask/api/new", `{"text":"Hallo"}`, "Sec-Fetch-Site", from); w.Code != 403 {
			t.Error(from, w.Code)
		}
		says(ask(h, "GET", "/ask/api/at/good", "", "Sec-Fetch-Site", from, "X-Forwarded-For", from), 403, "other-site")
	}

	says(ask(h, "GET", "/ask/api/at/good", ""), 200, `{"notes":[]}`)
	records.Reset()
	says(ask(h, "GET", "/ask/api/at/wrong", "", "X-Lang", "de"), 404, "Das ist hier nicht zu finden.", "raw", "rückgängig")
	says(ask(h, "GET", "/ask/api/at/good", ""), 200, "")
	w = ask(h, "GET", "/ask/api/at/good", "", "X-Lang", "de")
	says(w, 429, "Bitte in einer Minute noch einmal versuchen.", "raw")
	if w.Header().Get("Retry-After") == "" {
		t.Error("nobody said when")
	}
	says(ask(h, "GET", "/ask/api/at/good", "", "X-Forwarded-For", "192.0.2.7"), 200, "") // someone else may
	if records.Len() > 0 {
		t.Error("a mistyped link in the records:", records.String())
	}
}

func TestDoorNeedsItsTitle(t *testing.T) {
	for _, d := range []Door{{At: "POST /x", PerMinute: 1}, {At: "GET /x"}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%+v went through", d)
				}
			}()
			Visit(&Kit{}, http.NewServeMux(), d, func(context.Context, Visitor, None) (None, error) { return None{}, nil })
		}()
	}
}

func TestFront(t *testing.T) {
	k, h := shop(t, io.Discard)
	if err := k.DB.SetSetting(t.Context(), "company", `Kaffee </script> & Söhne`); err != nil {
		t.Fatal(err)
	}
	w := ask(h, "GET", "/ask", "", "Accept-Language", "en")
	body := w.Body.String()
	for _, want := range []string{`<html lang="en"`, `<title>Ask | Kaffee &lt;/script&gt; &amp; Söhne</title>`, `Kaffee \u003c/script\u003e`, `"privacy":"https://shop.example/privacy"`, `"imprint":""`, `"logo":false`, `href="data:,"`} {
		if !strings.Contains(body, want) {
			t.Errorf("no %s in %s", want, body)
		}
	}
	p := w.Header().Get("Content-Security-Policy")
	if w.Code != 200 || !strings.Contains(p, "frame-ancestors 'none'") || strings.Contains(p, "unsafe") || w.Header().Get("X-Robots-Tag") != "noindex" || w.Header().Get("Referrer-Policy") != "no-referrer" || len(w.Result().Cookies()) != 0 {
		t.Error(w.Code, w.Header())
	}
	if w := ask(h, "GET", "/ask?lang=de", "", "Accept-Language", "en"); !strings.Contains(w.Body.String(), "<title>Frage stellen") {
		t.Error("the address names a language:", w.Body)
	}
	// Only the websites the app names show it, and a wrong name adds nothing to the policy.
	p = ask(h, "GET", "/ask/abc", "").Header().Get("Content-Security-Policy")
	if _, a, _ := strings.Cut(p, "frame-ancestors "); a != "'self' https://xn--mller-kva.example https://www.xn--mller-kva.example https://a.example:8443 https://www.a.example:8443" {
		t.Error(a)
	}
	// The logo is there for visitors once it was found, and only the company's own.
	if w := ask(h, "GET", "/visit/logo", ""); w.Code != 204 {
		t.Error("a logo from nowhere", w.Code)
	}
	if _, _, err := k.DB.Exec(t.Context(), `INSERT INTO x_logo (domain, mime, data, until) VALUES ('shop.example','image/png',x'01','2999')`); err != nil {
		t.Fatal(err)
	}
	if w := ask(h, "GET", "/visit/logo", ""); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Error(w.Code, w.Header())
	}
	if w := ask(h, "GET", "/ask", ""); !strings.Contains(w.Body.String(), `"logo":true`) || !strings.Contains(w.Body.String(), `rel="icon" href="/visit/logo"`) {
		t.Error(w.Body)
	}
}

// The company's own website may run in the same cell, where only its own reader finds it.
func TestOwnLogo(t *testing.T) {
	real := ownIcon
	defer func() { ownIcon = real }()
	ownIcon = func(_ context.Context, _, d string) ([]byte, string, error) { return []byte(d), "image/png", nil }
	k, h := shop(t, io.Discard)
	k.Demo = false
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { _ = k.Jobs.Run(ctx); close(done) }()
	defer func() { stop(); <-done }()
	if w := ask(h, "GET", "/ask", ""); !strings.Contains(w.Body.String(), `"logo":false`) {
		t.Error(w.Body)
	}
	if err := k.Jobs.Idle(ctx); err != nil {
		t.Fatal(err)
	}
	if w := ask(h, "GET", "/visit/logo", ""); w.Body.String() != "shop.example" {
		t.Error(w.Code, w.Body)
	}
}
