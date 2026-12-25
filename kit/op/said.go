package op

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/table"
	"github.com/eigen-hq/eigen-kit/who"
)

// What people and models write their own way: a day, a time, a colleague, the thing a call is about. An
// operation takes these types and gets one form of each. It is read before anything else looks at the
// input, so a card that waits holds the day and the person that were meant, whoever says yes to it later.
type (
	// Day is a day, 2026-12-29. Empty: none.
	Day string
	// Time is a moment in UTC (store.Time). Written without a zone it is the company's.
	Time string
	// When is a Time, or a Day where nobody said the hour.
	When string
	// Mate is a colleague who is here, by their sub. Empty: nobody.
	Mate string
	// Whose is whose things one means: a colleague, also one who left, or Nobody. Empty: everybody's.
	Whose string
	// Cents is an amount of money in whole cents. It may be written as people do too, with its currency: 800 €.
	Cents int64
)

// Begins is when it is, or when the day begins where the company is, as the database keeps it; "" for none.
func (w When) Begins(zone *time.Location) string { return w.in(zone, 0) }

// Ends is the first moment after it: the next day's, or the time itself.
func (w When) Ends(zone *time.Location) string { return w.in(zone, 1) }

func (w When) in(zone *time.Location, days int) string {
	if t, err := time.ParseInLocation(time.DateOnly, string(w), zone); err == nil {
		return store.Time(t.AddDate(0, 0, days))
	}
	return string(w)
}

// Nobody are the things no colleague looks after.
const Nobody Whose = "nobody"

func said() map[reflect.Type]*jsonschema.Schema {
	text := func(about string) *jsonschema.Schema {
		return &jsonschema.Schema{Type: "string", Description: about}
	}
	return map[reflect.Type]*jsonschema.Schema{
		reflect.TypeFor[Day]():   text("a day, 2026-12-29"),
		reflect.TypeFor[Time]():  text("a time, 2026-12-29 10:00, local"),
		reflect.TypeFor[When]():  text("a day, 2026-12-29, or a time, 2026-12-29 10:00, local"),
		reflect.TypeFor[Mate]():  text("a colleague: name, me or nobody"),
		reflect.TypeFor[Whose](): text("whose: a colleague's name, me, or nobody for those without anyone"),
		reflect.TypeFor[Cents](): {Types: []string{"integer", "string"}, Description: "whole cents, 80000, or with the currency, 800 €"},
	}
}

// reading brings one part of an input into its one form.
type reading func(ctx context.Context, v any) (any, error)

// named is how the number of something is found where a name of it stands.
type named struct {
	about string
	find  func(ctx context.Context, said string) (int64, error)
}

// Named lets operations take a name where they want the number of something: in every field called so, in
// lists of them (companyIds for companyId) and in fields with the tag named:"companyId". Before the
// operations that use it. about says what works beside the number: "name or domain".
func (r *Registry) Named(field, about string, find func(ctx context.Context, said string) (int64, error)) {
	r.named[field] = named{about, find}
}

// Inner is a type that keeps what it was given in a form of its own, such as a change that tells "not named"
// from "empty", and says whose fields these are: they are read as if they stood there themselves. What it
// looks like is told with Shape.
type Inner interface{ Inner() reflect.Type }

