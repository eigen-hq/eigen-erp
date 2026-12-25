// Package desk keeps prepared work: operations that are ready to run and wait
// for a person's yes. The agent prepares, the person decides, the app does it.
package desk

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// State is where a prepared step stands: gone is no longer needed, timed has its yes and is done at Until.
type State string

// Proposal is one prepared step.
type Proposal struct {
	ID    int64           `json:"id"`
	Op    string          `json:"op,omitempty" jsonschema:"the operation a yes runs; empty when the step is the person's own, such as a call"`
	Input json.RawMessage `json:"input" db:"input,json" jsonschema:"what it runs with"`
	Kind  string          `json:"kind" jsonschema:"what sort of step it is, for its card"`
	Title string          `json:"title"`
	Why   string          `json:"why,omitempty" jsonschema:"why this, why now"`
	// Without says what happens if nobody does it.
	Without   string `json:"without,omitempty" jsonschema:"what happens without it"`
	Ref       string `json:"ref,omitempty" jsonschema:"the thing it is about, such as company/12"`
	For       string `json:"for,omitempty" db:"for_sub" jsonschema:"whose decision it is; empty: anyone's"`
	Talk      int64  `json:"talk,omitempty"`
	Rank      int    `json:"rank" jsonschema:"higher comes first"`
	State     State  `json:"state" jsonschema:"open, later, timed (said yes to, done at until), done, no, gone (no longer needed) or failed"`
	Until     string `json:"until,omitempty" jsonschema:"when it comes back, for later; when it is done, for timed"`
	Answer    string `json:"answer,omitempty" jsonschema:"what the person said to it"`
	Result    string `json:"result,omitempty"`
	By        string `json:"by,omitempty" db:"by_sub"`
	At        string `json:"at"`
	DecidedBy string `json:"decidedBy,omitempty" db:"decided_by"`
	DecidedAt string `json:"decidedAt,omitempty" db:"decided_at"`
	// First is the number of the card this matter began as: a better version is a new card about the same.
	First int64 `json:"-" db:"first"`
}

const cols = `SELECT id, op, input, kind, title, why, without, ref, for_sub, talk, rank, state, until, answer, result, by_sub, at, decided_by, decided_at, first FROM proposal `

// Desk is the pile of prepared work.
type Desk struct {
	r *op.Registry
	// Decided hears every decision, so the app learns from it and does what
	// follows. It belongs to the same act: undone together.
	Decided func(ctx context.Context, p Proposal) error
	// Handed hears that a step went to a colleague (p.For), or to whoever comes first, so that what it is
	// about can go along. It belongs to the same act.
	Handed func(ctx context.Context, p Proposal) error
	// Spoke says when the person last wrote in a talk: a typed yes counts only after they saw the card.
	Spoke func(ctx context.Context, talk int64) time.Time
	// Person finds who said yes to something that is done later.
	Person func(ctx context.Context, sub string) (who.Person, error)
	// shared says whether this person sees the cards of colleagues.
	shared func(ctx context.Context) bool
}

type talkKey struct{}

// InTalk marks calls that come from a talk, so their cards appear in it.
func InTalk(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, talkKey{}, id)
}

// Waiting is what a caller learns whose call waits for a yes.
type Waiting struct {
	Waits    bool   `json:"waits"`
	Proposal int64  `json:"proposal"`
	Title    string `json:"title"`
	Says     string `json:"says"`
}

