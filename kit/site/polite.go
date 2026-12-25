package site

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ErrClosed says that a website asks programs not to read this page (robots.txt).
var ErrClosed = errors.New("the website asks programs not to read this")

// Polite is Read for an address no person asked for by hand, such as one a program follows by itself:
// it first looks whether the website asks programs to stay away (robots.txt, RFC 9309).
func Polite(ctx context.Context, address string) (Page, error) { return web.Polite(ctx, address) }

// Polite is Polite by this reader.
func (r *Reader) Polite(ctx context.Context, address string) (Page, error) {
	u, err := url.Parse(withScheme(address))
	if err != nil {
		return Page{}, err
	}
	if ok, err := r.open(ctx, u); err != nil || !ok {
		return Page{}, or(err, ErrClosed)
	}
	p, err := r.Read(ctx, address)
	if err != nil {
		return p, err
	}
	// It may lead to another website, which has a word of its own.
	if at, err := url.Parse(p.URL); err == nil && at.Host != u.Host {
		if ok, err := r.open(ctx, at); err != nil || !ok {
			return Page{}, or(err, ErrClosed)
		}
	}
	return p, nil
}

func or(err, other error) error {
	if err != nil {
		return err
	}
	return other
}

// asked keeps for an hour what websites ask, so that three pages of one are one question.
var asked = struct {
	sync.Mutex
	of map[string]wish
}{of: map[string]wish{}}

type wish struct {
	rules []rule
	until time.Time
}

type rule struct {
	path  string
	allow bool
}

func (r *Reader) open(ctx context.Context, u *url.URL) (bool, error) {
	door := u.Scheme + "://" + u.Host
	asked.Lock()
	w, ok := asked.of[door]
	asked.Unlock()
	if !ok || time.Now().After(w.until) {
		raw, _, err := r.ask(ctx, door+"/robots.txt", "text/plain", 500<<10)
		w = wish{until: time.Now().Add(time.Hour)}
		switch said := (answered{}); {
		case errors.As(err, &said) && (said.status >= 500 || said.status == http.StatusTooManyRequests):
			w.rules = []rule{{path: "/"}} // in trouble: not now
		case errors.As(err, &said): // there is none: everything is open
		case err != nil && len(raw) == 0:
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
			return true, nil // nobody answered there; reading the page says why, or finds it by http
		default:
			w.rules = rulesOf(string(raw))
		}
		asked.Lock()
		if len(asked.of) > 1000 {
			clear(asked.of)
		}
		asked.of[door] = w
		asked.Unlock()
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	return may(w.rules, path), nil
}

// name is what this reader calls itself in site.go.
const name = "reader"

// rulesOf reads what a robots.txt asks of this reader: what is said to it by name, else what is said to all.
func rulesOf(text string) []rule {
	var all, mine []rule
	named, toAll, toMe, listing := false, false, false, false
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n") {
		line, _, _ = strings.Cut(line, "#")
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch k = strings.ToLower(strings.TrimSpace(k)); k {
		case "user-agent":
			if !listing {
				toAll, toMe = false, false
			}
			listing = true
			toAll = toAll || v == "*"
			if strings.EqualFold(v, name) {
				toMe, named = true, true
			}
		case "allow", "disallow":
			listing = false
			if v == "" {
				continue // nothing is closed
			}
			if toAll {
				all = append(all, rule{v, k == "allow"})
			}
			if toMe {
				mine = append(mine, rule{v, k == "allow"})
			}
		}
	}
	if named {
		return mine
	}
	return all
}

// may goes by the longest rule that fits a path; of two as long, the one that allows.
func may(rules []rule, path string) bool {
	ok, best := true, -1
	for _, x := range rules {
		if len(x.path) > best || len(x.path) == best && x.allow {
			if fits(x.path, path) {
				ok, best = x.allow, len(x.path)
			}
		}
	}
	return ok
}

func fits(pattern, path string) bool {
	if !strings.ContainsAny(pattern, "*$") {
		return strings.HasPrefix(path, pattern)
	}
	end := strings.HasSuffix(pattern, "$")
	q := strings.ReplaceAll(regexp.QuoteMeta(strings.TrimSuffix(pattern, "$")), `\*`, ".*")
	if end {
		q += "$"
	}
	re, err := regexp.Compile("^" + q)
	return err == nil && re.MatchString(path)
}
