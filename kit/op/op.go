// Package op holds everything an app can do, each thing once: its name, what
// it is for, what goes in and out, who may, and whether a person says yes
// first. The page, the app's own agent, people's assistants and other apps
// all go through Run, so an AI can do whatever a person can, by itself.
package op

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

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
	// Title names it for people as something done, in the log: "Mail gesendet".
	Title words.T
	// Does names it before it is done, "Mail senden", for whoever sees it in a list of what can be done or
	// is asked whether it shall be. Left out: Title.
	Does words.T
	Kind Kind
	// Admin: only for the company's admins.
	Admin bool
	// Closed says why no AI does this, such as a password only the person types.
	Closed string
	// Spoken: no AI calls it, but the person's yes in words is enough for a card of it, as for any other.
	Spoken bool
	// Lasting says why it cannot be undone, one sentence (store.WhyOut, store.WhyGone, store.WhyAnew). Counter names the operation that takes it back instead.
	Lasting string
	Counter string
	// Later: a person may do it without a network. The page keeps it with the moment they pressed and
	// sends it once there is one; At says when that was. It runs in one transaction, so it waits for
	// nothing outside, such as a model: only for Write.
	Later bool
	// Rare keeps it out of what the app's agent carries along with every word: it stands in a list there,
	// and the agent asks what it takes. For what is done a few times a year, and for what takes long to
	// describe. A model reads its tools again with every step, and they are most of what a question costs.
	Rare bool
	// Brief is what an AI reads of the answer, where that is less than a page needs. Make it with Short.
	Brief func(ctx context.Context, out any) any
	// Said names the fields only a person or something read can know: a name, a number to call, an amount.
	// Retold those with their story in other words. The app's agent keeps nothing in them that nobody said.
	Said, Retold []string
	// Decides: it says yes or no for a person to something else that waits, such as a card. Where a caller can
	// ask that person (Asking), it asks them with Asked and does not take the caller's word.
	Decides bool
	// Heavy: what follows may leave the house or be gone for good. A person's assistant asks them before it calls this.
	Heavy bool

	In, Out *jsonschema.Schema

	check *jsonschema.Resolved
	out   reflect.Type
	run   func(ctx context.Context, in json.RawMessage) (any, error)
	card  func(ctx context.Context, in json.RawMessage) (title, ref string)
	asks  func(ctx context.Context, in json.RawMessage) bool
	what  string
	reads reading
	may   func(ctx context.Context, in json.RawMessage) error
	try   func(ctx context.Context, in json.RawMessage) error
	again func(ctx context.Context, waits, now json.RawMessage) bool
	text  func(ctx context.Context, in json.RawMessage) string
	right func(ctx context.Context, in json.RawMessage) json.RawMessage
}

// Wait is what comes with a call that waits for a person's yes: what its card says, the thing it is about,
// why, and the card it takes the place of.
type Wait struct {
	Title, Ref, Why string
	Instead         int64
}

// Registry is all operations of an app.
type Registry struct {
	DB  *store.DB
	ops map[string]*Op
	// Ask keeps a call that waits for a person's yes, and answers what the caller learns.
	Ask func(ctx context.Context, o *Op, in json.RawMessage, w Wait) (any, error)
	// Answered hears that an operation of which several may wait (Again) was carried out: whatever waited
	// for the same, or was named (instead), is answered with it.
	Answered func(ctx context.Context, o *Op, in json.RawMessage, instead int64) error
	// Alone says whether the app's agent may do this by itself, without a yes.
	Alone func(ctx context.Context, o *Op) bool
	// Use says whether the person in ctx may use an operation at all, whatever it is about: nil, or why not.
	// Whoever may not does not hear of it either: Tools leaves it out.
	Use func(ctx context.Context, name string) error
	// People are the colleagues who are here and those who left, for whoever calls them by name.
	People func(ctx context.Context) (here, left []who.Person, err error)
	// URL is where the app is, for links in what an AI reads.
	URL string
	// ByName: every input that means a colleague is a Mate or a Whose. So AIs read their names where a page
	// gets their sub, and may write them back.
	ByName bool
	// Zone is the company's: a time without one is meant there.
	Zone *time.Location

	types map[reflect.Type]*jsonschema.Schema
	// used are the types that stand in an operation: from then on they are what they are.
	used  map[reflect.Type]string
	named map[string]named
}

