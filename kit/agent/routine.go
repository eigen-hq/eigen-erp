package agent

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/jobs"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// Standing orders: what a person wants done again and again, in their own words. When one is due the
// agent does it as them, in a talk of theirs, and lays what it found on their desk.

//go:embed routine.md
var routineBrief string

// Report is the kind of a card with what a standing order found.
const Report = desk.Report

const (
	mostRoutines = 20             // for one person
	tooLate      = 12 * time.Hour // what was missed for longer waits for its next time
	reportRank   = 3              // between what is pressing and what can wait
	nothingNew   = "nothingNew"   // how the agent ends where there is nothing to say
)

// retries are the further tries of the same day, counted from when it was due.
var retries = []time.Duration{10 * time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour}

// Routine is a standing order as people and AIs see it.
type Routine struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Task     string `json:"task" jsonschema:"what to do each time, in the person's words"`
	Days     []int  `json:"days" jsonschema:"weekdays, 1 is Monday; empty: every day, or once a month where monthDay is set"`
	MonthDay int    `json:"monthDay,omitempty" jsonschema:"once a month on this day; a shorter month takes its last"`
	Time     string `json:"time" jsonschema:"the time of day where the company is"`
	Paused   bool   `json:"paused"`
	When     string `json:"when" jsonschema:"when it runs, in words, to say it back to them"`
	Next     string `json:"next,omitempty" jsonschema:"when it runs next (UTC); missing while it is paused"`
	// Running and Again say what goes on right now.
	Running bool   `json:"running" jsonschema:"the agent is at it right now"`
	Again   string `json:"again,omitempty" jsonschema:"it did not work just now and is tried once more at this time (UTC)"`
	Last    *Ran   `json:"last,omitempty" jsonschema:"what became of it the last time; missing before the first"`
}

// How is what became of a run.
type How string

// Ran is the last time a standing order was carried out.
type Ran struct {
	At   string `json:"at"`
	How  How    `json:"how" jsonschema:"said: it found something; nothing: there was nothing to say; failed: it did not work"`
	Talk int64  `json:"talk" jsonschema:"the conversation it was done in"`
	Card int64  `json:"card,omitempty" jsonschema:"the number of the card with what it found"`
}

// order is a standing order as it is kept, with how it stands.
type order struct {
	ID       int64
	Sub      string
	Title    string
	Task     string
	Days     []int `db:"days,json"`
	MonthDay int   `db:"month_day"`
	Time     string
	Paused   bool
	At       string // since when it stands like this
	LastAt   string `db:"last_at"`
	Talk     int64
	Card     int64
	Failed   bool
	Job      string
	RunAt    string `db:"run_at"`
}

const orders = `SELECT r.id, r.sub, r.title, r.task, r.days, r.month_day, r.time, r.paused, r.at, x.last_at, x.talk,
  p.id AS card, json_extract(p.input,'$.failed') AS failed, j.state AS job, j.run_at
  FROM routine r LEFT JOIN x_routine x ON x.id=r.id
  LEFT JOIN proposal p ON p.id=(SELECT max(id) FROM proposal WHERE ref='routine/'||r.id AND kind='report' AND talk=x.talk)
  LEFT JOIN kit_job j ON j.id=(SELECT id FROM kit_job WHERE kind='routine' AND key='routine/'||r.id AND state IN ('running','waiting') ORDER BY state LIMIT 1) `

func (o order) ref() string { return fmt.Sprintf("routine/%d", o.ID) }

