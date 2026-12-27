package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
)

// A job that waits for somebody else comes back and is not given up; one that fails by itself is.
func TestWaiting(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := New(db)
	var fails error
	Handle(r, "read", 1, 2, func(context.Context, json.RawMessage) error { return fails })
	run := func(err error, days int) (state string, tries int, wait time.Duration) {
		t.Helper()
		fails = err
		if _, _, err := db.Exec(ctx, `DELETE FROM kit_job`); err != nil {
			t.Fatal(err)
		}
		if err := r.Add(ctx, "read", "1", 1, time.Time{}); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			if _, _, err := db.Exec(ctx, `UPDATE kit_job SET run_at=?, at=? WHERE state='waiting'`, store.Now(), store.Time(time.Now().AddDate(0, 0, -days))); err != nil {
				t.Fatal(err)
			}
			if err := r.start(ctx); err != nil {
				t.Fatal(err)
			}
			r.busy.Wait()
		}
		j, err := store.One[struct {
			State string `json:"state"`
			Tries int    `json:"tries"`
			RunAt string `json:"run_at"`
		}](ctx, db, `SELECT state, tries, run_at FROM kit_job`)
		if err != nil {
			t.Fatal(err)
		}
		return j.State, j.Tries, time.Until(store.Parse(j.RunAt)).Round(time.Minute)
	}
	away := fault.New(502, "model-refuses", "a | b | c", "a | b | c").With(errors.New("400")).After(time.Hour)
	if s, n, w := run(away, 0); s != "waiting" || n != 0 || w != time.Hour {
		t.Errorf("waits for somebody else: %s after %d tries, in %s", s, n, w)
	}
	if err := r.Back(ctx, "model-locked"); err != nil {
		t.Fatal(err)
	}
	due := func() (n int) {
		n, err := store.One[int](ctx, db, `SELECT count(*) FROM kit_job WHERE state='waiting' AND run_at<=?`, store.Now())
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if due() != 0 {
		t.Error("it comes back because of somebody else's trouble")
	}
	if err := r.Back(ctx, "model-locked", "model-refuses"); err != nil || due() != 1 {
		t.Error("what it waited for is there, and it still waits", err)
	}
	if s, _, _ := run(away, 20); s != "failed" {
		t.Errorf("nobody helped for weeks: %s", s)
	}
	if s, n, _ := run(errors.New("broken"), 0); s != "failed" || n != 2 {
		t.Errorf("fails by itself: %s after %d tries", s, n)
	}
}

// A job that ends the program is not done again for ever, and one that was only stopped is not to blame.
func TestCutOff(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	db, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i, tries := range []int{1, 2, 3} {
		if _, _, err := db.Exec(ctx, `INSERT INTO kit_job (kind,key,run_at,tries,state,at) VALUES ('read',?,?,?,'running',?)`, i, store.Now(), tries, store.Now()); err != nil {
			t.Fatal(err)
		}
	}
	r, began := New(db), make(chan struct{})
	r.grace = 20 * time.Millisecond
	Handle(r, "read", 1, 2, func(ctx context.Context, _ json.RawMessage) error { close(began); <-ctx.Done(); return ctx.Err() })
	done := make(chan error)
	go func() { done <- r.Run(ctx) }()
	<-began
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	type job struct {
		State string `json:"state"`
		Tries int    `json:"tries"`
		RunAt string `json:"run_at"`
	}
	all, err := store.All[job](t.Context(), db, `SELECT state, tries, run_at FROM kit_job ORDER BY id`)
	if err != nil || len(all) != 3 {
		t.Fatal(all, err)
	}
	if j := all[0]; j.State != "waiting" || j.Tries != 1 {
		t.Errorf("done again at once, then stopped on purpose: %+v", j)
	}
	if j := all[1]; j.State != "waiting" || time.Until(store.Parse(j.RunAt)) < 30*time.Second {
		t.Errorf("cut off twice, it waits a little: %+v", j)
	}
	if j := all[2]; j.State != "failed" {
		t.Errorf("cut off three times: %+v", j)
	}
}

