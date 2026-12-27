// Package agent is the app's own agent: a model with every operation of the
// app as a tool, talking with a person or working by itself.
package agent

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/cell"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/live"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

//go:embed base.md
var base string

// Agent runs the talks of an app.
type Agent struct {
	R     *op.Registry
	AI    *ai.Client
	Hub   *live.Hub
	Files *files.Files
	// File finds a file the person in ctx may open; nil: any that is there.
	File func(ctx context.Context, id int64) (files.File, error)
	// App is the product's name, Company the company's.
	App     string
	Company func() string
	Zone    func() *time.Location
	// Prompt adds what the app's agent has to know: what the app is about and what is true today.
	Prompt func(ctx context.Context) string
	// Cell leads to the other apps' tools; nil: there are none.
	Cell *cell.Cell
	// Reach is Cell.UseAsking where something else stands in for the other apps, as in the example.
	Reach func(ctx context.Context, tool string, in any, yes *cell.Asks, out any) error
	// WorksWith are the catalog names of the apps whose tools it uses.
	WorksWith []string
	// Base is the context talks run under, so they outlive the request that started them.
	Base context.Context

	desk    *desk.Desk
	mu      sync.Mutex
	running map[int64]*run
	other   map[string]others // by person
}

type run struct{ stop context.CancelFunc }

// Turn is one entry of a talk as a page shows it.
type Turn struct {
	ID    int64       `json:"id"`
	Role  string      `json:"role" jsonschema:"user or agent"`
	Text  string      `json:"text,omitempty"`
	Steps []Step      `json:"steps,omitempty" jsonschema:"what the agent did for this answer"`
	Cards []int64     `json:"cards,omitempty" jsonschema:"proposals that came up, by number"`
	Files []ai.File   `json:"files,omitempty"`
	Fault *fault.Said `json:"fault,omitempty"`
	At    string      `json:"at"`
}

// Step is one thing the agent did.
type Step struct {
	Op    string `json:"op"`
	Title string `json:"title"`
	OK    bool   `json:"ok"`
	// Assumed is what the agent kept although nobody had said it (invented.go).
	Assumed []string `json:"assumed,omitempty" jsonschema:"kept although nobody had said it"`
}

// Talk is one conversation.
type Talk struct {
	ID     int64  `json:"id"`
	Sub    string `json:"-" db:"sub"`
	Title  string `json:"title"`
	Ref    string `json:"ref,omitempty" jsonschema:"the page it was about, such as company/12"`
	At     string `json:"at"`
	LastAt string `json:"lastAt" db:"last_at"`
}

// body is a turn as it is kept: the message, and what the page needs beside it.
type body struct {
	ai.Msg
	Ref string `json:"ref,omitempty"` // the page they were on when they wrote it
	// Changed is what they had changed on that card and not sent.
	Changed map[string]any `json:"changed,omitempty"`
	Steps   []Step         `json:"steps,omitempty"`
	Cards   []int64        `json:"cards,omitempty"`
	Fault   *fault.Said    `json:"fault,omitempty"`
}

type kept struct {
	ID   int64  `json:"id"`
	Role string `json:"role"`
	Body body   `json:"body" db:"body,json"`
	At   string `json:"at"`
}