// on is when it runs on a day, if it does. Each day has one such time, also when the clocks change.
func (o order) on(y int, m time.Month, d int, zone *time.Location) (time.Time, bool) {
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if o.MonthDay > 0 {
		last := time.Date(day.Year(), day.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
		if day.Day() != min(o.MonthDay, last) {
			return time.Time{}, false
		}
	} else if len(o.Days) > 0 && !slices.Contains(o.Days, (int(day.Weekday())+6)%7+1) {
		return time.Time{}, false
	}
	t, err := time.Parse("15:04", o.Time)
	return time.Date(day.Year(), day.Month(), day.Day(), t.Hour(), t.Minute(), 0, 0, zone), err == nil
}

// due is the time it should have run by now and has not; the zero time where there is none.
func (o order) due(now time.Time, zone *time.Location) time.Time {
	l := now.In(zone)
	for back := range 2 { // further back is too late
		t, ok := o.on(l.Year(), l.Month(), l.Day()-back, zone)
		if !ok || t.After(now) {
			continue
		}
		if now.Sub(t) > tooLate || !t.After(store.Parse(o.At)) || !t.After(store.Parse(o.LastAt)) {
			return time.Time{}
		}
		return t
	}
	return time.Time{}
}

// next is the first time after now.
func (o order) next(now time.Time, zone *time.Location) time.Time {
	l := now.In(zone)
	for ahead := range 63 {
		if t, ok := o.on(l.Year(), l.Month(), l.Day()+ahead, zone); ok && t.After(now) {
			return t
		}
	}
	return time.Time{}
}

var weekdays = map[string][]string{
	"de": {"Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag", "Sonntag"},
	"en": {"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"},
}

// when says it in words: jeden Montag um 8:00.
func (o order) when(lang string) string {
	at := strings.TrimPrefix(o.Time, "0")
	if lang != "de" {
		lang = "en"
	}
	say := func(de, en string) string { return words.T{De: de, En: en}.In(lang) }
	if o.MonthDay == 31 {
		return say("am letzten Tag jedes Monats um "+at, "on the last day of every month at "+at)
	}
	if n := o.MonthDay; n > 0 {
		th := "th"
		if n < 11 || n > 13 {
			th = map[int]string{1: "st", 2: "nd", 3: "rd"}[n%10]
		}
		return say(fmt.Sprintf("am %d. jedes Monats um %s", n, at), fmt.Sprintf("on the %d%s of every month at %s", n, cmp.Or(th, "th"), at))
	}
	switch {
	case len(o.Days) == 0:
		return say("jeden Tag um "+at, "every day at "+at)
	case slices.Equal(o.Days, []int{1, 2, 3, 4, 5}):
		return say("Montag bis Freitag um "+at, "Monday to Friday at "+at)
	}
	var names []string
	for _, d := range o.Days {
		names = append(names, weekdays[lang][d-1])
	}
	list := names[0]
	if n := len(names) - 1; n > 0 {
		list = strings.Join(names[:n], ", ") + say(" und ", " and ") + names[n]
	}
	return say("jeden "+list+" um "+at, "every "+list+" at "+at)
}

// routines is the part of the agent that keeps standing orders.
type routines struct {
	*Agent
	desk *desk.Desk
	jobs *jobs.Runner
	now  func() time.Time
}

// Routines adds standing orders: their operations, their clock and their work.
func (a *Agent) Routines(d *desk.Desk, j *jobs.Runner) { a.routines(d, j) }

func (a *Agent) routines(d *desk.Desk, j *jobs.Runner) *routines {
	r := &routines{Agent: a, desk: d, jobs: j, now: time.Now}
	jobs.Handle(j, "routine", 2, 3, r.do)
	j.Every("routines", time.Minute, r.look)
	r.operations()
	return r
}

func (r *routines) operations() {
	op.Enum[How](r.R, "said", "nothing", "failed")
	type list struct {
		Routines []Routine `json:"routines"`
	}
	type none struct{}
	op.Add(r.R, op.Op{Name: "listRoutines", Kind: op.Read, Title: words.T{De: "Feste Aufträge ansehen", En: "See standing orders"},
		About: "The person's own standing orders: what they want done again and again, such as every Monday telling them who has gone quiet. Each with when it runs, when it runs next, and what became of it the last time. Look here before you add, change or stop one."},
		func(ctx context.Context, _ none) (list, error) {
			all, err := store.All[order](ctx, r.R.DB, orders+`WHERE r.sub=? ORDER BY r.id`, who.From(ctx).Sub)
			var out list
			for _, o := range all {
				out.Routines = append(out.Routines, r.show(ctx, o))
			}
			return out, err
		})
	op.Add(r.R, op.Op{Name: "addRoutine", Kind: op.Write, Rare: true, Title: words.T{De: "Festen Auftrag angelegt", En: "Set up a standing order"}, Does: words.T{De: "Festen Auftrag anlegen", En: "Set up a standing order"},
		About: "Takes a standing order: something this person wants done again and again at a fixed time. You then do it by yourself, as them, and what you find lies on their desk. For \"tell me every Monday who has not been in touch\", \"each Friday at 3: what came in this week\", \"on the 1st, which invoices are overdue\", \"check every morning whether\". Not for something that is wanted once. If they look at routines while they write, what they write is a standing order, also where they name no time: take the one that suits it. When it is set up, say back in one sentence when it runs, as when has it, and when for the first time; they can change that in words."},
		func(ctx context.Context, in struct {
			Title    string `json:"title" jsonschema:"what it is about in two to six words, in their language, without the when"`
			Task     string `json:"task" jsonschema:"what to do each time, as close to their own words as can be, without the when. It is read later without this conversation: names instead of \"them\" or \"this one\""`
			Days     []int  `json:"days,omitempty" jsonschema:"weekdays, 1 is Monday and 7 is Sunday; left out: every day"`
			MonthDay int    `json:"monthDay,omitempty" jsonschema:"once a month instead of on weekdays: the day, 1 to 31; a shorter month takes its last day"`
			Time     string `json:"time,omitempty" jsonschema:"the time of day where the company is, such as 15:00; left out: 08:00"`
		}) (Routine, error) {
			me, err := orderer(ctx)
			if err != nil {
				return Routine{}, err
			}
			if !r.AI.Ready() {
				return Routine{}, needsModel()
			}
			o := order{Sub: me.Sub, Title: in.Title, Task: in.Task, Days: in.Days, MonthDay: in.MonthDay, Time: cmp.Or(in.Time, "08:00"), At: store.Time(r.now())}
			if err := o.tidy(); err != nil {
				return Routine{}, err
			}
			err = r.R.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				n, err := store.One[int](ctx, r.R.DB, `SELECT count(*) FROM routine WHERE sub=?`, me.Sub)
				if err != nil {
					return err
				}
				if n >= mostRoutines {
					return fault.New(409, "enough-routines",
						fmt.Sprintf("Mehr als %d feste Aufträge nehme ich nicht an. | So viele hast du schon. | Lösch einen, den du nicht mehr brauchst, oder leg zwei zusammen.", mostRoutines),
						fmt.Sprintf("I do not take more than %d standing orders. | You already have that many. | Delete one you no longer need, or put two together.", mostRoutines))
				}
				if o.ID, err = r.R.DB.Insert(ctx, "routine", store.Set{"sub": o.Sub, "title": o.Title, "task": o.Task, "days": o.Days, "month_day": o.MonthDay, "time": o.Time, "at": o.At}); err != nil {
					return err
				}
				store.Note(ctx, o.ref(), o.Title)
				return nil
			})
			return r.show(ctx, o), err
		})
	op.Add(r.R, op.Op{Name: "updateRoutine", Kind: op.Write, Rare: true, Title: words.T{De: "Festen Auftrag geändert", En: "Changed a standing order"}, Does: words.T{De: "Festen Auftrag ändern", En: "Change a standing order"},
		About: "Changes a standing order of this person: what to do, the days, the time, or pauses it and lets it run again. Give only what is different. Say back when it runs from now on."},
		func(ctx context.Context, in struct {
			ID       int64   `json:"id" jsonschema:"its number, from listRoutines"`
			Title    *string `json:"title,omitempty"`
			Task     *string `json:"task,omitempty" jsonschema:"what to do each time, whole and without the when"`
			Days     *[]int  `json:"days,omitempty" jsonschema:"weekdays, 1 is Monday and 7 is Sunday; empty: every day. Takes the place of monthDay"`
			MonthDay *int    `json:"monthDay,omitempty" jsonschema:"once a month: the day, 1 to 31. Takes the place of days"`
			Time     *string `json:"time,omitempty" jsonschema:"the time of day where the company is, such as 15:00"`
			Paused   *bool   `json:"paused,omitempty" jsonschema:"true: it does not run until it is set to false"`
		}) (Routine, error) {
			o, err := r.mine(ctx, in.ID)
			if err != nil {
				return Routine{}, err
			}
			was := o
			if in.Title != nil {
				o.Title = *in.Title
			}
			if in.Task != nil {
				o.Task = *in.Task
			}
			if in.Days != nil {
				o.Days = *in.Days
				if in.MonthDay == nil {
					o.MonthDay = 0
				}
			}
			if in.MonthDay != nil {
				o.MonthDay = *in.MonthDay
				if in.Days == nil {
					o.Days = nil
				}
			}
			if in.Time != nil {
				o.Time = *in.Time
			}
			if in.Paused != nil {
				o.Paused = *in.Paused
			}
			if err := o.tidy(); err != nil {
				return Routine{}, err
			}
			if o.Paused != was.Paused {
				if a := store.Current(ctx); a != nil && a.ID() == 0 {
					a.Title = words.T{De: "Festen Auftrag wieder aufgenommen", En: "Resumed a standing order"}
					if o.Paused {
						a.Title = words.T{De: "Festen Auftrag angehalten", En: "Paused a standing order"}
					}
				}
			}
			if o.Paused != was.Paused || o.Time != was.Time || o.MonthDay != was.MonthDay || !slices.Equal(o.Days, was.Days) {
				o.At = store.Time(r.now()) // what it would have been due before counts no more
			}
			store.Note(ctx, o.ref(), o.Title)
			err = r.R.DB.Update(ctx, "routine", o.ID, store.Set{"title": o.Title, "task": o.Task, "days": o.Days, "month_day": o.MonthDay, "time": o.Time, "paused": o.Paused, "at": o.At})
			return r.show(ctx, o), err
		})
	type one struct {
		ID int64 `json:"id" jsonschema:"its number, from listRoutines"`
	}
	op.Add(r.R, op.Op{Name: "dropRoutine", Kind: op.Write, Rare: true, Title: words.T{De: "Festen Auftrag gelöscht", En: "Deleted a standing order"}, Does: words.T{De: "Festen Auftrag löschen", En: "Delete a standing order"},
		About: "Ends a standing order of this person. For \"you need not tell me that any more\". To stop it only for a while, pause it with updateRoutine."},
		func(ctx context.Context, in one) (Routine, error) {
			o, err := r.mine(ctx, in.ID)
			if err != nil {
				return Routine{}, err
			}
			store.Note(ctx, o.ref(), o.Title)
			return r.show(ctx, o), r.R.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				if err := r.desk.Drop(ctx, o.ref(), Report); err != nil {
					return err
				}
				if _, err := r.jobs.Drop(ctx, "routine", o.ref()); err != nil {
					return err
				}
				return r.R.DB.Delete(ctx, "routine", o.ID)
			})
		})
	op.Add(r.R, op.Op{Name: "runRoutine", Kind: op.Write, Rare: true, Title: words.T{De: "Festen Auftrag gleich gemacht", En: "Did a standing order right away"}, Does: words.T{De: "Festen Auftrag gleich machen", En: "Do a standing order right away"},
		About: "Carries out a standing order once, now, in the background; what it finds lies on their desk in a few minutes. Its fixed times stay as they are. If they want to know right here, do the task yourself instead."},
		func(ctx context.Context, in one) (Routine, error) {
			o, err := r.mine(ctx, in.ID)
			if err != nil {
				return Routine{}, err
			}
			if !r.AI.Ready() {
				return Routine{}, needsModel()
			}
			if !r.busy(o) {
				if err := r.line(ctx, o, r.now(), true); err != nil {
					return Routine{}, err
				}
				if err := r.clear(ctx, o); err != nil {
					return Routine{}, err
				}
			}
			o, err = r.mine(ctx, in.ID)
			return r.show(ctx, o), err
		})
}

