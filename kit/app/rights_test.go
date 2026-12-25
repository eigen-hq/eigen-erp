package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// Who may use what, and who may take back what: said before anything else, and nobody is offered what would
// be refused.
func TestWhoMayUseAndTakeBack(t *testing.T) {
	a := notes(new(int))
	no := fault.New(403, "not-yours", "Das machen andere. | | ", "Others do this. | | ")
	a.MayUse = func(ctx context.Context, name string) error {
		if name == "addNote" && who.From(ctx).Sub == "ben" {
			return no
		}
		return nil
	}
	a.MayUndo = func(ctx context.Context, e store.Entry) error {
		if e.BySub != who.From(ctx).Sub {
			return no
		}
		return nil
	}
	k, err := New(t.Context(), a, slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	as := func(sub string) context.Context {
		return who.With(t.Context(), who.Person{Sub: sub, Via: who.Page, Lang: "de"})
	}
	code := func(sub, name, in string) string {
		t.Helper()
		if _, err := k.R.Run(as(sub), name, []byte(in)); err != nil {
			return fault.Of(err).Code
		}
		return ""
	}
	if got := code("ben", "addNote", `{"nonsense":1}`); got != "not-yours" {
		t.Errorf("ben adds: %q", got)
	}
	if got := code("ida", "addNote", `{"text":"x"}`); got != "" {
		t.Errorf("ida adds: %q", got)
	}
	has := func(sub string) bool {
		return slices.ContainsFunc(k.R.Tools(as(sub)), func(o *op.Op) bool { return o.Name == "addNote" })
	}
	if has("ben") || !has("ida") {
		t.Error("the lists of tools do not follow")
	}
	for sub, want := range map[string]string{"ida": "", "ben": "Das machen andere.", "eva": "Das machen andere."} {
		l, err := op.Call[Acts](as(sub), k.R, "listLog", map[string]any{})
		if err != nil || len(l.Acts) == 0 || words.Read(l.Acts[0].Lasting, "de") != want {
			t.Errorf("%s sees %+v %v", sub, l.Acts, err)
			continue
		}
		if want != "" {
			if got := code(sub, "undo", fmt.Sprintf(`{"act":%d}`, l.Acts[0].ID)); got != "not-yours" {
				t.Errorf("%s takes it back: %q", sub, got)
			}
		}
	}
}

// A card whose place another took says where that one is. What a standing order found stays with whoever gave it.
func TestWhereTheCardIs(t *testing.T) {
	k, err := New(t.Context(), notes(new(int)), slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	k.Desk.Share(nil)
	as := func(sub string) context.Context {
		return who.With(t.Context(), who.Person{Sub: sub, Via: who.Assistant, Lang: "de"})
	}
	lay := func(p desk.Proposal) int64 {
		t.Helper()
		p, err := k.Desk.Propose(as("ida"), p)
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	old := lay(desk.Proposal{Op: "sendNote", Ref: "note/1", Title: "Notiz an Ben", Input: []byte(`{"id":1}`)})
	lay(desk.Proposal{Op: "sendNote", Ref: "note/1", Title: "Notiz an Ben und Eva", Input: []byte(`{"id":1}`)})
	last := lay(desk.Proposal{Op: "sendNote", Ref: "note/1", Title: "Notiz an alle", Input: []byte(`{"id":1}`)})
	_, err = k.R.Run(as("ida"), "acceptProposal", fmt.Appendf(nil, `{"id":%d}`, old))
	if s := fault.Of(err).Say("de"); s.Code != "newer" || s.Detail != "Notiz an alle" || s.Next != fmt.Sprintf("Sieh sie dir an und entscheide dort. getProposal, id %d.", last) {
		t.Errorf("a yes to an earlier version: %+v", s)
	}
	found := lay(desk.Proposal{Kind: desk.Report, For: "ida", Title: "Wer schweigt", Why: "Werft 9"})
	for sub, sees := range map[string]bool{"ida": true, "ben": false} {
		if _, err := k.Desk.Get(as(sub), found); (err == nil) != sees {
			t.Errorf("%s: %v", sub, err)
		}
		if _, err := k.Desk.Get(as(sub), last); err != nil {
			t.Errorf("%s does not see what is shared: %v", sub, err)
		}
	}
}

// Whoever works through an AI hears the number that takes a change back, and finds what somebody did on a day.
func TestTakenBackByItsNumber(t *testing.T) {
	k, err := New(t.Context(), notes(new(int)), slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	ctx := who.With(t.Context(), who.Person{Sub: "ida", Name: "Ida", Via: who.Assistant, Lang: "en"})
	tell := func(name, in string) (out struct {
		Undo int64
		Acts []struct{ Op, Title string }
	}) {
		t.Helper()
		_, text, err := k.R.Tell(ctx, name, json.RawMessage(in))
		if err == nil {
			err = json.Unmarshal(text, &out)
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return out
	}
	added := tell("addNote", `{"text":"x"}`)
	if added.Undo == 0 {
		t.Fatal("no number to take it back")
	}
	if waits := tell("sendNote", `{"id":1}`); waits.Undo != 0 {
		t.Error("a card that waits is nothing to take back")
	}
	today := time.Now().In(k.Config.Zone)
	for in, n := range map[string]int{`{"by":"me"}`: 1, `{"by":"nobody"}`: 0, `{"since":"` + today.Format(time.DateOnly) + `","until":"` + today.Format(time.DateOnly) + `"}`: 1,
		`{"until":"` + today.AddDate(0, 0, -1).Format(time.DateOnly) + `"}`: 0} {
		if l := tell("listLog", in); len(l.Acts) != n {
			t.Errorf("%s: %+v", in, l.Acts)
		}
	}
	tell("undo", fmt.Sprintf(`{"act":%d}`, added.Undo))
}
