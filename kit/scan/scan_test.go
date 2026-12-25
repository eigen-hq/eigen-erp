package scan

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == Command {
		if err := Main(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

// one is a PDF of one page with a sentence on it.
const one = `%PDF-1.4
1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj
2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj
3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]/Contents 4 0 R/Resources<</Font<</F1 5 0 R>>>>>>endobj
4 0 obj<</Length 98>>stream
BT /F1 18 Tf 72 720 Td (We meet on Monday at nine in the big room, bring the plan along.) Tj ET
endstream endobj
5 0 obj<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>endobj
trailer<</Root 1 0 R>>
%%EOF`

func TestRead(t *testing.T) {
	p, err := Read(context.Background(), []byte(one), false)
	if err != nil {
		t.Fatal(err)
	}
	if p.Pages != 1 || p.Scanned() || len(p.Pictures) != 0 || !strings.Contains(p.Text, "Monday at nine") {
		t.Errorf("%d pages, %d pictures, %q", p.Pages, len(p.Pictures), p.Text)
	}
	if p, err = Read(context.Background(), []byte(one), true); err != nil || len(p.Pictures) != 1 || !strings.HasPrefix(string(p.Pictures[0]), "\xff\xd8") {
		t.Errorf("%v, %d pictures", err, len(p.Pictures))
	}
	if _, err := Read(context.Background(), []byte("no PDF at all"), false); err == nil {
		t.Error("a text was read as a PDF")
	}
}

// three has an upright page that uses transparency, one that is turned, and a long receipt.
var three = func() string {
	page := func(n int, box, more string) string {
		return fmt.Sprintf("%d 0 obj<</Type/Page/Parent 2 0 R/MediaBox[%s]/Contents 6 0 R%s>>endobj\n", n, box, more)
	}
	return "%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R 4 0 R 5 0 R]/Count 3>>endobj\n" +
		page(3, "0 0 595 842", "/Group<</S/Transparency/CS/DeviceRGB>>/Resources<</ExtGState<</G<</ca 0.5>>>>>>") +
		page(4, "0 0 595 842", "/Rotate 90") + page(5, "0 0 200 9000", "") +
		"6 0 obj<</Length 41>>stream\n/G gs 1 0 0 rg 200 200 200 200 re f\nendstream endobj\ntrailer<</Root 1 0 R>>\n%%EOF"
}()

func TestSizes(t *testing.T) {
	got, err := Sizes(t.Context(), strings.NewReader(three))
	if want := []Size{{595, 842}, {842, 595}, {200, 9000}}; err != nil || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%v %v", got, err)
	}
	if _, err := Sizes(t.Context(), strings.NewReader("%PDF-1.4 and then nothing")); !errors.Is(err, ErrBroken) {
		t.Errorf("broken: %v", err)
	}
	f, err := os.Open("testdata/locked.pdf")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := Sizes(t.Context(), f); !errors.Is(err, ErrLocked) {
		t.Errorf("locked: %v", err)
	}
}

func TestPicture(t *testing.T) {
	for page, want := range map[int][2]int{1: {600, 849}, 2: {600, 424}, 3: {426, 19170}} {
		raw, err := Picture(t.Context(), strings.NewReader(three), page, 600)
		if err != nil {
			t.Fatal(page, err)
		}
		m, err := jpeg.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(page, err)
		}
		if b := m.Bounds(); abs(b.Dx()-want[0]) > 1 || abs(b.Dy()-want[1]) > 50 {
			t.Errorf("page %d: %v, not %v", page, b, want)
		}
		if r, g, b, _ := m.At(3, 3).RGBA(); min(r, g, b) < 0xf000 {
			t.Errorf("page %d: the paper is not white: %x %x %x", page, r, g, b)
		}
	}
	if _, err := Picture(t.Context(), strings.NewReader(three), 4, 600); !errors.Is(err, ErrNoPage) {
		t.Errorf("a page that is not there: %v", err)
	}
}

func abs(n int) int { return max(n, -n) }

// Two at once, a large one alone, and whoever went away takes no place.
func TestEnter(t *testing.T) {
	warm.Store(true)
	a, _ := enter(t.Context(), 1)
	b, _ := enter(t.Context(), 1)
	full, stop := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer stop()
	if _, err := enter(full, 1); err == nil {
		t.Error("three at once")
	}
	a()
	most, stop := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer stop()
	if _, err := enter(most, heavy+1); err == nil {
		t.Error("a large one beside another")
	}
	b()
	all, err := enter(t.Context(), heavy+1)
	if err != nil || len(slots) != cap(slots) {
		t.Errorf("a large one alone: %v, %d", err, len(slots))
	}
	all()
	if len(slots) != 0 {
		t.Error("a place was not given back")
	}
}
