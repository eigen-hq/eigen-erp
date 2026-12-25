// Package scan opens a PDF someone sent: its words, the files inside it (an e-invoice travels that way)
// and pictures of its pages, for a model or for a person who looks at it. PDFium does the reading in a WebAssembly
// sandbox, in a process of its own that ends right after: a broken or hostile file reaches nothing,
// and the memory is only used while a paper comes in.
package scan

import (
	"bufio"
	"bytes"
	"cmp"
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
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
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

// What one paper gives at most: no contract and no invoice comes near it, and one that is made to
// do harm fills nobody's memory.
const (
	maxPages    = 20 // are read for their words
	maxPictures = 4
	maxText     = 1 << 20  // of all these pages
	maxFiles    = 20       // files inside
	maxFile     = 10 << 20 // one of them
	maxInside   = 20 << 20 // all of them
	maxSizes    = 5000     // pages one can leaf through
	maxAnswer   = 48 << 20 // what the app takes from the reader
)

// ErrLocked says that the PDF wants a password, ErrBroken that it cannot be read at all, ErrNoPage
// that it has fewer pages, ErrHeavy that it takes more memory or time than there is.
var (
	ErrLocked = errors.New("the PDF is locked with a password")
	ErrBroken = errors.New("the PDF is damaged")
	ErrNoPage = errors.New("the PDF has no such page")
	ErrHeavy  = errors.New("the PDF takes too much to read")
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
	// Room is the sandbox's memory, Beside what the reader may take next to it, Seconds how long it
	// may keep a processor busy.
	Room, Beside int64
	Seconds      int
}

// answer comes in pieces: the paper first, then one file inside it after the other, so that a file
// that takes too much takes nothing else along. The last piece says that it is.
type answer struct {
	Paper Paper
	Sizes []Size
	Error string
	// Why is what the library said.
	Why string
	// Full says that more memory was wanted than there was.
	Full, Last bool
}

// Read opens a PDF. pictures asks for pictures of its pages in any case.
func Read(ctx context.Context, pdf []byte, pictures bool) (Paper, error) {
	a, err := ask(ctx, request{Pictures: pictures}, bytes.NewReader(pdf))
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
// 90 MB, a scan up to 170, the very first one that still compiles the reader 330.
var (
	slots = make(chan struct{}, 2)
	line  = make(chan struct{}, 1)
	warm  atomic.Bool
)

const heavy = 1 << 20 // bytes; so large are scans and photos

func enter(ctx context.Context, alone bool) (leave func(), err error) {
	n, in := 1, 0
	if alone {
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
	switch f := pdf.(type) {
	case *os.File:
		if s, err := f.Stat(); err == nil {
			r.Bytes = s.Size()
		}
	case *bytes.Reader:
		r.Bytes = f.Size()
	}
	alone := r.Bytes > heavy || !warm.Load()
	a, err := once(ctx, r, pdf, alone)
	if s, ok := pdf.(io.Seeker); ok && a.Full && !alone && ctx.Err() == nil {
		// It wanted more than its half. Alone it has all there is.
		if _, e := s.Seek(0, io.SeekStart); e == nil {
			a, err = once(ctx, r, pdf, true)
		}
	}
	return a, err
}

// plain has the reader compiled for every machine of a kind: what the image brings along must run on the
// one it is copied to, not only on the one that built it. Without it the compiled form uses instructions an
// older processor does not have (amd64), or is looked for under another name (arm64). The Dockerfile says
// the same when it compiles.
var plain = map[string]string{"amd64": "cpu.bmi1=off", "arm64": "cpu.atomics=off"}[runtime.GOARCH]

// once starts a reader and takes what it says.
func once(ctx context.Context, r request, pdf io.Reader, alone bool) (answer, error) {
	self, err := os.Executable()
	if err != nil {
		return answer{}, err
	}
	leave, err := enter(ctx, alone)
	if err != nil {
		return answer{}, err
	}
	defer leave()
	limit, own := memory()
	r.Room, r.Beside = share(limit, own, r.Bytes, alone)
	if r.Seconds == 0 {
		r.Seconds = 20
	}
	under, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	var in bytes.Buffer
	if err := gob.NewEncoder(&in).Encode(r); err != nil {
		return answer{}, err
	}
	cmd := exec.CommandContext(under, self, Command)
	cmd.Env = []string{"PDF_CACHE=" + CacheDir, "GODEBUG=" + plain}
	said := &start{}
	cmd.Stdin, cmd.Stderr = io.MultiReader(&in, pdf), said
	out, err := cmd.StdoutPipe()
	if err != nil {
		return answer{}, err
	}
	if err := cmd.Start(); err != nil {
		return answer{}, fmt.Errorf("read the PDF: %w", err)
	}
	a, came := collect(out)
	late := under.Err() != nil
	if !a.Last {
		cancel() // it may say more than anybody wants to hear
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return answer{}, ctx.Err() // whoever asked is gone
	}
	if !a.Last && (strings.Contains(said.String(), "out of memory") || strings.Contains(said.String(), "allocate memory")) {
		a.Full = true // the system said so, not the sandbox
	}
	switch {
	case came && a.Error == "":
		warm.Store(true)
		return a, nil
	case came:
		warm.Store(true)
		for _, known := range []error{ErrLocked, ErrBroken, ErrNoPage, ErrHeavy} {
			if a.Error == known.Error() {
				if a.Why == "" || a.Why == a.Error {
					return answer{Full: a.Full}, known
				}
				return answer{Full: a.Full}, fmt.Errorf("%w: %s", known, a.Why)
			}
		}
		return answer{Full: a.Full}, errors.New(a.Error)
	case a.Full || late || killed(err):
		return answer{Full: a.Full}, fmt.Errorf("%w: %w", ErrHeavy, err)
	}
	return answer{}, fmt.Errorf("read the PDF: %w: %s", err, said)
}

// collect takes the pieces of an answer. came says that the first is there: what it holds is whole.
func collect(from io.Reader) (a answer, came bool) {
	d := gob.NewDecoder(io.LimitReader(from, maxAnswer))
	if d.Decode(&a) != nil {
		return answer{}, false
	}
	for !a.Last {
		var more answer
		if d.Decode(&more) != nil {
			return a, true
		}
		a.Paper.Files = append(a.Paper.Files, more.Paper.Files...)
		a.Last, a.Full = more.Last, a.Full || more.Full
	}
	return a, true
}

// itself is what the reader takes before it has seen a paper, spare what the app may need meanwhile.
const (
	itself = 54 << 20
	spare  = 32 << 20
)

// share is what one reader may take of the container's memory: what the app itself leaves of it, or
// half of that where two may read at once. A program that takes more than there is ends the whole
// container, the app with it, so what does not fit is not read.
func share(limit, own, pdf int64, alone bool) (room, beside int64) {
	left, beside := limit-own-spare, 40<<20
	if !alone {
		left, beside = left/2, 20<<20
	}
	return min(max(left-itself-pdf-beside, 48<<20), maxRoom), beside
}

// memory says how much the container has and how much of it the app itself takes.
func memory() (limit, own int64) {
	limit, own = 384<<20, 64<<20 // the smallest an app of ours gets
	if raw, err := os.ReadFile("/sys/fs/cgroup/memory.max"); err == nil {
		if n, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64); err == nil {
			limit = n
		} else {
			limit = 1 << 30 // it says "max"
		}
	}
	if m := pages(); m != nil {
		own = m[1] - m[2]
	}
	return limit, own
}

// pages is how much memory this program has, in bytes: all, what is there, what it shares with files,
// code, 0, data. Only Linux says it.
func pages() []int64 {
	raw, err := os.ReadFile("/proc/self/statm")
	f := strings.Fields(string(raw))
	if err != nil || len(f) < 6 {
		return nil
	}
	m := make([]int64, len(f))
	for i := range f {
		n, err := strconv.ParseInt(f[i], 10, 64)
		if err != nil {
			return nil
		}
		m[i] = n * int64(os.Getpagesize())
	}
	return m
}

// start keeps the beginning of what a program says when it ends badly.
type start struct{ bytes.Buffer }

func (s *start) Write(p []byte) (int, error) {
	if room := 400 - s.Len(); room > 0 {
		s.Buffer.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// killed says that the system ended the reader: it used up its time or its memory.
func killed(err error) bool {
	var e *exec.ExitError
	if !errors.As(err, &e) {
		return false
	}
	w, ok := e.Sys().(syscall.WaitStatus)
	return ok && w.Signaled()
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
	enc := gob.NewEncoder(out)
	box := &sandbox{}
	if err := read(r, pdf.Bytes(), box, enc.Encode); err != nil {
		a := answer{Error: err.Error(), Full: box.full, Last: true}
		for _, known := range []error{ErrLocked, ErrBroken, ErrNoPage, ErrHeavy} {
			if errors.Is(err, known) {
				a.Error, a.Why = known.Error(), strings.TrimPrefix(err.Error(), known.Error()+": ")
			}
		}
		return enc.Encode(a)
	}
	return nil
}

// sandbox is the memory the PDF is read in, set aside once: the system gives it only as it is used,
// and growing would copy it and hold it twice. A paper that wants more is refused, not the app ended.
type sandbox struct {
	mem  []byte
	full bool // more was wanted
}

const maxRoom = 256 << 20

func (s *sandbox) Reallocate(size uint64) []byte {
	if size > uint64(cap(s.mem)) {
		s.full = true
		return nil
	}
	return s.mem[:size]
}
func (*sandbox) Free() {}

// wall ends the reader before it takes more than its share: the sandbox holds only what PDFium does,
// not the copies made of it. The system watches over both, and over the time.
func wall(r request) {
	if m := pages(); m != nil && r.Room > 0 {
		n := uint64(m[5] + r.Room + r.Beside)
		_ = syscall.Setrlimit(syscall.RLIMIT_DATA, &syscall.Rlimit{Cur: n, Max: n})
	}
	var used syscall.Rusage
	if r.Seconds > 0 && syscall.Getrusage(syscall.RUSAGE_SELF, &used) == nil {
		n := uint64(used.Utime.Sec+used.Stime.Sec) + uint64(r.Seconds) + 1
		_ = syscall.Setrlimit(syscall.RLIMIT_CPU, &syscall.Rlimit{Cur: n, Max: n})
	}
}

// read answers with say, in one piece or in several.
func read(r request, pdf []byte, box *sandbox, say func(any) error) error {
	conf := wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling)
	if c, err := wazero.NewCompilationCacheWithDir(CacheDir); err == nil {
		conf = conf.WithCompilationCache(c)
	}
	// The library would hand the sandbox the whole disk. It needs none of it.
	pool, err := webassembly.Init(webassembly.Config{MaxIdle: 1, MaxTotal: 1, RuntimeConfig: conf, FSConfig: wazero.NewFSConfig(),
		Context: experimental.WithMemoryAllocator(context.Background(), experimental.MemoryAllocatorFunc(func(_, _ uint64) experimental.LinearMemory {
			debug.SetGCPercent(10) // of what is mostly room nobody used yet
			box.mem = make([]byte, 0, cmp.Or(r.Room, maxRoom))
			return box
		}))})
	if err != nil {
		return err
	}
	wall(r)
	i, err := pool.GetInstance(time.Minute)
	if err != nil || len(pdf) == 0 {
		return err
	}
	d, err := i.OpenDocument(&requests.OpenDocument{FileReader: bytes.NewReader(pdf), FileReaderSize: int64(len(pdf))}) // not copied into the sandbox
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "password") {
			return ErrLocked
		}
		return box.why(ErrBroken, err)
	}
	n, err := i.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: d.Document})
	if err != nil {
		return box.why(ErrBroken, err)
	}
	switch r.Do {
	case "sizes":
		if n.PageCount == 0 {
			return ErrBroken
		}
		a := answer{Last: true}
		for k := range min(n.PageCount, maxSizes) {
			s, err := i.FPDF_GetPageSizeByIndex(&requests.FPDF_GetPageSizeByIndex{Document: d.Document, Index: k})
			if err != nil || s.Width <= 0 || s.Height <= 0 {
				a.Sizes = append(a.Sizes, Size{595, 842}) // a page that is damaged keeps its place
				continue
			}
			a.Sizes = append(a.Sizes, Size{s.Width, s.Height})
		}
		return say(a)
	case "picture":
		if r.Page < 1 || r.Page > n.PageCount {
			return ErrNoPage
		}
		s, err := i.FPDF_GetPageSizeByIndex(&requests.FPDF_GetPageSizeByIndex{Document: d.Document, Index: r.Page - 1})
		if err != nil {
			return box.why(ErrBroken, err)
		}
		w := float64(max(r.Width, 1))
		if s.Width > 0 && s.Height > 0 {
			w = min(w, math.Sqrt(maxPixels*s.Width/s.Height))
		}
		b, err := draw(i, d.Document, r.Page-1, max(int(w), 1), 0)
		if err != nil || box.full {
			return box.why(ErrBroken, err)
		}
		return say(answer{Paper: Paper{Pictures: [][]byte{b}}, Last: true})
	}
	p, err := paper(i, d.Document, n.PageCount, r.Pictures)
	if err != nil || box.full { // what is missing on a page for want of memory nobody would see
		return box.why(ErrBroken, err)
	}
	if err := say(answer{Paper: p}); err != nil {
		return err
	}
	if err := inside(i, d.Document, box, func(f File) error { return say(answer{Paper: Paper{Files: []File{f}}}) }); err != nil {
		return err
	}
	return say(answer{Full: box.full, Last: true})
}

