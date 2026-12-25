package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/idna"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/site"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// Pages for people without an account: a customer who asks something, opens an offer, picks a time.
// Front serves such a page, Visit the addresses it calls.
//
// What the kit says to them names neither "du" nor "Sie", so it fits the app's own tone.

// House is what visitors see of the company beside its name.
type House struct {
	// Website is the company's own, as a person gave it: its logo stands on the page.
	Website string
	// Privacy and Imprint are pages on the web; without an address there is no link.
	Privacy, Imprint string
}

// Door is an address anyone may call.
type Door struct {
	// At is its pattern: "POST /offer/api/{token}/accept".
	At string
	// PerMinute is how often one sender may call it.
	PerMinute int
	// Title names in the log what a visitor does here: "Angebot angenommen". Only a GET can do without.
	Title words.T
	// Most is how many bytes it takes; 64 KB when left out.
	Most int64
}

// Visitor is who calls. The request has what stands in the address: v.PathValue("token"), v.URL.Query().
type Visitor struct {
	*http.Request
	Lang string
}

// Visit opens an address to people without an account: JSON in (not with GET), JSON out. In ctx the
// person has no Sub and came by who.Visitor, and that is how the log names them.
//
// A fault below 500 is said to them as it is written, so write it for a stranger. Anything else is
// ours: they read that it did not work, and the reason goes into the app's own records.
func Visit[I, O any](k *Kit, mux *http.ServeMux, d Door, f func(ctx context.Context, v Visitor, in I) (O, error)) {
	takes := !strings.HasPrefix(d.At, "GET ")
	if d.PerMinute <= 0 || takes && d.Title.Empty() {
		panic(fmt.Sprintf("the address %q needs a limit, and a title for the log", d.At))
	}
	may, most := k.sparing(d.PerMinute), cmp.Or(d.Most, 64<<10)
	mux.HandleFunc(d.At, func(w http.ResponseWriter, r *http.Request) {
		out, err := func() (any, error) {
			if !may(r) {
				w.Header().Set("Retry-After", "60")
				return nil, tooOften
			}
			// The page calls it, also from inside a frame. Another website does not, not even to read.
			if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" && s != "none" {
				return nil, notFromThere
			}
			var in I
			if takes {
				if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
					return nil, notWhole
				}
				raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, most))
				if big := (*http.MaxBytesError)(nil); errors.As(err, &big) {
					return nil, tooMuch
				}
				if err == nil {
					err = json.Unmarshal(raw, &in)
				}
				if err != nil {
					return nil, notWhole.With(err)
				}
			}
			lang := langOf(r)
			ctx := who.With(r.Context(), who.Person{Via: who.Visitor, Lang: lang})
			if !d.Title.Empty() {
				ctx = store.Begin(ctx, &store.Act{Op: d.At, Title: d.Title})
			}
			return f(ctx, Visitor{r.WithContext(ctx), lang}, in)
		}()
		if err == nil {
			err = answer(w, r, op.Tidy(out))
		}
		if err != nil {
			k.sorry(w, r, err)
		}
	})
}

var (
	tooOften     = fault.New(429, "slow-down", "Das war viel auf einmal. | | Bitte in einer Minute noch einmal versuchen.", "That was a lot at once. | | Please try again in a minute.")
	tooMuch      = fault.New(413, "too-long", "Das ist zu viel auf einmal. | | Bitte etwas kürzer fassen.", "This is too much at once. | | Please make it a little shorter.")
	notWhole     = fault.New(400, "input", "Das kam nicht vollständig an. | | Bitte noch einmal versuchen.", "This did not arrive in full. | | Please try again.")
	notFromThere = fault.New(403, "other-site", "Das geht nur auf unserer eigenen Seite. | Eine andere Website hat es hier versucht. | Bitte unsere Seite direkt öffnen.", "This only works on our own page. | Another website tried it here. | Please open our page itself.")
	notHere      = fault.New(404, "gone", "Das ist hier nicht zu finden. | Vielleicht fehlt ein Stück des Links, oder er gilt nicht mehr. | Am besten den Link noch einmal aus der Nachricht öffnen, in der er kam.", "This is not to be found here. | A part of the link may be missing, or it no longer counts. | Best open the link again from the message it came in.")
	ours         = fault.New(500, "ours", "Das hat gerade nicht geklappt. | Der Fehler liegt bei uns. | Bitte gleich noch einmal versuchen.", "That did not work just now. | The mistake is ours. | Please try again in a moment.")
)