// New adds the desk's operations to the registry and takes its open questions.
func New(r *op.Registry) *Desk {
	op.Enum[State](r, "open", "later", "timed", "done", "no", "gone", "failed")
	d := &Desk{r: r}
	r.Ask = func(ctx context.Context, o *op.Op, in json.RawMessage, title, ref, why string) (any, error) {
		by := who.From(ctx) // who asked for it decides; what the agent came up with by itself is everyone's
		p, err := d.Propose(ctx, Proposal{Op: o.Name, Input: in, Kind: o.Name, Title: title, Ref: ref, Why: why, For: by.Sub})
		if err != nil {
			return nil, err
		}
		return Waiting{Waits: true, Proposal: p.ID, Title: p.Title, Says: "Nothing has happened yet. The person sees this as a card and decides there. If they say yes to exactly this in words, call acceptProposal with this number. Never say it is done."}, nil
	}
	type list struct {
		Proposals []Proposal `json:"proposals"`
	}
	type listIn struct {
		Ref   string `json:"ref,omitempty" jsonschema:"only those about this thing, such as company/12"`
		State string `json:"state,omitempty" jsonschema:"open (when left out), later, timed, done, no, gone, failed or all"`
		Team  bool   `json:"team,omitempty" jsonschema:"also those that wait for a colleague (for says whom), where the app lets the person see them"`
	}
	op.Add(r, op.Op{Name: "listProposals", Kind: op.Read, Title: words.T{De: "Vorbereitetes ansehen", En: "See prepared work"},
		About: "Lists the prepared steps that wait for a decision, most important first: each with what it would do, why, and what happens without it."},
		func(ctx context.Context, in listIn) (list, error) {
			if in.State == "" {
				in.State = "open"
			}
			me := who.From(ctx)
			all := me.Sub == "" || in.Team && d.Shared(ctx)
			l, err := store.All[Proposal](ctx, r.DB, cols+`WHERE (?='all' OR state=?) AND (?='' OR ref=?) AND (for_sub='' OR for_sub=? OR ?) ORDER BY CASE state WHEN 'open' THEN 0 ELSE 1 END, rank DESC, id DESC LIMIT 200`,
				in.State, in.State, in.Ref, in.Ref, me.Sub, all)
			return list{l}, err
		})
	op.Add(r, op.Op{Name: "getProposal", Kind: op.Read, Title: words.T{De: "Vorschlag ansehen", En: "See a prepared step"},
		About: "One prepared step as it is: what it would do with which input, why, and whether it is decided. They look at proposal/12: read number 12 here."},
		func(ctx context.Context, in struct {
			ID int64 `json:"id" jsonschema:"the proposal's number"`
		}) (Proposal, error) {
			return d.Get(ctx, in.ID)
		})
	op.Add(r, op.Op{Name: "acceptProposal", Kind: op.Write, Title: words.T{De: "Ja gesagt", En: "Said yes"},
		About: "Says yes to a prepared step and carries it out. Only after the person themself said yes to exactly this step, having seen it."},
		d.accept)
	type decline struct {
		ID     int64  `json:"id" jsonschema:"the proposal's number"`
		Reason string `json:"reason,omitempty" jsonschema:"why not, in the person's words; the agent learns from it"`
	}
	op.Add(r, op.Op{Name: "declineProposal", Kind: op.Write, Title: words.T{De: "Abgelehnt", En: "Declined"},
		About: "Says no to a prepared step, with the reason if the person gave one."},
		func(ctx context.Context, in decline) (Proposal, error) {
			return d.settle(ctx, in.ID, store.Set{"state": "no", "answer": in.Reason})
		})
	type later struct {
		ID    int64  `json:"id" jsonschema:"the proposal's number"`
		Until string `json:"until" jsonschema:"when it comes back: a day (2026-01-31) or a time in UTC (RFC 3339)"`
	}
	op.Add(r, op.Op{Name: "postponeProposal", Kind: op.Write, Title: words.T{De: "Auf später gelegt", En: "Put off"},
		About: "Puts a prepared step off until a day or time; it comes back by itself. With a time that has passed it is back at once, also one agreed for later."},
		func(ctx context.Context, in later) (Proposal, error) {
			t := store.Parse(in.Until)
			if t.IsZero() {
				return Proposal{}, fault.Bad("Wann soll das wiederkommen? | Ich habe keinen Tag verstanden. | Nenn einen Tag, zum Beispiel nächsten Montag.", "When should this come back? | I did not understand a day. | Name a day, such as next Monday.")
			}
			if !t.After(time.Now()) { // back at once, also what was agreed for later
				return d.settle(ctx, in.ID, store.Set{"state": "open", "until": ""})
			}
			return d.settle(ctx, in.ID, store.Set{"state": "later", "until": store.Time(t)})
		})
	return d
}

