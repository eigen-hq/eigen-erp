package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"modernc.org/sqlite"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/words"
)

// Why something cannot be taken back, as most of it goes.
var (
	WhyOut  = words.T{De: "Es ist schon draußen.", En: "It is out."}.Both()
	WhyGone = words.T{De: "Es ist für immer weg.", En: "It is gone for good."}.Both()
	WhyAnew = words.T{De: "Einstellungen stellst du einfach neu ein.", En: "Settings are simply set anew."}.Both()
)

func sortStrings(s []string) { sort.Strings(s) }

// The log is written by the database itself: triggers on every table of the
// app note what a write changed. Tables that start with kit_ or x_ (what the
// app can work out again: sync state, search) are left out.

type table struct {
	cols []string
	refs []hook
}

// hook is a column whose row cannot be without the one it names in another table.
type hook struct {
	Col   string `json:"col"`
	Table string `json:"table"`
}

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
		if rows, err = d.write.QueryContext(ctx, `SELECT "from" AS col, "table" FROM pragma_foreign_key_list(?) WHERE on_delete<>'SET NULL'`, x.Name); err != nil {
			return err
		}
		refs, err := scan[hook](rows)
		if err != nil {
			return err
		}
		d.logged[x.Name] = table{cols: cols, refs: refs}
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
	Left    bool   `json:"left,omitempty" db:"-" jsonschema:"it was taken back in part: some of what it added had to stay. Undo it again once what came to that is gone"`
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
	Until  string `json:"until,omitempty" jsonschema:"only acts before this time (UTC, RFC 3339)"`
	By     string `json:"by,omitempty" jsonschema:"only what this person did, by their sub; nobody: what the app did by itself"`
	Limit  int    `json:"limit,omitempty" jsonschema:"how many, 50 when left out, at most 1000"`
}

func (d *DB) Log(ctx context.Context, q LogQuery, lang string) ([]Entry, error) {
	if q.Limit <= 0 {
		q.Limit = 50
	}
	list, err := All[Entry](ctx, d, entries+`WHERE a.op <> '-' AND (?='' OR a.ref=?) AND (?='' OR a.via=?) AND (?=0 OR a.id<?) AND a.at>=? AND (?='' OR a.at<?) AND (?='' OR a.by_sub=iif(?='nobody','',?)) ORDER BY a.id DESC LIMIT ?`,
		q.Ref, q.Ref, q.Via, q.Via, q.Before, q.Before, q.Since, q.Until, q.Until, q.By, q.By, q.By, min(q.Limit, 1000))
	for i := range list {
		list[i].read(lang)
	}
	return list, err
}

func (e *Entry) read(lang string) {
	e.Title = words.T{De: e.TitleDe, En: e.TitleEn}.In(lang)
	if e.ByName == "" && e.BySub != "" { // Age took it
		e.ByName = words.T{De: "jemand, der nicht mehr hier ist", En: "someone who has left"}.In(lang)
	}
}

// Change is one row an act changed.
type Change struct {
	Table  string          `json:"table" db:"tbl"`
	Row    int64           `json:"row" db:"rid"`
	Kind   string          `json:"kind" jsonschema:"i: added, u: changed, d: removed"`
	Before json.RawMessage `json:"before,omitempty" db:"before,json"`
	After  json.RawMessage `json:"after,omitempty" db:"after,json"`
}

// Removed is the act that took a row out, if it is one the log knows.
func (d *DB) Removed(ctx context.Context, table string, row int64) (Entry, bool) {
	e, err := One[Entry](ctx, d, entries+`WHERE a.id=(SELECT act FROM kit_change WHERE tbl=? AND rid=? AND kind='d' ORDER BY id DESC LIMIT 1)`, table, row)
	return e, err == nil && e.Op != "-"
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
	// Stays are the things of an act that added many, such as a list, that are more than it by now.
	Stays []string `json:"stays,omitempty" jsonschema:"by name, at most 20: what the act added and is still here, because something new came to it since"`
	More  int      `json:"more,omitempty" jsonschema:"how many more of these there are"`
}

