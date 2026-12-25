package scan

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// objects writes a PDF of numbered objects; the first is its catalog.
func objects(objs map[int]string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	last := 0
	for n := range objs {
		last = max(last, n)
	}
	at := make([]int, last+1)
	for n := 1; n <= last; n++ {
		if o, ok := objs[n]; ok {
			at[n] = b.Len()
			fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, o)
		}
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", last+1)
	for n := 1; n <= last; n++ {
		if at[n] > 0 {
			fmt.Fprintf(&b, "%010d 00000 n \n", at[n])
		} else {
			b.WriteString("0000000000 65535 f \n")
		}
	}
	fmt.Fprintf(&b, "trailer\n<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", last+1, x)
	return b.Bytes()
}

func stream(from io.Reader, extra string) string {
	var b bytes.Buffer
	z, _ := zlib.NewWriterLevel(&b, zlib.BestSpeed)
	_, _ = io.Copy(z, from)
	_ = z.Close()
	return fmt.Sprintf("<</Length %d/Filter/FlateDecode%s>>stream\n%s\nendstream", b.Len(), extra, b.String())
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// paperOf is a page with a sentence on it, and whatever more is added.
func paperOf(more map[int]string) []byte {
	o := map[int]string{
		1: "<</Type/Catalog/Pages 2 0 R>>",
		2: "<</Type/Pages/Kids[3 0 R]/Count 1>>",
		3: "<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]/Resources<</Font<</F 5 0 R>>/XObject<</X 100 0 R>>>>/Contents 4 0 R>>",
		4: stream(strings.NewReader("BT /F 12 Tf 50 700 Td (We meet on Monday at nine in the big room, bring the plan along.) Tj ET"), ""),
		5: "<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>",
	}
	for n, s := range more {
		o[n] = s
	}
	return objects(o)
}

// with is a paper with files inside: name and what unpacks to the content.
func with(files ...any) []byte {
	more, names := map[int]string{}, ""
	for i := 0; i < len(files); i += 2 {
		n := 10 + i
		names += fmt.Sprintf("(%04d)%d 0 R", i, n)
		more[n] = fmt.Sprintf("<</Type/Filespec/F(%s)/UF(%s)/EF<</F %d 0 R>>>>", files[i], files[i], n+1)
		more[n+1] = files[i+1].(string)
	}
	more[1] = "<</Type/Catalog/Pages 2 0 R/Names<</EmbeddedFiles<</Names[" + names + "]>>>>>>"
	return paperOf(more)
}

func file(size int64) string {
	return stream(io.LimitReader(zeros{}, size), "/Type/EmbeddedFile")
}

// one reads a PDF the way the app does, in a container of 384 MB in which the app takes 64, and
// says how much memory the reader took at most.
func inContainer(t *testing.T, r request, pdf []byte, alone bool) (a answer, came bool, took int64) {
	t.Helper()
	r.Bytes = int64(len(pdf))
	r.Room, r.Beside = share(384<<20, 64<<20, r.Bytes, alone)
	if r.Seconds == 0 {
		r.Seconds = 20
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var in bytes.Buffer
	if err := gob.NewEncoder(&in).Encode(r); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(t.Context(), time.Minute)
	defer stop()
	c := exec.CommandContext(ctx, self, Command)
	c.Env, c.Stdin = []string{"PDF_CACHE=" + CacheDir, "GODEBUG=cpu.bmi1=off"}, io.MultiReader(&in, bytes.NewReader(pdf))
	said := &start{}
	c.Stderr = said
	out, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	a, came = collect(out)
	err = c.Wait()
	took = c.ProcessState.SysUsage().(*syscall.Rusage).Maxrss << 10
	t.Logf("%d MB; came %v, last %v, full %v, text %d, files %d, %q, %v %.80s", took>>20, came, a.Last, a.Full, len(a.Paper.Text), len(a.Paper.Files), a.Error, err, said)
	return a, came, took
}

// TestAPaperStaysInItsShare: whatever a PDF unpacks to, the reader ends before the container does,
// and what was read before is not lost.
func TestAPaperStaysInItsShare(t *testing.T) {
	if _, err := Read(t.Context(), []byte(one), false); err != nil { // fills the cache
		t.Fatal(err)
	}
	bill := stream(strings.NewReader("<Invoice/>"), "/Type/EmbeddedFile")
	many := []any{}
	for i := range 60 {
		many = append(many, fmt.Sprintf("%d.bin", i), file(20<<20))
	}
	forms := map[int]string{4: stream(strings.NewReader("/X Do"), "")}
	for i := range 28 {
		in := "/X Do /X Do"
		if i == 27 {
			in = "0 0 1 1 re f"
		}
		forms[100+i] = stream(strings.NewReader(in), fmt.Sprintf("/Type/XObject/Subtype/Form/BBox[0 0 595 842]/Resources<</XObject<</X %d 0 R>>>>", 101+i))
	}
	words := map[int]string{4: stream(strings.NewReader("BT /F 1 Tf 10 800 Td "+strings.Repeat("("+strings.Repeat("a", 64)+") Tj ", 60000)+"ET"), "")}
	for name, x := range map[string]struct {
		pdf   []byte
		r     request
		alone bool
		check func(t *testing.T, a answer, came bool)
	}{
		"a bill inside": {with("factur-x.xml", bill, "photo.bin", file(1<<20)), request{}, false, func(t *testing.T, a answer, _ bool) {
			if len(a.Paper.Files) != 2 || a.Paper.Files[0].Name != "factur-x.xml" || string(a.Paper.Files[0].Data) != "<Invoice/>" || len(a.Paper.Files[1].Data) != 1<<20 || a.Full {
				t.Error("a file inside is missing")
			}
		}},
		"one that is too large, then a bill": {with("film.bin", file(15<<20), "factur-x.xml", bill), request{}, true, func(t *testing.T, a answer, _ bool) {
			if len(a.Paper.Files) != 1 || string(a.Paper.Files[0].Data) != "<Invoice/>" {
				t.Error("the bill behind a large file is missing, or the large one came")
			}
		}},
		"one of 400 MB":               {with("x.bin", file(400<<20)), request{}, true, whole},
		"sixty of 20 MB":              {with(many...), request{}, true, whole},
		"sixty of 20 MB, two at once": {with(many...), request{}, false, whole},
		"forms in forms":              {paperOf(forms), request{}, true, heavyOne},
		"forms in forms, drawn":       {paperOf(forms), request{Do: "picture", Page: 1, Width: 1200}, true, heavyOne},
		"four million letters":        {paperOf(words), request{}, true, heavyOne},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, came, took := inContainer(t, x.r, x.pdf, x.alone)
			most := int64(384-64) << 20
			if !x.alone {
				most /= 2
			}
			if took > most {
				t.Errorf("the reader took %d MB, there are %d", took>>20, most>>20)
			}
			x.check(t, a, came)
		})
	}
}