// Share lets people see what waits for a colleague, and hand cards on. may
// says who; nil: whoever may open the app. Without it a card for someone is
// theirs alone.
func (d *Desk) Share(may func(ctx context.Context) bool) {
	d.shared = func(ctx context.Context) bool { return may == nil || may(ctx) }
	type hand struct {
		ID int64  `json:"id" jsonschema:"the proposal's number"`
		To string `json:"to,omitempty" jsonschema:"the colleague's sub from listPeople, or me; left out: whoever comes first"`
	}
	op.Add(d.r, op.Op{Name: "handProposal", Kind: op.Write, Title: words.T{De: "Weitergegeben", En: "Handed on"},
		About: "Hands a prepared step to a colleague, takes one over (to: me), or leaves it to whoever comes first."},
		func(ctx context.Context, in hand) (Proposal, error) {
			p, err := d.Get(ctx, in.ID)
			if err != nil {
				return p, err
			}
			if in.To == "me" {
				in.To = who.From(ctx).Sub
			}
			if in.To != "" {
				if _, err := d.person(ctx, in.To); err != nil {
					return p, err
				}
			}
			store.Note(ctx, p.Ref, p.Title)
			p.For = in.To
			return p, d.r.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				if err := d.r.DB.Update(ctx, "proposal", p.ID, store.Set{"for_sub": in.To}); err != nil || d.Handed == nil {
					return err
				}
				return d.Handed(ctx, p)
			})
		})
}

// Shared says whether this person sees the cards of colleagues.
func (d *Desk) Shared(ctx context.Context) bool { return d.shared != nil && d.shared(ctx) }

func (d *Desk) person(ctx context.Context, sub string) (who.Person, error) {
	if d.Person == nil {
		return who.Person{}, fault.Missing("Diesen Menschen", "This person")
	}
	return d.Person(ctx, sub)
}

type acceptIn struct {
	ID      int64          `json:"id" jsonschema:"the proposal's number"`
	At      string         `json:"at,omitempty" jsonschema:"when to do it, if not now: a time in UTC (RFC 3339)"`
	Changes map[string]any `json:"changes,omitempty" jsonschema:"fields of its input the person changed on the page, by name"`
}

// Accepted is a step carried out.
type Accepted struct {
	Proposal Proposal        `json:"proposal"`
	Result   json.RawMessage `json:"result,omitempty" jsonschema:"what the operation answered"`
}

func (d *Desk) Get(ctx context.Context, id int64) (Proposal, error) {
	p, err := store.One[Proposal](ctx, d.r.DB, cols+`WHERE id=?`, id)
	if me := who.From(ctx).Sub; err == nil && p.For != "" && me != "" && p.For != me && !d.Shared(ctx) {
		err = store.ErrNone // someone else's
	}
	if err != nil {
		return p, fault.Missing("Dieser Vorschlag", "This suggestion").With(err)
	}
	return p, nil
}

// Open lists what waits for this person's decision, most important first.
func (d *Desk) Open(ctx context.Context, sub string) ([]Proposal, error) {
	return store.All[Proposal](ctx, d.r.DB, cols+`WHERE state IN ('open','failed') AND (for_sub='' OR for_sub=?) ORDER BY rank DESC, id LIMIT 100`, sub)
}

