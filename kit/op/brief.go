package op

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"time"

	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/table"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// What an AI reads of an answer. It reads all of it again with every step it takes, so an answer for an AI
// leaves out what only a page draws: the series behind a chart, the whole record beside every line.

// Short makes an operation's Brief: what an AI gets of an answer of this type.
func Short[O any](f func(ctx context.Context, out O) any) func(ctx context.Context, out any) any {
	return func(ctx context.Context, out any) any {
		if o, ok := out.(O); ok {
			return f(ctx, o)
		}
		return out // such as a card that waits
	}
}

// Tell runs an operation for an AI and gives its answer as the AI reads it: in short, in the language of the
// person it works for, with times as the company's clocks show them, and with the number that takes it back.
func (r *Registry) Tell(ctx context.Context, name string, raw json.RawMessage) (out any, text []byte, err error) {
	var act *store.Act // what it writes down, once it really does something: a card that waits is none
	var heard []string
	if out, err = r.Run(context.WithValue(context.WithValue(ctx, actKey{}, &act), heardKey{}, &heard), name, raw); err != nil {
		return out, nil, err
	}
	text, err = r.Read(ctx, name, r.leaf(name, raw, out))
	add := func(name string, v any) {
		if raw, e := json.Marshal(v); err == nil && e == nil && bytes.HasPrefix(text, []byte("{")) {
			sep := ","
			if string(text) == "{}" {
				sep = ""
			}
			text = append(text[:len(text)-1:len(text)-1], fmt.Sprintf(`%s%q:%s}`, sep, name, raw)...)
		}
	}
	if len(heard) > 0 {
		add("amountsRead", heard)
	}
	if act.Undoable() {
		add("undo", act.ID())
	}
	return out, text, err
}

// glance is how many rows of a table an AI gets. A long one is for people, and they want the file.
const glance = 20

func (r *Registry) leaf(name string, raw json.RawMessage, out any) any {
	s, ok := out.(table.Sheet)
	if !ok || r.URL == "" {
		return out
	}
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	t := struct {
		table.Sheet
		Count int    `json:"count"`
		File  string `json:"file"`
		Says  string `json:"says"`
	}{s, len(s.Rows), r.URL + "/to/table/" + name + "?in=" + url.QueryEscape(string(raw)), "file is the whole table as an Excel file: give the person that link."}
	if slices.ContainsFunc(s.Rows, func(r []any) bool {
		return slices.ContainsFunc(r, func(v any) bool { _, ok := v.(table.Amount); return ok })
	}) {
		t.Says = "Amounts here are in euros, not in cents. " + t.Says
	}
	if len(s.Rows) > glance {
		t.Rows, t.Says = s.Rows[:glance], fmt.Sprintf("Only the first %d of %d rows. ", glance, len(s.Rows))+t.Says
	}
	return t
}

type actKey struct{}

// begin starts the act an operation is, and whoever Tells hears which.
func (o *Op) begin(ctx context.Context) context.Context {
	a := &store.Act{Op: o.Name, Title: o.Title, Lasting: o.Lasting, Counter: o.Counter}
	if to, ok := ctx.Value(actKey{}).(**store.Act); ok && *to == nil {
		*to = a
	}
	return store.Begin(ctx, a)
}

// Read is an answer as an AI reads it.
func (r *Registry) Read(ctx context.Context, name string, out any) ([]byte, error) {
	if o := r.ops[name]; o != nil && o.Brief != nil {
		out = Tidy(o.Brief(ctx, out))
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	t := trim{in: words.ReadJSON(raw, who.From(ctx).Lang), zone: r.zone()}
	if r.ByName && r.People != nil {
		if t.names, err = r.called(ctx); err != nil {
			return nil, err
		}
	}
	t.value(0)
	return t.out, nil
}

// trim leaves out of a JSON text what says nothing, and turns times into the company's. What stands on top
// stays when it is empty: "steps": [] is the answer that there are none.
type trim struct {
	in, out []byte
	at      int
	zone    *time.Location
	names   map[string]string // a colleague's sub in quotation marks, and their name so
	key     string            // what the value at hand is called
}

// called are the colleagues' names by their sub, but for two who are called the same.
func (r *Registry) called(ctx context.Context) (map[string]string, error) {
	here, left, err := r.People(ctx)
	if err != nil {
		return nil, err
	}
	names, n := map[string]string{}, map[string]int{}
	for _, p := range append(here, left...) {
		n[p.Name]++
	}
	for _, p := range append(here, left...) {
		sub, _ := json.Marshal(p.Sub)
		if name, _ := json.Marshal(p.Name); p.Sub != "" && p.Name != "" && n[p.Name] == 1 {
			names[string(sub)] = string(name)
		}
	}
	return names, nil
}

var utc = regexp.MustCompile(`^"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z"$`)

// value copies one value and tells whether there is nothing in it. The text comes from json.Marshal, so it is
// without spaces and without mistakes.
func (t *trim) value(depth int) (empty bool) {
	switch c := t.in[t.at]; c {
	case '{', '[':
		empty = true
		t.put()
		for t.in[t.at] != '}' && t.in[t.at] != ']' {
			from := len(t.out)
			if t.in[t.at] == ',' {
				t.at++
			}
			if !empty {
				t.out = append(t.out, ',')
			}
			if c == '[' {
				t.value(depth + 1) // an item keeps its place
				empty = false
				continue
			}
			t.key = string(t.string())
			t.put() // the colon
			if t.value(depth+1) && depth > 0 {
				t.out = t.out[:from]
				continue
			}
			empty = false
		}
		t.put()
		return empty
	case '"':
		s := t.string()
		if name := t.names[string(s)]; name != "" && t.key != `"sub"` {
			t.out = append(t.out[:len(t.out)-len(s)], name...)
		}
		if len(s) > 20 && len(s) < 40 && utc.Match(s) {
			if at, err := time.Parse(time.RFC3339, string(s[1:len(s)-1])); err == nil {
				t.out = append(t.out[:len(t.out)-len(s)], `"`+at.In(t.zone).Format(time.RFC3339)+`"`...)
			}
		}
		return len(s) == 2
	}
	from := t.at
	for t.at < len(t.in) && t.in[t.at] != ',' && t.in[t.at] != '}' && t.in[t.at] != ']' {
		t.at++
	}
	t.out = append(t.out, t.in[from:t.at]...)
	return string(t.in[from:t.at]) == "null"
}

func (t *trim) put() { t.out, t.at = append(t.out, t.in[t.at]), t.at+1 }

func (t *trim) string() []byte {
	from := t.at
	for t.at++; t.in[t.at] != '"'; t.at++ {
		if t.in[t.at] == '\\' {
			t.at++
		}
	}
	t.at++
	t.out = append(t.out, t.in[from:t.at]...)
	return t.in[from:t.at]
}
