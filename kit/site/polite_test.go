package site

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
)

func TestRules(t *testing.T) {
	text := "# hello\nUser-agent: badbot\nDisallow: /\n\nUser-Agent: *\nUser-agent: other\nDisallow: /intern/ # not for you\nDisallow: /*.pdf$\nAllow: /intern/presse\nDisallow:\nSitemap: https://a.example/map.xml\n"
	for path, want := range map[string]bool{"/": true, "/impressum": true, "/intern/": false, "/intern/x": false, "/intern/presse/1": true, "/a/b.pdf": false, "/a/b.pdf?x": true} {
		if got := may(rulesOf(text), path); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
	if may(rulesOf(text+"\nUser-agent: Reader\nDisallow: /\n"), "/impressum") {
		t.Error("what is said to it by name does not count")
	}
	if !may(rulesOf("User-agent: *\nDisallow: /\n\nUser-agent: reader\nDisallow:\n"), "/") {
		t.Error("it is let in by name")
	}
}

// A website that asks programs to stay away is left alone, and is asked once for all its pages.
func TestPolite(t *testing.T) {
	robots, status, questions := "User-agent: *\nDisallow: /team\n", 200, 0
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			questions++
			w.WriteHeader(status)
			fmt.Fprint(w, robots)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<title>Hi</title>")
	}))
	defer s.Close()
	u, _ := url.Parse(s.URL)
	port, _ := strconv.Atoi(u.Port())
	r := Ours("https://127.0.0.1", u.Host)
	r.port = uint16(port)
	r.http.Transport.(*http.Transport).TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	read := func(path string) error { _, err := r.Polite(t.Context(), s.URL+path); return err }
	if err := errors.Join(read("/"), read("/imprint")); err != nil || questions != 1 {
		t.Errorf("%v, asked %d times", err, questions)
	}
	if err := read("/team"); !errors.Is(err, ErrClosed) {
		t.Errorf("it reads what it should not: %v", err)
	}
	robots = "User-agent: *\nDisallow: /\n"
	for code, want := range map[int]error{404: nil, 503: ErrClosed} {
		clear(asked.of)
		status = code
		if err := read("/"); !errors.Is(err, want) {
			t.Errorf("robots.txt answers %d: %v", code, err)
		}
	}
}
