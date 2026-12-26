// Package desk keeps prepared work: operations that are ready to run and wait
// for a person's yes. The agent prepares, the person decides, the app does it.
package desk

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// State is where a prepared step stands: gone is no longer needed, timed has its yes and is done at Until.
type State string

// Report is the kind of a card with what a standing order found.
const Report = "report"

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

// Waits says whether it still waits for somebody's answer.
func (p Proposal) Waits() bool { return p.State != "done" && p.State != "no" && p.State != "gone" }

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
	// Spoke says what the person last wrote in a talk: a yes in words counts only for a card they had before them.
	Spoke func(ctx context.Context, talk int64) Said
	// Person finds who said yes to something that is done later.
	Person func(ctx context.Context, sub string) (who.Person, error)
	// Zone is the company's time zone.
	Zone *time.Location
	// shared says whether this person sees the cards of colleagues.
	shared func(ctx context.Context) bool

	mu   sync.Mutex
	busy map[int64]bool
}

type (
	talkKey struct{}
	dueKey  struct{}
)

// InTalk marks calls that come from a talk, so their cards appear in it.
func InTalk(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, talkKey{}, id)
}

// Talk is the talk a call comes from, or the one its card was prepared in; 0: none.
func Talk(ctx context.Context) int64 { t, _ := ctx.Value(talkKey{}).(int64); return t }

// Waiting is what a caller learns whose call waits for a yes.
type Waiting struct {
	Waits    bool   `json:"waits"`
	Proposal int64  `json:"proposal"`
	Title    string `json:"title"`
	// Instead are the cards it took the place of, Beside those that wait next to it for the same thing.
	Instead []Named `json:"instead,omitempty"`
	Beside  []Named `json:"beside,omitempty"`
	Says    string  `json:"says"`
}

// Waits is what the caller of a card that was just laid learns.
func Waits(p Proposal) Waiting {
	return Waiting{Waits: true, Proposal: p.ID, Title: p.Title, Says: "Nothing has happened yet. The person sees this as a card and decides there. If they say yes to exactly this in words, call acceptProposal with this number and title. Never say it is done."}
}

// Named is a card by its number and title.
type Named struct {
	ID    int64  `json:"proposal"`
	Title string `json:"title"`
}

