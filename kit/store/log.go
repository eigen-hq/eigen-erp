package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"modernc.org/sqlite"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/words"
)

func sortStrings(s []string) { sort.Strings(s) }

// The log is written by the database itself: triggers on every table of the
// app note what a write changed. Tables that start with kit_ or x_ (what the
// app can work out again: sync state, search) are left out.

type table struct{ cols []string }

func (d *DB) watch(ctx context.Context) error {
	rows, err := d.write.QueryContext(ctx, `SELECT name, sql FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' AND name NOT LIKE 'kit\_%' ESCAPE '\' AND name NOT LIKE 'x\_%' ESCAPE '\'`)
	if err != nil {
		return err
	}
	type t struct {
		Name string `json:"name"`
		SQL  string `json:"sql"`
	}
	all, err := scan[t](rows)
	if err != nil {
		return err
	}
	var virtual []string
	for _, x := range all {
		if strings.HasPrefix(strings.ToUpper(x.SQL), "CREATE VIRTUAL") {
			virtual = append(virtual, x.Name)
		}
	}
	old, err := d.write.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type='trigger' AND name LIKE 'kit\_log\_%' ESCAPE '\'`)
	if err != nil {
		return err
	}
	names, err := scan[string](old)
	if err != nil {
		return err
	}
	var sql strings.Builder
	for _, n := range names {
		fmt.Fprintf(&sql, "DROP TRIGGER %q;\n", n)
	}
next:
	for _, x := range all {
		for _, v := range virtual {
			if x.Name == v || strings.HasPrefix(x.Name, v+"_") {
				continue next
			}
		}
		rows, err := d.write.QueryContext(ctx, `SELECT name FROM pragma_table_info(?) WHERE upper(type) <> 'BLOB'`, x.Name)
		if err != nil {
			return err
		}
		cols, err := scan[string](rows)
		if err != nil {
			return err
		}
		d.logged[x.Name] = table{cols: cols}
		pick := func(side string) string {
			var parts []string
			for _, c := range cols {
				parts = append(parts, fmt.Sprintf("SELECT '%s' AS k, %s.%q AS v WHERE OLD.%q IS NOT NEW.%q", c, side, c, c, c))
			}
			return "(SELECT json_group_object(k, v) FROM (" + strings.Join(parts, " UNION ALL ") + "))"
		}
		var whole, differs []string
		for _, c := range cols {
			whole = append(whole, fmt.Sprintf("'%s', OLD.%q", c, c))
			differs = append(differs, fmt.Sprintf("OLD.%q IS NOT NEW.%q", c, c))
		}
		const into = "INSERT INTO kit_change (act, tbl, rid, kind, before, after) VALUES ((SELECT act FROM kit_now), "
		fmt.Fprintf(&sql, "CREATE TRIGGER \"kit_log_%[1]s_i\" AFTER INSERT ON %[1]q BEGIN %[2]s'%[1]s', NEW.rowid, 'i', NULL, NULL); END;\n", x.Name, into)
		fmt.Fprintf(&sql, "CREATE TRIGGER \"kit_log_%[1]s_u\" AFTER UPDATE ON %[1]q WHEN %[3]s BEGIN %[2]s'%[1]s', NEW.rowid, 'u', %[4]s, %[5]s); END;\n", x.Name, into, strings.Join(differs, " OR "), pick("OLD"), pick("NEW"))
		fmt.Fprintf(&sql, "CREATE TRIGGER \"kit_log_%[1]s_d\" AFTER DELETE ON %[1]q BEGIN %[2]s'%[1]s', OLD.rowid, 'd', json_object(%[3]s), NULL); END;\n", x.Name, into, strings.Join(whole, ", "))
	}
	_, err = d.write.ExecContext(ctx, sql.String())
	return err
}

// Entry is one act of the log as people read it.
type Entry struct {
	ID      int64  `json:"id"`
	At      string `json:"at"`
	Op      string `json:"op"`
	TitleDe string `json:"-" db:"title_de"`
	TitleEn string `json:"-" db:"title_en"`
	Title   string `json:"title" db:"-"`
	Note    string `json:"note,omitempty" jsonschema:"what it was about, by name"`
	Ref     string `json:"ref,omitempty" jsonschema:"the thing it was about, such as company/12"`
	BySub   string `json:"bySub,omitempty" db:"by_sub"`
	ByName  string `json:"byName,omitempty" db:"by_name"`
	Via     string `json:"via" jsonschema:"page: the person did it here; chat: the agent, for the person; assistant: the person's own assistant or another app; auto: the agent by itself; rule: a fixed rule"`
	UndoOf  int64  `json:"undoOf,omitempty" db:"undo_of"`
	Undone  int64  `json:"undone,omitempty" jsonschema:"the act that took it back"`
	Lasting string `json:"lasting,omitempty" jsonschema:"why it cannot be undone"`
	Counter string `json:"counter,omitempty" jsonschema:"the operation that takes it back instead of undo"`
}