func needsModel() *fault.Fault {
	return fault.New(503, "no-model",
		"Dafür brauche ich ein KI-Modell. | Gerade ist keines verbunden, also würde zur festen Zeit nichts passieren. | Jemand aus der Verwaltung verbindet eines in der Console unter KI.",
		"I need an AI model for this. | None is connected right now, so nothing would happen at the fixed time. | An admin connects one in the console under AI.")
}

// orderer is the person whose standing orders these are. Work that runs by itself makes no more of it.
func orderer(ctx context.Context) (who.Person, error) {
	me := who.From(ctx)
	if me.Sub == "" || me.Via == who.Auto {
		return me, fault.New(403, "person-only",
			"Feste Aufträge gibt ein Mensch. | Hier arbeitet die KI gerade allein. | ",
			"A person gives standing orders. | The AI is working on its own here. | ")
	}
	return me, nil
}

func (r *routines) mine(ctx context.Context, id int64) (order, error) {
	me, err := orderer(ctx)
	if err != nil {
		return order{}, err
	}
	o, err := store.One[order](ctx, r.R.DB, orders+`WHERE r.id=? AND r.sub=?`, id, me.Sub)
	if err != nil {
		return o, fault.Missing("Diesen festen Auftrag", "This standing order").With(err)
	}
	return o, nil
}