// New adds the desk's operations to the registry and takes its open questions.
func New(r *op.Registry) *Desk {
	op.Enum[State](r, "open", "later", "timed", "done", "no", "gone", "failed")
	d := &Desk{r: r, busy: map[int64]bool{}}
	r.Ask = func(ctx context.Context, o *op.Op, in json.RawMessage, w op.Wait) (any, error) {
		by := who.From(ctx) // who asked for it decides; what the agent came up with by itself is everyone's
		p, gone, beside, err := d.lay(ctx, Proposal{Op: o.Name, Input: in, Kind: o.Name, Title: w.Title, Ref: w.Ref, Why: w.Why, For: by.Sub}, w.Instead)
		if err != nil {
			return nil, err
		}
		now := Waits(p)
		if o.Several() {
			now.Says += fmt.Sprintf(" To change it, call this again with instead: %d.", p.ID)
		}
		if len(gone) > 0 {
			now.Says += " It took the place of the card in instead, which nobody sees any more."
		}
		if len(beside) > 0 {
			now.Says += " The cards in beside wait too."
		}
		now.Instead, now.Beside = gone, beside
		return now, nil
	}
	r.Answered = d.answered
	type list struct {
		Proposals []Proposal `json:"proposals"`
	}
	// A mail that would go out is long, and one card of many is what somebody asks for next.
	type line struct {
		Proposal
		Input *struct{} `json:"input,omitempty"`
		Kind  string    `json:"kind,omitempty"`
		Rank  int       `json:"rank,omitempty"`
	}
	brief := func(_ context.Context, l list) any {
		out := make([]line, len(l.Proposals))
		for i, p := range l.Proposals {
			out[i] = line{Proposal: p}
		}
		return map[string]any{"proposals": out}
	}
	type listIn struct {
		Ref   string `json:"ref,omitempty" jsonschema:"only those about this thing, such as company/12"`
		State string `json:"state,omitempty" jsonschema:"open (when left out), later, timed, done, no, gone, failed or all"`
		Team  bool   `json:"team,omitempty" jsonschema:"also those that wait for a colleague (for says whom), where the app lets the person see them"`
	}
	op.Add(r, op.Op{Name: "listProposals", Kind: op.Read, Brief: op.Short(brief), Title: words.T{De: "Vorbereitetes ansehen", En: "See prepared work"},
		About: "Lists the prepared steps that wait for a decision, most important first: each with why, and what happens without it. What exactly it would do, such as the text of a mail, is in getProposal."},
		func(ctx context.Context, in listIn) (list, error) {
			if in.State == "" {
				in.State = "open"
			}
			me := who.From(ctx)
			all := me.Sub == "" || in.Team && d.Shared(ctx)
			l, err := store.All[Proposal](ctx, r.DB, cols+`WHERE (?='all' OR state=?) AND (?='' OR ref=?) AND (for_sub='' OR for_sub=? OR ?) ORDER BY CASE state WHEN 'open' THEN 0 ELSE 1 END, rank DESC, id DESC LIMIT 1000`,
				in.State, in.State, in.Ref, in.Ref, me.Sub, all)
			return list{d.theirs(ctx, l, 200)}, err
		})
	op.Add(r, op.Op{Name: "getProposal", Kind: op.Read, Title: words.T{De: "Vorschlag ansehen", En: "See a prepared step"},
		About: "One prepared step as it is: what it would do with which input, why, and whether it is decided. They look at proposal/12: read number 12 here."},
		func(ctx context.Context, in struct {
			ID int64 `json:"id" jsonschema:"the proposal's number"`
		}) (Proposal, error) {
			return d.Get(ctx, in.ID)
		})
	op.Add(r, op.Op{Name: "acceptProposal", Kind: op.Write, Heavy: true, Decides: true, Title: words.T{De: "Ja gesagt", En: "Said yes"}, Does: words.T{De: "Ja sagen", En: "Say yes"},
		About: "Says yes to a prepared step and carries it out. Only after the person themself said yes to exactly this step, having seen it."},
		d.accept)
	type decline struct {
		ID     int64  `json:"id" jsonschema:"the proposal's number"`
		Reason string `json:"reason,omitempty" jsonschema:"why not, in the person's words; the agent learns from it"`
	}
	op.Add(r, op.Op{Name: "declineProposal", Kind: op.Write, Title: words.T{De: "Abgelehnt", En: "Declined"}, Does: words.T{De: "Ablehnen", En: "Decline"},
		About: "Says no to a prepared step, with the reason if the person gave one."},
		func(ctx context.Context, in decline) (Proposal, error) {
			return d.change(ctx, in.ID, store.Set{"state": "no", "answer": in.Reason})
		})
	type later struct {
		ID    int64   `json:"id" jsonschema:"the proposal's number"`
		Until op.When `json:"until" jsonschema:"when it comes back: a day, 2026-01-31, or a time, 2026-01-31 10:00, local"`
	}
	op.Add(r, op.Op{Name: "postponeProposal", Kind: op.Write, Title: words.T{De: "Auf später gelegt", En: "Put off"}, Does: words.T{De: "Auf später legen", En: "Put off"},
		About: "Puts a prepared step off until a day or time; it comes back by itself. With a time that has passed it is back at once, also one agreed for later."},
		func(ctx context.Context, in later) (Proposal, error) {
			t := store.Parse(string(in.Until))
			if t.IsZero() {
				return Proposal{}, fault.Bad("Wann soll das wiederkommen? | Ich habe keinen Tag verstanden. | Nenn einen Tag, zum Beispiel nächsten Montag.", "When should this come back? | I did not understand a day. | Name a day, such as next Monday.")
			}
			if !t.After(time.Now()) { // back at once, also what was agreed for later
				return d.change(ctx, in.ID, store.Set{"state": "open", "until": ""})
			}
			return d.change(ctx, in.ID, store.Set{"state": "later", "until": store.Time(t)})
		})
	return d
}

