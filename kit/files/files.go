// Package files keeps files as they came: named by their content's SHA-256,
// written once, never changed.
package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// Max is the largest file taken.
const Max = 20 << 20

type File struct {
	ID     int64  `json:"id"`
	SHA256 string `json:"sha256"`
	Name   string `json:"name"`
	Mime   string `json:"mime"`
	Size   int64  `json:"size"`
	At     string `json:"at"`
	// By is who brought it; empty: the app itself, such as from a mail.
	By string `json:"-" db:"by_sub"`
	// Of is whose data it holds: only By opens such a copy.
	Of string `json:"-" db:"copy_of"`
}

type Files struct {
	db   *store.DB
	dir  string
	room int64
}

func New(db *store.DB, dir string) (*Files, error) {
	dir = filepath.Join(dir, "files")
	return &Files{db: db, dir: dir, room: room}, os.MkdirAll(dir, 0o700)
}

// Path is where a content lies.
func (f *Files) Path(sha string) string { return filepath.Join(f.dir, sha[:2], sha) }

// Put keeps a file. The same content twice takes its room once.
func (f *Files) Put(ctx context.Context, name string, r io.Reader) (File, error) {
	return f.Write(ctx, name, "", func(w io.Writer) error {
		n, err := io.Copy(w, io.LimitReader(r, Max+1))
		switch {
		case err != nil:
			return err
		case n == 0:
			return fault.Bad("Diese Datei ist leer. | | Nimm eine andere.", "This file is empty. | | Pick another one.")
		case n > Max:
			return fault.New(413, "file-too-big", "Diese Datei ist zu groß. | Ich nehme Dateien bis 20 MB. | Teil sie auf oder schick eine kleinere Fassung.", "This file is too big. | I take files up to 20 MB. | Split it or send a smaller version.")
		}
		return nil
	})
}

// written looks at what goes into a file on its way: its hash, its size, and the start that says what it is.
type written struct {
	hash.Hash
	size int64
	head []byte
}

func (w *written) Write(b []byte) (int, error) {
	w.size += int64(len(b))
	w.head = append(w.head, b[:min(len(b), 512-len(w.head))]...)
	return w.Hash.Write(b)
}

// Write keeps a file the app makes itself, however big it gets. of says whose data it is a copy of, such as
// person/12: then only who made it opens it, and it goes after a month.
func (f *Files) Write(ctx context.Context, name, of string, write func(w io.Writer) error) (File, error) {
	name = strings.TrimSpace(filepath.Base(strings.ReplaceAll(name, "\\", "/")))
	if name == "" || name == "." {
		name = "file"
	}
	tmp, err := os.CreateTemp(f.dir, "in-*")
	if err != nil {
		return File{}, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	w := &written{Hash: sha256.New()}
	if err := write(io.MultiWriter(tmp, w)); err != nil {
		return File{}, err
	}
	if err := tmp.Sync(); err != nil {
		return File{}, err
	}
	sha := hex.EncodeToString(w.Sum(nil))
	kind := http.DetectContentType(w.head)
	if t := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); t != "" && (strings.HasPrefix(kind, "text/plain") || kind == "application/octet-stream" || kind == "application/zip") {
		kind = t
	}
	out := File{SHA256: sha, Name: name, Mime: kind, Size: w.size, At: store.Now(), By: who.From(ctx).Sub, Of: of}
	// Content and row in one go: whoever forgets the same content meanwhile waits, and then sees that it is needed.
	err = f.db.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		if _, err := os.Stat(f.Path(sha)); err != nil {
			if err := os.MkdirAll(filepath.Dir(f.Path(sha)), 0o700); err != nil {
				return err
			}
			if err := os.Rename(tmp.Name(), f.Path(sha)); err != nil {
				return err
			}
		}
		var err error
		out.ID, err = f.db.Insert(ctx, "kit_file", store.Set{"sha256": sha, "name": name, "mime": kind, "size": w.size, "by_sub": out.By, "at": out.At, "copy_of": of})
		return err
	})
	return out, err
}