// Register adds the talk's operations. They are the page's and the
// assistant's way to the agent; the agent itself does not call them.
func (a *Agent) Register(d *desk.Desk) {
	a.running = map[int64]*run{}
	d.Spoke = a.spoke
	a.elsewhere(d)
	const own = "it is the conversation itself."
	type sayIn struct {
		Talk  int64   `json:"talk,omitempty" jsonschema:"the conversation to go on with; left out, a new one starts"`
		Text  string  `json:"text"`
		Files []int64 `json:"files,omitempty" jsonschema:"files uploaded before, by number"`
		Ref   string  `json:"ref,omitempty" jsonschema:"what the person looks at, such as company/12"`
		// Changed is what stands on the card before them and nowhere else.
		Changed map[string]any `json:"changed,omitempty" jsonschema:"when that is a card: the fields they have changed on it and not sent yet"`
	}
	type talkOut struct {
		Talk    Talk   `json:"talk"`
		Turns   []Turn `json:"turns"`
		Running bool   `json:"running"`
	}
	type idIn struct {
		Talk int64 `json:"talk"`
	}
	op.Add(a.R, op.Op{Name: "say", Kind: op.Read, Title: words.T{De: "Dem Agenten schreiben", En: "Write to the agent"}, Closed: own,
		About: "Says something to the app's agent. The answer comes live and is in getTalk."},
		func(ctx context.Context, in sayIn) (talkOut, error) {
			t, err := a.say(ctx, in.Talk, in.Text, in.Files, in.Ref, in.Changed)
			return talkOut{Talk: t, Running: true}, err
		})
	op.Add(a.R, op.Op{Name: "getTalk", Kind: op.Read, Title: words.T{De: "Gespräch lesen", En: "Read a conversation"}, Closed: own,
		About: "Reads one conversation with the agent."},
		func(ctx context.Context, in idIn) (talkOut, error) {
			t, err := a.talk(ctx, in.Talk)
			if err != nil {
				return talkOut{}, err
			}
			a.mu.Lock()
			running := a.running[in.Talk] != nil // before the turns: once it has ended, they are all there
			a.mu.Unlock()
			turns, err := a.turns(ctx, in.Talk)
			return talkOut{Talk: t, Turns: turns, Running: running}, err
		})
	op.Add(a.R, op.Op{Name: "stopTalk", Kind: op.Read, Title: words.T{De: "Agenten anhalten", En: "Stop the agent"}, Closed: own,
		About: "Stops the answer that is on its way."},
		func(ctx context.Context, in idIn) (struct{}, error) {
			if _, err := a.talk(ctx, in.Talk); err != nil {
				return struct{}{}, err
			}
			a.mu.Lock()
			defer a.mu.Unlock()
			if r := a.running[in.Talk]; r != nil {
				r.stop()
			}
			return struct{}{}, nil
		})
	type talks struct {
		Talks  []Talk `json:"talks"`
		Coming bool   `json:"coming,omitempty" jsonschema:"something they said without a network is here and not in a talk yet: ask again in a moment"`
	}
	op.Add(a.R, op.Op{Name: "listTalks", Kind: op.Read, Title: words.T{De: "Gespräche ansehen", En: "See conversations"}, Closed: own,
		About: "Lists the person's own conversations with the agent, newest first."},
		func(ctx context.Context, _ struct{}) (talks, error) {
			l, err := store.All[Talk](ctx, a.R.DB, `SELECT id, sub, title, ref, at, last_at FROM kit_talk WHERE sub=? ORDER BY last_at DESC LIMIT 50`, who.From(ctx).Sub)
			if err != nil {
				return talks{}, err
			}
			n, err := store.One[int](ctx, a.R.DB, `SELECT count(*) FROM kit_job WHERE kind=? AND state IN ('waiting','running') AND payload->>'$.sub'=?`, SayLater, who.From(ctx).Sub)
			return talks{l, n > 0}, err
		})
}

// SayLater is the operation, and the job, that brings what somebody said without a network into a talk.
const SayLater = "sayLater"

func (a *Agent) talk(ctx context.Context, id int64) (Talk, error) {
	t, err := store.One[Talk](ctx, a.R.DB, `SELECT id, sub, title, ref, at, last_at FROM kit_talk WHERE id=? AND sub=?`, id, who.From(ctx).Sub)
	if err != nil {
		return t, fault.Missing("Dieses Gespräch", "This conversation").With(err)
	}
	return t, nil
}

func (a *Agent) kept(ctx context.Context, talk int64) ([]kept, error) {
	return store.All[kept](ctx, a.R.DB, `SELECT id, role, body, at FROM kit_turn WHERE talk=? ORDER BY id`, talk)
}