// tidy brings what was given into its form, or says what is missing.
func (o *order) tidy() error {
	o.Title, o.Task = strings.TrimSpace(o.Title), strings.TrimSpace(o.Task)
	if o.Task == "" {
		return fault.Bad("Was soll ich dann tun? | Der Auftrag ist noch leer. | Sag es in einem Satz, so wie du es einem Kollegen sagen würdest.", "What should I do then? | The order is still empty. | Say it in one sentence, the way you would tell a colleague.")
	}
	if len([]rune(o.Task)) > 4000 {
		return fault.Bad("Das ist zu viel für einen Auftrag. | Ich nehme höchstens 4.000 Zeichen an. | Kürz ihn oder mach zwei daraus.", "This is too much for one order. | I take at most 4,000 characters. | Shorten it, or make two of it.")
	}
	if o.Title == "" {
		o.Title = o.Task
	}
	o.Title = store.Short(o.Title)
	if o.MonthDay < 0 || o.MonthDay > 31 {
		return fault.Bad("An welchem Tag im Monat? | Es gibt nur den 1. bis 31. | Nimm einen davon. Wo ein Monat kürzer ist, nehme ich seinen letzten Tag.", "On which day of the month? | There are only the 1st to the 31st. | Take one of them. Where a month is shorter I take its last day.")
	}
	days := slices.Clone(o.Days)
	slices.Sort(days)
	days = slices.Compact(days)
	if len(days) > 0 && (days[0] < 1 || days[len(days)-1] > 7) {
		return fault.Bad("An welchen Wochentagen? | Die Woche geht von 1 für Montag bis 7 für Sonntag. | Nimm Tage daraus.", "On which weekdays? | The week goes from 1 for Monday to 7 for Sunday. | Take days from it.")
	}
	if len(days) == 7 {
		days = nil
	}
	if o.MonthDay > 0 && len(days) > 0 {
		return fault.Bad("Nach Wochentagen oder nach dem Tag im Monat? | Beides zusammen kann ich nicht, auch nicht den ersten Montag im Monat. | Nimm eines davon.", "By weekdays or by the day of the month? | I cannot do both together, nor the first Monday of a month. | Take one of them.")
	}
	o.Days = append([]int{}, days...)
	for _, form := range []string{"15:04", "15.04", "15"} {
		if t, err := time.Parse(form, strings.TrimSpace(o.Time)); err == nil {
			o.Time = t.Format("15:04")
			return nil
		}
	}
	return fault.Bad("Um wie viel Uhr? | Die Zeit habe ich nicht verstanden. | Schreib sie so: 08:00.", "At what time? | I did not understand the time. | Write it like this: 08:00.")
}

