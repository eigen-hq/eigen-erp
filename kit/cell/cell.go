// Package cell is what the platform gives the app: its API and the other
// apps' tools for the person signed in, the company's Knowledge, and mail
// from the app itself. Without a cell every part says so and the app runs on.
package cell

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// Cell is the app's way to the platform.
type Cell struct {
	// The app's client and where it exchanges tokens.
	TokenURL, ClientID, ClientSecret string
	// API is the platform's address, with the audience and scope its tokens carry.
	API, Audience, Scope string
	// Tools is the gateway to the other apps' tools, with its scope.
	Tools, ToolsScope string
	// Knowledge is where the app writes what people may find, with its key.
	Knowledge, KnowledgeKey string
	// The mail servers of people's own mailboxes in the cell, and the domain of their addresses.
	IMAP, SMTP mail.Server
	MailDomain string
	// Post is the app's own address for mail to people. Where the cell lets
	// the app into shared mailboxes, its IMAP end is set too.
	Post *mail.Box

	// Token is an access token of a person, as the sign-in keeps it.
	Token func(ctx context.Context, sub string) (string, error)
	HTTP  *http.Client

	mu     sync.Mutex
	traded map[string]traded
}

type traded struct {
	token string
	until time.Time
}

type bearerKey struct{}

// WithBearer keeps the token a call came in with, so the app acts with it for this person.
func WithBearer(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, bearerKey{}, token)
}

func (c *Cell) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 60 * time.Second}
}

// ErrOff says the cell does not give the app this.
var ErrOff = errors.New("the cell does not offer this here")

// For exchanges the person's token for one with this audience and scope (RFC 8693).
func (c *Cell) For(ctx context.Context, sub, audience, scope string) (string, error) {
	mine, session := "", ""
	if p := who.From(ctx); p.Sub == sub {
		mine, _ = ctx.Value(bearerKey{}).(string)
		session = p.Session
	}
	// One for each sign-in: a token tells how long ago that was. What happens by itself a moment later comes
	// with none, and goes on with the last one.
	last := strings.Join([]string{sub, audience, scope, "", ""}, "\n")
	key := strings.Join([]string{sub, audience, scope, session, mine}, "\n")
	c.mu.Lock()
	t := c.traded[key]
	c.mu.Unlock()
	if time.Now().Add(30 * time.Second).Before(t.until) {
		return t.token, nil
	}
	if mine == "" {
		if c.Token == nil {
			return "", ErrOff
		}
		var err error
		if mine, err = c.Token(ctx, sub); err != nil {
			return "", err
		}
	}
	form := url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:token-exchange"}, "subject_token": {mine},
		"subject_token_type": {"urn:ietf:params:oauth:token-type:access_token"}, "scope": {scope},
	}
	if audience != "" {
		form.Set("audience", audience)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(c.ClientID), url.QueryEscape(c.ClientSecret))
	res, err := c.client().Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("exchanging the token: HTTP %d: %.300s", res.StatusCode, raw)
	}
	var a struct {
		Token string `json:"access_token"`
		In    int    `json:"expires_in"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", err
	}
	c.mu.Lock()
	if c.traded == nil {
		c.traded = map[string]traded{}
	}
	for k, old := range c.traded {
		if time.Now().After(old.until) {
			delete(c.traded, k)
		}
	}
	t = traded{a.Token, time.Now().Add(time.Duration(a.In) * time.Second)}
	c.traded[key], c.traded[last] = t, t
	c.mu.Unlock()
	return a.Token, nil
}

// Call asks the platform's API for the person in ctx. path begins with /v0.
func (c *Cell) Call(ctx context.Context, method, path string, in, out any) error {
	if c.API == "" {
		return ErrOff
	}
	t, err := c.For(ctx, who.From(ctx).Sub, c.Audience, c.Scope)
	if err != nil {
		return err
	}
	return c.send(ctx, method, strings.TrimSuffix(c.API, "/")+path, t, in, out)
}

func (c *Cell) send(ctx context.Context, method, to, key string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, to, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	if l := who.From(ctx).Lang; l != "" {
		req.Header.Set("Accept-Language", l)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.client().Do(req)
	if err != nil {
		return fault.New(502, "platform-away",
			"Die Plattform antwortet gerade nicht. | Ohne sie komme ich an diesen Teil nicht heran. | Ich versuche es später noch einmal.",
			"The platform does not answer right now. | I cannot get to this part without it. | I will try again later.").With(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return err
	}
	if res.StatusCode > 299 {
		f := refused(raw, res.StatusCode)
		if f == nil {
			text := "HTTP " + res.Status
			f = fault.New(res.StatusCode, "platform", text, text)
		}
		if f.Code == signInAgain {
			f = again(ctx, f, res.Header.Get("WWW-Authenticate"))
		}
		return f.With(fmt.Errorf("%s %s: HTTP %d: %.500s", method, to, res.StatusCode, raw))
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// signInAgain is the code where the platform wants to know whether it is still them: they signed in too long
// ago for what they asked (RFC 9470).
const signInAgain = "sign-in-again"

var maxAge = regexp.MustCompile(`max_age="?(\d+)`)

// again has the person sign in once more. At the page a button does it, which comes back there; whoever is not
// at it, such as somebody's assistant, passes on the way the platform names.
func again(ctx context.Context, f *fault.Fault, asks string) *fault.Fault {
	g := *f
	g.Within = time.Hour
	if m := maxAge.FindStringSubmatch(asks); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			g.Within = time.Duration(n) * time.Second
		}
	}
	if who.From(ctx).Via == who.Page {
		s := f.Say("en") // both hold the language it was asked in
		said := s.Error + " | " + s.Detail + " | "
		g.Says = words.T{De: said + "Melde dich noch einmal an. Danach bist du wieder hier und machst es noch einmal.", En: said + "Sign in once more. Then you are back here and do it again."}
	}
	return &g
}

