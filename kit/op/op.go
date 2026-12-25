// Package op holds everything an app can do, each thing once: its name, what
// it is for, what goes in and out, who may, and whether a person says yes
// first. The page, the app's own agent, people's assistants and other apps
// all go through Run, so an AI can do whatever a person can, by itself.
package op

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// Kind says what an operation does to the world.
type Kind string

const (
	Read  Kind = "read"
	Write Kind = "write" // inside the app; undo takes it back
	Reach Kind = "reach" // leaves the house: a mail, an invitation
	Final Kind = "final" // gone for good, or costs money
)

// Op is one thing the app can do.
type Op struct {
	// Name is a verb and its thing: findCompanies.
	Name string
	// About tells an AI what it does and when to use it.
	About string
	// Title names it for people, in the log and on cards: "Mail senden".
	Title words.T
	Kind  Kind
	// Admin: only for the company's admins.
	Admin bool
	// Closed says why no AI does this, such as a password only the person types.
	Closed string
	// Lasting says why it cannot be undone. Counter names the operation that takes it back instead.
	Lasting string
	Counter string

	In, Out *jsonschema.Schema

	check *jsonschema.Resolved
	out   reflect.Type
	run   func(ctx context.Context, in json.RawMessage) (any, error)
	card  func(ctx context.Context, in json.RawMessage) (title, ref string)
}

// Registry is all operations of an app.
type Registry struct {
	DB  *store.DB
	ops map[string]*Op
	// Ask keeps a call that waits for a person's yes, and answers what the caller learns.
	Ask func(ctx context.Context, o *Op, in json.RawMessage, title, ref, why string) (any, error)
	// Alone says whether the app's agent may do this by itself, without a yes.
	Alone func(ctx context.Context, o *Op) bool

	types map[reflect.Type]*jsonschema.Schema
}

func New(db *store.DB) *Registry {
	return &Registry{DB: db, ops: map[string]*Op{}, types: map[reflect.Type]*jsonschema.Schema{reflect.TypeFor[json.RawMessage](): {Type: "object", AdditionalProperties: &jsonschema.Schema{}}}}
}

// Enum names the values a string type may take. Before the operations that use it.
func Enum[T ~string](r *Registry, values ...T) {
	var vs []any
	for _, v := range values {
		vs = append(vs, string(v))
	}
	r.types[reflect.TypeFor[T]()] = &jsonschema.Schema{Type: "string", Enum: vs}
}

// Shape says how a type that writes itself looks to the outside, such as a day
// as text. Before the operations that use it.
func Shape[T any](r *Registry, s *jsonschema.Schema) { r.types[reflect.TypeFor[T]()] = s }

// Option adds to an operation what depends on its input's type.
type Option[I any] func(*Op)

// Card says what a waiting call is, on the card a person decides on: its title and the thing it is about.
func Card[I any](f func(ctx context.Context, in I) (title, ref string)) Option[I] {
	return func(o *Op) {
		o.card = func(ctx context.Context, raw json.RawMessage) (string, string) {
			var in I
			if json.Unmarshal(raw, &in) != nil {
				return "", ""
			}
			return f(ctx, in)
		}
	}
}

// Add registers an operation. It panics on a mistake in its definition, which the first start shows.
func Add[I, O any](r *Registry, o Op, f func(ctx context.Context, in I) (O, error), opts ...Option[I]) {
	if o.Name == "" || o.About == "" || o.Title.Empty() || o.Kind == "" {
		panic(fmt.Sprintf("operation %q needs a name, what it is about, a title and a kind", o.Name))
	}
	if r.ops[o.Name] != nil {
		panic("two operations are named " + o.Name)
	}
	schema := func(t reflect.Type) *jsonschema.Schema {
		s, err := jsonschema.ForType(t, &jsonschema.ForOptions{TypeSchemas: r.types})
		if err != nil {
			panic(fmt.Sprintf("%s: %v", o.Name, err))
		}
		return plain(s)
	}
	o.In, o.Out = schema(reflect.TypeFor[I]()), schema(reflect.TypeFor[O]())
	if o.In.Type != "object" || o.Out.Type != "object" {
		panic(o.Name + " takes and answers a struct: a list goes into a field, so there is room for more later")
	}
	o.out = reflect.TypeFor[O]()
	var err error
	if o.check, err = o.In.Resolve(nil); err != nil {
		panic(fmt.Sprintf("%s: %v", o.Name, err))
	}
	o.run = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var in I
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, badInput(o.Name, err)
		}
		return f(ctx, in)
	}
	for _, x := range opts {
		x(&o)
	}
	r.ops[o.Name] = &o
}