// busy says whether it is being done, or is about to be.
func (r *routines) busy(o order) bool {
	return o.Job == "running" || o.Job == "waiting" && !store.Parse(o.RunAt).After(r.now())
}

func (r *routines) show(ctx context.Context, o order) Routine {
	out := Routine{ID: o.ID, Title: o.Title, Task: o.Task, Days: o.Days, MonthDay: o.MonthDay, Time: o.Time, Paused: o.Paused, When: o.when(who.From(ctx).Lang), Running: r.busy(o)}
	if !o.Paused {
		out.Next = store.Time(o.next(r.now(), r.jobs.Zone()))
	}
	if o.Job == "waiting" && !out.Running {
		out.Again = o.RunAt
	}
	if o.Talk != 0 {
		out.Last = &Ran{At: o.LastAt, How: "nothing", Talk: o.Talk, Card: o.Card}
		if o.Card != 0 {
			out.Last.How = "said"
		}
		if o.Failed {
			out.Last.How = "failed"
		}
	}
	return out
}

// look finds what is due. The work itself is a job, so the clock goes on.
func (r *routines) look(ctx context.Context) error {
	all, err := store.All[order](ctx, r.R.DB, orders+`WHERE r.paused=0`)
	if err != nil {
		return err
	}
	for _, o := range all {
		slot := o.due(r.now(), r.jobs.Zone())
		if slot.IsZero() {
			continue
		}
		if _, err := r.desk.Person(ctx, o.Sub); err != nil {
			continue // locked or gone: nothing is done in their name
		}
		if err := r.line(ctx, o, slot, false); err != nil {
			return err
		}
	}
	return nil
}

