package auth

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// identity is a small OpenID provider: whoever comes is Anna.
type identity struct {
	*httptest.Server
	sign    jose.Signer
	nonce   string
	life    int
	locked  bool
	refresh int
	within  string // max_age, as the app asked for it last
}

func (i *identity) token(extra map[string]any) string {
	c := map[string]any{"iss": i.URL, "sub": "a1", "aud": "crm", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(), "sid": "s1",
		"name": "Anna Berg", "email": "Anna@example.com", "preferred_username": "anna", "groups": []string{"/cell-admins", "/sales"}}
	for k, v := range extra {
		c[k] = v
	}
	s, err := jwt.Signed(i.sign).Claims(c).Serialize()
	if err != nil {
		panic(err)
	}
	return s
}

func provider(t *testing.T) *identity {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	i := &identity{life: 300}
	i.sign, err = jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "k"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	i.Server = httptest.NewServer(mux)
	t.Cleanup(i.Close)
	say := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		say(w, map[string]any{"issuer": i.URL, "authorization_endpoint": i.URL + "/auth", "token_endpoint": i.URL + "/token", "jwks_uri": i.URL + "/keys", "end_session_endpoint": i.URL + "/end", "id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		say(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/auth", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		i.nonce, i.within = q.Get("nonce"), q.Get("max_age")
		if q.Get("code_challenge") == "" {
			t.Error("no PKCE")
		}
		http.Redirect(w, r, q.Get("redirect_uri")+"?code=c&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("grant_type") == "refresh_token" {
			i.refresh++
			if i.locked {
				w.WriteHeader(400)
				say(w, map[string]string{"error": "invalid_grant"})
				return
			}
		}
		at := "at"
		if i.within != "" && r.Form.Get("grant_type") != "refresh_token" {
			at = "at once more"
		}
		say(w, map[string]any{"access_token": at, "refresh_token": "rt", "token_type": "Bearer", "expires_in": i.life, "id_token": i.token(map[string]any{"nonce": i.nonce})})
	})
	return i
}