// spoke is what the person last wrote, and which cards stood in the answer they had before them then.
func (a *Agent) spoke(ctx context.Context, talk int64) (s desk.Said) {
	all, err := a.kept(ctx, talk)
	if err != nil {
		return s
	}
	i := len(all) - 1
	for i >= 0 && all[i].Role != "user" {
		i--
	}
	for last := i; i >= 0 && all[i].Role == "user"; i-- { // two messages in a row are one word of theirs
		if i == last {
			s.At, s.Ref = store.Parse(all[i].At), all[i].Body.Ref
		}
		s.Text = all[i].Body.Text + "\n" + s.Text
	}
	for ; i >= 0 && all[i].Role != "user"; i-- {
		s.Cards = append(s.Cards, all[i].Body.Cards...)
	}
	return s
}

// became says how the cards of a talk stand now. People decide them where they see them, and the talk holds only
// that they were laid out.
func (a *Agent) became(ctx context.Context, past []kept) (string, error) {
	var ids []int64
	for _, k := range past {
		for _, c := range k.Body.Cards {
			if !slices.Contains(ids, c) {
				ids = append(ids, c)
			}
		}
	}
	if len(ids) == 0 {
		return "", nil
	}
	ids = ids[max(0, len(ids)-12):]
	raw, _ := json.Marshal(ids)
	type card struct {
		ID    int64  `json:"id"`
		State string `json:"state"`
	}
	cs, err := store.All[card](ctx, a.R.DB, `SELECT id, state FROM proposal WHERE id IN (SELECT value FROM json_each(?))`, string(raw))
	if err != nil {
		return "", err
	}
	means := map[string]string{"open": "waits for their yes", "later": "put off by them", "timed": "they said yes, it is done at its time", "done": "they said yes, it is done", "no": "they said no", "gone": "no longer needed", "failed": "they said yes, it did not work"}
	var say []string
	for _, id := range ids {
		how := "deleted"
		if i := slices.IndexFunc(cs, func(c card) bool { return c.ID == id }); i >= 0 {
			how = cmp.Or(means[cs[i].State], cs[i].State)
		}
		say = append(say, "card "+strconv.FormatInt(id, 10)+": "+how)
	}
	return "\n\n[How the cards of this talk stand now, whatever was said above: " + strings.Join(say, "; ") + ".]", nil
}

// turns joins what the agent did and said between two messages of the person into one answer.
func (a *Agent) turns(ctx context.Context, talk int64) ([]Turn, error) {
	all, err := a.kept(ctx, talk)
	if err != nil {
		return nil, err
	}
	out := []Turn{}
	for _, k := range all {
		if k.Role == "user" {
			out = append(out, Turn{ID: k.ID, Role: "user", Text: k.Body.Text, Files: k.Body.Files, At: k.At})
			continue
		}
		if len(out) == 0 || out[len(out)-1].Role == "user" {
			out = append(out, Turn{ID: k.ID, Role: "agent", At: k.At})
		}
		t := &out[len(out)-1]
		if k.Role == "assistant" && k.Body.Text != "" {
			t.Text = strings.TrimSpace(t.Text + "\n\n" + k.Body.Text)
		}
		t.Steps = append(t.Steps, k.Body.Steps...)
		for _, c := range k.Body.Cards {
			if !slices.Contains(t.Cards, c) {
				t.Cards = append(t.Cards, c)
			}
		}
		if k.Body.Fault != nil {
			t.Fault = k.Body.Fault
		}
		t.At = k.At
	}
	return out, nil
}

func (a *Agent) keep(ctx context.Context, talk int64, b body) error {
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	_, err = a.R.DB.Insert(ctx, "kit_turn", store.Set{"talk": talk, "role": b.Role, "body": string(raw), "at": store.Now()})
	return err
}

// file is a file the person in ctx may open.
func (a *Agent) file(ctx context.Context, id int64) (files.File, error) {
	if a.File != nil {
		return a.File(ctx, id)
	}
	return a.Files.Get(ctx, id)
}

