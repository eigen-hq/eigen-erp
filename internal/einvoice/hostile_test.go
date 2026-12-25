package einvoice

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/sales/salestest"
)

func good(t *testing.T) string {
	t.Helper()
	d := salestest.Plain()
	raw, err := Write(d, XRechnung)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// within runs f and says how long it took and how much it allocated; it does not wait longer than the limit.
func within(t *testing.T, limit time.Duration, f func()) (time.Duration, uint64, bool) {
	t.Helper()
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	at := time.Now()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(limit):
		return limit, 0, false
	}
	runtime.ReadMemStats(&b)
	return time.Since(at), b.TotalAlloc - a.TotalAlloc, true
}

// A number nobody could pay is refused at once.
func TestHugeNumberIsRefusedAtOnce(t *testing.T) {
	x := good(t)
	i := strings.Index(x, "GrandTotalAmount>") + len("GrandTotalAmount>")
	j := i + strings.Index(x[i:], "<")
	for _, e := range []int{1_000_000, 4_000_000, 16_000_000} {
		raw := []byte(x[:i] + fmt.Sprintf("1E%d", e) + x[j:])
		var err error
		took, mem, ok := within(t, 20*time.Second, func() { _, _, err = Read(raw) })
		t.Logf("a sum of 1E%d in a file of %d bytes: %v, %d MB, done %v, %v", e, len(raw), took, mem>>20, ok, err)
		if took > time.Second {
			t.Errorf("a bill of %d KB keeps the reader busy for %v (done: %v); 1E999999999 is as short", len(raw)>>10, took, ok)
			return
		}
	}
}

// A small file does not take up the machine.
func TestSmallFileSmallMemory(t *testing.T) {
	x := good(t)
	i := strings.Index(x, "<rsm:CrossIndustryInvoice") + len("<rsm:CrossIndustryInvoice")
	if i < 25 {
		t.Fatal(x[:200])
	}
	var ns strings.Builder
	for n := range 400 {
		fmt.Fprintf(&ns, ` xmlns:a%d="u%d"`, n, n)
	}
	j := strings.LastIndex(x, "</rsm:CrossIndustryInvoice>")
	raw := []byte(x[:i] + ns.String() + x[i:j] + strings.Repeat("<b/>", 4000) + x[j:])
	took, mem, ok := within(t, 60*time.Second, func() { _, _, _ = Read(raw) })
	t.Logf("%d KB of file, %d MB allocated, %v, %v", len(raw)>>10, mem>>20, took, ok)
	if mem > 200*uint64(len(raw)) {
		t.Errorf("a bill of %d KB takes %d MB (%d times its size), in the app's own process; it grows with the square of the file", len(raw)>>10, mem>>20, mem/uint64(len(raw)))
	}
}

func TestDeepFile(t *testing.T) {
	x := good(t)
	j := strings.LastIndex(x, "</rsm:CrossIndustryInvoice>")
	raw := []byte(x[:j] + strings.Repeat("<b>", 100000) + strings.Repeat("</b>", 100000) + x[j:])
	took, mem, ok := within(t, 60*time.Second, func() { _, _, _ = Read(raw) })
	t.Logf("deep: %d KB, %d MB, %v, %v", len(raw)>>10, mem>>20, took, ok)
}

func TestEntitiesAreNotRead(t *testing.T) {
	x := good(t)
	raw := []byte(strings.Replace(x, "<rsm:CrossIndustryInvoice", `<!DOCTYPE a [<!ENTITY x SYSTEM "file:///etc/passwd"><!ENTITY y "yyyyyyyy">]><rsm:CrossIndustryInvoice`, 1))
	raw = bytes.Replace(raw, []byte("Studio Nord GmbH"), []byte("Studio &x; &y;"), 1)
	d, _, err := Read(raw)
	if strings.Contains(d.Supplier.Name, "root:") || strings.Contains(d.Supplier.Name, "yyyy") {
		t.Errorf("%q %v", d.Supplier.Name, err)
	}
}
