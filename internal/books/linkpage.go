package books

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/speedata/barcode/qr"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/einvoice"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/pay"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// The page a customer sees behind their link: one paper, and what they can do about it. It is written
// here as a whole, so it works without a script and is there at once on a phone. It looks like the
// company's letter and carries no name of ours. Opening it changes nothing: a mail scanner that follows
// links, or a browser that loads ahead, cannot say yes.

var (
	//go:embed linkpage.html
	pageHTML string
	//go:embed linkpage.css
	pageCSS string
	//go:embed linkpage.js
	pageJS string

	customerPage = template.Must(template.New("page").Parse(pageHTML))
)

// guestPage is what one of these pages shows.
type guestPage struct {
	Lang, Nonce, At string
	CSS, Colors     template.CSS
	JS              template.JS
	// View is paper, yes (say it once more), back (withdraw) or word (only a message).
	View  string
	Page  paper.Page
	Rows  []row
	Logo  string
	Title string
	// Head and Under say how it stands, Tone colors it: ok, warn or nothing.
	Head, Sum, Under, Tone string
	Can, Private           bool
	Quote                  bool
	Terms                  string // the notice of withdrawal
	Back                   bool   // they may withdraw here
	Pay                    *payHere
	Keep                   string // the way back with what was ticked
	Data                   bool   // there is an e-invoice
	With                   []numbered
	Next, NextName         string // the paper that counts in place of this one
	Mail                   string
	Said                   string
	// Wrong is what is missing in a form, Open the form it belongs to, In what they typed.
	Wrong, Open string
	In          saying
	Seller      sales.Seller
}

// T picks the words in the paper's language.
func (p guestPage) T(de, en string) string { return text(de, en).In(p.Lang) }

// numbered is a file that goes along, by its place.
type numbered struct {
	N    int
	Name string
}

// row is a line of the paper; an optional one can be taken here.
type row struct {
	paper.Position
	N     int
	Price string // what an optional line adds
	Taken bool
}

// payHere is what a banking app wants to know.
type payHere struct {
	Name, IBAN, Raw, BIC, Sum, Plain, Text, Early string
	Size                                          int
	Code                                          string
}

// Public adds the customers' pages: the only addresses here that ask for no sign-in.
func (b *Books) Public(mux *http.ServeMux) {
	look, act := b.guests(90, b.showPage), b.guests(12, b.sayPage)
	mux.Handle("GET /p/{token}", look)
	mux.Handle("POST /p/{token}", act)
	mux.Handle("GET /p/{token}/{file}", b.guests(120, b.pageFile))
	// Our own page asks this without its sign-in, to learn whether people outside get here at all.
	mux.Handle("GET /p/here", b.guests(30, func(w http.ResponseWriter, _ *http.Request) error {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}))
	mux.HandleFunc("GET /p/letter.ttf", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "font/ttf")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(paper.Font()))
	})
}

// quiet swallows the answer of the kit's limit, which speaks to programs: people get a page.
type quiet struct {
	http.ResponseWriter
	slow bool
}

func (q *quiet) WriteHeader(int)             { q.slow = true }
func (q *quiet) Write(p []byte) (int, error) { return len(p), nil }