func (a *Agent) say(ctx context.Context, id int64, text string, fileIDs []int64, ref string, changed map[string]any) (Talk, error) {
	text = strings.TrimSpace(text)
	if text == "" && len(fileIDs) == 0 {
		return Talk{}, fault.Bad("Schreib mir kurz, worum es geht. | | ", "Tell me in a word what it is about. | | ")
	}
	if !a.AI.Ready() {
		return Talk{}, ai.None()
	}
	me := who.From(ctx)
	m := ai.Msg{Role: "user", Text: text}
	for _, f := range fileIDs {
		x, err := a.file(ctx, f)
		if err != nil {
			return Talk{}, err
		}
		m.Files = append(m.Files, ai.File{ID: x.ID, Name: x.Name, Mime: x.Mime})
	}
	var t Talk
	err := a.R.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
		var err error
		if id == 0 {
			title := text
			if title == "" {
				title = m.Files[0].Name
			}
			title = store.Short(title)
			if id, err = a.R.DB.Insert(ctx, "kit_talk", store.Set{"sub": me.Sub, "title": title, "ref": ref, "at": store.Now(), "last_at": store.Now()}); err != nil {
				return err
			}
		}
		if t, err = a.talk(ctx, id); err != nil {
			return err
		}
		if err := a.R.DB.Update(ctx, "kit_talk", id, store.Set{"last_at": store.Now()}); err != nil {
			return err
		}
		return a.keep(ctx, id, body{Msg: m, Ref: ref, Changed: changed})
	})
	if err != nil {
		return t, err
	}
	under, stop := context.WithCancel(desk.InTalk(who.With(a.Base, me), id))
	mine := &run{stop}
	a.mu.Lock()
	busy := a.running[id]
	a.running[id] = mine
	a.mu.Unlock()
	if busy != nil {
		busy.stop() // a new message while it answers: it starts over with both
	}
	go func() {
		defer stop()
		a.answer(who.As(under, who.Chat), id, me, ref)
		a.mu.Lock()
		last := a.running[id] == mine
		if last {
			delete(a.running, id)
		}
		a.mu.Unlock()
		if last {
			a.tell(me, id, "done", nil)
		}
	}()
	return t, nil
}

func (a *Agent) tell(me who.Person, talk int64, kind string, data map[string]any) {
	if a.Hub == nil {
		return
	}
	if data == nil {
		data = map[string]any{}
	}
	data["talk"], data["kind"] = talk, kind
	a.Hub.Send(live.Event{Name: "talk", To: me.Sub, Data: data})
}

func (a *Agent) answer(ctx context.Context, talk int64, me who.Person, ref string) {
	err := fault.Safely(func() error { return a.turn(ctx, talk, me, ref) })
	if err != nil && ctx.Err() == nil {
		said := fault.Of(err).Tell(me.Lang, me.Admin)
		slog.Error("talk", "talk", talk, "error", err)
		if e := a.keep(context.WithoutCancel(ctx), talk, body{Msg: ai.Msg{Role: "note"}, Fault: &said}); e != nil {
			slog.Error("talk", "error", e)
		}
		a.tell(me, talk, "fault", map[string]any{"fault": said})
	}
}

const rounds = 30 // model calls for one answer

