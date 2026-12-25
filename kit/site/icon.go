package site

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// ErrNone says that a website has no icon that could stand for the company.
var ErrNone = errors.New("no icon that is good enough")

const (
	least = 48          // pixels: a smaller one is a blur
	most  = 2048        // pixels: a larger one is no icon
	sharp = 180         // pixels: enough for the largest place on a phone
	heavy = 256 << 10   // bytes of an icon
	asks  = 8           // icons looked at before it gives up
	slow  = time.Minute // for all of it
)

// Icon finds the picture a website on the internet gives itself, and its type: what a phone puts on
// its home screen, else what the browser shows in the tab. ErrNone: it has none worth showing.
func Icon(ctx context.Context, address string) (data []byte, mime string, err error) {
	return web.Icon(ctx, address)
}

// Icon is Icon by this reader.
func (r *Reader) Icon(ctx context.Context, address string) ([]byte, string, error) {
	ctx, cancel := context.WithTimeout(ctx, slow)
	defer cancel()
	address = strings.TrimSpace(address)
	doors := []string{address}
	if !strings.Contains(address, "://") {
		doors = []string{"https://" + address, "https://www." + address, "http://" + address}
	}
	left := asks
	var first error
	for _, door := range doors {
		h, err := r.head(ctx, door)
		if h.at == nil {
			first = cmp.Or(first, err)
			continue
		}
		if q, err := url.Parse(door); err == nil && slices.ContainsFunc(platforms, func(p string) bool { return under(h.at.Hostname(), p) && !under(q.Hostname(), p) }) {
			return nil, "", ErrNone
		}
		for _, from := range []func() []icon{
			func() []icon { return h.touch },
			func() []icon { return r.manifest(ctx, h.manifest) },
			func() []icon { return h.tab },
			// Where they lie without a word in the page.
			func() []icon {
				return []icon{{at: h.at.ResolveReference(&url.URL{Path: "/apple-touch-icon.png"})}, {at: h.at.ResolveReference(&url.URL{Path: "/favicon.ico"})}}
			},
		} {
			for _, i := range from() {
				if left--; left < 0 {
					return nil, "", ErrNone
				}
				raw, _, err := r.ask(ctx, i.at.String(), "image/*", heavy)
				if err != nil {
					continue
				}
				if raw, kind := check(raw); raw != nil {
					return raw, kind, nil
				}
			}
		}
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		if err == nil {
			return nil, "", ErrNone
		}
		first = cmp.Or(first, err)
	}
	// A page that is not there says as much as one without an icon; a server in trouble says nothing.
	if said := (answered{}); errors.As(first, &said) && said.status < 500 && said.status != http.StatusTooManyRequests {
		return nil, "", ErrNone
	}
	return nil, "", first
}

// platforms are where some companies' names lead instead of to a website: the icon there is not theirs.
var platforms = strings.Fields("facebook.com instagram.com linkedin.com xing.com youtube.com tiktok.com x.com google.com etsy.com ebay.de sedo.com sedoparking.com")

func under(host, domain string) bool { return host == domain || strings.HasSuffix(host, "."+domain) }

type icon struct {
	at   *url.URL
	size int // in pixels, as the page says
}

// head is what a page says about its icons.
type head struct {
	at         *url.URL // where the page is; nil: nobody answered
	touch, tab []icon
	manifest   *url.URL
}

// ask gets what lies at an address, up to so many bytes: more is an error.
func (r *Reader) ask(ctx context.Context, address, want string, bytes int64) ([]byte, *http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; reader/1.0)")
	req.Header.Set("Accept", want)
	res, err := r.http.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, bytes+1))
	switch {
	case err != nil:
		return nil, nil, err
	case res.StatusCode != 200:
		return nil, res, fmt.Errorf("%s: %w", address, answered{res.StatusCode, res.Header.Get("Content-Type")})
	case int64(len(raw)) > bytes:
		return raw[:bytes], res, fmt.Errorf("%s: more than %d bytes", address, bytes)
	}
	return raw, res, nil
}

func (r *Reader) head(ctx context.Context, address string) (head, error) {
	raw, res, err := r.ask(ctx, address, "text/html", 1<<20)
	if res == nil {
		return head{}, err
	}
	h := head{at: res.Request.URL}
	if res.StatusCode != 200 {
		return h, err
	}
	base, attr := h.at, func(t html.Token, key string) string {
		i := slices.IndexFunc(t.Attr, func(a html.Attribute) bool { return a.Key == key })
		if i < 0 {
			return ""
		}
		return strings.TrimSpace(t.Attr[i].Val)
	}
	for z := html.NewTokenizer(bytes.NewReader(raw)); ; {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		t := z.Token()
		if t.Data == "body" {
			break
		}
		at, err := base.Parse(attr(t, "href"))
		if err != nil || attr(t, "href") == "" || at.Scheme != "https" && at.Scheme != "http" {
			continue
		}
		if t.Data == "base" {
			base = at
		}
		if t.Data != "link" || strings.Contains(attr(t, "media"), "dark") { // it stands on a light plate
			continue
		}
		size := largest(attr(t, "sizes"))
		for _, rel := range strings.Fields(strings.ToLower(attr(t, "rel"))) {
			switch rel {
			case "apple-touch-icon", "apple-touch-icon-precomposed":
				h.touch = append(h.touch, icon{at, cmp.Or(size, sharp)})
			case "icon":
				if strings.HasSuffix(at.Path, ".svg") || strings.Contains(attr(t, "type"), "svg") {
					size = sharp
				}
				if size == 0 || size >= least {
					h.tab = append(h.tab, icon{at, size})
				}
			case "manifest":
				h.manifest = at
			}
		}
	}
	best(h.touch)
	best(h.tab)
	return h, nil
}