// plain drops the null Go's slices and maps could be: Tidy answers empty ones instead.
func plain(s *jsonschema.Schema) *jsonschema.Schema {
	if s == nil {
		return nil
	}
	if len(s.Types) == 2 && slices.Contains(s.Types, "null") && (slices.Contains(s.Types, "array") || slices.Contains(s.Types, "object")) {
		i := 1 - slices.Index(s.Types, "null")
		s.Type, s.Types = s.Types[i], nil
	}
	for _, p := range s.Properties {
		plain(p)
	}
	plain(s.Items)
	plain(s.AdditionalProperties)
	return s
}

func badInput(name string, err error) *fault.Fault {
	return fault.New(400, "input",
		"Das konnte ich so nicht annehmen. | Eine Angabe fehlt oder passt nicht. | Sieh die Angaben noch einmal durch.",
		"I could not take this as it is. | Something is missing or does not fit. | Look the entries over once more.").With(fmt.Errorf("%s: %w", name, err))
}

// All answers every operation, by name.
func (r *Registry) All() []*Op {
	var out []*Op
	for _, o := range r.ops {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (r *Registry) Get(name string) *Op { return r.ops[name] }

// Tools are the operations an AI gets for this person.
func (r *Registry) Tools(p who.Person) []*Op {
	var out []*Op
	for _, o := range r.All() {
		if o.Closed == "" && (!o.Admin || p.Admin) {
			out = append(out, o)
		}
	}
	return out
}

// Answers says whether an operation answers this type, before it runs.
func (o *Op) Answers(t reflect.Type) bool { return o.out == t }

// Waits says whether a call through this way needs a person's yes first.
func (o *Op) Waits(via who.Via) bool {
	return (o.Kind == Reach || o.Kind == Final) && (via == who.Chat || via == who.Assistant || via == who.Auto)
}

type yesKey struct{}

// Granted marks a call a person said yes to.
func Granted(ctx context.Context) context.Context { return context.WithValue(ctx, yesKey{}, true) }

// Run carries out an operation for whoever the context says.
func (r *Registry) Run(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	o := r.ops[name]
	if o == nil {
		return nil, fault.New(404, "no-such-operation", "Das kann diese App nicht. | | ", "This app cannot do that. | | ").With(fmt.Errorf("no operation %q; there are: %s", name, r.names()))
	}
	p := who.From(ctx)
	if o.Admin && !p.Admin {
		return nil, fault.New(403, "admins-only",
			"Das kann nur jemand aus der Verwaltung. | Dein Konto darf es hier nicht. | Bitte jemanden, der die Zelle verwaltet.",
			"Only an admin can do this. | Your account may not do it here. | Ask someone who runs the cell.")
	}
	if o.Closed != "" && p.Via != who.Page && p.Via != who.Rule {
		return nil, fault.New(403, "person-only",
			"Das macht nur ein Mensch selbst. | "+o.Closed+" | Öffne die App und mach es dort.",
			"Only a person does this. | "+o.Closed+" | Open the app and do it there.")
	}
	if len(raw) == 0 || string(raw) == "null" {
		raw = json.RawMessage(`{}`)
	}
	raw, why := takeWhy(o, raw)
	var v any
	err := json.Unmarshal(raw, &v)
	if err != nil {
		return nil, badInput(name, err)
	}
	// Models write null for what they leave out.
	if m, ok := v.(map[string]any); ok {
		had := len(m)
		maps.DeleteFunc(m, func(k string, x any) bool { return x == nil && !slices.Contains(o.In.Required, k) })
		if len(m) < had {
			if raw, err = json.Marshal(m); err != nil {
				return nil, badInput(name, err)
			}
		}
	}
	if err := o.check.Validate(v); err != nil {
		return nil, badInput(name, err)
	}
	if yes, _ := ctx.Value(yesKey{}).(bool); !yes && o.Waits(p.Via) && !(p.Via == who.Auto && r.Alone != nil && r.Alone(ctx, o)) {
		if r.Ask == nil {
			return nil, errors.New("nobody to ask")
		}
		title, ref := o.Title.In(p.Lang), ""
		if o.card != nil {
			if t, rf := o.card(ctx, raw); t != "" {
				title, ref = t, rf
			}
		}
		return r.Ask(ctx, o, raw, title, ref, why)
	}
	if o.Kind != Read && store.Current(ctx) == nil {
		ctx = store.Begin(ctx, &store.Act{Op: o.Name, Title: o.Title, Lasting: o.Lasting, Counter: o.Counter})
	}
	out, err := o.run(ctx, raw)
	if err != nil {
		if errors.Is(err, store.ErrNone) {
			return nil, fault.Missing("Das", "This").With(err)
		}
		return nil, err
	}
	return Tidy(out), nil
}

func (r *Registry) names() string {
	var n []string
	for _, o := range r.All() {
		n = append(n, o.Name)
	}
	return strings.Join(n, ", ")
}

// Call runs an operation with typed input and output, for the app's own code.
func Call[O any](ctx context.Context, r *Registry, name string, in any) (O, error) {
	var none O
	raw, err := json.Marshal(in)
	if err != nil {
		return none, err
	}
	out, err := r.Run(ctx, name, raw)
	if err != nil {
		return none, err
	}
	o, ok := out.(O)
	if !ok {
		return none, fmt.Errorf("%s answers a %T", name, out)
	}
	return o, nil
}

const whyField = "why"

// takeWhy splits off what an AI says about a call that waits for a yes.
func takeWhy(o *Op, raw json.RawMessage) (json.RawMessage, string) {
	if (o.Kind != Reach && o.Kind != Final) || o.In.Properties[whyField] != nil {
		return raw, ""
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || m[whyField] == nil {
		return raw, ""
	}
	var why string
	_ = json.Unmarshal(m[whyField], &why)
	delete(m, whyField)
	raw, _ = json.Marshal(m)
	return raw, why
}

// ToolSchema is an operation's input as an AI sees it: one that waits for a yes also takes the reason.
func (o *Op) ToolSchema() *jsonschema.Schema {
	if (o.Kind != Reach && o.Kind != Final) || o.In.Properties[whyField] != nil {
		return o.In
	}
	s := *o.In
	s.Properties = map[string]*jsonschema.Schema{whyField: {Type: "string", Description: "One sentence for the person who decides: why now, and what it rests on."}}
	for k, v := range o.In.Properties {
		s.Properties[k] = v
	}
	return &s
}

// ToolAbout is what an AI reads about an operation.
func (o *Op) ToolAbout() string {
	switch o.Kind {
	case Reach:
		return o.About + " This leaves the house: unless the person set it otherwise, it waits as a card until a person says yes. You prepare it completely; never claim it is done before the answer says so."
	case Final:
		return o.About + " This cannot be undone: it waits as a card until a person says yes."
	}
	return o.About
}

// Tidy gives every nil slice and map of an answer its empty form, so nobody has to expect null.
func Tidy(v any) any {
	if v == nil {
		return struct{}{}
	}
	rv := reflect.ValueOf(v)
	c := reflect.New(rv.Type()).Elem()
	c.Set(rv)
	tidy(c)
	return c.Interface()
}

func tidy(v reflect.Value) {
	switch v.Kind() {
	case reflect.Slice:
		if v.Type() == reflect.TypeFor[json.RawMessage]() {
			return
		}
		if v.IsNil() && v.CanSet() {
			v.Set(reflect.MakeSlice(v.Type(), 0, 0))
		}
		for i := range v.Len() {
			tidy(v.Index(i))
		}
	case reflect.Map:
		if v.IsNil() && v.CanSet() {
			v.Set(reflect.MakeMap(v.Type()))
		}
	case reflect.Pointer:
		if !v.IsNil() {
			tidy(v.Elem())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				tidy(v.Field(i))
			}
		}
	}
}

// OpenAPI describes all operations as an OpenAPI 3.1 document.
func (r *Registry) OpenAPI(title, version string) map[string]any {
	paths := map[string]any{}
	refused := map[string]any{"description": "It did not work: what happened, why and what helps.", "content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/Fault"}}}}
	for _, o := range r.All() {
		about := o.About
		if o.Closed != "" {
			about += " Not for an AI: " + o.Closed
		}
		answers := map[string]any{
			"200":     map[string]any{"description": "Done.", "content": map[string]any{"application/json": map[string]any{"schema": o.Out}}},
			"default": refused,
		}
		paths["/api/"+o.Name] = map[string]any{"post": map[string]any{
			"operationId": o.Name, "summary": o.Title.En, "description": about, "x-kind": o.Kind,
			"requestBody": map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": o.In}}},
			"responses":   answers,
		}}
	}
	str := map[string]any{"type": "string"}
	return map[string]any{
		"openapi": "3.1.0", "info": map[string]any{"title": title, "version": version},
		"paths": paths,
		"components": map[string]any{"schemas": map[string]any{"Fault": map[string]any{
			"type": "object", "required": []string{"error", "code"},
			"properties": map[string]any{"error": str, "code": str, "detail": str, "next": str, "operation": str, "raw": str},
		}}},
	}
}