// The program is asked to end while a mail leaves: it is still noted as gone, and goes out once.
func TestEndingLetsAJobEnd(t *testing.T) {
	ctx, end := context.WithCancel(t.Context())
	db, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := New(db)
	Handle(r, "send", 1, 2, func(ctx context.Context, _ json.RawMessage) error {
		end()
		time.Sleep(50 * time.Millisecond) // the mail server takes it
		return db.SetSetting(ctx, "sent", "1")
	})
	if err := r.Add(ctx, "send", "1", 1, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if err := r.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if n, err := store.One[int](t.Context(), db, `SELECT count(*) FROM kit_job`); err != nil || n != 0 || db.Setting(t.Context(), "sent", "") != "1" {
		t.Errorf("%d jobs are left, %v: the mail would go out again", n, err)
	}
}

// Many jobs of one kind, all older, hold up none of another; within a kind the oldest comes first, and never
// more at once than it has slots.
func TestOneKindHoldsUpNoOther(t *testing.T) {
	ctx := t.Context()
	db, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r, sent, read, on := New(db), make(chan int, 1), make(chan int, 9), make(chan struct{})
	Handle(r, "read", 2, 2, func(_ context.Context, n int) error { read <- n; <-on; return nil })
	Handle(r, "send", 1, 2, func(_ context.Context, n int) error { sent <- n; return nil })
	for i := range 300 {
		if err := r.Add(ctx, "read", fmt.Sprint(i), i, time.Now().Add(time.Duration(i-1000)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Add(ctx, "send", "1", 7, time.Time{}); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := r.start(ctx); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-sent:
	case <-time.After(5 * time.Second):
		t.Error("a mail waits behind 300 others that are read")
	}
	if a, b := <-read, <-read; a+b != 1 || len(read) != 0 {
		t.Errorf("%d and %d are read, and %d more, want the two oldest alone", a, b, len(read))
	}
	close(on)
	r.busy.Wait()
}

// Once it is idle nothing goes on any more, the clock's first look neither: also where the runner itself
// gets to start late, on a busy computer.
func TestIdle(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	db, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := New(db)
	var looked atomic.Bool
	r.Every("look", time.Hour, func(context.Context) error {
		time.Sleep(100 * time.Millisecond)
		looked.Store(true)
		return nil
	})
	over := make(chan struct{})
	go func() {
		defer close(over)
		time.Sleep(50 * time.Millisecond)
		_ = r.Run(ctx)
	}()
	defer func() { stop(); <-over }()
	if err := r.Idle(ctx); err != nil || !looked.Load() {
		t.Fatalf("idle before the clock's first look was over (%v)", err)
	}
}

// What belongs to an hour of the day waits for that hour, also in an app that starts for the first time.
func TestAnHourOfTheDay(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := New(db)
	ran := make(chan string, 100)
	for h := range 24 {
		r.Daily(fmt.Sprint(h), h, -1, func(context.Context) error { ran <- "daily"; return nil })
	}
	r.Every("often", time.Minute, func(context.Context) error { ran <- "often"; return nil })
	look := func() (n map[string]int) {
		r.due(ctx)
		r.busy.Wait()
		for n = map[string]int{}; len(ran) > 0; {
			n[<-ran]++
		}
		return n
	}
	if n := look(); n["daily"] != 0 || n["often"] != 1 {
		t.Errorf("a new app starts with %v", n)
	}
	if _, _, err := db.Exec(ctx, `UPDATE kit_setting SET value=? WHERE key LIKE 'clock.%'`, store.Time(time.Now().Add(-25*time.Hour))); err != nil {
		t.Fatal(err)
	}
	if n := look(); n["daily"] != 24 {
		t.Errorf("a day later it does %v", n)
	}
}