func (a *Agent) turn(ctx context.Context, talk int64, me who.Person, ref string) error {
	past, err := a.kept(ctx, talk)
	if err != nil {
		return err
	}
	lang, write := spoken(past), theirs
	if l := tongues[lang]; l != "" {
		write = "Write in " + l + ": they do. The page, a tool's answer or a text they pass on may be in another language, your answer is not."
	}
	msgs := []ai.Msg{{Role: "system", Text: a.system(ctx, me, write)}}
	for i, k := range past {
		m := k.Body.Msg
		if k.Role == "note" {
			continue
		}
		// What a tool answered long ago can be asked again; the words stay.
		if m.Role == "tool" && i < len(past)-40 && len(m.Text) > 300 {
			m.Text = "[left out: look again if you need it]"
		}
		for j, f := range m.Files {
			if i < len(past)-20 {
				m.Files[j].Mime, m.Files[j].Data = "text/plain", []byte("[sent earlier]")
				continue
			}
			x, err := a.file(ctx, f.ID)
			var data []byte
			if err == nil {
				_, data, err = a.Files.Read(ctx, f.ID)
			}
			if err != nil { // deleted since, or no longer for them: the talk goes on without it
				slog.Info("talk without a file", "talk", talk, "file", f.ID, "error", err)
				m.Files[j].Mime, m.Files[j].Data = "text/plain", []byte("[This file is no longer here, or this person may not open it any more.]")
				continue
			}
			m.Files[j].Data = data
			if !strings.HasPrefix(x.Mime, "image/") && x.Mime != "application/pdf" {
				most := 100_000
				if slices.Contains([]string{".xlsx", ".xls", ".ods", ".csv", ".tsv", ".vcf"}, strings.ToLower(filepath.Ext(x.Name))) {
					most = 12_000 // enough to see what it holds: an operation reads the whole of it by its number
				}
				text, err := files.Words(x.Name, data, most)
				if err == nil && most < 100_000 && len(text) >= most {
					text += "\n[These are the first rows. An operation that takes a file by its number reads all of it.]"
				}
				if err != nil { // the talk goes on without it
					f := fault.Of(err).Say("en")
					text = "[" + f.Error + " " + f.Detail + " " + f.Next + "]"
				}
				m.Files[j].Data = []byte(text)
			}
		}
		msgs = append(msgs, m)
	}
	msgs = forgetThoughts(whole(msgs), true)
	if ref != "" {
		last := &msgs[len(msgs)-1]
		last.Text += "\n\n[They are looking at " + ref + " while they write this."
		if c := past[len(past)-1].Body.Changed; len(c) > 0 {
			x, _ := json.Marshal(c)
			last.Text += " They have changed these fields on it already, which getProposal does not show: " + string(x) + " Keep that in whatever takes its place, and when they say yes to it as it is, pass this as changes."
		}
		last.Text += "]"
	}
	if last := &msgs[len(msgs)-1]; last.Role == "user" {
		now, err := a.became(ctx, past)
		if err != nil {
			return err
		}
		last.Text += now
	}
	tools, o := a.tools(ctx, nil), a.others(ctx)
	if t := a.more(ctx); t != nil {
		tools = append(tools, *t)
	}
	if o.tool != nil {
		tools = append(tools, *o.tool)
	}
	msgs[0].Text += o.lacking()
	said := ""
	return a.loop(ctx, work{what: "talk", lang: lang, asks: onlyAsks(a.spoke(ctx, talk).Text), msgs: msgs, tools: tools, others: o, rounds: rounds,
		on:    func(s string) { a.tell(me, talk, "text", map[string]any{"text": s}) },
		again: func() { a.tell(me, talk, "again", map[string]any{"text": said}) },
		keep: func(b body) error {
			if b.Role == "assistant" && b.Text != "" {
				said += b.Text + "\n\n"
			}
			if len(b.Steps) > 0 {
				a.tell(me, talk, "step", map[string]any{"steps": b.Steps, "cards": b.Cards})
			}
			return a.keep(ctx, talk, b)
		}})
}

// forgetThoughts drops the model's reasoning, of earlier turns only or of all. Several models take their
// reasoning back only below exactly what they read when they had it, and refuse the whole request
// otherwise. Between two turns the hour changes, and what a tool said long ago is left out. Without
// what they thought before, everything is fine: the words and the tools' answers stay.
func forgetThoughts(msgs []ai.Msg, earlier bool) []ai.Msg {
	end := len(msgs)
	if earlier {
		for end > 0 && msgs[end-1].Role != "user" {
			end--
		}
	}
	for i := range msgs[:end] {
		msgs[i].Reasoning, msgs[i].Signature = "", ""
	}
	return msgs
}