func (d *Desk) accept(ctx context.Context, in acceptIn) (Accepted, error) {
	p, err := d.Get(ctx, in.ID)
	if err != nil {
		return Accepted{}, err
	}
	if p.State != "open" && p.State != "later" && p.State != "timed" && p.State != "failed" {
		return Accepted{}, fault.New(409, "decided",
			"Das ist schon entschieden. | Jemand war schneller, oder es wird nicht mehr gebraucht. | Lade die Seite neu.",
			"This is already decided. | Someone was faster, or it is no longer needed. | Reload the page.")
	}
	me := who.From(ctx)
	run := op.Granted(who.As(ctx, who.Page)) // as if they had pressed the button themself
	switch me.Via {
	case who.Auto:
		return Accepted{}, fault.New(403, "person-only", "Das entscheidet ein Mensch. | | ", "A person decides this. | | ")
	case who.Chat, who.Assistant:
		// The model says the person agreed. In a talk of ours that can be checked: they wrote after the card was there.
		if talk, _ := ctx.Value(talkKey{}).(int64); me.Via == who.Chat && (d.Spoke == nil || !d.Spoke(ctx, talk).After(store.Parse(p.At))) {
			return Accepted{}, fault.New(403, "not-seen-yet",
				"Das muss der Mensch erst sehen. | Seit die Karte da ist, hat niemand etwas dazu gesagt. | Zeig sie und warte auf die Antwort.",
				"The person has to see this first. | Nobody has said anything since the card appeared. | Show it and wait for the answer.")
		}
	}
	if o := d.r.Get(p.Op); len(in.Changes) > 0 && o != nil && o.Waits(ctx, changed(p.Input, in.Changes)) {
		// Their yes was to what the card showed. What an AI changed since, nobody has seen.
		return Accepted{}, fault.New(403, "not-seen-yet",
			"So hat es der Mensch noch nicht gesehen. | Sein Ja galt dem, was auf der Karte steht. | Leg es geändert neu hin und warte auf die Antwort.",
			"The person has not seen it like this yet. | Their yes was to what the card says. | Call "+p.Op+" with its whole input as it should be, about the same thing: the new card takes this one's place. Then wait for their answer.")
	}
	if len(in.Changes) > 0 {
		if me.Via != who.Page {
			run = ctx // an AI's change is its own call, with what it may do by itself
		}
		p.Input = changed(p.Input, in.Changes)
	}
	if at := store.Parse(in.At); in.At != "" {
		if d.r.Get(p.Op) == nil || at.Before(time.Now().Add(-time.Minute)) || at.After(time.Now().AddDate(1, 0, 0)) {
			return Accepted{}, fault.Bad("Wann soll das passieren? | Diese Zeit geht nicht. | Nenn eine, die noch kommt, zum Beispiel morgen um 8.", "When should this happen? | That time does not work. | Name one that is still to come, such as tomorrow at 8.")
		}
		// What an AI may not do by itself it may not do later either: that was looked at above.
		if a := store.Current(ctx); a != nil && a.ID() == 0 {
			a.Title = words.T{De: "Für später zugesagt", En: "Agreed for later"}
		}
		p, err = d.settle(ctx, p.ID, store.Set{"state": "timed", "until": store.Time(at), "input": string(p.Input)})
		return Accepted{Proposal: p}, err
	}
	var result json.RawMessage
	if o := d.r.Get(p.Op); o != nil {
		// The log names what was done, not that someone pressed yes; undone, the step waits again.
		if a := store.Current(ctx); a != nil && a.ID() == 0 {
			a.Op, a.Title, a.Lasting, a.Counter = o.Name, o.Title, o.Lasting, o.Counter
		}
		out, err := d.r.Run(run, p.Op, p.Input)
		if err != nil {
			return Accepted{}, err
		}
		result, _ = json.Marshal(out)
	}
	p, err = d.settle(ctx, p.ID, store.Set{"state": "done", "until": "", "input": string(p.Input), "result": string(result)})
	return Accepted{Proposal: p, Result: result}, err
}

// changed is a card's input with what somebody changed on it.
func changed(input json.RawMessage, by map[string]any) json.RawMessage {
	m := map[string]any{}
	_ = json.Unmarshal(input, &m)
	for k, v := range by {
		m[k] = v
	}
	out, _ := json.Marshal(m)
	return out
}

func (d *Desk) settle(ctx context.Context, id int64, s store.Set) (Proposal, error) {
	p, err := d.Get(ctx, id)
	if err != nil {
		return p, err
	}
	s["decided_by"], s["decided_at"] = who.From(ctx).Sub, store.Now()
	store.Note(ctx, p.Ref, p.Title)
	if err := d.r.DB.Update(ctx, "proposal", id, s); err != nil {
		return p, err
	}
	if p, err = d.Get(ctx, id); err == nil && d.Decided != nil && p.State != "timed" && p.State != "open" { // not decided yet, or heard when it is done
		err = d.Decided(ctx, p)
	}
	return p, err
}