func New(db *store.DB) *Registry {
	r := &Registry{DB: db, ops: map[string]*Op{}, types: said(), used: map[reflect.Type]string{}, named: map[string]named{}}
	r.types[reflect.TypeFor[json.RawMessage]()] = &jsonschema.Schema{Type: "object", AdditionalProperties: &jsonschema.Schema{}}
	return r
}

// shape keeps how a type looks. Too late it would be known in some operations and not in others, and
// those would take any word: that is a mistake of ours, which the first start shows.
func (r *Registry) shape(t reflect.Type, s *jsonschema.Schema) {
	if o := r.used[t]; o != "" {
		panic(fmt.Sprintf("%s stands in %s already: say what it looks like before", t, o))
	}
	r.types[t] = s
}

// use marks every type an operation takes or answers.
func (r *Registry) use(o string, t reflect.Type) {
	if r.used[t] != "" {
		return
	}
	r.used[t] = o
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
		r.use(o, t.Elem())
	case reflect.Struct:
		for i := range t.NumField() {
			r.use(o, t.Field(i).Type)
		}
	}
}

// Enum names the values a string type may take. Before the operations that use it.
func Enum[T ~string](r *Registry, values ...T) {
	var vs []any
	for _, v := range values {
		vs = append(vs, string(v))
	}
	r.shape(reflect.TypeFor[T](), &jsonschema.Schema{Type: "string", Enum: vs})
}

// Shape says how a type that writes itself looks to the outside, such as a day
// as text. Before the operations that use it.
func Shape[T any](r *Registry, s *jsonschema.Schema) { r.shape(reflect.TypeFor[T](), s) }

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

// Asks makes a write wait for a person's yes where its input says so: most of what it does stays inside,
// but a new address for the invoices of a customer does not. what tells an AI which part that is, as a
// sentence's beginning: "Changing where invoices go".
func Asks[I any](what string, f func(ctx context.Context, in I) bool) Option[I] {
	return func(o *Op) {
		o.what = what
		o.asks = func(ctx context.Context, raw json.RawMessage) bool {
			var in I
			return json.Unmarshal(raw, &in) != nil || f(ctx, in)
		}
	}
}

// May says whether the person in ctx may do this at all: nil, or why not. It is asked before the
// operation runs, and before a card for it is laid or shown, so nobody reads on a card what is not for them.
func May[I any](f func(ctx context.Context, in I) error) Option[I] {
	return func(o *Op) {
		o.may = func(ctx context.Context, raw json.RawMessage) error {
			var in I
			if err := json.Unmarshal(raw, &in); err != nil {
				return badInput(o.Name, err)
			}
			return f(ctx, in)
		}
	}
}

// Try is asked before a person is asked for a yes: nil, or what stands in the way, such as a mail nobody can
// send yet or a month that is closed already. The AI hears it at once and clears it up, and nobody says yes
// to something that then does not work. It changes nothing: a step that only writes to the database can run
// in a transaction that is taken back.
func Try[I any](f func(ctx context.Context, in I) error) Option[I] {
	return func(o *Op) {
		o.try = func(ctx context.Context, raw json.RawMessage) error {
			var in I
			if err := json.Unmarshal(raw, &in); err != nil {
				return badInput(o.Name, err)
			}
			return f(ctx, in)
		}
	}
}

// Again says whether a newer call asks the same as one that waits for a yes about the same thing: then it
// takes its place, for there is one card per question. Without it every newer call does. An AI can also say
// itself which card it means (instead), and hears which one is gone.
func Again[I any](f func(ctx context.Context, waits, now I) bool) Option[I] {
	return func(o *Op) {
		o.again = func(ctx context.Context, waits, now json.RawMessage) bool {
			var a, b I
			return json.Unmarshal(waits, &a) == nil && json.Unmarshal(now, &b) == nil && f(ctx, a, b)
		}
	}
}

