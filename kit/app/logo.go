package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/jobs"
	"github.com/eigen-hq/eigen-kit/live"
	"github.com/eigen-hq/eigen-kit/site"
	"github.com/eigen-hq/eigen-kit/store"
)

// The logos of companies, for Avatar.svelte: from their own websites, kept in x_logo.

var (
	host = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$`)
	icon = site.Icon // tests have no internet
	// The company's own website may run in the same cell.
	ownIcon = func(ctx context.Context, door, d string) ([]byte, string, error) {
		return site.Ours(door, d).Icon(ctx, d)
	}
)

type logo struct{ Mime, Data, Until string }

func (k *Kit) kept(ctx context.Context, domain string) (logo, error) {
	x, err := store.One[logo](ctx, k.DB, `SELECT mime, data, until FROM x_logo WHERE domain=?`, domain)
	if errors.Is(err, store.ErrNone) {
		err = nil
	}
	return x, err
}

// logo answers a company's logo, or 204 where there is none to show. The first time that is always so:
// it is looked for in the background, and the open pages hear when it is there.
func (k *Kit) logo(w http.ResponseWriter, r *http.Request) error {
	d := strings.TrimPrefix(strings.ToLower(r.PathValue("domain")), "www.")
	if len(d) > 253 || !host.MatchString(d) {
		return fault.New(400, "no-domain", "Das ist keine Internetadresse. | | Gemeint ist ein Name wie beispiel.de.", "This is no internet address. | | It takes a name such as example.com.")
	}
	h := w.Header()
	h.Set("Cache-Control", "private, max-age=3600")
	if site.Shared(d) {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	x, err := k.kept(r.Context(), d)
	if err != nil {
		return err
	}
	if x.Until <= store.Now() && !k.Demo { // the example asks nobody
		if err := k.Jobs.Add(r.Context(), "logo", d, d, time.Time{}); err != nil {
			return err
		}
	}
	if len(x.Data) == 0 {
		if x.Until == "" {
			h.Set("Cache-Control", "no-store")
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	h.Set("Content-Type", x.Mime)
	h.Set("Cache-Control", "private, max-age=86400")
	// A drawing can hold a program: opened on its own, it runs none.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	_, _ = io.WriteString(w, x.Data)
	return nil
}

// logos looks for them, a few at once.
func (k *Kit) logos() {
	var on sync.Map
	jobs.Handle(k.Jobs, "logo", 3, 1, func(ctx context.Context, d string) error {
		if _, busy := on.LoadOrStore(d, true); busy {
			return nil // somebody asked while it was on its way
		}
		defer on.Delete(d)
		x, err := k.kept(ctx, d)
		if err != nil || x.Until > store.Now() {
			return err
		}
		var data []byte
		var mime string
		if d == domain(k.house(ctx).Website) {
			data, mime, err = ownIcon(ctx, k.Config.URL, d)
		} else if own, e := publicsuffix.EffectiveTLDPlusOne(d); e != nil {
			err = site.ErrNone
		} else { // whoever runs a domain sees every name below it that is asked for, so none is: it could carry words out
			data, mime, err = icon(ctx, own)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		until := time.Now().AddDate(0, 0, 30)
		if err != nil && !errors.Is(err, site.ErrNone) {
			k.Log.Info("no logo today", "domain", d, "error", err)
			data, mime, until = []byte(x.Data), x.Mime, time.Now().AddDate(0, 0, 1)
		}
		if _, _, err := k.DB.Exec(ctx, `INSERT INTO x_logo (domain, mime, data, until) VALUES (?,?,coalesce(?,x''),?)
			ON CONFLICT(domain) DO UPDATE SET mime=excluded.mime, data=excluded.data, until=excluded.until`, d, mime, data, store.Time(until)); err != nil {
			return err
		}
		if len(data) > 0 && len(x.Data) == 0 {
			k.Hub.Send(live.Event{Name: "changed", Data: store.Changed{Tables: []string{"x_logo"}, Ref: "logo/" + d}})
		}
		return nil
	})
}
