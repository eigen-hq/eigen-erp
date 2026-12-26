package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/who"
)

func one[T any](t *testing.T, d *DB, q string, args ...any) T {
	t.Helper()
	v, err := One[T](t.Context(), d, q, args...)
	if err != nil {
		t.Fatal(q, err)
	}
	return v
}

func put(t *testing.T, d *DB, table string, s Set) int64 {
	t.Helper()
	id, err := d.Insert(t.Context(), table, s)
	if err != nil {
		t.Fatal(table, err)
	}
	return id
}

func talk(t *testing.T, d *DB, ref string, turns ...[2]string) int64 {
	t.Helper()
	id := put(t, d, "kit_talk", Set{"sub": "m", "title": Short(turns[0][1]), "ref": ref, "at": Now(), "last_at": Now()})
	for _, x := range turns {
		raw, _ := json.Marshal(map[string]any{"role": x[0], "text": x[1]})
		put(t, d, "kit_turn", Set{"talk": id, "role": x[0], "body": string(raw), "at": Now()})
	}
	return id
}

// What is kept about somebody goes everywhere it stands, and what is about others stays.
func TestEraseFindsSomebodyEverywhere(t *testing.T) {
	d := open(t)
	const name = "Zoë Müller & Söhne"
	inner, _ := json.Marshal(map[string]string{"name": name}) // as a tool answers it
	mixed := talk(t, d, "", [2]string{"user", "Who owes us\nmoney?"}, [2]string{"assistant", "Nobody."}, [2]string{"user", "And who called?"}, [2]string{"tool", string(inner)}, [2]string{"assistant", "She did."}, [2]string{"user", "Thanks"})
	all := talk(t, d, "", [2]string{"user", "What about zoë  müller\n& söhne?"}, [2]string{"assistant", "All paid."})
	about := talk(t, d, "person/12", [2]string{"user", "How old is she?"})
	link := talk(t, d, "", [2]string{"user", "Who is new?"}, [2]string{"assistant", "[Her](#person/12)"})
	other := talk(t, d, "person/123", [2]string{"user", "And him, person/123? joe.zoe@firm.de"})
	card := put(t, d, "proposal", Set{"title": "Mail to Zoë Müller & Söhne", "input": "{}", "at": Now()})
	stays := put(t, d, "proposal", Set{"title": "Mail to Zoë Müllers", "input": "{}", "at": Now()})
	put(t, d, "kit_job", Set{"kind": "mail", "key": "1", "payload": `{"to":"zoe@firm.de"}`, "run_at": Now(), "at": Now()})
	put(t, d, "kit_job", Set{"kind": "mail", "key": "2", "payload": `{"to":"joe.zoe@firm.de"}`, "run_at": Now(), "at": Now()})
	ctx, _ := act(t.Context(), "add")
	Note(ctx, "firm/1", "zoe@firm.de")
	firm, err := d.Insert(ctx, "firm", Set{"name": "called by zoe@firm.de."})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Update(ctx, "firm", firm, Set{"name": "called"}); err != nil {
		t.Fatal(err)
	}
	link2 := put(t, d, "link", Set{"a": 1, "b": 2})
	put(t, d, "x_find", Set{"title": name})

	w, err := d.Erase(t.Context(), Gone{Rows: map[string][]int64{"link": {link2}, "x_find": {1}}, Refs: []string{"person/12"}, Words: []string{name, "zoe@firm.de", "a", ""}})
	if err != nil || w.Talks != 4 || w.Cards != 1 || w.Jobs != 1 {
		t.Fatalf("%+v %v", w, err)
	}
	for _, id := range []int64{all, about, link} {
		if n := one[int](t, d, `SELECT (SELECT count(*) FROM kit_talk WHERE id=?1)+(SELECT count(*) FROM kit_turn WHERE talk=?1)`, id); n != 0 {
			t.Error("a talk about them is still there", id)
		}
	}
	if n := one[int](t, d, `SELECT count(*) FROM kit_turn WHERE talk=?`, mixed); n != 3 {
		t.Error("of the other talk only the question about them goes", n)
	}
	if n := one[int](t, d, `SELECT count(*) FROM kit_turn WHERE talk=?`, other); n != 1 {
		t.Error("a talk about somebody else went")
	}
	if n := one[int](t, d, `SELECT count(*) FROM proposal WHERE id=?`, card); n != 0 {
		t.Error("the card is still there")
	}
	if n := one[int](t, d, `SELECT count(*) FROM proposal WHERE id=?`, stays); n != 1 {
		t.Error("a card about somebody else went")
	}
	if n := one[int](t, d, `SELECT count(*) FROM kit_change WHERE before LIKE '%zoe%' OR after LIKE '%zoe%'`); n != 0 {
		t.Error("the log still says it")
	}
	if s := one[string](t, d, `SELECT note FROM kit_act WHERE op='add'`); s != "" {
		t.Error("the log still names them", s)
	}
	if n := one[int](t, d, `SELECT count(*) FROM kit_job`); n != 1 {
		t.Error("jobs left", n)
	}
	for _, f := range []string{"app.db", "app.db-wal"} {
		raw, _ := os.ReadFile(filepath.Join(filepath.Dir(d.Path), f))
		if bytes.Contains(raw, []byte("Müller & Söhne")) || bytes.Contains(raw, []byte("by zoe@firm.de")) {
			t.Error(f, "still holds it")
		}
	}
}