// reads says how a type is read, nil where everything stays as it came, and tells the schema what works.
func (r *Registry) reads(t reflect.Type, s *jsonschema.Schema) reading {
	text := func(f func(ctx context.Context, said string) (string, error)) reading {
		return func(ctx context.Context, v any) (any, error) {
			if said, ok := v.(string); ok {
				if said = strings.TrimSpace(said); said == "" {
					return "", nil
				}
				return f(ctx, said)
			}
			return v, nil
		}
	}
	switch t {
	case reflect.TypeFor[Day]():
		return text(func(ctx context.Context, said string) (string, error) { return r.day(said) })
	case reflect.TypeFor[Time]():
		return text(func(ctx context.Context, said string) (string, error) { return r.time(said) })
	case reflect.TypeFor[When]():
		return text(func(ctx context.Context, said string) (string, error) {
			if t, err := r.time(said); err == nil {
				return t, nil
			}
			return r.day(said)
		})
	case reflect.TypeFor[Mate]():
		return text(func(ctx context.Context, said string) (string, error) { return r.mate(ctx, said, false) })
	case reflect.TypeFor[Whose]():
		return text(func(ctx context.Context, said string) (string, error) { return r.mate(ctx, said, true) })
	case reflect.TypeFor[Cents]():
		return func(ctx context.Context, v any) (any, error) {
			said, ok := v.(string)
			if n, is := v.(float64); is && n != 0 {
				hear(ctx, int64(n), false)
			}
			if !ok {
				return v, nil
			}
			n, err := money(said)
			if err == nil {
				hear(ctx, n, true)
			}
			return float64(n), err
		}
	}
	if x, ok := reflect.Zero(t).Interface().(Inner); ok && t.Kind() != reflect.Pointer {
		return r.reads(x.Inner(), s)
	}
	switch t.Kind() {
	case reflect.Pointer:
		return r.reads(t.Elem(), s)
	case reflect.Slice:
		return each(r.reads(t.Elem(), s.Items))
	case reflect.Struct:
		return r.fields(t, s)
	}
	return nil
}

func each(f reading) reading {
	if f == nil {
		return nil
	}
	return func(ctx context.Context, v any) (any, error) {
		vs, _ := v.([]any)
		for i := range vs {
			x, err := f(ctx, vs[i])
			if err != nil {
				return nil, err
			}
			vs[i] = x
		}
		return v, nil
	}
}

// fields reads a struct. A field with the tag also:"q" is taken under that name too, for whoever learned it
// from another app; the schema names only one.
func (r *Registry) fields(t reflect.Type, s *jsonschema.Schema) reading {
	parts, also := map[string]reading{}, map[string]string{}
	for _, f := range reflect.VisibleFields(t) {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name = cmp.Or(name, f.Name); s.Properties[name] == nil || f.Anonymous {
			continue
		}
		if other := f.Tag.Get("also"); other != "" {
			also[other] = name
		}
		p := r.reads(f.Type, s.Properties[name])
		if n, ok := r.named[cmp.Or(f.Tag.Get("named"), name)]; ok {
			p = n.reads(s.Properties[name])
		} else if n, ok := r.named[strings.TrimSuffix(name, "s")]; ok && s.Properties[name].Items != nil {
			p = each(n.reads(s.Properties[name].Items))
		}
		if p != nil {
			parts[name] = p
		}
	}
	if len(parts)+len(also) == 0 {
		return nil
	}
	return func(ctx context.Context, v any) (any, error) {
		m, _ := v.(map[string]any)
		for other, name := range also {
			if x, ok := m[other]; ok && m[name] == nil {
				delete(m, other)
				m[name] = x
			}
		}
		for name, p := range parts {
			if m[name] == nil {
				continue
			}
			x, err := p(ctx, m[name])
			if err != nil {
				return nil, err
			}
			m[name] = x
		}
		return v, nil
	}
}

// reads takes a number as it is, also one that came as text, and looks for everything else.
func (n named) reads(s *jsonschema.Schema) reading {
	if s.Types == nil {
		s.Types, s.Type = []string{s.Type}, ""
	}
	s.Types = append(s.Types, "string")
	if s.Description == "" {
		s.Description = "its number, " + n.about
	} else {
		s.Description += " (or " + n.about + ")"
	}
	return func(ctx context.Context, v any) (any, error) {
		said, ok := v.(string)
		if !ok {
			return v, nil
		}
		if no, err := strconv.ParseInt(strings.TrimSpace(said), 10, 64); err == nil {
			return float64(no), nil
		}
		no, err := n.find(ctx, strings.TrimSpace(said))
		return float64(no), err
	}
}

