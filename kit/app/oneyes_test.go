package app

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/agent"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/who"
)

// asker is a model that asks in words whether it shall send, and does what it is told after that.
type asker struct{ heard []string }

func (m *asker) RoundTrip(r *http.Request) (*http.Response, error) {
	raw, _ := io.ReadAll(r.Body)
	var in struct {
		Messages []struct {
			Role    string `json:"role"`
			Content any    `json:"content"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(raw, &in)
	last := in.Messages[len(in.Messages)-1]
	text, _ := last.Content.(string)
	m.heard = append(m.heard, last.Role+": "+text)
	say := func(s string) string { x, _ := json.Marshal(s); return `{"content":` + string(x) + `}` }
	use := func(name, args string) string {
		x, _ := json.Marshal(args)
		return `{"tool_calls":[{"index":0,"id":"c` + name + `","type":"function","function":{"name":"` + name + `","arguments":` + string(x) + `}}]}`
	}
	delta := ""
	switch {
	case last.Role == "user" && strings.HasPrefix(text, "Schreib"):
		delta = say("Die Notiz ist fertig.\n\nSoll ich sie an Ben schicken?")
	case last.Role == "user" && strings.HasPrefix(text, "[A rule"):
		delta = use("sendNote", `{"id":1}`)
	case last.Role == "tool" && strings.Contains(text, `"waits":true`):
		delta = say("Die Notiz an Ben liegt bereit.")
	case last.Role == "user" && strings.HasPrefix(text, "Ja"):
		delta = use("acceptProposal", `{"id":1,"title":"Notiz senden"}`)
	default:
		delta = say("Ist raus. Soll ich dich morgen erinnern?")
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(`data: {"choices":[{"delta":` + delta + `}]}` + "\n\ndata: [DONE]\n\n")), Request: r}, nil
}

// What goes out comes as a card with the first answer, also where the model would rather ask in words: one yes is enough.
func TestOneYes(t *testing.T) {
	sent, model := 0, &asker{}
	a := notes(&sent)
	a.DemoModel = func(*Kit) http.RoundTripper { return model }
	k, err := New(t.Context(), a, slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	me := who.With(t.Context(), who.Person{Sub: "demo", Via: who.Page, Lang: "de"})
	if _, err := op.Call[note](me, k.R, "addNote", map[string]any{"text": "Hallo Ben"}); err != nil {
		t.Fatal(err)
	}
	type talk struct {
		Talk    agent.Talk   `json:"talk"`
		Turns   []agent.Turn `json:"turns"`
		Running bool         `json:"running"`
	}
	id := int64(0)
	say := func(text string) agent.Turn {
		t.Helper()
		look := func(name string, in map[string]any) (w talk) {
			out, err := k.R.Run(me, name, must(json.Marshal(in)))
			if err != nil {
				t.Fatal(err)
			}
			_ = json.Unmarshal(must(json.Marshal(out)), &w)
			return w
		}
		in := map[string]any{"text": text}
		if id != 0 {
			in["talk"] = id
		}
		id = look("say", in).Talk.ID
		for range 200 {
			if w := look("getTalk", map[string]any{"talk": id}); !w.Running {
				return w.Turns[len(w.Turns)-1]
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("no answer")
		return agent.Turn{}
	}
	if x := say("Schreib Ben eine Notiz"); len(x.Cards) != 1 || x.Text != "Die Notiz an Ben liegt bereit." || sent != 0 {
		t.Fatalf("no card with the first answer: %+v, sent %d", x, sent)
	}
	if say("Ja, bitte schicken"); sent != 1 {
		t.Fatalf("one yes was not enough: sent %d, %q", sent, model.heard)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