// refused reads why the platform or an app of the cell said no: what happened, why, and what now, in the
// language it was asked in. What now is a sentence at an app like this one, and a list of steps at the
// platform. nil: it does not say.
func refused(raw []byte, status int) *fault.Fault {
	var s struct {
		Error, Code, Detail string
		Next                json.RawMessage
	}
	if json.Unmarshal(raw, &s) != nil || s.Error == "" {
		return nil
	}
	var next string
	var steps []struct{ Text, Link string }
	if json.Unmarshal(s.Next, &next) != nil && json.Unmarshal(s.Next, &steps) == nil {
		var all []string
		for _, x := range steps {
			all = append(all, strings.TrimSpace(x.Text+" "+x.Link))
		}
		next = strings.Join(all, " ")
	}
	text := s.Error + " | " + s.Detail + " | " + next
	return fault.New(status, s.Code, text, text)
}

// Hit is one page the web search found.
type Hit struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	Text  string `json:"text"`
}

// Search asks the web through the cell's own search, for the person in ctx.
func (c *Cell) Search(ctx context.Context, q string, count int) ([]Hit, error) {
	var a struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Content string `json:"content"`
		} `json:"results"`
	}
	if err := c.Call(ctx, http.MethodGet, "/v0/web/search?q="+url.QueryEscape(q)+fmt.Sprintf("&count=%d", count), nil, &a); err != nil {
		return nil, err
	}
	var out []Hit
	for _, r := range a.Results {
		out = append(out, Hit{r.Title, r.URL, r.Content})
	}
	return out, nil
}

// session opens MCP to the other apps, as the person in ctx: to app alone, or to all of them without one.
func (c *Cell) session(ctx context.Context, app string, o *mcp.ClientOptions) (*mcp.ClientSession, error) {
	if c.Tools == "" {
		return nil, ErrOff
	}
	t, err := c.For(ctx, who.From(ctx).Sub, "", c.ToolsScope)
	if err != nil {
		return nil, err
	}
	h := *c.client()
	h.Transport = bearer{t, h.Transport}
	dial := func(at string) (*mcp.ClientSession, error) {
		return mcp.NewClient(&mcp.Implementation{Name: "cell-app", Version: "1"}, o).
			Connect(ctx, &mcp.StreamableClientTransport{Endpoint: at, HTTPClient: &h, DisableStandaloneSSE: true}, nil)
	}
	// All of them together speak the oldest MCP that one of them knows, and before 2026-07-28 no app can ask
	// back. Alone each speaks its own, and none of the others is waited for.
	if app != "" {
		if s, err := dial(c.Tools + "/" + url.PathEscape(app)); err == nil {
			return s, nil
		}
	}
	return dial(c.Tools)
}

