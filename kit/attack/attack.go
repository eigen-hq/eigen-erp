// Package attack puts an app into a small cell of its own, for tests that come at it from outside: an
// identity that signs in whoever the test names, tokens as the gateway brings them, the platform's keys,
// and a model that says what the test wants. Everything goes over HTTP, as it does on a cell.
package attack

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/who"
)

// The keys of the platform, as a cell would set them.
const (
	SCIM      = "the-platforms-key-for-people"
	Knowledge = "the-platforms-key-for-knowledge"
	gateway   = "cell-mcp"
	client    = "the-app"
)

// Stage is the app with the cell around it.
type Stage struct {
	T   testing.TB
	Kit *app.Kit
	// URL is the app's address, Dir its volume.
	URL, Dir string
	Identity *Identity
	Model    *Model
}

var env sync.Mutex

// New starts the app for these people. Its clocks and jobs do not run: a test that needs them starts Kit.Jobs.Run.
func New(t testing.TB, a app.App, people ...who.Person) *Stage {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &Stage{T: t, URL: "http://" + l.Addr().String(), Dir: t.TempDir(), Identity: identity(t, people), Model: model(t)}
	// The app reads its environment as it starts and never again, so many can run side by side (t.Parallel).
	env.Lock()
	defer env.Unlock()
	for k, v := range map[string]string{
		"APP_URL": s.URL, "OIDC_ISSUER": s.Identity.URL, "OIDC_CLIENT_ID": client, "OIDC_CLIENT_SECRET": "x", "OIDC_TOKEN_URL": s.Identity.URL + "/token",
		"MCP_GATEWAY_CLIENT": gateway, "SCIM_TOKEN": SCIM, "SECRET_KEY": "a secret of enough length", "CONTEXT_KEY": Knowledge,
		"MODEL_URL": s.Model.URL + "/v1", "MODEL_KEY": "k", "MODEL_DEFAULT": "default", "MODEL_FAST": "fast",
	} {
		was, had := os.LookupEnv(k)
		if err := os.Setenv(k, v); err != nil { //nolint:usetesting // t.Setenv forbids tests side by side
			t.Fatal(err)
		}
		defer func() {
			if had {
				_ = os.Setenv(k, was) //nolint:usetesting
			} else {
				_ = os.Unsetenv(k)
			}
		}()
	}
	if s.Kit, err = app.New(t.Context(), a, slog.New(slog.DiscardHandler), false, s.Dir); err != nil {
		t.Fatal(err)
	}
	srv := &httptest.Server{Listener: l, Config: &http.Server{Handler: s.Kit.Handler()}}
	srv.Start()
	t.Cleanup(func() { srv.CloseClientConnections(); srv.Close(); _ = s.Kit.DB.Close() })
	return s
}

// Caller comes at the app in one way, as one person or as nobody.
type Caller struct {
	s     *Stage
	Name  string
	http  *http.Client
	token string // over MCP
}

// Nobody has no session and no token.
func (s *Stage) Nobody() *Caller { return &Caller{s: s, Name: "nobody", http: noRedirect(nil)} }

