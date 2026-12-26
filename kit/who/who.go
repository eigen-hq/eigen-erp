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
	// Visitor: someone without an account, on a page for the public (app.Visit). Never a person of the company.
	Visitor Via = "visitor"
)

// Hand says whether a person did it with their own hands, or the app's own code did: no model, and nobody
// from outside.
func (v Via) Hand() bool { return v != Chat && v != Assistant && v != Auto && v != Visitor }

// Person is who an operation runs for. The zero Sub is the app itself, or a visitor.
type Person struct {
	Sub      string   `json:"sub"`
	Name     string   `json:"name"`
	Email    string   `json:"email"`
	Username string   `json:"username"`
	Groups   []string `json:"groups"`
	Admin    bool     `json:"admin"`
	Lang     string   `json:"lang"`
	// Home is the language the platform knows for them: the page starts in it until they choose one here.
	Home string `json:"home,omitempty"`
	Via  Via    `json:"-"`
	// Session is the sign-in on the page they came with (auth.Person). Outside, the app acts with this one: how
	// long ago somebody signed in counts for the browser they sit at, not for another they left open.
	Session string `json:"-"`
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