// guests wraps what people without an account may call: so often a minute, seen by no search engine,
// kept by nobody on the way.
func (b *Books) guests(perMinute int, f func(http.ResponseWriter, *http.Request) error) http.Handler {
	in := b.Limit(perMinute, func(w http.ResponseWriter, r *http.Request) {
		w = w.(*quiet).ResponseWriter
		if fromOutside(r) {
			b.reached(r.Context())
		}
		err := f(w, r)
		switch {
		case err == nil || errors.Is(err, context.Canceled):
		case errors.Is(err, errNoLink):
			b.word(w, r, http.StatusNotFound, text("Diese Seite gibt es nicht.", "There is no such page."),
				text("Vielleicht ist der Link abgelaufen, oder er ist nicht ganz angekommen. Antworten Sie einfach auf die Mail, aus der Sie ihn haben.", "The link may be over, or it did not arrive in full. Simply reply to the mail you have it from."))
		default:
			// The address opens the paper, so the log gets only its fingerprint.
			b.Log.Error("customer's page", "link", hashOf(r.PathValue("token"))[:12], "error", err)
			b.word(w, r, http.StatusInternalServerError, text("Das hat gerade nicht geklappt.", "That did not work just now."),
				text("Es ist nichts passiert. Versuchen Sie es in ein paar Minuten noch einmal, oder antworten Sie einfach auf die Mail.", "Nothing has happened. Try again in a few minutes, or simply reply to the mail."))
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
		h.Set("Cache-Control", "no-store")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		// The kit's Referrer-Policy: same-origin stays. It tells other sites nothing, and with no-referrer
		// older browsers send their form without an origin, which the check against foreign sites refuses.
		q := &quiet{ResponseWriter: w}
		in(q, r)
		if q.slow {
			b.word(w, r, http.StatusTooManyRequests, text("Einen Moment bitte.", "One moment please."),
				text("Das waren viele Aufrufe auf einmal. In einer Minute geht es weiter.", "That was a lot at once. It goes on in a minute."))
		}
	})
}

// fromOutside says whether somebody on the internet got here without a sign-in. The cell's entry adds
// the caller as the last one. An IPv6 address proves nothing: devices beside the cell have such ones too.
func fromOutside(r *http.Request) bool {
	x := r.Header.Get("X-Forwarded-For")
	if x == "" || r.Header.Get("Cookie") != "" || r.Header.Get("X-Auth-Request-User") != "" || r.Header.Get("X-Auth-Request-Email") != "" {
		return false
	}
	a, err := netip.ParseAddr(strings.TrimSpace(x[strings.LastIndex(x, ",")+1:]))
	a = a.Unmap()
	return err == nil && a.Is4() && a.IsGlobalUnicast() && !a.IsPrivate() && !netip.MustParsePrefix("100.64.0.0/10").Contains(a)
}

// sendPage writes the page. Nothing on it comes from anywhere else, and only what we wrote runs.
func (b *Books) sendPage(w http.ResponseWriter, status int, p guestPage) error {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	p.Nonce, p.CSS, p.JS = base64.StdEncoding.EncodeToString(raw), template.CSS(pageCSS), template.JS(pageJS) //nolint:gosec // our own files
	var out bytes.Buffer
	if err := customerPage.Execute(&out, p); err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", fmt.Sprintf("default-src 'none'; img-src 'self' data:; font-src 'self'; connect-src 'self'; style-src 'nonce-%s'; script-src 'nonce-%s'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'", p.Nonce, p.Nonce))
	w.WriteHeader(status)
	_, _ = w.Write(out.Bytes())
	return nil
}

// word is a page with nothing but a message. It names nobody: not even whether there was a paper.
func (b *Books) word(w http.ResponseWriter, r *http.Request, status int, head, under words.T) {
	l := words.Pick(r.Header.Get("Accept-Language"))
	p := guestPage{Lang: l, View: "word", Title: head.In(l), Head: head.In(l), Under: under.In(l), Colors: colorsOf("")}
	if err := b.sendPage(w, status, p); err != nil {
		b.Log.Error("customer's page", "error", err)
	}
}

func (b *Books) showPage(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	p, err := b.guestPage(r, numbers(q["with"]))
	if err != nil {
		return err
	}
	switch {
	case q.Get("do") == "yes" && p.Can:
		p.View = "yes"
	case q.Get("do") == "back" && p.Back:
		p.View = "back"
	case q.Get("said") == "ask":
		p.Said = p.T("Ihre Frage ist angekommen. Wir melden uns per Mail bei Ihnen.", "Your question has arrived. We will get back to you by mail.")
	}
	return b.sendPage(w, http.StatusOK, p)
}

// sayPage takes a form. Only a person who typed something and pressed the button gets here: the kit
// refuses forms of other sites, and nothing changes by opening an address.
func (b *Books) sayPage(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		return errNoLink
	}
	f := r.PostForm
	in := saying{Name: f.Get("name"), Text: f.Get("text"), Mail: f.Get("mail"), Chosen: numbers(f["with"])}
	in.tidy()
	d, _, _, _, err := b.behind(r.Context(), r.PathValue("token"))
	if err != nil {
		return err
	}
	p, err := b.guestPage(r, in.Chosen)
	if err != nil {
		return err
	}
	do := f.Get("do")
	p.In, p.Open = in, do
	then := ""
	switch do {
	case "yes":
		if in.Kind = accepted; in.Name == "" && p.Can {
			p.View, p.Wrong = "yes", p.T("Bitte schreiben Sie Ihren Namen dazu.", "Please add your name.")
		}
		in.Mail, in.Text = "", ""
	case "no":
		in.Kind, in.Mail = declined, ""
	case "ask":
		in.Kind, then = question, "?said=ask"
		if d.SentTo != "" {
			in.Mail = "" // the answer goes where the paper went
		} else if !address(in.Mail) {
			p.Wrong = p.T("Bitte schreiben Sie Ihre Mailadresse dazu, damit wir antworten können.", "Please add your mail address, so that we can answer.")
		}
		if in.Text == "" {
			p.Wrong = p.T("Bitte schreiben Sie Ihre Frage dazu.", "Please write your question.")
		} else if !b.asking(r.Context(), d.ID) {
			p.Wrong = p.T("Heute sind schon mehrere Fragen von Ihnen angekommen. Rufen Sie uns am besten an, oder schreiben Sie morgen wieder.", "Several questions from you have arrived today. It is best to call us, or write again tomorrow.")
		}
	case "back":
		in.Kind, in.Text = withdrawn, ""
		if p.View = "back"; !p.Back {
			p.View = "paper"
		} else if in.Name == "" || !address(in.Mail) {
			p.Wrong = p.T("Bitte schreiben Sie Ihren Namen und eine Mailadresse dazu, an die wir den Eingang bestätigen.", "Please add your name and a mail address we can confirm the arrival to.")
		}
	default:
		return errNoLink
	}
	if p.Wrong != "" {
		return b.sendPage(w, http.StatusUnprocessableEntity, p)
	}
	if err := b.hear(r.Context(), d.ID, in); err != nil {
		return err
	}
	http.Redirect(w, r, p.At+then, http.StatusSeeOther)
	return nil
}

