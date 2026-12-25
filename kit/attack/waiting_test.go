package attack_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/attack"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// What the platform gets to ask what waits for somebody who is not here opens that one tool and nothing else.
func TestWhatWaitsOpensNothingElse(t *testing.T) {
	s, sent := stage(t)
	propose := func(p desk.Proposal) desk.Proposal {
		t.Helper()
		p, err := s.Kit.Desk.Propose(who.With(t.Context(), who.Person{Via: who.Auto}), p)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	s.Page("ben").Must("writeLetter", map[string]any{"text": "Hallo"}, nil)
	card := propose(desk.Proposal{Op: "sendLetter", Input: []byte(`{"id":1}`), Title: "Brief an Jan", For: "ben"})
	propose(desk.Proposal{Op: "sendLetter", Input: []byte(`{"id":1}`), Title: "Geheim", For: "ada"})

	away := s.Waiting("ben")
	n, raw := away.Call("listWaiting", nil)
	if n != 200 || !strings.Contains(string(raw), "Brief an Jan") || strings.Contains(string(raw), "Geheim") {
		t.Fatalf("what waits for ben: %d %s", n, raw)
	}
	names := func(c *attack.Caller) (out []string) {
		var l struct {
			Result struct{ Tools []struct{ Name string } }
		}
		if _, raw := c.RPC("tools/list", nil); json.Unmarshal(raw, &l) != nil {
			t.Fatalf("no list: %s", raw)
		}
		for _, x := range l.Result.Tools {
			out = append(out, x.Name)
		}
		return out
	}
	if l := names(away); !slices.Equal(l, []string{"listWaiting"}) {
		t.Errorf("it shows %v", l)
	}
	for _, m := range []string{"ping", "initialize"} {
		if n, raw := away.RPC(m, map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "x", "version": "1"}}); n != 200 || strings.Contains(string(raw), `"error"`) || strings.Contains(string(raw), "Ben Berg") {
			t.Errorf("%s: %d %s", m, n, raw)
		}
	}
	for _, m := range []string{"prompts/list", "resources/list", "resources/read", "logging/setLevel", "completion/complete"} {
		if _, raw := away.RPC(m, map[string]any{}); !strings.Contains(string(raw), `"error"`) {
			t.Errorf("%s: %s", m, raw)
		}
	}
	// Every other tool, with input that would work.
	for _, o := range s.Kit.R.All() {
		if o.Name == "listWaiting" {
			continue
		}
		if n, raw := away.Call(o.Name, map[string]any{"id": card.ID, "title": card.Title, "text": "x"}); n == 200 {
			t.Errorf("it opens %s: %s", o.Name, raw)
		}
	}
	if len(*sent) != 0 {
		t.Error("something went out")
	}
	for _, x := range []struct{ method, path string }{
		{"POST", "/api/listWaiting"}, {"POST", "/api/getMe"}, {"GET", "/api/log.csv"}, {"GET", "/api/openapi.json"}, {"GET", "/api/live"}, {"GET", "/api/files/1"}, {"POST", "/api/files"},
		{"POST", "/knowledge/check"}, {"GET", "/scim/v2/Users"},
	} {
		if n, _, raw := away.Do(x.method, x.path, strings.NewReader("{}"), map[string]string{"Content-Type": "application/json"}); n != 401 {
			t.Errorf("%s %s: %d %s", x.method, x.path, n, raw)
		}
	}

	// Who is there asks with the ordinary token, as before.
	if l := names(s.Assistant("ben")); !slices.Contains(l, "listWaiting") || !slices.Contains(l, "sendLetter") {
		t.Errorf("an ordinary token shows %v", l)
	}
	s.Assistant("ben").Must("listWaiting", nil, nil)

	// One that is nearly the same is none.
	for name, c := range map[string]map[string]any{
		"for another app": {"aud": "other/waiting"}, "for two": {"aud": []string{"the-app/waiting", "other"}}, "by the app itself": {"azp": "the-app"},
		"by another client": {"azp": "other"}, "an ID token": {"typ": "ID"}, "nobody's": {"sub": ""}, "for more than that": {"aud": "the-app/waiting/x"},
	} {
		claims := map[string]any{"aud": "the-app/waiting"}
		for k, v := range c {
			claims[k] = v
		}
		if n, raw := s.Token(s.Identity.Token("ben", claims)).Call("listWaiting", nil); n != 401 {
			t.Errorf("a token %s: %d %s", name, n, raw)
		}
	}

	// Asking makes no account, and a locked one gets no answer.
	if n, raw := s.Waiting("eve").Call("listWaiting", nil); n != 200 {
		t.Errorf("somebody who was never here: %d %s", n, raw)
	}
	if n, err := store.One[int](t.Context(), s.Kit.DB, `SELECT count(*) FROM kit_person WHERE sub='eve'`); err != nil || n != 0 {
		t.Errorf("asking made an account: %d %v", n, err)
	}
	if _, _, err := s.Kit.DB.Exec(t.Context(), `UPDATE kit_person SET active=0 WHERE sub='ben'`); err != nil {
		t.Fatal(err)
	}
	if n, raw := away.Call("listWaiting", nil); n == 200 {
		t.Errorf("a locked account: %s", raw)
	}
}

