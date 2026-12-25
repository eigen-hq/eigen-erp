package files

import (
	"bytes"
	"errors"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/scan"
	"github.com/eigen-hq/eigen-kit/store"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == scan.Command {
		if err := scan.Main(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

const two = "%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R 4 0 R]/Count 2>>endobj\n3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]>>endobj\n4 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 842 595]>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF"

func TestPages(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	db, err := store.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	f, err := New(db, filepath.Join(dir, "files"))
	if err != nil {
		t.Fatal(err)
	}
	x, err := f.Put(ctx, "offer.pdf", strings.NewReader(two))
	if err != nil {
		t.Fatal(err)
	}
	same, _ := f.Put(ctx, "the same.pdf", strings.NewReader(two))
	if s, err := f.Sizes(ctx, x); err != nil || len(s) != 2 || s[1] != (scan.Size{Width: 842, Height: 595}) {
		t.Fatal(s, err)
	}
	raw, err := f.Page(ctx, x, 2, 700)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := jpeg.DecodeConfig(bytes.NewReader(raw)); err != nil || c.Width != 1200 {
		t.Errorf("%+v %v", c, err)
	}
	all := func() (names []string) {
		_ = filepath.Walk(f.drawn(""), func(p string, i os.FileInfo, err error) error {
			if err == nil && !i.IsDir() {
				names = append(names, filepath.Base(p))
			}
			return nil
		})
		return names
	}
	if got := all(); len(got) != 2 || got[0] != "2-1200.jpg" || got[1] != "pages.json" {
		t.Errorf("kept: %q", got)
	}

	// What was looked at longest ago makes room.
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(filepath.Join(f.drawn(x.SHA256), "2-1200.jpg"), old, old)
	next, err := f.Page(ctx, x, 1, 1200)
	if err != nil {
		t.Fatal(err)
	}
	f.room = int64(len(raw) + len(next))
	f.tidy()
	if got := strings.Join(all(), " "); strings.Contains(got, "2-1200.jpg") || got == "" {
		t.Errorf("after tidying: %q", got)
	}

	for name, in := range map[string]string{"pdf-broken": "%PDF-1.4 and no more", "no-pdf": "Hello there"} {
		b, err := f.Put(ctx, "a", strings.NewReader(in))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Sizes(ctx, b); fault.Of(err).Code != name {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := f.Page(ctx, x, 3, 600); fault.Of(err).Code != "no-page" {
		t.Errorf("a page that is not there: %v", err)
	}

	// Two files with the same content: it stays until the last one goes, and nothing of it is left then.
	if err := f.Forget(ctx, x.ID); err != nil || len(all()) == 0 {
		t.Errorf("the other one lost its pages: %v", err)
	}
	if err := f.Forget(ctx, same.ID); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(f.drawn(x.SHA256)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("pages of a forgotten file: %v", err)
	}
	if _, err := f.Page(ctx, x, 1, 600); fault.Of(err).Status != 404 || len(all()) != 0 {
		t.Errorf("a forgotten file was drawn: %v %q", err, all())
	}
}
