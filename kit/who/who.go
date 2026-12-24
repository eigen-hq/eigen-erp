// Package who says who asks: the person, and through what.
package who

import (
	"context"
	"slices"
)

// Via is the way a call came in. It decides what waits for a person's yes,
// never what the person may do.
type Via string

const (
	// Page: the person pressed it in the app.
	Page Via = "page"
	// Chat: the app's own agent, while it talks with the person.
	Chat Via = "chat"
	// Assistant: the person's own assistant, or another app they use, over MCP.
	Assistant Via = "assistant"
	// Auto: the app's own agent working by itself, with nobody there.
	Auto Via = "auto"
	// Rule: the app's own code, on a clock or an event. No model decides.
	Rule Via = "rule"
)

// Person is who an operation runs for. The zero Sub is the app itself.
type Person struct {
	Sub      string   `json:"sub"`
	Name     string   `json:"name"`
	Email    string   `json:"email"`
	Username string   `json:"username"`
	Groups   []string `json:"groups"`
	Admin    bool     `json:"admin"`
	Lang     string   `json:"lang"`
	Via      Via      `json:"-"`
}

func (p Person) In(group string) bool { return slices.Contains(p.Groups, group) }

// App is the app itself at work, in the company's language.
func App(via Via, lang string) Person { return Person{Via: via, Lang: lang, Admin: true} }

type key struct{}

func With(ctx context.Context, p Person) context.Context { return context.WithValue(ctx, key{}, p) }

func From(ctx context.Context) Person {
	p, _ := ctx.Value(key{}).(Person)
	return p
}

// As keeps the person and changes the way.
func As(ctx context.Context, via Via) context.Context {
	p := From(ctx)
	p.Via = via
	return With(ctx, p)
}
