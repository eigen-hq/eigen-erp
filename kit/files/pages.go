package files

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/scan"
)

// Widths are the sizes a page is drawn in, so that the same picture serves many screens.
var Widths = []int{600, 1200, 1800, 2400}

// room is how much the drawn pages may take on the disk. What was looked at longest ago goes first.
const room = 200 << 20

// Sizes says how large each page of a PDF is, in points.
func (f *Files) Sizes(ctx context.Context, x File) ([]scan.Size, error) {
	raw, err := f.kept(ctx, x, "pages.json", func(ctx context.Context, pdf *os.File) ([]byte, error) {
		s, err := scan.Sizes(ctx, pdf)
		if err != nil {
			return nil, err
		}
		return json.Marshal(s)
	})
	if err != nil {
		return nil, err
	}
	var out []scan.Size
	return out, json.Unmarshal(raw, &out)
}

// Page is one page of a PDF, counted from 1, as a JPEG at least this wide, as far as Widths go.
func (f *Files) Page(ctx context.Context, x File, page, width int) ([]byte, error) {
	for _, w := range Widths {
		if w >= width || w == Widths[len(Widths)-1] {
			width = w
			break
		}
	}
	return f.kept(ctx, x, fmt.Sprintf("%d-%d.jpg", page, width), func(ctx context.Context, pdf *os.File) ([]byte, error) {
		return scan.Picture(ctx, pdf, page, width)
	})
}

// drawn is where what was made from a content lies.
func (f *Files) drawn(sha string) string { return filepath.Join(filepath.Dir(f.dir), "pages", sha) }

// kept answers what was made from a PDF before, or makes it and keeps it.
func (f *Files) kept(ctx context.Context, x File, name string, draw func(ctx context.Context, pdf *os.File) ([]byte, error)) ([]byte, error) {
	if x.Mime != "application/pdf" {
		return nil, fault.New(400, "no-pdf", "Diese Datei hat keine Seiten, die ich zeigen kann. | Seiten zeige ich nur von einem PDF. | Lade sie herunter und öffne sie mit ihrem Programm.", "This file has no pages I can show. | I show pages of a PDF only. | Download it and open it with its own program.")
	}
	at := filepath.Join(f.drawn(x.SHA256), name)
	if raw, err := os.ReadFile(at); err == nil {
		_ = os.Chtimes(at, time.Now(), time.Now())
		return raw, nil
	}
	pdf, err := os.Open(f.Path(x.SHA256))
	if err != nil {
		return nil, fault.Missing("Diese Datei", "This file").With(err)
	}
	defer pdf.Close()
	raw, err := draw(ctx, pdf)
	switch {
	case errors.Is(err, scan.ErrLocked):
		return nil, fault.New(422, "pdf-locked", "Dieses PDF ist mit einem Passwort geschützt. | Ohne das Passwort kann ich es hier nicht zeigen. | Lade es herunter und öffne es mit dem Passwort.", "This PDF is protected with a password. | Without it I cannot show it here. | Download it and open it with the password.")
	case errors.Is(err, scan.ErrBroken):
		return nil, fault.New(422, "pdf-broken", "Dieses PDF ist beschädigt. | Vielleicht kam es nicht ganz an. | Lass es dir noch einmal schicken.", "This PDF is damaged. | It may not have arrived in full. | Ask for it to be sent once more.").With(err)
	case errors.Is(err, scan.ErrHeavy):
		return nil, fault.New(422, "pdf-heavy", "Dieses PDF ist zu aufwendig, um es hier zu zeigen. | Es braucht mehr Speicher oder Zeit, als diese App hat. | Lade es herunter und öffne es mit deinem PDF-Programm.", "This PDF is too much to show here. | It takes more memory or time than this app has. | Download it and open it with your PDF program.").With(err)
	case errors.Is(err, scan.ErrNoPage):
		return nil, fault.New(404, "no-page", "Diese Seite hat das PDF nicht. | | ", "This PDF has no such page. | | ")
	case err != nil && ctx.Err() == nil:
		return nil, fault.New(500, "pdf-not-shown", "Ich kann dieses PDF gerade nicht zeigen. | Die Datei selbst liegt sicher. | Versuch es noch einmal, oder lade sie herunter.", "I cannot show this PDF right now. | The file itself is safe. | Try again, or download it.").With(err)
	case err != nil:
		return nil, err
	}
	// What cannot be kept is made anew the next time.
	if os.MkdirAll(filepath.Dir(at), 0o700) == nil && write(at, raw) == nil {
		f.tidy()
	}
	if _, err := os.Stat(f.Path(x.SHA256)); err != nil {
		_ = os.RemoveAll(f.drawn(x.SHA256)) // forgotten meanwhile
	}
	return raw, nil
}

// write puts a file there whole or not at all.
func write(at string, raw []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(at), "in-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(raw)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), at)
}

// tidy keeps the drawn pages within their room.
func (f *Files) tidy() {
	type kept struct {
		path string
		size int64
		at   time.Time
	}
	var all []kept
	total := int64(0)
	_ = filepath.WalkDir(f.drawn(""), func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		if i, err := e.Info(); err == nil {
			all = append(all, kept{path, i.Size(), i.ModTime()})
			total += i.Size()
		}
		return nil
	})
	if total <= f.room {
		return
	}
	slices.SortFunc(all, func(a, b kept) int { return cmp.Compare(a.at.UnixNano(), b.at.UnixNano()) })
	for _, x := range all {
		if total <= f.room*9/10 {
			return
		}
		if os.Remove(x.path) == nil {
			total -= x.size
			_ = os.Remove(filepath.Dir(x.path)) // once it is empty
		}
	}
}
