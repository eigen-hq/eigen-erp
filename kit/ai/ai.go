// Package ai speaks to the cell's models: Chat Completions, which every
// provider answers behind the cell's gateway, and its speech to text.
package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// Client reaches the models. The zero URL means there is none yet.
type Client struct {
	URL string // OpenAI-compatible, with /v1
	Key string
	// Default answers what needs thought, Fast what is short and simple.
	Default, Fast string
	// Speech is the model that writes down what was said; empty: none.
	Speech string
	HTTP   *http.Client
	// Used hears what each call used, for what: the app counts it.
	Used func(what, model string, in, out int)
	// Slots bounds the calls at one time, so a burst of mail does not flood a small machine.
	Slots chan struct{}
	// Turned hears when Still says something else than before.
	Turned func()
	// Back hears that the model answers again after minutes in which it did not: what waits for it can go on.
	Back func()

	mu  sync.Mutex
	bad *fault.Fault
	// since is when it first did not answer, times how often in a row, said what Still said last.
	since time.Time
	times int
	said  string
	// plain are the models that take no effort.
	plain map[string]bool
	// behind is who really answered under each name.
	behind map[string]Behind
}

// Behind is the model that answers under a name of the cell, and who runs it: the cell itself, or a
// provider by the name the cell has for it.
type Behind struct{ Model, By string }

// Behind says who answers here, the usual model first: by their last answers, so nothing before the first one.
func (c *Client) Behind() []Behind {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []Behind
	for _, n := range []string{c.Default, c.Fast} {
		if b, ok := c.behind[n]; ok && !slices.Contains(out, b) {
			out = append(out, b)
		}
	}
	return out
}

// Still is why nobody thinks along right now; nil while the model answers. A
// single answer that did not come is no reason to say so.
func (c *Client) Still() *fault.Fault {
	if !c.Ready() {
		return None()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.still()
}

func (c *Client) still() *fault.Fault {
	switch {
	case c.bad == nil,
		c.bad.Code == "model-away" && time.Since(c.since) < 2*time.Minute,
		c.bad.Code == "model-locked" && c.bad.Wait < settling,
		c.bad.Code == "model-refuses" && c.times < 3:
		return nil
	}
	return c.bad
}

// settling is how long the cell's gateway may take to learn the key of an app that was just added: a
// minute or two, some more on a busy machine. Until then its no is nothing to worry anybody with.
const settling = 5 * time.Minute

func (c *Client) heard(err error) {
	var bad *fault.Fault
	if errors.As(err, &bad) && bad.Code != "no-model" && !strings.HasPrefix(bad.Code, "model-") || err != nil && bad == nil {
		return // stopped by the person
	}
	c.mu.Lock()
	turned := (c.bad == nil) != (bad == nil) || bad != nil && c.bad.Code != bad.Code
	if c.times++; turned {
		c.times = 1
	}
	back := turned && bad == nil && time.Since(c.since) >= settling
	if turned && bad != nil && (c.bad == nil || bad.Code == "model-locked") {
		c.since = time.Now()
	}
	c.bad = bad
	said := ""
	if f := c.still(); f != nil {
		said = f.Code
	}
	told := said != c.said
	c.said = said
	c.mu.Unlock()
	if told && c.Turned != nil {
		c.Turned()
	}
	if back && c.Back != nil {
		c.Back()
	}
}

func (c *Client) Ready() bool { return c != nil && c.URL != "" }

// None is the fault where no model answers.
func None() *fault.Fault {
	return fault.New(503, "no-model",
		"Gerade denkt hier niemand mit. | Es ist kein KI-Modell verbunden. Alles andere geht weiter, und nichts bleibt liegen: Ich hole es nach. | Jemand aus der Verwaltung verbindet eines in der Console unter KI.",
		"Nobody is thinking along right now. | No AI model is connected. Everything else keeps working, and nothing is lost: I will catch up. | An admin connects one in the console under AI.").After(20 * time.Minute)
}

// Msg is one turn. Role is system, user, assistant or tool.
type Msg struct {
	Role   string `json:"role"`
	Text   string `json:"text,omitempty"`
	Calls  []Call `json:"calls,omitempty"`
	CallID string `json:"callId,omitempty"`
	// Reasoning goes back to the provider unchanged, some need it to go on.
	Reasoning string `json:"reasoning,omitempty"`
	Signature string `json:"signature,omitempty"`
	Files     []File `json:"files,omitempty"`
}

// Call is a tool the model wants run.
type Call struct {
	ID   string          `json:"id"`
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
}

// File goes along with a user message: a picture, a PDF or text.
type File struct {
	ID   int64  `json:"id,omitempty"`
	Name string `json:"name"`
	Mime string `json:"mime"`
	Data []byte `json:"-"`
}

type Tool struct {
	Name, About string
	Schema      any
}

// Req is one question to a model.
type Req struct {
	// What names the work, for counting: "read-mail".
	What   string
	Model  string
	Msgs   []Msg
	Tools  []Tool
	Effort string // low, medium or high; empty: the provider's own
	Max    int    // output tokens, 8000 when 0
	// On hears the answer's text as it comes.
	On func(text string)
}

type wireCall struct {
	Index    int    `json:"index,omitempty"`
	ID       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

func content(m Msg) any {
	if len(m.Files) == 0 {
		return m.Text
	}
	parts := []map[string]any{}
	if m.Text != "" {
		parts = append(parts, map[string]any{"type": "text", "text": m.Text})
	}
	for _, f := range m.Files {
		name := "File " + f.Name
		if f.ID != 0 { // by its number the model hands it to an operation
			name += fmt.Sprintf(" (number %d)", f.ID)
		}
		parts = append(parts, map[string]any{"type": "text", "text": name + ":"})
		switch {
		case strings.HasPrefix(f.Mime, "image/"):
			parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]any{"url": "data:" + f.Mime + ";base64," + base64.StdEncoding.EncodeToString(f.Data)}})
		case f.Mime == "application/pdf":
			parts = append(parts, map[string]any{"type": "file", "file": map[string]any{"filename": f.Name, "file_data": "data:application/pdf;base64," + base64.StdEncoding.EncodeToString(f.Data)}})
		default:
			parts = append(parts, map[string]any{"type": "text", "text": string(f.Data)})
		}
	}
	return parts
}

