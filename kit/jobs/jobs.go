// Package jobs is the app's work in the background. A job is a row: it
// survives a restart, waits for its time, and tries again when it fails.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// Runner runs the jobs of one app.
type Runner struct {
	db    *store.DB
	kinds map[string]kind
	clock []clocked
	wake  chan struct{}
	// Lang is the company's language, for what jobs write.
	Lang func() string
	// Zone is the company's time zone, for work at an hour of the day.
	Zone func() *time.Location
	busy sync.WaitGroup
	// rounds is how many the clock set off are under way, looked whether it had its first look: for Idle.
	rounds atomic.Int32
	looked atomic.Bool
	// grace is how long a job under way may go on once the program is asked to end.
	grace time.Duration
}

type kind struct {
	run   func(ctx context.Context, payload json.RawMessage) error
	tries int
	slots chan struct{}
}

type clocked struct {
	name string
	next func(last time.Time) time.Time
	run  func(ctx context.Context) error
	// soon: a new app does it right away. What belongs to an hour of the day waits for that hour.
	soon bool
}

func New(db *store.DB) *Runner {
	return &Runner{db: db, kinds: map[string]kind{}, wake: make(chan struct{}, 1), Lang: func() string { return "en" }, Zone: func() *time.Location { return time.UTC }, grace: 6 * time.Second}
}

// Handle says what runs a kind of job: at most slots at once, tries attempts.
func Handle[T any](r *Runner, name string, slots, tries int, f func(ctx context.Context, in T) error) {
	r.kinds[name] = kind{tries: tries, slots: make(chan struct{}, slots), run: func(ctx context.Context, raw json.RawMessage) error {
		var in T
		if err := json.Unmarshal(raw, &in); err != nil {
			return fmt.Errorf("the job's payload: %w", err)
		}
		return f(ctx, in)
	}}
}

// Add lines a job up for at (the zero time: now). While one with the same
// kind and key still waits, this one takes its place: the newest payload,
// the earlier time.
func (r *Runner) Add(ctx context.Context, name, key string, payload any, at time.Time) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if at.IsZero() {
		at = time.Now()
	}
	_, _, err = r.db.Exec(ctx, `INSERT INTO kit_job (kind,key,payload,run_at,at) VALUES (?,?,?,?,?)
		ON CONFLICT(kind,key) WHERE state='waiting' DO UPDATE SET payload=excluded.payload, run_at=min(run_at, excluded.run_at)`, name, key, string(raw), store.Time(at), store.Now())
	time.AfterFunc(30*time.Millisecond, r.Poke) // once the write it may be part of is through
	return err
}

// Drop takes a waiting job back.
func (r *Runner) Drop(ctx context.Context, name, key string) (bool, error) {
	_, n, err := r.db.Exec(ctx, `DELETE FROM kit_job WHERE kind=? AND key=? AND state='waiting'`, name, key)
	return n > 0, err
}

// Back takes up at once what waits because of one of these faults, by their codes: what they were about is over.
func (r *Runner) Back(ctx context.Context, codes ...string) error {
	raw, err := json.Marshal(codes)
	if err != nil {
		return err
	}
	_, n, err := r.db.Exec(ctx, `UPDATE kit_job SET run_at=?1 WHERE state='waiting' AND run_at>?1 AND error IN (SELECT value FROM json_each(?2))`, store.Now(), string(raw))
	if n > 0 {
		r.Poke()
	}
	return err
}

// Poke makes the runner look now.
func (r *Runner) Poke() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// Every runs f each time d has passed, also across restarts.
func (r *Runner) Every(name string, d time.Duration, f func(ctx context.Context) error) {
	r.clock = append(r.clock, clocked{name, func(last time.Time) time.Time { return last.Add(d) }, f, true})
}

