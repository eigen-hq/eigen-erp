package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// TestRoutine: a standing order in a whole app. What leaves the house waits for a yes, and nobody
// else reads in the log what someone ordered.
func TestRoutine(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sent := 0
	a := notes(&sent)
	a.DemoPeople = []who.Person{{Sub: "ida", Name: "Ida"}, {Sub: "ben", Name: "Ben"}}
	k, err := New(ctx, a, slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	run := func(sub, name, in string, out any) error {
		t.Helper()
		v, err := k.R.Run(who.With(ctx, who.Person{Sub: sub, Via: who.Page, Lang: "de"}), name, json.RawMessage(in))
		if err == nil && out != nil {
			raw, _ := json.Marshal(v)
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
	must(run("ida", "addNote", `{"text":"Hallo"}`, nil))
	must(run("ida", "addRoutine", `{"title":"Notizen an Ben","task":"Schick Ben die neueste Notiz","days":[1]}`, nil))
	must(run("ida", "runRoutine", `{"id":1}`, nil))
	done := make(chan error, 1)
	go func() { done <- k.Jobs.Run(ctx) }()
	wait, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	must(k.Jobs.Idle(wait))
	cards, err := k.Desk.Open(ctx, "ida")
	must(err)
	kinds := map[string]desk.Proposal{}
	for _, c := range cards {
		kinds[c.Kind] = c
	}
	if len(cards) != 2 || sent != 0 || kinds["sendNote"].For != "ida" || kinds["sendNote"].Talk != kinds[Report].Talk || kinds[Report].Why != "Liegt für dich bereit." {
		t.Fatalf("%d sent, %+v", sent, cards)
	}
	if others, err := k.Desk.Open(ctx, "ben"); err != nil || len(others) != 0 {
		t.Fatal(others, err)
	}

	var l struct{ Acts []store.Entry }
	must(run("ida", "listLog", `{}`, &l))
	var made int64
	for _, e := range l.Acts {
		if e.Op == "addRoutine" {
			made = e.ID
		}
	}
	if made == 0 || l.Acts[0].Op != Report || l.Acts[0].Via != string(who.Auto) || l.Acts[0].BySub != "ida" {
		t.Fatalf("%+v", l.Acts)
	}
	l.Acts = nil
	must(run("ben", "listLog", `{}`, &l))
	for _, e := range l.Acts {
		if e.Ref == "routine/1" {
			t.Errorf("Ben reads %+v", e)
		}
	}
	// What Ben may not see leaves no hole in the page he asks for.
	for who, more := range map[string]bool{"ben": false, "ida": true} {
		var p Acts
		must(run(who, "listLog", `{"limit":1}`, &p))
		if len(p.Acts) != 1 || p.More != more || who == "ben" && p.Acts[0].Op != "addNote" {
			t.Errorf("one act for %s: %+v", who, p)
		}
	}
	act, _ := json.Marshal(map[string]int64{"act": made})
	for _, name := range []string{"getAct", "undo"} {
		if err := run("ben", name, string(act), nil); err == nil || fault.Of(err).Status != 404 {
			t.Error("Ben may", name, err)
		}
	}
	must(run("ida", "undo", string(act), nil))
	cancel()
	must(<-done)
}
