package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/agent"
	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/jobs"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// What a person does without a network waits on their device and comes later (op.Later): exactly
// once, as that person, and with the moment they pressed.

// latest is how long an input may be under way.
const latest = 14 * 24 * time.Hour

// later takes calls that carry a key, and leaves all others to next. The key is kept in the same
// transaction as what the call changes, so neither is ever there without the other.
func (k *Kit) later(next func(http.ResponseWriter, *http.Request) error) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		key, pressed, o := r.Header.Get("Idempotency-Key"), r.Header.Get("X-At"), k.R.Get(r.PathValue("op"))
		if o == nil || key == "" && pressed == "" {
			return next(w, r)
		}
		me := who.From(r.Context())
		if !o.Later {
			return fault.New(400, "not-later",
				"Das geht nur, solange du Netz hast. | Es zählt erst, wenn es hier ankommt. | Mach es jetzt noch einmal.",
				"This only works while you have a connection. | It counts once it arrives here. | Do it again now.")
		}
		if sub := r.Header.Get("X-For"); sub != "" && sub != me.Sub {
			return fault.New(409, "someone-else",
				"Das hat jemand anderes eingegeben. | Auf diesem Gerät war vorher ein anderes Konto angemeldet. | Es geht raus, sobald das Konto wieder angemeldet ist.",
				"Someone else entered this. | Another account was signed in on this device before. | It goes out once that account is signed in again.")
		}
		t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if t != "application/json" || len(key) < 16 || len(key) > 64 {
			return fault.Bad("Das ist keine Anfrage an diese App. | | ", "This is no request to this app. | | ").With(errors.New("JSON, and an Idempotency-Key of 16 to 64 characters"))
		}
		at, err := moment(pressed, r.Header.Get("X-Now"), time.Now())
		if err != nil {
			return err
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
		if err != nil {
			return fault.Bad("Das ist zu viel auf einmal. | | Schick es in kleineren Teilen.", "This is too much at once. | | Send it in smaller parts.").With(err)
		}
		act := &store.Act{Op: o.Name, Title: o.Title, Lasting: o.Lasting, Counter: o.Counter}
		var out any
		var before bool
		err = k.DB.Do(store.Begin(op.Pressed(r.Context(), at), act), func(ctx context.Context, tx *store.Tx) error {
			if _, err := tx.ExecContext(ctx, `DELETE FROM x_later WHERE at<?`, store.Time(time.Now().Add(-latest))); err != nil {
				return err
			}
			res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO x_later (sub, key, at) VALUES (?,?,?)`, me.Sub, key, store.Now())
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				before = true
				return nil
			}
			out, err = k.R.Run(ctx, o.Name, raw)
			return err
		})
		if err != nil {
			return err
		}
		if before {
			w.WriteHeader(http.StatusNoContent)
			return nil
		}
		undoable(w, act)
		return answer(w, r, out)
	}
}

// moment is when someone pressed, by our clock. device is what their clock says now: one that is
// wrong was as wrong then.
func moment(pressed, device string, now time.Time) (time.Time, error) {
	if pressed == "" {
		return now, nil
	}
	at, err := time.Parse(time.RFC3339, pressed)
	if err != nil {
		return at, fault.Bad("Wann war das? | Der Zeitpunkt lässt sich nicht lesen. | Gib es noch einmal ein.", "When was that? | The time cannot be read. | Enter it once more.").With(err)
	}
	if d, err := time.Parse(time.RFC3339, device); err == nil {
		if off := now.Sub(d); off.Abs() > time.Minute {
			at = at.Add(off)
		}
	}
	switch {
	case at.After(now.Add(time.Minute)):
		return at, fault.New(400, "not-yet",
			"Das liegt in der Zukunft. | Die Uhr deines Geräts geht vor. | Stell sie richtig und gib es noch einmal ein.",
			"This is in the future. | The clock of your device is ahead. | Set it right and enter it once more.")
	case at.After(now):
		return now, nil
	case now.Sub(at) > latest:
		return at, fault.New(400, "too-old",
			"Das liegt zu lange zurück. | Was du ohne Netz eingibst, nehme ich zwei Wochen lang an. | Trag es mit dem richtigen Tag neu ein.",
			"This was too long ago. | I take what you enter without a connection for two weeks. | Enter it anew with the right day.")
	}
	return at.UTC(), nil
}

// tellLater adds to getMe which operations may wait, and what people call them: their title, unless
// the app's Features name them under "later" ("Calls" reads better there than "Noted a call").
func (k *Kit) tellLater() {
	more := k.App.Features
	k.App.Features = func(ctx context.Context, k *Kit) map[string]any {
		out, names := map[string]any{}, map[string]string{}
		if more != nil {
			maps.Copy(out, more(ctx, k))
		}
		own, _ := out["later"].(map[string]string)
		for _, o := range k.R.All() {
			if o.Later && (o.Name != sayLater || k.AI.Ready()) {
				names[o.Name] = cmp.Or(own[o.Name], o.Title.In(who.From(ctx).Lang))
			}
		}
		out["later"] = names
		return out
	}
}

const sayLater = agent.SayLater

type said struct {
	Talk  int64   `json:"talk,omitempty" jsonschema:"the conversation to go on with; left out, a new one starts"`
	Text  string  `json:"text"`
	Files []int64 `json:"files,omitempty" jsonschema:"files uploaded before, by number; a recording is written down first"`
	Ref   string  `json:"ref,omitempty" jsonschema:"what the person looked at, such as company/12"`
	// Changed goes along as it stood on the card.
	Changed map[string]any `json:"changed,omitempty" jsonschema:"when that is a card: the fields they had changed on it and not sent yet"`
	Tried   bool           `json:"tried,omitempty" jsonschema:"it was on its way through say when the network went, so it may have arrived"`
}

// sayingLater lets the one line work without a network: what someone said there reaches the agent
// when it arrives, and the agent learns when it was.
func (k *Kit) sayingLater() {
	type job struct {
		said
		Sub  string `json:"sub"`
		Lang string `json:"lang"`
		At   string `json:"at"`
	}
	op.Add(k.R, op.Op{Name: sayLater, Kind: op.Write, Later: true, Title: words.T{De: "Dem Agenten schreiben", En: "Write to the agent"}, Closed: "it is the conversation itself.",
		About: "Says something to the app's agent that waited on a device without a network. The answer is in the talk."},
		func(ctx context.Context, in said) (struct{}, error) {
			me := who.From(ctx)
			if strings.TrimSpace(in.Text) == "" && len(in.Files) == 0 {
				return struct{}{}, fault.Bad("Schreib mir kurz, worum es geht. | | ", "Tell me in a word what it is about. | | ")
			}
			for _, id := range in.Files {
				if _, err := k.File(ctx, id); err != nil {
					return struct{}{}, err
				}
			}
			return struct{}{}, k.Jobs.Add(ctx, sayLater, random(), job{in, me.Sub, me.Lang, store.Time(op.At(ctx))}, time.Time{})
		})
	jobs.Handle(k.Jobs, sayLater, 2, 5, func(ctx context.Context, in job) error {
		me, err := k.Auth.Active(ctx, in.Sub)
		if err != nil {
			return err
		}
		me.Via, me.Lang = who.Page, in.Lang
		ctx = who.With(ctx, me)
		at := store.Parse(in.At)
		if in.Tried {
			n, err := store.One[int](ctx, k.DB, `SELECT count(*) FROM kit_turn u JOIN kit_talk t ON t.id=u.talk WHERE t.sub=? AND u.role='user' AND u.at BETWEEN ? AND ? AND u.body->>'$.text'=?`,
				me.Sub, store.Time(at.Add(-time.Minute)), store.Time(at.Add(time.Minute)), strings.TrimSpace(in.Text))
			if err != nil || n > 0 {
				return err
			}
		}
		if in.said, err = k.writeDown(ctx, in.said); err != nil {
			return err
		}
		if time.Since(at) > 5*time.Minute {
			in.Text += words.T{De: "\n\n(Gesagt am " + at.In(k.Config.Zone).Format("2.1. um 15:04") + ", ohne Netz.)", En: "\n\n(Said on " + at.In(k.Config.Zone).Format("2 January at 15:04") + ", without a connection.)"}.In(me.Lang)
		}
		raw, err := json.Marshal(map[string]any{"talk": in.Talk, "text": in.Text, "files": in.Files, "ref": in.Ref, "changed": in.Changed})
		if err != nil {
			return err
		}
		_, err = k.R.Run(ctx, "say", raw)
		return err
	})
}

// recording says whether a file is something spoken: ours, as voice.ts names them, or one a phone or a messenger
// made. The page knows them the same way (spoken in voice.ts).
var recording = regexp.MustCompile(`(?i)^(Aufnahme|Recording)\.\w+$|\.(m4a|mp3|wav|ogg|oga|opus|aac|flac|amr)$`)

// writeDown turns recordings among the files into words. One nobody can write down stays a file, and the
// agent says so.
func (k *Kit) writeDown(ctx context.Context, in said) (said, error) {
	var files []int64
	for _, id := range in.Files {
		f, err := k.File(ctx, id)
		if err != nil {
			return in, err
		}
		if !recording.MatchString(f.Name) || k.AI.Speech == "" {
			files = append(files, id)
			continue
		}
		text, err := k.Hear(ctx, id)
		var no *fault.Fault
		if errors.As(err, &no) && no.Code == ai.Unheard {
			files = append(files, id)
			why := no.Say(who.From(ctx).Lang)
			in.Text = strings.TrimSpace(in.Text + "\n(" + f.Name + ": " + why.Error + " " + why.Detail + ")")
			continue
		}
		if err != nil {
			return in, err
		}
		if name, _, _ := strings.Cut(f.Name, "."); name != "Aufnahme" && name != "Recording" { // others may speak in it too
			text = words.T{De: "Aufnahme „" + f.Name + "“, aufgeschrieben: ", En: "Recording “" + f.Name + "”, written down: "}.In(who.From(ctx).Lang) + text
		}
		in.Text = strings.TrimSpace(in.Text + "\n" + text)
	}
	in.Files = files
	return in, nil
}

// Hear writes down what was spoken into a file, for an app that takes a recording with something else
// that came later (Tape in voice.ts).
func (k *Kit) Hear(ctx context.Context, file int64) (string, error) {
	f, data, err := k.Files.Read(ctx, file)
	if err != nil {
		return "", err
	}
	return k.AI.Hear(ctx, f.Name, bytes.NewReader(data))
}
