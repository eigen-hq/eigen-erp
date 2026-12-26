package store

import (
	"context"
	"fmt"
	"os"
	"testing"
	"testing/fstest"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/who"
)

var things = Part{Name: "test", FS: fstest.MapFS{"001_things.sql": {Data: []byte(`
CREATE TABLE firm (id INTEGER PRIMARY KEY, name TEXT NOT NULL, size INTEGER, tags TEXT NOT NULL DEFAULT '[]');
CREATE TABLE person (id INTEGER PRIMARY KEY, firm INTEGER NOT NULL REFERENCES firm(id), name TEXT NOT NULL);
CREATE TABLE link (a INTEGER NOT NULL, b INTEGER NOT NULL, UNIQUE (a, b));
CREATE VIRTUAL TABLE x_find USING fts5(title, tokenize='trigram remove_diacritics 1');
`)}}}

// A step that waits goes with what it is about, comes back with it, and nothing of it is left once that is forgotten.
func TestAStepGoesWithWhatItIsAbout(t *testing.T) {
	d := open(t)
	id := put(t, d, "firm", Set{"name": "Weg"})
	ref := fmt.Sprintf("firm/%d", id)
	card := put(t, d, "proposal", Set{"title": "Write to them", "input": "{}", "ref": ref, "at": Now()})
	done := put(t, d, "proposal", Set{"title": "Called them", "input": "{}", "ref": ref, "state": "done", "at": Now()})
	other := put(t, d, "proposal", Set{"title": "Write to others", "input": "{}", "ref": "firm/99", "at": Now()})
	stands := func(lost bool, want ...string) {
		t.Helper()
		for i, c := range []int64{card, done, other} {
			if s := one[string](t, d, `SELECT coalesce((SELECT state FROM proposal WHERE id=?), 'deleted')`, c); s != want[i] {
				t.Errorf("step %d is %s, not %s", i+1, s, want[i])
			}
		}
		if is, err := d.Lost(t.Context(), ref); err != nil || is != lost {
			t.Error("lost:", is, err)
		}
	}
	ctx, a := act(t.Context(), "delete")
	if err := d.Delete(ctx, "firm", id); err != nil {
		t.Fatal(err)
	}
	stands(true, "gone", "done", "open")
	ctx, _ = act(t.Context(), "undo")
	if _, err := d.Undo(ctx, a.ID()); err != nil {
		t.Fatal(err)
	}
	stands(false, "open", "done", "open")
	if _, err := d.Erase(t.Context(), Gone{Rows: map[string][]int64{"firm": {id}}}); err != nil {
		t.Fatal(err)
	}
	stands(true, "deleted", "deleted", "open")
	if n := one[int](t, d, `SELECT count(*) FROM kit_change WHERE coalesce(before,'')||coalesce(after,'') LIKE '%them%'`); n != 0 {
		t.Error("the log still says what was in the steps", n)
	}

	// What was left behind before this went by itself goes with the update.
	id = put(t, d, "firm", Set{"name": "Früher"})
	if err := d.Delete(t.Context(), "firm", id); err != nil {
		t.Fatal(err)
	}
	left := put(t, d, "proposal", Set{"title": "Write to them", "input": "{}", "ref": fmt.Sprintf("firm/%d", id), "at": Now()})
	if _, _, err := d.Exec(t.Context(), `DELETE FROM kit_migration WHERE name='008_stranded.sql'`); err != nil {
		t.Fatal(err)
	}
	if err := d.migrate(t.Context(), []Part{{Name: "kit", FS: own}}); err != nil {
		t.Fatal(err)
	}
	if s := one[string](t, d, `SELECT state FROM proposal WHERE id=?`, left); s != "gone" {
		t.Error("a step left behind is", s)
	}
	stands(true, "deleted", "deleted", "open")
}

type firm struct {
	ID   int64    `json:"id"`
	Name string   `json:"name"`
	Size *int64   `json:"size"`
	Tags []string `json:"tags" db:"tags,json"`
}