// Derives names the acts in which the app works something out from what is there, such as reading it.
// That goes along when an undo takes back what it rests on; anything else that is new holds it.
func (d *DB) Derives(ops ...string) { d.derived = append(d.derived, ops...) }

// Loose names tables whose rows hold nothing when what they hang on is taken back, such as whom a
// draft would go to. They go with it.
func (d *DB) Loose(tables ...string) { d.loose = append(d.loose, tables...) }

// Undo takes an act back: what it added goes, what it changed or removed
// returns. What somebody changed again since then stays as they left it, and
// so does what it added where something new hangs on it since.
func (d *DB) Undo(ctx context.Context, act int64) (Undone, error) {
	var u Undone
	e, err := One[Entry](ctx, d, entries+`WHERE a.id=?`, act)
	if err != nil {
		return u, fault.Missing("Diese Änderung", "This change")
	}
	if e.Lasting != "" || e.Counter != "" {
		return u, lasting(e.Lasting, e.Counter)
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
		if e.Undone != 0 { // once more: what had to stay the first time, such as after a newer list went
			if changes, err = d.left(ctx, changes); err != nil {
				return err
			}
			if len(changes) == 0 {
				return fault.New(409, "undone-already",
					"Das ist schon zurückgenommen. | | ",
					"This is already taken back. | | ")
			}
		}
		held, names, n, err := d.held(ctx, act, changes)
		if err != nil {
			return err
		}
		if e.Undone == 0 {
			more, err := d.workedOut(ctx, act, changes, held)
			if err != nil {
				return err
			}
			changes = append(changes, more...) // the newest go back first
		}
		cards := map[int64]int{}
		for i := len(changes) - 1; i >= 0; i-- {
			c, done := changes[i], false
			if c.Kind != "i" || !held[row{c.Table, c.Row}] {
				if done, err = d.back(ctx, tx, c); err != nil {
					return err
				}
			}
			if done {
				u.Back++
			} else {
				u.Kept++
			}
			if done && c.Table == "proposal" {
				cards[c.Row]++
			}
		}
		for id, n := range cards { // now that everything else is back
			waits, err := d.waitsAgain(ctx, tx, id)
			if err != nil {
				return err
			}
			if !waits {
				u.Back, u.Kept = u.Back-n, u.Kept+n
			}
		}
		if n > 0 && u.Back == 0 {
			return inUse
		}
		if len(changes) == 0 || u.Back == 0 {
			return fault.New(409, "nothing-back",
				"Davon ist nichts mehr zurückzunehmen. | Es ist für immer weg, oder jemand hat es seitdem noch einmal geändert, und das bleibt. | ",
				"There is nothing left to take back. | It is gone for good, or someone has changed it again since, and that stays. | ")
		}
		u.Stays = names[:min(len(names), 20)]
		u.More = n - len(u.Stays)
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

// waitsAgain looks at a card an undo brought back. A yes to a time that is over by now is none: it waits for
// a new one. false: what it is about did not come back, so it goes again.
func (d *DB) waitsAgain(ctx context.Context, tx *Tx, id int64) (bool, error) {
	if _, err := tx.ExecContext(ctx, `UPDATE proposal SET state='open', until='' WHERE id=? AND state='timed' AND until<=?`, id, Now()); err != nil {
		return false, err
	}
	about, err := One[string](ctx, d, `SELECT ref FROM proposal WHERE id=? AND state IN ('open','later','timed','failed')`, id)
	if errors.Is(err, ErrNone) {
		return true, nil
	} else if err != nil {
		return false, err
	}
	lost, err := d.Lost(ctx, about)
	if err != nil || !lost {
		return true, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE proposal SET state='gone', decided_at=? WHERE id=?`, Now(), id)
	return false, err
}

// lasting says that something cannot be taken back, with the reason it was given.
func lasting(why, counter string) *fault.Fault {
	de, en := words.Read(why, "de"), words.Read(why, "en")
	if de == en { // written in one language, for an AI
		de = "Es gilt schon, auch außerhalb dieser App."
	}
	next := words.T{}
	if counter != "" {
		next = words.T{De: "Dafür gibt es einen eigenen Weg, der es aufhebt.", En: "There is a way of its own that cancels it."}
	}
	return fault.New(409, "lasting", "Das lässt sich nicht zurücknehmen. | "+de+" | "+next.De, "This cannot be taken back. | "+en+" | "+next.En).Then(counter)
}

// workedOut are the changes the app made to what was there before because of something that goes now, such as
// the amount of a deal it read out of a note.
func (d *DB) workedOut(ctx context.Context, act int64, changes []Change, held map[row]bool) (out []Change, err error) {
	if d.Rests == nil {
		return nil, nil
	}
	goes, of := map[row]bool{}, map[string][]int64{}
	for _, c := range changes {
		if r := (row{c.Table, c.Row}); c.Kind == "i" && !held[r] {
			goes[r], of[c.Table] = true, append(of[c.Table], c.Row)
		}
	}
	for _, t := range slices.Sorted(maps.Keys(of)) {
		acts, err := d.Rests(ctx, t, of[t])
		if err != nil {
			return nil, err
		}
		for _, id := range acts {
			cs, err := d.Changes(ctx, id)
			if err != nil {
				return nil, err
			}
			for _, c := range cs {
				if c.Kind == "u" && id != act && !goes[row{c.Table, c.Row}] {
					out = append(out, c)
				}
			}
		}
	}
	return out, nil
}

// Left says whether something an act added is still there after the act was taken back.
func (d *DB) Left(ctx context.Context, act int64) (bool, error) {
	cs, err := All[Change](ctx, d, `SELECT tbl, rid, kind FROM kit_change WHERE act=? AND kind='i'`, act)
	if err == nil {
		cs, err = d.left(ctx, cs)
	}
	return len(cs) > 0, err
}

// left are the rows an act added that are still there.
func (d *DB) left(ctx context.Context, changes []Change) (out []Change, err error) {
	of := map[string][]int64{}
	for _, c := range changes {
		if c.Kind == "i" && len(d.logged[c.Table].cols) > 0 {
			of[c.Table] = append(of[c.Table], c.Row)
		}
	}
	here := map[row]bool{}
	for t, ids := range of {
		still, err := All[int64](ctx, d, fmt.Sprintf(`SELECT rowid FROM %q WHERE rowid IN (SELECT value FROM json_each(?))`, t), listed(ids))
		if err != nil {
			return nil, err
		}
		for _, id := range still {
			here[row{t, id}] = true
		}
	}
	for _, c := range changes {
		if c.Kind == "i" && here[row{c.Table, c.Row}] {
			out = append(out, c)
		}
	}
	return out, nil
}

type row struct {
	tbl string
	id  int64
}

// listed is a list as a query takes it, with json_each.
func listed(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// held finds what an undo has to leave: rows the act added that hang together, a company with its people
// and what was said, stay whole when something new came to one of them. names are those of their heads, n is how many.
func (d *DB) held(ctx context.Context, act int64, changes []Change) (held map[row]bool, names []string, n int, err error) {
	// Everything that would go, each row with one it hangs on; at the top stands its head.
	over, own := map[row]row{}, map[string][]int64{}
	var added []row
	for _, c := range changes {
		if r := (row{c.Table, c.Row}); c.Kind == "i" && over[r] == (row{}) {
			over[r], added, own[r.tbl] = r, append(added, r), append(own[r.tbl], r.id)
		}
	}
	head := func(r row) row {
		for over[r] != r {
			over[r] = over[over[r]]
			r = over[r]
		}
		return r
	}
	isNew := map[row]bool{}
	type hang struct {
		ID   int64  `json:"id"`
		On   int64  `json:"on"`
		Act  int64  `json:"act"`
		Op   string `json:"op"`
		Self bool   `json:"self"`
	}
	// One thing alone goes with all that came to it by itself. Of many nobody looks at each before an
	// undo: there a mail that arrived counts as something new, and only what the app worked out does not.
	alone := false
	heads := func() map[row]bool {
		out := map[row]bool{}
		for r := range over {
			out[head(r)] = true
		}
		return out
	}
	for look := own; len(look) > 0; {
		next := map[string][]int64{}
		for _, child := range slices.Sorted(maps.Keys(d.logged)) {
			if slices.Contains(d.loose, child) {
				continue
			}
			for _, f := range d.logged[child].refs {
				if len(look[f.Table]) == 0 {
					continue
				}
				hs, err := All[hang](ctx, d, fmt.Sprintf(`SELECT x.rowid AS id, x.%[1]q AS "on", coalesce(a.id,0) AS act, coalesce(a.op,'') AS op, coalesce(a.via IN ('auto','rule'),0) AS self FROM %[2]q x
					LEFT JOIN kit_act a ON a.id=(SELECT k.act FROM kit_change k JOIN kit_act b ON b.id=k.act WHERE k.tbl=? AND k.rid=x.rowid AND k.kind='i' AND b.undo_of IS NULL ORDER BY k.id DESC LIMIT 1)
					WHERE x.%[1]q IN (SELECT value FROM json_each(?))`, f.Col, child), child, listed(look[f.Table]))
				if err != nil {
					return nil, nil, 0, err
				}
				for _, h := range hs {
					kid, on := row{child, h.ID}, row{f.Table, h.On}
					switch _, goes := over[kid]; {
					case goes:
						if a, b := head(kid), head(on); a != b {
							over[a] = b
						}
					case h.Self && (alone || slices.Contains(d.derived, h.Op)):
						over[kid] = on
						next[child] = append(next[child], h.ID)
					default:
						isNew[on] = true
					}
				}
			}
		}
		if look = next; len(look) == 0 && !alone && len(isNew) > 0 && len(heads()) == 1 {
			alone, isNew = true, map[row]bool{} // once more, from all of it
			for r := range over {
				look[r.tbl] = append(look[r.tbl], r.id)
			}
		}
	}
	if len(heads()) > 1 { // of many things, those somebody has worked on since are no longer only the list's
		type ref struct {
			Tbl string `json:"tbl"`
			ID  int64  `json:"id"`
		}
		by, err := All[ref](ctx, d, `SELECT DISTINCT k.tbl, k.rid AS id FROM kit_change k JOIN kit_act a ON a.id=k.act WHERE k.act>? AND k.kind='u' AND a.via IN ('page','chat','assistant') AND a.undo_of IS NULL
			AND a.op NOT IN (SELECT value FROM json_each(?)) AND NOT EXISTS (SELECT 1 FROM kit_act u WHERE u.undo_of=a.id AND NOT EXISTS (SELECT 1 FROM kit_act r WHERE r.undo_of=u.id))`, act, listed(d.derived))
		if err != nil {
			return nil, nil, 0, err
		}
		for _, r := range by {
			if _, goes := over[row{r.Tbl, r.ID}]; goes {
				isNew[row{r.Tbl, r.ID}] = true
			}
		}
	}
	stays := map[row]bool{}
	for r := range isNew {
		stays[head(r)] = true
	}
	held = map[row]bool{}
	for _, r := range added {
		if !stays[head(r)] {
			continue
		}
		held[r] = true
		if head(r) != r {
			continue
		}
		n++
		for _, c := range []string{"name", "title"} {
			if !slices.Contains(d.logged[r.tbl].cols, c) {
				continue
			}
			name, err := One[string](ctx, d, fmt.Sprintf(`SELECT %q FROM %q WHERE rowid=?`, c, r.tbl), r.id)
			if err != nil {
				return nil, nil, 0, err
			}
			if name != "" {
				names = append(names, name)
				break
			}
		}
	}
	return held, names, n, nil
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
		// An app may keep such a row and set it aside with a trigger, as a bill that came in. That counts too.
		var before, after int64
		if err := tx.QueryRowContext(ctx, `SELECT total_changes()`).Scan(&before); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %q WHERE rowid=?`, c.Table), c.Row); err != nil {
			return false, err
		}
		err := tx.QueryRowContext(ctx, `SELECT total_changes()`).Scan(&after)
		return after > before, err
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
		r, err := tx.ExecContext(ctx, fmt.Sprintf(`INSERT OR IGNORE INTO %q (%s) VALUES (%s)`, c.Table, cols, marks), args...)
		if err != nil {
			return false, err
		}
		n, _ := r.RowsAffected() // none when another has its place by now, such as the same address
		return n > 0, nil
	}
	return false, nil
}
