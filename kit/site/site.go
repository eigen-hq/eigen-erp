// Package site reads web pages: what a company says about itself, and the company's own website,
// which may run in the same cell as the app.
package site

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html/charset"

	"github.com/eigen-hq/eigen-kit/mail"
)

// Page is a web page as text.
type Page struct {
	URL, Title, Text string
	// Links lead to other pages of the same website, in the page's order.
	Links []string
}

// Reader reads pages. Whoever names an address, a person, a mail or another page, it leads to the
// internet only: never into the cell, the office or the machine.
type Reader struct {
	http *http.Client
	// home is the host of the company's own website, door that of the app, port the only one used there.
	home, door string
	port       uint16
}

var web = reader("", "")

// Read reads a page on the internet. An address without https:// will do.
func Read(ctx context.Context, address string) (Page, error) { return web.Read(ctx, address) }

// Ours reads the company's own website. It may run in the same cell as the app, and there its name
// leads to the cell's front door by an address inside, which Read refuses. So this reader may also
// go to where the app's own public address (door, from APP_URL) leads, for this one website and by
// https: what stands there is what everyone sees who opens it. Everything else inside stays closed.
//
// It is for an address that a person gives as their own website, never for one from a mail or a page.
func Ours(door, address string) *Reader {
	home := ""
	if u, err := url.Parse(withScheme(address)); err == nil {
		home = u.Hostname()
	}
	if u, err := url.Parse(door); err == nil {
		door = u.Hostname()
	}
	return reader(home, door)
}

func reader(home, door string) *Reader {
	r := &Reader{home: home, door: door, port: 443}
	r.http = &http.Client{
		Timeout: 15 * time.Second,
		// No proxy from the environment: it would look the name up itself, and nothing here would see where it leads.
		Transport: &http.Transport{DialContext: r.dial, TLSHandshakeTimeout: 8 * time.Second, MaxIdleConnsPerHost: 2, IdleConnTimeout: 20 * time.Second},
		CheckRedirect: func(q *http.Request, via []*http.Request) error {
			if len(via) > 5 || q.URL.Scheme != "https" && q.URL.Scheme != "http" {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
	return r
}

// dial looks at the address the name led to, right before it connects. So neither a redirect nor a
// name that answers differently the second time gets past it.
func (r *Reader) dial(ctx context.Context, network, to string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(to)
	if err != nil {
		return nil, err
	}
	d := net.Dialer{Timeout: 8 * time.Second, ControlContext: func(ctx context.Context, _, address string, _ syscall.RawConn) error {
		a, err := netip.ParseAddrPort(address)
		if err != nil {
			return err
		}
		ip := a.Addr().Unmap()
		if public(ip) || a.Port() == r.port && same(host, r.home) && r.atDoor(ctx, ip) {
			return nil
		}
		return fmt.Errorf("%s leads to %s, which is not on the internet", host, ip)
	}}
	return d.DialContext(ctx, network, to)
}

var shared = netip.MustParsePrefix("100.64.0.0/10") // of providers and private networks (RFC 6598)

func public(ip netip.Addr) bool {
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !shared.Contains(ip)
}

// atDoor says whether the app's own public address leads to ip.
func (r *Reader) atDoor(ctx context.Context, ip netip.Addr) bool {
	if r.door == "" {
		return false
	}
	at, err := net.DefaultResolver.LookupNetIP(ctx, "ip", r.door)
	return err == nil && slices.ContainsFunc(at, func(x netip.Addr) bool { return x.Unmap() == ip })
}

func same(a, b string) bool {
	bare := func(s string) string { return strings.TrimPrefix(strings.ToLower(s), "www.") }
	return b != "" && bare(a) == bare(b)
}

func withScheme(address string) string {
	if address = strings.TrimSpace(address); !strings.Contains(address, "://") {
		return "https://" + address
	}
	return address
}

// Read reads one page.
func (r *Reader) Read(ctx context.Context, address string) (Page, error) {
	address = strings.TrimSpace(address)
	scheme, rest, named := strings.Cut(address, "://")
	if !named {
		rest = address
	}
	if named && (scheme != "http" || r.home == "") {
		return r.get(ctx, address)
	}
	p, err := r.get(ctx, "https://"+rest)
	var said answered
	if err == nil || errors.As(err, &said) || ctx.Err() != nil {
		return p, err
	}
	if p, e := r.get(ctx, "http://"+rest); e == nil { // some still have no https
		return p, nil
	}
	return Page{}, err
}

// answered is an answer that is no page.
type answered struct {
	status int
	kind   string
}

func (a answered) Error() string { return fmt.Sprintf("HTTP %d, %s", a.status, a.kind) }

var (
	titles = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	hrefs  = regexp.MustCompile(`(?i)<a\s[^>]*href\s*=\s*["']([^"'#]+)`)
	aside  = regexp.MustCompile(`(?is)<nav\b.*?</nav>|<svg\b.*?</svg>`)
)

func (r *Reader) get(ctx context.Context, address string) (Page, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return Page{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; reader/1.0)")
	req.Header.Set("Accept", "text/html")
	req.Header.Set("Accept-Language", "de,en;q=0.8")
	res, err := r.http.Do(req)
	if err != nil {
		return Page{}, err
	}
	defer res.Body.Close()
	kind := res.Header.Get("Content-Type")
	if res.StatusCode != 200 || !strings.Contains(kind, "html") {
		return Page{}, fmt.Errorf("%s: %w", address, answered{res.StatusCode, kind})
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return Page{}, err
	}
	if !utf8.Valid(raw) {
		e, _, _ := charset.DetermineEncoding(raw, kind)
		if b, err := e.NewDecoder().Bytes(raw); err == nil {
			raw = b
		}
	}
	text, at := string(raw), res.Request.URL
	p := Page{URL: at.String(), Text: mail.Plain(aside.ReplaceAllString(text, " "))}
	if m := titles.FindStringSubmatch(text); m != nil {
		p.Title = strings.Join(strings.Fields(html.UnescapeString(m[1])), " ")
	}
	seen := map[string]bool{p.URL: true}
	for _, m := range hrefs.FindAllStringSubmatch(text, 600) {
		u, err := at.Parse(strings.TrimSpace(html.UnescapeString(m[1])))
		if err != nil || u.Scheme != "https" && u.Scheme != "http" || !same(u.Hostname(), at.Hostname()) {
			continue
		}
		u.Fragment = ""
		if l := u.String(); !seen[l] {
			seen[l] = true
			p.Links = append(p.Links, l)
		}
	}
	return p, nil
}