// job is one run: since when it is wanted, and whether the person asked for it themself.
type job struct {
	ID    int64  `json:"id"`
	Since string `json:"since"`
	Asked bool   `json:"asked,omitempty"`
}

// line lines a run up for this slot, once, however often the clock looks.
func (r *routines) line(ctx context.Context, o order, slot time.Time, asked bool) error {
	now := store.Time(r.now())
	err := r.R.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		_, n, err := r.R.DB.Exec(ctx, `INSERT INTO x_routine (id,last_at) VALUES (?,?) ON CONFLICT(id) DO UPDATE SET last_at=excluded.last_at WHERE last_at<?`, o.ID, now, store.Time(slot))
		if err != nil || n == 0 {
			return err
		}
		return r.jobs.Add(ctx, "routine", o.ref(), job{o.ID, now, asked}, r.now())
	})
	r.fresh(0)
	return err
}

// fresh has the pages look again: how a run stands is not in the log, which is what they hear of otherwise.
func (r *routines) fresh(in time.Duration) {
	time.AfterFunc(in, func() { r.R.DB.Tell("routine") })
}

// do carries out one run.
func (r *routines) do(ctx context.Context, in job) error {
	defer r.fresh(200 * time.Millisecond) // once the runner has written down how it ended
	o, err := store.One[order](ctx, r.R.DB, orders+`WHERE r.id=?`, in.ID)
	if errors.Is(err, store.ErrNone) || err == nil && o.Paused && !in.Asked {
		return nil
	}
	if err != nil {
		return err
	}
	since := store.Parse(in.Since)
	if r.now().Sub(since) > tooLate {
		return nil // the app was away in between
	}
	me, err := r.desk.Person(ctx, o.Sub)
	if f := (*fault.Fault)(nil); errors.As(err, &f) && f.Status == 404 {
		return nil
	}
	if err != nil {
		return err
	}
	me.Via, me.Lang = who.Auto, cmp.Or(me.Lang, who.From(ctx).Lang)
	ctx = who.With(ctx, me)
	talk, err := r.open(ctx, o, in.Since)
	if err != nil {
		return err
	}

	under, stop := context.WithCancel(desk.InTalk(ctx, talk))
	defer stop()
	here := &run{stop}
	r.mu.Lock()
	r.running[talk] = here
	r.mu.Unlock()
	said := ""
	err = fault.Safely(func() (err error) { said, err = r.work(under, o, talk, me); return err })
	r.mu.Lock()
	mine := r.running[talk] == here
	if mine {
		delete(r.running, talk)
	}
	r.mu.Unlock()
	if mine {
		defer r.tell(me, talk, "done", nil)
	}

	switch {
	case ctx.Err() != nil:
		return ctx.Err() // the app stops; after the restart it goes on from here
	case under.Err() != nil:
		return nil // the person stopped it, or went on in the talk themself
	case err == nil && said == "":
		if err := r.clear(ctx, o); err != nil {
			return err
		}
	case err == nil:
		err = r.report(ctx, o, talk, said, false)
	default:
		f := fault.Of(err)
		slog.Warn("standing order", "routine", o.ID, "error", err)
		if f.Code != "too-long" { // that one is no failure: it goes on with a word of theirs
			for _, d := range retries {
				if t := since.Add(d); t.After(r.now().Add(time.Minute)) {
					return jobs.Again{At: t}
				}
			}
		}
		s := f.Tell(me.Lang, me.Admin)
		if err := r.keep(ctx, talk, body{Msg: ai.Msg{Role: "note"}, Fault: &s}); err != nil {
			return err
		}
		if err = r.report(ctx, o, talk, sorry(f, me.Lang), f.Code != "too-long"); err != nil {
			return err
		}
	}
	if err != nil {
		return err
	}
	return r.sweep(ctx, o, talk)
}

// open is the talk of this run: a new one, or the one a try before left off in, so nothing is done twice.
func (r *routines) open(ctx context.Context, o order, since string) (talk int64, err error) {
	if o.Talk != 0 {
		at, err := store.One[string](ctx, r.R.DB, `SELECT at FROM kit_talk WHERE id=?`, o.Talk)
		if err == nil && at >= since {
			return o.Talk, nil
		}
		if err != nil && !errors.Is(err, store.ErrNone) {
			return 0, err
		}
	}
	err = r.R.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		var err error
		now := store.Time(r.now())
		if talk, err = r.R.DB.Insert(ctx, "kit_talk", store.Set{"sub": o.Sub, "title": o.Title, "ref": o.ref(), "at": now, "last_at": now}); err != nil {
			return err
		}
		if _, _, err = r.R.DB.Exec(ctx, `UPDATE x_routine SET talk=? WHERE id=?`, talk, o.ID); err != nil {
			return err
		}
		return r.keep(ctx, talk, body{Msg: ai.Msg{Role: "user", Text: o.Task}})
	})
	return talk, err
}