// Chat asks for the model's next turn.
func (c *Client) Chat(ctx context.Context, r Req) (Msg, error) {
	if !c.Ready() {
		return Msg{}, None()
	}
	if c.Slots != nil {
		select {
		case c.Slots <- struct{}{}:
			defer func() { <-c.Slots }()
		case <-ctx.Done():
			return Msg{}, ctx.Err()
		}
	}
	if r.Model == "" {
		r.Model = c.Default
	}
	if r.Max == 0 {
		r.Max = 8000
	}
	msgs := []map[string]any{}
	for _, m := range r.Msgs {
		w := map[string]any{"role": m.Role, "content": content(m)}
		if m.CallID != "" {
			w["tool_call_id"] = m.CallID
		}
		if m.Reasoning != "" {
			w["reasoning_content"] = m.Reasoning
		}
		if m.Signature != "" {
			w["reasoning_signature"] = m.Signature
		}
		var calls []wireCall
		for _, k := range m.Calls {
			x := wireCall{ID: k.ID, Type: "function"}
			x.Function.Name, x.Function.Arguments = k.Name, string(k.Args)
			calls = append(calls, x)
		}
		if calls != nil {
			w["tool_calls"] = calls
		}
		msgs = append(msgs, w)
	}
	body := map[string]any{"model": r.Model, "messages": msgs, "max_completion_tokens": r.Max, "stream": true, "stream_options": map[string]any{"include_usage": true}}
	c.mu.Lock()
	if r.Effort != "" && !c.plain[r.Model] {
		body["reasoning_effort"] = r.Effort
	}
	c.mu.Unlock()
	if len(r.Tools) > 0 {
		var ts []map[string]any
		for _, t := range r.Tools {
			ts = append(ts, map[string]any{"type": "function", "function": map[string]any{"name": t.Name, "description": t.About, "parameters": t.Schema}})
		}
		body["tools"] = ts // the model chooses: many refuse to be made to call one
	}
	b, err := json.Marshal(body)
	if err != nil {
		return Msg{}, err
	}
	b = words.ReadJSON(b, who.From(ctx).Lang)
	for try := 0; ; try++ {
		m, again, err := c.ask(ctx, b, r)
		if err == nil {
			if _, sent := body["reasoning_effort"]; !sent && r.Effort != "" {
				c.mu.Lock()
				if c.plain == nil {
					c.plain = map[string]bool{}
				}
				c.plain[r.Model] = true
				c.mu.Unlock()
			}
			c.heard(nil)
			return m, nil
		}
		// Not every model takes an effort, nor back what it thought before once a word above it has changed.
		// Those that do not refuse the whole request.
		var f *fault.Fault
		if errors.As(err, &f) && f.Code == "model-refuses" {
			_, effort := body["reasoning_effort"]
			thought := slices.ContainsFunc(msgs, func(w map[string]any) bool { return w["reasoning_signature"] != nil || w["reasoning_content"] != nil })
			if thought && (!effort || thinking.MatchString(err.Error())) {
				for _, w := range msgs {
					delete(w, "reasoning_signature")
					delete(w, "reasoning_content")
				}
			} else {
				delete(body, "reasoning_effort")
			}
			if effort || thought {
				if b, err = json.Marshal(body); err != nil {
					return Msg{}, err
				}
				b = words.ReadJSON(b, who.From(ctx).Lang)
				continue
			}
		}
		if again == 0 || try >= 3 {
			if ctx.Err() == nil {
				c.heard(err)
			}
			return Msg{}, err
		}
		select {
		case <-ctx.Done():
			return Msg{}, ctx.Err()
		case <-time.After(again << try):
		}
	}
}