func (f *Files) Get(ctx context.Context, id int64) (File, error) {
	x, err := store.One[File](ctx, f.db, `SELECT id, sha256, name, mime, size, at, by_sub, copy_of FROM kit_file WHERE id=?`, id)
	if err != nil {
		return x, fault.Missing("Diese Datei", "This file").With(err)
	}
	return x, nil
}

func (f *Files) Read(ctx context.Context, id int64) (File, []byte, error) {
	x, err := f.Get(ctx, id)
	if err != nil {
		return x, nil, err
	}
	b, err := os.ReadFile(f.Path(x.SHA256))
	return x, b, err
}

// Forget deletes a file for good, its content and what was drawn from it once nothing else has the same.
func (f *Files) Forget(ctx context.Context, id int64) error {
	x, err := f.Get(ctx, id)
	if err != nil {
		return err
	}
	if _, _, err := f.db.Exec(ctx, `DELETE FROM kit_file WHERE id=?`, id); err != nil {
		return err
	}
	f.db.After(ctx, func(ctx context.Context) { // not before it is sure: a write that fails leaves the file as it was
		if err := f.drop(ctx, x.SHA256); err != nil {
			slog.Error("a file's content is still there, the night deletes it", "file", id, "error", err)
		}
	})
	return nil
}

// drop deletes a content nothing needs any more.
func (f *Files) drop(ctx context.Context, sha string) error {
	return f.db.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		n, err := store.One[int](ctx, f.db, `SELECT count(*) FROM kit_file WHERE sha256=?`, sha)
		if err != nil || n > 0 {
			return err
		}
		// The content first: a page being drawn right now looks for it before it stays.
		err = os.Remove(f.Path(sha))
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		return errors.Join(err, os.RemoveAll(f.drawn(sha)))
	})
}

// Copies is for how many days somebody can fetch a copy of what there is about a person.
const Copies = 30

// Age deletes copies nobody fetches any more, contents no file has, and what a stopped upload left behind.
func (f *Files) Age(ctx context.Context) error {
	var errs []error
	old, err := store.All[int64](ctx, f.db, `SELECT id FROM kit_file WHERE copy_of<>'' AND at<?`, store.Time(time.Now().AddDate(0, 0, -Copies)))
	errs = append(errs, err)
	for _, id := range old {
		errs = append(errs, f.Forget(ctx, id))
	}
	seen := map[string]bool{}
	for _, dir := range []string{f.dir, f.drawn("")} {
		_ = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
			name := filepath.Base(p)
			switch {
			case err != nil || p == dir:
			case strings.HasPrefix(name, "in-"):
				if i, err := e.Info(); err == nil && time.Since(i.ModTime()) > 24*time.Hour {
					errs = append(errs, os.Remove(p))
				}
			case len(name) == 2*sha256.Size && !seen[name]:
				seen[name] = true
				if n, err := store.One[int](ctx, f.db, `SELECT count(*) FROM kit_file WHERE sha256=?`, name); err != nil || n == 0 {
					errs = append(errs, err, f.drop(ctx, name))
				}
				if e.IsDir() {
					return filepath.SkipDir
				}
			}
			return ctx.Err()
		})
	}
	return errors.Join(errs...)
}

// Again lets the browser keep what it got and ask each time whether it may still show it: who loses the
// right to see a file does not find it in there.
func Again(w http.ResponseWriter, tag string) {
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", `"`+tag+`"`)
}

// Serve sends a file to the browser. Only pictures and PDFs open in the page, everything else downloads.
func (f *Files) Serve(w http.ResponseWriter, r *http.Request, id int64) error {
	x, err := f.Get(r.Context(), id)
	if err != nil {
		return err
	}
	file, err := os.Open(f.Path(x.SHA256))
	if err != nil {
		return err
	}
	defer file.Close()
	how := "attachment"
	if (strings.HasPrefix(x.Mime, "image/") && !strings.Contains(x.Mime, "svg")) || x.Mime == "application/pdf" {
		how = "inline"
	}
	w.Header().Set("Content-Type", x.Mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("Content-Disposition", mime.FormatMediaType(how, map[string]string{"filename": x.Name}))
	Again(w, x.SHA256)
	http.ServeContent(w, r, "", time.Time{}, file)
	return nil
}
