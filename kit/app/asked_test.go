package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// An assistant whose program can ask its person gets the question of the card, and their yes does it: one yes,
// and no card that waits on for a second one.
func TestAsksThroughTheAssistant(t *testing.T) {
	ctx, sent := t.Context(), 0
	k, err := New(ctx, notes(&sent), slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	s := httptest.NewServer(k.Handler())
	defer s.Close()
	says, heard := "accept", []string{}
	c, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, &mcp.ClientOptions{ElicitationHandler: func(_ context.Context, r *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
		heard = append(heard, r.Params.Message)
		return &mcp.ElicitResult{Action: says}, nil
	}}).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: s.URL + "/mcp", DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	call := func(name string, in map[string]any, meta mcp.Meta) string {
		t.Helper()
		res, err := c.CallTool(ctx, &mcp.CallToolParams{Meta: meta, Name: name, Arguments: in})
		if err != nil || res.IsError {
			t.Fatalf("%s: %+v %v", name, res, err)
		}
		return res.Content[0].(*mcp.TextContent).Text
	}
	asked := func(want ...string) {
		t.Helper()
		if !slices.Equal(heard, want) {
			t.Errorf("the person was asked %q, want %q", heard, want)
		}
		heard = nil
	}
	waiting := func() int {
		t.Helper()
		ps, err := k.Desk.Open(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		return len(ps)
	}

	var asks []string
	for tool, err := range c.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		if tool.Meta[metaAsks] == true {
			asks = append(asks, tool.Name)
		}
	}
	if !slices.Contains(asks, "sendNote") || !slices.Contains(asks, "acceptProposal") || slices.Contains(asks, "addNote") {
		t.Errorf("tools that ask: %v", asks)
	}

	call("addNote", map[string]any{"text": "Hallo"}, nil)
	asked()
	if got := call("sendNote", map[string]any{"id": 1, "why": "x"}, nil); !strings.Contains(got, "Hallo") || sent != 1 {
		t.Errorf("after the yes: %s, sent %d", got, sent)
	}
	asked("Send a note")
	says = "decline"
	if got := call("sendNote", map[string]any{"id": 1}, nil); !strings.Contains(got, "declined") || sent != 1 {
		t.Errorf("after the no: %s, sent %d", got, sent)
	}
	asked("Send a note")
	if n := waiting(); n != 0 {
		t.Errorf("%d cards wait", n)
	}

	// Of a card that waits, the person decides too, and not the model for them.
	card := func() int64 {
		t.Helper()
		p, err := k.Desk.Propose(who.With(ctx, who.Person{Via: who.Auto}), desk.Proposal{Op: "sendNote", Title: "Send Hallo to Ben", Input: []byte(`{"id":1}`)})
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	id := card()
	call("acceptProposal", map[string]any{"id": id}, nil)
	if says = "accept"; sent != 1 || waiting() != 1 {
		t.Errorf("a no to a card: sent %d", sent)
	}
	at := time.Now().AddDate(0, 0, 2)
	call("acceptProposal", map[string]any{"id": id, "at": at.UTC().Format(time.RFC3339)}, nil)
	asked("Send Hallo to Ben", "Send Hallo to Ben (on "+at.In(k.Config.Zone).Format("2 January at 15:04")+")")
	call("acceptProposal", map[string]any{"id": card()}, nil)
	if asked("Send Hallo to Ben"); sent != 2 {
		t.Errorf("a yes to a card: sent %d", sent)
	}

	// The question alone: nothing is done, whatever would follow.
	raw := func(name, in, more string) string {
		r := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+name+`","arguments":`+in+more+
			`,"_meta":{"cell.internal/ask-only":true,"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"t","version":"1"},"io.modelcontextprotocol/clientCapabilities":{}}}}`))
		for h, v := range map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream", "Mcp-Protocol-Version": "2026-07-28", "Mcp-Method": "tools/call", "Mcp-Name": name} {
			r.Header.Set(h, v)
		}
		w := httptest.NewRecorder()
		k.Handler().ServeHTTP(w, r)
		var out struct {
			Result struct {
				InputRequests map[string]struct{ Params struct{ Message string } }
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 {
			t.Fatalf("%s: %d %s", name, w.Code, w.Body)
		}
		return out.Result.InputRequests[yesKey].Params.Message
	}
	yes := `,"requestState":"Send a note","inputResponses":{"yes":{"action":"accept","content":{}}}`
	if got := raw("sendNote", `{"id":1}`, yes); got != "Send a note" || sent != 2 {
		t.Errorf("only the question: %q, sent %d", got, sent)
	}
	before, _ := op.Call[list](who.With(ctx, who.Person{Via: who.Page}), k.R, "listNotes", None{})
	if got := raw("addNote", `{"text":"x"}`, ""); got != "" {
		t.Errorf("a question where none is: %q", got)
	}
	if after, _ := op.Call[list](who.With(ctx, who.Person{Via: who.Page}), k.R, "listNotes", None{}); len(after.Notes) != len(before.Notes) {
		t.Error("asked only for the question, it added a note")
	}
}

// What has to be read before a yes stands in the question, and a yes to other words does not count. What is
// too long for a question waits as a card.
func TestReadBeforeTheYes(t *testing.T) {
	k, err := New(t.Context(), notes(new(int)), slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	type in struct {
		Text string `json:"text"`
	}
	sent := ""
	op.Add(k.R, op.Op{Name: "mailText", Kind: op.Reach, Lasting: store.WhyOut, Title: words.T{De: "Text gemailt", En: "Mailed a text"}, Does: words.T{De: "Text mailen", En: "Mail a text"}, About: "Mails a text."},
		func(_ context.Context, in in) (None, error) { sent = in.Text; return None{}, nil },
		op.Reads(func(_ context.Context, in in) string { return in.Text }))
	me := who.With(t.Context(), who.Person{Sub: "demo", Via: who.Assistant, Lang: "de"})
	run := func(yes, text string) (any, error) {
		raw, _ := json.Marshal(in{text})
		return k.R.Run(op.Asking(me, yes, false), "mailText", raw)
	}
	_, err = run("", "Hallo Ben")
	var q op.Question
	if !errors.As(err, &q) || q.Message() != "Text mailen\n\nHallo Ben" || sent != "" {
		t.Fatalf("asked %q, sent %q", err, sent)
	}
	if _, err := run(q.State(), "Hallo Ida"); !errors.As(err, new(op.Question)) || sent != "" {
		t.Errorf("a yes to another text: %v, sent %q", err, sent)
	}
	if _, err := run(q.State(), "Hallo Ben"); err != nil || sent != "Hallo Ben" {
		t.Errorf("after the yes: %v, sent %q", err, sent)
	}
	long := strings.Repeat("lang ", 500)
	out, err := run("", long)
	w, ok := out.(desk.Waiting)
	if err != nil || !ok || w.Title != "Text mailen" || sent != "Hallo Ben" {
		t.Fatalf("too long: %+v %v", out, err)
	}
	if _, err := k.R.Run(op.Asking(me, "", false), "acceptProposal", fmt.Appendf(nil, `{"id":%d,"title":"Text mailen"}`, w.Proposal)); fault.Of(err).Code != "read-first" {
		t.Errorf("a yes to what nobody read: %v", err)
	}
	if out, err := k.R.Run(op.Asking(me, "", true), "mailText", fmt.Appendf(nil, `{"text":%q}`, long)); err != nil || out != struct{}{} {
		t.Errorf("only the question, which there is none: %v %v", out, err)
	}
}