// Propose lays a prepared step on the desk. An open one with the same
// operation about the same thing is replaced: there is one answer per question.
func (d *Desk) Propose(ctx context.Context, p Proposal) (Proposal, error) {
	if len(p.Input) == 0 {
		p.Input = json.RawMessage(`{}`)
	}
	if p.Op != "" && d.r.Get(p.Op) == nil {
		return p, fmt.Errorf("no operation %q", p.Op)
	}
	if t, ok := ctx.Value(talkKey{}).(int64); ok && p.Talk == 0 {
		p.Talk = t
	}
	if p.State == "" {
		p.State = "open"
	}
	p.By, p.At = who.From(ctx).Sub, store.Now()
	err := d.r.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
		var err error
		if p.Ref != "" {
			old, err := store.All[Proposal](ctx, d.r.DB, cols+`WHERE state IN ('open','timed','failed') AND ref=? AND op=? AND (op<>'' OR kind=?) ORDER BY id`, p.Ref, p.Op, p.Kind)
			if err != nil {
				return err
			}
			for _, o := range old {
				if _, err := tx.ExecContext(ctx, `UPDATE proposal SET state='gone', decided_at=? WHERE id=?`, p.At, o.ID); err != nil {
					return err
				}
				if p.First == 0 {
					p.First = cmp.Or(o.First, o.ID)
				}
				if o.State == "timed" { // someone counts on it
					p.Why = strings.TrimSpace(p.Why + " " + instead)
				}
			}
		}
		p.ID, err = d.r.DB.Insert(ctx, "proposal", store.Set{"op": p.Op, "input": string(p.Input), "kind": p.Kind, "title": p.Title, "why": p.Why, "without": p.Without,
			"ref": p.Ref, "for_sub": p.For, "talk": p.Talk, "rank": p.Rank, "state": p.State, "until": p.Until, "by_sub": p.By, "at": p.At, "first": p.First})
		return err
	})
	return p, err
}

// Drop takes open steps about a thing off the desk, because they are no longer needed. kind "" means all.
func (d *Desk) Drop(ctx context.Context, ref, kind string) error {
	_, _, err := d.r.DB.Exec(ctx, `UPDATE proposal SET state='gone', decided_at=? WHERE state IN ('open','later','timed','failed') AND ref=? AND (?='' OR kind=?)`, store.Now(), ref, kind, kind)
	return err
}

var instead = words.T{De: "Euer Ja für später galt der Fassung davor. Die ist nicht mehr unterwegs.", En: "Your yes for later was to the version before. That one is no longer on its way."}.Both()

// Wake brings back what was put off and is due, and does what was agreed for
// now. The app's clock calls it.
func (d *Desk) Wake(ctx context.Context) error {
	due, err := store.All[Proposal](ctx, d.r.DB, cols+`WHERE state='timed' AND until<=? ORDER BY until`, store.Now())
	if err != nil {
		return err
	}
	for _, p := range due {
		if err := d.late(ctx, p); err != nil {
			return err
		}
	}
	n, err := store.One[int](ctx, d.r.DB, `SELECT count(*) FROM proposal WHERE state='later' AND until<=?`, store.Now())
	if err != nil || n == 0 {
		return err
	}
	_, _, err = d.r.DB.Exec(ctx, `UPDATE proposal SET state='open', until='' WHERE state='later' AND until<=?`, store.Now())
	return err
}

// late does what a person agreed to for this time, as them. If it does not work, the card is back and says why.
func (d *Desk) late(ctx context.Context, p Proposal) error {
	me, err := d.person(ctx, p.DecidedBy)
	if err == nil {
		me.Via = who.Page
		if me.Lang == "" {
			me.Lang = who.From(ctx).Lang
		}
		if _, err = d.r.Run(who.With(ctx, me), "acceptProposal", json.RawMessage(fmt.Sprintf(`{"id":%d}`, p.ID))); err == nil {
			return nil
		}
	}
	slog.Warn("agreed for later", "proposal", p.ID, "error", err)
	said, _ := json.Marshal(fault.Of(err).Both())
	return d.r.DB.Update(ctx, "proposal", p.ID, store.Set{"state": "failed", "until": "", "result": string(said)})
}
