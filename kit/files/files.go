// Package files keeps files as they came: named by their content's SHA-256,
// written once, never changed.
package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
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
	h := sha256.New()
	head := make([]byte, 512)
	n, err := io.ReadFull(r, head)
	if err != nil && n == 0 {
		return File{}, fault.Bad("Diese Datei ist leer. | | Nimm eine andere.", "This file is empty. | | Pick another one.")
	}
	head = head[:n]
	size, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(io.MultiReader(strings.NewReader(string(head)), r), Max+1))
	if err != nil {
		return File{}, err
	}
	if size > Max {
		return File{}, fault.New(413, "file-too-big", "Diese Datei ist zu groß. | Ich nehme Dateien bis 20 MB. | Teil sie auf oder schick eine kleinere Fassung.", "This file is too big. | I take files up to 20 MB. | Split it or send a smaller version.")
	}
	if err := tmp.Sync(); err != nil {
		return File{}, err
	}
	sha := hex.EncodeToString(h.Sum(nil))
	kind := http.DetectContentType(head)
	if t := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); t != "" && (strings.HasPrefix(kind, "text/plain") || kind == "application/octet-stream" || kind == "application/zip") {
		kind = t
	}
	out := File{SHA256: sha, Name: name, Mime: kind, Size: size, At: store.Now(), By: who.From(ctx).Sub}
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
		out.ID, err = f.db.Insert(ctx, "kit_file", store.Set{"sha256": sha, "name": name, "mime": kind, "size": size, "by_sub": out.By, "at": out.At})
		return err
	})
	return out, err
}

func (f *Files) Get(ctx context.Context, id int64) (File, error) {
	x, err := store.One[File](ctx, f.db, `SELECT id, sha256, name, mime, size, at, by_sub FROM kit_file WHERE id=?`, id)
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

// Age deletes what was left over: contents no file has any more, and what a stopped upload left behind.
func (f *Files) Age(ctx context.Context) error {
	var errs []error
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
