// Package books is the office itself: papers, people, money and months as the app keeps them, every
// operation on them, and the work that goes on by itself. What the law or arithmetic decides lives
// in the packages beside it, which know no database.
package books

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/eigen-hq/eigen-erp/internal/accounts"
	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/trip"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrations are the app's tables.
func Migrations() fs.FS { f, _ := fs.Sub(migrations, "migrations"); return f }

// Books works on one company's papers.
type Books struct {
	*app.Kit
	// Now is the clock, for tests and the example.
	Now func() time.Time
	// Post sends a mail; the example only pretends to.
	Post func(ctx context.Context, from mail.Who, m mail.Out) error

	// reader stands in for the model that reads papers, for the example.
	reader func(ctx context.Context, printed string, pictures [][]byte) (expense.Doc, string, error)
	// asker stands in for the one that reads what customers write.
	asker func(ctx context.Context, m *ai.Client, r ai.Req) (meant, error)
	// sorter stands in for the one that finds out what the columns of a strange list are.
	sorter func(ctx context.Context, m *ai.Client, r ai.Req) (sorted, error)
	types  map[reflect.Type]*jsonschema.Schema

	// pretend are the addresses for bills in the example, where there is no mail server.
	pretend []string

	looksMu sync.Mutex
	looks   map[glance]time.Time
	toolsMu sync.Mutex
	tools   map[string]toolList

	// edits lets one change of a part at a time read the whole, change it and write it back: a person
	// who types fast sends the next field while the last is still being saved.
	edits sync.Mutex
	// once lets one paper at a time go out, be cancelled or be billed: whoever comes second sees it done.
	once sync.Mutex
	// reading lets one round through the mailboxes at a time run.
	reading sync.Mutex
	// matching lets one at a time look which payment pays what.
	matching sync.Mutex
}

// edit wraps an operation that changes a part of something, so that two at once both count.
func edit[I, O any](b *Books, f func(context.Context, I) (O, error)) func(context.Context, I) (O, error) {
	return func(ctx context.Context, in I) (O, error) {
		b.edits.Lock()
		defer b.edits.Unlock()
		return f(ctx, in)
	}
}

// New registers everything the office can do.
func New(k *app.Kit) *Books {
	b := &Books{Kit: k, Now: time.Now}
	b.Post = b.post
	if k.Demo { // nobody gets mail from the example
		b.Post = func(context.Context, mail.Who, mail.Out) error { return nil }
	}
	b.shapes()
	b.names()
	b.companyOps()
	b.trustOps()
	b.accountOps()
	b.learnOps()
	b.partnerOps()
	b.bringOps()
	b.documentOps()
	b.correctOps()
	b.stepOps()
	b.linkOps()
	b.postOps()
	b.answerOps()
	b.contractOps()
	b.expenseOps()
	b.tripOps()
	b.staffOps()
	b.inboxOps()
	b.bankOps()
	b.payOps()
	b.dunningOps()
	b.askOps()
	b.searchOps()
	b.letterOps()
	b.projectOps()
	b.priceOps()
	b.monthOps()
	b.taxOps()
	b.taxPayOps()
	b.yearOps()
	b.runningOps()
	b.smallOps()
	b.tableOps()
	b.exportOps()
	b.howtoOps()
	b.formOps()
	b.todayOps()
	b.briefly()
	b.work()
	return b
}

// shapes tells the API how our own types look in JSON.
func (b *Books) shapes() {
	b.types = map[reflect.Type]*jsonschema.Schema{}
	number := func(about string) *jsonschema.Schema { return &jsonschema.Schema{Type: "number", Description: about} }
	shape[amount.Cents](b, number("euros, such as 1200.50"))
	shape[amount.Qty](b, number("a quantity, such as 1.5"))
	shape[amount.Rate](b, number("per cent, such as 19"))
	shape[amount.Course](b, number("an exchange rate: how much of another currency one euro is, such as 1.0704"))
	shape[sales.Day](b, &jsonschema.Schema{Type: "string", Description: "a day, such as 2026-03-31; empty: none"})
	var units, vats, taxes, cats []any
	for _, u := range sales.Units {
		units = append(units, u.Key)
	}
	for _, t := range vat.All() {
		vats = append(vats, string(t.Key))
	}
	for _, t := range expense.Taxes {
		taxes = append(taxes, string(t))
	}
	for _, c := range accounts.Categories {
		cats = append(cats, c.Key)
	}
	shape[vat.Key](b, &jsonschema.Schema{Type: "string", Enum: append(vats, ""), Description: "how the sale is taxed; empty: the rule decides by customer and kind of work, which is nearly always right"})
	shape[expense.Tax](b, &jsonschema.Schema{Type: "string", Enum: append(taxes, "")})
	shape[Unit](b, &jsonschema.Schema{Type: "string", Enum: units})
	shape[Category](b, &jsonschema.Schema{Type: "string", Enum: append(cats, "")})
	shape[trip.Vehicle](b, &jsonschema.Schema{Type: "string", Enum: []any{string(trip.Car), string(trip.Motorcycle), string(trip.Other), ""}})
	needs[sales.Line](b, "title")
	needs[expense.Split](b)
	shapePatch[Company](b)
	shapePatch[Draft](b)
	shapePatch[PartnerInfo](b)
	shapePatch[ExpenseInfo](b)
	shapePatch[TripInfo](b)
	shapePatch[ProjectInfo](b)
	shapePatch[ContractInfo](b)
}