// away is the fault where the model does not answer.
func away(err error) *fault.Fault {
	return fault.New(502, "model-away",
		"Ich komme gerade nicht zum Nachdenken. | Das KI-Modell antwortet nicht. Es ist nichts verloren. | Ich versuche es von selbst wieder, meist hilft eine Minute.",
		"I cannot think right now. | The AI model does not answer. Nothing is lost. | I try again by myself; a minute usually helps.").With(err).After(3 * time.Minute)
}

// Unheard is the code where the speech model says no to a recording and would say so again.
const Unheard = "unheard"

// deaf is what a person reads when the speech model does not answer. It is a big one: where the
// machine has no room for it, it does not run, and everything typed works all the same.
func deaf(err error) *fault.Fault {
	return fault.New(503, "speech-away",
		"Ich kann gerade nicht zuhören. | Das Modell, das Gesprochenes aufschreibt, läuft im Moment nicht, meist fehlt auf der Maschine der Platz dafür. Was du tippst, verstehe ich wie immer. | Tipp es kurz ein.",
		"I cannot listen right now. | The model that writes down speech is not running at the moment, mostly because the machine has no room for it. What you type I understand as always. | Type it in a few words.").With(err).After(3 * time.Minute)
}

var thinking = regexp.MustCompile(`(?i)signature|thinking. block`)

var unpaid = regexp.MustCompile(`(?i)insufficient_quota|credit balance`)

