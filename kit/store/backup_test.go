package store

import (
	"os"
	"testing"
)

func TestADamagedDatabaseComesBackFromItsCopy(t *testing.T) {
	dir := t.TempDir()
	d, err := Open(t.Context(), dir, things)
	if err != nil {
		t.Fatal(err)
	}
	ctx, _ := act(t.Context(), "add")
	for range 400 {
		if _, err := d.Insert(ctx, "firm", Set{"name": "Müller", "size": 4}); err != nil {
			t.Fatal(err)
		}
	}
	// The app runs on while the copy is made, and a second one takes the first one's place.
	for range 2 {
		if err := Backup(t.Context(), dir); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Insert(ctx, "firm", Set{"name": "Later"}); err != nil {
		t.Fatal(err)
	}
	d.Close()
	raw, err := os.ReadFile(d.Path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 4096; i < len(raw)-4096; i++ {
		raw[i] = byte(i * 7)
	}
	if err := os.WriteFile(d.Path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if d, err = Open(t.Context(), dir, things); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if n, err := One[int](t.Context(), d, `SELECT count(*) FROM firm`); err != nil || n != 400 {
		t.Fatalf("%d firms are back, %v", n, err)
	}
	type counted struct {
		N uint32 `json:"n"`
	}
	if c, err := One[counted](t.Context(), d, `SELECT count(*) AS n FROM firm`); err != nil || c.N != 400 {
		t.Fatalf("%v %v", c, err)
	}
}
