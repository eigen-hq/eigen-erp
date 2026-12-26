package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-kit/cell"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// What leaves the house in another app needs a yes too. That app puts it into words, and the person says yes
// where they are: its question lies here as a card, and their yes carries the call out there. One yes, and
// nothing waits in two places.

// StepThere is the operation of such a card.
const StepThere = "doElsewhere"

// There is a step in another app that waits for a yes here.
type There struct {
	Tool  string         `json:"tool" jsonschema:"that app's tool, such as erp_sendDocument"`
	Input map[string]any `json:"input,omitempty"`
	App   string         `json:"app" jsonschema:"that app, as people know it"`
	URL   string         `json:"url,omitempty" jsonschema:"where to look at it there"`
	Text  string         `json:"text,omitempty" jsonschema:"what they read before they say yes, such as the mail that goes out"`
	Sub   string         `json:"sub" jsonschema:"whose step it is: the other app asked them, and does it as them"`
	Lang  string         `json:"lang,omitempty" jsonschema:"the language it was asked in: in another one the question would read differently"`
	Asks  cell.Asks      `json:"asks" jsonschema:"that app's question, which their yes answers"`
}

// Did is what came of it there.
type Did struct {
	App    string `json:"app"`
	Answer any    `json:"answer,omitempty"`
}

func (a *Agent) elsewhere(d *desk.Desk) {
	a.desk = d
	op.Add(a.R, op.Op{Name: StepThere, Kind: op.Reach, Closed: "the words on its card are the other app's own; useOtherApp prepares it.", Spoken: true,
		Title: words.T{De: "In einer anderen App erledigt", En: "Done in another app"}, Does: words.T{De: "In einer anderen App erledigen", En: "Do it in another app"},
		Lasting: words.T{De: "Was in der anderen App geschehen ist, nimmst du dort zurück.", En: "What happened in the other app is taken back there."}.Both(),
		About:   "Does what waits in another of the company's apps, once the person said yes to that app's question."},
		a.there,
		op.Card(func(_ context.Context, in There) (string, string) { return in.title(), "" }),
		op.Reads(func(_ context.Context, in There) string { return in.Text }),
		// What the other app says to somebody is for them, and nobody else's yes counts there.
		op.May(func(ctx context.Context, in There) error {
			if who.From(ctx).Sub == in.Sub {
				return nil
			}
			return fault.New(403, "not-yours", "Das ist nicht dein Schritt. | Die andere App hat jemand anderen gefragt. | ", "This is somebody else's step. | The other app asked somebody else. | ")
		}),
		op.Again(func(_ context.Context, waits, now There) bool { return waits.same(now) }))
}

func (t There) same(o There) bool {
	return t.Tool == o.Tool && t.Sub == o.Sub && reflect.DeepEqual(plainly(t.Input), plainly(o.Input))
}

// plainly is an input as it reads after a way through JSON.
func plainly(in map[string]any) (out map[string]any) {
	raw, _ := json.Marshal(in)
	_ = json.Unmarshal(raw, &out)
	return out
}

// title is the first line of the question; what is to be read before the yes stands below it.
func (t There) title() string {
	s, _, _ := strings.Cut(t.Asks.Says, "\n")
	return strings.TrimSpace(s)
}

func (t *There) asks(q *cell.Asks) {
	t.Asks = *q
	_, text, _ := strings.Cut(q.Says, "\n")
	t.Text = strings.TrimSpace(text)
}

// Elsewhere has another app's tool do something, as the person in ctx. What that app wants a yes for lies here as
// a card then, and out is the card: about says what it is about here, and why now.
func (a *Agent) Elsewhere(ctx context.Context, t There, about desk.Proposal) (out any, err error) {
	var got json.RawMessage
	err = a.reach(ctx, t.Tool, t.Input, nil, &got)
	var q *cell.Asks
	if !errors.As(err, &q) {
		return got, err
	}
	t.asks(q)
	return a.lay(ctx, t, about)
}

