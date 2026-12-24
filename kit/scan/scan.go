// Package scan opens a PDF someone sent: its words, the files inside it (an e-invoice travels that way)
// and, for a scan without words, pictures of its pages. PDFium does the reading in a WebAssembly
// sandbox, in a process of its own that ends right after: a broken or hostile file reaches nothing,
// and the memory is only used while a paper comes in.
package scan

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

// Command is the argument that turns the program into the reader.
const Command = "read-pdf"

// CacheDir holds the compiled reader. The image brings it along, so the first paper is as quick as
// the next and a small server never has to compile it.
var CacheDir = env("PDF_CACHE", os.TempDir()+"/pdf-cache")

func env(k, or string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return or
}

// File is a file inside the PDF.
type File struct {
	Name string
	Data []byte
}

// Paper is what a PDF holds.
type Paper struct {
	Pages int
	// Text of the first pages, in reading order.
	Text  string
	Files []File
	// Pictures of the first pages as JPEG, when asked for or when there are no words.
	Pictures [][]byte
}

// Scanned says that the pages are pictures: only a model can read them.
func (p Paper) Scanned() bool { return len(strings.Fields(p.Text)) < 8 }

const (
	maxPages    = 20
	maxPictures = 4
)

// ErrLocked says that the PDF wants a password.
var ErrLocked = errors.New("the PDF is locked with a password")

type request struct {
	PDF      []byte
	Pictures bool
}

type answer struct {
	Paper Paper
	Error string
}

// Read opens a PDF. pictures asks for pictures of its pages in any case.
func Read(ctx context.Context, pdf []byte, pictures bool) (Paper, error) {
	self, err := os.Executable()
	if err != nil {
		return Paper{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	var in, out bytes.Buffer
	if err := gob.NewEncoder(&in).Encode(request{pdf, pictures}); err != nil {
		return Paper{}, err
	}
	cmd := exec.CommandContext(ctx, self, Command)
	cmd.Env = []string{"PDF_CACHE=" + CacheDir, "GOMEMLIMIT=200MiB"}
	cmd.Stdin, cmd.Stdout = &in, &out
	if err := cmd.Run(); err != nil {
		return Paper{}, fmt.Errorf("read the PDF: %w", err)
	}
	var a answer
	if err := gob.NewDecoder(&out).Decode(&a); err != nil {
		return Paper{}, fmt.Errorf("read the PDF: %w", err)
	}
	switch a.Error {
	case "":
		return a.Paper, nil
	case ErrLocked.Error():
		return Paper{}, ErrLocked
	}
	return Paper{}, errors.New(a.Error)
}

// Main is the reader: one request in, one answer out. Without a request it only fills the cache,
// which is how the image is built.
func Main(in io.Reader, out io.Writer) error {
	var r request
	if err := gob.NewDecoder(in).Decode(&r); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	p, err := read(r)
	a := answer{Paper: p}
	if err != nil {
		a.Error = err.Error()
	}
	return gob.NewEncoder(out).Encode(a)
}

func read(r request) (p Paper, err error) {
	conf := wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling)
	if c, err := wazero.NewCompilationCacheWithDir(CacheDir); err == nil {
		conf = conf.WithCompilationCache(c)
	}
	pool, err := webassembly.Init(webassembly.Config{MaxIdle: 1, MaxTotal: 1, RuntimeConfig: conf})
	if err != nil {
		return p, err
	}
	i, err := pool.GetInstance(time.Minute)
	if err != nil || len(r.PDF) == 0 {
		return p, err
	}
	d, err := i.OpenDocument(&requests.OpenDocument{File: &r.PDF})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "password") {
			return p, ErrLocked
		}
		return p, err
	}
	n, err := i.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: d.Document})
	if err != nil {
		return p, err
	}
	p.Pages = n.PageCount
	page := func(k int) requests.Page {
		return requests.Page{ByIndex: &requests.PageByIndex{Document: d.Document, Index: k}}
	}
	var text strings.Builder
	for k := range min(p.Pages, maxPages) {
		t, err := i.GetPageText(&requests.GetPageText{Page: page(k)})
		if err != nil {
			continue
		}
		text.WriteString(strings.ReplaceAll(t.Text, "\r\n", "\n") + "\n\n")
	}
	p.Text = strings.TrimSpace(text.String())
	if f, err := i.GetAttachments(&requests.GetAttachments{Document: d.Document}); err == nil {
		for _, a := range f.Attachments {
			p.Files = append(p.Files, File{a.Name, a.Content})
		}
	}
	if !r.Pictures && !p.Scanned() {
		return p, nil
	}
	for k := range min(p.Pages, maxPictures) {
		pic, err := i.RenderPageInPixels(&requests.RenderPageInPixels{Page: page(k), Width: 1240, Height: 1754})
		if err != nil {
			return p, err
		}
		var b bytes.Buffer
		err = jpeg.Encode(&b, pic.Result.Image, &jpeg.Options{Quality: 82})
		pic.Cleanup()
		if err != nil {
			return p, err
		}
		p.Pictures = append(p.Pictures, b.Bytes())
	}
	return p, nil
}