// refused is the fault where the model says no and would say so again: mostly only a person can change that.
func (c *Client) refused(status int, err error) *fault.Fault {
	switch {
	case status == http.StatusPaymentRequired || unpaid.MatchString(err.Error()):
		return fault.New(502, "model-unpaid",
			"Das Guthaben für das KI-Modell ist aufgebraucht. | Bis es wieder aufgeladen ist, denkt hier niemand mit. Alles andere geht weiter, und nichts bleibt liegen. | Jemand aus der Verwaltung lädt es beim Anbieter auf oder nimmt in der Console unter KI ein anderes Modell.",
			"The credit for the AI model is used up. | Until it is topped up, nobody thinks along here. Everything else keeps working, and nothing is lost. | An admin tops it up with the provider, or picks another model in the console under AI.").With(err).After(time.Hour)
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		wait := c.locked()
		if wait < settling {
			return fault.New(502, "model-locked",
				"Das KI-Modell kennt mich noch nicht. | Das ist normal, wenn es diese App hier erst seit eben gibt, und dauert meist ein, zwei Minuten. Es ist nichts verloren. | Versuch es gleich noch einmal. Was von selbst läuft, hole ich nach.",
				"The AI model does not know me yet. | That is normal when this app has only just been added, and usually takes a minute or two. Nothing is lost. | Try again in a moment. What runs by itself I catch up on.").With(err).After(wait)
		}
		return fault.New(502, "model-locked",
			"Das KI-Modell lässt mich nicht hinein. | Der Zugang, den wir dafür haben, gilt dort nicht. Alles andere geht weiter, und nichts bleibt liegen. | Jemand aus der Verwaltung prüft ihn in der Console unter KI.",
			"The AI model does not let me in. | The access we have for it is not accepted there. Everything else keeps working, and nothing is lost. | An admin checks it in the console under AI.").With(err).After(wait)
	}
	return fault.New(502, "model-refuses",
		"Das KI-Modell nimmt nicht an, worum ich es bitte. | Gleich noch einmal zu fragen ändert daran nichts. Es ist nichts verändert und nichts verloren. | Meist hilft ein anderes Modell: Jemand aus der Verwaltung stellt es in der Console unter KI ein.",
		"The AI model does not accept what I ask of it. | Asking again right away does not change that. Nothing was changed and nothing is lost. | Another model usually helps: an admin picks it in the console under AI.").With(err).After(time.Hour)
}

// locked is when to knock again where the model does not let the app in: soon at first, for the gateway may
// not know its key yet, and then after as long as it has been shut already.
func (c *Client) locked() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.bad == nil || c.bad.Code != "model-locked" {
		return 15 * time.Second
	}
	return min(max(time.Since(c.since), 15*time.Second), time.Hour)
}

// unfit is the fault where the model answers, and never in a form the app can use.
func unfit(err error) *fault.Fault {
	return fault.New(502, "model-unfit",
		"Damit kommt das KI-Modell nicht zurecht. | Es hat mehrmals geantwortet, aber nie so, dass ich es verwenden kann. Es ist nichts verändert. | Versuch es noch einmal. Bleibt es so, hilft ein stärkeres Modell: Jemand aus der Verwaltung stellt es in der Console unter KI ein.",
		"The AI model cannot cope with this. | It answered several times, but never in a way I can use. Nothing was changed. | Try once more. If it stays like this, a stronger model helps: an admin picks it in the console under AI.").With(err)
}

const quiet = 2 * time.Minute // the longest silence within an answer

func (c *Client) ask(ctx context.Context, body []byte, r Req) (Msg, time.Duration, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(quiet, cancel)
	defer timer.Stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.URL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Msg{}, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Key)
	res, err := c.client().Do(req)
	if err != nil {
		return Msg{}, time.Second, away(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		text, _ := io.ReadAll(io.LimitReader(res.Body, 4000))
		err := fmt.Errorf("the model gateway answered %d: %s", res.StatusCode, strings.TrimSpace(string(text)))
		wait := time.Duration(0)
		if res.StatusCode == 429 || res.StatusCode >= 500 {
			wait = 2 * time.Second
			if s, e := strconv.Atoi(res.Header.Get("Retry-After")); e == nil {
				if wait = time.Duration(s) * time.Second; s > 60 {
					wait = 0
				}
			}
		}
		if res.StatusCode == 429 && unpaid.Match(text) {
			return Msg{}, 0, c.refused(res.StatusCode, err)
		}
		if res.StatusCode == 429 && wait == 0 {
			return Msg{}, 0, fault.New(429, "model-limit",
				"Für diese Stunde ist die KI aufgebraucht. | Die Grenze, die für diese App gilt, ist erreicht. | Ich mache in der nächsten Stunde von selbst weiter.",
				"The AI is used up for this hour. | The limit set for this app is reached. | I go on by myself in the next hour.").With(err).After(20 * time.Minute)
		}
		if res.StatusCode == 404 { // the gateway knows no model by this name: nobody connected one
			return Msg{}, 0, None().With(err)
		}
		if res.StatusCode >= 400 && res.StatusCode < 500 && res.StatusCode != http.StatusRequestTimeout && res.StatusCode != http.StatusConflict && res.StatusCode != 429 {
			return Msg{}, 0, c.refused(res.StatusCode, err)
		}
		return Msg{}, wait, away(err)
	}
	m, in, out, err := read(res, func(s string) {
		if r.On != nil && s != "" {
			r.On(s)
		}
	}, func() { timer.Reset(quiet) }, func(model string) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.behind == nil {
			c.behind = map[string]Behind{}
		}
		c.behind[r.Model] = Behind{model, res.Header.Get("X-Cell-Provider")}
	})
	if err != nil {
		if r.On != nil && m.Text != "" {
			return Msg{}, 0, away(err) // part of it was shown: do not say it twice
		}
		return Msg{}, time.Second, away(err)
	}
	if c.Used != nil {
		c.Used(r.What, r.Model, in, out)
	}
	return m, 0, nil
}

