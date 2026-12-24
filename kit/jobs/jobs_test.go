package jobs

import (
	"context"
	"encoding/json"
	"errors"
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
	if s, _, _ := run(away, 20); s != "failed" {
		t.Errorf("nobody helped for weeks: %s", s)
	}
	if s, n, _ := run(errors.New("broken"), 0); s != "failed" || n != 2 {
		t.Errorf("fails by itself: %s after %d tries", s, n)
	}
}