// Several says whether calls of it about the same thing can wait side by side.
func (o *Op) Several() bool { return o != nil && o.again != nil }

// Of is the thing a call is about, such as company/12, "" where its card says none.
func (o *Op) Of(ctx context.Context, in json.RawMessage) string {
	if o == nil || o.card == nil {
		return ""
	}
	_, ref := o.card(ctx, in)
	return ref
}

// Same says whether now takes the place of a call that waits.
func (o *Op) Same(ctx context.Context, waits, now json.RawMessage) bool {
	return !o.Several() || o.again(ctx, waits, now)
}

// Reads is what a person has to have read before their yes counts, such as the mail that goes out. The card
// in the app shows it by itself. Where the person is asked somewhere else, in their assistant or by the
// platform, it stands below the title; what is too long for a question waits as a card in the app.
func Reads[I any](f func(ctx context.Context, in I) string) Option[I] {
	return func(o *Op) {
		o.text = func(ctx context.Context, raw json.RawMessage) string {
			var in I
			if json.Unmarshal(raw, &in) != nil {
				return ""
			}
			return strings.TrimSpace(f(ctx, in))
		}
	}
}

// Text is what has to be read before a yes to this call, "" where the title says it all.
func (o *Op) Text(ctx context.Context, in json.RawMessage) string {
	if o == nil || o.text == nil {
		return ""
	}
	return o.text(ctx, in)
}

// Right puts right what models write differently from what they are asked, before anybody sees it: a name
// below a mail that gets a signature anyway. It is for a rule that is sure, and never touches what a person
// typed. Doing it twice changes nothing more.
func Right[I any](f func(ctx context.Context, in I) I) Option[I] {
	return func(o *Op) {
		o.right = func(ctx context.Context, raw json.RawMessage) json.RawMessage {
			var in I
			if json.Unmarshal(raw, &in) != nil {
				return raw // the check says what is wrong with it
			}
			if out, err := json.Marshal(f(ctx, in)); err == nil {
				return out
			}
			return raw
		}
	}
}

// Righted is an input as it should have been written, for what an AI prepares without calling the operation.
func (o *Op) Righted(ctx context.Context, in json.RawMessage) json.RawMessage {
	if o == nil || o.right == nil {
		return in
	}
	return o.right(ctx, in)
}