type bearer struct {
	token string
	next  http.RoundTripper
}

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	if b.next == nil {
		return http.DefaultTransport.RoundTrip(r)
	}
	return b.next.RoundTrip(r)
}

// Tool is a tool of another app.
type Tool struct {
	ai.Tool
	// Title names it for people, in their language where the app knows it.
	Title string
	// Reads: the app says it changes nothing.
	Reads bool
}

// OtherTools lists the other apps' tools this person may use, named <app>_<tool>.
func (c *Cell) OtherTools(ctx context.Context) ([]Tool, error) {
	s, err := c.session(ctx, "", nil)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	var out []Tool
	for t, err := range s.Tools(ctx, nil) {
		if err != nil {
			return out, err
		}
		x := Tool{Tool: ai.Tool{Name: t.Name, About: t.Description, Schema: t.InputSchema}, Title: t.Title}
		if h := t.Annotations; h != nil {
			x.Reads, x.Title = h.ReadOnlyHint, cmp.Or(x.Title, h.Title)
		}
		out = append(out, x)
	}
	return out, nil
}

// Asks is what another app wants a person's yes to before it does what it was called for: nothing has happened
// yet. The same call with it says that they said yes to these words.
type Asks struct {
	Says  string `json:"says" jsonschema:"the question, in that app's words"`
	Key   string `json:"key"`
	State string `json:"state,omitempty"`
}

func (a *Asks) Error() string { return "it asks first: " + a.Says }

// asking are a caller's options who puts the question to the person and does not answer it by itself.
var asking = &mcp.ClientOptions{
	Capabilities:   &mcp.ClientCapabilities{Elicitation: &mcp.ElicitationCapabilities{Form: &mcp.FormElicitationCapabilities{}}},
	MultiRoundTrip: &mcp.MultiRoundTripOptions{Disabled: true},
}

// asksSince is the version of MCP from which on a tool can answer with a question.
const asksSince = "2026-07-28"

// DoneAlready is the code an app built on this kit answers when a yes did its work before.
const DoneAlready = "done-already"

// ErrNoAnswer says that a tool was called and its answer never came: it may have done its work.
var ErrNoAnswer = errors.New("the other app did not answer")

// Use calls another app's tool for the person in ctx. out gets its structured answer.
func (c *Cell) Use(ctx context.Context, tool string, in, out any) error {
	return c.use(ctx, nil, &mcp.CallToolParams{Name: tool, Arguments: in}, out)
}

// UseAsking is Use for a caller who can put what that app asks first to the person: its question comes back as
// *Asks, where the app would lay a card of its own otherwise. yes is the question they said yes to, nil before.
// When it says something else by then, it comes back anew and nothing happens.
func (c *Cell) UseAsking(ctx context.Context, tool string, in any, yes *Asks, out any) error {
	p := &mcp.CallToolParams{Name: tool, Arguments: in}
	if yes != nil {
		p.RequestState, p.InputResponses = yes.State, mcp.InputResponseMap{yes.Key: &mcp.ElicitResult{Action: "accept", Content: map[string]any{}}}
	}
	return c.use(ctx, asking, p, out)
}

// asked is the question in a tool's answer, nil when it did its work. A question a yes does not answer is none
// for a card.
func asked(tool string, r *mcp.CallToolResult) error {
	if !r.NeedsInput() {
		return nil
	}
	for k, q := range r.InputRequests {
		e, ok := q.(*mcp.ElicitParams)
		if s, _ := e.RequestedSchema.(map[string]any); ok && len(r.InputRequests) == 1 && e.Mode != "url" && e.Message != "" && s["required"] == nil {
			return &Asks{Says: e.Message, Key: k, State: r.RequestState}
		}
	}
	return fault.New(409, "wants-more", "Dafür will die andere App noch etwas wissen. | Mit einem Ja allein ist es nicht getan, passiert ist nichts. | Mach es dort selbst.",
		"The other app wants to know more first. | A yes alone does not answer it, and nothing was done. | Do it there yourself.").With(fmt.Errorf("%s asks for more than a yes", tool))
}

