package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// scripted is a model that calls sendNote once and then answers.
type scripted struct{ calls int }

func (s *scripted) RoundTrip(r *http.Request) (*http.Response, error) {
	s.calls++
	body := `data: {"choices":[{"delta":{"content":"Liegt für dich bereit."}}]}` + "\n\ndata: [DONE]\n\n"
	if s.calls == 1 {
		body = `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"sendNote","arguments":"{\"id\":1,\"why\":\"Ben wartet.\"}"}}]}}]}` + "\n\ndata: [DONE]\n\n"
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

type note struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
}

type list struct {
	Notes []note `json:"notes"`
}

func notes(sent *int) App {
	return App{Name: "notes", Title: "Notes", Version: "1",
		Migrations: fstest.MapFS{"001_notes.sql": {Data: []byte(`CREATE TABLE note (id INTEGER PRIMARY KEY, text TEXT NOT NULL);`)}},
		UI:         fstest.MapFS{"index.html": {Data: []byte("<html>page")}, "assets/a.js": {Data: []byte("js")}},
		DemoModel:  func(*Kit) http.RoundTripper { return &scripted{} },
		Setup: func(k *Kit) error {
			op.Add(k.R, op.Op{Name: "addNote", Kind: op.Write, Title: words.T{De: "Notiz anlegen", En: "Add a note"}, About: "Adds a note."},
				func(ctx context.Context, in struct {
					Text string `json:"text"`
				}) (note, error) {
					id, err := k.DB.Insert(ctx, "note", store.Set{"text": in.Text})
					return note{id, in.Text}, err
				})
			op.Add(k.R, op.Op{Name: "listNotes", Kind: op.Read, Title: words.T{De: "Notizen", En: "Notes"}, About: "Lists the notes."},
				func(ctx context.Context, _ None) (list, error) {
					ns, err := store.All[note](ctx, k.DB, `SELECT * FROM note`)
					return list{ns}, err
				})
			op.Add(k.R, op.Op{Name: "sendNote", Kind: op.Reach, Lasting: "It is out.", Title: words.T{De: "Notiz senden", En: "Send a note"}, About: "Sends a note."},
				func(ctx context.Context, in struct {
					ID int64 `json:"id"`
				}) (note, error) {
					*sent++
					return store.One[note](ctx, k.DB, `SELECT * FROM note WHERE id = ?`, in.ID)
				})
			return nil
		}}
}

func TestApp(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sent := 0
	k, err := New(ctx, notes(&sent), slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	s := httptest.NewServer(k.Handler())
	defer s.Close()
	call := func(name string, in, out any) (int, http.Header) {
		t.Helper()
		raw, _ := json.Marshal(in)
		r, _ := http.NewRequest("POST", s.URL+"/api/"+name, bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept-Language", "de")
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if out != nil {
			if err := json.NewDecoder(res.Body).Decode(out); err != nil {
				t.Fatal(name, err)
			}
		}
		return res.StatusCode, res.Header
	}
	var n note
	st, h := call("addNote", map[string]string{"text": "Hallo"}, &n)
	if st != 200 || n.ID != 1 || h.Get("X-Act") == "" {
		t.Fatal(st, n, h)
	}
	var f map[string]string
	if st, _ := call("addNote", map[string]any{"text": 3}, &f); st != 400 || f["code"] != "input" || f["next"] == "" {
		t.Fatal("wrong input", st, f)
	}
	if st, _ := call("addNote", map[string]any{"text": nil}, &f); st != 400 {
		t.Fatal("null for what is needed went through", st)
	}
	if st, _ := call("listLog", map[string]any{"ref": nil}, nil); st != 200 {
		t.Fatal("null for what may be left out", st)
	}
	if res, err := http.Post(s.URL+"/api/files", "application/json", strings.NewReader(`{}`)); err != nil || res.StatusCode != 400 {
		t.Fatal("an upload without a file", res.StatusCode, err)
	}
	if st, _ := call("nothing", nil, &f); st != 404 {
		t.Fatal(st)
	}
	// Another site cannot press buttons here.
	r, _ := http.NewRequest("POST", s.URL+"/api/addNote", strings.NewReader(`{"text":"x"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	if res, err := http.DefaultClient.Do(r); err != nil || res.StatusCode != 403 {
		t.Fatal("cross-site", res.StatusCode, err)
	}

	// The agent prepares, the person decides.
	var talk struct {
		Talk  struct{ ID int64 }
		Turns []struct {
			Role, Text string
			Cards      []int64
		}
		Running bool
	}
	if st, _ := call("say", map[string]any{"text": "Schick Ben die Notiz"}, &talk); st != 200 || talk.Talk.ID == 0 {
		t.Fatal("say", st)
	}
	var all struct{ Proposals []desk.Proposal }
	for range 100 {
		call("listProposals", map[string]any{}, &all)
		if len(all.Proposals) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	ps := all.Proposals
	if len(ps) != 1 || ps[0].Op != "sendNote" || ps[0].Why != "Ben wartet." || sent != 0 {
		t.Fatalf("%+v sent %d", ps, sent)
	}
	for range 100 {
		if call("getTalk", map[string]any{"talk": talk.Talk.ID}, &talk); !talk.Running {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(talk.Turns) != 2 || talk.Turns[1].Text != "Liegt für dich bereit." || len(talk.Turns[1].Cards) != 1 {
		t.Fatalf("the talk: %+v", talk)
	}
	if st, _ := call("acceptProposal", map[string]any{"id": ps[0].ID}, nil); st != 200 || sent != 1 {
		t.Fatal("accept", st, sent)
	}
	if st, _ := call("acceptProposal", map[string]any{"id": ps[0].ID}, &f); st == 200 || sent != 1 {
		t.Fatal("accepted twice", st, sent)
	}

	// A person's own assistant gets the same operations, and the same line.
	c, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: s.URL + "/mcp", DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	names := map[string]bool{}
	for tool, err := range c.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		names[tool.Name] = true
	}
	if !names["addNote"] || !names["undo"] || names["say"] {
		t.Fatalf("tools: %v", names)
	}
	res, err := c.CallTool(ctx, &mcp.CallToolParams{Name: "sendNote", Arguments: map[string]any{"id": 1, "why": "x"}})
	if err != nil || res.IsError || sent != 1 {
		t.Fatalf("over MCP it went out without a yes: %+v %v %d", res, err, sent)
	}
	res, err = c.CallTool(ctx, &mcp.CallToolParams{Name: "listNotes", Arguments: map[string]any{}})
	if err != nil || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "Hallo") {
		t.Fatalf("%+v %v", res, err)
	}
	if res, err = c.CallTool(ctx, &mcp.CallToolParams{Name: "addNote", Arguments: map[string]any{}}); err != nil || !res.IsError {
		t.Fatalf("a wrong call: %+v %v", res, err)
	}

	// Undo brings the first state back.
	var es Acts
	call("listLog", map[string]any{}, &es)
	first := es.Acts[len(es.Acts)-1]
	if first.Op != "addNote" || first.Via != string(who.Page) || first.Title != "Notiz anlegen" {
		t.Fatalf("log: %+v", first)
	}
	if st, _ := call("undo", map[string]any{"act": first.ID}, nil); st != 200 {
		t.Fatal("undo", st)
	}
	var ns list
	if call("listNotes", nil, &ns); len(ns.Notes) != 0 {
		t.Fatalf("still there: %+v", ns)
	}

	get := func(path string) (int, string) {
		res, err := http.Get(s.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	for path, want := range map[string]string{"/": "page", "/notes/1": "page", "/assets/a.js": "js", "/healthz": "ok", "/api/log.csv": "addNote", "/api/openapi.json": "operationId"} {
		if st, b := get(path); st != 200 || !strings.Contains(b, want) {
			t.Errorf("%s: %d %.200s", path, st, b)
		}
	}
	if st, _ := get("/assets/none.js"); st != 404 {
		t.Error("a missing file is no page")
	}
	hits := 0
	lim := k.Limit(2, func(http.ResponseWriter, *http.Request) { hits++ })
	for range 5 {
		lim(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	}
	if hits != 2 {
		t.Error("the limit let", hits)
	}
}