// Daily runs f once a day from this hour on, in the company's time zone. day limits it to a weekday, -1: every day.
func (r *Runner) Daily(name string, hour int, day time.Weekday, f func(ctx context.Context) error) {
	r.clock = append(r.clock, clocked{name, func(last time.Time) time.Time {
		l := last.In(r.Zone())
		t := time.Date(l.Year(), l.Month(), l.Day(), hour, 0, 0, 0, r.Zone())
		for !t.After(last) || (day >= 0 && t.Weekday() != day) {
			t = t.AddDate(0, 0, 1)
		}
		return t
	}, f, false})
}

type row struct {
	ID      int64  `json:"id"`
	Kind    string `json:"kind"`
	Key     string `json:"key"`
	Payload string `json:"payload"`
	Tries   int    `json:"tries"`
	At      string `json:"at"`
}

// Run works until the context ends. A job under way has a few seconds more to come to its end: a mail that is
// handed over is also noted as gone, and goes out once. What takes longer is done again after the next start.
func (r *Runner) Run(ctx context.Context) error {
	if err := r.resume(ctx); err != nil {
		return err
	}
	work, stop := context.WithCancel(context.WithoutCancel(ctx))
	defer stop()
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		r.due(ctx)
		if ctx.Err() == nil {
			if err := r.start(work); err != nil {
				slog.Error("jobs", "error", err)
			}
		}
		r.looked.Store(true)
		select {
		case <-ctx.Done():
			ended := make(chan struct{})
			go func() { r.busy.Wait(); close(ended) }()
			select {
			case <-ended:
				return nil
			case <-time.After(r.grace):
			}
			stop()
			// Stopped on purpose: no fault of what is under way, also where it does not end in time.
			_, _, err := r.db.Exec(context.WithoutCancel(ctx), `UPDATE OR REPLACE kit_job SET state='waiting', tries=tries-1 WHERE state='running'`)
			<-ended
			return err
		case <-tick.C:
		case <-r.wake:
		}
	}
}