// whole says that the page was read, whatever became of the files.
func whole(t *testing.T, a answer, came bool) {
	if !came || !strings.Contains(a.Paper.Text, "Monday at nine") || a.Error != "" {
		t.Error("what was read before the files is lost")
	}
	n := 0
	for _, f := range a.Paper.Files {
		n += len(f.Data)
	}
	if n > maxInside {
		t.Errorf("%d MB of files", n>>20)
	}
}

func heavyOne(t *testing.T, a answer, came bool) {
	if came && a.Error != ErrHeavy.Error() {
		t.Errorf("it was read, or says %q", a.Error)
	}
}

// TestAPaperEnds: one page can ask for hours of work. It gets its seconds.
func TestAPaperEnds(t *testing.T) {
	// A picture of 900 million points, drawn a thousand times.
	pdf := paperOf(map[int]string{
		4:   stream(strings.NewReader(strings.Repeat("q 500 0 0 800 0 0 cm /X Do Q ", 1000)), ""),
		100: stream(io.LimitReader(zeros{}, 30000*30000/8), "/Type/XObject/Subtype/Image/Width 30000/Height 30000/BitsPerComponent 1/ColorSpace/DeviceGray/Interpolate true"),
	})
	from := time.Now()
	a, came, _ := inContainer(t, request{Do: "picture", Page: 1, Width: 1200, Seconds: 1}, pdf, true)
	if took := time.Since(from); came || took > 20*time.Second {
		t.Errorf("after %v: %+v", took, a.Error)
	}
}

// TestTooMuch is the way an app sees it: a word it can act on, and the next paper is read as ever.
func TestTooMuch(t *testing.T) {
	forms := map[int]string{4: stream(strings.NewReader("/X Do"), ""), 100: stream(strings.NewReader(strings.Repeat("/X Do ", 9)), "/Type/XObject/Subtype/Form/BBox[0 0 595 842]/Resources<</XObject<</X 101 0 R>>>>")}
	for i := 101; i < 110; i++ {
		forms[i] = stream(strings.NewReader(strings.Repeat("/X Do ", 9)), fmt.Sprintf("/Type/XObject/Subtype/Form/BBox[0 0 595 842]/Resources<</XObject<</X %d 0 R>>>>", i+1))
	}
	forms[110] = stream(strings.NewReader("0 0 1 1 re f"), "/Type/XObject/Subtype/Form/BBox[0 0 595 842]")
	pdf := paperOf(forms)
	var all sync.WaitGroup
	for range 2 {
		all.Go(func() {
			if _, err := Read(t.Context(), pdf, false); !errors.Is(err, ErrHeavy) {
				t.Errorf("%v", err)
			}
		})
	}
	all.Wait()
	if _, err := Picture(t.Context(), bytes.NewReader(pdf), 1, 1200); !errors.Is(err, ErrHeavy) {
		t.Errorf("%v", err)
	}
	if p, err := Read(t.Context(), []byte(one), false); err != nil || !strings.Contains(p.Text, "Monday at nine") {
		t.Errorf("the next one: %v", err)
	}
	if len(slots) != 0 || len(line) != 0 {
		t.Error("a place in the line is still taken")
	}
	// A million pages that are one: as many as one can leaf through.
	s, err := Sizes(t.Context(), bytes.NewReader(paperOf(map[int]string{2: "<</Type/Pages/Kids[3 0 R]/Count 1000000>>"})))
	if err != nil || len(s) != maxSizes {
		t.Errorf("%d pages, %v", len(s), err)
	}
}

// TestShare: what a reader may take is what the app leaves of its container.
func TestShare(t *testing.T) {
	const mb = 1 << 20
	for _, x := range []struct {
		limit, own, pdf int64
		alone           bool
	}{{384, 40, 1, true}, {384, 40, 1, false}, {384, 100, 40, true}, {512, 60, 1, true}, {512, 60, 1, false}, {1024, 60, 1, true}, {384, 200, 1, true}} {
		room, beside := share(x.limit*mb, x.own*mb, x.pdf*mb, x.alone)
		n := int64(1)
		if !x.alone {
			n = 2
		}
		if all := x.own*mb + n*(itself+room+beside+x.pdf*mb); all > x.limit*mb || room < 48*mb || room > maxRoom {
			t.Errorf("%+v: %d MB of room, %d in all", x, room/mb, all/mb)
		}
	}
}