var errNothing = errors.New("nothing to say")

// work lets the agent do it and answers what it says to the person; "" where there is nothing to say.
func (r *routines) work(ctx context.Context, o order, talk int64, me who.Person) (string, error) {
	past, err := r.kept(ctx, talk)
	if err != nil {
		return "", err
	}
	if end := past[len(past)-1].Body; end.Role == "assistant" && len(end.Calls) == 0 && end.Text != "" {
		return end.Text, nil // it was done, only the card is missing
	}
	other := r.others(ctx)
	brief, err := r.brief(ctx, o, talk, me, other)
	if err != nil {
		return "", err
	}
	msgs := []ai.Msg{{Role: "system", Text: r.system(ctx, me, theirs) + brief}}
	for _, k := range past {
		if k.Role != "note" {
			msgs = append(msgs, k.Body.Msg)
		}
	}
	not := []string{"addRoutine", "updateRoutine", "dropRoutine", "runRoutine", yes}
	tools := slices.DeleteFunc(r.tools(ctx, nil), func(t ai.Tool) bool { return slices.Contains(not, t.Name) })
	if t := r.more(ctx, not...); t != nil {
		tools = append(tools, *t)
	}
	if other.tool != nil {
		tools = append(tools, *other.tool)
	}
	tools = append(tools, ai.Tool{Name: nothingNew,
		About: "Ends this without a card, because there is nothing worth the person's time. The last thing you do, alone.",
		Schema: map[string]any{"type": "object", "required": []string{"looked"}, "additionalProperties": false, "properties": map[string]any{
			"looked": map[string]any{"type": "string", "description": "one sentence for them, should they ask: what you looked at and how it stands"},
		}}})
	said := ""
	err = r.loop(ctx, work{what: "routine", msgs: forgetThoughts(whole(msgs), false), tools: tools, others: other, rounds: rounds,
		on:    func(s string) { r.tell(me, talk, "text", map[string]any{"text": s}) },
		again: func() { r.tell(me, talk, "again", map[string]any{"text": ""}) },
		keep: func(b body) error {
			if b.Role == "assistant" && len(b.Calls) == 1 && b.Calls[0].Name == nothingNew {
				var in struct{ Looked string }
				_ = json.Unmarshal(b.Calls[0].Args, &in)
				text := strings.TrimSpace(words.T{De: "Nichts Neues. ", En: "Nothing new. "}.In(me.Lang) + strings.TrimSpace(in.Looked))
				return errors.Join(errNothing, r.keep(ctx, talk, body{Msg: ai.Msg{Role: "assistant", Text: text}}))
			}
			if len(b.Steps) > 0 {
				if b.Steps[0].Op == nothingNew { // called beside others: it says so again on its own
					b.Steps = nil
				} else {
					r.tell(me, talk, "step", map[string]any{"steps": b.Steps, "cards": b.Cards})
				}
			}
			if b.Role == "assistant" && len(b.Calls) == 0 {
				said = strings.TrimSpace(b.Text)
			}
			return r.keep(ctx, talk, b)
		}})
	if errors.Is(err, errNothing) || err == nil && silent(said) {
		return "", nil
	}
	return said, err
}

// silent: some models write that there is nothing where they should call the tool for it.
func silent(s string) bool {
	s = strings.ToLower(strings.TrimFunc(s, func(r rune) bool { return !unicode.IsLetter(r) }))
	return slices.Contains([]string{strings.ToLower(nothingNew), "nichts neues", "nichts zu berichten", "es gibt nichts neues", "nothing new", "nothing to report", "there is nothing new"}, s)
}

