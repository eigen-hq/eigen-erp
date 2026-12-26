package books

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-kit/cell"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// The hours people book in the cell's app for working time come here by themselves: when somebody looks at
// projects or at today, and every morning before the invoices of a month are written. A page shows what is
// there and gets the rest a moment later; an AI reads only once, so its answer waits for them.

const (
	freshFor = 30 * time.Second // nobody books faster than that, and a page reads again with every change
	aiWaits  = 5 * time.Second
	atOnce   = 4
)

type glance struct {
	project int64
	sub     string
}

// fresh fetches the hours of these projects, as the person who looks, unless they looked a moment ago.
func (b *Books) fresh(ctx context.Context, ids ...int64) {
	me := who.From(ctx)
	// Who only looks fetches nothing: the hours would be kept as the other app shows them to them.
	if b.Cell.Tools == "" || me.Sub == "" || !b.Keeps(ctx) {
		return
	}
	b.looksMu.Lock()
	if b.looks == nil {
		b.looks = map[glance]time.Time{}
	}
	for l, at := range b.looks {
		if time.Since(at) > freshFor {
			delete(b.looks, l)
		}
	}
	ids = slices.DeleteFunc(slices.Clone(ids), func(id int64) bool {
		_, lately := b.looks[glance{id, me.Sub}]
		return lately
	})
	for _, id := range ids {
		b.looks[glance{id, me.Sub}] = time.Now()
	}
	b.looksMu.Unlock()
	if len(ids) == 0 {
		return
	}
	wait := byAI(ctx)
	limit := time.Minute
	if wait {
		limit = aiWaits
	}
	// Whoever hangs up does not stop it, and the log says that a rule did it. The token an assistant came with
	// goes along: its person may never have signed in here.
	ctx, stop := context.WithTimeout(who.With(context.WithoutCancel(ctx), who.Person{Sub: me.Sub, Via: who.Rule}), limit)
	fetch := func() {
		defer stop()
		if b.syncProject(ctx, ids[0]) != nil {
			return // there is no such app, or it is away
		}
		var all sync.WaitGroup
		turn := make(chan struct{}, atOnce)
		for _, id := range ids[1:] {
			turn <- struct{}{}
			all.Go(func() { defer func() { <-turn }(); _ = b.syncProject(ctx, id) })
		}
		all.Wait()
	}
	if wait {
		fetch()
	} else {
		go fetch()
	}
}

func (b *Books) openProjects(ctx context.Context) ([]int64, error) {
	if b.Cell.Tools == "" {
		return nil, nil
	}
	return store.All[int64](ctx, b.DB, `SELECT id FROM project WHERE state='open' ORDER BY id DESC LIMIT 200`)
}

// freshAll is fresh for every open project.
func (b *Books) freshAll(ctx context.Context) {
	if ids, err := b.openProjects(ctx); err == nil {
		b.fresh(ctx, ids...)
	}
}

// fetchHours fetches them without anybody looking, as those who lead a project: the app shows its hours to
// them. Whoever has not signed in here for long cannot be asked for, then the next one is.
func (b *Books) fetchHours(ctx context.Context) error {
	ids, err := b.openProjects(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		subs, err := store.All[string](ctx, b.DB, `SELECT k.sub FROM project p, json_each(p.managers) m JOIN kit_person k ON k.username=m.value AND k.active WHERE p.id=?`, id)
		if err != nil {
			return err
		}
		for _, sub := range subs {
			if b.syncProject(who.With(ctx, who.Person{Sub: sub, Via: who.Rule}), id) == nil {
				break
			}
		}
	}
	return nil
}

// hoursApp is the app people book their time in, as far as this person may use it. Empty: they book here.
func (b *Books) hoursApp(ctx context.Context) string {
	if b.Cell.Tools == "" || who.From(ctx).Sub == "" {
		return ""
	}
	ctx, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	t, err := b.tool(ctx, "listProjectTime")
	if err != nil {
		return ""
	}
	return appOf(t)
}

// The cell's app for working time is reached through its tools, whichever app it is. It offers
// keepProject, listProjectTime and markTimeBilled; without one, time is booked here.

const ourName = "erp"

// use calls another app's tool, named as it is there, and says which app that was. cell.ErrOff: the cell has no such app.
func (b *Books) use(ctx context.Context, name string, in, out any) (string, error) {
	t, err := b.tool(ctx, name)
	if err == nil {
		err = b.Cell.Use(ctx, t, in, out)
	}
	if err != nil {
		if !errors.Is(err, cell.ErrOff) && !errors.Is(err, errAway) {
			slog.Warn("other app", "tool", name, "error", err)
		}
		return "", err
	}
	return appOf(t), nil
}

// appOf is the app a tool belongs to: they are named <app>_<tool>.
func appOf(tool string) string { a, _, _ := strings.Cut(tool, "_"); return a }

func (b *Books) tellProject(ctx context.Context, id int64) {
	p, err := b.project(ctx, id)
	if err != nil {
		return
	}
	customer := ""
	if x, err := b.partner(ctx, p.Partner); err == nil {
		customer = x.Name
	}
	// An activity's name is its id too: what was booked keeps the name it was booked under.
	type activity struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	does := []activity{}
	for _, a := range p.Activities {
		does = append(does, activity{a, a})
	}
	b.use(ctx, "keepProject", map[string]any{"source": ourName, "externalId": itoa(int(p.ID)), "number": p.Number, "name": p.Name, "customer": customer, "billable": p.Billing != "none",
		"open": p.State == "open", "activities": does, "managers": p.Managers, "url": b.Config.URL + "/projects/" + itoa(int(p.ID))}, nil) //nolint:errcheck // use has written it down, and the next look at the project tries again
}

