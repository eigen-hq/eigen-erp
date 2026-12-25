package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// The contact form a company has on its own website sends here, as browsers send forms.
func TestForm(t *testing.T) {
	k, _ := shop(t, io.Discard)
	public := k.App.Public
	k.App.Public = func(k *Kit, mux *http.ServeMux) {
		public(k, mux)
		Form(k, Door{At: "POST /ask/form", PerMinute: 4, Title: words.T{De: "Frage über die Website", En: "A question on the website"}}, Front{File: "ask.html"},
			func(ctx context.Context, v Visitor, in url.Values) (string, error) {
				if _, err := v.Cookie("session"); err == nil || who.From(ctx).Via != who.Visitor {
					t.Error("it learns who is signed in here")
				}
				if in.Get("text") == "" {
					return "", fault.Bad("Worum geht es? | | Ein Satz genügt.", "What is it about? | | One sentence is enough.")
				}
				_, err := k.DB.Insert(ctx, "note", store.Set{"text": in.Get("text")})
				return "https://shop.example/thanks", err
			})
	}
	h := k.Web()
	send := func(body, kind string) *httptest.ResponseRecorder {
		return ask(h, "POST", "/ask/form", body, "Content-Type", kind, "Origin", "https://shop.example", "Sec-Fetch-Site", "cross-site", "Cookie", "session=x", "Accept-Language", "de")
	}
	const plain = "application/x-www-form-urlencoded"
	if w := send("text=Hallo", plain); w.Code != 303 || w.Header().Get("Location") != "https://shop.example/thanks" {
		t.Fatal(w.Code, w.Header(), w.Body)
	}
	if es, err := k.DB.Log(t.Context(), store.LogQuery{}, "de"); err != nil || len(es) != 1 || es[0].Title != "Frage über die Website" || es[0].Via != string(who.Visitor) {
		t.Errorf("log: %+v %v", es, err)
	}
	if w := send("--x\r\nContent-Disposition: form-data; name=\"text\"\r\n\r\nHallo\r\n--x--\r\n", "multipart/form-data; boundary=x"); w.Code != 303 {
		t.Error("the other way browsers send a form:", w.Code, w.Body)
	}
	// What is missing is asked for on our page, and what they wrote is still there.
	w := send("name=Ida+%3C/script%3E&text=", plain)
	for _, want := range []string{"Worum geht es?", `"kept":{"name":"Ida \u003c/script\u003e","text":""}`} {
		if w.Code != 400 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("no %s: %d %s", want, w.Code, w.Body)
		}
	}
	if w := send("text="+url.QueryEscape(strings.Repeat("x", 70<<10)), plain); w.Code != 413 {
		t.Error("too long:", w.Code)
	}
	if w := send("text=Hallo", plain); w.Code != 429 {
		t.Error("the fifth in a minute:", w.Code)
	}
	// The rest is as closed as before: another website can neither send there nor learn anything.
	for _, at := range []string{"/ask/api/new", "/api/addNote"} {
		if w := ask(h, "POST", at, `{"text":"Hallo"}`, "Sec-Fetch-Site", "cross-site"); w.Code != 403 {
			t.Error(at, w.Code)
		}
	}
	if w := ask(h, "GET", "/ask", ""); w.Code != 200 {
		t.Error("the page itself:", w.Code)
	}
}
