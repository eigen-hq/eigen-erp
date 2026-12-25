package site

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The company's website stands behind the same door as the app. Only it is read there, however one is led.
func TestOurs(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, "https://"+strings.Replace(r.Host, "127.0.0.1", "localhost", 1)+"/", http.StatusFound)
		case "/old":
			w.Header().Set("Content-Type", "text/html; charset=iso-8859-1")
			fmt.Fprint(w, "<title>Caf\xe9</title><p>Gr\xfc\xdfe")
		case "/none":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<title>Bäcker &amp; Sohn</title><script>x()</script><nav><a href="/imprint?a=1&amp;b=2#top">Imprint</a></nav><p>We bake.</p><a href="/imprint?a=1&amp;b=2">Again</a><a href="https://elsewhere.example/">Out</a><a href="mailto:a@b.example">Mail</a>`)
		}
	}))
	defer s.Close()
	u, _ := url.Parse(s.URL)
	port, _ := strconv.Atoi(u.Port())
	ours := func(door, address string) *Reader {
		r := Ours(door, address)
		r.port = uint16(port)
		r.http.Transport.(*http.Transport).TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
		return r
	}
	r := ours("https://127.0.0.1", u.Host)
	p, err := r.Read(t.Context(), "http://"+u.Host) // http is tried by https first
	if err != nil || p.Title != "Bäcker & Sohn" || !strings.HasPrefix(p.Text, "We bake.") {
		t.Fatalf("%+v %v", p, err)
	}
	if want := []string{s.URL + "/imprint?a=1&b=2"}; !slices.Equal(p.Links, want) {
		t.Errorf("links: %q", p.Links)
	}
	if p, err := r.Read(t.Context(), s.URL+"/old"); err != nil || p.Title != "Café" || p.Text != "Grüße" {
		t.Errorf("an old page: %+v %v", p, err)
	}
	if _, err := r.Read(t.Context(), s.URL+"/none"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("no page: %v", err)
	}
	other := ours("https://127.0.0.1", u.Host)
	other.port++
	for what, try := range map[string]func() error{
		"another host by a redirect": func() error { _, err := r.Read(t.Context(), s.URL+"/away"); return err },
		"another host by name": func() error {
			_, err := r.Read(t.Context(), "https://localhost:"+u.Port())
			return err
		},
		"not where the app is": func() error {
			_, err := ours("https://192.0.2.7", u.Host).Read(t.Context(), s.URL)
			return err
		},
		"no app address": func() error { _, err := ours("", u.Host).Read(t.Context(), s.URL); return err },
		"another port":   func() error { _, err := other.Read(t.Context(), s.URL); return err },
		"anyone's page":  func() error { _, err := Read(t.Context(), s.URL); return err },
	} {
		if err := try(); err == nil || !strings.Contains(err.Error(), "not on the internet") {
			t.Errorf("%s: %v", what, err)
		}
	}
}