// syncProject fetches the time booked on a project elsewhere. cell.ErrOff: there is no such app. errAway: it
// cannot be asked right now.
func (b *Books) syncProject(ctx context.Context, id int64) error {
	var out struct {
		Entries []struct {
			ID     string `json:"id"`
			Person struct {
				Username, Name string
			} `json:"person"`
			Date     string `json:"date"`
			Minutes  int    `json:"minutes"`
			Activity string `json:"activity"`
			Note     string `json:"note"`
			Billable bool   `json:"billable"`
			State    string `json:"state"`
		} `json:"entries"`
	}
	from := b.Today().AddDate(-1, 0, 0).Format(time.DateOnly)
	source, err := b.use(ctx, "listProjectTime", map[string]any{"source": ourName, "externalId": itoa(int(id)), "from": from, "to": b.Today().Plus(1).String(), "state": "all"}, &out)
	if errors.Is(err, cell.ErrOff) || errors.Is(err, errAway) {
		return err
	}
	if fault.Of(err).Code == "not-yours" {
		return nil // the hours are not for this person, and those here stay as they are
	}
	if err != nil { // most likely it does not know the project yet, such as when that app came later
		b.tellProject(ctx, id)
		return nil
	}
	ids := make([]string, 0, len(out.Entries))
	for _, t := range out.Entries {
		ids = append(ids, t.ID)
	}
	named, _ := json.Marshal(ids)
	have, err := store.All[Worked](ctx, b.DB, workedCols+`WHERE source=?1 AND external<>'' AND (project=?2 AND day>=?3 OR external IN (SELECT value FROM json_each(?4)))`, source, id, from, string(named))
	if err != nil {
		slog.Error("time", "project", id, "error", err)
		return nil
	}
	// What is billed stays as it was billed, and what did not change leaves nothing in the log.
	here := map[string]Worked{}
	for _, w := range have {
		here[w.External] = w
	}
	var write []Worked
	for _, t := range out.Entries {
		w := Worked{Project: id, Person: t.Person.Name, Day: t.Date, Minutes: t.Minutes, Activity: t.Activity, Note: t.Note, Billable: t.Billable, Source: source, External: t.ID, Approved: t.State == "approved"}
		was, known := here[t.ID]
		delete(here, t.ID)
		w.ID, w.Sub, w.Document, w.At = was.ID, was.Sub, was.Document, was.At
		if !known || was.Document == 0 && w != was {
			write = append(write, w)
		}
	}
	maps.DeleteFunc(here, func(_ string, w Worked) bool { return w.Document != 0 || w.Project != id })
	if len(write)+len(here) == 0 {
		return nil
	}
	ctx = store.Begin(ctx, &store.Act{Op: "fetchTime", Title: text("Zeiten abgeholt", "Fetched time"), Lasting: "Die Stunden stehen in eurer Zeiterfassung und kämen gleich wieder."})
	if p, err := b.project(ctx, id); err == nil {
		store.Note(ctx, ref("project", id), p.Name)
	}
	err = b.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
		for _, w := range write { // somebody else may have fetched or billed the same in this moment
			if _, err := tx.ExecContext(ctx, `INSERT INTO worked (project, sub, person, day, minutes, activity, note, billable, source, external, approved, at) VALUES (?,'',?,?,?,?,?,?,?,?,?,?)
				ON CONFLICT(source, external) WHERE external<>'' DO UPDATE SET project=excluded.project, person=excluded.person, day=excluded.day, minutes=excluded.minutes, activity=excluded.activity, note=excluded.note, billable=excluded.billable, approved=excluded.approved
				WHERE document IS NULL`, id, w.Person, w.Day, w.Minutes, w.Activity, w.Note, w.Billable, source, w.External, w.Approved, b.stamp()); err != nil {
				return err
			}
		}
		for _, w := range here {
			if _, err := tx.ExecContext(ctx, `DELETE FROM worked WHERE id=? AND document IS NULL`, w.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		slog.Error("time", "project", id, "error", err)
	}
	return nil
}

type markJob struct {
	Sub    string   `json:"sub"`
	IDs    []string `json:"ids"`
	Number string   `json:"number"`
	URL    string   `json:"url"`
	Back   bool     `json:"back"`
}

// billed tells the app the time came from that it is on an invoice now, unbilled that it is free again.
func (b *Books) billed(ctx context.Context, doc int64) error   { return b.markTime(ctx, doc, false) }
func (b *Books) unbilled(ctx context.Context, doc int64) error { return b.markTime(ctx, doc, true) }

func (b *Books) markTime(ctx context.Context, doc int64, back bool) error {
	ids, err := store.All[string](ctx, b.DB, `SELECT external FROM worked WHERE document=? AND external<>''`, doc)
	if err != nil || len(ids) == 0 {
		return err
	}
	d, err := b.document(ctx, doc)
	if err != nil {
		return err
	}
	if me := who.From(ctx); me.Via == who.Assistant && me.Sub != "" {
		// Its person may never have signed in here, so what runs later finds no way in. With the token of this call
		// there is one for some minutes. That takes a moment, never longer: the paper waits for it.
		short, stop := context.WithTimeout(ctx, 2*time.Second)
		if _, err := b.Cell.For(short, me.Sub, "", b.Cell.ToolsScope); err != nil {
			slog.Info("no token for later", "error", err)
		}
		stop()
	}
	return b.Jobs.Add(ctx, "mark", itoa(int(doc)), markJob{who.From(ctx).Sub, ids, d.Number, b.Config.URL + "/income/" + itoa(int(doc)), back}, b.Now())
}
