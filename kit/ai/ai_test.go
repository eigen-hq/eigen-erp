package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
)

// Whoever opens the page hears why nobody thinks along, and no longer than it lasts.
func TestStill(t *testing.T) {
	code, turned := 404, 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if code != 200 && code != 0 {
			http.Error(w, "no such model", code)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Cell-Provider", "cell")
		if code == 0 { // it breaks off
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"J\"}}]}\n\ndata: {\"error\":\"overloaded\"}\n\n"))
			return
		}
		_, _ = w.Write([]byte("data: {\"model\":\"cell-small\",\"choices\":[{\"delta\":{\"content\":\"Ja\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	}))
	defer s.Close()
	c := &Client{}
	if f := c.Still(); f == nil || f.Code != "no-model" {
		t.Fatal("no address, yet it says it works")
	}
	c.URL, c.Turned = s.URL, func() { turned++ }
	ask := func(want string) {
		t.Helper()
		_, err := c.Chat(context.Background(), Req{Msgs: []Msg{{Role: "user", Text: "Hallo"}}, On: func(string) {}})
		f := c.Still()
		if (err == nil) != (code == 200) || want == "" && f != nil || want != "" && (f == nil || f.Code != want) {
			t.Fatalf("%d: %v, still %v, want %q", code, err, f, want)
		}
	}
	ask("no-model")
	ask("no-model")
	code = 200
	ask("")
	code = 0 // one answer that did not come is no reason to say so
	ask("")
	c.since = time.Now().Add(-time.Hour)
	ask("model-away")
	code = 200
	ask("")
	code = 400 // nor is one request it does not take
	ask("")
	ask("")
	ask("model-refuses")
	code = 401
	ask("model-locked")
	code = 402
	ask("model-unpaid")
	code = 200
	ask("")
	if b := c.Behind(); len(b) != 1 || b[0] != (Behind{"cell-small", "cell"}) {
		t.Fatal("who answered is not known:", b)
	}
	if turned != 9 {
		t.Fatalf("the pages were told %d times", turned)
	}
}

// Where the machine has no room for the speech model, one is told so and what works, and what waits is
// heard later. That the other model does not think is not said.
func TestHearAway(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no endpoints", 503) }))
	defer s.Close()
	c := &Client{URL: s.URL, Speech: "speech-to-text"}
	_, err := c.Hear(context.Background(), "said.webm", strings.NewReader("…"))
	var f *fault.Fault
	if !errors.As(err, &f) || f.Code != "speech-away" || f.Wait == 0 || c.Still() != nil {
		t.Fatal(err)
	}
}

// Claude's models from Sonnet 5.5 and Opus 5.5 on refuse a request that forces a tool, and models
// without reasoning one that names an effort. The answer still comes in its form.
func TestAskIsTakenByEveryModel(t *testing.T) {
	type sent struct {
		Model    string
		Choice   any    `json:"tool_choice"`
		Effort   string `json:"reasoning_effort"`
		Messages []struct {
			Role, Content string
			Signature     string `json:"reasoning_signature"`
		}
		Tools []struct{ Function struct{ Name string } }
	}
	var all []sent
	says := []string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in sent
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		all = append(all, in)
		no := func(text string) {
			http.Error(w, `{"type":"error","error":{"type":"invalid_request_error","message":"`+text+`"}}`, 400)
		}
		switch {
		case in.Choice != nil && in.Choice != "auto":
			no(`tool_choice: type \"tool\" and \"any\" are not supported for this model.`)
		case in.Effort != "" && in.Model == "plain":
			no("reasoning_effort: extra inputs are not permitted")
		case in.Messages[len(in.Messages)-2].Signature != "":
			no("messages.1.content.0: Invalid `signature` in `thinking` block. The block is bound to a different conversation.")
		case in.Model == "broke":
			no("Your credit balance is too low to access the API.")
		default:
			delta := `{"tool_calls":[{"index":0,"id":"c1","function":{"name":"answer","arguments":"{\"city\":\"Köln\"}"}}]}`
			if len(says) > 0 {
				text, _ := json.Marshal(says[0])
				delta, says = `{"content":`+string(text)+`}`, says[1:]
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":%s}]}\n\ndata: [DONE]\n\n", delta)
		}
	}))
	defer s.Close()
	c := &Client{URL: s.URL, Default: "claude"}
	type where struct {
		City string `json:"city"`
	}
	ask := func(model string, msgs ...Msg) error {
		t.Helper()
		all = nil
		out, err := Ask[where](context.Background(), c, Req{Model: model, Effort: "low", Msgs: msgs})
		if err == nil && out.City != "Köln" {
			t.Errorf("%s answered %+v", model, out)
		}
		return err
	}
	msgs := []Msg{{Role: "system", Text: "You read mail."}, {Role: "user", Text: "Grüße aus Köln"}}
	if err := ask("claude", msgs...); err != nil || len(all) != 1 || all[0].Effort != "low" || len(all[0].Tools) != 1 || all[0].Tools[0].Function.Name != Answer {
		t.Fatalf("%v, %+v", err, all)
	}
	if m := all[0].Messages; len(m) != 2 || !strings.HasPrefix(m[0].Content, "You read mail.") || !strings.Contains(m[0].Content, "tool "+Answer) || m[1].Content != "Grüße aus Köln" || msgs[0].Text != "You read mail." {
		t.Fatalf("it is not told to use the tool, or the caller's messages changed: %+v", m)
	}
	if err := ask("claude", msgs[1]); err != nil || len(all[0].Messages) != 2 || all[0].Messages[0].Role != "system" {
		t.Fatalf("without a prompt: %v, %+v", err, all)
	}
	// One that knows no effort is asked without, and from then on at once.
	if err := ask("plain", msgs...); err != nil || len(all) != 2 {
		t.Fatalf("%v after %d requests", err, len(all))
	}
	if err := ask("plain", msgs...); err != nil || len(all) != 1 {
		t.Fatalf("%v after %d requests, though it is known", err, len(all))
	}
	// What it thought before no longer fits what stands above it: it is asked without those thoughts.
	thought := Msg{Role: "assistant", Text: "Wo?", Signature: "s"}
	if err := ask("claude", msgs[0], thought, msgs[1]); err != nil || len(all) != 2 || all[1].Effort != "low" || all[1].Messages[1].Signature != "" || all[1].Messages[1].Content != "Wo?" {
		t.Fatalf("%v, %+v", err, all)
	}
	// Words instead of the tool: once more. The form in words will do.
	says = []string{"Das ist Köln."}
	if err := ask("claude", msgs...); err != nil || len(all) != 2 {
		t.Fatalf("%v after %d requests", err, len(all))
	}
	says = []string{"Gern: {\"city\": \"Köln\"}"}
	if err := ask("claude", msgs...); err != nil || len(all) != 1 {
		t.Fatalf("%v after %d requests", err, len(all))
	}
	// What stays wrong is not called something that passes.
	var f *fault.Fault
	if says = []string{"Köln", "Köln", "Köln"}; !errors.As(ask("claude", msgs...), &f) || f.Code != "model-unfit" || f.Wait != 0 {
		t.Fatalf("%+v", f)
	}
	if err := ask("broke", msgs...); !errors.As(err, &f) || f.Code != "model-unpaid" || f.Wait == 0 || strings.Contains(f.Says.De, "von selbst wieder") {
		t.Fatalf("%+v", f)
	}
}
