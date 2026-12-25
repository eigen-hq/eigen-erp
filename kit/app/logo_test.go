package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/site"
	"github.com/eigen-hq/eigen-kit/store"
)

// A logo is looked for once, in the background, and what came of it is kept, also that there is none.
func TestLogo(t *testing.T) {
	var asked atomic.Int32
	real := icon
	defer func() { icon = real }()
	icon = func(_ context.Context, d string) ([]byte, string, error) {
		asked.Add(1)
		switch d {
		case "shop.example":
			return []byte("<svg/>"), "image/svg+xml", nil
		case "plain.example":
			return nil, "", site.ErrNone
		}
		return nil, "", errors.New("nobody answers")
	}
	sent := 0
	k, err := New(t.Context(), notes(&sent), slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { _ = k.Jobs.Run(ctx); close(done) }()
	defer func() { stop(); <-done }()
	h := k.Handler()
	get := func(d string, status int) (http.Header, string) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/logo/"+d, nil))
		if w.Code != status {
			t.Errorf("%s: %d %s", d, w.Code, w.Body)
		}
		b, _ := io.ReadAll(w.Body)
		return w.Header(), string(b)
	}
	idle := func() {
		t.Helper()
		if err := k.Jobs.Idle(ctx); err != nil {
			t.Fatal(err)
		}
	}
	// The example asks nobody.
	get("shop.example", 204)
	idle()
	if asked.Load() != 0 {
		t.Fatal("the example went out")
	}
	k.Demo = false
	for range 3 {
		if h, _ := get("WWW.Shop.example", 204); h.Get("Cache-Control") != "no-store" {
			t.Error("not looked yet:", h)
		}
	}
	idle()
	head, b := get("shop.example", 200)
	if b != "<svg/>" || head.Get("Content-Type") != "image/svg+xml" || !strings.Contains(head.Get("Content-Security-Policy"), "default-src 'none'") || head.Get("X-Content-Type-Options") != "nosniff" {
		t.Error(b, head)
	}
	for _, d := range []string{"plain.example", "gone.example"} {
		get(d, 204)
		idle()
		if h, _ := get(d, 204); !strings.Contains(h.Get("Cache-Control"), "3600") {
			t.Error(d, h)
		}
	}
	idle()
	if n := asked.Load(); n != 3 {
		t.Error("asked", n, "times")
	}
	// What stands before a company's domain could carry words to whoever runs it. Only the domain is asked.
	get("the-price-is-4000.shop.example", 204)
	get("co.uk", 204)
	idle()
	if _, b := get("the-price-is-4000.shop.example", 200); b != "<svg/>" || asked.Load() != 4 {
		t.Error("below a domain:", b, asked.Load())
	}
	for d, days := range map[string]int{"shop.example": 30, "plain.example": 30, "gone.example": 1} {
		x, err := k.kept(ctx, d)
		if left := time.Until(store.Parse(x.Until)); err != nil || left > time.Duration(days*25)*time.Hour || left < time.Duration(days*23)*time.Hour {
			t.Error(d, x.Until, err)
		}
	}
	// Later nobody answers there: the one it has stays.
	icon = func(context.Context, string) ([]byte, string, error) { return nil, "", errors.New("away") }
	if _, _, err := k.DB.Exec(ctx, `UPDATE x_logo SET until=?`, store.Time(time.Now().Add(-time.Hour))); err != nil {
		t.Fatal(err)
	}
	get("shop.example", 200)
	idle()
	if _, b := get("shop.example", 200); b != "<svg/>" {
		t.Error("lost it:", b)
	}
	get("gmail.com", 204)
	for _, d := range []string{"localhost", "10.0.0.1", "a_b.example", "-a.example", "a..example", strings.Repeat("a.", 130) + "de"} {
		get(d, 400)
	}
	idle()
	if es, err := k.DB.Log(ctx, store.LogQuery{Limit: 10}, "en"); err != nil || len(es) != 0 {
		t.Error("in the log:", es, err)
	}
}