func (c *Client) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

type part struct {
	Content            string     `json:"content"`
	ReasoningContent   string     `json:"reasoning_content"`
	ReasoningSignature string     `json:"reasoning_signature"`
	ToolCalls          []wireCall `json:"tool_calls"`
}

type chunk struct {
	Choices []struct {
		Delta   part `json:"delta"`
		Message part `json:"message"`
	} `json:"choices"`
	Usage *struct {
		In  int `json:"prompt_tokens"`
		Out int `json:"completion_tokens"`
	} `json:"usage"`
	Error json.RawMessage `json:"error"`
	Model string          `json:"model"`
}

func read(res *http.Response, on func(string), alive func(), model func(string)) (m Msg, in, out int, err error) {
	m.Role = "assistant"
	var text, reasoning, signature strings.Builder
	calls, at := []wireCall{}, map[int]int{}
	take := func(p part, whole bool) {
		text.WriteString(p.Content)
		on(p.Content)
		reasoning.WriteString(p.ReasoningContent)
		signature.WriteString(p.ReasoningSignature)
		for i, k := range p.ToolCalls {
			if whole {
				k.Index = i
			}
			j, ok := at[k.Index]
			if !ok || (k.ID != "" && calls[j].ID != "" && k.ID != calls[j].ID) {
				j = len(calls)
				at[k.Index] = j
				calls = append(calls, wireCall{})
			}
			if k.ID != "" {
				calls[j].ID = k.ID
			}
			calls[j].Function.Name += k.Function.Name
			calls[j].Function.Arguments += k.Function.Arguments
		}
	}
	done := func(c chunk, whole bool) error {
		if len(c.Error) > 0 && string(c.Error) != "null" {
			return fmt.Errorf("the model broke off: %s", c.Error)
		}
		if c.Usage != nil {
			in, out = c.Usage.In, c.Usage.Out
		}
		if c.Model != "" {
			model(c.Model)
		}
		if len(c.Choices) > 0 {
			if whole {
				take(c.Choices[0].Message, true)
			} else {
				take(c.Choices[0].Delta, false)
			}
		}
		return nil
	}
	if mt, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type")); mt != "text/event-stream" {
		var c chunk
		if err = json.NewDecoder(res.Body).Decode(&c); err == nil {
			err = done(c, true)
		}
	} else {
		lines := bufio.NewReaderSize(res.Body, 64<<10)
		ended := false
		for !ended {
			line, e := lines.ReadString('\n')
			alive()
			if data, ok := strings.CutPrefix(strings.TrimSpace(line), "data:"); ok {
				if data = strings.TrimSpace(data); data == "[DONE]" {
					ended = true
					break
				}
				var c chunk
				if err = json.Unmarshal([]byte(data), &c); err != nil {
					break
				}
				if err = done(c, false); err != nil {
					break
				}
			}
			if e != nil {
				if !errors.Is(e, io.EOF) {
					err = e
				}
				break
			}
		}
	}
	m.Text, m.Reasoning, m.Signature = text.String(), reasoning.String(), signature.String()
	for i, k := range calls {
		args := json.RawMessage(strings.TrimSpace(k.Function.Arguments))
		if len(args) == 0 {
			args = json.RawMessage(`{}`)
		}
		if k.ID == "" {
			k.ID = fmt.Sprintf("call_%d", i)
		}
		m.Calls = append(m.Calls, Call{ID: k.ID, Name: k.Function.Name, Args: args})
	}
	if err == nil && m.Text == "" && len(m.Calls) == 0 {
		err = errors.New("the model answered nothing")
	}
	return m, in, out, err
}