const entries = `SELECT a.id, a.at, a.op, a.title_de, a.title_en, a.note, a.ref, a.by_sub, a.by_name, a.via, a.undo_of,
  (SELECT u.id FROM kit_act u WHERE u.undo_of=a.id AND NOT EXISTS (SELECT 1 FROM kit_act r WHERE r.undo_of=u.id) LIMIT 1) AS undone, a.lasting, a.counter FROM kit_act a `

// LogQuery picks acts of the log.
type LogQuery struct {
	Ref    string `json:"ref,omitempty" jsonschema:"only what was about this thing, such as company/12"`
	Via    string `json:"via,omitempty" jsonschema:"only what came in this way: page, chat, assistant, auto or rule"`
	Before int64  `json:"before,omitempty" jsonschema:"only acts older than this one, to read on"`
	Since  string `json:"since,omitempty" jsonschema:"only acts from this time on (UTC, RFC 3339)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"how many, 50 when left out, at most 1000"`
}

func (d *DB) Log(ctx context.Context, q LogQuery, lang string) ([]Entry, error) {
	if q.Limit <= 0 {
		q.Limit = 50
	}
	list, err := All[Entry](ctx, d, entries+`WHERE a.op <> '-' AND (?='' OR a.ref=?) AND (?='' OR a.via=?) AND (?=0 OR a.id<?) AND a.at>=? ORDER BY a.id DESC LIMIT ?`,
		q.Ref, q.Ref, q.Via, q.Via, q.Before, q.Before, q.Since, min(q.Limit, 1000))
	for i := range list {
		list[i].Title = words.T{De: list[i].TitleDe, En: list[i].TitleEn}.In(lang)
	}
	return list, err
}

// Change is one row an act changed.
type Change struct {
	Table  string          `json:"table" db:"tbl"`
	Row    int64           `json:"row" db:"rid"`
	Kind   string          `json:"kind" jsonschema:"i: added, u: changed, d: removed"`
	Before json.RawMessage `json:"before,omitempty" db:"before,json"`
	After  json.RawMessage `json:"after,omitempty" db:"after,json"`
}

// Changes is what an act changed, in order.
func (d *DB) Changes(ctx context.Context, act int64) ([]Change, error) {
	return All[Change](ctx, d, `SELECT tbl, rid, kind, before, after FROM kit_change WHERE act=? ORDER BY id`, act)
}

// Undone is what an undo reached.
type Undone struct {
	Act  int64 `json:"act" jsonschema:"the undo's own act; undo it to have everything back"`
	Back int   `json:"back" jsonschema:"rows brought back"`
	Kept int   `json:"kept" jsonschema:"rows someone changed again since, left as they are"`
}

