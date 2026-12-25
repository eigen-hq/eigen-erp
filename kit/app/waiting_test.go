package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// TestWaiting: what waits for a person, a yes for later, and cards that go to a colleague.
func TestWaiting(t *testing.T) {
	sent := 0
	a := notes(&sent)
	a.DemoPeople = []who.Person{{Sub: "ida", Name: "Ida"}, {Sub: "ben", Name: "Ben"}}
	a.Short = func(_ context.Context, p desk.Proposal) Short {
		if p.Kind == "call" {
			return Short{Yes: words.T{De: "Angerufen", En: "Called"}, No: words.T{De: "Nein", En: "No"}, Urgent: true}
		}
		return Short{}
	}
	a.Waiting = func(context.Context, *Kit) ([]Waiting, error) {
		return []Waiting{{Ref: "day/2026-01-07", Title: "Mittwoch bestätigen", Due: "2026-01-08", At: store.Now()}}, nil
	}
	setup := a.Setup
	a.Setup = func(k *Kit) error { k.Desk.Share(nil); return setup(k) }
	k, err := New(t.Context(), a, slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	as := func(sub string, via who.Via) context.Context {
		return who.With(t.Context(), who.Person{Sub: sub, Via: via, Lang: "de"})
	}
	ida, ben := as("ida", who.Page), as("ben", who.Page)
	run := func(ctx context.Context, name string, in any, out any) error {
		t.Helper()
		raw, _ := json.Marshal(in)
		v, err := k.R.Run(ctx, name, raw)
		if err == nil && out != nil {
			raw, _ = json.Marshal(v)
			err = json.Unmarshal(raw, out)
		}
		return err
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	type M = map[string]any
	must(run(ida, "addNote", M{"text": "Hallo"}, nil))
	prepare := func(why string) desk.Proposal {
		t.Helper()
		p, err := k.Desk.Propose(as("", who.Auto), desk.Proposal{Op: "sendNote", Kind: "sendNote", Input: json.RawMessage(`{"id":1}`), Title: "Notiz an Jan", Why: why, Without: "Er wartet.", Ref: "note/1", For: "ida"})
		must(err)
		return p
	}
	first := prepare("Er hat [gestern](#note/1) gefragt.")
	if got := plain("Er hat [gestern](#note/1) **gefragt**."); got != "Er hat gestern gefragt." {
		t.Fatal(got)
	}
	second := prepare("Er hat noch einmal gefragt.")
	_, err = k.Desk.Propose(as("", who.Auto), desk.Proposal{Kind: "call", Title: "Jan anrufen", Ref: "note/1"})
	must(err)

	var l struct {
		Tasks []struct {
			Type     string `json:"@type"`
			UID      string
			Title    string
			Due      string
			Priority int
			Links    map[string]struct{ Href string }
			Actions  []Action `json:"cell.internal:actions"`
		}
	}
	must(run(ida, "listWaiting", M{}, &l))
	if len(l.Tasks) != 3 || l.Tasks[0].Title != "Jan anrufen" || l.Tasks[0].Priority != 1 || len(l.Tasks[0].Actions) != 2 || l.Tasks[0].Actions[0].Tool != "acceptProposal" || l.Tasks[0].Actions[0].Arguments["title"] != "Jan anrufen" {
		t.Fatalf("%+v", l.Tasks)
	}
	if c := l.Tasks[1]; c.UID != fmt.Sprint("proposal/", first.ID) || c.Links["open"].Href != fmt.Sprint(k.Config.URL, "/to/proposal/", second.ID) || len(c.Actions) != 0 {
		t.Fatalf("a better version is the same matter: %+v", c)
	}
	if d := l.Tasks[2]; d.UID != "day/2026-01-07" || d.Due != "2026-01-08T00:00:00" {
		t.Fatalf("%+v", d)
	}

	// Ben sees Ida's card because the app shares them, and takes it over.
	must(run(ben, "handProposal", M{"id": second.ID, "to": "me"}, nil))
	must(run(ida, "listWaiting", M{}, &l))
	if len(l.Tasks) != 2 {
		t.Fatal("handed on, it no longer waits for her")
	}
	var ps struct{ Proposals []desk.Proposal }
	must(run(ida, "listProposals", M{"team": true}, &ps))
	if len(ps.Proposals) != 2 || ps.Proposals[0].For != "ben" && ps.Proposals[1].For != "ben" {
		t.Fatalf("%+v", ps.Proposals)
	}
	if err := run(ben, "handProposal", M{"id": second.ID, "to": "Niklas"}, nil); fault.Of(err).Code != "no-such-colleague" {
		t.Fatal(err)
	}

	// Yes, but tomorrow at eight. An AI cannot say it for them.
	at := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	if err := run(as("ben", who.Auto), "acceptProposal", M{"id": second.ID, "at": at}, nil); err == nil {
		t.Fatal("agreed by itself")
	}
	if err := run(ben, "acceptProposal", M{"id": second.ID, "at": "2020-01-01T08:00:00Z"}, nil); fault.Of(err).Status != 400 {
		t.Fatal("a time that has passed", err)
	}
	must(run(ben, "acceptProposal", M{"id": second.ID, "at": at}, nil))
	must(k.Desk.Wake(as("", who.Rule)))
	if p, _ := k.Desk.Get(ben, second.ID); p.State != "timed" || sent != 0 {
		t.Fatal("too early", p.State, sent)
	}
	soon := func(id int64) {
		must(k.DB.Update(t.Context(), "proposal", id, store.Set{"until": store.Time(time.Now().Add(-time.Second))}))
		must(k.Desk.Wake(as("", who.Rule)))
	}
	soon(second.ID)
	if p, _ := k.Desk.Get(ben, second.ID); p.State != "done" || p.DecidedBy != "ben" || sent != 1 {
		t.Fatal("not done at its time", p.State, p.DecidedBy, sent)
	}
	// A newer version stops it and says so; one that fails comes back with the reason.
	third := prepare("Er fragt wieder.")
	must(run(ida, "acceptProposal", M{"id": third.ID, "at": at}, nil))
	must(run(ida, "postponeProposal", M{"id": third.ID, "until": store.Now()}, nil))
	if p, _ := k.Desk.Get(ida, third.ID); p.State != "open" || p.Until != "" {
		t.Fatal("taken back, it is on the desk again", p.State)
	}
	must(run(ida, "acceptProposal", M{"id": third.ID, "at": at}, nil))
	fourth := prepare("Er hat abgesagt.")
	if p, _ := k.Desk.Get(ida, third.ID); p.State != "gone" || fourth.Why == "Er hat abgesagt." {
		t.Fatal("the version before is still on its way", p.State, fourth.Why)
	}
	must(run(ida, "acceptProposal", M{"id": fourth.ID, "at": at, "changes": M{"id": 99}}, nil))
	soon(fourth.ID)
	if p, _ := k.Desk.Get(ida, fourth.ID); p.State != "failed" || p.Result == "" {
		t.Fatal("a failure nobody hears of", p.State)
	}
	if err := run(ida, "getProposal", M{"id": fourth.ID}, nil); err != nil {
		t.Fatal(err)
	}
}
