// Package scan opens a PDF someone sent: its words, the files inside it (an e-invoice travels that way)
// and pictures of its pages, for a model or for a person who looks at it. PDFium does the reading in a WebAssembly
// sandbox, in a process of its own that ends right after: a broken or hostile file reaches nothing,
// and the memory is only used while a paper comes in.
package scan

import (
	"bufio"
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"math"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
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

// ErrLocked says that the PDF wants a password, ErrBroken that it cannot be read at all, ErrNoPage
// that it has fewer pages.
var (
	ErrLocked = errors.New("the PDF is locked with a password")
	ErrBroken = errors.New("the PDF is damaged")
	ErrNoPage = errors.New("the PDF has no such page")
)

// Size is a page's size in points, 72 to the inch, the way one reads it: a turned page is wide.
type Size struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// request is what the reader is asked; the PDF itself follows it.
type request struct {
	// Do is empty to read the paper, or "sizes", or "picture" of one page, counted from 1.
	Do          string
	Pictures    bool
	Page, Width int
	// Bytes is how much follows, 0 when nobody knows.
	Bytes int64
}

type answer struct {
	Paper Paper
	Sizes []Size
	Error string
	// Why is what the library said.
	Why string
}

// Read opens a PDF. pictures asks for pictures of its pages in any case.
func Read(ctx context.Context, pdf []byte, pictures bool) (Paper, error) {
	a, err := ask(ctx, request{Pictures: pictures, Bytes: int64(len(pdf))}, bytes.NewReader(pdf))
	return a.Paper, err
}

// Sizes answers how large each page is and draws none.
func Sizes(ctx context.Context, pdf io.Reader) ([]Size, error) {
	a, err := ask(ctx, request{Do: "sizes"}, pdf)
	return a.Sizes, err
}

// Picture draws one page, counted from 1, as a JPEG so many pixels wide. A page that would take
// too much memory that way, such as a long receipt, comes narrower.
func Picture(ctx context.Context, pdf io.Reader, page, width int) ([]byte, error) {
	a, err := ask(ctx, request{Do: "picture", Page: page, Width: width}, pdf)
	if err != nil {
		return nil, err
	}
	if len(a.Paper.Pictures) == 0 {
		return nil, errors.New("the reader drew nothing")
	}
	return a.Paper.Pictures[0], nil
}

// Never more than two readers at once, and one that may take much is alone: a contract takes 60 to
// 90 MB, a scan up to 170, the very first one that still compiles the reader 330. The container has 384.
var (
	slots = make(chan struct{}, 2)
	line  = make(chan struct{}, 1)
	warm  atomic.Bool
)

const heavy = 1 << 20 // bytes; so large are scans and photos

func enter(ctx context.Context, bytes int64) (leave func(), err error) {
	n, in := 1, 0
	if bytes > heavy || !warm.Load() {
		n = cap(slots)
	}
	leave = func() {
		for range in {
			<-slots
		}
	}
	select { // one after the other, so that two who need all of it never wait for each other
	case line <- struct{}{}:
		defer func() { <-line }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	for range n {
		select {
		case slots <- struct{}{}:
			in++
		case <-ctx.Done():
			leave()
			return nil, ctx.Err()
		}
	}
	return leave, nil
}

func ask(ctx context.Context, r request, pdf io.Reader) (answer, error) {
	self, err := os.Executable()
	if err != nil {
		return answer{}, err
	}
	if f, ok := pdf.(*os.File); ok {
		if s, err := f.Stat(); err == nil {
			r.Bytes = s.Size()
		}
	}
	leave, err := enter(ctx, r.Bytes)
	if err != nil {
		return answer{}, err
	}
	defer leave()
	under, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	var in, out bytes.Buffer
	if err := gob.NewEncoder(&in).Encode(r); err != nil {
		return answer{}, err
	}
	cmd := exec.CommandContext(under, self, Command)
	// What the reader is compiled to must run on the machine it is copied to, not only on the one that
	// built the image: without this it uses instructions an older processor does not have.
	cmd.Env = []string{"PDF_CACHE=" + CacheDir, "GODEBUG=cpu.bmi1=off"}
	cmd.Stdin, cmd.Stdout = io.MultiReader(&in, pdf), &out
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return answer{}, ctx.Err() // whoever asked is gone
		}
		return answer{}, fmt.Errorf("read the PDF: %w", err)
	}
	warm.Store(true)
	var a answer
	if err := gob.NewDecoder(&out).Decode(&a); err != nil {
		return answer{}, fmt.Errorf("read the PDF: %w", err)
	}
	if a.Error == "" {
		return a, nil
	}
	for _, known := range []error{ErrLocked, ErrBroken, ErrNoPage} {
		if a.Error == known.Error() {
			if a.Why == "" || a.Why == a.Error {
				return answer{}, known
			}
			return answer{}, fmt.Errorf("%w: %s", known, a.Why)
		}
	}
	return answer{}, errors.New(a.Error)
}

