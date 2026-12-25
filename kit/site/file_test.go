package site

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
)

func TestFetch(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		switch r.URL.Path {
		case "/Preise 2027.pdf":
			h.Set("Content-Type", "application/pdf")
		case "/get":
			h.Set("Content-Type", "text/html")
			h.Set("Content-Disposition", `attachment; filename="../../Liste.csv"`)
		case "/notes":
			h.Set("Content-Type", "text/plain; charset=utf-8")
		case "/moved":
			http.Redirect(w, r, "/notes", http.StatusFound)
			return
		case "/login":
			h.Set("Content-Type", "text/html; charset=utf-8")
		default:
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("0123456789"))
	}))
	defer s.Close()
	u, _ := url.Parse(s.URL)
	port, _ := strconv.Atoi(u.Port())
	r := Ours("https://127.0.0.1", u.Host)
	r.port = uint16(port)
	r.http.Transport.(*http.Transport).TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	for path, want := range map[string]string{"/Preise%202027.pdf": "Preise 2027.pdf", "/get": "Liste.csv", "/notes": "notes.txt", "/moved": "notes.txt"} {
		data, name, err := r.Fetch(t.Context(), s.URL+path, 10)
		if err != nil || string(data) != "0123456789" || name != want {
			t.Errorf("%s: %q %q %v", path, name, data, err)
		}
	}
	if _, _, err := r.Fetch(t.Context(), s.URL+"/login", 10); err != ErrPage {
		t.Error("a page was taken for a file:", err)
	}
	if _, _, err := r.Fetch(t.Context(), s.URL+"/notes", 9); err != ErrBig {
		t.Error("too big:", err)
	}
	for _, bad := range []string{s.URL + "/none", "ftp://127.0.0.1/x", "https://localhost:" + u.Port() + "/notes"} {
		if _, _, err := r.Fetch(t.Context(), bad, 10); err == nil {
			t.Error("came:", bad)
		}
	}
}