// Unit is how a quantity is counted.
type Unit string

// Category is a kind of cost.
type Category string

// Today is the day in the company's time zone.
func (b *Books) Today() sales.Day { return sales.DayOf(b.Now().In(b.Config.Zone)) }

func (b *Books) stamp() string { return store.Time(b.Now()) }

// Patch is a change to a T: only what it names changes, null empties it, a list is replaced whole.
type Patch[T any] struct{ raw map[string]any }

// UnmarshalJSON keeps what was sent.
func (p *Patch[T]) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, &p.raw) }

// MarshalJSON writes it again.
func (p Patch[T]) MarshalJSON() ([]byte, error) { return json.Marshal(p.raw) }

// Change makes a patch of what is not empty in a T.
func Change[T any](v T) Patch[T] {
	var p Patch[T]
	raw, _ := json.Marshal(v)
	_ = json.Unmarshal(raw, &p.raw)
	return p
}

// Has says whether the patch names a field.
func (p Patch[T]) Has(name string) bool { _, ok := p.raw[name]; return ok }

// beyond says whether it changes anything but these.
func (p Patch[T]) beyond(names ...string) bool {
	for name := range p.raw {
		if !slices.Contains(names, name) {
			return true
		}
	}
	return false
}

// On answers v with the change in it.
func (p Patch[T]) On(v T) (T, error) {
	var out T
	raw, err := json.Marshal(v)
	if err != nil {
		return out, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return out, err
	}
	merge(m, p.raw)
	if raw, err = json.Marshal(m); err != nil {
		return out, err
	}
	return out, json.Unmarshal(raw, &out)
}

func merge(into, from map[string]any) {
	for k, v := range from {
		if v == nil {
			delete(into, k)
			continue
		}
		if m, ok := v.(map[string]any); ok {
			if old, ok := into[k].(map[string]any); ok {
				merge(old, m)
				continue
			}
		}
		into[k] = v
	}
}

// shapePatch gives a patch the shape of what it changes, with nothing required.
func shapePatch[T any](b *Books) {
	s, err := jsonschema.ForType(reflect.TypeFor[T](), &jsonschema.ForOptions{TypeSchemas: b.types})
	if err != nil {
		panic(err)
	}
	loosen(s)
	shape[Patch[T]](b, s)
}

// needs says which fields of a T must be there; the rest follows by itself.
func needs[T any](b *Books, names ...string) {
	s, err := jsonschema.ForType(reflect.TypeFor[T](), &jsonschema.ForOptions{TypeSchemas: b.types})
	if err != nil {
		panic(err)
	}
	s.Required = names
	shape[T](b, s)
}

func shape[T any](b *Books, s *jsonschema.Schema) {
	b.types[reflect.TypeFor[T]()] = s
	op.Shape[T](b.R, s)
}

func loosen(s *jsonschema.Schema) {
	s.Required = nil
	if len(s.Types) == 2 { // a list or null
		s.Type, s.Types = s.Types[1], nil
	}
	for _, p := range s.Properties {
		if p.Type == "object" {
			loosen(p)
		}
	}
}

func text(de, en string) words.T { return words.T{De: de, En: en} }

// ref names a thing the way links and the log do: document/12.
func ref(kind string, id int64) string { return kind + "/" + strconv.FormatInt(id, 10) }

func refID(ref, kind string) (int64, bool) {
	s, ok := strings.CutPrefix(ref, kind+"/")
	n, err := strconv.ParseInt(s, 10, 64)
	return n, ok && err == nil
}

// propose lays a step on the stack. Whoever looks at it reads it in their own language.
func (b *Books) propose(ctx context.Context, p desk.Proposal, input any, title, why, without words.T) error {
	raw, err := json.Marshal(input)
	if err != nil {
		return err
	}
	p.Input, p.Title, p.Why, p.Without = raw, title.Both(), why.Both(), without.Both()
	// The same question is not asked twice, a no stays a no, and a yes for later stays a yes.
	old, err := store.All[struct {
		State string `json:"state"`
		Input string `json:"input"`
		Why   string `json:"why"`
	}](ctx, b.DB, `SELECT state, input, why FROM proposal WHERE ref=? AND kind=? AND op=? AND state IN ('open','later','timed','no') ORDER BY id DESC LIMIT 1`, p.Ref, p.Kind, p.Op)
	if err != nil {
		return err
	}
	if len(old) > 0 && old[0].Input == string(raw) && (old[0].State != "open" || old[0].Why == p.Why) {
		return nil
	}
	_, err = b.Desk.Propose(ctx, p)
	return err
}

func (b *Books) drop(ctx context.Context, ref string) error { return b.Desk.Drop(ctx, ref, "") }

// marks makes "?,?,?" for so many values.
func marks(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }

func itoa(n int) string { return strconv.Itoa(n) }

func anys[T any](l []T) []any {
	out := make([]any, len(l))
	for i, v := range l {
		out[i] = v
	}
	return out
}