// Main is the reader: one request in, one answer out. Without a request it only fills the cache,
// which is how the image is built.
func Main(in io.Reader, out io.Writer) error {
	var r request
	b := bufio.NewReader(in)
	err := gob.NewDecoder(b).Decode(&r)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	var pdf bytes.Buffer
	if err == nil {
		pdf.Grow(int(min(max(r.Bytes, 0), 64<<20)) + bytes.MinRead)
		if _, err := pdf.ReadFrom(b); err != nil {
			return err
		}
	}
	a, err := read(r, pdf.Bytes())
	if err != nil {
		a.Error = err.Error()
		for _, known := range []error{ErrLocked, ErrBroken, ErrNoPage} {
			if errors.Is(err, known) {
				a.Error, a.Why = known.Error(), strings.TrimPrefix(err.Error(), known.Error()+": ")
			}
		}
	}
	return gob.NewEncoder(out).Encode(a)
}

// room is the sandbox's memory, set aside once: the system gives it only as it is used, and growing
// would copy it and hold it twice. A paper that wants more than maxRoom is refused, not the app ended.
type room []byte

const maxRoom = 256 << 20

func (m room) Reallocate(size uint64) []byte {
	if size > uint64(cap(m)) {
		return nil
	}
	return m[:size]
}
func (room) Free() {}

func read(r request, pdf []byte) (a answer, err error) {
	conf := wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling)
	if c, err := wazero.NewCompilationCacheWithDir(CacheDir); err == nil {
		conf = conf.WithCompilationCache(c)
	}
	// The library would hand the sandbox the whole disk. It needs none of it.
	pool, err := webassembly.Init(webassembly.Config{MaxIdle: 1, MaxTotal: 1, RuntimeConfig: conf, FSConfig: wazero.NewFSConfig(),
		Context: experimental.WithMemoryAllocator(context.Background(), experimental.MemoryAllocatorFunc(func(_, _ uint64) experimental.LinearMemory {
			debug.SetGCPercent(10) // of what is mostly room nobody used yet
			return make(room, 0, maxRoom)
		}))})
	if err != nil {
		return a, err
	}
	i, err := pool.GetInstance(time.Minute)
	if err != nil || len(pdf) == 0 {
		return a, err
	}
	d, err := i.OpenDocument(&requests.OpenDocument{FileReader: bytes.NewReader(pdf), FileReaderSize: int64(len(pdf))}) // not copied into the sandbox
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "password") {
			return a, ErrLocked
		}
		return a, fmt.Errorf("%w: %w", ErrBroken, err)
	}
	n, err := i.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: d.Document})
	if err != nil {
		return a, err
	}
	switch r.Do {
	case "sizes":
		if n.PageCount == 0 {
			return a, ErrBroken
		}
		for k := range n.PageCount {
			s, err := i.FPDF_GetPageSizeByIndex(&requests.FPDF_GetPageSizeByIndex{Document: d.Document, Index: k})
			if err != nil || s.Width <= 0 || s.Height <= 0 {
				a.Sizes = append(a.Sizes, Size{595, 842}) // a page that is damaged keeps its place
				continue
			}
			a.Sizes = append(a.Sizes, Size{s.Width, s.Height})
		}
		return a, nil
	case "picture":
		if r.Page < 1 || r.Page > n.PageCount {
			return a, ErrNoPage
		}
		s, err := i.FPDF_GetPageSizeByIndex(&requests.FPDF_GetPageSizeByIndex{Document: d.Document, Index: r.Page - 1})
		if err != nil {
			return a, fmt.Errorf("%w: %w", ErrBroken, err)
		}
		w := float64(max(r.Width, 1))
		if s.Width > 0 && s.Height > 0 {
			w = min(w, math.Sqrt(maxPixels*s.Width/s.Height))
		}
		b, err := draw(i, d.Document, r.Page-1, max(int(w), 1), 0)
		if err != nil {
			return a, fmt.Errorf("%w: %w", ErrBroken, err)
		}
		a.Paper.Pictures = [][]byte{b}
		return a, nil
	}
	a.Paper, err = paper(i, d.Document, n.PageCount, r.Pictures)
	return a, err
}

