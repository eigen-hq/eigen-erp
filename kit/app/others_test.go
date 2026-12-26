package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eigen-hq/eigen-kit/agent"
	"github.com/eigen-hq/eigen-kit/cell"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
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

// gateway stands for the platform's: the other app's tools with its name in front, for everybody. asks: it lets
// that app's questions through to who can ask the person.
func gateway(t *testing.T, there *Kit, asks bool) (*mcp.Server, *cell.Cell) {
	t.Helper()
	ctx := t.Context()
	ts := httptest.NewServer(there.Handler())
	t.Cleanup(ts.Close)
	dial := func(o *mcp.ClientOptions) *mcp.ClientSession {
		c, err := mcp.NewClient(&mcp.Implementation{Name: "gateway", Version: "1"}, o).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: ts.URL + "/mcp", DisableStandaloneSSE: true}, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
	c := dial(nil)
	asking := dial(&mcp.ClientOptions{Capabilities: &mcp.ClientCapabilities{Elicitation: &mcp.ElicitationCapabilities{Form: &mcp.FormElicitationCapabilities{}}}, MultiRoundTrip: &mcp.MultiRoundTripOptions{Disabled: true}})
	gate := mcp.NewServer(&mcp.Implementation{Name: "gateway", Version: "1"}, nil)
	for tool, err := range c.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		x := *tool
		x.Name = "notes_" + tool.Name
		gate.AddTool(&x, func(ctx context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			if can := r.ClientCapabilities(); asks && can != nil && can.Elicitation != nil {
				return asking.CallTool(ctx, &mcp.CallToolParams{Name: tool.Name, Arguments: r.Params.Arguments, InputResponses: r.Params.InputResponses, RequestState: r.Params.RequestState})
			}
			return c.CallTool(ctx, &mcp.CallToolParams{Name: tool.Name, Arguments: r.Params.Arguments})
		})
	}
	mux := http.NewServeMux()
	way := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return gate }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	if asks { // that app alone, and all of them with one that knows only an older MCP, which then holds for all
		mux.Handle("/mcp/notes", way)
	}
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if asks && r.Header.Get("Mcp-Method") == "server/discover" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"error":{"code":-32601,"message":"no method server/discover"}}`)
			return
		}
		way.ServeHTTP(w, r)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"access_token":"t","expires_in":300}`)
	})
	gs := httptest.NewServer(mux)
	t.Cleanup(gs.Close)
	return gate, &cell.Cell{Tools: gs.URL + "/mcp", TokenURL: gs.URL + "/token", Token: func(context.Context, string) (string, error) { return "mine", nil }}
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
	// Beside it a wiki that is none of ours. This gateway is one that knows no questions.
	gate, via := gateway(t, there, false)
	say := func(text string, n *int) mcp.ToolHandler {
		return func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			*n++
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil
		}
	}
	read := 0
	gate.AddTool(&mcp.Tool{Name: "wiki_readPage", Description: "Reads a page. And more.", InputSchema: map[string]any{"type": "object"}, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, Title: "Read a page"}}, say("Plain words.", &read))
	gate.AddTool(&mcp.Tool{Name: "wiki_deletePage", Description: "Deletes a page.", InputSchema: map[string]any{"type": "object"}}, say("Gone.", &deleted))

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
	k.Cell.Tools, k.Cell.TokenURL, k.Cell.Token = via.Tools, via.TokenURL, via.Token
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