func TestSignIn(t *testing.T) {
	ctx := t.Context()
	db, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	id := provider(t)
	mux := http.NewServeMux()
	app := httptest.NewServer(mux)
	defer app.Close()
	a, err := New(db, Config{Issuer: id.URL, ClientID: "crm", ClientSecret: "x", URL: app.URL, Gateway: "cell-mcp", SCIM: "people-key", Lang: func() string { return "de" }}, "a secret of enough length")
	if err != nil {
		t.Fatal(err)
	}
	fail := func(w http.ResponseWriter, _ *http.Request, err error) { http.Error(w, err.Error(), 500) }
	a.Handle(mux, fail)
	came := ""
	mux.HandleFunc("/who", func(w http.ResponseWriter, r *http.Request) {
		came = r.RequestURI
		p, err := a.Person(r)
		if err != nil {
			http.Error(w, err.Error(), 401)
			return
		}
		_ = json.NewEncoder(w).Encode(p)
	})
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	get := func(path string) (int, string) {
		res, err := c.Get(app.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var b bytes.Buffer
		_, _ = b.ReadFrom(res.Body)
		return res.StatusCode, b.String()
	}
	if s, _ := get("/who"); s != 401 {
		t.Fatalf("without a session: %d", s)
	}
	id.life = 1 // every look renews
	if s, b := get("/auth/login?to=/who"); s != 200 || !strings.Contains(b, `"admin":true`) || !strings.Contains(b, `"sales"`) || !strings.Contains(b, "anna@example.com") {
		t.Fatalf("signed in: %d %s", s, b)
	}
	if at, err := a.Token(ctx, "a1"); err != nil || at != "at" {
		t.Fatalf("a token while the browser is away: %q %v", at, err)
	}
	if id.refresh == 0 {
		t.Fatal("nothing was renewed")
	}
	if local("//evil.example") != "/" || local("https://evil.example") != "/" || local("/firmen/3?x=1") != "/firmen/3?x=1" {
		t.Fatal("the way back leaves the app")
	}

	// They say once more that it is them, on one device. The app acts with that sign-in for whoever sits there, and
	// with the one from before for whoever sits at the other.
	id.life = 300
	get("/auth/login?to=/who")
	home, _ := url.Parse(app.URL)
	before := jar.Cookies(home)
	if s, b := get("/auth/login?to=/who%3Fx=1&max_age=3300"); s != 200 || id.within != "3300" || came != "/who?signedin=1&x=1" {
		t.Fatalf("asked for %q, back at %s: %d %s", id.within, came, s, b)
	}
	for want, cookies := range map[string][]*http.Cookie{"at": before, "at once more": jar.Cookies(home)} {
		r := httptest.NewRequest("GET", "/who", nil)
		for _, c := range cookies {
			r.AddCookie(c)
		}
		p, err := a.Person(r)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := a.Token(who.With(ctx, p), "a1"); err != nil || got != want {
			t.Errorf("the app acts with %q instead of %q: %v", got, want, err)
		}
	}
	if get("/auth/login?to=/who"); id.within != "" {
		t.Error("a sign-in like any other asks for the password")
	}
	id.life = 1

	// A call through the gateway, and ones that are none.
	bearer := func(token string) error {
		r := httptest.NewRequest("POST", "/mcp", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		p, _, err := a.Bearer(r)
		if err == nil && (p.Sub != "a1" || !p.Admin) {
			t.Errorf("the wrong person: %+v", p)
		}
		return err
	}
	if err := bearer(id.token(map[string]any{"typ": "Bearer", "azp": "cell-mcp"})); err != nil {
		t.Fatal(err)
	}
	// Asked for somebody who never opened the app, by a call that names no language, it speaks the company's.
	for want, extra := range map[string]map[string]any{"de": {"sub": "new"}, "en": {"sub": "new", "locale": "en"}} {
		extra["typ"], extra["azp"], extra["aud"] = "Bearer", "cell-mcp", "crm/waiting"
		r := httptest.NewRequest("POST", "/mcp", nil)
		r.Header.Set("Authorization", "Bearer "+id.token(extra))
		if p, _, only, err := a.Tools(r); err != nil || !only || p.Lang != want {
			t.Errorf("%v: %q, only %v, %v", extra, p.Lang, only, err)
		}
	}
	for name, extra := range map[string]map[string]any{
		"an ID token":              {"typ": "ID", "azp": "cell-mcp"},
		"another app's token":      {"typ": "Bearer", "azp": "notes"},
		"a token for another app":  {"typ": "Bearer", "azp": "cell-mcp", "aud": "notes"},
		"a token that has run out": {"typ": "Bearer", "azp": "cell-mcp", "exp": time.Now().Add(-time.Hour).Unix()},
	} {
		if bearer(id.token(extra)) == nil {
			t.Errorf("%s got in", name)
		}
	}

	// The identity ends the session: over the back channel, then by refusing to renew.
	end := func(extra map[string]any) int {
		res, err := http.PostForm(app.URL+"/auth/ended", url.Values{"logout_token": {id.token(extra)}})
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if s := end(nil); s != 400 {
		t.Fatalf("an ID token ended a session: %d", s)
	}
	if s, _ := get("/who"); s != 200 {
		t.Fatal("the session is gone")
	}
	if s := end(map[string]any{"events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}}}); s != 200 {
		t.Fatalf("a logout token: %d", s)
	}
	if s, _ := get("/who"); s != 401 {
		t.Fatal("the session lives on")
	}
	get("/auth/login?to=/who")
	id.locked = true
	time.Sleep(1100 * time.Millisecond)
	if s, _ := get("/who"); s != 401 {
		t.Fatal("a locked person is still in")
	}

	// The platform brings people.
	scim := func(method, path, key, body string) (int, string) {
		r, _ := http.NewRequest(method, app.URL+"/scim/v2"+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+key)
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var b bytes.Buffer
		_, _ = b.ReadFrom(res.Body)
		return res.StatusCode, b.String()
	}
	if s, _ := scim("GET", "/Users", "wrong", ""); s != 401 {
		t.Fatal("SCIM without the key")
	}
	if s, b := scim("POST", "/Users", "people-key", `{"externalId":"b2","userName":"ben@example.com","displayName":"Ben Kurz","preferredLanguage":"de","active":true}`); s != 201 || !strings.Contains(b, `"preferredLanguage":"de"`) {
		t.Fatal(s, b)
	}
	if _, b := scim("GET", "/Users?filter="+url.QueryEscape(`externalId eq "b2"`), "people-key", ""); !strings.Contains(b, `"totalResults":1`) || !strings.Contains(b, "Ben Kurz") {
		t.Fatal(b)
	}
	if ps, _ := a.People(ctx); len(ps) != 2 {
		t.Fatalf("people: %+v", ps)
	}
	// The platform's language counts until they read another one here, and again once it changes there.
	reads := func(want, home string) {
		t.Helper()
		if p, err := a.Get(ctx, "b2"); err != nil || p.Lang != want || p.Home != home {
			t.Fatalf("Ben reads %s, the platform says %s, %v; want %s and %s", p.Lang, p.Home, err, want, home)
		}
	}
	reads("de", "de")
	if _, _, err := db.Exec(ctx, `UPDATE kit_person SET lang='en' WHERE sub='b2'`); err != nil {
		t.Fatal(err)
	}
	put := func(lang string) {
		scim("PUT", "/Users/b2", "people-key", `{"externalId":"b2","userName":"ben@example.com","displayName":"Ben Kurz","preferredLanguage":"`+lang+`","active":true}`)
	}
	put("de")
	reads("en", "de")
	put("en-GB")
	put("de")
	reads("de", "de")
	if s, _ := scim("DELETE", "/Users/b2", "people-key", ""); s != 204 {
		t.Fatal(s)
	}
	if ps, _ := a.People(ctx); len(ps) != 1 {
		t.Fatalf("people after one left: %+v", ps)
	}
}
