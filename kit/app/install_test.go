package app

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInstall(t *testing.T) {
	k, err := New(t.Context(), clock(), slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	s := httptest.NewServer(k.Handler())
	defer s.Close()
	get := func(path string) (string, http.Header) {
		t.Helper()
		r, _ := http.NewRequest("GET", s.URL+path, nil)
		r.Header.Set("Accept-Language", "de")
		res, err := http.DefaultClient.Do(r)
		if err != nil || res.StatusCode != 200 {
			t.Fatal(path, res, err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return string(raw), res.Header
	}
	var m struct {
		Name       string
		Background string `json:"background_color"`
		Icons      []struct{ Src string }
		Shortcuts  []struct{ Name, URL string }
		Share      struct{ Action string } `json:"share_target"`
	}
	raw, h := get("/manifest.webmanifest?tone=paper")
	if err := json.Unmarshal([]byte(raw), &m); err != nil || h.Get("Content-Type") != "application/manifest+json" || m.Name != "Clock" || m.Background != "#ffffff" || len(m.Icons) != 2 || m.Shortcuts[0].Name != "Kommen" || m.Share.Action != "/share" {
		t.Fatal(raw, h)
	}
	page, _ := get("/")
	if !strings.Contains(page, `rel="manifest"`) || !strings.Contains(page, `content="Clock"`) || strings.Contains(page, "apple-touch-icon") {
		t.Fatal(page)
	}
	worker, h := get("/sw.js")
	if h.Get("Cache-Control") != "no-cache" || !strings.Contains(worker, `"files":["/assets/index-1.css","/assets/index-1.js","/assets/other-1.css","/assets/own-1.woff2"]`) {
		t.Fatal(worker)
	}
}