func (r *routines) brief(ctx context.Context, o order, talk int64, me who.Person, other others) (string, error) {
	before, err := store.All[desk.Proposal](ctx, r.R.DB, `SELECT why, at FROM proposal WHERE ref=? AND kind=? AND talk<>? AND NOT json_extract(input,'$.failed') ORDER BY id DESC LIMIT 1`, o.ref(), Report, talk)
	if err != nil {
		return "", err
	}
	var more strings.Builder
	for _, p := range before {
		text := []rune(p.Why)
		if len(text) > 1500 {
			text = append(text[:1500:1500], '…')
		}
		fmt.Fprintf(&more, "- What you told them last, on %s, so that you can say what has changed:\n<before>\n%s\n</before>\n", store.Parse(p.At).In(r.jobs.Zone()).Format("Monday, 2 January 2006"), string(text))
	}
	if len(other.missing) > 0 && !other.away {
		more.WriteString("- " + strings.TrimSpace(other.lacking()) + "\n")
	}
	if other.away {
		more.WriteString("- You cannot look into the company's other apps right now: they do not answer, or " + cmp.Or(me.Name, "the person") + " has not been signed in for some time. If the order needs one of them, say so in one sentence, and that opening this app once is enough for the next time.\n")
	}
	return "\n" + strings.NewReplacer("{{person}}", cmp.Or(me.Name, "The person"), "{{when}}", o.when("en"), "{{more}}", more.String()).Replace(routineBrief), nil
}

// report lays what was found on the person's desk. An older one nobody has read makes room for it.
func (r *routines) report(ctx context.Context, o order, talk int64, text string, failed bool) error {
	in, _ := json.Marshal(map[string]any{"when": o.when(who.From(ctx).Lang), "failed": failed})
	ctx = store.Begin(ctx, &store.Act{Op: Report, Title: words.T{De: "Festen Auftrag erledigt", En: "Did a standing order"}})
	if failed {
		store.Current(ctx).Title = words.T{De: "Festen Auftrag nicht geschafft", En: "Did not manage a standing order"}
	}
	store.Note(ctx, o.ref(), o.Title)
	_, err := r.desk.Propose(ctx, desk.Proposal{Kind: Report, Input: in, Title: o.Title, Why: text, For: o.Sub, Talk: talk, Ref: o.ref(), Rank: reportRank})
	return err
}

// clear takes away the card that says it did not work: since then it did, or is tried anew.
func (r *routines) clear(ctx context.Context, o order) error {
	ctx = store.Begin(ctx, &store.Act{Op: "-"}) // nothing anyone did
	_, _, err := r.R.DB.Exec(ctx, `UPDATE proposal SET state='gone', decided_at=? WHERE state='open' AND ref=? AND kind=? AND json_extract(input,'$.failed')`, store.Now(), o.ref(), Report)
	return err
}

// sorry says that it did not work, once no further try helps.
func sorry(f *fault.Fault, lang string) string {
	s := f.Say(lang)
	if f.Code == "too-long" {
		return s.Error + " " + s.Detail + " " + s.Next
	}
	why, _, _ := strings.Cut(s.Detail, ". ")
	out := []string{words.T{De: "Das habe ich diesmal nicht geschafft, auch nach mehreren Versuchen nicht.", En: "I did not manage this time, not even after several tries."}.In(lang), s.Error, strings.TrimSuffix(why, ".") + "."}
	switch f.Code {
	case "no-model", "model-unpaid", "model-locked", "model-refuses", "model-unfit": // someone can do something about it
		out = append(out, s.Next)
	}
	return strings.Join(append(out, words.T{De: "Beim nächsten Mal versuche ich es von selbst wieder.", En: "Next time I try again by myself."}.In(lang)), " ")
}

// sweep takes away the talks of earlier runs in which nobody asked on, so that they do not bury the
// person's own. What was found stays on its card.
func (r *routines) sweep(ctx context.Context, o order, talk int64) error {
	return r.R.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
		old, err := store.All[int64](ctx, r.R.DB, `SELECT t.id FROM kit_talk t WHERE t.ref=? AND t.sub=? AND t.id<?
			AND (SELECT count(*) FROM kit_turn WHERE talk=t.id AND role='user')<2
			AND NOT EXISTS (SELECT 1 FROM proposal WHERE talk=t.id AND state IN ('open','later','timed','failed'))`, o.ref(), o.Sub, talk)
		if err != nil {
			return err
		}
		for _, id := range old {
			for _, q := range []string{`DELETE FROM kit_turn WHERE talk=?`, `DELETE FROM kit_talk WHERE id=?`} {
				if _, err := tx.ExecContext(ctx, q, id); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