var (
	// hour is the time behind a day: 10:00, 10:00:30, 10 Uhr, 3 pm.
	hour    = regexp.MustCompile(`(?i)(?:T|,?\s+(?:um\s+|at\s+)?)(\d{1,2})(?::(\d{2})(?::\d{2}(?:\.\d+)?)?)?\s*(uhr|am|pm)?$`)
	slashes = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})/\d`)
	digits  = regexp.MustCompile(`^\d{1,6}$`)
)

func (r *Registry) zone() *time.Location { return cmp.Or(r.Zone, time.UTC) }

// dayOf reads a day that can mean only one: 3/4/2026 is another one here than there.
func (r *Registry) dayOf(said string) (string, bool) {
	if t, err := time.Parse(time.RFC3339, said); err == nil {
		return t.In(r.zone()).Format(time.DateOnly), true
	}
	if g := slashes.FindStringSubmatch(said); g != nil && len(g[1]) > 0 {
		a, _ := strconv.Atoi(g[1])
		b, _ := strconv.Atoi(g[2])
		if a <= 12 && b <= 12 && a != b {
			return "", false
		}
	}
	if digits.MatchString(said) { // a spreadsheet's day is no one's word
		return "", false
	}
	return table.Writing{}.Day(said)
}

func (r *Registry) day(said string) (string, error) {
	if d, ok := r.dayOf(said); ok {
		return d, nil
	}
	return "", r.unclear(said, "als 2026-12-29 oder 29.12.2026", "as 2026-12-29 or 29.12.2026")
}

func (r *Registry) time(said string) (string, error) {
	if t, err := time.Parse(time.RFC3339, said); err == nil {
		return store.Time(t), nil
	}
	if g := hour.FindStringSubmatch(said); g != nil && (g[2] != "" || g[3] != "") {
		h, _ := strconv.Atoi(g[1])
		m, _ := strconv.Atoi(g[2])
		switch half := strings.ToLower(g[3]); {
		case half == "pm" && h < 12:
			h += 12
		case half == "am" && h == 12:
			h = 0
		}
		if d, ok := r.dayOf(strings.TrimSuffix(said, g[0])); ok && h < 24 && m < 60 {
			t, _ := time.Parse(time.DateOnly, d)
			return store.Time(time.Date(t.Year(), t.Month(), t.Day(), h, m, 0, 0, r.zone())), nil
		}
	}
	return "", r.unclear(said, "mit Tag und Uhrzeit, als 2026-12-29 10:00 oder 29.12.2026 10:00", "with a day and an hour, as 2026-12-29 10:00 or 29.12.2026 10:00")
}

// unclear also says what day it is: whoever wrote "next week" can work the day out from that.
func (r *Registry) unclear(said, de, en string) error {
	now := time.Now().In(r.zone())
	return fault.Bad(
		fmt.Sprintf("Wann genau ist „%s“? | Ich lese nur einen genauen Zeitpunkt, damit nichts am falschen Tag landet. Heute ist der %s. | Schreib ihn %s.", short(said), now.Format("02.01.2006"), de),
		fmt.Sprintf("When exactly is “%s”? | I only take an exact date, so that nothing lands on the wrong day. Today is %s. | Write it %s.", short(said), now.Format(time.DateOnly), en))
}

// coin is how people write the currency of an amount.
var coin = regexp.MustCompile(`(?i)€|\b(?:eur|euros?)\b`)

// money reads an amount somebody wrote out. A bare 800 may be euros or cents, so it is asked for.
func money(said string) (int64, error) {
	bare := strings.TrimSpace(coin.ReplaceAllString(said, ""))
	if n, ok := (table.Writing{}).Cents(bare); ok && bare != "" && (len(bare) < len(strings.TrimSpace(said)) || regexp.MustCompile(`[.,]\d\d$`).MatchString(bare)) {
		return n, nil
	}
	return 0, fault.Bad(
		fmt.Sprintf("Wie viel ist „%s“? | Ich lese einen Betrag in Euro oder in ganzen Cent, damit aus 800 € keine 8 werden. | Schreib ihn als 800 € oder als Zahl 80000.", short(said)),
		fmt.Sprintf("How much is “%s”? | I take an amount in euros or in whole cents, so that 800 € does not become 8. | Write it as 800 €, or as the number 80000.", short(said)))
}

type heardKey struct{}

// hear keeps how an amount was understood, for the answer to say it in words: whoever meant euros and wrote
// 800 sees 8.00 € there, and not only the number they gave.
func hear(ctx context.Context, cents int64, sure bool) {
	to, ok := ctx.Value(heardKey{}).(*[]string)
	if !ok {
		return
	}
	sign, n := "", cents
	if n < 0 {
		sign, n = "-", -n
	}
	s := fmt.Sprintf("%s%d.%02d €", sign, n/100, n%100)
	if !sure && n < 10000 {
		s += " (the number counts as cents: is that what was meant?)"
	}
	*to = append(*to, s)
}

func short(s string) string {
	if r := []rune(s); len(r) > 60 {
		return string(r[:60]) + " …"
	}
	return s
}

// mate finds the colleague somebody means. gone: one who left will do, and nobody is an answer of its own.
func (r *Registry) mate(ctx context.Context, said string, gone bool) (string, error) {
	switch table.Fold(said) {
	case "me", "ich", "mich", "mir", "meine", "mine", "myself":
		if sub := who.From(ctx).Sub; sub != "" {
			return sub, nil
		}
	case "nobody", "noone", "none", "niemand", "niemanden", "keiner", "keinem":
		if gone {
			return string(Nobody), nil
		}
		return "", nil
	}
	if r.People == nil {
		return said, nil
	}
	here, left, err := r.People(ctx)
	if err != nil {
		return "", err
	}
	found := Whom(here, said)
	if len(found) == 0 {
		if found = Whom(left, said); len(found) == 1 && !gone {
			return "", fault.New(404, "not-here-anymore",
				fmt.Sprintf("%s ist nicht mehr hier. | Das Konto ist gesperrt. | Dabei sind: %s.", found[0].Name, names(here)),
				fmt.Sprintf("%s is no longer here. | The account is locked. | Here are: %s.", found[0].Name, names(here)))
		}
	}
	switch len(found) {
	case 1:
		return found[0].Sub, nil
	case 0:
		return "", fault.New(404, "no-such-colleague",
			fmt.Sprintf("„%s“ kenne ich hier nicht. | Dabei sind: %s. | Nimm einen dieser Namen.", short(said), names(here)),
			fmt.Sprintf("I do not know “%s” here. | Here are: %s. | Take one of these names.", short(said), names(here)))
	}
	return "", fault.New(409, "which-colleague",
		fmt.Sprintf("Wer ist mit „%s“ gemeint? | So heißen hier mehrere: %s. | Schreib den ganzen Namen.", short(said), names(found)),
		fmt.Sprintf("Who is “%s”? | Several are called that: %s. | Write the full name.", short(said), names(found)))
}

func names(ps []who.Person) string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Name)
	}
	if len(out) > 12 {
		out = append(out[:12], "…")
	}
	return strings.Join(out, ", ")
}

// Whom finds who of these people is meant: by sub, name, first or last name, initials or address.
// Whoever is called exactly so goes before those who only share a part of it.
func Whom(people []who.Person, said string) []who.Person {
	f := table.Fold(said)
	for _, p := range people {
		if p.Sub == said {
			return []who.Person{p}
		}
	}
	if f == "" {
		return nil
	}
	var whole, part []who.Person
	for _, p := range people {
		ways := []string{}
		if ws := strings.Fields(p.Name); len(ws) > 1 {
			a, z := table.Fold(ws[0]), table.Fold(ws[len(ws)-1])
			if a != "" && z != "" {
				ways = append(ways, a, z, z+a, a+z, a[:1]+z, a[:1]+z[:1], a+z[:1])
			}
		}
		switch {
		case slices.Contains([]string{table.Fold(p.Name), table.Fold(p.Email), table.Fold(p.Username)}, f):
			whole = append(whole, p)
		case slices.Contains(ways, f):
			part = append(part, p)
		}
	}
	if len(whole) > 0 {
		return whole
	}
	return part
}

// read brings a whole input into its one form.
func (o *Op) read(ctx context.Context, v any, raw json.RawMessage) (any, json.RawMessage, error) {
	if o.reads == nil {
		return v, raw, nil
	}
	v, err := o.reads(ctx, v)
	if err != nil {
		return nil, nil, err
	}
	raw, err = json.Marshal(v)
	return v, raw, err
}
