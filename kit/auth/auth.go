// Package auth signs people in through the cell's identity (OpenID Connect),
// keeps their sessions, and knows who a call over MCP comes from. The app
// has no passwords of its own.
package auth

import (
	"cmp"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// Config is how the app reaches the identity.
type Config struct {
	Issuer, ClientID, ClientSecret string
	// URL is the app's own address.
	URL string
	// AdminGroup is the group whose members run the app.
	AdminGroup string
	// Gateway is the client that brings calls of people's assistants and of other apps.
	Gateway string
	// Demo signs nobody in: these people are there, the first one to begin with. Never on a cell.
	Demo []who.Person
	// SCIM is the key the platform brings people with; empty: no such address.
	SCIM string
	// Lang is the language the app works in, for people nobody knows a language of.
	Lang func() string
}

// Auth knows who is there.
type Auth struct {
	Config
	DB  *store.DB
	box cipher.AEAD
	// New hears of a person who signed in for the first time.
	New func(ctx context.Context, p who.Person)

	mu       sync.Mutex
	provider *oidc.Provider
	// One renewal at a time per session; sessions that share a place wait for each other.
	renewing [256]sync.Mutex
}

// New makes the sign-in. secret is what the tokens are locked with on the disk.
func New(db *store.DB, c Config, secret string) (*Auth, error) {
	if c.AdminGroup == "" {
		c.AdminGroup = "cell-admins"
	}
	box, err := Lock(secret)
	if err != nil {
		return nil, err
	}
	a := &Auth{Config: c, DB: db, box: box}
	for _, p := range c.Demo {
		if err := a.keep(context.Background(), p, true); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// Lock makes the cipher that keeps secrets on the disk.
func Lock(secret string) (cipher.AEAD, error) {
	if len(secret) < 16 {
		return nil, errors.New("the secret key needs at least 16 characters")
	}
	k := sha256.Sum256([]byte("eigen-kit\n" + secret))
	b, err := aes.NewCipher(k[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

// Seal locks a value for the disk or a cookie.
func Seal(box cipher.AEAD, v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	n := make([]byte, box.NonceSize())
	_, _ = rand.Read(n)
	return base64.RawURLEncoding.EncodeToString(box.Seal(n, n, raw, nil)), nil
}

// Unseal opens what Seal locked.
func Unseal(box cipher.AEAD, s string, v any) error {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(raw) < box.NonceSize() {
		return errors.New("not sealed here")
	}
	raw, err = box.Open(nil, raw[:box.NonceSize()], raw[box.NonceSize():], nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

// Box is the cipher, for secrets of the app such as a mailbox's password.
func (a *Auth) Box() cipher.AEAD { return a.box }

var signIn = fault.New(401, "sign-in", "Bitte melde dich an. | | ", "Please sign in. | | ")

var locked = fault.New(403, "no-access",
	"Dein Konto hat hier gerade keinen Zugang. | Es ist gesperrt, oder diese App ist nicht für dich freigegeben. | Bitte jemanden, der sich um eure IT kümmert, dich freizuschalten.",
	"Your account has no access here right now. | It is locked, or this app is not open to you. | Ask someone who looks after your IT to let you in.")

var errNobody = errors.New("the token names nobody")

func away(err error) error {
	return fault.New(503, "identity-away",
		"Die Anmeldung antwortet gerade nicht. | Dein Konto und deine Daten sind davon nicht betroffen. | Versuch es in einer Minute noch einmal.",
		"The sign-in does not answer right now. | Your account and your data are not affected. | Try again in a minute.").With(err)
}

func (a *Auth) oidc(ctx context.Context) (*oidc.Provider, *oauth2.Config, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.provider == nil {
		p, err := oidc.NewProvider(context.WithoutCancel(ctx), a.Issuer)
		if err != nil {
			return nil, nil, away(err)
		}
		a.provider = p
	}
	return a.provider, &oauth2.Config{ClientID: a.ClientID, ClientSecret: a.ClientSecret, Endpoint: a.provider.Endpoint(), RedirectURL: strings.TrimSuffix(a.URL, "/") + "/auth/callback", Scopes: []string{oidc.ScopeOpenID, "profile", "email"}}, nil
}

func (a *Auth) secure() bool { return strings.HasPrefix(a.URL, "https://") }

func (a *Auth) cookie(name, value string, age time.Duration) *http.Cookie {
	c := &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: a.secure(), MaxAge: int(age.Seconds())}
	if a.secure() {
		c.Name = "__Host-" + name
	}
	if age < 0 {
		c.MaxAge = -1
	}
	return c
}

func (a *Auth) read(r *http.Request, name string) string {
	if a.secure() {
		name = "__Host-" + name
	}
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

type begun struct {
	State, Nonce, Verifier, To string
	Until                      time.Time
}

func random() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

// local keeps a way back inside the app.
func local(to string) string {
	u, err := url.Parse(to)
	if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(to, "/") || strings.HasPrefix(to, "//") || strings.ContainsAny(to, "\\\r\n") {
		return "/"
	}
	return to
}

// Handle adds the sign-in's addresses. fail answers an error the way the app does.
func (a *Auth) Handle(mux *http.ServeMux, fail func(w http.ResponseWriter, r *http.Request, err error)) {
	mux.HandleFunc("GET /auth/login", func(w http.ResponseWriter, r *http.Request) {
		if err := a.login(w, r); err != nil {
			fail(w, r, err)
		}
	})
	mux.HandleFunc("GET /auth/callback", func(w http.ResponseWriter, r *http.Request) {
		if err := a.callback(w, r); err != nil {
			fail(w, r, err)
		}
	})
	mux.HandleFunc("POST /auth/logout", func(w http.ResponseWriter, r *http.Request) {
		to := a.logout(r)
		http.SetCookie(w, a.cookie("session", "", -1))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"to": to})
	})
	mux.HandleFunc("POST /auth/ended", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if err := a.ended(r); err != nil {
			http.Error(w, "not a logout token of this identity", http.StatusBadRequest)
		}
	})
	if len(a.Demo) > 0 {
		mux.HandleFunc("POST /auth/as/{username}", func(w http.ResponseWriter, r *http.Request) {
			http.SetCookie(w, a.cookie("as", r.PathValue("username"), 24*time.Hour))
		})
	}
	if a.SCIM != "" {
		a.scim(mux)
	}
}

func (a *Auth) login(w http.ResponseWriter, r *http.Request) error {
	to := local(r.URL.Query().Get("to"))
	// What does lasting harm wants a sign-in from a short while ago: the identity asks for the password where
	// theirs is older, and the page they come back to says that it goes on (given.ts).
	within, _ := strconv.Atoi(r.URL.Query().Get("max_age"))
	if u, err := url.Parse(to); err == nil && within > 0 {
		q := u.Query()
		q.Set("signedin", "1")
		u.RawQuery = q.Encode()
		to = u.String()
	}
	if len(a.Demo) > 0 {
		http.Redirect(w, r, to, http.StatusFound)
		return nil
	}
	_, c, err := a.oidc(r.Context())
	if err != nil {
		return err
	}
	b := begun{State: random(), Nonce: random(), Verifier: oauth2.GenerateVerifier(), To: to, Until: time.Now().Add(15 * time.Minute)}
	how := []oauth2.AuthCodeOption{oidc.Nonce(b.Nonce), oauth2.S256ChallengeOption(b.Verifier)}
	if within > 0 {
		how = append(how, oauth2.SetAuthURLParam("max_age", strconv.Itoa(within)))
	}
	v, err := Seal(a.box, b)
	if err != nil {
		return err
	}
	http.SetCookie(w, a.cookie("begin", v, 15*time.Minute))
	http.Redirect(w, r, c.AuthCodeURL(b.State, how...), http.StatusFound)
	return nil
}

type claims struct {
	Sub      string   `json:"sub"`
	Sid      string   `json:"sid"`
	Nonce    string   `json:"nonce"`
	Name     string   `json:"name"`
	Email    string   `json:"email"`
	Username string   `json:"preferred_username"`
	Groups   []string `json:"groups"`
	Locale   string   `json:"locale"`
	Azp      string   `json:"azp"`
	Typ      string   `json:"typ"`
}

func (a *Auth) person(c claims) who.Person {
	p := who.Person{Sub: c.Sub, Name: c.Name, Email: strings.ToLower(c.Email), Username: c.Username, Groups: []string{}, Home: c.Locale}
	for _, g := range c.Groups {
		p.Groups = append(p.Groups, strings.TrimPrefix(g, "/"))
	}
	p.Admin = slices.Contains(p.Groups, a.AdminGroup)
	if c.Locale != "" {
		p.Lang = words.Pick(c.Locale)
	}
	if p.Name == "" {
		p.Name = p.Username
	}
	return p
}

func (a *Auth) callback(w http.ResponseWriter, r *http.Request) error {
	http.SetCookie(w, a.cookie("begin", "", -1))
	var b begun
	q := r.URL.Query()
	if err := Unseal(a.box, a.read(r, "begin"), &b); err != nil || b.State != q.Get("state") || time.Now().After(b.Until) {
		// Back button, an old tab, cookies gone: beginning anew is all it takes.
		http.Redirect(w, r, "/auth/login", http.StatusFound)
		return nil
	}
	if e := q.Get("error"); e != "" {
		return fault.New(403, "sign-in-refused",
			"Die Anmeldung hat dich nicht hereingelassen. | Vielleicht darf dein Konto diese App nicht öffnen. | Bitte jemanden, der die Zelle verwaltet, dich dafür freizuschalten.",
			"The sign-in did not let you in. | Maybe your account may not open this app. | Ask someone who runs the cell to give you access.").With(fmt.Errorf("%s: %s", e, q.Get("error_description")))
	}
	ctx := r.Context()
	p, c, err := a.oidc(ctx)
	if err != nil {
		return err
	}
	t, err := c.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(b.Verifier))
	if err != nil {
		return away(err)
	}
	raw, _ := t.Extra("id_token").(string)
	id, err := p.Verifier(&oidc.Config{ClientID: a.ClientID}).Verify(ctx, raw)
	if err != nil {
		return away(err)
	}
	var cl claims
	if err := id.Claims(&cl); err != nil {
		return away(err)
	}
	if cl.Nonce != b.Nonce {
		return away(errors.New("the nonce does not fit"))
	}
	if cl.Sub == "" {
		return away(errNobody)
	}
	me := a.person(cl)
	me.Lang = cmp.Or(me.Lang, words.Pick(r.Header.Get("Accept-Language")))
	first, err := a.first(ctx, me)
	if err != nil {
		return err
	}
	key := random()
	sealed, err := Seal(a.box, tokens{Access: t.AccessToken, Refresh: t.RefreshToken, ID: raw, Until: t.Expiry})
	if err != nil {
		return err
	}
	if _, _, err := a.DB.Exec(ctx, `INSERT INTO kit_session (hash, sub, sid, tokens, expires_at, created_at, seen_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		hash(key), me.Sub, cl.Sid, sealed, store.Time(t.Expiry), store.Now(), store.Now()); err != nil {
		return err
	}
	http.SetCookie(w, a.cookie("session", key, 30*24*time.Hour))
	if first && a.New != nil {
		a.New(ctx, me)
	}
	http.Redirect(w, r, b.To, http.StatusFound)
	return nil
}

type tokens struct {
	Access, Refresh, ID string
	Until               time.Time
}

func (a *Auth) first(ctx context.Context, p who.Person) (bool, error) {
	n, err := store.One[int](ctx, a.DB, `SELECT count(*) FROM kit_person WHERE sub = ? AND seen_at <> ''`, p.Sub)
	if err != nil {
		return false, err
	}
	return n == 0, a.keep(ctx, p, true)
}

func (a *Auth) keep(ctx context.Context, p who.Person, seen bool) error {
	at := ""
	if seen {
		at = store.Now()
	}
	groups, _ := json.Marshal(p.Groups)
	if p.Groups == nil {
		groups = []byte("[]")
	}
	_, _, err := a.DB.Exec(ctx, `INSERT INTO kit_person (sub, username, name, email, groups, admin, active, lang, home, seen_at) VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?, ?)
		ON CONFLICT (sub) DO UPDATE SET username = excluded.username, name = excluded.name, email = excluded.email, groups = excluded.groups, admin = excluded.admin, active = 1, gone = 0, gone_at = '',
		`+spoken+`, seen_at = CASE WHEN excluded.seen_at <> '' THEN excluded.seen_at ELSE seen_at END`,
		p.Sub, p.Username, p.Name, p.Email, string(groups), p.Admin, p.Lang, tag(p.Home), at)
	return err
}

// spoken keeps the language somebody reads here, unless the platform has a new one for them.
const spoken = `lang = CASE WHEN lang = '' OR (excluded.home <> '' AND excluded.home <> home) THEN excluded.lang ELSE lang END, home = CASE WHEN excluded.home <> '' THEN excluded.home ELSE home END`

// tag is a language as the platform says it, as far as it is one.
func tag(s string) string {
	if len(s) > 35 {
		return ""
	}
	return s
}

type row struct {
	Hash   string `json:"hash"`
	Sub    string `json:"sub"`
	Tokens string `json:"tokens"`
	Expire string `json:"expire" db:"expires_at"`
	Seen   string `json:"seen" db:"seen_at"`
}

// Person is who a request of the page comes from.
func (a *Auth) Person(r *http.Request) (who.Person, error) {
	ctx := r.Context()
	lang := words.Pick(r.Header.Get("Accept-Language"))
	chosen := r.Header.Get("X-Lang")
	if chosen == "de" || chosen == "en" {
		lang = chosen
	} else {
		chosen = ""
	}
	if len(a.Demo) > 0 {
		p := a.Demo[0]
		if as := a.read(r, "as"); as != "" {
			for _, d := range a.Demo {
				if d.Username == as {
					p = d
				}
			}
		}
		p.Lang, p.Via = lang, who.Page
		return p, nil
	}
	key := a.read(r, "session")
	if key == "" {
		return who.Person{}, signIn
	}
	s, err := store.One[row](ctx, a.DB, `SELECT hash, sub, tokens, expires_at, seen_at FROM kit_session WHERE hash = ?`, hash(key))
	if errors.Is(err, store.ErrNone) {
		return who.Person{}, signIn
	}
	if err != nil {
		return who.Person{}, err
	}
	// The identity has a say every few minutes: a locked account or an ended session ends here too.
	if time.Now().After(store.Parse(s.Expire)) {
		if _, err := a.renew(ctx, s.Hash, 0); err != nil {
			return who.Person{}, err
		}
	}
	p, err := a.Get(ctx, s.Sub)
	if err != nil {
		return who.Person{}, err
	}
	if time.Since(store.Parse(s.Seen)) > time.Minute {
		_, _, _ = a.DB.Exec(ctx, `UPDATE kit_session SET seen_at = ? WHERE hash = ?`, store.Now(), s.Hash)
	}
	switch { // a picture or a download says nothing about the language they chose
	case chosen == "" && p.Lang != "":
		lang = p.Lang
	case lang != p.Lang:
		_, _, _ = a.DB.Exec(ctx, `UPDATE kit_person SET lang = ? WHERE sub = ?`, lang, p.Sub)
	}
	p.Lang, p.Via, p.Session = lang, who.Page, s.Hash
	return p, nil
}

// There says whether the session a request came with is still open. Whatever stays open for long asks now and then.
func (a *Auth) There(r *http.Request) bool {
	if len(a.Demo) > 0 {
		return true
	}
	n, err := store.One[int](r.Context(), a.DB, `SELECT count(*) FROM kit_session WHERE hash = ?`, hash(a.read(r, "session")))
	return err != nil || n > 0
}

// Get is a person the app knows, by subject.
func (a *Auth) Get(ctx context.Context, sub string) (who.Person, error) {
	ps, err := a.people(ctx, `sub = ?`, sub)
	if err != nil {
		return who.Person{}, err
	}
	if len(ps) == 0 {
		return who.Person{}, fault.Missing("Diesen Menschen", "This person")
	}
	return ps[0], nil
}

// Active is a person who may still open the app, with the rights they have now: work goes on in nobody else's name.
func (a *Auth) Active(ctx context.Context, sub string) (who.Person, error) {
	for _, d := range a.Demo {
		if d.Sub == sub {
			return d, nil
		}
	}
	_, _ = a.Token(ctx, sub) // where a session of theirs is open, the identity says what they may do by now
	ps, err := a.people(ctx, `sub = ? AND active = 1`, sub)
	if err == nil && len(ps) == 0 {
		err = fault.New(404, "not-here-anymore", "Diesen Menschen gibt es hier nicht mehr. | Das Konto ist gesperrt, oder es war noch nie in dieser App. | Nimm jemand anderen.", "This person is no longer here. | The account is locked, or has never opened this app. | Choose someone else.")
	}
	if err != nil {
		return who.Person{}, err
	}
	return ps[0], nil
}

// People is everyone who may open the app, as far as it knows them.
func (a *Auth) People(ctx context.Context) ([]who.Person, error) { return a.people(ctx, `active = 1`) }

// Left is everyone who could open the app once and may no more: what they looked after still names them.
func (a *Auth) Left(ctx context.Context) ([]who.Person, error) { return a.people(ctx, `active = 0`) }

func (a *Auth) people(ctx context.Context, where string, args ...any) ([]who.Person, error) {
	type flat struct {
		Sub      string   `json:"sub"`
		Username string   `json:"username"`
		Name     string   `json:"name"`
		Email    string   `json:"email"`
		Groups   []string `json:"groups" db:"groups,json"`
		Admin    bool     `json:"admin"`
		Lang     string   `json:"lang"`
		Home     string   `json:"home"`
	}
	rows, err := store.All[flat](ctx, a.DB, `SELECT sub, username, name, email, groups, admin, lang, home FROM kit_person WHERE `+where+` ORDER BY name`, args...)
	out := []who.Person{}
	for _, f := range rows {
		p := who.Person{Sub: f.Sub, Username: f.Username, Name: f.Name, Email: f.Email, Groups: f.Groups, Admin: f.Admin, Lang: f.Lang}
		if f.Home != "" {
			p.Home = words.Pick(f.Home)
		}
		out = append(out, p)
	}
	return out, err
}

// ErrAway says no session of this person is open, so the app cannot act for them outside.
var ErrAway = errors.New("this person is not signed in")

// Token is an access token of a person who is signed in, also while their
// browser is closed, as long as the identity keeps their session. Where they are at the page, it is that of
// the sign-in they came with.
func (a *Auth) Token(ctx context.Context, sub string) (string, error) {
	mine := ""
	if p := who.From(ctx); p.Sub == sub {
		mine = p.Session
	}
	rows, err := store.All[row](ctx, a.DB, `SELECT hash, sub, tokens, expires_at, seen_at FROM kit_session WHERE sub = ? ORDER BY hash = ? DESC, seen_at DESC LIMIT 5`, sub, mine)
	if err != nil {
		return "", err
	}
	for _, s := range rows {
		t, err := a.renew(ctx, s.Hash, 30*time.Second)
		if err == nil {
			return t.Access, nil
		}
		var f *fault.Fault
		if !errors.As(err, &f) || f.Status != 401 {
			return "", err
		}
	}
	return "", ErrAway
}

// renew answers a session's tokens, fresh for at least left. One at a time per
// session: a refresh token counts once.
func (a *Auth) renew(ctx context.Context, h string, left time.Duration) (tokens, error) {
	place, _ := strconv.ParseUint(h[:2], 16, 8)
	a.renewing[place].Lock()
	defer a.renewing[place].Unlock()
	var t tokens
	s, err := store.One[row](ctx, a.DB, `SELECT hash, sub, tokens, expires_at, seen_at FROM kit_session WHERE hash = ?`, h)
	if errors.Is(err, store.ErrNone) {
		return t, signIn
	}
	if err != nil {
		return t, err
	}
	if err := Unseal(a.box, s.Tokens, &t); err != nil {
		a.end(ctx, `hash = ?`, h)
		return t, signIn.With(err)
	}
	if time.Now().Add(left).Before(t.Until) {
		return t, nil
	}
	p, c, err := a.oidc(ctx)
	if err != nil {
		return t, err
	}
	// Whoever asked may hang up; the new tokens are kept all the same.
	ctx = context.WithoutCancel(ctx)
	n, err := c.TokenSource(ctx, &oauth2.Token{RefreshToken: t.Refresh}).Token()
	if err != nil {
		var re *oauth2.RetrieveError
		if errors.As(err, &re) && re.Response != nil && re.Response.StatusCode < 500 {
			a.end(ctx, `hash = ?`, h)
			return t, signIn.With(err)
		}
		return t, away(err)
	}
	t.Access, t.Until = n.AccessToken, n.Expiry
	if n.RefreshToken != "" {
		t.Refresh = n.RefreshToken
	}
	if raw, _ := n.Extra("id_token").(string); raw != "" {
		if id, err := p.Verifier(&oidc.Config{ClientID: a.ClientID}).Verify(ctx, raw); err == nil {
			var cl claims
			if id.Claims(&cl) == nil && cl.Sub == s.Sub {
				t.ID = raw
				if err := a.keep(ctx, a.person(cl), false); err != nil {
					return t, err
				}
			}
		}
	}
	sealed, err := Seal(a.box, t)
	if err != nil {
		return t, err
	}
	_, _, err = a.DB.Exec(ctx, `UPDATE kit_session SET tokens = ?, expires_at = ? WHERE hash = ?`, sealed, store.Time(t.Until), h)
	return t, err
}

func (a *Auth) end(ctx context.Context, where string, args ...any) {
	_, _, _ = a.DB.Exec(context.WithoutCancel(ctx), `DELETE FROM kit_session WHERE `+where, args...)
}

func (a *Auth) logout(r *http.Request) string {
	ctx, key := r.Context(), a.read(r, "session")
	if key == "" || len(a.Demo) > 0 {
		return "/"
	}
	var t tokens
	if s, err := store.One[row](ctx, a.DB, `SELECT hash, sub, tokens, expires_at, seen_at FROM kit_session WHERE hash = ?`, hash(key)); err == nil {
		_ = Unseal(a.box, s.Tokens, &t)
	}
	a.end(ctx, `hash = ?`, hash(key))
	p, _, err := a.oidc(ctx)
	if err != nil {
		return "/"
	}
	var more struct {
		End string `json:"end_session_endpoint"`
	}
	if p.Claims(&more) != nil || more.End == "" {
		return "/"
	}
	q := url.Values{"client_id": {a.ClientID}, "post_logout_redirect_uri": {strings.TrimSuffix(a.URL, "/") + "/"}}
	if t.ID != "" {
		q.Set("id_token_hint", t.ID)
	}
	return more.End + "?" + q.Encode()
}

// ended is OpenID Connect Back-Channel Logout 1.0: the identity says a session is over.
func (a *Auth) ended(r *http.Request) error {
	if err := r.ParseForm(); err != nil {
		return err
	}
	p, _, err := a.oidc(r.Context())
	if err != nil {
		return err
	}
	t, err := p.Verifier(&oidc.Config{ClientID: a.ClientID, SkipExpiryCheck: true}).Verify(r.Context(), r.PostForm.Get("logout_token"))
	if err != nil {
		return err
	}
	var c struct {
		Sid    string                     `json:"sid"`
		Nonce  *string                    `json:"nonce"`
		Events map[string]json.RawMessage `json:"events"`
	}
	if err := t.Claims(&c); err != nil {
		return err
	}
	if _, ok := c.Events["http://schemas.openid.net/event/backchannel-logout"]; !ok || c.Nonce != nil || time.Since(t.IssuedAt).Abs() > 10*time.Minute {
		return errors.New("no logout token")
	}
	if c.Sid != "" {
		a.end(r.Context(), `sid = ?`, c.Sid)
	} else if t.Subject != "" {
		a.end(r.Context(), `sub = ?`, t.Subject)
	}
	return nil
}

// Bearer is who a call with a token comes from: a person, through their
// assistant or another app, brought by the cell's gateway. It answers the
// token too: the app acts with it for this person.
func (a *Auth) Bearer(r *http.Request) (who.Person, string, error) {
	p, raw, only, err := a.Tools(r)
	if err == nil && only {
		return who.Person{}, "", signIn.With(errors.New("a token for what waits opens nothing else"))
	}
	return p, raw, err
}

// waiting ends the audience of a token that opens one tool of the app, the one that lists what waits for a
// person (mcp.waiting in cell.yaml). The platform asks with it for people who are not here.
const waiting = "/waiting"

// Tools is Bearer for the address of the app's tools, the only one that takes a token for what waits as
// well. only: it is one, and opens nothing but that tool. Then there is no token to act with.
func (a *Auth) Tools(r *http.Request) (_ who.Person, token string, only bool, _ error) {
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if len(a.Demo) > 0 {
		p := a.Demo[0]
		p.Via, p.Lang = who.Assistant, words.Pick(r.Header.Get("Accept-Language"))
		return p, "", false, nil
	}
	if !ok {
		return who.Person{}, "", false, signIn
	}
	p, _, err := a.oidc(r.Context())
	if err != nil {
		return who.Person{}, "", false, err
	}
	// Whom it is for is looked at right below: the app, or alone what waits in it.
	t, err := p.Verifier(&oidc.Config{SkipClientIDCheck: true}).Verify(r.Context(), raw)
	if err != nil {
		return who.Person{}, "", false, signIn.With(err)
	}
	if !slices.Contains(t.Audience, a.ClientID) {
		if only = len(t.Audience) == 1 && t.Audience[0] == a.ClientID+waiting; !only {
			return who.Person{}, "", false, signIn.With(fmt.Errorf("a token for %q", t.Audience))
		}
	}
	var c claims
	if err := t.Claims(&c); err != nil {
		return who.Person{}, "", false, signIn.With(err)
	}
	if !strings.EqualFold(c.Typ, "Bearer") || (c.Azp != a.Gateway && c.Azp != a.ClientID) || c.Azp == "" || only && c.Azp != a.Gateway {
		return who.Person{}, "", false, signIn.With(errors.New("not a token for this app's tools"))
	}
	if c.Sub == "" {
		return who.Person{}, "", false, signIn.With(errNobody)
	}
	// What they may do is what this token says, and nothing where it says nothing: what the app remembers
	// of them may be from before somebody took a right away.
	me := a.person(c)
	old, err := store.One[struct {
		Active bool   `json:"active"`
		Lang   string `json:"lang"`
	}](r.Context(), a.DB, `SELECT active, lang FROM kit_person WHERE sub = ?`, me.Sub)
	switch {
	case errors.Is(err, store.ErrNone) && only: // asking what waits for somebody makes no account of them
	case errors.Is(err, store.ErrNone):
		if err := a.keep(r.Context(), me, false); err != nil {
			return who.Person{}, "", false, err
		}
	case err != nil:
		return who.Person{}, "", false, err
	case !old.Active:
		return who.Person{}, "", false, locked
	}
	me.Lang = cmp.Or(old.Lang, me.Lang) // who never opened the app is known by what the cell knows of them
	if h := r.Header.Get("Accept-Language"); h != "" && me.Lang == "" {
		me.Lang = words.Pick(h)
	}
	if me.Lang == "" && a.Lang != nil { // the platform asks for somebody who never opened the app: no English by accident
		me.Lang = a.Lang()
	}
	me.Via = who.Assistant
	if only {
		return me, "", true, nil
	}
	return me, raw, false, nil
}