func (c *Cell) use(ctx context.Context, o *mcp.ClientOptions, p *mcp.CallToolParams, out any) error {
	tool := p.Name
	app, _, _ := strings.Cut(tool, "_")
	s, err := c.session(ctx, app, o)
	if err != nil {
		return err
	}
	defer s.Close()
	r, err := s.CallTool(ctx, p)
	if no := (*jsonrpc.Error)(nil); errors.As(err, &no) && (no.Code == jsonrpc.CodeMethodNotFound || no.Code == jsonrpc.CodeInvalidParams) {
		return err
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	if err := asked(tool, r); err != nil {
		return err
	}
	if m, _ := r.StructuredContent.(map[string]any); o == asking && m["waits"] == true {
		why, v := "its question is no simple yes, or too long for a card", s.InitializeResult().ProtocolVersion
		if v < asksSince {
			why = "it can only ask back since MCP " + asksSince
		}
		slog.Warn("another app asks for the yes itself instead of here", "tool", tool, "mcp", v, "why", why)
	}
	var text strings.Builder
	for _, p := range r.Content {
		if t, ok := p.(*mcp.TextContent); ok {
			text.WriteString(t.Text)
		}
	}
	if r.IsError {
		if f := refused([]byte(text.String()), 502); f != nil {
			return f
		}
		return fmt.Errorf("%s: %s", tool, text.String())
	}
	if out == nil {
		return nil
	}
	if r.StructuredContent != nil {
		raw, err := json.Marshal(r.StructuredContent)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, out)
	}
	if raw, ok := out.(*json.RawMessage); ok && !json.Valid([]byte(text.String())) {
		*raw, err = json.Marshal(text.String()) // plain words
		return err
	}
	return json.Unmarshal([]byte(text.String()), out)
}

// Doc is something people find in the company's Knowledge.
type Doc struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"` // document, ticket, person or company
	Title   string   `json:"title"`
	Body    string   `json:"body"`
	URL     string   `json:"url,omitempty"`
	Refs    []string `json:"refs,omitempty"`
	Version string   `json:"version,omitempty"`
	Author  string   `json:"author,omitempty"`
	Readers []string `json:"readers,omitempty"`
	Check   bool     `json:"check,omitempty"`
}

// Teach makes Knowledge hold exactly what the app has: all says what there is
// with its version, read one of them whole. Only what differs is sent.
func (c *Cell) Teach(ctx context.Context, all map[string]string, read func(ctx context.Context, id string) (Doc, error)) error {
	if c.Knowledge == "" {
		return ErrOff
	}
	var has struct {
		Versions map[string]string `json:"versions"`
	}
	if err := c.send(ctx, http.MethodGet, c.Knowledge, c.KnowledgeKey, nil, &has); err != nil {
		return err
	}
	type batch struct {
		Documents []Doc          `json:"documents,omitempty"`
		Deleted   []string       `json:"deleted,omitempty"`
		Report    map[string]any `json:"report,omitempty"`
	}
	b, size := batch{}, 0
	flush := func() error {
		if len(b.Documents) == 0 && len(b.Deleted) == 0 && b.Report == nil {
			return nil
		}
		err := c.send(ctx, http.MethodPost, c.Knowledge, c.KnowledgeKey, b, nil)
		b, size = batch{}, 0
		return err
	}
	for id := range has.Versions {
		if _, ok := all[id]; !ok {
			b.Deleted = append(b.Deleted, id)
			if len(b.Deleted) == 1000 {
				if err := flush(); err != nil {
					return err
				}
			}
		}
	}
	for id, v := range all {
		if has.Versions[id] == v {
			continue
		}
		d, err := read(ctx, id)
		if err != nil {
			return err
		}
		d.ID, d.Version = id, v
		if len(b.Documents) == 100 || size+len(d.Body) > 700<<10 {
			if err := flush(); err != nil {
				return err
			}
		}
		b.Documents, size = append(b.Documents, d), size+len(d.Body)+500
	}
	b.Report = map[string]any{"total": len(all)}
	return flush()
}