// Add registers an operation. It panics on a mistake in its definition, which the first start shows.
func Add[I, O any](r *Registry, o Op, f func(ctx context.Context, in I) (O, error), opts ...Option[I]) {
	if o.Name == "" || o.About == "" || o.Title.Empty() || o.Kind == "" {
		panic(fmt.Sprintf("operation %q needs a name, what it is about, a title and a kind", o.Name))
	}
	if r.ops[o.Name] != nil {
		panic("two operations are named " + o.Name)
	}
	if o.Later && o.Kind != Write {
		panic(o.Name + " cannot wait for a network: only what changes something inside the app can")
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
	for _, f := range slices.Concat(o.Said, o.Retold) {
		if o.In.Properties[f] == nil {
			panic(o.Name + " takes no field " + f)
		}
	}
	o.out = reflect.TypeFor[O]()
	r.use(o.Name, reflect.TypeFor[I]())
	r.use(o.Name, o.out)
	o.reads = r.reads(reflect.TypeFor[I](), o.In)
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

// takes names the fields, so that a model that guessed one finds the right one without asking again.
func (o *Op) takes() string {
	if len(o.In.Properties) == 0 {
		return "nothing"
	}
	var out []string
	for _, k := range slices.Sorted(maps.Keys(o.In.Properties)) {
		if slices.Contains(o.In.Required, k) {
			k += " (required)"
		}
		out = append(out, k)
	}
	return strings.Join(out, ", ")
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

// Tools are the operations an AI gets for the person in ctx.
func (r *Registry) Tools(ctx context.Context) []*Op {
	var out []*Op
	for _, o := range r.All() {
		if o.Closed == "" && r.open(ctx, o) == nil {
			out = append(out, o)
		}
	}
	return out
}

// Tool is one of Tools by its name, nil when it is none of theirs.
func (r *Registry) Tool(ctx context.Context, name string) *Op {
	if o := r.ops[name]; o != nil && o.Closed == "" && r.open(ctx, o) == nil {
		return o
	}
	return nil
}

// Answers says whether an operation answers this type, before it runs.
func (o *Op) Answers(t reflect.Type) bool { return o.out == t }

// Waits says whether a call needs a person's yes first. A visitor's word is no yes of the company.
func (o *Op) Waits(ctx context.Context, in json.RawMessage) bool {
	return !who.From(ctx).Via.Hand() && (o.Kind == Reach || o.Kind == Final || o.asks != nil && o.asks(ctx, in))
}

type yesKey struct{}

// Granted marks a call a person said yes to. What it does on its way has its own cards.
func Granted(ctx context.Context) context.Context {
	return context.WithValue(told(ctx), yesKey{}, true)
}

// Question is a call that waits for a yes its caller can get at once, from the person it works for. Nothing
// has happened, and no card lies anywhere.
type Question struct {
	Title string
	// Text is what they have to read before they say yes (Reads).
	Text string
}

func (q Question) Error() string { return "waits for a yes: " + q.Title }

// Message is all the person sees.
func (q Question) Message() string {
	if q.Text == "" {
		return q.Title
	}
	return q.Title + "\n\n" + q.Text
}

// State stands for the question in the answer to it: their yes is to these words and to no others.
func (q Question) State() string {
	if q.Text == "" {
		return q.Title
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(q.Message())))
}

// longest is what fits into a question, in characters. The platform shows no more, and nobody reads more
// in a small window.
const longest = 2000

// Fits says whether a question can be asked outside the app.
func (q Question) Fits() bool { return utf8.RuneCountInString(q.Message()) <= longest }

type asker struct {
	yes  string
	only bool
}

type askerKey struct{}

// Asking marks a call whose caller can put a question to the person there and then, as an assistant's program
// can: what waits for a yes comes back as a Question. yes is the State of the question they said yes to, ""
// before. only wants to hear the question, and nothing done.
func Asking(ctx context.Context, yes string, only bool) context.Context {
	return context.WithValue(ctx, askerKey{}, &asker{yes, only})
}

func asking(ctx context.Context) *asker { a, _ := ctx.Value(askerKey{}).(*asker); return a }

func told(ctx context.Context) context.Context {
	if asking(ctx) == nil {
		return ctx
	}
	return context.WithValue(ctx, askerKey{}, (*asker)(nil))
}

// CanAsk says whether the caller can put a question to the person.
func CanAsk(ctx context.Context) bool { return asking(ctx) != nil }

// OnlyAsks says that the caller wants the question and nothing done. An operation that Decides looks at it
// where it has nothing to ask.
func OnlyAsks(ctx context.Context) bool { a := asking(ctx); return a != nil && a.only }

// Asked is the question again as long as the person has not said yes to it, where the caller can ask them.
// When its words are others by now, it is asked anew.
func Asked(ctx context.Context, q Question) error {
	if a := asking(ctx); a != nil && (a.only || a.yes != q.State()) {
		return q
	}
	return nil
}

type atKey struct{}

// Pressed gives a call the moment its person did it, where it comes later than that.
func Pressed(ctx context.Context, at time.Time) context.Context {
	return context.WithValue(ctx, atKey{}, at)
}

// At is when the person did it. For an operation that may come Later this is the moment they pressed,
// also when there was no network for hours; for everything else it is now.
func At(ctx context.Context) time.Time {
	if at, ok := ctx.Value(atKey{}).(time.Time); ok {
		return at
	}
	return time.Now()
}

// Yes says that this runs because a person said yes to a card. Its answer is kept with the card and may
// go to their assistant: what only their eyes should see, such as a first password, is not in it.
func Yes(ctx context.Context) bool { yes, _ := ctx.Value(yesKey{}).(bool); return yes }

// May says whether the person in ctx may do this: nil, or why not.
func (r *Registry) May(ctx context.Context, name string, raw json.RawMessage) error {
	o := r.ops[name]
	if o == nil {
		return fault.New(404, "no-such-operation", "Das kann diese App nicht. | | ", "This app cannot do that. | | ").With(fmt.Errorf("no operation %q; there are: %s", name, r.names()))
	}
	if err := r.open(ctx, o); err != nil || o.may == nil || itself(ctx) {
		return err
	}
	return o.may(ctx, raw)
}

// itself says that nobody asks: the app does it by itself.
func itself(ctx context.Context) bool {
	p := who.From(ctx)
	return p.Sub == "" && p.Via != who.Visitor
}

// open says whether an operation is there for the person in ctx, whatever it is about.
func (r *Registry) open(ctx context.Context, o *Op) error {
	if err := o.For(who.From(ctx)); err != nil || r.Use == nil || itself(ctx) {
		return err
	}
	return r.Use(ctx, o.Name)
}

// For says whether an operation is for this person, and for the way they come, whatever it is about: nil, or why not.
func (o *Op) For(p who.Person) error {
	if o.Admin && !p.Admin {
		return fault.New(403, "admins-only",
			"Das kann nur jemand aus der Verwaltung. | Dein Konto darf es hier nicht. | Bitte jemanden, der die Zelle verwaltet.",
			"Only an admin can do this. | Your account may not do it here. | Ask someone who runs the cell.")
	}
	if o.Closed != "" && p.Via != who.Page && p.Via != who.Rule {
		return fault.New(403, "person-only",
			"Das macht nur ein Mensch selbst. | "+o.Closed+" | Öffne die App und mach es dort.",
			"Only a person does this. | "+o.Closed+" | Open the app and do it there.")
	}
	return nil
}

// Run carries out an operation for whoever the context says.
func (r *Registry) Run(ctx context.Context, name string, raw json.RawMessage) (out any, err error) {
	err = fault.Safely(func() error {
		var err error
		out, err = r.do(ctx, name, raw)
		return err
	})
	return out, err
}

func (r *Registry) do(ctx context.Context, name string, raw json.RawMessage) (_ any, err error) {
	o, p := r.ops[name], who.From(ctx)
	if o == nil {
		return nil, r.May(ctx, name, raw)
	}
	if err := r.open(ctx, o); err != nil { // before its input says what is wrong with it
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		raw = json.RawMessage(`{}`)
	}
	raw, why, instead := takeWhy(o, raw)
	var v any
	err = json.Unmarshal(raw, &v)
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
	if v, raw, err = o.read(ctx, v, raw); err != nil {
		return nil, err
	}
	if err := o.check.Validate(v); err != nil {
		return nil, badInput(name, fmt.Errorf("%w; it takes %s", err, o.takes()))
	}
	if o.may != nil && !itself(ctx) {
		if err := o.may(ctx, raw); err != nil {
			return nil, err
		}
	}
	if !p.Via.Hand() || itself(ctx) {
		raw = o.Righted(ctx, raw)
	}
	if !Yes(ctx) && o.Waits(ctx, raw) && !(p.Via == who.Auto && r.Alone != nil && r.Alone(ctx, o)) {
		if o.try != nil {
			if err := o.try(ctx, raw); err != nil {
				return nil, err
			}
		}
		title, ref := o.Doing().In(p.Lang), ""
		if o.card != nil {
			if t, rf := o.card(ctx, raw); t != "" {
				title, ref = t, rf
			}
		}
		q := Question{Title: words.Read(title, p.Lang), Text: o.Text(ctx, raw)}
		if !CanAsk(ctx) || !q.Fits() {
			if OnlyAsks(ctx) { // it would lay a card, and says so when it is called
				return struct{}{}, nil
			}
			if r.Ask == nil {
				return nil, errors.New("nobody to ask")
			}
			return r.Ask(told(ctx), o, raw, Wait{Title: title, Ref: ref, Why: why, Instead: instead})
		}
		if err := Asked(ctx, q); err != nil {
			return nil, err
		}
		ctx = Granted(who.As(ctx, who.Page)) // as if they had pressed the button themself
	}
	if !o.Decides && CanAsk(ctx) {
		if OnlyAsks(ctx) { // it would not ask
			return struct{}{}, nil
		}
		ctx = told(ctx)
	}
	if o.Kind != Read && store.Current(ctx) == nil {
		ctx = o.begin(ctx)
		defer func() {
			if e := r.DB.Noted(context.WithoutCancel(ctx)); err == nil {
				err = e
			}
		}()
	}
	out, err := o.run(ctx, raw)
	if err != nil {
		if errors.Is(err, store.ErrNone) {
			return nil, fault.Missing("Das", "This").With(err)
		}
		return nil, err
	}
	if o.Several() && r.Answered != nil {
		if err := r.Answered(ctx, o, raw, instead); err != nil {
			return nil, err
		}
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

const (
	whyField     = "why"
	insteadField = "instead"
)

// MayWait says whether there are calls of it that wait for a yes.
func (o *Op) MayWait() bool { return o.Kind == Reach || o.Kind == Final || o.asks != nil }

// MayAsk says whether a call of it may wait for a yes, or is one.
func (o *Op) MayAsk() bool { return o.MayWait() || o.Decides }

// Doing is what it does, in words for people, before it is done.
func (o *Op) Doing() words.T {
	if o.Does.Empty() {
		return o.Title
	}
	return o.Does
}

// takeWhy splits off what an AI says about a call that waits for a yes.
func takeWhy(o *Op, raw json.RawMessage) (rest json.RawMessage, why string, instead int64) {
	var m map[string]json.RawMessage
	if !o.MayWait() || json.Unmarshal(raw, &m) != nil {
		return raw, "", 0
	}
	had := len(m)
	if v := m[whyField]; v != nil && o.In.Properties[whyField] == nil {
		_ = json.Unmarshal(v, &why)
		delete(m, whyField)
	}
	if v := m[insteadField]; v != nil && o.Several() {
		_ = json.Unmarshal(v, &instead)
		delete(m, insteadField)
	}
	if len(m) < had {
		raw, _ = json.Marshal(m)
	}
	return raw, why, instead
}

// ToolSchema is an operation's input as an AI sees it: one that waits for a yes also takes the reason.
func (o *Op) ToolSchema() *jsonschema.Schema {
	if !o.MayWait() || o.In.Properties[whyField] != nil && !o.Several() {
		return o.In
	}
	s := *o.In
	s.Properties = map[string]*jsonschema.Schema{whyField: {Type: "string", Description: "One sentence for who decides: why now, and what it rests on."}}
	if o.Several() {
		s.Properties[insteadField] = &jsonschema.Schema{Type: "integer", Description: "The number of the waiting card this one takes the place of, such as the same in other words."}
	}
	for k, v := range o.In.Properties {
		s.Properties[k] = v
	}
	return &s
}

// ToolAbout is what an AI reads about an operation. What waiting for a yes means it is told once, for all of them.
func (o *Op) ToolAbout() string {
	switch {
	case o.Kind == Reach:
		return o.About + " Leaves the house: waits for their yes."
	case o.Kind == Final:
		return o.About + " Cannot be undone: waits for their yes."
	case o.asks != nil:
		return o.About + " " + o.what + " waits for their yes."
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
		post := map[string]any{
			"operationId": o.Name, "summary": o.Doing().En, "description": about, "x-kind": o.Kind,
			"requestBody": map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": o.In}}},
			"responses":   answers,
		}
		if o.Later {
			answers["204"] = map[string]any{"description": "This key was here before, so nothing was done again."}
			post["parameters"] = []any{
				map[string]any{"in": "header", "name": "Idempotency-Key", "schema": map[string]any{"type": "string", "minLength": 16, "maxLength": 64}, "description": "Your own name for this call: sent again within 14 days, it counts once."},
				map[string]any{"in": "header", "name": "X-At", "schema": map[string]any{"type": "string", "format": "date-time"}, "description": "When the person did it, if that was earlier; at most 14 days ago."},
			}
		}
		paths["/api/"+o.Name] = map[string]any{"post": post}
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