// whole drops tool calls that never got their answer (the talk was stopped
// there) and answers without a call: no provider takes half of a pair.
func whole(msgs []ai.Msg) []ai.Msg {
	answered := map[string]bool{}
	for _, m := range msgs {
		if m.Role == "tool" {
			answered[m.CallID] = true
		}
	}
	called := map[string]bool{}
	out := msgs[:0:0]
	for _, m := range msgs {
		if m.Role == "assistant" && len(m.Calls) > 0 {
			all := true
			for _, c := range m.Calls {
				all = all && answered[c.ID]
			}
			if !all {
				if m.Text == "" {
					continue
				}
				m.Calls = nil
			}
			for _, c := range m.Calls {
				called[c.ID] = true
			}
		}
		if m.Role == "tool" && !called[m.CallID] {
			continue
		}
		out = append(out, m)
	}
	return out
}

// theirs is the language of a talk: whoever asks in German is answered in German, also where their page or
// their browser is in English. What the program says by itself, such as a card's title, stays in the page's.
const theirs = `Write in the language they write to you in. Their own last words count, not the notes in square brackets, a text they pass on to you or what a tool answers. Where those words do not tell, such as a name or a number alone, write in {{lang}}.`

func (a *Agent) system(ctx context.Context, me who.Person, write string) string {
	lang := map[string]string{"de": "German"}[me.Lang]
	if lang == "" {
		lang = "English"
	}
	name := me.Name
	if name == "" {
		name = "nobody right now: you work by yourself"
	}
	zone := time.UTC
	if a.Zone != nil {
		zone = a.Zone()
	}
	company := "a company"
	if a.Company != nil && a.Company() != "" {
		company = a.Company()
	}
	s := strings.Replace(base, "{{write}}", write, 1)
	s = strings.NewReplacer("{{app}}", a.App, "{{company}}", company, "{{person}}", name, "{{now}}", time.Now().In(zone).Format("Monday, 2 January 2006, 15:04 MST"), "{{lang}}", lang).Replace(s)
	if a.Prompt != nil {
		s += "\n" + a.Prompt(ctx)
	}
	return s
}

// tools are the ones named, or all that are in daily use: more leads to the rest.
func (a *Agent) tools(ctx context.Context, only []string) []ai.Tool {
	var out []ai.Tool
	for _, o := range a.R.Tools(ctx) {
		if only == nil && !o.Rare || slices.Contains(only, o.Name) {
			out = append(out, ai.Tool{Name: o.Name, About: o.ToolAbout(), Schema: o.ToolSchema()})
		}
	}
	return out
}

const most = 24_000 // characters of a tool's answer the model reads

// work is what the model is given, and who hears of it.
type work struct {
	what   string
	lang   string // what the person writes in, "" where no rule can tell
	asks   bool   // they want to know something and nothing else
	msgs   []ai.Msg
	tools  []ai.Tool
	others others
	rounds int
	on     func(string)
	// again hears that the answer on its way does not count, and comes once more.
	again func()
	keep  func(body) error
}

