// Package store is an app's database: SQLite in one file, one writer, a log
// of every change, and with it an undo for everything.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
	_ "modernc.org/sqlite" // the driver
)

//go:embed migrations/*.sql
var own embed.FS

// Part is the migrations of one part of an app: NNN_name.sql, run once each
// in the order of their names. A file that ran is never changed.
type Part struct {
	Name string
	FS   fs.FS
}

type DB struct {
	Path  string
	read  *sql.DB
	write *sql.DB

	mu     sync.Mutex
	heard  []func(Changed)
	logged map[string]table
	// derived are the acts that only work out what is already there.
	derived []string
	// Rests finds the acts that worked something out from these rows and from no others, in order. An undo that
	// takes the rows away takes back what these acts changed elsewhere, where nobody has changed it since.
	Rests func(ctx context.Context, table string, rows []int64) (acts []int64, err error)
	// loose are the tables whose rows hold nothing in an undo.
	loose []string
	copy  *time.Timer // makes the copy at rest anew after something was forgotten
}

// Changed is what one write touched, for live pages and the index.
type Changed struct {
	Act    int64    `json:"act"`
	Tables []string `json:"tables"`
	Ref    string   `json:"ref,omitempty"`
	// By is whose act it was; empty: the app's own.
	By string `json:"-"`
}

// Now is the time as the database keeps it: UTC, to the millisecond, sortable as text.
func Now() string { return Time(time.Now()) }

const layout = "2006-01-02T15:04:05.000Z"

func Time(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(layout)
}