// resume takes up what was under way when the program ended without being asked to. The job may be the
// cause, such as a file that takes all the memory: it gets a few more tries, further and further apart.
func (r *Runner) resume(ctx context.Context) error {
	cut, err := store.All[row](ctx, r.db, `SELECT id, kind, key, payload, tries, at FROM kit_job WHERE state='running'`)
	if err != nil {
		return err
	}
	for _, j := range cut {
		if j.Tries >= max(r.kinds[j.Kind].tries, 3) {
			slog.Error("job given up", "kind", j.Kind, "key", j.Key, "error", cutOff)
			_, _, err = r.db.Exec(ctx, `UPDATE kit_job SET state='failed', error=? WHERE id=?`, cutOff, j.ID)
		} else {
			at := time.Now()
			if j.Tries > 1 {
				at = at.Add(wait(j.Tries - 1))
			}
			_, _, err = r.db.Exec(ctx, `UPDATE OR REPLACE kit_job SET state='waiting', run_at=? WHERE id=?`, store.Time(at), j.ID)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

const cutOff = "the program ended each time while it did this"

// wait is how long after so many tries the next one comes.
func wait(tries int) time.Duration { return time.Duration(1<<min(tries, 6)) * 30 * time.Second }

func (r *Runner) ctx(ctx context.Context) context.Context {
	return who.With(ctx, who.App(who.Rule, r.Lang()))
}

func (r *Runner) due(ctx context.Context) {
	now := time.Now()
	for _, c := range r.clock {
		key := "clock." + c.name
		last := store.Parse(r.db.Setting(ctx, key, ""))
		if last.IsZero() {
			if !c.soon { // the first look starts the clock
				_ = r.db.SetSetting(ctx, key, store.Now())
				continue
			}
		} else if c.next(last).After(now) {
			continue
		}
		if err := r.db.SetSetting(ctx, key, store.Now()); err != nil {
			continue
		}
		r.busy.Add(1)
		r.rounds.Add(1)
		go func() {
			defer r.busy.Done()
			defer r.rounds.Add(-1)
			if err := fault.Safely(func() error { return c.run(r.ctx(ctx)) }); err != nil && ctx.Err() == nil {
				slog.Error("clock", "name", c.name, "error", err)
			}
		}()
	}
}

// start begins what is due, as far as each kind has a free slot. It asks kind by kind: a thousand mails to
// read never hold up the one to send. A job of a kind nobody handles waits for the release that knows it.
func (r *Runner) start(ctx context.Context) error {
	for name, k := range r.kinds {
		free := cap(k.slots) - len(k.slots)
		if free == 0 {
			continue
		}
		jobs, err := store.All[row](ctx, r.db, `SELECT id, kind, key, payload, tries, at FROM kit_job WHERE state='waiting' AND kind=? AND run_at<=? ORDER BY run_at LIMIT ?`, name, store.Now(), free)
		if err != nil {
			return err
		}
		for _, j := range jobs {
			if _, _, err := r.db.Exec(ctx, `UPDATE kit_job SET state='running', tries=tries+1 WHERE id=?`, j.ID); err != nil {
				return err
			}
			k.slots <- struct{}{} // free: only start takes one
			r.busy.Add(1)
			go func() {
				defer r.busy.Done()
				defer r.Poke()
				defer func() { <-k.slots }()
				r.finish(ctx, j, k, fault.Safely(func() error { return k.run(r.ctx(ctx), json.RawMessage(j.Payload)) }))
			}()
		}
	}
	return nil
}

// Again ends a run that should come back later without counting as a failure.
type Again struct{ At time.Time }

func (a Again) Error() string { return "again at " + store.Time(a.At) }

// patience is how long a job waits for somebody else, such as a model that answers again.
const patience = 14 * 24 * time.Hour

func (r *Runner) finish(ctx context.Context, j row, k kind, err error) {
	keep := context.WithoutCancel(ctx)
	var again Again
	var f *fault.Fault
	waits := ""
	if !errors.As(err, &again) && errors.As(err, &f) && f.Wait > 0 && time.Since(store.Parse(j.At)) < patience {
		slog.Info("job waits", "kind", j.Kind, "key", j.Key, "for", f.Wait.String(), "error", err)
		again.At, waits = time.Now().Add(f.Wait), f.Code
	}
	switch {
	case err == nil:
		_, _, err = r.db.Exec(keep, `DELETE FROM kit_job WHERE id=?`, j.ID)
	case ctx.Err() != nil:
		_, _, err = r.db.Exec(keep, `UPDATE OR REPLACE kit_job SET state='waiting', tries=tries-1 WHERE id=? AND state='running'`, j.ID) // unless Run did it
	case !again.At.IsZero():
		_, _, err = r.db.Exec(keep, `UPDATE OR REPLACE kit_job SET state='waiting', tries=tries-1, error=?, run_at=? WHERE id=?`, waits, store.Time(again.At), j.ID)
	case j.Tries+1 >= k.tries:
		slog.Error("job given up", "kind", j.Kind, "key", j.Key, "error", err)
		_, _, err = r.db.Exec(keep, `UPDATE kit_job SET state='failed', error=? WHERE id=?`, err.Error(), j.ID)
	default:
		slog.Warn("job tries again", "kind", j.Kind, "key", j.Key, "error", err)
		_, _, err = r.db.Exec(keep, `UPDATE OR REPLACE kit_job SET state='waiting', error=?, run_at=? WHERE id=?`, err.Error(), store.Time(time.Now().Add(wait(j.Tries))), j.ID)
	}
	if err != nil {
		slog.Error("job", "kind", j.Kind, "error", err)
	}
}

// Idle waits until nothing is due or under way, neither a job nor what the clock set off: for tests, which
// run Run beside it. The clock's first look falls into the first moments of an app, so a test that did not
// wait for it found things changed under its hands on a slow computer.
func (r *Runner) Idle(ctx context.Context) error {
	for {
		still := r.looked.Load() && r.rounds.Load() == 0 // asked first: a round may leave a job behind
		n, err := store.One[int](ctx, r.db, `SELECT count(*) FROM kit_job WHERE state='running' OR (state='waiting' AND run_at<=?)`, store.Now())
		if err != nil || n == 0 && still {
			return err
		}
		r.Poke()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}
