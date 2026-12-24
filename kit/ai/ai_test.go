package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Whoever opens the page hears why nobody thinks along, and no longer than it lasts.
func TestStill(t *testing.T) {
	code, turned := 404, 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if code != 200 {
			http.Error(w, "no such model", code)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"Ja\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	}))
	defer s.Close()
	c := &Client{}
	if f := c.Still(); f == nil || f.Code != "no-model" {
		t.Fatal("no address, yet it says it works")
	}
	c.URL, c.Turned = s.URL, func() { turned++ }
	ask := func(want string) {
		t.Helper()
		_, err := c.Chat(context.Background(), Req{Msgs: []Msg{{Role: "user", Text: "Hallo"}}})
		f := c.Still()
		if (err == nil) != (code == 200) || want == "" && f != nil || want != "" && (f == nil || f.Code != want) {
			t.Fatalf("%d: %v, still %v, want %q", code, err, f, want)
		}
	}
	ask("no-model")
	ask("no-model")
	code = 200
	ask("")
	code = 400 // one answer that did not come is no reason to say so
	ask("")
	c.since = time.Now().Add(-time.Hour)
	ask("model-away")
	code = 200
	ask("")
	if turned != 4 {
		t.Fatalf("the pages were told %d times", turned)
	}
}