// Where the law wants something to stay, its log stays too.
func TestEraseLeavesWhatHasToStay(t *testing.T) {
	d := open(t)
	ctx, _ := act(t.Context(), "add")
	id, err := d.Insert(ctx, "firm", Set{"name": "Erika Muster"})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Update(ctx, "firm", id, Set{"name": "Erika M."}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Erase(t.Context(), Gone{Words: []string{"Erika Muster"}, Kept: []string{"firm"}}); err != nil {
		t.Fatal(err)
	}
	if n := one[int](t, d, `SELECT count(*) FROM kit_change WHERE before LIKE '%Erika Muster%'`); n != 1 {
		t.Error("the log of what has to stay is gone")
	}
}

// The copy for backups does not outlive what is forgotten, nor does a damaged database put aside.
func TestEraseReachesTheCopies(t *testing.T) {
	d := open(t)
	id := put(t, d, "firm", Set{"name": "Erika Muster"})
	dir := filepath.Dir(d.Path)
	if err := Backup(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(d.Path+".damaged-20260101-000000", []byte("Erika Muster"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := d.Forget(t.Context(), map[string][]int64{"firm": {id}}); err != nil {
		t.Fatal(err)
	}
	all, _ := filepath.Glob(filepath.Join(dir, "*"))
	for _, f := range all {
		if raw, _ := os.ReadFile(f); bytes.Contains(raw, []byte("Erika Muster")) {
			t.Error(f, "still holds it")
		}
	}
	if d.copy == nil {
		t.Error("nobody makes the copy anew")
	}
}

// What follows a write waits until it is there for good.
func TestAfterRunsOnceItIsThrough(t *testing.T) {
	d := open(t)
	n := 0
	d.After(t.Context(), func(context.Context) { n++ })
	err := d.Do(t.Context(), func(ctx context.Context, _ *Tx) error {
		return d.Do(ctx, func(ctx context.Context, _ *Tx) error {
			d.After(ctx, func(ctx context.Context) {
				if _, _, err := d.Exec(ctx, `UPDATE kit_now SET forget=0`); err != nil {
					t.Error("what follows cannot write:", err)
				}
				n += 10
			})
			if n != 1 {
				t.Error("too early")
			}
			return nil
		})
	})
	if err != nil || n != 11 {
		t.Fatal(n, err)
	}
	_ = d.Do(t.Context(), func(ctx context.Context, _ *Tx) error {
		d.After(ctx, func(context.Context) { n = -1 })
		return context.Canceled
	})
	if n != 11 {
		t.Error("it ran although nothing was written")
	}
}

func TestAgeDeletesWhatHasHadItsTime(t *testing.T) {
	d := open(t)
	old := Time(time.Now().AddDate(-4, 0, 0))
	for _, at := range []string{old, Now()} {
		id := talk(t, d, "", [2]string{"user", "Hello"})
		if err := d.Update(t.Context(), "kit_talk", id, Set{"last_at": at}); err != nil {
			t.Fatal(err)
		}
		if _, _, err := d.Exec(t.Context(), `INSERT OR IGNORE INTO kit_person (sub) VALUES ('m')`); err != nil {
			t.Fatal(err)
		}
		if _, _, err := d.Exec(t.Context(), `INSERT INTO kit_session (hash, sub, created_at, seen_at) VALUES (?,'m',?,?)`, at, at, at); err != nil {
			t.Fatal(err)
		}
		for _, state := range []string{"done", "open"} {
			put(t, d, "proposal", Set{"title": "a card", "state": state, "at": at, "decided_at": at})
		}
		for _, state := range []string{"failed", "waiting"} {
			put(t, d, "kit_job", Set{"kind": state, "key": at, "state": state, "run_at": at, "at": at})
		}
		a := &Act{Op: "change", At: Parse(at)}
		ctx := Begin(t.Context(), a)
		Note(ctx, "", "Erika")
		firm, err := d.Insert(ctx, "firm", Set{"name": "a"})
		if err != nil {
			t.Fatal(err)
		}
		if err := d.Update(ctx, "firm", firm, Set{"name": "b"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Age(t.Context(), Keep{}); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM kit_talk`: 1, `SELECT count(*) FROM kit_turn`: 1, `SELECT count(*) FROM kit_session`: 1,
		`SELECT count(*) FROM proposal`: 3, `SELECT count(*) FROM kit_job`: 3,
		`SELECT count(*) FROM kit_change WHERE tbl='firm' AND before IS NOT NULL`: 1, `SELECT count(*) FROM kit_act WHERE note='Erika'`: 1,
		`SELECT count(*) FROM kit_act WHERE op='change'`: 2,
	} {
		if n := one[int](t, d, q); n != want {
			t.Errorf("%s: %d, not %d", q, n, want)
		}
	}
}

// Of somebody who left, what was theirs goes after a month, and their name after as long as the log knows more.
func TestAgeForgetsWhoLeft(t *testing.T) {
	d := open(t)
	for sub, days := range map[string]int{"here": -1, "last week": 7, "last summer": 180, "long ago": 1500} {
		at, gone := "", 0
		if days >= 0 {
			at, gone = Time(time.Now().AddDate(0, 0, -days)), 1
		}
		if _, _, err := d.Exec(t.Context(), `INSERT INTO kit_person (sub, username, name, email, groups, admin, lang, home, seen_at, gone, gone_at) VALUES (?1, ?1, ?1, ?1||'@firm.de', '["all"]', 1, 'de', 'de', 'x', ?2, ?3)`, sub, gone, at); err != nil {
			t.Fatal(err)
		}
		id := talk(t, d, "", [2]string{"user", "Hello"})
		if err := d.Update(t.Context(), "kit_talk", id, Set{"sub": sub}); err != nil {
			t.Fatal(err)
		}
		r := put(t, d, "routine", Set{"sub": sub, "title": "Look after " + sub, "task": "x", "time": "08:00", "at": Now()})
		put(t, d, "x_routine", Set{"id": r})
		if _, _, err := d.Exec(t.Context(), `INSERT INTO x_calendar VALUES (?1, ?1, ?1, ?1)`, sub); err != nil {
			t.Fatal(err)
		}
		a := &Act{Op: "add"}
		if _, err := d.Insert(Begin(who.With(t.Context(), who.Person{Sub: sub, Name: sub}), a), "firm", Set{"name": "a"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Age(t.Context(), Keep{}); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]string{
		`SELECT group_concat(sub) FROM (SELECT sub FROM kit_talk ORDER BY sub)`:                          "here,last week",
		`SELECT group_concat(sub) FROM (SELECT sub FROM routine ORDER BY sub)`:                           "here,last week",
		`SELECT count(*)||'' FROM x_routine`:                                                             "2",
		`SELECT group_concat(sub) FROM (SELECT sub FROM x_calendar ORDER BY sub)`:                        "here,last week",
		`SELECT group_concat(email) FROM (SELECT email FROM kit_person ORDER BY sub)`:                    "here@firm.de,,last week@firm.de,",
		`SELECT group_concat(name) FROM (SELECT name FROM kit_person ORDER BY sub)`:                      "here,last summer,last week,",
		`SELECT count(*)||'' FROM kit_change WHERE before LIKE '%Look after last summer%'`:               "0",
		`SELECT group_concat(by_name) FROM (SELECT by_name FROM kit_act WHERE op='add' ORDER BY by_sub)`: "here,last summer,last week,",
	} {
		if s := one[string](t, d, q); s != want {
			t.Errorf("%s: %q, not %q", q, s, want)
		}
	}
	l, err := d.Log(t.Context(), LogQuery{}, "en")
	if err != nil || len(l) != 4 {
		t.Fatal(l, err)
	}
	for _, e := range l {
		if e.BySub == "long ago" && e.ByName != "someone who has left" {
			t.Error("the log says", e.ByName)
		}
	}
	// An app that keeps books keeps their log, and who wrote them.
	if _, _, err := d.Exec(t.Context(), `UPDATE kit_person SET gone_at='2020-01-01T00:00:00.000Z' WHERE sub='last summer'`); err != nil {
		t.Fatal(err)
	}
	if err := d.Age(t.Context(), Keep{Talks: -1, Cards: -1, Log: -1}); err != nil {
		t.Fatal(err)
	}
	if s := one[string](t, d, `SELECT name FROM kit_person WHERE sub='last summer'`); s != "last summer" {
		t.Error("the name is gone from the books")
	}
}

// What is announced before somebody is forgotten is what goes, the cards about them too.
func TestCountsTheCardsThatGo(t *testing.T) {
	d := open(t)
	id := put(t, d, "firm", Set{"name": "Weg"})
	ref := fmt.Sprintf("firm/%d", id)
	put(t, d, "proposal", Set{"title": "Write to them", "input": "{}", "ref": ref, "at": Now()})
	g := Gone{Rows: map[string][]int64{"firm": {id}}, Refs: []string{ref}}
	said, err := d.Named(t.Context(), g)
	went, err2 := d.Erase(t.Context(), g)
	if err != nil || err2 != nil || said.Cards != 1 || went.Cards != 1 {
		t.Errorf("%v %v, announced %d, gone %d", err, err2, said.Cards, went.Cards)
	}
}