// loop lets the model work until it answers without calling a tool.
func (a *Agent) loop(ctx context.Context, w work) error {
	me, msgs, o, keep, looked, cards := who.From(ctx), w.msgs, w.others, w.keep, false, false
	doubted := map[string]bool{} // what it was asked about once
	lang := me.Lang
	for range w.rounds {
		m, err := a.AI.Chat(ctx, ai.Req{What: w.what, Msgs: msgs, Tools: w.tools, On: w.on})
		if err != nil {
			return err
		}
		var doubt string
		if m.Text, doubt = proof(m.Text, msgs); doubt == "" && w.again != nil && !w.asks { // somebody is there to say yes
			doubt = a.offered(m.Text, w.tools, cards)
		}
		if s := strange(m.Text, w.lang); s != "" {
			doubt = strings.TrimSpace(doubt + "\n\n" + s)
		}
		if doubt != "" && len(m.Calls) == 0 && !looked {
			looked = true // once: what it says after a second look stays
			msgs = append(msgs, m, ai.Msg{Role: "user", Text: doubt})
			if w.again != nil {
				w.again()
			}
			continue
		}
		msgs = append(msgs, m)
		if err := keep(body{Msg: m}); err != nil {
			return err
		}
		if len(m.Calls) == 0 {
			return nil
		}
		for _, c := range m.Calls {
			if err := ctx.Err(); err != nil {
				return err
			}
			b := body{Msg: ai.Msg{Role: "tool", CallID: c.ID}}
			// Each call is an act of its own in the log.
			var out any
			var text []byte
			var err error
			step := Step{Op: c.Name, Title: c.Name}
			does, args := a.meant(c)
			fields, values := invented(does, args, msgs)
			if again := c.Name + " " + strings.Join(values, "|"); len(fields) > 0 && !doubted[again] {
				doubted[again], err = true, nobodySaid(fields)
			}
			if w.asks && err == nil && does != nil && (does.Kind == op.Reach || does.Kind == op.Final) && !doubted[does.Name] {
				doubted[does.Name], err = true, unasked()
			}
			asked := err != nil
			switch {
			case asked:
			case c.Name == useOther && o.tool != nil:
				out, step.Title, err = a.use(ctx, o, c.Args)
			case c.Name == useMore:
				out, text, step.Op, err = a.useMore(ctx, c.Args)
			default:
				out, text, err = a.R.Tell(ctx, c.Name, c.Args)
			}
			if x := a.R.Get(step.Op); x != nil {
				step.Title = x.Title.In(lang)
			}
			if step.OK = err == nil; step.OK {
				step.Assumed = values
			}
			if err != nil && out == nil {
				f := fault.Of(err)
				if f.Status >= 500 {
					slog.Error("tool", "op", c.Name, "error", err)
				} else { // no words of theirs: only what was tried, and which rule said no
					slog.Info("the agent was told no", "op", c.Name, "step", step.Title, "code", f.Code)
				}
				text, _ = json.Marshal(f.Tell("en", me.Admin))
			} else {
				switch x := out.(type) {
				case desk.Waiting:
					b.Cards = []int64{x.Proposal}
					step.Title = words.T{De: "Vorbereitet, wartet auf dein Ja", En: "Prepared, waits for your yes"}.In(lang)
				case interface{ Card() int64 }: // it did its work, and a card for what comes next lies there
					if n := x.Card(); n != 0 {
						b.Cards = []int64{n}
					}
				case desk.Proposal:
					if x.Waits() { // what the agent looks at with them they see too, and can say yes to
						b.Cards = []int64{x.ID}
					}
				}
				if text == nil {
					if text, err = a.R.Read(ctx, "", out); err != nil {
						return err
					}
				}
			}
			if len(text) > most {
				text = append(text[:most:most], []byte("… [cut here: ask for less or for the next part]")...)
			}
			if b.Text = string(text); step.Op != useMore && !asked { // how something works is no step of the work, and neither is a second look
				b.Steps = []Step{step}
			}
			cards = cards || len(b.Cards) > 0
			msgs = append(msgs, b.Msg)
			if err := keep(b); err != nil {
				return err
			}
		}
	}
	return fault.New(409, "too-long",
		"Damit bin ich nicht fertig geworden. | Es waren mehr Schritte, als ich am Stück mache. Was schon erledigt ist, bleibt. | Sag „weiter“, dann mache ich weiter.",
		"I did not finish this. | It took more steps than I do in one go. What is done stays done. | Say \"go on\" and I continue.")
}

// Work lets the agent do a task by itself, without a talk, and answers its last words.
func (a *Agent) Work(ctx context.Context, what, task string, tools []string, rounds int) (string, error) {
	me := who.From(ctx)
	last := ""
	msgs := []ai.Msg{{Role: "system", Text: a.system(ctx, me, "Write in {{lang}}.")}, {Role: "user", Text: task}}
	err := a.loop(ctx, work{what: what, msgs: msgs, tools: a.tools(ctx, tools), rounds: rounds, keep: func(b body) error {
		if b.Role == "assistant" && b.Text != "" {
			last = b.Text
		}
		return nil
	}})
	if err != nil {
		return last, fmt.Errorf("%s: %w", what, err)
	}
	return last, nil
}
