package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/cell"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// What the company's other apps can do, the agent does there too, as the person it speaks with. All
// their tools at once would crowd out its own, so it gets a list of them in one tool.

const (
	useOther = "useOtherApp"
	// yes is the tool of an app like ours that carries out what waits for a yes. It is never called
	// from here: that yes is a person's, and they give it where they see what they agree to.
	yes = "acceptProposal"
)

// others are the other apps' tools for one person.
type others struct {
	tool  *ai.Tool // nil: there are none
	tools map[string]cell.Tool
	apps  map[string]otherApp
	// away: there may be some, and they do not answer.
	away bool
	// missing are apps this one works with that are not connected, or not yet.
	missing []string
	until   time.Time
}

type otherApp struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	// holds: what leaves the house or cannot be undone waits there for a person's yes.
	holds bool
}

func (a *Agent) others(ctx context.Context) others {
	if a.Cell == nil || a.Cell.Tools == "" {
		return others{}
	}
	sub := who.From(ctx).Sub
	a.mu.Lock()
	o, ok := a.other[sub]
	a.mu.Unlock()
	if ok && time.Now().Before(o.until) {
		return o
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	all, err := a.Cell.OtherTools(ctx)
	switch {
	case errors.Is(err, cell.ErrOff):
		return others{}
	case err != nil:
		slog.Warn("the other apps' tools", "error", err)
		o = others{away: true, until: time.Now().Add(20 * time.Second)}
	default:
		o = a.offer(ctx, all)
		o.until = time.Now().Add(5 * time.Minute)
		for _, app := range a.WorksWith {
			if _, ok := o.apps[app]; !ok { // perhaps it was only just installed
				o.missing, o.until = append(o.missing, app), time.Now().Add(20*time.Second)
			}
		}
	}
	a.mu.Lock()
	if a.other == nil {
		a.other = map[string]others{}
	}
	maps.DeleteFunc(a.other, func(_ string, x others) bool { return time.Now().After(x.until) })
	a.other[sub] = o
	a.mu.Unlock()
	return o
}

// lacking tells the model where it cannot look right now, so that it never takes that for nothing being there.
func (o others) lacking() string {
	switch {
	case o.away:
		return "\n\nThe company's other apps do not answer at the moment. If something would come from one of them, say that you cannot look there right now."
	case len(o.missing) > 0:
		return "\n\nNot connected to this app, or not yet: " + strings.Join(o.missing, ", ") + ". When something would come from there, say that you cannot look there, never that there is nothing."
	}
	return ""
}

// Away says whether the other apps gave no answer when asked what they can do: there may be some.
func (a *Agent) Away(ctx context.Context) bool { return a.others(ctx).away }

// OtherApp is one of the company's other apps, as far as the person may use it.
type OtherApp struct {
	Name, Title, URL string
	// Tools are the names of what it can do, such as crm_getCompany.
	Tools []string
}

// OtherApps says which other apps the person in ctx can use from here. It remembers for a few minutes.
func (a *Agent) OtherApps(ctx context.Context) []OtherApp {
	o := a.others(ctx)
	by := map[string]*OtherApp{}
	for _, t := range slices.Sorted(maps.Keys(o.tools)) {
		app, _, _ := strings.Cut(t, "_")
		if by[app] == nil {
			by[app] = &OtherApp{Name: app, Title: cmp.Or(o.apps[app].Title, app), URL: o.apps[app].URL}
		}
		by[app].Tools = append(by[app].Tools, t)
	}
	out := []OtherApp{}
	for _, app := range slices.Sorted(maps.Keys(by)) {
		out = append(out, *by[app])
	}
	return out
}

// offer picks what the agent may use: everything of an app that asks a person by itself before
// something leaves the house, and only what reads of any other.
func (a *Agent) offer(ctx context.Context, all []cell.Tool) others {
	o := others{tools: map[string]cell.Tool{}, apps: map[string]otherApp{}}
	for _, t := range all {
		app, name, _ := strings.Cut(t.Name, "_")
		x := o.apps[app]
		x.holds = x.holds || name == yes
		o.apps[app] = x
	}
	for _, t := range all {
		app, name, _ := strings.Cut(t.Name, "_")
		x := o.apps[app]
		if name == "getMe" && x.holds {
			if err := a.Cell.Use(ctx, t.Name, struct{}{}, &x); err != nil {
				slog.Warn("another app", "app", app, "error", err)
			}
			o.apps[app] = x
			continue
		}
		if name != yes && (t.Reads || x.holds) {
			o.tools[t.Name] = t
		}
	}
	if len(o.tools) == 0 {
		return o
	}
	names := slices.Sorted(maps.Keys(o.tools))
	list := func(about bool) string {
		var b strings.Builder
		last := ""
		for _, n := range names {
			app, _, _ := strings.Cut(n, "_")
			if app != last {
				x := o.apps[app]
				fmt.Fprintf(&b, "\n%s:", cmp.Or(x.Title, app))
				if x.URL != "" {
					fmt.Fprintf(&b, " (link its things as [name](%s/to/company/12), with the ref its answer gave you)", strings.TrimRight(x.URL, "/"))
				}
				b.WriteString("\n")
				last = app
			}
			b.WriteString("- " + n + takes(o.tools[n].Schema))
			if about {
				b.WriteString(": " + short(o.tools[n].About))
			}
			b.WriteString("\n")
		}
		return b.String()
	}
	text := list(true)
	if len(text) > 30_000 {
		text = list(false)
	}
	o.tool = &ai.Tool{Name: useOther,
		About: "Works in the company's other apps, as the person you speak with and with their rights. Look here before you say that you cannot know or do something: what this app does not hold, one of these may. What leaves the house or is gone for good comes back as a card here, and their yes does it there: so call it, do not send them there. The tools, each with what it takes (? may be left out):\n" + text,
		Schema: map[string]any{"type": "object", "required": []string{"tool"}, "additionalProperties": false, "properties": map[string]any{
			"tool":  map[string]any{"type": "string", "description": "its name from the list"},
			"input": map[string]any{"type": "object", "description": "what it takes, by name", "additionalProperties": true},
		}}}
	return o
}

// takes writes a tool's input in one line: (id, lines: [{…}], state?: open|paid).
func takes(schema any) string {
	raw, _ := json.Marshal(schema)
	var s struct {
		Properties map[string]struct {
			Enum       []any          `json:"enum"`
			Properties map[string]any `json:"properties"`
			Items      struct {
				Properties map[string]any `json:"properties"`
			} `json:"items"`
		} `json:"properties"`
		Required []string `json:"required"`
	}
	_ = json.Unmarshal(raw, &s)
	var must, may []string
	for _, n := range slices.Sorted(maps.Keys(s.Properties)) {
		x := n
		needed := slices.Contains(s.Required, n)
		if !needed {
			x += "?"
		}
		if e := s.Properties[n].Enum; len(e) > 0 && len(e) < 9 {
			x += ": " + strings.ReplaceAll(strings.Trim(fmt.Sprint(e), "[]"), " ", "|")
		}
		if len(s.Properties[n].Properties) > 0 {
			x += ": {…}"
		} else if len(s.Properties[n].Items.Properties) > 0 {
			x += ": [{…}]"
		}
		if needed {
			must = append(must, x)
		} else {
			may = append(may, x)
		}
	}
	return "(" + strings.Join(append(must, may...), ", ") + ")"
}

// short is the first sentence of what a tool is about.
func short(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if i := strings.Index(s, ". "); i > 0 {
		s = s[:i+1]
	}
	if r := []rune(s); len(r) > 160 {
		s = string(r[:158]) + "…"
	}
	return s
}

// use calls another app's tool. title names the step for people.
func (a *Agent) use(ctx context.Context, o others, raw json.RawMessage) (out any, title string, err error) {
	title = words.T{De: "In den anderen Apps nachgesehen", En: "Looked in the other apps"}.In(who.From(ctx).Lang)
	var in struct {
		Tool  string          `json:"tool"`
		Input json.RawMessage `json:"input"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, title, fault.Bad("Das konnte ich so nicht annehmen. | | ", "It takes the name of a tool and its input. | | ").With(err)
	}
	t, ok := o.tools[in.Tool]
	if !ok {
		why := fmt.Errorf("no tool %q in the list", in.Tool)
		if strings.HasSuffix(in.Tool, "_"+yes) {
			why = errors.New("that yes is given in the other app, by the person")
		}
		return nil, title, fault.New(404, "no-such-operation", "Das kann ich dort nicht. | | ", "That is not possible there from here. | | ").With(why)
	}
	app, _, _ := strings.Cut(t.Name, "_")
	x := o.apps[app]
	title = cmp.Or(x.Title, app) + ": " + cmp.Or(t.Title, t.Name)
	var text string // some models write the input as text
	if json.Unmarshal(in.Input, &text) == nil {
		in.Input = json.RawMessage(text)
	}
	if len(in.Input) == 0 || string(in.Input) == "null" {
		in.Input = json.RawMessage(`{}`)
	}
	var with map[string]any
	if err := json.Unmarshal(in.Input, &with); err != nil {
		return nil, title, fault.Bad("Das konnte ich so nicht annehmen. | | ", "The input is an object, by name. | | ").With(err)
	}
	made, err := a.Elsewhere(ctx, There{Tool: t.Name, Input: with, App: cmp.Or(x.Title, app), URL: x.URL}, desk.Proposal{})
	if err != nil {
		f := fault.Of(err)
		if f.Code != "input" && f.Code != "ours" {
			return nil, title, err
		}
		return map[string]any{"error": f.Say("en"), "takes": t.Schema}, title, err
	}
	if p, ok := made.(desk.Proposal); ok {
		return desk.Waits(p), title, nil
	}
	got, _ := made.(json.RawMessage)
	var w struct {
		Waits bool   `json:"waits"`
		Title string `json:"title"`
	}
	if json.Unmarshal(got, &w) == nil && w.Waits && x.holds {
		return map[string]any{"waits": true, "title": w.Title, "where": cmp.Or(x.URL, x.Title, app),
			"says": "Nothing has happened yet. It is prepared in that app and waits there for their yes, which only they can give. Say so in one sentence, with a link to that app if you have its address. Never say it is done."}, title, nil
	}
	return got, title, nil
}