// manifest reads the icons of a web app manifest.
func (r *Reader) manifest(ctx context.Context, at *url.URL) (out []icon) {
	if at == nil {
		return nil
	}
	raw, res, err := r.ask(ctx, at.String(), "application/manifest+json, application/json", 256<<10)
	if err != nil {
		return nil
	}
	var m struct {
		Icons []struct{ Src, Sizes, Purpose string }
	}
	if json.Unmarshal(bytes.TrimPrefix(raw, []byte("\ufeff")), &m) != nil {
		return nil
	}
	for _, i := range m.Icons {
		u, err := res.Request.URL.Parse(i.Src)
		if err != nil || i.Src == "" || u.Scheme != "https" && u.Scheme != "http" || i.Purpose != "" && !strings.Contains(i.Purpose, "any") {
			continue // the others are only a shape, or have room around them that a phone cuts off
		}
		if size := largest(i.Sizes); size == 0 || size >= least {
			out = append(out, icon{u, size})
		}
	}
	best(out)
	return out
}

// best puts the smallest sharp one first, then the others by size.
func best(all []icon) {
	slices.SortStableFunc(all, func(a, b icon) int {
		if a.size >= sharp && b.size >= sharp {
			return cmp.Compare(a.size, b.size)
		}
		return cmp.Compare(b.size, a.size)
	})
}

// largest reads sizes="16x16 32x32"; 0 when it does not say.
func largest(sizes string) (n int) {
	for _, s := range strings.Fields(strings.ToLower(sizes)) {
		if s == "any" {
			return sharp
		}
		w, _, _ := strings.Cut(s, "x")
		x, _ := strconv.Atoi(w)
		n = max(n, x)
	}
	return n
}

// check looks at what came, whatever it was called: a picture a browser knows, large enough and
// about square. Out of an .ico it takes the largest PNG.
func check(raw []byte) ([]byte, string) {
	if bytes.HasPrefix(raw, []byte("\x00\x00\x01\x00")) {
		raw = inside(raw)
	}
	var c image.Config
	var kind string
	var err error
	switch {
	case bytes.HasPrefix(raw, []byte(pngs)):
		kind = "image/png"
		c, err = png.DecodeConfig(bytes.NewReader(raw))
	case bytes.HasPrefix(raw, []byte("\xff\xd8")):
		kind = "image/jpeg"
		c, err = jpeg.DecodeConfig(bytes.NewReader(raw))
	case bytes.HasPrefix(raw, []byte("GIF8")):
		kind = "image/gif"
		c, err = gif.DecodeConfig(bytes.NewReader(raw))
	case len(raw) > 30 && string(raw[:4]) == "RIFF" && string(raw[8:12]) == "WEBP":
		kind = "image/webp"
		c.Width, c.Height = webp(raw)
	default:
		if w, h := svg(raw); square(w, h) {
			return raw, "image/svg+xml"
		}
		return nil, ""
	}
	if err != nil || min(c.Width, c.Height) < least || max(c.Width, c.Height) > most || !square(float64(c.Width), float64(c.Height)) {
		return nil, ""
	}
	return raw, kind
}

func square(w, h float64) bool { return w > 0 && h > 0 && max(w, h) <= 1.25*min(w, h) }

const pngs = "\x89PNG\r\n\x1a\n"

// inside finds the largest PNG in an .ico.
func inside(ico []byte) (best []byte) {
	wide := 0
	for e := 6; e+16 <= len(ico) && e < 6+16*int(binary.LittleEndian.Uint16(ico[4:])); e += 16 {
		size, from := uint64(binary.LittleEndian.Uint32(ico[e+8:])), uint64(binary.LittleEndian.Uint32(ico[e+12:]))
		if from+size > uint64(len(ico)) || !bytes.HasPrefix(ico[from:from+size], []byte(pngs)) {
			continue
		}
		if c, err := png.DecodeConfig(bytes.NewReader(ico[from : from+size])); err == nil && c.Width > wide {
			best, wide = ico[from:from+size], c.Width
		}
	}
	return best
}

// webp reads the size out of the first part of a WebP, of which there are three kinds.
func webp(b []byte) (w, h int) {
	u := func(at int) int { return int(b[at]) | int(b[at+1])<<8 | int(b[at+2])<<16 }
	switch string(b[12:16]) {
	case "VP8X":
		return u(24) + 1, u(27) + 1
	case "VP8L":
		n := binary.LittleEndian.Uint32(b[21:])
		return int(n&0x3fff) + 1, int(n>>14&0x3fff) + 1
	case "VP8 ":
		return u(26) & 0x3fff, int(binary.LittleEndian.Uint16(b[28:])) & 0x3fff
	}
	return 0, 0
}

// svg reads the proportions of a drawing; 0 when it is none.
func svg(raw []byte) (w, h float64) {
	d := xml.NewDecoder(bytes.NewReader(raw))
	d.Strict = false
	d.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	for {
		t, err := d.Token()
		if err != nil {
			return 0, 0
		}
		e, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		if e.Name.Local != "svg" || e.Name.Space != "http://www.w3.org/2000/svg" {
			return 0, 0
		}
		for _, a := range e.Attr {
			n, _ := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(a.Value), "px"), 64)
			switch a.Name.Local {
			case "viewBox":
				if v := strings.FieldsFunc(a.Value, func(r rune) bool { return r == ' ' || r == ',' || r == '\n' || r == '\t' }); len(v) == 4 {
					w, _ = strconv.ParseFloat(v[2], 64)
					h, _ = strconv.ParseFloat(v[3], 64)
					return w, h
				}
			case "width":
				w = n
			case "height":
				h = n
			}
		}
		return w, h
	}
}
