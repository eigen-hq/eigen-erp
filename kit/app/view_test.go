package app

import (
	"context"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/scan"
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

const pdf = "%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF"

// A PDF is looked at page by page, by those who may open the file and nobody else.
func TestView(t *testing.T) {
	sent, open := 0, true
	a := notes(&sent)
	a.MayFile = func(context.Context, files.File) error {
		if !open {
			return fault.New(403, "not-yours", "Nein. | | ", "No. | | ")
		}
		return nil
	}
	k, err := New(t.Context(), a, slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	s := httptest.NewServer(k.Handler())
	defer s.Close()
	var body strings.Builder
	form := multipart.NewWriter(&body)
	f, _ := form.CreateFormFile("file", "contract.pdf")
	_, _ = io.WriteString(f, pdf)
	_ = form.Close()
	if res, err := http.Post(s.URL+"/api/files", form.FormDataContentType(), strings.NewReader(body.String())); err != nil || res.StatusCode != 200 {
		t.Fatal(res, err)
	}
	get := func(path string) (*http.Response, string) {
		t.Helper()
		res, err := http.Get(s.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res, string(b)
	}
	if res, b := get("/api/files/1/pages"); res.StatusCode != 200 || b != `{"pages":[{"width":595,"height":842}]}` {
		t.Error(res.StatusCode, b)
	}
	if res, b := get("/api/files/1/pages/1?width=600"); res.Header.Get("Content-Type") != "image/jpeg" || !strings.HasPrefix(b, "\xff\xd8") {
		t.Error(res.StatusCode, res.Header)
	}
	// The browser keeps a page, and asks each time whether it may still show it.
	tag := ""
	if res, _ := get("/api/files/1/pages/1?width=600"); !strings.Contains(res.Header.Get("Cache-Control"), "no-cache") {
		t.Error(res.Header)
	} else {
		tag = res.Header.Get("ETag")
	}
	again := func() int {
		return ask(k.Handler(), "GET", "/api/files/1/pages/1?width=600", "", "If-None-Match", tag).Code
	}
	if n := again(); n != 304 {
		t.Error("it is sent again", n)
	}
	if res, b := get("/api/files/1/pages/2?width=600"); res.StatusCode != 404 || !strings.Contains(b, "no-page") {
		t.Error(res.StatusCode, b)
	}
	open = false
	if n := again(); n != 403 {
		t.Error("who may no longer open it still gets it from the browser", n)
	}
	for _, path := range []string{"/api/files/1", "/api/files/1/pages", "/api/files/1/pages/1?width=600"} {
		if res, b := get(path); res.StatusCode != 403 || !strings.Contains(b, "not-yours") {
			t.Error(path, res.StatusCode, b)
		}
	}
}