// maxPixels of one picture: 32 MB while it is drawn.
const maxPixels = 8_200_000

func paper(i pdfium.Pdfium, doc references.FPDF_DOCUMENT, pages int, pictures bool) (Paper, error) {
	p := Paper{Pages: pages}
	var text strings.Builder
	for k := range min(p.Pages, maxPages) {
		t, err := i.GetPageText(&requests.GetPageText{Page: at(doc, k)})
		if err != nil {
			continue
		}
		text.WriteString(strings.ReplaceAll(t.Text, "\r\n", "\n") + "\n\n")
	}
	p.Text = strings.TrimSpace(text.String())
	if f, err := i.GetAttachments(&requests.GetAttachments{Document: doc}); err == nil {
		for _, a := range f.Attachments {
			p.Files = append(p.Files, File{a.Name, a.Content})
		}
	}
	if !pictures && !p.Scanned() {
		return p, nil
	}
	for k := range min(p.Pages, maxPictures) {
		b, err := draw(i, doc, k, 1240, 1754)
		if err != nil {
			return p, err
		}
		p.Pictures = append(p.Pictures, b)
	}
	return p, nil
}

func at(doc references.FPDF_DOCUMENT, k int) requests.Page {
	return requests.Page{ByIndex: &requests.PageByIndex{Document: doc, Index: k}}
}

// draw makes a picture of a page that fits into width and height; 0 leaves the height open. What
// someone filled into a form is on it.
func draw(i pdfium.Pdfium, doc references.FPDF_DOCUMENT, k, width, height int) ([]byte, error) {
	pic, err := i.RenderPageInPixels(&requests.RenderPageInPixels{Page: at(doc, k), Width: width, Height: height, RenderForm: true, Document: &doc, RenderFlags: enums.FPDF_RENDER_FLAG_ANNOT})
	if err != nil {
		return nil, err
	}
	defer pic.Cleanup()
	onWhite(pic.Result.Image)
	var b bytes.Buffer
	err = jpeg.Encode(&b, pic.Result.Image, &jpeg.Options{Quality: 82})
	return b.Bytes(), err
}

// onWhite lays a page on paper: where it uses transparency PDFium leaves the ground empty, and a
// JPEG would show that as black.
func onWhite(m *image.RGBA) {
	for p := m.Pix; len(p) >= 4; p = p[4:] {
		if a := uint32(p[3]); a < 255 {
			for c := range 3 {
				p[c] = uint8((uint32(p[c])*a + 255*(255-a)) / 255)
			}
			p[3] = 255
		}
	}
}
