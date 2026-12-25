package app

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/base64"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

func random() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// None is the input of an operation that takes nothing.
type None struct{}

// Me is what the page has to know at its start.
type Me struct {
	Person  who.Person `json:"person"`
	App     string     `json:"app"`
	Title   string     `json:"title" jsonschema:"the app's name for people"`
	URL     string     `json:"url" jsonschema:"where the app is; <url>/to/company/12 opens the thing with this ref"`
	Version string     `json:"version"`
	Company string     `json:"company" jsonschema:"the company's name; empty: nobody said it yet"`
	Zone    string     `json:"zone"`
	Demo    bool       `json:"demo" jsonschema:"example data, no cell"`
	// What the cell gives the app here.
	Model bool `json:"model" jsonschema:"a model is connected, so the agent works"`
	// Still says why the agent does nothing at the moment.
	Still  *fault.Said `json:"still,omitempty" jsonschema:"why the agent does nothing right now; missing while it works"`
	Speech bool        `json:"speech" jsonschema:"spoken words can be written down"`
	Tools  bool        `json:"tools" jsonschema:"other apps of the cell can be used from here"`
	Team   bool        `json:"team" jsonschema:"people see each other's prepared steps here and can hand them on"`
	// More is what this app adds.
	More map[string]any `json:"more"`
}

// Colleague is someone who may open the app.
type Colleague struct {
	Sub   string `json:"sub"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Admin bool   `json:"admin"`
}

type Colleagues struct {
	People []Colleague `json:"people"`
}

// Acts is a stretch of the log.
type Acts struct {
	Acts []store.Entry `json:"acts"`
	More bool          `json:"more,omitempty" jsonschema:"there are older ones: ask again with before"`
}

// Changes is what one act did.
type Changes struct {
	Changes []store.Change `json:"changes"`
}

type actIn struct {
	Act int64 `json:"act" jsonschema:"the number of the act, from listLog"`
}

// operations are what every app can do.
func (k *Kit) operations() {
	op.Add(k.R, op.Op{Name: "getMe", Kind: op.Read, Title: words.T{De: "Wer ich bin", En: "Who I am"},
		About: "Who is signed in, the company, and what works here (a model, speech, other apps)."},
		func(ctx context.Context, _ None) (Me, error) {
			m := Me{Person: who.From(ctx), App: k.App.Name, Title: k.App.Title, URL: k.Config.URL, Version: k.App.Version, Company: k.Company(ctx), Zone: k.Config.Zone.String(), Demo: k.Demo, Model: k.AI.Ready(), Speech: k.AI.Ready() && k.AI.Speech != "", Tools: k.Cell.Tools != "", Team: k.Desk.Shared(ctx)}
			if f := k.AI.Still(); f != nil {
				s := f.Say(m.Person.Lang)
				m.Still = &s
			}
			if k.App.Features != nil {
				m.More = k.App.Features(ctx, k)
			}
			return m, nil
		})
	op.Add(k.R, op.Op{Name: "listPeople", Kind: op.Read, Title: words.T{De: "Kollegen ansehen", En: "See colleagues"},
		About: "The company's own people who may open this app, not its customers."},
		func(ctx context.Context, _ None) (Colleagues, error) {
			ps, err := k.Auth.People(ctx)
			var out Colleagues
			for _, p := range ps {
				out.People = append(out.People, Colleague{p.Sub, p.Name, p.Email, p.Admin})
			}
			return out, err
		})
	op.Add(k.R, op.Op{Name: "listLog", Kind: op.Read, Title: words.T{De: "Verlauf ansehen", En: "See what was done"},
		About: "What was done here, newest first: when, by whom, through what (page, chat, assistant, auto: the agent by itself, rule), and whether it was undone. Use it to answer what happened and to find the act to undo."},
		func(ctx context.Context, in store.LogQuery) (Acts, error) {
			most := min(cmp.Or(max(in.Limit, 0), 50), 1000)
			var out Acts
			// What this person may not see leaves no gap: it reads on until the page is full.
			for in.Limit = most + 1; ; {
				es, err := k.DB.Log(ctx, in, who.From(ctx).Lang)
				if err != nil {
					return out, err
				}
				for _, e := range es {
					if k.App.MayAct != nil && !k.App.MayAct(ctx, e) {
						continue
					}
					if len(out.Acts) == most {
						out.More = true
						return out, nil
					}
					out.Acts = append(out.Acts, e)
				}
				if len(es) < in.Limit {
					return out, nil
				}
				in.Before = es[len(es)-1].ID
			}
		})
	op.Add(k.R, op.Op{Name: "getAct", Kind: op.Read, Title: words.T{De: "Änderung im Einzelnen ansehen", En: "See one change in detail"},
		About: "What one act changed, row by row, before and after."},
		func(ctx context.Context, in actIn) (Changes, error) {
			if err := k.mayAct(ctx, in.Act); err != nil {
				return Changes{}, err
			}
			cs, err := k.DB.Changes(ctx, in.Act)
			return Changes{cs}, err
		})
	op.Add(k.R, op.Op{Name: "undo", Kind: op.Write, Title: words.T{De: "Rückgängig", En: "Undo"},
		About: "Takes back one act from listLog: everything it changed is as before. What someone changed again since stays. An undo can be undone too."},
		func(ctx context.Context, in actIn) (store.Undone, error) {
			if err := k.mayAct(ctx, in.Act); err != nil {
				return store.Undone{}, err
			}
			return k.DB.Undo(ctx, in.Act)
		})
}

// mayAct refuses an act this person has nothing to do with.
func (k *Kit) mayAct(ctx context.Context, id int64) error {
	if k.App.MayAct == nil {
		return nil
	}
	es, err := k.DB.Log(ctx, store.LogQuery{Before: id + 1, Limit: 1}, who.From(ctx).Lang)
	if err != nil {
		return err
	}
	if len(es) == 0 || es[0].ID != id || !k.App.MayAct(ctx, es[0]) {
		return fault.Missing("Diesen Eintrag", "This entry")
	}
	return nil
}
