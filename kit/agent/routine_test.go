package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/jobs"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

var berlin = func() *time.Location {
	z, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err)
	}
	return z
}()

func local(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, berlin)
	if err != nil {
		panic(err)
	}
	return t
}

// TestRoutineTimes: when it is due, also where the clocks change and months are short.
func TestRoutineTimes(t *testing.T) {
	daily := func(at string) order { return order{Time: at} }
	for _, x := range []struct {
		name      string
		o         order
		now       string
		due, next string
	}{
		{"every day", daily("08:00"), "2026-01-07 08:01", "2026-01-07 08:00", "2026-01-08 08:00"},
		{"not yet", daily("08:00"), "2026-01-07 07:59", "", "2026-01-07 08:00"},
		{"missed by twelve hours", daily("08:00"), "2026-01-07 20:00", "2026-01-07 08:00", "2026-01-08 08:00"},
		{"missed by more", daily("08:00"), "2026-01-07 20:01", "", "2026-01-08 08:00"},
		{"missed over midnight", daily("22:00"), "2026-01-08 01:00", "2026-01-07 22:00", "2026-01-08 22:00"},
		{"done already", order{Time: "08:00", LastAt: store.Time(local("2026-01-07 08:01"))}, "2026-01-07 09:00", "", "2026-01-08 08:00"},
		{"made after its time", order{Time: "08:00", At: store.Time(local("2026-01-07 08:30"))}, "2026-01-07 09:00", "", "2026-01-08 08:00"},
		{"Mondays", order{Time: "08:00", Days: []int{1}}, "2026-01-07 08:01", "", "2026-01-12 08:00"},
		{"on a Sunday", order{Time: "08:00", Days: []int{7}}, "2026-01-11 08:01", "2026-01-11 08:00", "2026-01-18 08:00"},
		{"the last of a short month", order{Time: "09:00", MonthDay: 31}, "2026-02-28 09:01", "2026-02-28 09:00", "2026-03-31 09:00"},
		{"the 30th in February", order{Time: "09:00", MonthDay: 30}, "2026-02-01 09:00", "", "2026-02-28 09:00"},
		{"the 29th in a leap year", order{Time: "09:00", MonthDay: 29}, "2028-02-28 09:01", "", "2028-02-29 09:00"},
		{"the 1st", order{Time: "09:00", MonthDay: 1}, "2026-01-31 23:00", "", "2026-02-01 09:00"},
		// In the night to 29 March 2 o'clock becomes 3, in the one to 25 October 3 becomes 2.
		{"summer time begins", daily("08:00"), "2026-03-28 12:00", "2026-03-28 08:00", "2026-03-29 08:00"},
		{"summer time ends", daily("08:00"), "2026-10-24 12:00", "2026-10-24 08:00", "2026-10-25 08:00"},
	} {
		now := local(x.now)
		if got := x.o.due(now, berlin); x.due == "" && !got.IsZero() || x.due != "" && !got.Equal(local(x.due)) {
			t.Errorf("%s: due %v, not %q", x.name, got, x.due)
		}
		if got := x.o.next(now, berlin); !got.Equal(local(x.next)) {
			t.Errorf("%s: next %v, not %s", x.name, got.In(berlin), x.next)
		}
	}
	// An hour that is missing or there twice: still once a day, looked at every minute.
	for _, day := range []string{"2026-03-29", "2026-10-25"} {
		o, n := daily("02:30"), 0
		o.LastAt = store.Time(local(day + " 00:00").Add(-time.Hour))
		for now := local(day + " 00:00"); now.Before(local(day + " 12:00")); now = now.Add(time.Minute) {
			if !o.due(now, berlin).IsZero() {
				o.LastAt = store.Time(now)
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s: %d times", day, n)
		}
	}
	for want, o := range map[string]order{
		"jeden Montag um 8:00":                       {Time: "08:00", Days: []int{1}},
		"jeden Montag, Mittwoch und Freitag um 8:30": {Time: "08:30", Days: []int{1, 3, 5}},
		"Montag bis Freitag um 17:00":                {Time: "17:00", Days: []int{1, 2, 3, 4, 5}},
		"jeden Tag um 0:15":                          {Time: "00:15"},
		"am 1. jedes Monats um 9:00":                 {Time: "09:00", MonthDay: 1},
		"am letzten Tag jedes Monats um 9:00":        {Time: "09:00", MonthDay: 31},
		"every Monday and Sunday at 8:00":            {Time: "08:00", Days: []int{1, 7}},
		"on the 22nd of every month at 9:00":         {Time: "09:00", MonthDay: 22},
		"on the 12th of every month at 9:00":         {Time: "09:00", MonthDay: 12},
		"on the last day of every month at 9:00":     {Time: "09:00", MonthDay: 31},
	} {
		lang := "de"
		if strings.HasPrefix(want, "every") || strings.HasPrefix(want, "on") {
			lang = "en"
		}
		if got := o.when(lang); got != want {
			t.Errorf("%q, not %q", got, want)
		}
	}
}

// model answers with what it is told to, one after the other, and keeps what it was asked.
type model struct {
	say []any // a string: words; a map: the tool it calls and its input; nil: it is away
	got []string
}

func (m *model) RoundTrip(r *http.Request) (*http.Response, error) {
	raw, _ := io.ReadAll(r.Body)
	m.got = append(m.got, string(raw))
	var x any = "Nichts mehr zu sagen."
	if len(m.say) > 0 {
		x, m.say = m.say[0], m.say[1:]
	}
	delta := map[string]any{}
	switch x := x.(type) {
	case nil:
		return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{}`)), Request: r}, nil
	case string:
		delta["content"] = x
	case map[string]any:
		for name, in := range x {
			args, _ := json.Marshal(in)
			delta["tool_calls"] = []any{map[string]any{"index": 0, "id": "c", "type": "function", "function": map[string]any{"name": name, "arguments": string(args)}}}
		}
	}
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": delta}}})
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: " + string(b) + "\n\ndata: [DONE]\n\n")), Request: r}, nil
}

type M = map[string]any

type bench struct {
	*routines
	t      *testing.T
	model  *model
	locked []string
}

// newBench is an agent of Ida's and Ben's at a Monday noon.
func newBench(t *testing.T) *bench {
	t.Helper()
	db, err := store.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	b := &bench{t: t, model: &model{}}
	reg := op.New(db)
	d := desk.New(reg)
	d.Person = func(_ context.Context, sub string) (who.Person, error) {
		if slices.Contains(b.locked, sub) {
			return who.Person{}, fault.Missing("Diesen Menschen", "This person")
		}
		return who.Person{Sub: sub, Name: strings.ToUpper(sub), Lang: "de"}, nil
	}
	j := jobs.New(db)
	j.Zone = func() *time.Location { return berlin }
	a := &Agent{R: reg, AI: &ai.Client{URL: "http://model.invalid", HTTP: &http.Client{Transport: b.model}}, App: "Notes", Base: t.Context(), Zone: j.Zone}
	a.Register(d)
	b.routines = a.routines(d, j)
	b.at("2026-01-05 12:00")
	return b
}

func (b *bench) at(s string) { b.now = func() time.Time { return local(s) } }

func as(ctx context.Context, sub string) context.Context {
	return who.With(ctx, who.Person{Sub: sub, Via: who.Page, Lang: "de"})
}

func (b *bench) call(sub, name string, in any, out any) error {
	b.t.Helper()
	raw, _ := json.Marshal(in)
	v, err := b.R.Run(as(b.t.Context(), sub), name, raw)
	if err == nil && out != nil {
		raw, _ = json.Marshal(v)
		reflect.ValueOf(out).Elem().SetZero()
		err = json.Unmarshal(raw, out)
	}
	return err
}

func (b *bench) must(err error) {
	b.t.Helper()
	if err != nil {
		b.t.Fatal(err)
	}
}

// order adds one that was there long before.
func (b *bench) order(sub string, in M) Routine {
	b.t.Helper()
	var r Routine
	b.must(b.call(sub, "addRoutine", in, &r))
	_, _, err := b.R.DB.Exec(b.t.Context(), `UPDATE routine SET at='2025-01-01T00:00:00.000Z' WHERE id=?`, r.ID)
	b.must(err)
	return r
}

// waiting are the runs lined up.
func (b *bench) waiting() []job {
	b.t.Helper()
	b.must(b.look(who.With(b.t.Context(), who.App(who.Rule, "de"))))
	raw, err := store.All[string](b.t.Context(), b.R.DB, `SELECT payload FROM kit_job WHERE kind='routine' AND state='waiting'`)
	b.must(err)
	var out []job
	for _, x := range raw {
		var j job
		b.must(json.Unmarshal([]byte(x), &j))
		out = append(out, j)
	}
	return out
}

// work does what is due, as the runner would.
func (b *bench) work() error {
	b.t.Helper()
	var all error
	for _, j := range b.waiting() {
		_, err := b.jobs.Drop(b.t.Context(), "routine", order{ID: j.ID}.ref())
		b.must(err)
		all = errors.Join(all, b.do(who.With(b.t.Context(), who.App(who.Rule, "de")), j))
	}
	return all
}

func (b *bench) cards(sub string) []desk.Proposal {
	b.t.Helper()
	ps, err := b.desk.Open(b.t.Context(), sub)
	b.must(err)
	return ps
}

func (b *bench) last(sub string) Routine {
	b.t.Helper()
	var l struct{ Routines []Routine }
	b.must(b.call(sub, "listRoutines", M{}, &l))
	if len(l.Routines) == 0 {
		b.t.Fatal("no standing order")
	}
	return l.Routines[len(l.Routines)-1]
}

// TestRoutineRuns: once per time, as the person, with a card where there is something to say.
func TestRoutineRuns(t *testing.T) {
	b := newBench(t)
	r := b.order("ida", M{"title": "Wer schweigt", "task": "Wer hat sich lange nicht gemeldet?", "days": []int{1}})
	if r.When != "jeden Montag um 8:00" || r.Next != store.Time(local("2026-01-12 08:00")) || r.Last != nil {
		t.Fatalf("%+v", r)
	}
	b.at("2026-01-12 08:01")
	if n := len(b.waiting()); n != 1 {
		t.Fatal("lined up", n)
	}
	if n := len(b.waiting()); n != 1 {
		t.Fatal("lined up again", n)
	}
	b.model.say = []any{M{"listProposals": M{}}, "[Astra](#company/1) und Werft 9."}
	b.must(b.work())
	if len(b.waiting()) != 0 {
		t.Fatal("twice for one Monday")
	}
	cards := b.cards("ida")
	if len(cards) != 1 || cards[0].Kind != Report || cards[0].Title != "Wer schweigt" || cards[0].Why != "[Astra](#company/1) und Werft 9." || cards[0].Ref != "routine/1" || cards[0].Talk == 0 {
		t.Fatalf("%+v", cards)
	}
	if len(b.cards("ben")) != 0 {
		t.Fatal("Ben sees it")
	}
	if x := b.last("ida"); x.Last == nil || x.Last.How != "said" || x.Last.Card != cards[0].ID || x.Running {
		t.Fatalf("%+v %+v", x, x.Last)
	}
	// The brief is the model's alone; the person reads their own words.
	if !strings.Contains(b.model.got[0], "nobody is there") || !strings.Contains(b.model.got[0], nothingNew) || strings.Contains(b.model.got[0], `"addRoutine"`) {
		t.Fatal(b.model.got[0])
	}
	var talk struct{ Turns []Turn }
	b.must(b.call("ida", "getTalk", M{"talk": cards[0].Talk}, &talk))
	if len(talk.Turns) != 2 || talk.Turns[0].Text != "Wer hat sich lange nicht gemeldet?" || len(talk.Turns[1].Steps) != 1 || !talk.Turns[1].Steps[0].OK {
		t.Fatalf("%+v", talk.Turns)
	}

	// A week on nobody read it: the new one takes its place and knows what was said.
	b.at("2026-01-19 08:03")
	b.model.say = []any{"Nur noch Werft 9."}
	b.must(b.work())
	again := b.cards("ida")
	if len(again) != 1 || again[0].Why != "Nur noch Werft 9." || again[0].First != cards[0].ID {
		t.Fatalf("%+v", again)
	}
	if !strings.Contains(b.model.got[len(b.model.got)-1], "[Astra](#company/1) und Werft 9.") {
		t.Fatal("does not know what it said")
	}
	if n, err := store.One[int](t.Context(), b.R.DB, `SELECT count(*) FROM kit_talk`); err != nil || n != 1 {
		t.Fatal("talks", n, err)
	}

	// Nothing to say: no card, and the unread one stays.
	b.at("2026-01-26 08:00")
	b.model.say = []any{M{nothingNew: M{"looked": "Alle haben sich gemeldet."}}}
	b.must(b.work())
	if c := b.cards("ida"); len(c) != 1 || c[0].ID != again[0].ID {
		t.Fatalf("%+v", c)
	}
	x := b.last("ida")
	if x.Last.How != "nothing" || x.Last.Card != 0 {
		t.Fatalf("%+v", x.Last)
	}
	b.must(b.call("ida", "getTalk", M{"talk": x.Last.Talk}, &talk))
	if talk.Turns[1].Text != "Nichts Neues. Alle haben sich gemeldet." || len(talk.Turns[1].Steps) != 0 {
		t.Fatalf("%+v", talk.Turns[1])
	}
	b.at("2026-02-02 08:00")
	b.model.say = []any{"Nichts Neues."}
	b.must(b.work())
	if x := b.last("ida"); x.Last.How != "nothing" {
		t.Fatalf("%+v", x.Last)
	}
}

// TestRoutineMissed: after a while away it runs once, or waits for its next time.
func TestRoutineMissed(t *testing.T) {
	b := newBench(t)
	b.order("ida", M{"title": "Morgens", "task": "Was ist los?"})
	b.at("2026-01-09 11:00") // four mornings
	b.model.say = []any{"Viel."}
	b.must(b.work())
	if len(b.cards("ida")) != 1 || len(b.waiting()) != 0 {
		t.Fatal("not once")
	}
	b.at("2026-01-12 21:00")
	if len(b.waiting()) != 0 {
		t.Fatal("runs at nine in the evening")
	}
	b.at("2026-01-13 08:00")
	if len(b.waiting()) != 1 {
		t.Fatal("not the next morning")
	}
	// Lined up, and then the app was away for a day.
	j := b.waiting()[0]
	b.at("2026-01-14 07:00")
	asked := len(b.model.got)
	b.must(b.do(who.With(t.Context(), who.App(who.Rule, "de")), j))
	if len(b.model.got) != asked {
		t.Fatal("ran a day late")
	}
}

// TestRoutineChanges: only one's own, and what is given.
func TestRoutineChanges(t *testing.T) {
	b := newBench(t)
	r := b.order("ida", M{"title": "Rechnungen", "task": "Was ist überfällig?", "monthDay": 1, "time": "9:00"})
	if r.When != "am 1. jedes Monats um 9:00" || r.Time != "09:00" {
		t.Fatalf("%+v", r)
	}
	for name, in := range map[string]M{"updateRoutine": {"id": r.ID, "paused": true}, "dropRoutine": {"id": r.ID}, "runRoutine": {"id": r.ID}} {
		if err := b.call("ben", name, in, nil); err == nil || fault.Of(err).Status != 404 {
			t.Error("Ben may", name, err)
		}
	}
	var none struct{ Routines []Routine }
	if b.must(b.call("ben", "listRoutines", M{}, &none)); len(none.Routines) != 0 {
		t.Fatal("Ben sees them")
	}
	for _, in := range []M{{"title": "x", "task": " "}, {"title": "x", "task": "x", "time": "bald"}, {"title": "x", "task": "x", "days": []int{0}}, {"title": "x", "task": "x", "monthDay": 32}, {"title": "x", "task": "x", "days": []int{1}, "monthDay": 1}} {
		if err := b.call("ida", "addRoutine", in, nil); err == nil || fault.Of(err).Status != 400 {
			t.Error(in, err)
		}
	}
	b.must(b.call("ida", "updateRoutine", M{"id": r.ID, "days": []int{5, 5, 1}}, &r))
	if r.When != "jeden Montag und Freitag um 9:00" || r.Task != "Was ist überfällig?" || r.MonthDay != 0 {
		t.Fatalf("%+v", r)
	}
	// Moved to an hour that has passed: that waits for the next time.
	b.at("2026-01-09 10:00")
	if b.must(b.call("ida", "updateRoutine", M{"id": r.ID, "time": "09:30"}, &r)); len(b.waiting()) != 0 {
		t.Fatal("runs for a time it did not have then")
	}
	b.must(b.call("ida", "updateRoutine", M{"id": r.ID, "paused": true}, &r))
	b.at("2026-01-12 09:30")
	if !r.Paused || r.Next != "" || len(b.waiting()) != 0 {
		t.Fatalf("runs while paused %+v", r)
	}
	// Right now goes also then, and once.
	b.must(b.call("ida", "runRoutine", M{"id": r.ID}, &r))
	b.must(b.call("ida", "runRoutine", M{"id": r.ID}, nil))
	if !r.Running || len(b.waiting()) != 1 {
		t.Fatalf("%+v", r)
	}
	b.model.say = []any{"Drei."}
	b.must(b.work())
	if len(b.cards("ida")) != 1 {
		t.Fatal("no card")
	}
	// Deleted with its card, and back with one undo.
	b.must(b.call("ida", "dropRoutine", M{"id": r.ID}, nil))
	if len(b.cards("ida")) != 0 {
		t.Fatal("the card stays")
	}
	acts, err := b.R.DB.Log(t.Context(), store.LogQuery{Limit: 1}, "de")
	b.must(err)
	_, err = b.R.DB.Undo(as(t.Context(), "ida"), acts[0].ID)
	b.must(err)
	if x := b.last("ida"); x.Title != "Rechnungen" || x.Last == nil || len(b.cards("ida")) != 1 {
		t.Fatalf("%+v", x)
	}
	for range mostRoutines - 1 {
		b.must(b.call("ida", "addRoutine", M{"title": "x", "task": "x"}, nil))
	}
	if err := b.call("ida", "addRoutine", M{"title": "x", "task": "x"}, nil); fault.Of(err).Code != "enough-routines" {
		t.Fatal(err)
	}
	b.must(b.call("ben", "addRoutine", M{"title": "x", "task": "x"}, nil))
	b.AI.URL = ""
	if err := b.call("ben", "addRoutine", M{"title": "x", "task": "x"}, nil); fault.Of(err).Code != "no-model" {
		t.Fatal(err)
	}
	b.last("ben") // seeing them needs none
}

// TestRoutineLocked: nothing is done in the name of someone whose account is locked.
func TestRoutineLocked(t *testing.T) {
	b := newBench(t)
	b.order("ida", M{"title": "Morgens", "task": "Was ist los?"})
	b.at("2026-01-06 08:00")
	j := b.waiting()[0]
	b.locked = []string{"ida"}
	b.must(b.do(who.With(t.Context(), who.App(who.Rule, "de")), j)) // locked in between
	b.at("2026-01-07 08:00")
	_, err := b.jobs.Drop(t.Context(), "routine", "routine/1")
	b.must(err)
	if len(b.waiting()) != 0 || len(b.model.got) != 0 {
		t.Fatal("runs for someone locked")
	}
	b.locked = nil
	b.at("2026-01-07 10:00")
	if len(b.waiting()) != 1 {
		t.Fatal("does not go on")
	}
}

// TestRoutineFails: a model that is away gets a few more tries, going on where it stopped; then the card says so.
func TestRoutineFails(t *testing.T) {
	b := newBench(t)
	b.order("ida", M{"title": "Morgens", "task": "Was ist los?"})
	b.at("2026-01-06 08:00")
	b.model.say = []any{M{"listProposals": M{}}, nil}
	j := b.waiting()[0]
	try := func(at, again string) {
		t.Helper()
		b.at(at)
		err := b.do(who.With(t.Context(), who.App(who.Rule, "de")), j)
		var a jobs.Again
		if again == "" && err != nil || again != "" && (!errors.As(err, &a) || !a.At.Equal(local(again))) {
			t.Fatal(at, err)
		}
	}
	try("2026-01-06 08:00", "2026-01-06 08:10")
	b.model.say = []any{nil}
	try("2026-01-06 08:10", "2026-01-06 09:00")
	if last := b.model.got[len(b.model.got)-1]; !strings.Contains(last, `"tool_call_id"`) {
		t.Fatal("begins anew", last)
	}
	b.model.say = []any{nil}
	try("2026-01-06 11:30", "2026-01-06 14:00")
	if len(b.cards("ida")) != 0 {
		t.Fatal("says so too early")
	}
	b.model.say = []any{nil}
	try("2026-01-06 14:00", "")
	c := b.cards("ida")
	if len(c) != 1 || !strings.HasPrefix(c[0].Why, "Das habe ich diesmal nicht geschafft") || strings.Contains(c[0].Why, "400") || !strings.HasSuffix(c[0].Why, "versuche ich es von selbst wieder.") {
		t.Fatalf("%+v", c)
	}
	if x := b.last("ida"); x.Last.How != "failed" {
		t.Fatalf("%+v", x.Last)
	}
	// It worked the next day and there was nothing to say: what went wrong is settled.
	b.at("2026-01-07 08:00")
	b.model.say = []any{M{nothingNew: M{"looked": "x"}}}
	_, err := b.jobs.Drop(t.Context(), "routine", "routine/1")
	b.must(err)
	b.must(b.work())
	if c := b.cards("ida"); len(c) != 0 {
		t.Fatalf("%+v", c)
	}
}
