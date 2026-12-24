package store

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/eigen-hq/eigen-kit/who"
)

var things = Part{Name: "test", FS: fstest.MapFS{"001_things.sql": {Data: []byte(`
CREATE TABLE firm (id INTEGER PRIMARY KEY, name TEXT NOT NULL, size INTEGER, tags TEXT NOT NULL DEFAULT '[]');
CREATE TABLE person (id INTEGER PRIMARY KEY, firm INTEGER NOT NULL REFERENCES firm(id), name TEXT NOT NULL);
CREATE TABLE link (a INTEGER NOT NULL, b INTEGER NOT NULL, UNIQUE (a, b));
CREATE VIRTUAL TABLE x_find USING fts5(title, tokenize='trigram remove_diacritics 1');
`)}}}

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
	return Begin(who.With(ctx, who.Person{Sub: "m", Name: "Marcel", Via: who.Page}), a), a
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
	if err != nil || len(log) != 4 || log[2].Undone == 0 || log[0].ByName != "Marcel" {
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
	for _, q := range []string{`DELETE FROM kit_act`, `UPDATE kit_act SET by_name='x'`, `DELETE FROM kit_change`} {
		if _, _, err := d.Exec(t.Context(), q); err == nil {
			t.Fatalf("%s went through", q)
		}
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
	if es, _ := d.Log(t.Context(), LogQuery{}, "en"); len(es) != 3 || es[1].ByName != "Marcel" {
		t.Fatalf("the entries: %+v", es)
	}
	ctx, _ = act(t.Context(), "undo")
	if u, err := d.Undo(ctx, b.ID()); err != nil || u.Back != 0 {
		t.Fatalf("undone after all: %+v %v", u, err)
	}
	if _, err := d.write.ExecContext(t.Context(), `UPDATE kit_act SET note='x' WHERE id=?`, a.ID()); err == nil {
		t.Fatal("the log can be written over")
	}
}
