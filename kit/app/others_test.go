package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eigen-hq/eigen-kit/store"
)

// asking is a model that calls other apps' tools one after another, and keeps what it was sent.
type asking struct {
	calls []string // the arguments of useOtherApp
	got   []string
}

func (a *asking) RoundTrip(r *http.Request) (*http.Response, error) {
	raw, _ := io.ReadAll(r.Body)
	n := len(a.got)
	a.got = append(a.got, string(raw))
	delta := map[string]any{"content": "Fertig."}
	if n < len(a.calls) {
		delta = map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "c", "type": "function", "function": map[string]any{"name": "useOtherApp", "arguments": a.calls[n]}}}}
	}
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": delta}}})
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: " + string(b) + "\n\ndata: [DONE]\n\n")), Request: r}, nil
}

// One app's agent works in another as the person, and what leaves the house there waits there.
func TestOtherApps(t *testing.T) {
	ctx := t.Context()
	sent, deleted := 0, 0
	shop := notes(&sent)
	shop.Title = "Eigen Notes"
	there, err := New(ctx, shop, slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer there.DB.Close()
	ts := httptest.NewServer(there.Handler())
	defer ts.Close()

	// The gateway: the other app's tools and those of a wiki that is none of ours, each with its app in front.
	c, err := mcp.NewClient(&mcp.Implementation{Name: "gateway", Version: "1"}, nil).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: ts.URL + "/mcp", DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	gate := mcp.NewServer(&mcp.Implementation{Name: "gateway", Version: "1"}, nil)
	for tool, err := range c.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		x := *tool
		x.Name = "notes_" + tool.Name
		gate.AddTool(&x, func(ctx context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return c.CallTool(ctx, &mcp.CallToolParams{Name: tool.Name, Arguments: r.Params.Arguments})
		})
	}
	say := func(text string, n *int) mcp.ToolHandler {
		return func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			*n++
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil
		}
	}
	read := 0
	gate.AddTool(&mcp.Tool{Name: "wiki_readPage", Description: "Reads a page. And more.", InputSchema: map[string]any{"type": "object"}, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, Title: "Read a page"}}, say("Plain words.", &read))
	gate.AddTool(&mcp.Tool{Name: "wiki_deletePage", Description: "Deletes a page.", InputSchema: map[string]any{"type": "object"}}, say("Gone.", &deleted))
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return gate }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"access_token":"t","expires_in":300}`)
	})
	gs := httptest.NewServer(mux)
	defer gs.Close()

	model := &asking{calls: []string{
		`{"tool":"notes_addNote","input":{"text":"Von drüben"}}`,
		`{"tool":"notes_addNote","input":{"words":"x"}}`,
		`{"tool":"notes_sendNote","input":"{\"id\":1,\"why\":\"Ben wartet.\"}"}`,
		`{"tool":"notes_acceptProposal","input":{"id":1}}`,
		`{"tool":"wiki_readPage"}`,
		`{"tool":"wiki_deletePage"}`,
	}}
	mine := notes(new(int))
	mine.DemoModel = func(*Kit) http.RoundTripper { return model }
	k, err := New(ctx, mine, slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	k.Cell.Tools, k.Cell.TokenURL = gs.URL+"/mcp", gs.URL+"/token"
	k.Cell.Token = func(context.Context, string) (string, error) { return "mine", nil }
	s := httptest.NewServer(k.Handler())
	defer s.Close()
	call := func(name, in string, out any) {
		t.Helper()
		r, _ := http.NewRequest("POST", s.URL+"/api/"+name, strings.NewReader(in))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept-Language", "de")
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if err := json.NewDecoder(res.Body).Decode(out); err != nil || res.StatusCode != 200 {
			t.Fatal(name, res.StatusCode, err)
		}
	}
	var talk struct {
		Talk  struct{ ID int64 }
		Turns []struct {
			Text  string
			Steps []struct {
				Title string
				OK    bool
			}
		}
		Running bool
	}
	call("say", `{"text":"Schreib Ben drüben eine Notiz"}`, &talk)
	for range 200 {
		in, _ := json.Marshal(map[string]any{"talk": talk.Talk.ID})
		if call("getTalk", string(in), &talk); !talk.Running {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(talk.Turns) != 2 || talk.Turns[1].Text != "Fertig." || len(model.got) != 7 {
		t.Fatalf("%+v after %d", talk, len(model.got))
	}
	for i, want := range []struct {
		title string
		ok    bool
	}{{"Eigen Notes: Add a note", true}, {"Eigen Notes: Add a note", false}, {"Eigen Notes: Send a note", true}, {"In den anderen Apps nachgesehen", false}, {"wiki: Read a page", true}, {"In den anderen Apps nachgesehen", false}} {
		if s := talk.Turns[1].Steps[i]; s.Title != want.title || s.OK != want.ok {
			t.Errorf("step %d: %+v, not %+v", i, s, want)
		}
	}
	if sent != 0 || deleted != 0 || read != 1 {
		t.Errorf("sent %d, deleted %d, read %d", sent, deleted, read)
	}
	if ns, err := store.All[note](ctx, there.DB, `SELECT * FROM note`); err != nil || len(ns) != 1 {
		t.Errorf("notes over there: %+v %v", ns, err)
	}
	var last struct {
		Messages []struct {
			Role    string
			Content any
		}
		Tools []struct {
			Function struct{ Name, Description string }
		}
	}
	if err := json.Unmarshal([]byte(model.got[6]), &last); err != nil {
		t.Fatal(err)
	}
	about := last.Tools[len(last.Tools)-1].Function.Description
	for _, x := range []string{"Eigen Notes:", "- notes_addNote(text): Adds a note.", "- notes_sendNote(id, ", "- wiki_readPage(): Reads a page.\n"} {
		if !strings.Contains(about, x) {
			t.Errorf("the list lacks %q:\n%s", x, about)
		}
	}
	for _, x := range []string{"acceptProposal", "getMe", "deletePage"} {
		if strings.Contains(about, x) {
			t.Errorf("the list offers %s:\n%s", x, about)
		}
	}
	var answers []string
	for _, m := range last.Messages {
		if m.Role == "tool" {
			raw, _ := json.Marshal(m.Content)
			answers = append(answers, string(raw))
		}
	}
	for i, x := range []string{"Von drüben", "takes", "waits there for their yes", "given in the other app", "Plain words.", "no tool"} {
		if !strings.Contains(answers[i], x) {
			t.Errorf("answer %d lacks %q: %s", i, x, answers[i])
		}
	}
}