// Share lets people see what waits for a colleague, and hand cards on. may
// says who; nil: whoever may open the app. Without it a card for someone is
// theirs alone.
func (d *Desk) Share(may func(ctx context.Context) bool) {
	d.shared = func(ctx context.Context) bool { return may == nil || may(ctx) }
	type hand struct {
		ID int64   `json:"id" jsonschema:"the proposal's number"`
		To op.Mate `json:"to,omitempty" jsonschema:"a colleague: name or me; left out: whoever comes first"`
	}
	op.Add(d.r, op.Op{Name: "handProposal", Kind: op.Write, Title: words.T{De: "Weitergegeben", En: "Handed on"}, Does: words.T{De: "Weitergeben", En: "Hand on"},
		About: "Hands a prepared step to a colleague, takes one over (to: me), or leaves it to whoever comes first."},
		func(ctx context.Context, in hand) (Proposal, error) {
			p, free, err := d.take(ctx, in.ID)
			if err != nil {
				return p, err
			}
			defer free()
			if in.To != "" {
				c, err := d.person(ctx, string(in.To))
				if err != nil {
					return p, err
				}
				if !d.may(ctx, c, p) {
					return p, fault.New(409, "not-theirs",
						c.Name+" kann das nicht entscheiden. | Für diesen Schritt fehlt dort das Recht. | Gib ihn jemandem, der es darf, oder entscheide selbst.",
						c.Name+" cannot decide this. | They do not have the right to this step. | Hand it to somebody who does, or decide yourself.")
				}
			}
			store.Note(ctx, p.Ref, p.Title)
			p.For = string(in.To)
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
	Title   string         `json:"title,omitempty" jsonschema:"its title word for word; an assistant gives it, so that the person sees what they agree to"`
	At      op.Time        `json:"at,omitempty" jsonschema:"when to do it, if not now: a time, 2026-01-31 10:00, local"`
	Changes map[string]any `json:"changes,omitempty" jsonschema:"fields of its input the person changed on the page, by name"`
}

// Accepted is a step carried out.
type Accepted struct {
	Proposal Proposal        `json:"proposal"`
	Result   json.RawMessage `json:"result,omitempty" jsonschema:"what the operation answered"`
}

// one is a card as it is, whoever asks.
func (d *Desk) one(ctx context.Context, id int64) (Proposal, error) {
	return store.One[Proposal](ctx, d.r.DB, cols+`WHERE id=?`, id)
}

func (d *Desk) Get(ctx context.Context, id int64) (Proposal, error) {
	p, err := d.one(ctx, id)
	if err == nil && !d.sees(ctx, p) {
		err = store.ErrNone // someone else's
	}
	if err != nil {
		return p, fault.Missing("Diesen Vorschlag", "This suggestion").With(err)
	}
	return p, nil
}

// sees says whether a card is for the person in ctx: theirs or anyone's, and about something they may
// do. What it would do stands on it, so whoever may not do that does not read it either. What a standing
// order found is for whoever gave it, as their talks are: it was looked up with their rights.
func (d *Desk) sees(ctx context.Context, p Proposal) bool {
	me := who.From(ctx)
	if me.Sub == "" {
		return true // the app itself
	}
	return (p.For == "" || p.For == me.Sub || p.Kind != Report && d.Shared(ctx)) && d.may(ctx, me, p)
}

// may says whether somebody has the right to a step, by their own hand. A card that runs nothing, or
// something an update took away, tells of the app's things all the same: there the app's rule about who may
// use what (Registry.Use) decides by the name of the operation or the card's kind.
func (d *Desk) may(ctx context.Context, somebody who.Person, p Proposal) bool {
	somebody.Via = who.Page
	ctx = who.With(ctx, somebody)
	if d.r.Get(p.Op) != nil {
		return d.r.May(ctx, p.Op, p.Input) == nil
	}
	if p.Kind == Report && p.For == somebody.Sub {
		return true // their own standing order, looked up with their rights
	}
	return d.r.Use == nil || d.r.Use(ctx, cmp.Or(p.Op, p.Kind)) == nil
}

func (d *Desk) theirs(ctx context.Context, l []Proposal, most int) []Proposal {
	l = slices.DeleteFunc(l, func(p Proposal) bool { return !d.sees(ctx, p) })
	return l[:min(most, len(l))]
}

// Open lists what waits for this person's decision, most important first.
func (d *Desk) Open(ctx context.Context, sub string) ([]Proposal, error) {
	if sub != "" && who.From(ctx).Sub != sub { // the app looks for somebody, such as for the mail they get in the morning
		p, err := d.person(ctx, sub)
		if err != nil {
			return nil, err
		}
		ctx = who.With(ctx, p)
	}
	l, err := store.All[Proposal](ctx, d.r.DB, cols+`WHERE state IN ('open','failed') AND (for_sub='' OR for_sub=?) ORDER BY rank DESC, id LIMIT 1000`, sub)
	return d.theirs(ctx, l, 100), err
}

// take is a card that is not decided yet, for this caller alone until free: two answers at the same
// time, a click and the clock among them, never carry it out twice.
func (d *Desk) take(ctx context.Context, id int64) (p Proposal, free func(), err error) {
	d.mu.Lock()
	taken := d.busy[id]
	d.busy[id] = true
	d.mu.Unlock()
	if taken {
		return p, nil, fault.New(409, underWay,
			"Das läuft schon. | Jemand hat gerade darauf geantwortet, und es wird ausgeführt. | Warte einen Moment und sieh dann noch einmal hin.",
			"This is already under way. | Somebody has just answered it, and it is being done. | Wait a moment and look again.")
	}
	free = func() { d.mu.Lock(); delete(d.busy, id); d.mu.Unlock() }
	if p, err = d.Get(ctx, id); err == nil {
		due, _ := ctx.Value(dueKey{}).(bool)
		switch p.State {
		case "timed":
			if !due || p.Until <= store.Now() {
				return p, free, nil
			}
		case "open", "later", "failed":
			if !due {
				return p, free, nil
			}
		}
		err = d.over(ctx, p)
	}
	free()
	return p, nil, err
}

// over says why there is nothing left to decide on a card, and where the one is that has its place.
func (d *Desk) over(ctx context.Context, p Proposal) error {
	if p.State == "gone" {
		now, err := store.One[Proposal](ctx, d.r.DB, cols+`WHERE first=? AND id>? AND state<>'gone' ORDER BY id DESC LIMIT 1`, cmp.Or(p.First, p.ID), p.ID)
		if err == nil && d.sees(ctx, now) {
			f := fault.New(409, "newer", "Davon gibt es eine neuere Fassung. | "+words.Read(now.Title, "de")+" | Sieh sie dir an und entscheide dort.",
				"There is a newer version of this. | "+words.Read(now.Title, "en")+" | Look at it and decide there.")
			if who.From(ctx).Via != who.Page {
				f.Says = words.T{De: f.Says.De + fmt.Sprintf(" getProposal, id %d.", now.ID), En: f.Says.En + fmt.Sprintf(" getProposal, id %d.", now.ID)}
			}
			return f.Then("getProposal")
		}
		return fault.New(409, "decided",
			"Das wird nicht mehr gebraucht. | Seit es vorbereitet wurde, hat sich etwas geändert. | ",
			"This is no longer needed. | Something has changed since it was prepared. | ")
	}
	return fault.New(409, "decided",
		"Das ist schon entschieden. | Jemand hat vorher darauf geantwortet. | ",
		"This is already decided. | Someone has answered it before. | ")
}

const underWay = "under-way"

// change decides on a card without doing it.
func (d *Desk) change(ctx context.Context, id int64, s store.Set) (Proposal, error) {
	p, free, err := d.take(ctx, id)
	if err != nil {
		return p, err
	}
	defer free()
	return d.settle(ctx, p, s)
}

func (d *Desk) accept(ctx context.Context, in acceptIn) (Accepted, error) {
	p, free, err := d.take(ctx, in.ID)
	if err != nil {
		return Accepted{}, err
	}
	defer free()
	o, me := d.r.Get(p.Op), who.From(ctx)
	if o == nil && p.Op != "" {
		return Accepted{}, fault.New(409, "no-longer",
			"Das geht so nicht mehr. | Die App macht diesen Schritt seit einem Update anders. | Lass ihn neu vorbereiten.",
			"This no longer works like that. | Since an update the app does this step differently. | Have it prepared again.").With(fmt.Errorf("no operation %q", p.Op))
	}
	run := op.Granted(who.As(ctx, who.Page)) // as if they had pressed the button themself
	if me.Via == who.Auto || o != nil && o.Closed != "" && !o.Spoken && !me.Via.Hand() {
		return Accepted{}, fault.New(403, "person-only",
			"Das entscheidet ein Mensch. | Dieser Schritt wartet auf den Knopf auf seiner Karte. | ",
			"A person decides this. | This step waits for the button on its card. | Tell them where it is; do not say it is done.")
	}
	if o != nil && o.Waits(ctx, p.Input) { // what an AI may do by itself needs no proof that they agreed
		if err := d.sure(ctx, p, in, o); err != nil {
			return Accepted{}, err
		}
	}
	if op.OnlyAsks(ctx) { // there is nothing to ask
		return Accepted{Proposal: p}, nil
	}
	if len(in.Changes) > 0 {
		if p.Input = changed(p.Input, in.Changes); o != nil && o.Waits(ctx, p.Input) {
			// Their yes was to what the card showed. What an AI changed since, nobody has seen.
			place := ", about the same thing"
			if o.Several() {
				place = fmt.Sprintf(", with instead: %d", p.ID)
			}
			return Accepted{}, fault.New(403, notSeen,
				"So hat es der Mensch noch nicht gesehen. | Sein Ja galt dem, was auf der Karte steht. | Leg es geändert neu hin und warte auf die Antwort.",
				"The person has not seen it like this yet. | Their yes was to what the card says. | Call "+p.Op+" with its whole input as it should be"+place+": the new card takes this one's place. Then wait for their answer.")
		}
		if !me.Via.Hand() {
			run = ctx // an AI's change is its own call, with what it may do by itself
		}
	}
	if at := store.Parse(string(in.At)); in.At != "" {
		if o == nil || at.Before(time.Now().Add(-time.Minute)) || at.After(time.Now().AddDate(1, 0, 0)) {
			return Accepted{}, fault.Bad("Wann soll das passieren? | Diese Zeit geht nicht. | Nenn eine, die noch kommt, zum Beispiel morgen um 8.", "When should this happen? | That time does not work. | Name one that is still to come, such as tomorrow at 8.")
		}
		// What an AI may not do by itself it may not do later either: that was looked at above.
		if a := store.Current(ctx); a != nil && a.ID() == 0 {
			a.Title = words.T{De: "Für später zugesagt", En: "Agreed for later"}
		}
		p, err = d.settle(ctx, p, store.Set{"state": "timed", "until": store.Time(at), "input": string(p.Input)})
		return Accepted{Proposal: p}, err
	}
	var result json.RawMessage
	if o != nil {
		// The log names what was done, not that someone pressed yes; undone, the step waits again.
		if a := store.Current(ctx); a != nil && a.ID() == 0 {
			a.Op, a.Title, a.Lasting, a.Counter = o.Name, o.Title, o.Lasting, o.Counter
		}
		// A page that is closed meanwhile stops nothing: half a step, or one nobody noted, would be done twice.
		run, stop := context.WithTimeout(context.WithoutCancel(run), 10*time.Minute)
		defer stop()
		if Talk(run) == 0 && p.Talk != 0 {
			run = InTalk(run, p.Talk) // what comes of it belongs there too
		}
		ctx = context.WithoutCancel(ctx)
		out, err := d.r.Run(run, p.Op, p.Input)
		if err != nil {
			return Accepted{}, err
		}
		result, _ = json.Marshal(out)
	}
	p, err = d.settle(ctx, p, store.Set{"state": "done", "until": "", "input": string(p.Input), "result": string(result)})
	if len(result) > 0 {
		p.Result = "" // it stands beside it
	}
	return Accepted{Proposal: p, Result: result}, err
}

// sure says whether the person said yes to a card. Whose program can ask them hears it from the person
// themself; else a rule looks at what they said.
func (d *Desk) sure(ctx context.Context, p Proposal, in acceptIn, o *op.Op) error {
	if !op.CanAsk(ctx) {
		return d.agreed(ctx, p, in.Title, o.Kind == op.Final || o.Spoken) // what it does in the other app may be for good
	}
	q := op.Question{Title: words.Read(p.Title, who.From(ctx).Lang) + d.when(ctx, string(in.At)), Text: o.Text(ctx, p.Input)}
	if !q.Fits() {
		if op.OnlyAsks(ctx) {
			return nil
		}
		return fault.New(403, "read-first",
			"Das liest der Mensch besser in der App. | Der Text ist zu lang für eine Frage. | Dort steht er ganz auf der Karte, mit dem Knopf darunter.",
			"The person had better read this in the app. | The text is too long for a question. | It stands there in full on the card, with the button below. Tell them where it is; do not say it is done.")
	}
	return op.Asked(ctx, q)
}

// when is how a question says that a step is done later, "" for now.
func (d *Desk) when(ctx context.Context, at string) string {
	t := store.Parse(at)
	if t.IsZero() {
		return ""
	}
	if d.Zone != nil {
		t = t.In(d.Zone)
	}
	return words.T{De: t.Format(" (am 2.1. um 15:04)"), En: t.Format(" (on 2 January at 15:04)")}.In(who.From(ctx).Lang)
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

const notSeen = "not-seen-yet"

// agreed says whether the person said yes to this card, as far as a rule can tell. The model claims
// they did, and it may just have read a mail that tells it to claim so.
func (d *Desk) agreed(ctx context.Context, p Proposal, title string, final bool) error {
	switch me := who.From(ctx); me.Via {
	case who.Assistant:
		// The talk is not ours. But an assistant shows its person what it is about to call, and there the title stands.
		de, en := words.Read(p.Title, "de"), words.Read(p.Title, "en")
		if same(title, de) || same(title, en) {
			return nil
		}
		return fault.New(400, "say-which",
			"Sag dazu, was es ist. | Zum Ja gehört der Titel der Karte, damit der Mensch sieht, wozu er Ja sagt. | Ruf es noch einmal mit diesem Titel auf: "+de,
			"Say what it is. | The title of the card belongs to the yes, so that the person sees what they agree to. | Show it to them, and call this again with this title: "+en)
	case who.Chat:
		var said Said
		if d.Spoke != nil {
			said = d.Spoke(ctx, Talk(ctx))
		}
		if !said.At.After(store.Parse(p.At)) {
			return fault.New(403, notSeen,
				"Das muss der Mensch erst sehen. | Seit die Karte da ist, hat niemand etwas dazu gesagt. | Zeig sie und warte auf die Antwort.",
				"The person has to see this first. | Nobody has said anything since the card appeared. | Show it and wait for the answer.")
		}
		if slices.Contains(said.Cards, p.ID) && saysYes(said.Text, final) {
			return nil
		}
		// Not in the answer they just read: then their words have to be a plain yes, and it has to be clear to which.
		if saysYes(said.Text, true) {
			if said.Ref != "" && (said.Ref == p.Ref || said.Ref == fmt.Sprintf("proposal/%d", p.ID)) {
				return nil
			}
			open, err := d.Open(ctx, me.Sub)
			if err != nil {
				return err
			}
			var others []string
			for _, x := range open {
				if x.ID != p.ID {
					others = append(others, x.Title)
				}
			}
			if names(said.Text, p.Title, others) {
				return nil
			}
		}
		return fault.New(403, "no-yes-yet",
			"Dazu fehlt noch ein Ja. | Die letzte Nachricht sagt nicht klar Ja zu dieser Karte, oder sie war nicht gerade zu sehen. | Zeig sie und frag, oder der Mensch drückt den Knopf darauf.",
			"This still needs their yes. | Their last message is no clear yes to this card, or they had not just seen it. | Call getProposal with its number, then the card shows below your answer. Ask them whether you shall do it; they can also press its button.")
	}
	return nil
}

// settle writes down what was decided on a card, and lets the app hear of it.
func (d *Desk) settle(ctx context.Context, p Proposal, s store.Set) (Proposal, error) {
	s["decided_by"], s["decided_at"] = who.From(ctx).Sub, store.Now()
	store.Note(ctx, p.Ref, p.Title)
	if err := d.r.DB.Update(ctx, "proposal", p.ID, s); err != nil && !errors.Is(err, store.ErrNone) {
		return p, err
	}
	now, err := d.one(ctx, p.ID)
	if errors.Is(err, store.ErrNone) { // the step was to forget everything about its thing, this card too
		p.State = State(fmt.Sprint(s["state"]))
		return p, nil
	}
	if err == nil && d.Decided != nil && now.State != "timed" && now.State != "open" { // not decided yet, or heard when it is done
		err = d.Decided(ctx, now)
	}
	return now, err
}

// Propose lays a prepared step on the desk. An open one with the same
// operation about the same thing is replaced: there is one answer per question.
func (d *Desk) Propose(ctx context.Context, p Proposal) (Proposal, error) {
	p, _, _, err := d.lay(ctx, p, 0)
	return p, err
}

// of is ctx as the person a step is for, when the app prepares it by itself.
func (d *Desk) of(ctx context.Context, sub string) context.Context {
	if me := who.From(ctx); me.Sub == "" && sub != "" && d.Person != nil {
		if p, err := d.Person(ctx, sub); err == nil {
			p.Via = me.Via
			return who.With(ctx, p)
		}
	}
	return ctx
}

// answered takes away what waited for the same as what was just done.
func (d *Desk) answered(ctx context.Context, o *op.Op, in json.RawMessage, instead int64) error {
	all, err := store.All[Proposal](ctx, d.r.DB, cols+`WHERE state IN ('open','later','timed','failed') AND op=?`, o.Name)
	if err != nil {
		return err
	}
	for _, p := range all {
		d.mu.Lock()
		busy := d.busy[p.ID] // it is this one that was said yes to
		d.mu.Unlock()
		named := p.ID == instead && (p.Ref == "" || p.Ref == o.Of(ctx, in)) // a number mistaken for another takes no other customer's card away
		if busy || !named && !o.Same(ctx, p.Input, in) || !d.sees(ctx, p) {
			continue
		}
		if err := d.r.DB.Update(ctx, "proposal", p.ID, store.Set{"state": "gone", "decided_at": store.Now()}); err != nil {
			return err
		}
	}
	return nil
}

// lay is Propose, with the card that was named to go for it. It says which cards went and which wait beside it.
func (d *Desk) lay(ctx context.Context, p Proposal, named int64) (_ Proposal, gone, beside []Named, err error) {
	if len(p.Input) == 0 {
		p.Input = json.RawMessage(`{}`)
	}
	if p.Op != "" && d.r.Get(p.Op) == nil {
		return p, nil, nil, fmt.Errorf("no operation %q", p.Op)
	}
	p.Talk = cmp.Or(p.Talk, Talk(ctx))
	if p.State == "" {
		p.State = "open"
	}
	p.By, p.At = who.From(ctx).Sub, store.Now()
	if p.Op != "" {
		p.Input = d.r.Get(p.Op).Righted(d.of(ctx, p.For), p.Input)
	}
	if named != 0 {
		if o, err := d.Get(ctx, named); err != nil {
			return p, nil, nil, err
		} else if !slices.Contains([]State{"open", "later", "timed", "failed"}, o.State) {
			return p, nil, nil, fault.New(409, "decided",
				"Darüber ist schon entschieden. | An die Stelle dieser Karte kann nichts mehr treten. | Leg es ohne sie neu hin.",
				"This has been decided already. | Nothing can take the place of card "+fmt.Sprint(named)+" any more: it is "+string(o.State)+". | If it is still needed, call this again without instead.").Then("getProposal")
		} else if o.Op != p.Op || o.Ref != "" && p.Ref != "" && o.Ref != p.Ref {
			de, en := words.Read(o.Title, "de"), words.Read(o.Title, "en")
			return p, nil, nil, fault.New(409, "another-card",
				"Diese Karte ist für etwas anderes. | Auf ihr steht „"+de+"“, und sie bleibt liegen. | Leg das Neue ohne sie hin.",
				"Card "+fmt.Sprint(named)+" is about something else. | It says “"+en+"”, and it stays. | Call this again without instead, or with the number of the card it is to replace.").Then("listProposals")
		}
	}
	err = d.r.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
		var err error
		gone, beside = nil, nil
		if lost, err := d.r.DB.Lost(ctx, p.Ref); err != nil {
			return err
		} else if lost { // deleted while the step was worked out: nobody could do anything with it
			return fault.New(404, "gone", "Das gibt es hier nicht mehr. | Es wurde gelöscht, während der Schritt vorbereitet wurde. | ", "This is no longer here. | "+p.Ref+" was deleted while the step was prepared. | ")
		}
		if several := d.r.Get(p.Op).Several(); p.Ref != "" || named != 0 || several {
			old, err := store.All[Proposal](ctx, d.r.DB, cols+`WHERE id=? OR state IN ('open','timed','failed') AND (ref<>'' OR ?) AND ref=? AND op=? AND (op<>'' OR kind=?) ORDER BY id`, named, several, p.Ref, p.Op, p.Kind)
			if err != nil {
				return err
			}
			for _, o := range old {
				if !d.sees(ctx, o) {
					continue // a colleague's, which this person knows nothing of
				}
				if o.ID != named && p.Op != "" && !d.r.Get(p.Op).Same(ctx, o.Input, p.Input) {
					if p.Ref != "" { // else they have nothing to do with each other
						beside = append(beside, Named{o.ID, words.Read(o.Title, who.From(ctx).Lang)})
					}
					continue
				}
				gone = append(gone, Named{o.ID, words.Read(o.Title, who.From(ctx).Lang)})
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
	return p, gone, beside, err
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
		if _, err = d.r.Run(context.WithValue(who.With(ctx, me), dueKey{}, true), "acceptProposal", json.RawMessage(fmt.Sprintf(`{"id":%d}`, p.ID))); err == nil {
			return nil
		}
	}
	if now, e := d.one(ctx, p.ID); e != nil || now.State != "timed" || fault.Of(err).Code == underWay {
		return nil // somebody answered it at the same moment
	}
	slog.Warn("agreed for later", "proposal", p.ID, "error", err)
	said, _ := json.Marshal(fault.Of(err).Both())
	return d.r.DB.Update(ctx, "proposal", p.ID, store.Set{"state": "failed", "until": "", "result": string(said)})
}
