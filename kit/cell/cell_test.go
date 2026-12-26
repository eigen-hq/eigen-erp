package cell

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/who"
)

// What now is part of every refusal, a sentence at an app like this one and steps at the platform.
func TestARefusalSaysWhatNow(t *testing.T) {
	for _, c := range []struct{ raw, now string }{
		{`{"error":"No room","code":"full","detail":"The disk is full.","next":[{"text":"Make room.","operation":"grow"},{"text":"Or ask here:","link":"https://help.example"}],"raw":"x"}`, "Make room. Or ask here: https://help.example"},
		{`{"error":"No room","code":"full","detail":"The disk is full.","next":"Make room."}`, "Make room."},
		{`{"error":"No room","code":"full","detail":"The disk is full."}`, ""},
	} {
		f := refused([]byte(c.raw), 409)
		if f == nil {
			t.Fatalf("%s: not read", c.raw)
		}
		if s := f.Say("en"); s != (fault.Said{Error: "No room", Code: "full", Detail: "The disk is full.", Next: c.now}) || f.Status != 409 {
			t.Errorf("%s: %+v", c.raw, s)
		}
	}
	for _, raw := range []string{"", "Bad Gateway", `{"message":"no"}`} {
		if f := refused([]byte(raw), 502); f != nil {
			t.Errorf("%q: %+v", raw, f)
		}
	}
}

// What does lasting harm the platform lets through only after a sign-in from a short while ago. At the page a
// button does that, elsewhere they get the way the platform names, and then the app acts with the new sign-in.
func TestSignInAgain(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/token" { // traded for one that still tells which sign-in it is from
			_, _ = w.Write([]byte(`{"access_token":"` + r.FormValue("subject_token") + `","expires_in":300}`))
			return
		}
		if r.Header.Get("Authorization") == "Bearer new" {
			return
		}
		w.Header().Set("WWW-Authenticate", `Bearer error="insufficient_user_authentication", max_age="43200"`)
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"error":"Please confirm that it is you","code":"sign-in-again","detail":"You signed in long ago.","next":[{"text":"Confirm it here:","link":"https://start.example/again"}]}`))
	}))
	defer s.Close()
	c := &Cell{API: s.URL, TokenURL: s.URL + "/token", Token: func(ctx context.Context, _ string) (string, error) { return who.From(ctx).Session, nil }}
	for _, x := range []struct {
		via     who.Via
		session string
		now     string // "": it goes through
	}{
		{who.Page, "old", "Sign in once more. Then you are back here and do it again."},
		{who.Chat, "old", "Confirm it here: https://start.example/again"},
		{who.Page, "new", ""},
		{who.Page, "old", "Sign in once more. Then you are back here and do it again."},
	} {
		err := c.Call(who.With(t.Context(), who.Person{Sub: "a1", Via: x.via, Session: x.session, Lang: "en"}), http.MethodDelete, "/v0/users/tom", nil, nil)
		var f *fault.Fault
		if x.now == "" {
			if err != nil {
				t.Error(err)
			}
		} else if !errors.As(err, &f) || f.Status != 401 || f.Within != 12*time.Hour || f.Say("en").Next != x.now || !strings.HasPrefix(f.Says.De, "Please confirm that it is you | You signed in long ago. | ") {
			t.Errorf("%s with the %s sign-in: %v", x.via, x.session, err)
		}
	}
	// Somebody who only ever comes with an assistant has no session here. What the app does by itself a moment
	// later goes on with what their call opened.
	c.Token = func(context.Context, string) (string, error) { return "", errors.New("nobody is signed in") }
	lea := who.With(t.Context(), who.Person{Sub: "lea", Via: who.Assistant})
	for _, ctx := range []context.Context{WithBearer(lea, "new"), lea} {
		if err := c.Call(ctx, http.MethodDelete, "/v0/users/tom", nil, nil); err != nil {
			t.Error(err)
		}
	}
}