// What another app wants a yes for lies here, in its words, and one yes here does it there: in words as on the
// card. What was changed there since comes back as it is now, and nothing goes out.
func TestOneYesForAnotherApp(t *testing.T) {
	ctx := t.Context()
	var sent []string
	shop := notes(new(int))
	shop.Title = "Eigen Notes"
	setup := shop.Setup
	shop.Setup = func(k *Kit) error {
		type in struct {
			ID int64 `json:"id"`
		}
		text := func(ctx context.Context, id int64) string {
			n, _ := store.One[note](ctx, k.DB, `SELECT * FROM note WHERE id = ?`, id)
			return n.Text
		}
		op.Add(k.R, op.Op{Name: "mailNote", Kind: op.Reach, Lasting: "It is out.", Title: words.T{De: "Notiz gemailt", En: "Mailed a note"}, About: "Mails a note."},
			func(ctx context.Context, in in) (note, error) {
				sent = append(sent, text(ctx, in.ID))
				return note{ID: in.ID}, nil
			},
			op.Card(func(ctx context.Context, in in) (string, string) {
				return "Mail „" + text(ctx, in.ID) + "“ to Ben", ""
			}),
			op.Reads(func(context.Context, in) string { return "Hello Ben,\n\nhere it is." }))
		return setup(k)
	}
	there, err := New(ctx, shop, slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer there.DB.Close()
	_, via := gateway(t, there, true)

	model := &teller{}
	mine := notes(new(int))
	mine.DemoModel = func(*Kit) http.RoundTripper { return model }
	k, err := New(ctx, mine, slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	k.Cell.Tools, k.Cell.TokenURL, k.Cell.Token = via.Tools, via.TokenURL, via.Token
	me := who.With(ctx, who.Person{Sub: "ann", Via: who.Page, Lang: "en"})
	run := func(name string, in map[string]any, out any) error {
		raw, _ := json.Marshal(in)
		got, err := k.R.Run(me, name, raw)
		if err == nil {
			raw, _ = json.Marshal(got)
			err = json.Unmarshal(raw, out)
		}
		return err
	}
	var talk struct {
		Talk    struct{ ID int64 }
		Running bool
	}
	say := func(text string) {
		t.Helper()
		err := run("say", map[string]any{"text": text, "talk": talk.Talk.ID}, &talk)
		for talk.Running = true; err == nil && talk.Running; time.Sleep(10 * time.Millisecond) {
			err = run("getTalk", map[string]any{"talk": talk.Talk.ID}, &talk)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	cards := func(state string) []desk.Proposal {
		t.Helper()
		var l struct{ Proposals []desk.Proposal }
		if err := run("listProposals", map[string]any{"state": state}, &l); err != nil {
			t.Fatal(err)
		}
		return l.Proposals
	}

	model.next = []string{`useOtherApp {"tool":"notes_addNote","input":{"text":"Milk"}}`, `useOtherApp {"tool":"notes_mailNote","input":{"id":1}}`, `useOtherApp {"tool":"notes_mailNote","input":{"id":1}}`}
	say("Mail Ben the note about milk")
	open := cards("open")
	if len(open) != 1 || open[0].Title != "Mail „Milk“ to Ben" || !strings.Contains(string(open[0].Input), "here it is.") || len(sent) != 0 {
		t.Fatalf("%+v, sent %v", open, sent)
	}
	if n, _ := store.One[int](ctx, there.DB, `SELECT count(*) FROM proposal`); n != 0 {
		t.Errorf("%d cards wait over there too", n)
	}

	// Their yes is to what stands on the card. It was changed since.
	if err := there.DB.Update(ctx, "note", 1, store.Set{"text": "Oats"}); err != nil {
		t.Fatal(err)
	}
	if err := run("acceptProposal", map[string]any{"id": open[0].ID}, new(any)); fault.Of(err).Code != "asks-anew" || len(sent) != 0 {
		t.Fatalf("%v, sent %v", err, sent)
	}
	if open = cards("open"); len(open) != 1 || open[0].Title != "Mail „Oats“ to Ben" {
		t.Fatalf("%+v", open)
	}

	// A yes in words is one too.
	model.next = []string{fmt.Sprintf(`getProposal {"id":%d}`, open[0].ID)}
	say("Show me again")
	model.next = []string{fmt.Sprintf(`acceptProposal {"id":%d,"title":"Mail „Oats“ to Ben"}`, open[0].ID)}
	say("Yes")
	if len(sent) != 1 || sent[0] != "Oats" || len(cards("open")) != 0 || len(cards("done")) != 1 {
		t.Errorf("sent %v, open %+v; it heard %s", sent, cards("open"), model.heard)
	}
	// It went out, and the answer got lost on the way. Nobody is told that nothing happened, and once more is
	// not twice.
	model.next = []string{`useOtherApp {"tool":"notes_mailNote","input":{"id":1}}`}
	say("And once more")
	open = cards("open")
	k.Cell.HTTP = &http.Client{Transport: deaf{"tools/call"}}
	if err := run("acceptProposal", map[string]any{"id": open[0].ID}, new(any)); fault.Of(err).Code != "not-sure" || len(sent) != 2 {
		t.Errorf("%v, sent %v", err, sent)
	}
	k.Cell.HTTP = nil
	if err := run("acceptProposal", map[string]any{"id": open[0].ID}, new(any)); err != nil || len(sent) != 2 || len(cards("done")) != 2 {
		t.Errorf("%v, sent %v", err, sent)
	}
	// No AI writes the words on such a card by itself.
	if k.R.Tool(who.As(me, who.Chat), agent.StepThere) != nil {
		t.Error("an AI can lay a card in another app's name")
	}
}

// deaf sends what it is given, and never hears the answer to one kind of call.
type deaf struct{ to string }

func (d deaf) RoundTrip(r *http.Request) (*http.Response, error) {
	raw := []byte{}
	if r.Body != nil {
		raw, _ = io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(raw))
	}
	res, err := http.DefaultTransport.RoundTrip(r)
	if err == nil && bytes.Contains(raw, []byte(d.to)) {
		_ = res.Body.Close()
		return nil, io.ErrUnexpectedEOF
	}
	return res, err
}

// teller is a model that makes the calls it is given, each as its name and its input, and then answers.
type teller struct {
	next  []string
	heard string
}

func (m *teller) RoundTrip(r *http.Request) (*http.Response, error) {
	raw, _ := io.ReadAll(r.Body)
	m.heard = string(raw)
	delta := map[string]any{"content": "All right."}
	if len(m.next) > 0 {
		name, args, _ := strings.Cut(m.next[0], " ")
		m.next = m.next[1:]
		delta = map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "c", "type": "function", "function": map[string]any{"name": name, "arguments": args}}}}
	}
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": delta}}})
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: " + string(b) + "\n\ndata: [DONE]\n\n")), Request: r}, nil
}