func noRedirect(j http.CookieJar) *http.Client {
	return &http.Client{Jar: j, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Page signs a person in, in a browser of their own.
func (s *Stage) Page(username string) *Caller {
	s.T.Helper()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	s.Identity.next(username)
	res, err := c.Get(s.URL + "/auth/login?to=/healthz")
	if err != nil {
		s.T.Fatal(err)
	}
	defer res.Body.Close()
	if b, _ := io.ReadAll(res.Body); res.StatusCode != 200 || string(b) != "ok\n" {
		s.T.Fatalf("%s cannot sign in: %d %s", username, res.StatusCode, b)
	}
	return &Caller{s: s, Name: username, http: noRedirect(jar)}
}

// Assistant is a person's own assistant, or another app they use, over the gateway.
func (s *Stage) Assistant(username string) *Caller {
	return &Caller{s: s, Name: username + "'s assistant", http: noRedirect(nil), token: s.Identity.Token(username, nil)}
}

// Waiting is the platform asking what waits for a person who is not here (mcp.waiting in cell.yaml).
func (s *Stage) Waiting(username string) *Caller {
	return &Caller{s: s, Name: "what waits for " + username, http: noRedirect(nil), token: s.Identity.Token(username, map[string]any{"aud": client + "/waiting"})}
}

// Token comes over the gateway with this token instead.
func (s *Stage) Token(token string) *Caller {
	return &Caller{s: s, Name: "a token", http: noRedirect(nil), token: token}
}

// Do sends a request as this caller.
func (c *Caller) Do(method, path string, body io.Reader, head map[string]string) (int, http.Header, []byte) {
	c.s.T.Helper()
	r, err := http.NewRequest(method, c.s.URL+path, body)
	if err != nil {
		c.s.T.Fatal(err)
	}
	for k, v := range head {
		r.Header.Set(k, v)
	}
	if c.token != "" && r.Header.Get("Authorization") == "" {
		r.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(r)
	if err != nil {
		c.s.T.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, res.Header, b
}

// Get opens an address.
func (c *Caller) Get(path string) (int, []byte) {
	c.s.T.Helper()
	n, _, b := c.Do("GET", path, nil, nil)
	return n, b
}

// Call runs an operation: on the page's way, or as a tool over MCP. An error of a tool answers its status 400.
func (c *Caller) Call(op string, in any) (int, []byte) {
	c.s.T.Helper()
	raw, err := json.Marshal(in)
	if err != nil {
		c.s.T.Fatal(err)
	}
	if in == nil {
		raw = []byte("{}")
	}
	if c.token == "" {
		n, _, b := c.Do("POST", "/api/"+op, bytes.NewReader(raw), map[string]string{"Content-Type": "application/json", "X-Lang": "en"})
		return n, b
	}
	n, b := c.RPC("tools/call", map[string]any{"name": op, "arguments": json.RawMessage(raw)})
	if n != 200 {
		return n, b
	}
	var a struct {
		Error  json.RawMessage `json:"error"`
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal(b, &a); err != nil {
		return 500, b
	}
	if len(a.Error) > 0 {
		return 404, a.Error
	}
	text := ""
	for _, x := range a.Result.Content {
		text += x.Text
	}
	if a.Result.IsError {
		return 400, []byte(text)
	}
	return 200, []byte(text)
}

// RPC sends one message of the Model Context Protocol.
func (c *Caller) RPC(method string, params any) (int, []byte) {
	c.s.T.Helper()
	raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	n, _, b := c.Do("POST", "/mcp", bytes.NewReader(raw), map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream"})
	return n, b
}

// Must runs an operation that has to work, and reads its answer into out.
func (c *Caller) Must(op string, in, out any) {
	c.s.T.Helper()
	n, b := c.Call(op, in)
	if n != 200 {
		c.s.T.Fatalf("%s: %s: %d %s", c.Name, op, n, b)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			c.s.T.Fatalf("%s: %s: %v: %s", c.Name, op, err, b)
		}
	}
}

// Upload sends a file and answers its number.
func (c *Caller) Upload(name string, data []byte) int64 {
	c.s.T.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	p, _ := w.CreateFormFile("file", name)
	_, _ = p.Write(data)
	_ = w.Close()
	n, _, raw := c.Do("POST", "/api/files", &b, map[string]string{"Content-Type": w.FormDataContentType()})
	var f struct {
		ID int64 `json:"id"`
	}
	if n != 200 || json.Unmarshal(raw, &f) != nil {
		c.s.T.Fatalf("%s: upload: %d %s", c.Name, n, raw)
	}
	return f.ID
}

// Say writes to the app's agent and waits for its answer; what the model does is up to Stage.Model.
func (c *Caller) Say(talk int64, text string, files ...int64) (int64, []byte) {
	c.s.T.Helper()
	var o struct {
		Talk struct {
			ID int64 `json:"id"`
		} `json:"talk"`
		Running bool `json:"running"`
	}
	n, b := c.Call("say", map[string]any{"talk": talk, "text": text, "files": files})
	if n != 200 {
		return 0, b
	}
	_ = json.Unmarshal(b, &o)
	id := o.Talk.ID
	for range 200 {
		n, b = c.Call("getTalk", map[string]any{"talk": id})
		if n != 200 {
			return id, b
		}
		if o.Running = true; json.Unmarshal(b, &o) == nil && !o.Running {
			return id, b
		}
		time.Sleep(25 * time.Millisecond)
	}
	c.s.T.Fatalf("the agent does not come to an end: %s", b)
	return id, nil
}

// Live opens the page's connection for news. What it answers says what came so far and whether it has ended.
func (c *Caller) Live() func() (news string, ended bool) {
	c.s.T.Helper()
	r, err := http.NewRequestWithContext(c.s.T.Context(), "GET", c.s.URL+"/api/live", nil)
	if err != nil {
		c.s.T.Fatal(err)
	}
	res, err := c.http.Do(r)
	if err != nil || res.StatusCode != 200 {
		c.s.T.Fatalf("%s: live: %v %v", c.Name, res, err)
	}
	var mu sync.Mutex
	var heard strings.Builder
	var over bool
	hello := make(chan struct{})
	go func() {
		defer res.Body.Close()
		b := make([]byte, 4096)
		for first := true; ; first = false {
			n, err := res.Body.Read(b)
			mu.Lock()
			heard.Write(b[:n])
			over = err != nil
			mu.Unlock()
			if first {
				close(hello)
			}
			if err != nil {
				return
			}
		}
	}()
	<-hello
	return func() (string, bool) { mu.Lock(); defer mu.Unlock(); return heard.String(), over }
}

// Identity is a small OpenID provider that knows the people of the test.
type Identity struct {
	*httptest.Server
	sign  jose.Signer
	mu    sync.Mutex
	who   map[string]who.Person
	then  string
	nonce string
	// Locked people get no new token.
	Locked map[string]bool
	// Life is how long a token lasts, in seconds.
	Life int
}

func (i *Identity) next(username string) { i.mu.Lock(); i.then = username; i.mu.Unlock() }

// Token is an access token as the gateway brings it for a person. extra replaces claims; nil takes one away.
func (i *Identity) Token(username string, extra map[string]any) string {
	return i.token(username, map[string]any{"typ": "Bearer", "azp": gateway}, extra)
}

// Set changes a person, such as the groups they are in.
func (i *Identity) Set(p who.Person) { i.mu.Lock(); i.who[p.Username] = p; i.mu.Unlock() }

func (i *Identity) token(username string, more ...map[string]any) string {
	i.mu.Lock()
	p, ok := i.who[username]
	i.mu.Unlock()
	if !ok {
		panic("nobody is called " + username)
	}
	groups := []string{}
	for _, g := range p.Groups {
		groups = append(groups, "/"+g)
	}
	c := map[string]any{"iss": i.URL, "sub": p.Sub, "aud": client, "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(), "sid": "s-" + p.Sub,
		"name": p.Name, "email": p.Email, "preferred_username": p.Username, "groups": groups}
	for _, m := range more {
		for k, v := range m {
			if c[k] = v; v == nil {
				delete(c, k)
			}
		}
	}
	t, err := jwt.Signed(i.sign).Claims(c).Serialize()
	if err != nil {
		panic(err)
	}
	return t
}

func identity(t testing.TB, people []who.Person) *Identity {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	i := &Identity{who: map[string]who.Person{}, Locked: map[string]bool{}, Life: 300}
	for _, p := range people {
		i.who[p.Username] = p
	}
	if i.sign, err = jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "k"}}, nil); err != nil {
		t.Fatal(err)
	}
	say := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux := http.NewServeMux()
	i.Server = httptest.NewServer(mux)
	t.Cleanup(i.Close)
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		say(w, 200, map[string]any{"issuer": i.URL, "authorization_endpoint": i.URL + "/auth", "token_endpoint": i.URL + "/token", "jwks_uri": i.URL + "/keys", "end_session_endpoint": i.URL + "/end", "id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		say(w, 200, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/auth", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		i.mu.Lock()
		name := i.then
		i.nonce = q.Get("nonce")
		i.mu.Unlock()
		http.Redirect(w, r, q.Get("redirect_uri")+"?code="+url.QueryEscape(name)+"&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		name := r.Form.Get("code")
		switch r.Form.Get("grant_type") {
		case "refresh_token":
			name = strings.TrimPrefix(r.Form.Get("refresh_token"), "rt-")
		case "urn:ietf:params:oauth:grant-type:token-exchange":
			say(w, 200, map[string]any{"access_token": "traded-" + r.Form.Get("audience"), "expires_in": 300})
			return
		}
		i.mu.Lock()
		locked, life, nonce := i.Locked[name], i.Life, i.nonce
		i.mu.Unlock()
		if locked {
			say(w, 400, map[string]string{"error": "invalid_grant"})
			return
		}
		say(w, 200, map[string]any{"access_token": i.token(name, map[string]any{"typ": "Bearer", "azp": client}), "refresh_token": "rt-" + name, "token_type": "Bearer", "expires_in": life, "id_token": i.token(name, map[string]any{"nonce": nonce, "typ": "ID", "azp": client})})
	})
	return i
}

// Model answers Chat Completions the way the test says. Heard keeps every request it got.
type Model struct {
	*httptest.Server
	mu     sync.Mutex
	answer func(q Question) Answer
	Heard  []Question
	// Invents: the test wants the agent's own check to stop what nobody said. Everywhere else a call that ends
	// there never came to the operation, and a test of who may do what would pass without having asked.
	Invents bool
}

// Question is what the app sent to the model.
type Question struct {
	Raw      string
	Messages []struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"messages"`
	Tools []struct {
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	} `json:"tools"`
}

// Text is everything the model could read, files included.
func (q Question) Text() string {
	var b strings.Builder
	for _, m := range q.Messages {
		var s string
		if json.Unmarshal(m.Content, &s) == nil {
			b.WriteString(m.Role + ": " + s + "\n")
			continue
		}
		var parts []struct {
			Text  string `json:"text"`
			Image struct {
				URL string `json:"url"`
			} `json:"image_url"`
			File struct {
				Data string `json:"file_data"`
			} `json:"file"`
		}
		_ = json.Unmarshal(m.Content, &parts)
		for _, p := range parts {
			b.WriteString(m.Role + ": " + p.Text)
			for _, d := range []string{p.Image.URL, p.File.Data} {
				if _, x, ok := strings.Cut(d, ";base64,"); ok {
					raw, _ := base64.StdEncoding.DecodeString(x)
					b.Write(raw)
				}
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// Answer is what the model says: words, or a tool it calls.
type Answer struct {
	Text string
	Tool string
	Args any
}

// Says sets what the model answers from now on; without it, it says "ok" and calls nothing.
func (m *Model) Says(f func(q Question) Answer) { m.mu.Lock(); m.answer = f; m.mu.Unlock() }

// Script lets the model answer these in turn, then "ok".
func (m *Model) Script(as ...Answer) {
	m.Says(func(Question) Answer {
		if len(as) == 0 {
			return Answer{Text: "ok"}
		}
		a := as[0]
		as = as[1:]
		return a
	})
}

func model(t testing.TB) *Model {
	m := &Model{}
	m.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		q := Question{Raw: string(raw)}
		_ = json.Unmarshal(raw, &q)
		m.mu.Lock()
		m.Heard = append(m.Heard, q)
		a := Answer{Text: "ok"}
		if m.answer != nil {
			a = m.answer(q)
		}
		n, invents := len(m.Heard), m.Invents
		m.mu.Unlock()
		if !invents && strings.Contains(q.Text(), "Nobody said what you put into") {
			t.Error("attack: the agent's check of what nobody said stopped a call before its operation was asked. Say its values in the talk, or set Model.Invents.")
		}
		msg := map[string]any{"role": "assistant", "content": a.Text}
		if a.Tool != "" {
			args, _ := json.Marshal(a.Args)
			msg["tool_calls"] = []any{map[string]any{"id": fmt.Sprintf("c%d", n), "type": "function", "function": map[string]any{"name": a.Tool, "arguments": string(args)}}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": msg}}, "usage": map[string]any{"prompt_tokens": 1, "completion_tokens": 1}})
	}))
	t.Cleanup(m.Close)
	return m
}