// forVisitors is what a stranger hears of an error: nothing of what is inside.
func (k *Kit) forVisitors(r *http.Request, err error) (fault.Said, int) {
	var f *fault.Fault
	switch said := errors.As(err, &f); {
	case said && f.Status < 500 && f.Status != http.StatusUnauthorized && f.Code != notHere.Code:
	case said && f.Code == notHere.Code, !said && errors.Is(err, store.ErrNone): // Missing speaks to people who can look for it
		f = notHere
	default:
		k.Log.Error("a visitor's call", "at", r.Pattern, "error", err) // never the address: it may hold a secret
		f = ours
	}
	s := f.Say(langOf(r))
	s.Raw, s.Op = "", ""
	return s, f.Status
}

func (k *Kit) sorry(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	s, status := k.forVisitors(r, err)
	raw, _ := json.Marshal(s)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

// plainly says it where no page of ours is there to show it.
func (k *Kit) plainly(w http.ResponseWriter, r *http.Request, err error) {
	s, status := k.forVisitors(r, err)
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, strings.Join(slices.DeleteFunc([]string{s.Error, s.Detail, s.Next}, func(x string) bool { return x == "" }), " "), status)
}

// sparing counts as Limit does and leaves the words to whoever asks.
func (k *Kit) sparing(perMinute int) func(r *http.Request) bool {
	type key struct{}
	gate := k.Limit(perMinute, func(_ http.ResponseWriter, r *http.Request) { *r.Context().Value(key{}).(*bool) = true })
	return func(r *http.Request) (let bool) {
		gate(silent{}, r.WithContext(context.WithValue(r.Context(), key{}, &let)))
		return let
	}
}

type silent struct{}

func (silent) Header() http.Header         { return http.Header{} }
func (silent) Write(b []byte) (int, error) { return len(b), nil }
func (silent) WriteHeader(int)             {}

// Front is a page for visitors: an entry of its own in the page's build, such as ask.html.
type Front struct {
	File string
	// Title says what one does there, before the company's name in the tab: "Frage stellen".
	Title words.T
	// PerMinute is how often one sender may open it; 60 when left out.
	PerMinute int
	// Inside names the websites that may show the page in a frame ("*": all); nil: none may. A name
	// counts with and without www.
	Inside func(ctx context.Context) []string
}

var (
	titleTag = regexp.MustCompile(`(?s)<title>.*?</title>`)
	langAttr = regexp.MustCompile(`<html lang="[^"]*"`)
)

// Front serves a page for visitors with the company's name in it, unknown to search engines:
//
//	mux.HandleFunc("GET /ask", k.Front(app.Front{File: "ask.html", Title: …}))
//
// It answers the same for every link. Whether a token is good says the address the page calls then.
func (k *Kit) Front(f Front) http.HandlerFunc {
	may, show := k.sparing(cmp.Or(f.PerMinute, 60)), k.front(f)
	return func(w http.ResponseWriter, r *http.Request) {
		if !may(r) {
			w.Header().Set("Retry-After", "60")
			k.plainly(w, r, tooOften)
			return
		}
		show(w, r, http.StatusOK, nil)
	}
}