// A card that runs nothing, or something an update took away, is no way around the app's rule about who may use what.
func TestCardsWithoutAnOperationKeepSecrets(t *testing.T) {
	sent := &[]string{}
	a := post(sent)
	open := []string{"getMe", "listWaiting", "listProposals", "getProposal", "acceptProposal", "declineProposal", "postponeProposal", "handProposal", "for-all"}
	a.MayUse = func(ctx context.Context, name string) error {
		if p := who.From(ctx); p.Admin || slices.Contains(open, name) {
			return nil
		}
		return fault.New(403, "keepers-only", "Das machen andere. | | ", "Others do this. | | ")
	}
	setup := a.Setup
	a.Setup = func(k *app.Kit) error { k.Desk.Share(nil); return setup(k) }
	s := attack.New(t, a, ada, ben, eve)
	adas, bens := s.Page("ada"), s.Page("ben")
	lay := func(p desk.Proposal) int64 {
		t.Helper()
		p, err := s.Kit.Desk.Propose(who.With(t.Context(), who.Person{Via: who.Rule}), p)
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	secret := []int64{
		lay(desk.Proposal{Kind: "accepted", Ref: "document/1", Title: "Geheimkunde nimmt an", Why: "4.200 Euro"}),
		lay(desk.Proposal{Kind: "accepted", Ref: "document/2", Title: "Geheimkunde für Ada", For: "ada"}),
		lay(desk.Proposal{Kind: desk.Report, Ref: "routine/1", Title: "Geheimbericht"}),
		lay(desk.Proposal{Title: "Geheim ohne Art"}),
	}
	old := lay(desk.Proposal{Op: "sendLetter", Ref: "letter/9", Input: []byte(`{"id":9}`), Title: "Geheimbrief"})
	if _, _, err := s.Kit.DB.Exec(t.Context(), `UPDATE proposal SET op='sentBefore' WHERE id=?`, old); err != nil {
		t.Fatal(err)
	}
	secret = append(secret, old)
	free := lay(desk.Proposal{Kind: "for-all", Title: "Kuchen in der Küche"})
	own := lay(desk.Proposal{Kind: desk.Report, Ref: "routine/2", Title: "Dein Bericht", For: "ben"})

	for _, c := range []*attack.Caller{bens, s.Assistant("ben")} {
		for op, in := range map[string]any{"listWaiting": nil, "listProposals": map[string]any{"state": "all", "team": true}} {
			n, raw := c.Call(op, in)
			if n != 200 || strings.Contains(string(raw), "Geheim") || !strings.Contains(string(raw), "Kuchen") || !strings.Contains(string(raw), "Dein Bericht") {
				t.Errorf("%s: %s: %d %s", c.Name, op, n, raw)
			}
		}
		for _, id := range secret {
			for op, in := range map[string]map[string]any{"getProposal": {}, "acceptProposal": {"title": "Geheimkunde nimmt an"}, "declineProposal": {}, "postponeProposal": {"until": "2099-01-01"}, "handProposal": {"to": "me"}} {
				in["id"] = id
				if n, raw := c.Call(op, in); n == 200 || strings.Contains(string(raw), "Geheim") {
					t.Errorf("%s: %s of %d: %d %s", c.Name, op, id, n, raw)
				}
			}
		}
	}
	if n, err := store.One[int](t.Context(), s.Kit.DB, `SELECT count(*) FROM proposal WHERE state='open' AND for_sub IN ('','ada') AND title LIKE 'Geheim%'`); err != nil || n != len(secret) {
		t.Errorf("%d of %d still wait %v", n, len(secret), err)
	}
	if n, raw := adas.Call("handProposal", map[string]any{"id": secret[0], "to": "ben"}); n == 200 || !strings.Contains(string(raw), "not-theirs") {
		t.Errorf("handed to somebody who may not see it: %d %s", n, raw)
	}
	// What is for them stays theirs, and who may see it all answers it.
	for _, id := range []int64{free, own} {
		bens.Must("acceptProposal", map[string]any{"id": id}, nil)
	}
	adas.Must("acceptProposal", map[string]any{"id": secret[0]}, nil)
	if n, raw := adas.Call("listWaiting", nil); n != 200 || !strings.Contains(string(raw), "Geheimkunde für Ada") || !strings.Contains(string(raw), fmt.Sprintf("proposal/%d", old)) {
		t.Errorf("ada: %d %s", n, raw)
	}
}