// Undo takes an act back: what it added goes, what it changed or removed
// returns. What somebody changed again since then stays as they left it.
func (d *DB) Undo(ctx context.Context, act int64) (Undone, error) {
	var u Undone
	e, err := One[Entry](ctx, d, entries+`WHERE a.id=?`, act)
	if err != nil {
		return u, fault.Missing("Diese Änderung", "This change")
	}
	if e.Lasting != "" || e.Counter != "" {
		return u, fault.New(409, "lasting",
			"Das lässt sich nicht zurücknehmen. | Es gilt schon, auch außerhalb dieser App. | Dafür gibt es einen eigenen Weg, der es aufhebt.",
			"This cannot be taken back. | It already counts, also outside this app. | There is a way of its own that cancels it.").Then(e.Counter)
	}
	if e.Undone != 0 {
		return u, fault.New(409, "undone-already",
			"Das ist schon zurückgenommen. | | ",
			"This is already taken back. | | ")
	}
	a := Current(ctx)
	if a == nil {
		a = &Act{Op: "undo"}
		ctx = Begin(ctx, a)
	}
	a.undoOf = act
	Note(ctx, e.Ref, e.Note)
	inUse := fault.New(409, "in-use",
		"Das lässt sich nicht mehr einzeln zurücknehmen. | Seitdem ist Neues dazugekommen, das daran hängt. | Nimm zuerst die neueren Änderungen zurück oder lösche es.",
		"This can no longer be taken back on its own. | Newer things have been added to it since. | Undo the newer changes first, or delete it.")
	err = d.Do(ctx, func(ctx context.Context, tx *Tx) error {
		if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys=ON`); err != nil {
			return err
		}
		changes, err := d.Changes(ctx, act)
		if err != nil {
			return err
		}
		for i := len(changes) - 1; i >= 0; i-- {
			n, err := d.back(ctx, tx, changes[i])
			if err != nil {
				return err
			}
			if n {
				u.Back++
			} else {
				u.Kept++
			}
		}
		rows, err := tx.QueryContext(ctx, `SELECT "table" FROM pragma_foreign_key_check LIMIT 1`)
		if err != nil {
			return err
		}
		left, err := scan[string](rows)
		if err != nil {
			return err
		}
		if len(left) > 0 {
			return inUse
		}
		return nil
	})
	// A rule of the app's own tables that holds what counts, such as an invoice that is out.
	var se *sqlite.Error
	if errors.As(err, &se) && se.Code()&0xff == 19 {
		err = inUse.With(err)
	}
	u.Act = a.id
	return u, err
}

func (d *DB) back(ctx context.Context, tx *Tx, c Change) (bool, error) {
	t, ok := d.logged[c.Table]
	if !ok {
		return false, nil // the table is gone since
	}
	known := map[string]bool{}
	for _, x := range t.cols {
		known[x] = true
	}
	var cols map[string]json.RawMessage
	if len(c.Before) > 0 {
		if err := json.Unmarshal(c.Before, &cols); err != nil {
			return false, err
		}
	}
	if c.Kind != "i" && len(cols) == 0 {
		return false, nil // forgotten: there is nothing to bring back
	}
	var names []string
	for k := range cols {
		if known[k] {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	switch c.Kind {
	case "i":
		r, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %q WHERE rowid=?`, c.Table), c.Row)
		if err != nil {
			return false, err
		}
		n, _ := r.RowsAffected()
		return n > 0, nil
	case "u":
		done := false
		for _, k := range names {
			path := `$."` + k + `"`
			r, err := tx.ExecContext(ctx, fmt.Sprintf(`UPDATE %q SET %q=json_extract(?, ?) WHERE rowid=? AND %q IS json_extract(?, ?)`, c.Table, k, k), string(c.Before), path, c.Row, string(c.After), path)
			if err != nil {
				return false, err
			}
			n, _ := r.RowsAffected()
			done = done || n > 0
		}
		return done, nil
	case "d":
		q := make([]string, len(names))
		vals := make([]string, len(names))
		args := []any{c.Row}
		for i, k := range names {
			q[i], vals[i] = fmt.Sprintf("%q", k), "json_extract(?, ?)"
			args = append(args, string(c.Before), `$."`+k+`"`)
		}
		// The row's number is its id column where it has one.
		cols, marks := "rowid,"+strings.Join(q, ","), "?,"+strings.Join(vals, ",")
		if known["id"] {
			cols, marks, args = strings.Join(q, ","), strings.Join(vals, ","), args[1:]
		}
		_, err := tx.ExecContext(ctx, fmt.Sprintf(`INSERT OR IGNORE INTO %q (%s) VALUES (%s)`, c.Table, cols, marks), args...)
		return err == nil, err
	}
	return false, nil
}

// Forget deletes rows for good, as the law asks for a person's data: the log
// keeps that something was done, when and by whom, but no longer what it
// said. refs are the things that go with them, such as person/12.
func (d *DB) Forget(ctx context.Context, rows map[string][]int64, refs ...string) error {
	return d.Do(ctx, func(ctx context.Context, tx *Tx) error {
		if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys=ON`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE kit_now SET forget=1`); err != nil {
			return err
		}
		for t, ids := range rows {
			if _, ok := d.logged[t]; !ok {
				return fmt.Errorf("no table %q to forget from", t)
			}
			for _, id := range ids {
				if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %q WHERE rowid=?`, t), id); err != nil {
					return err
				}
			}
		}
		if err := silence(ctx, tx, rows); err != nil {
			return err
		}
		for _, r := range refs {
			if _, err := tx.ExecContext(ctx, `UPDATE kit_act SET note='' WHERE ref=?`, r); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE kit_now SET forget=0`)
		return err
	})
}

// Silence takes what the log says about rows out of it for good. The rows stay as they are.
func (d *DB) Silence(ctx context.Context, rows map[string][]int64) error {
	return d.Do(ctx, func(ctx context.Context, tx *Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE kit_now SET forget=1`); err != nil {
			return err
		}
		if err := silence(ctx, tx, rows); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE kit_now SET forget=0`)
		return err
	})
}

func silence(ctx context.Context, tx *Tx, rows map[string][]int64) error {
	for t, ids := range rows {
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx, `UPDATE kit_act SET note='' WHERE note<>'' AND id IN (SELECT act FROM kit_change WHERE tbl=? AND rid=?)`, t, id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE kit_change SET before=NULL, after=NULL WHERE tbl=? AND rid=?`, t, id); err != nil {
				return err
			}
		}
	}
	return nil
}