// Answer is the tool Ask has the model fill in. A stand-in for a model knows by it that an answer in
// a form is wanted.
const Answer = "answer"

// Ask gets an answer in T's form: the model fills in one tool, its input is
// checked against T, and one that does not fit goes back twice with what is wrong.
// The tool is asked for in words: Claude's models refuse a request that forces one.
func Ask[T any](ctx context.Context, c *Client, r Req) (T, error) {
	var out T
	s, err := jsonschema.For[T](nil)
	if err != nil {
		return out, err
	}
	check, err := s.Resolve(nil)
	if err != nil {
		return out, err
	}
	r.Tools = []Tool{{Name: Answer, About: "Your whole answer goes in here, complete, in one call.", Schema: s}}
	const how = "Give your answer by calling the tool " + Answer + ", once, with everything in it. Nobody reads what you write beside it."
	if r.Msgs = slices.Clone(r.Msgs); len(r.Msgs) > 0 && r.Msgs[0].Role == "system" {
		r.Msgs[0].Text += "\n\n" + how
	} else {
		r.Msgs = slices.Insert(r.Msgs, 0, Msg{Role: "system", Text: how})
	}
	var last error
	for range 3 {
		m, err := c.Chat(ctx, r)
		if err != nil {
			return out, err
		}
		raw := json.RawMessage(nil)
		if len(m.Calls) > 0 {
			raw = m.Calls[0].Args
		} else if i, j := strings.IndexByte(m.Text, '{'), strings.LastIndexByte(m.Text, '}'); i >= 0 && j > i {
			raw = json.RawMessage(m.Text[i : j+1]) // a provider that ignores the tool still answers in its form
		}
		var v any
		if raw == nil {
			last = errors.New("the tool was not called")
		} else if last = json.Unmarshal(raw, &v); last == nil {
			if last = check.Validate(v); last == nil {
				return out, json.Unmarshal(raw, &out)
			}
		}
		say := "That does not fit the form: " + last.Error() + ". Answer once more, complete, with the tool."
		r.Msgs = append(r.Msgs, m)
		if len(m.Calls) > 0 {
			for _, k := range m.Calls {
				r.Msgs = append(r.Msgs, Msg{Role: "tool", CallID: k.ID, Text: say})
			}
		} else {
			r.Msgs = append(r.Msgs, Msg{Role: "user", Text: say})
		}
	}
	return out, unfit(fmt.Errorf("the answer never fit its form: %w", last))
}

// Hear writes down what was said in a recording.
func (c *Client) Hear(ctx context.Context, name string, audio io.Reader) (string, error) {
	if !c.Ready() || c.Speech == "" {
		return "", fault.New(503, "no-speech",
			"Ich kann hier noch nicht zuhören. | Die Zelle hat kein Modell für Sprache eingeschaltet. | Tipp es ein, oder bitte die Verwaltung, Sprache einzuschalten.",
			"I cannot listen here yet. | The cell has no speech model switched on. | Type it, or ask an admin to switch speech on.")
	}
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	f, err := w.CreateFormFile("file", name)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, audio); err != nil {
		return "", err
	}
	_ = w.WriteField("model", c.Speech)
	_ = w.WriteField("response_format", "json")
	_ = w.Close()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.URL, "/")+"/audio/transcriptions", &b)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.Key)
	res, err := c.client().Do(req)
	if err != nil {
		return "", deaf(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType, http.StatusUnprocessableEntity:
		return "", fault.New(422, Unheard,
			"Diese Aufnahme kann ich nicht aufschreiben. | Sie ist zu lang, oder es ist ein Format, das ich nicht kenne. | Schick sie in kürzeren Stücken, oder erzähl mir kurz, worum es ging.",
			"I cannot write this recording down. | It is too long, or in a format I do not know. | Send it in shorter pieces, or tell me in a few words what it was about.").With(fmt.Errorf("speech answered %d: %.500s", res.StatusCode, raw))
	default:
		return "", deaf(fmt.Errorf("speech answered %d: %.500s", res.StatusCode, raw))
	}
	var out struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", deaf(err)
	}
	return strings.TrimSpace(out.Text), nil
}