func open(t *testing.T) *DB {
	t.Helper()
	d, err := Open(t.Context(), t.TempDir(), things)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func act(ctx context.Context, op string) (context.Context, *Act) {
	a := &Act{Op: op}
	return Begin(who.With(ctx, who.Person{Sub: "m", Name: "Mara", Via: who.Page}), a), a
}

// What was said about the one before is never said about the next.
func TestANumberIsGivenOnce(t *testing.T) {
	dir := t.TempDir()
	before := Part{Name: "test", FS: fstest.MapFS{"001_things.sql": {Data: []byte(`
CREATE TABLE firm (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE);
CREATE TABLE person (
  -- Its number.
  id  integer primary key
  , firm INTEGER NOT NULL REFERENCES firm(id) ON DELETE CASCADE);
CREATE INDEX person_firm ON person(firm);
CREATE TABLE tag (name TEXT PRIMARY KEY);
CREATE TABLE odd (id INTEGER PRIMARY KEY ASC, name TEXT);`)}}}
	start := func(parts ...Part) *DB {
		d, err := Open(t.Context(), dir, parts...)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	add := func(d *DB, table string, s Set) int64 {
		t.Helper()
		id, err := d.Insert(t.Context(), table, s)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	d := start(before)
	add(d, "firm", Set{"name": "a"})
	// As a database was before: without a memory of the numbers.
	if _, err := d.write.ExecContext(t.Context(), `PRAGMA writable_schema=ON; UPDATE sqlite_schema SET sql=replace(sql, ' AUTOINCREMENT', '') WHERE name IN ('firm','person','proposal'); DELETE FROM sqlite_sequence; PRAGMA writable_schema=RESET`); err != nil {
		t.Fatal(err)
	}
	firm := add(d, "firm", Set{"name": "b"})
	add(d, "person", Set{"firm": firm})
	if err := d.Delete(t.Context(), "firm", firm); err != nil { // and the person with it
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		d = start(before)
		n := add(d, "firm", Set{"name": "c"})
		if want := firm + 1 + int64(i); n != want {
			t.Fatalf("start %d: number %d, want %d", i, n, want)
		}
		if p := add(d, "person", Set{"firm": n}); p != int64(i)+2 {
			t.Fatalf("start %d: person %d", i, p)
		}
		card := add(d, "proposal", Set{"title": "x", "at": Now()})
		if card != int64(i)+1 {
			t.Fatalf("start %d: card %d", i, card)
		}
		if err := d.Forget(t.Context(), map[string][]int64{"firm": {n}, "proposal": {card}}); err != nil {
			t.Fatal(err)
		}
		if err := whole(t.Context(), d.write); err != nil {
			t.Fatal(err)
		}
		if _, err := d.write.ExecContext(t.Context(), `UPDATE sqlite_schema SET sql='' WHERE name='firm'`); err == nil {
			t.Fatal("the text of a table can still be written")
		}
		if err := d.Close(); err != nil {
			t.Fatal(err)
		}
		if i == 1 { // a copy knows them too
			if err := Backup(t.Context(), dir); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(d.Path+atRest, d.Path); err != nil {
				t.Fatal(err)
			}
		}
	}
	// What an app keeps on purpose is set aside instead of deleted, and that is an undo too.
	d = start(before)
	defer d.Close()
	if _, err := d.write.ExecContext(t.Context(), `CREATE TRIGGER odd_kept BEFORE DELETE ON odd BEGIN UPDATE odd SET name = 'aside' WHERE id = OLD.id; SELECT RAISE(IGNORE); END`); err != nil {
		t.Fatal(err)
	}
	kept, came := act(t.Context(), "takeIn")
	if _, err := d.Insert(kept, "odd", Set{"name": "bill"}); err != nil {
		t.Fatal(err)
	}
	kept, _ = act(t.Context(), "undo")
	if u, err := d.Undo(kept, came.ID()); err != nil || u.Back != 1 {
		t.Fatalf("set aside: %+v %v", u, err)
	}
	if n, _ := One[string](t.Context(), d, `SELECT name FROM odd`); n != "aside" {
		t.Fatalf("it is %q", n)
	}
	// Another has the place by now: nothing comes back, and an undo does not pass that off as done.
	id := add(d, "firm", Set{"name": "d"})
	ctx, a := act(t.Context(), "remove")
	if err := d.Delete(ctx, "firm", id); err != nil {
		t.Fatal(err)
	}
	add(d, "firm", Set{"name": "d"})
	ctx, _ = act(t.Context(), "undo")
	if u, err := d.Undo(ctx, a.ID()); fault.Of(err).Code != "nothing-back" {
		t.Fatal(u, err)
	}
}

func TestUndoTakesBackWhatNobodyChangedSince(t *testing.T) {
	d := open(t)
	ctx, a := act(t.Context(), "add")
	id, err := d.Insert(ctx, "firm", Set{"name": "Müller", "size": 4, "tags": []string{"x"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx2, b := act(t.Context(), "change")
	if err := d.Update(ctx2, "firm", id, Set{"name": "Mueller", "size": 5}); err != nil {
		t.Fatal(err)
	}
	ctx3, _ := act(t.Context(), "resize")
	if err := d.Update(ctx3, "firm", id, Set{"size": 9}); err != nil {
		t.Fatal(err)
	}
	// The name comes back, the size somebody set later stays.
	ctx4, _ := act(t.Context(), "undo")
	if _, err := d.Undo(ctx4, b.ID()); err != nil {
		t.Fatal(err)
	}
	f, err := One[firm](t.Context(), d, `SELECT * FROM firm WHERE id=?`, id)
	if err != nil || f.Name != "Müller" || *f.Size != 9 || f.Tags[0] != "x" {
		t.Fatalf("%+v %v", f, err)
	}
	if ctx5, _ := act(t.Context(), "undo"); true {
		if _, err := d.Undo(ctx5, b.ID()); err == nil {
			t.Fatal("undone twice")
		}
	}
	log, err := d.Log(t.Context(), LogQuery{}, "de")
	if err != nil || len(log) != 4 || log[2].Undone == 0 || log[0].ByName != "Mara" {
		t.Fatalf("%+v %v", log, err)
	}
	// Something hangs on the firm: its adding is not undone alone, and nothing is half done.
	if _, err := d.Insert(t.Context(), "person", Set{"firm": id, "name": "Eva"}); err != nil {
		t.Fatal(err)
	}
	ctx6, _ := act(t.Context(), "undo")
	if _, err := d.Undo(ctx6, a.ID()); err == nil {
		t.Fatal("a firm with people went")
	}
	if n, _ := One[int](t.Context(), d, `SELECT count(*) FROM firm`); n != 1 {
		t.Fatal("the firm is gone")
	}
}

func TestUndoBringsBackWhatWasDeleted(t *testing.T) {
	d := open(t)
	id, _ := d.Insert(t.Context(), "firm", Set{"name": "Weg"})
	p, _ := d.Insert(t.Context(), "person", Set{"firm": id, "name": "Eva"})
	if _, err := d.Insert(t.Context(), "link", Set{"a": id, "b": p}); err != nil {
		t.Fatal(err)
	}
	ctx, a := act(t.Context(), "delete")
	err := d.Do(ctx, func(ctx context.Context, tx *Tx) error {
		for _, q := range []string{`DELETE FROM link`, `DELETE FROM person`, `DELETE FROM firm`} {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, u := act(t.Context(), "undo")
	if got, err := d.Undo(ctx, a.ID()); err != nil || got.Back != 3 {
		t.Fatal(got, err)
	}
	if n, _ := One[int](t.Context(), d, `SELECT count(*) FROM person JOIN firm ON firm.id=person.firm JOIN link ON link.a=firm.id`); n != 1 {
		t.Fatal("not all of it is back")
	}
	// An undo is undone like anything else.
	ctx, _ = act(t.Context(), "undo")
	if _, err := d.Undo(ctx, u.ID()); err != nil {
		t.Fatal(err)
	}
	if n, _ := One[int](t.Context(), d, `SELECT count(*) FROM person`); n != 0 {
		t.Fatal("the undo was not undone")
	}
}

func TestLogIsOnlyAddedTo(t *testing.T) {
	d := open(t)
	ctx, _ := act(t.Context(), "add")
	if _, err := d.Insert(ctx, "firm", Set{"name": "A"}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`DELETE FROM kit_act`, `UPDATE kit_act SET by_name='x'`, `UPDATE kit_act SET note='x', by_name='x'`, `DELETE FROM kit_change`} {
		if _, _, err := d.Exec(t.Context(), q); err == nil {
			t.Fatalf("%s went through", q)
		}
	}
}

// What an act is about is often known only after its first write: the paper has its number once it is made.
func TestALateNoteReachesTheLog(t *testing.T) {
	d := open(t)
	ctx, a := act(t.Context(), "add")
	stands := func() string {
		s, _ := One[string](t.Context(), d, `SELECT ref||' '||note FROM kit_act WHERE id=?`, a.ID())
		return s
	}
	id, err := d.Insert(ctx, "firm", Set{"name": "A"})
	if err != nil {
		t.Fatal(err)
	}
	Note(ctx, "firm/1", "")
	if err := d.Update(ctx, "firm", id, Set{"name": "B"}); err != nil {
		t.Fatal(err)
	}
	if s := stands(); s != "firm/1 " {
		t.Errorf("after the next write: %q", s)
	}
	Note(ctx, "firm/2", "B") // the thing stands, the name was still missing
	if err := d.Noted(ctx); err != nil || stands() != "firm/1 B" {
		t.Errorf("at the end: %q %v", stands(), err)
	}
	Note(ctx, "firm/3", "C")
	if err := d.Noted(ctx); err != nil || stands() != "firm/1 B" {
		t.Errorf("what was said first does not stay: %q %v", stands(), err)
	}
}

func TestForgetLeavesTheEntryWithoutItsContent(t *testing.T) {
	d := open(t)
	ctx, a := act(t.Context(), "add")
	id, err := d.Insert(ctx, "firm", Set{"name": "Ben Müller"})
	if err != nil {
		t.Fatal(err)
	}
	Note(ctx, "firm/1", "Ben Müller")
	ctx, b := act(t.Context(), "rename")
	Note(ctx, "firm/1", "Ben Müller")
	if err := d.Update(ctx, "firm", id, Set{"name": "Ben Kurz"}); err != nil {
		t.Fatal(err)
	}
	ctx, _ = act(t.Context(), "forget")
	if err := d.Forget(ctx, map[string][]int64{"firm": {id}}, "firm/1"); err != nil {
		t.Fatal(err)
	}
	if n, _ := One[int](t.Context(), d, `SELECT (SELECT count(*) FROM kit_change WHERE before LIKE '%Ben%' OR after LIKE '%Ben%') + (SELECT count(*) FROM kit_act WHERE note LIKE '%Ben%') + (SELECT count(*) FROM firm)`); n != 0 {
		t.Fatal("something of them is left")
	}
	if es, _ := d.Log(t.Context(), LogQuery{}, "en"); len(es) != 3 || es[1].ByName != "Mara" {
		t.Fatalf("the entries: %+v", es)
	}
	ctx, _ = act(t.Context(), "undo")
	if u, err := d.Undo(ctx, b.ID()); fault.Of(err).Code != "nothing-back" {
		t.Fatalf("undone after all: %+v %v", u, err)
	}
	if _, err := d.write.ExecContext(t.Context(), `UPDATE kit_act SET note='x' WHERE id=?`, a.ID()); err == nil {
		t.Fatal("the log can be written over")
	}
}
