package app

import (
	"context"
	"log/slog"
	"testing"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// A yes that an AI passes on counts for what the card showed. What it changed is its own call.
func TestYesIsForWhatWasSeen(t *testing.T) {
	sent := 0
	k, err := New(t.Context(), notes(&sent), slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	type in struct {
		ID int64 `json:"id"`
	}
	var by who.Via
	op.Add(k.R, op.Op{Name: "tickNote", Kind: op.Write, Title: words.T{De: "Notiz abhaken", En: "Tick a note"}, About: "Ticks a note.", Lasting: "a test"},
		func(ctx context.Context, _ in) (None, error) { by = who.From(ctx).Via; return None{}, nil })
	as := func(v who.Via) context.Context { return who.With(t.Context(), who.Person{Sub: "demo", Via: v}) }
	for _, x := range []struct {
		op      string
		via     who.Via
		changed bool
		code    string
		by      who.Via
	}{
		{"tickNote", who.Assistant, false, "", who.Page},
		{"tickNote", who.Assistant, true, "", who.Assistant},
		{"tickNote", who.Page, true, "", who.Page},
		{"sendNote", who.Assistant, true, "not-seen-yet", ""},
		{"sendNote", who.Page, true, "", ""},
	} {
		p, err := k.Desk.Propose(as(who.Auto), desk.Proposal{Op: x.op, Title: "x", Input: []byte(`{"id":1}`)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := op.Call[note](as(who.Page), k.R, "addNote", map[string]any{"text": "x"}); err != nil {
			t.Fatal(err)
		}
		by = ""
		yes := map[string]any{"id": p.ID, "title": "x"}
		if x.changed {
			yes["changes"] = map[string]any{"id": 2}
		}
		code := ""
		if _, err := op.Call[desk.Accepted](as(x.via), k.R, "acceptProposal", yes); err != nil {
			code = fault.Of(err).Code
		}
		if code != x.code || by != x.by {
			t.Errorf("%+v: code %q, ran as %q", x, code, by)
		}
	}
	if sent != 1 {
		t.Errorf("sent %d", sent)
	}
}