// lay puts the question on a card. There is one for each step: it takes the place of those that waited for the
// same, and says beside the question what they said.
func (a *Agent) lay(ctx context.Context, t There, p desk.Proposal) (_ desk.Proposal, err error) {
	t.Sub, t.Lang = who.From(ctx).Sub, who.From(ctx).Lang
	raw, err := json.Marshal(t)
	if err != nil {
		return p, err
	}
	return p, a.R.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		all, err := store.All[desk.Proposal](ctx, a.R.DB, `SELECT id, input, ref, why, without, rank FROM proposal WHERE op=? AND state NOT IN ('done','no','gone') ORDER BY id DESC`, StepThere)
		if err != nil {
			return err
		}
		all = slices.DeleteFunc(all, func(p desk.Proposal) bool {
			var o There
			return json.Unmarshal(p.Input, &o) != nil || !o.same(t)
		})
		if len(all) > 0 && p.Ref == "" {
			p = desk.Proposal{Ref: all[0].Ref, Why: all[0].Why, Without: all[0].Without, Rank: max(p.Rank, all[0].Rank)}
		}
		p.Op, p.Kind, p.Input, p.Title, p.For = StepThere, StepThere, raw, t.title(), t.Sub
		p.Why = cmp.Or(p.Why, words.T{De: "Dein Ja hier reicht, " + t.App + " erledigt es.", En: "Your yes here is enough, " + t.App + " does it."}.Both())
		if p, err = a.desk.Propose(ctx, p); err != nil {
			return err
		}
		for _, o := range all { // also what was put off, or lay there about something else
			if _, _, err := a.R.DB.Exec(ctx, `UPDATE proposal SET state='gone', decided_at=? WHERE id=? AND state<>'gone'`, store.Now(), o.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (a *Agent) reach(ctx context.Context, tool string, in any, yes *cell.Asks, out any) error {
	if a.Reach != nil {
		return a.Reach(ctx, tool, in, yes, out)
	}
	return a.Cell.UseAsking(ctx, tool, in, yes, out)
}

// there carries out what they said yes to.
func (a *Agent) there(ctx context.Context, t There) (Did, error) {
	if me := who.From(ctx); t.Lang != "" && me.Lang != t.Lang {
		me.Lang = t.Lang
		ctx = who.With(ctx, me)
	}
	var got json.RawMessage
	err := a.reach(ctx, t.Tool, t.Input, &t.Asks, &got)
	var q *cell.Asks
	var f *fault.Fault
	switch {
	case errors.As(err, &f) && f.Code == cell.DoneAlready: // the answer to this yes got lost before
		return Did{App: t.App}, nil
	case errors.Is(err, cell.ErrNoAnswer):
		return Did{}, fault.New(502, "not-sure",
			"Ob es geschehen ist, weiß ich nicht. | "+t.App+" hat dein Ja bekommen, aber nicht zu Ende geantwortet. Vielleicht ist es schon erledigt. | Sieh zuerst in "+t.App+" nach. Fehlt es dort, sag hier noch einmal Ja.",
			"I do not know whether it was done. | "+t.App+" got your yes but did not finish its answer. It may be done already. | Look in "+t.App+" first. If it is missing there, say yes here once more.").With(err)
	}
	if errors.As(err, &q) { // it was changed there since: their yes was to other words
		before := t.title()
		t.asks(q)
		if _, err := a.lay(ctx, t, desk.Proposal{}); err != nil {
			return Did{}, err
		}
		return Did{}, fault.New(409, "asks-anew",
			"In "+t.App+" steht es inzwischen anders. | Dein Ja galt: „"+before+"“. Passiert ist nichts. | Die Karte zeigt es jetzt, wie es ist. Sieh sie dir an und sag dort Ja.",
			"It has changed in "+t.App+" since. | Your yes was to: “"+before+"”. Nothing was done. | The card now shows it as it is. Look at it and say yes there.")
	}
	if err != nil {
		return Did{}, err
	}
	var w struct {
		Waits bool `json:"waits"`
	}
	if json.Unmarshal(got, &w) == nil && w.Waits {
		return Did{}, fault.New(409, "waits-there",
			"Das wartet jetzt in "+t.App+" auf dein Ja. | Es ist dort zu lang für eine Karte hier geworden, passiert ist noch nichts. | Öffne "+t.App+" und sag dort Ja.",
			"This now waits in "+t.App+" for your yes. | It has become too long for a card here, and nothing was done yet. | Open "+t.App+" and say yes there.")
	}
	d := Did{App: t.App}
	return d, json.Unmarshal(got, &d.Answer)
}