func numbers(l []string) []int {
	var out []int
	for _, s := range l[:min(len(l), 200)] {
		if n, err := strconv.Atoi(s); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// pageFile answers what belongs to one paper: its files, the logo, and the sum with other options.
func (b *Books) pageFile(w http.ResponseWriter, r *http.Request) error {
	d, c, _, _, err := b.behind(r.Context(), r.PathValue("token"))
	if err != nil {
		return err
	}
	switch file := r.PathValue("file"); {
	case file == "pdf" && d.PDF != 0:
		return b.Files.Serve(w, r, d.PDF)
	case file == "xml" && d.XML != 0:
		return b.Files.Serve(w, r, d.XML)
	case file == "xml" && d.Kind == sales.Invoice:
		// The same that is inside the PDF: a paper that went out always gives the same.
		raw, err := einvoice.Write(d.Doc, einvoice.ZUGFeRD)
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "application/xml")
		w.Header().Set("Content-Disposition", `attachment; filename="factur-x.xml"`)
		_, _ = w.Write(raw)
		return nil
	case strings.HasPrefix(file, "with-"):
		if n, err := strconv.Atoi(file[5:]); err == nil && n >= 1 && n <= len(d.Doc.With) {
			return b.Files.Serve(w, r, d.Doc.With[n-1].File)
		}
	case file == "logo" && c.Look.Logo != 0:
		return b.Files.Serve(w, r, c.Look.Logo)
	case file == "sum" && d.Kind == sales.Quote && d.State == sent:
		chosen, err := options(d.Doc, numbers(r.URL.Query()["with"]))
		if err != nil {
			return errNoLink
		}
		p := paper.Read(asChosen(d.Doc, chosen), paper.Look{})
		w.Header().Set("Content-Type", "application/json")
		return json.NewEncoder(w).Encode(map[string]any{"sums": p.Sums, "total": p.Total, "notes": p.Notes})
	}
	return errNoLink
}

// guestPage works out how the paper stands and what the customer can do now.
func (b *Books) guestPage(r *http.Request, with []int) (guestPage, error) {
	d, c, p, said, err := b.behind(r.Context(), r.PathValue("token"))
	if err != nil {
		return guestPage{}, err
	}
	l, today, doc := d.Doc.Lang, b.Today(), d.Doc
	v := guestPage{Lang: l, At: "/p/" + r.PathValue("token"), View: "paper", Quote: d.Kind == sales.Quote, Private: p.Private, Mail: d.SentTo, Seller: doc.Seller, Colors: colorsOf(c.Look.Color)}
	for i, e := range doc.With {
		v.With = append(v.With, numbered{i + 1, e.Name})
	}
	y := yes(said)
	var chosen []int
	v.Can = c.mayAccept(p, d) && d.State == sent && doc.Due.Until(today) <= 0
	if v.Can {
		if chosen, err = options(doc, with); err != nil {
			chosen = nil
		}
		if p.Private {
			v.Terms = c.Online.Withdrawal
		}
	} else if y != nil {
		chosen = y.Chosen
	}
	doc = asChosen(doc, chosen)
	v.Page = paper.Read(doc, paper.Look{Color: c.Look.Color})
	for _, col := range v.Page.Foot {
		for i := range col { // an account number may break between its groups on a narrow screen
			col[i] = strings.ReplaceAll(col[i], "\u00a0", " ")
		}
	}
	if c.Look.Logo != 0 {
		v.Logo = fmt.Sprintf("%s/logo?%d", v.At, c.Look.Logo)
	}
	for i, x := range v.Page.Lines {
		o := d.Doc.Lines[i]
		z := row{Position: x, N: i + 1, Taken: slices.Contains(chosen, i+1)}
		if z.Optional = o.Optional; o.Optional {
			z.Price = o.Net().Text(l, "EUR")
			if z.Taken {
				v.Keep += "&with=" + itoa(i+1)
			}
		}
		v.Rows = append(v.Rows, z)
	}
	if v.Keep != "" {
		v.Keep = "?" + v.Keep[1:]
	}
	v.Title = v.Page.Name + ", " + doc.Seller.Name
	v.Sum = v.Page.Total.Value
	on := func(at string) string {
		s := b.dayOf(at).Text(l)
		return text("am "+s, "on "+s).In(l)
	}
	by := func(kind string) string {
		for _, x := range said {
			if x.Kind == kind {
				s := on(x.At)
				if x.Name != "" {
					s += text(" durch "+x.Name, " by "+x.Name).In(l)
				}
				return strings.ToUpper(s[:1]) + s[1:]
			}
		}
		return ""
	}
	if v.Quote {
		b.quotePage(&v, d, doc, y, by)
		return v, nil
	}
	return v, b.invoicePage(r.Context(), &v, d)
}

func (b *Books) quotePage(v *guestPage, d Document, doc sales.Doc, y *Reply, by func(string) string) {
	due := doc.Due.Text(v.Lang)
	back := by(withdrawn)
	switch {
	case back != "":
		v.Head, v.Under = v.T("Ihr Widerruf ist angekommen.", "Your withdrawal has arrived."), back+". "+v.T("Wir melden uns bei Ihnen.", "We will get back to you.")
	case d.State == accepted:
		v.Tone, v.Head, v.Under = "ok", v.T("Angenommen. Vielen Dank.", "Accepted. Thank you."), by(accepted)
		if y != nil {
			v.Under += ". " + v.T("Wir melden uns mit den nächsten Schritten.", "We will get back to you with the next steps.")
			if y.SentTo != "" && b.canMail() == nil {
				v.Under += " " + v.T("Die Bestätigung geht an "+y.SentTo+".", "The confirmation goes to "+y.SentTo+".")
			}
			v.Back = y.Terms != ""
		}
	case d.State == declined:
		if v.Head = v.T("Abgelehnt.", "Declined."); by(declined) != "" {
			v.Under = by(declined) + ". "
		}
		v.Under += v.T("Danke für die Rückmeldung. Wenn Sie es sich anders überlegen, schreiben Sie uns hier.", "Thank you for letting us know. If you change your mind, write to us here.")
	case doc.Due.Until(b.Today()) > 0:
		v.Tone, v.Head, v.Under = "warn", v.T("Dieses Angebot galt bis "+due+".", "This quote was good until "+due+"."), v.T("Fragen Sie uns gern, ob es noch so möglich ist.", "Feel free to ask us whether it still stands.")
	default:
		v.Head, v.Under = v.T("Unser Angebot für Sie", "Our quote for you"), v.T("Gültig bis "+due, "Valid until "+due)
		if !v.Can {
			v.Under += ". " + v.T("Passt es so? Dann antworten Sie einfach auf unsere Mail.", "Does it suit you? Then simply reply to our mail.")
		}
	}
	if doc.Title != "" && v.Can {
		v.Head = doc.Title
	}
}

func (b *Books) invoicePage(ctx context.Context, v *guestPage, d Document) error {
	v.Data = true
	due, rest := d.Doc.Due, d.Gross-d.Paid
	switch d.State {
	case paid:
		v.Tone, v.Head = "ok", v.T("Bezahlt. Vielen Dank.", "Paid. Thank you.")
		day, err := store.One[string](ctx, b.DB, `SELECT coalesce(max(day),'') FROM payment WHERE document=?`, d.ID)
		if err != nil {
			return err
		}
		if x, _ := sales.ParseDay(day); !x.IsZero() {
			v.Under = v.T("Ihr Geld ist am "+x.Text(v.Lang)+" angekommen.", "Your money arrived on "+x.Text(v.Lang)+".")
		}
		return nil
	case merged, cancelled:
		v.Head, v.Under = v.T("Diese Rechnung ist storniert.", "This invoice is cancelled."), v.T("Hier ist nichts mehr zu bezahlen.", "There is nothing left to pay here.")
		l, err := store.All[Document](ctx, b.DB, documentCols+`WHERE state<>'draft' AND (id=?1 OR replaces=?2) ORDER BY id DESC LIMIT 1`, d.Merged, d.ID)
		if err != nil || len(l) == 0 {
			return err
		}
		f := l[0]
		if f.Partner != d.Partner {
			return nil // it was written to the wrong customer, and the right one's is not theirs to see
		}
		v.NextName = paper.Name(f.Doc) + " " + f.Number
		if d.State == cancelled {
			v.Under += " " + v.T("Dafür gilt jetzt die "+v.NextName+".", "The one that counts is "+v.NextName+".")
		} else {
			v.Head, v.Under = v.Under, v.T("Was offen war, steht jetzt auf der "+v.NextName+".", "What was open is now on "+v.NextName+".")
		}
		if n, open := b.turn(ctx, f.ID); open {
			v.Next = "/p/" + b.token(f.ID, n)
		}
		return nil
	}
	v.Head, v.Sum = v.T("Zu zahlen", "To pay"), rest.Text(v.Lang, "EUR")
	v.Under = v.T("Bis "+due.Text(v.Lang), "By "+due.Text(v.Lang))
	if due.Until(b.Today()) > 0 {
		v.Tone, v.Under = "warn", v.T("War am "+due.Text(v.Lang)+" fällig. Schon überwiesen? Dann ist alles gut, es dauert nur etwas, bis wir es sehen.", "Was due on "+due.Text(v.Lang)+". Already paid? Then all is well, it only takes a while until we see it.")
	}
	if d.Paid > 0 {
		v.Under = v.T(d.Paid.Text(v.Lang, "EUR")+" sind schon da. ", d.Paid.Text(v.Lang, "EUR")+" have arrived. ") + v.Under
	}
	s := d.Doc.Seller
	code, err := pay.GiroCode(s.Name, s.IBAN, s.BIC, rest, d.Number)
	if err != nil {
		return nil //nolint:nilerr // without an account there is nothing to copy, the paper says how to pay
	}
	raw := strings.ReplaceAll(s.IBAN, " ", "")
	v.Pay = &payHere{Name: s.Name, IBAN: groups(raw), Raw: raw, BIC: s.BIC, Sum: rest.Text(v.Lang, "EUR"), Plain: plain(rest, v.Lang), Text: d.Number}
	if e := d.Doc.Early; !e.IsZero() && d.Paid == 0 && d.Doc.Date.Plus(e.Days).Until(b.Today()) <= 0 && len(v.Page.Pay) > 1 {
		v.Pay.Early = v.Page.Pay[1]
	}
	v.Pay.Size, v.Pay.Code, err = qrPath(code)
	return err
}

// plain is a sum as a banking app takes it: 1190,00.
func plain(c amount.Cents, lang string) string {
	if lang == "en" {
		return c.Decimal()
	}
	return c.Comma()
}

func groups(s string) string {
	var out strings.Builder
	for i, r := range s {
		if i > 0 && i%4 == 0 {
			out.WriteString(" ")
		}
		out.WriteRune(r)
	}
	return out.String()
}

// qrPath draws a code as one path of an SVG, row by row, with the quiet zone around it.
func qrPath(s string) (int, string, error) {
	const edge = 4
	c, err := qr.Encode(s, qr.M, qr.Unicode)
	if err != nil {
		return 0, "", err
	}
	n := c.Bounds().Dx()
	dark := func(x, y int) bool { r, _, _, _ := c.At(x, y).RGBA(); return r < 0x8000 }
	var out strings.Builder
	for y := range n {
		for x := 0; x < n; x++ {
			from := x
			for x < n && dark(x, y) {
				x++
			}
			if x > from {
				fmt.Fprintf(&out, "M%d %dh%dv1h-%dz", from+edge, y+edge, x-from, x-from)
			}
		}
	}
	return n + 2*edge, out.String(), nil
}

// rgb is a color as three parts from 0 to 1.
type rgb [3]float64

func colorOf(s string) rgb {
	n, _ := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	return rgb{float64(n >> 16 & 255), float64(n >> 8 & 255), float64(n & 255)}.times(1.0 / 255)
}

func (c rgb) times(f float64) rgb { return rgb{c[0] * f, c[1] * f, c[2] * f} }

func (c rgb) mix(o rgb, f float64) rgb {
	return rgb{c[0] + (o[0]-c[0])*f, c[1] + (o[1]-c[1])*f, c[2] + (o[2]-c[2])*f}
}

func (c rgb) String() string {
	return fmt.Sprintf("#%02x%02x%02x", int(math.Round(c[0]*255)), int(math.Round(c[1]*255)), int(math.Round(c[2]*255)))
}

// contrast is how well one color reads on another, after WCAG: 4.5 is enough for text.
func contrast(a, b rgb) float64 {
	light := func(c rgb) float64 {
		var l float64
		for i, w := range []float64{0.2126, 0.7152, 0.0722} {
			v := c[i]
			if v <= 0.04045 {
				v /= 12.92
			} else {
				v = math.Pow((v+0.055)/1.055, 2.4)
			}
			l += w * v
		}
		return l
	}
	x, y := light(a), light(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

var white, black, night = colorOf("#ffffff"), colorOf("#17181c"), colorOf("#1c1d21")

// readable is the color itself, or as little lighter or darker as it takes to read it on a ground.
func readable(c, ground, toward rgb) rgb {
	for f := 0.0; f < 1; f += 0.04 {
		if x := colorOf(c.mix(toward, f).String()); contrast(x, ground) >= 4.6 {
			return x
		}
	}
	return toward
}

// colorsOf makes the page's colors from the company's: whatever it chose can be read, by day and by night.
func colorsOf(company string) template.CSS {
	if !color.MatchString(company) {
		company = "#17181c"
	}
	on := func(c rgb) rgb {
		if contrast(white, c) >= 4.5 {
			return white
		}
		return black
	}
	day, dark := readable(colorOf(company), white, black), readable(colorOf(company), night, white)
	return template.CSS(fmt.Sprintf(":root{--ac:%s;--on:%s}@media(prefers-color-scheme:dark){:root{--ac:%s;--on:%s}}", day, on(day), dark, on(dark))) //nolint:gosec // only numbers
}