// front writes the page. more is what it has to know beside the company.
func (k *Kit) front(f Front) func(w http.ResponseWriter, r *http.Request, status int, more map[string]any) {
	return func(w http.ResponseWriter, r *http.Request, status int, more map[string]any) {
		h := w.Header()
		h.Set("X-Robots-Tag", "noindex")
		h.Set("Referrer-Policy", "no-referrer") // the address may be the secret
		if k.App.UI == nil {
			http.Error(w, "this build has no page", http.StatusNotFound)
			return
		}
		raw, err := fs.ReadFile(k.App.UI, f.File)
		if err != nil {
			k.plainly(w, r, err)
			return
		}
		ctx, lang := r.Context(), langOf(r)
		if l := r.URL.Query().Get("lang"); l == "de" || l == "en" {
			lang = l
		}
		house := k.house(ctx)
		mark, err := k.mark(ctx, house)
		if err != nil {
			k.Log.Error("the logo for visitors", "error", err) // the name does it too
		}
		company := cmp.Or(k.Company(ctx), domain(house.Website))
		knows := map[string]any{
			"company": company, "title": map[string]string{"de": f.Title.De, "en": f.Title.En}, "logo": len(mark.Data) > 0,
			"website": webpage(house.Website), "privacy": webpage(house.Privacy), "imprint": webpage(house.Imprint),
		}
		maps.Copy(knows, more)
		about, err := json.Marshal(knows) // escapes < and >, so it cannot end the element it stands in
		if err != nil {
			k.plainly(w, r, err)
			return
		}
		name := strings.Join(slices.DeleteFunc([]string{f.Title.In(lang), company}, func(s string) bool { return s == "" }), " | ")
		tab := "data:," // else the browser looks for one, and finds the app's
		if len(mark.Data) > 0 {
			tab = "/visit/logo"
		}
		page := titleTag.ReplaceAllLiteralString(string(raw), "<title>"+html.EscapeString(name)+"</title>")
		page = langAttr.ReplaceAllLiteralString(page, `<html lang="`+lang+`"`)
		page = strings.Replace(page, "</head>", `<link rel="icon" href="`+tab+`" /><script type="application/json" id="house">`+string(about)+"</script></head>", 1)
		frames := "'none'"
		if f.Inside != nil {
			frames = ancestors(f.Inside(ctx))
		}
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' data: blob:; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors "+frames)
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", "no-cache")
		h.Set("Vary", "Accept-Language")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, page)
	}
}

// outside are the kit's own addresses without a sign-in.
func (k *Kit) outside(mux *http.ServeMux) {
	if k.App.House != nil {
		mux.HandleFunc("GET /visit/logo", k.Limit(120, func(w http.ResponseWriter, r *http.Request) {
			r.SetPathValue("domain", cmp.Or(domain(k.house(r.Context()).Website), "-"))
			if err := k.logo(w, r); err != nil {
				k.sorry(w, r, notHere)
			}
		}))
	}
	if k.App.Calendar != nil {
		mux.HandleFunc("GET /calendar/{file}", k.Limit(120, k.calendarFile))
	}
}

func (k *Kit) house(ctx context.Context) House {
	if k.App.House == nil {
		return House{}
	}
	return k.App.House(ctx, k)
}

// mark is the logo of the company's own website, if one was found; it is looked for in the background.
func (k *Kit) mark(ctx context.Context, h House) (logo, error) {
	d := domain(h.Website)
	if d == "" || site.Shared(d) {
		return logo{}, nil
	}
	x, err := k.kept(ctx, d)
	if err == nil && x.Until <= store.Now() && !k.Demo {
		err = k.Jobs.Add(ctx, "logo", d, d, time.Time{})
	}
	return x, err
}

// webpage is an address a link may lead to, or nothing.
func webpage(address string) string {
	if address = strings.TrimSpace(address); address != "" && !strings.Contains(address, "://") {
		address = "https://" + address
	}
	if u, err := url.Parse(address); err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
		return ""
	}
	return address
}

// domain is the name of a website without www, or nothing: müller.example becomes xn--mller-kva.example.
func domain(address string) string {
	u, err := url.Parse(webpage(address))
	if err != nil {
		return ""
	}
	d, err := idna.Lookup.ToASCII(strings.TrimPrefix(strings.ToLower(u.Hostname()), "www."))
	if err != nil || len(d) > 253 || !host.MatchString(d) {
		return ""
	}
	return d
}

// ancestors writes websites into the page's policy. What a person typed as their website adds nothing else to it.
func ancestors(sites []string) string {
	out := []string{"'self'"}
	for _, s := range sites {
		if strings.TrimSpace(s) == "*" {
			return "*"
		}
		d, u := domain(s), webpage(s)
		if d == "" {
			continue
		}
		p, _ := url.Parse(u)
		port := ""
		if p.Port() != "" {
			port = ":" + p.Port()
		}
		out = append(out, p.Scheme+"://"+d+port, p.Scheme+"://www."+d+port)
	}
	return strings.Join(out, " ")
}