// Mailbox is a person's own mailbox in the cell, opened with their token.
func (c *Cell) Mailbox(p who.Person) (*mail.Box, error) {
	if c.IMAP.Host == "" || c.MailDomain == "" || p.Username == "" || c.Token == nil {
		return nil, ErrOff
	}
	a := strings.ToLower(p.Username) + "@" + c.MailDomain
	return &mail.Box{IMAP: c.IMAP, SMTP: c.SMTP, User: a, Address: a, Name: p.Name, Inside: true,
		Token: func(ctx context.Context) (string, error) { return c.Token(ctx, p.Sub) }}, nil
}

// ErrNoBox says that somebody has no mailbox in the cell.
var ErrNoBox = errors.New("this person has no mailbox in the cell")

// Own is Mailbox for somebody who really has one: an admin gives them out, and only the mail server
// knows who got one.
func (c *Cell) Own(ctx context.Context, p who.Person) (*mail.Box, error) {
	b, err := c.Mailbox(p)
	if err != nil {
		return nil, err
	}
	x, err := b.Open(ctx)
	if f := (*fault.Fault)(nil); errors.As(err, &f) && f.Code == "mailbox-gone" {
		return nil, ErrNoBox
	} else if err != nil {
		return nil, err
	}
	x.Close()
	return b, nil
}

const sharedRoot = "Shared Folders/"

// Shared lists the addresses of the shared mailboxes an admin let the app into.
func (c *Cell) Shared(ctx context.Context) ([]string, error) {
	if c.Post == nil || c.Post.IMAP.Host == "" {
		return nil, ErrOff
	}
	b := *c.Post
	b.Root = sharedRoot
	x, err := b.Open(ctx)
	if err != nil {
		return nil, err
	}
	defer x.Close()
	fs, err := x.Folders()
	seen, out := map[string]bool{}, []string{}
	for _, f := range fs {
		if a, _, _ := strings.Cut(strings.TrimPrefix(f.Name, sharedRoot), "/"); strings.Contains(a, "@") && !seen[a] {
			seen[a], out = true, append(out, a)
		}
	}
	return out, err
}

// AllShared lists every shared mailbox of the cell for the admin in ctx, each with the apps that read it.
// It needs listMailboxes in access.platformApi.
func (c *Cell) AllShared(ctx context.Context) (map[string][]string, error) {
	var v struct {
		Shared []struct {
			Address string `json:"address"`
			Apps    []struct {
				Name string `json:"name"`
			} `json:"apps"`
		} `json:"shared"`
	}
	if err := c.Call(ctx, http.MethodGet, "/v0/mailboxes", nil, &v); err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, s := range v.Shared {
		out[s.Address] = []string{}
		for _, a := range s.Apps {
			out[s.Address] = append(out[s.Address], a.Name)
		}
	}
	return out, nil
}

// LetIn opens a shared mailbox of the cell to this app, for reading and for answering from it, as the
// admin in ctx. It needs setSharedMailboxApp in access.platformApi.
func (c *Cell) LetIn(ctx context.Context, address string) error {
	name, _, _ := strings.Cut(address, "@")
	return c.Call(ctx, http.MethodPut, "/v0/shared-mailboxes/"+url.PathEscape(name)+"/apps/"+url.PathEscape(c.ClientID), map[string]any{"sends": true}, nil)
}

// SharedBox is a shared mailbox, read and written with the app's own login.
func (c *Cell) SharedBox(address, name string) (*mail.Box, error) {
	if c.Post == nil || c.Post.IMAP.Host == "" {
		return nil, ErrOff
	}
	b := *c.Post
	b.Address, b.Name, b.Root = address, name, sharedRoot+address
	return &b, nil
}

// Mail sends a mail from the app's own address.
func (c *Cell) Mail(ctx context.Context, m mail.Out) error {
	if c.Post == nil {
		return fault.New(409, "no-mail",
			"Diese App kann noch keine Mails verschicken. | In der Zelle ist dafür kein Mailserver eingeschaltet. | Schalte Mail in der Plattform ein, dann geht es sofort.",
			"This app cannot send mail yet. | The cell has no mail server switched on for it. | Switch mail on in the platform, and it works right away.")
	}
	_, err := c.Post.Send(ctx, m)
	return err
}