// why names what went wrong: too much was wanted, or something else.
func (s *sandbox) why(or, err error) error {
	if s.full {
		or = ErrHeavy
	}
	if err == nil {
		return or
	}
	return fmt.Errorf("%w: %w", or, err)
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
		if text.Len() > maxText {
			break
		}
	}
	p.Text = strings.TrimSpace(strings.ToValidUTF8(text.String()[:min(text.Len(), maxText)], ""))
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

// inside gives the files a PDF holds, one after the other. How large one is shows only once it is
// unpacked, and what does not fit into the sandbox ends the reading of the rest.
func inside(i pdfium.Pdfium, doc references.FPDF_DOCUMENT, box *sandbox, give func(File) error) error {
	n, err := i.FPDFDoc_GetAttachmentCount(&requests.FPDFDoc_GetAttachmentCount{Document: doc})
	if err != nil {
		return nil // it holds none one could read
	}
	for k, all := 0, 0; k < min(n.AttachmentCount, maxFiles) && !box.full; k++ {
		a, err := i.FPDFDoc_GetAttachment(&requests.FPDFDoc_GetAttachment{Document: doc, Index: k})
		if err != nil {
			continue
		}
		var f File
		if n, err := i.FPDFAttachment_GetName(&requests.FPDFAttachment_GetName{Attachment: a.Attachment}); err == nil {
			f.Name = n.Name
		}
		c, err := i.FPDFAttachment_GetFile(&requests.FPDFAttachment_GetFile{Attachment: a.Attachment})
		if err != nil || len(c.Contents) == 0 || len(c.Contents) > maxFile || all+len(c.Contents) > maxInside {
			continue
		}
		f.Data = c.Contents
		all += len(f.Data)
		if err := give(f); err != nil {
			return err
		}
		runtime.GC() // before the next one takes as much
	}
	return nil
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