// Parse reads a time the database keeps; the zero time when there is none.
func Parse(s string) time.Time {
	for _, l := range []string{layout, time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(l, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// Open opens (or makes) the database in dir and brings it to today's form.
func Open(ctx context.Context, dir string, parts ...Part) (*DB, error) {
	path := filepath.Join(dir, "app.db")
	open := func(extra string) (*sql.DB, error) {
		return sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(10000)&_pragma=foreign_keys(1)&_pragma=synchronous(FULL)"+extra)
	}
	// What is deleted is written over: a name someone had us forget must not lie in a free page.
	const write = "&_pragma=journal_mode(WAL)&_pragma=secure_delete(1)&_txlock=immediate"
	w, err := open(write)
	if err != nil {
		return nil, err
	}
	if err := whole(ctx, w); err != nil {
		// Files copied while they were written may not fit together. Then the copy made for it does.
		_ = w.Close()
		if back := bringBack(path); back != nil {
			return nil, fmt.Errorf("opening %s: %w", path, errors.Join(err, back))
		}
		slog.Error("the database was damaged and is back from its copy", "path", path, "error", err)
		if w, err = open(write); err != nil {
			return nil, err
		}
	}
	w.SetMaxOpenConns(1)
	d := &DB{Path: path, write: w, logged: map[string]table{}}
	if err := d.migrate(ctx, append([]Part{{Name: "kit", FS: own}}, parts...)); err != nil {
		return nil, err
	}
	if d.read, err = open("&_pragma=query_only(1)"); err != nil {
		return nil, err
	}
	d.read.SetMaxOpenConns(4)
	return d, nil
}

func (d *DB) Close() error {
	d.mu.Lock()
	if d.copy != nil {
		d.copy.Stop()
	}
	d.mu.Unlock()
	return errors.Join(d.read.Close(), d.write.Close())
}

func (d *DB) migrate(ctx context.Context, parts []Part) error {
	if _, err := d.write.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS kit_migration (part TEXT NOT NULL, name TEXT NOT NULL, at TEXT NOT NULL, PRIMARY KEY (part, name))`); err != nil {
		return err
	}
	for _, p := range parts {
		if p.FS == nil {
			continue // an app without tables of its own
		}
		var files []string
		err := fs.WalkDir(p.FS, ".", func(path string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() && strings.HasSuffix(path, ".sql") {
				files = append(files, path)
			}
			return err
		})
		if err != nil {
			return err
		}
		sort.Strings(files)
		for _, f := range files {
			name := filepath.Base(f)
			var n int
			if err := d.write.QueryRowContext(ctx, `SELECT count(*) FROM kit_migration WHERE part=? AND name=?`, p.Name, name).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				continue
			}
			text, err := fs.ReadFile(p.FS, f)
			if err != nil {
				return err
			}
			tx, err := d.write.BeginTx(ctx, nil)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, string(text)); err == nil {
				_, err = tx.ExecContext(ctx, `INSERT INTO kit_migration VALUES (?,?,?)`, p.Name, name, Now())
				if err == nil {
					err = tx.Commit()
				}
				if err != nil {
					return fmt.Errorf("migration %s/%s: %w", p.Name, name, err)
				}
				continue
			} else {
				_ = tx.Rollback()
				return fmt.Errorf("migration %s/%s: %w", p.Name, name, err)
			}
		}
	}
	if err := d.watch(ctx); err != nil {
		return err
	}
	return d.once(ctx)
}

// OnChange tells f about every committed write. f must not write itself.
func (d *DB) OnChange(f func(Changed)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.heard = append(d.heard, f)
}

// Act is the operation a write belongs to.
type Act struct {
	Op    string
	Title words.T
	// Lasting says why it has no undo, one sentence (WhyOut, WhyGone, WhyAnew); Counter names the operation that takes it back instead.
	Lasting string
	Counter string
	// At is when it was, for example data; now when left out.
	At     time.Time
	undoOf int64

	mu   sync.Mutex
	id   int64
	ref  string
	note string
	// kept is the ref and note that stand in the log.
	kept [2]string
}

// late says whether something was noted after the act got its line in the log.
func (a *Act) late() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.id != 0 && a.kept != [2]string{a.ref, a.note}
}

// ID is the act's number in the log, 0 while it changed nothing.
func (a *Act) ID() int64 { return a.id }

// Undoable says whether something is written down that undo takes back.
func (a *Act) Undoable() bool { return a != nil && a.id != 0 && a.Lasting == "" && a.Counter == "" }

type actKey struct{}

// Begin starts an act: every write under the returned context belongs to it.
func Begin(ctx context.Context, a *Act) context.Context { return context.WithValue(ctx, actKey{}, a) }

// Current is the act the context runs in, if any.
func Current(ctx context.Context) *Act {
	a, _ := ctx.Value(actKey{}).(*Act)
	return a
}

// Note says what the act is about, for the log: the thing ("company/12") and its name. What was said first
// stays. It may come after the first write: the next one brings it along, or the end of the act (Noted).
func Note(ctx context.Context, ref, name string) {
	if a := Current(ctx); a != nil {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.ref == "" {
			a.ref = ref
		}
		if a.note == "" {
			a.note = name
		}
	}
}

// Noted writes down what was noted after the last write of an act. The one who began the act calls it at its end.
func (d *DB) Noted(ctx context.Context) error {
	if a := Current(ctx); a == nil || !a.late() {
		return nil
	}
	return d.Do(ctx, func(context.Context, *Tx) error { return nil })
}

type txKey struct{}

// Tx is a transaction that reads and writes.
type Tx struct {
	*sql.Tx
	after []func(ctx context.Context)
}

// After runs f once what was written under this context is there for good: when its transaction is
// through, or now where it is in none. When the transaction fails, f never runs. The context f gets is
// in no transaction and goes on when the caller hangs up.
func (d *DB) After(ctx context.Context, f func(ctx context.Context)) {
	if tx, ok := ctx.Value(txKey{}).(*Tx); ok {
		tx.after = append(tx.after, f)
		return
	}
	f(context.WithoutCancel(ctx))
}

// Do runs f in one transaction and logs what it changed. Called inside
// another Do it joins that transaction.
func (d *DB) Do(ctx context.Context, f func(ctx context.Context, tx *Tx) error) error {
	if tx, ok := ctx.Value(txKey{}).(*Tx); ok {
		return f(ctx, tx)
	}
	a := Current(ctx)
	if a == nil {
		a = &Act{Op: "-"}
	}
	sqltx, err := d.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer sqltx.Rollback() //nolint:errcheck // nothing to undo once committed
	id := a.id
	if id == 0 {
		if err := sqltx.QueryRowContext(ctx, `SELECT max(coalesce((SELECT max(id) FROM kit_act),0), coalesce((SELECT max(act) FROM kit_change),0))+1`).Scan(&id); err != nil {
			return err
		}
	}
	var before int64
	if err := sqltx.QueryRowContext(ctx, `SELECT coalesce(max(id),0) FROM kit_change`).Scan(&before); err != nil {
		return err
	}
	if _, err := sqltx.ExecContext(ctx, `UPDATE kit_now SET act=?`, id); err != nil {
		return err
	}
	tx := &Tx{Tx: sqltx}
	if err := f(context.WithValue(ctx, txKey{}, tx), tx); err != nil {
		return err
	}
	// A step that waits about something that is gone goes with it, and comes back with it.
	if _, err := sqltx.ExecContext(ctx, `UPDATE proposal SET state='gone', decided_at=? WHERE state IN ('open','later','timed','failed') AND ref IN (SELECT tbl||'/'||rid FROM kit_change WHERE id>? AND kind='d')`, Now(), before); err != nil {
		return err
	}
	rows, err := sqltx.QueryContext(ctx, `SELECT DISTINCT tbl FROM kit_change WHERE id>? ORDER BY tbl`, before)
	if err != nil {
		return err
	}
	tables, err := scan[string](rows)
	if err != nil {
		return err
	}
	a.mu.Lock()
	ref, note := a.ref, a.note
	a.mu.Unlock()
	fresh := a.id == 0 && (len(tables) > 0 || note != "")
	if fresh {
		p, at := who.From(ctx), Now()
		if !a.At.IsZero() {
			at = Time(a.At)
		}
		if _, err := sqltx.ExecContext(ctx, `INSERT INTO kit_act (id,at,op,title_de,title_en,note,ref,by_sub,by_name,via,undo_of,lasting,counter) VALUES (?,?,?,?,?,?,?,?,?,?,nullif(?,0),?,?)`,
			id, at, a.Op, a.Title.De, a.Title.En, note, ref, p.Sub, p.Name, string(p.Via), a.undoOf, a.Lasting, a.Counter); err != nil {
			return err
		}
	} else if a.late() {
		if _, err := sqltx.ExecContext(ctx, `UPDATE kit_act SET note=?, ref=? WHERE id=?`, note, ref, id); err != nil {
			return err
		}
	}
	if err := sqltx.Commit(); err != nil {
		return err
	}
	if fresh {
		a.id = id
	}
	if a.id != 0 {
		a.mu.Lock()
		a.kept = [2]string{ref, note}
		a.mu.Unlock()
	}
	for _, f := range tx.after {
		f(context.WithoutCancel(ctx))
	}
	if len(tables) > 0 {
		d.mu.Lock()
		heard := d.heard
		d.mu.Unlock()
		for _, h := range heard {
			h(Changed{Act: id, Tables: tables, Ref: ref, By: who.From(ctx).Sub})
		}
	}
	return nil
}

// Tell lets live pages know about a change in a table that is not logged.
func (d *DB) Tell(tables ...string) {
	d.mu.Lock()
	heard := d.heard
	d.mu.Unlock()
	for _, h := range heard {
		h(Changed{Tables: tables})
	}
}

// Reader is what reads: the transaction the context is in, or the pool.
type Reader interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

func (d *DB) Reader(ctx context.Context) Reader {
	if tx, ok := ctx.Value(txKey{}).(*Tx); ok {
		return tx
	}
	return d.read
}

// Exec runs one statement as a transaction of its own (or in the one the context is in).
func (d *DB) Exec(ctx context.Context, q string, args ...any) (id int64, n int64, err error) {
	err = d.Do(ctx, func(ctx context.Context, tx *Tx) error {
		r, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return err
		}
		id, _ = r.LastInsertId()
		n, _ = r.RowsAffected()
		return nil
	})
	return id, n, err
}

// Setting reads one of the app's settings; def when it is not set.
func (d *DB) Setting(ctx context.Context, key, def string) string {
	var v string
	if err := d.Reader(ctx).QueryRowContext(ctx, `SELECT value FROM kit_setting WHERE key=?`, key).Scan(&v); err != nil {
		return def
	}
	return v
}

func (d *DB) SetSetting(ctx context.Context, key, value string) error {
	_, _, err := d.Exec(ctx, `INSERT INTO kit_setting VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}
