package site

import (
	"bytes"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func drawn(w, h int) string {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)))
	return b.String()
}

// ico packs PNGs the way a favicon.ico does.
func ico(pics ...string) string {
	b, at := []byte{0, 0, 1, 0, byte(len(pics)), 0}, 6+16*len(pics)
	for _, p := range pics {
		b = append(b, make([]byte, 8)...)
		b = binary.LittleEndian.AppendUint32(b, uint32(len(p)))
		b = binary.LittleEndian.AppendUint32(b, uint32(at))
		at += len(p)
	}
	return string(b) + strings.Join(pics, "")
}

const drawing = `<?xml version="1.0"?><!-- by hand --><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M0 0h24v24z"/></svg>`

func TestIcon(t *testing.T) {
	var lie map[string]string // what lies where, for one website
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if lie["to"] != "" && r.URL.Path == "/" {
			http.Redirect(w, r, lie["to"], http.StatusFound)
			return
		}
		x, ok := lie[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
		}
		_, _ = io.WriteString(w, x)
	}))
	defer s.Close()
	u, _ := url.Parse(s.URL)
	port, _ := strconv.Atoi(u.Port())
	r := Ours("https://127.0.0.1", u.Host)
	r.port = uint16(port)
	r.http.Transport.(*http.Transport).TLSClientConfig = &tls.Config{InsecureSkipVerify: true}

	small, good, large, wide := drawn(32, 32), drawn(64, 64), drawn(200, 200), drawn(300, 60)
	for name, c := range map[string]struct {
		lie        map[string]string
		data, mime string
	}{
		"the phone's icon first": {map[string]string{
			"/":            `<head><base href="/a/"><link rel="icon" href="tab.png" sizes="64x64"><link rel=apple-touch-icon href="touch.png"></head>`,
			"/a/touch.png": large, "/a/tab.png": good}, large, "image/png"},
		"what is too small is passed over": {map[string]string{
			"/":           `<link rel="apple-touch-icon" href="/t.png"><link rel="manifest" href="/m/app.json">`,
			"/t.png":      small,
			"/m/app.json": `{"icons":[{"src":"mask.png","sizes":"512x512","purpose":"maskable"},{"src":"big.png","sizes":"512x512"},{"src":"fits.png","sizes":"192x192","purpose":"any maskable"}]}`,
			"/m/fits.png": large, "/m/big.png": good, "/m/mask.png": good}, large, "image/png"},
		"a drawing before a picture": {map[string]string{
			"/":       `<link rel="shortcut icon" href="/64.png" sizes="64x64"><link rel="icon" type="image/svg+xml" href="/i"><link rel="icon" href="/dark.svg" media="(prefers-color-scheme: dark)">`,
			"/64.png": good, "/i": drawing, "/dark.svg": "no"}, drawing, "image/svg+xml"},
		"the largest in an .ico":  {map[string]string{"/": "<p>Hello", "/favicon.ico": ico(small, large, good)}, large, "image/png"},
		"an icon without a page":  {map[string]string{"/favicon.ico": good}, good, "image/png"},
		"a letterhead is no icon": {map[string]string{"/": `<link rel="icon" href="/w.png">`, "/w.png": wide}, "", ""},
		"a page is no icon":       {map[string]string{"/": `<link rel="icon" href="/x.png">`, "/x.png": "<!doctype html><p>Not here"}, "", ""},
		"too heavy":               {map[string]string{"/": `<link rel="icon" href="/x.png">`, "/x.png": good + strings.Repeat(" ", heavy)}, "", ""},
		"cut off":                 {map[string]string{"/favicon.ico": ico(large)[:60]}, "", ""},
		"nothing at all":          {map[string]string{}, "", ""},
	} {
		lie = c.lie
		data, mime, err := r.Icon(t.Context(), s.URL)
		if string(data) != c.data || mime != c.mime || (c.data == "") != errors.Is(err, ErrNone) {
			t.Errorf("%s: %d bytes, %q, %v", name, len(data), mime, err)
		}
	}
	// Neither the page nor its icon leads anywhere inside.
	inside := "https://localhost:" + u.Port()
	lie = map[string]string{"to": inside + "/", "/favicon.ico": good}
	if _, _, err := r.Icon(t.Context(), s.URL); err == nil || !strings.Contains(err.Error(), "not on the internet") {
		t.Error("led inside:", err)
	}
	lie = map[string]string{"/": `<link rel="icon" href="` + inside + `/x.png">`, "/x.png": good}
	if data, _, err := r.Icon(t.Context(), s.URL); data != nil || !errors.Is(err, ErrNone) {
		t.Error("an icon from inside:", err)
	}
	if _, _, err := Icon(t.Context(), s.URL); err == nil || errors.Is(err, ErrNone) {
		t.Error("anyone's page:", err)
	}
}

func TestWebp(t *testing.T) {
	for name, raw := range map[string]string{
		"lossy":    "RIFF\x00\x00\x00\x00WEBPVP8 \x00\x00\x00\x00\x30\x01\x00\x9d\x01\x2a\x40\x00\x40\x00\x00",
		"lossless": "RIFF\x00\x00\x00\x00WEBPVP8L\x00\x00\x00\x00\x2f\x3f\xc0\x0f\x00\x00\x00\x00\x00\x00\x00",
		"extended": "RIFF\x00\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x10\x00\x00\x00\x3f\x00\x00\x3f\x00\x00\x00",
	} {
		if w, h := webp([]byte(raw)); w != 64 || h != 64 {
			t.Errorf("%s: %d x %d", name, w, h)
		}
	}
}
