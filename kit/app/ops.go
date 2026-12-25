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

type logIn struct {
	Ref    string   `json:"ref,omitempty" jsonschema:"only what was about this thing, such as company/12"`
	By     op.Whose `json:"by,omitempty" jsonschema:"only what this colleague did: a name or me; nobody: what the app did by itself"`
	Since  op.When  `json:"since,omitempty" jsonschema:"only from this day or time on"`
	Until  op.When  `json:"until,omitempty" jsonschema:"only up to this day, the day included, or this time"`
	Via    string   `json:"via,omitempty" jsonschema:"only what came in this way: page, chat, assistant, auto or rule"`
	Before int64    `json:"before,omitempty" jsonschema:"only acts older than this one, to read on"`
	Limit  int      `json:"limit,omitempty" jsonschema:"how many, 50 when left out, at most 1000"`
}

type actIn struct {
	Act int64 `json:"act" jsonschema:"the number of the act: undo in the answer to it, or from listLog"`
}

// operations are what every app can do.
func (k *Kit) operations() {
	op.Add(k.R, op.Op{Name: "getMe", Kind: op.Read, Title: words.T{De: "Wer ich bin", En: "Who I am"},
		About: "Who is signed in, the company, and what works here (a model, speech, other apps)."},
		func(ctx context.Context, _ None) (Me, error) {
			m := Me{Person: who.From(ctx), App: k.App.Name, Title: k.App.Title, URL: k.Config.URL, Version: k.App.Version, Company: k.Company(ctx), Zone: k.Config.Zone.String(), Demo: k.Demo, Model: k.AI.Ready(), Speech: k.AI.Ready() && k.AI.Speech != "", Tools: k.Cell.Tools != "", Team: k.Desk.Shared(ctx)}
			if f := k.AI.Still(); f != nil {
				s := f.Tell(m.Person.Lang, m.Person.Admin)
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
		func(ctx context.Context, q logIn) (Acts, error) {
			in := store.LogQuery{Ref: q.Ref, By: string(q.By), Since: q.Since.Begins(k.Config.Zone), Until: q.Until.Ends(k.Config.Zone), Via: q.Via, Before: q.Before}
			most := min(cmp.Or(max(q.Limit, 0), 50), 1000)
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
					if e.Undone != 0 && e.UndoOf == 0 {
						if e.Left, err = k.DB.Left(ctx, e.ID); err != nil {
							return out, err
						}
					}
					if e.Lasting == "" && e.Counter == "" && (e.Undone == 0 || e.Left) { // the page offers no way back that leads nowhere
						root, err := k.root(ctx, e)
						if err == nil {
							err = k.mayUndo(ctx, e, root)
						}
						if err != nil {
							e.Lasting = fault.Of(err).Both().Error
						}
					}
					out.Acts = append(out.Acts, e)
				}
				if len(es) < in.Limit {
					return out, nil
				}
				in.Before = es[len(es)-1].ID
			}
		})
	op.Add(k.R, op.Op{Name: "getAct", Kind: op.Read, Rare: true, Title: words.T{De: "Änderung im Einzelnen ansehen", En: "See one change in detail"},
		About: "What one act changed, row by row, before and after."},
		func(ctx context.Context, in actIn) (Changes, error) {
			_, root, err := k.act(ctx, in.Act)
			if err != nil {
				return Changes{}, err
			}
			if o := k.R.Get(root.Op); o != nil && o.Admin && !who.From(ctx).Admin { // what only an admin sets, only an admin reads
				return Changes{}, o.For(who.From(ctx))
			}
			cs, err := k.DB.Changes(ctx, in.Act)
			return Changes{cs}, err
		})
	op.Add(k.R, op.Op{Name: "undo", Kind: op.Write, Title: words.T{De: "Rückgängig", En: "Undo"}, Does: words.T{De: "Rückgängig machen", En: "Undo"},
		About: "Takes back one act, by the number in undo of the answer to it, or from listLog: everything it changed is as before. What someone changed again since stays. An undo can be undone too."},
		func(ctx context.Context, in actIn) (store.Undone, error) { return k.DB.Undo(ctx, in.Act) },
		// Taking something back needs what doing it needs: the same rights, and the same yes.
		op.May(func(ctx context.Context, in actIn) error {
			e, root, err := k.act(ctx, in.Act)
			if err != nil {
				return err
			}
			return k.mayUndo(ctx, e, root)
		}),
		op.Asks("Taking back what a person decided", func(ctx context.Context, in actIn) bool {
			e, root, err := k.act(ctx, in.Act)
			o := k.R.Get(root.Op)
			return err == nil && o != nil && o.MayWait() && who.Via(e.Via).Hand()
		}),
		op.Card(func(ctx context.Context, in actIn) (string, string) {
			e, root, err := k.act(ctx, in.Act)
			if err != nil {
				return "", ""
			}
			t := words.T{De: "Zurücknehmen: " + root.TitleDe, En: "Take back: " + root.TitleEn}
			if e.UndoOf != 0 {
				t = words.T{De: "Doch wieder: " + root.TitleDe, En: "Bring back: " + root.TitleEn}
			}
			if e.Note != "" {
				t.De, t.En = t.De+", "+words.Read(e.Note, "de"), t.En+", "+words.Read(e.Note, "en")
			}
			return t.Both(), ""
		}))
}

// mayUndo says whether somebody who sees an act may take it back: nil, or why not. It takes what doing it took.
func (k *Kit) mayUndo(ctx context.Context, e, root store.Entry) error {
	if o := k.R.Get(root.Op); o != nil {
		if err := o.For(who.From(ctx)); err != nil {
			return err
		}
		if k.App.MayUse != nil {
			if err := k.App.MayUse(ctx, o.Name); err != nil {
				return err
			}
		}
	}
	if k.App.MayUndo != nil {
		return k.App.MayUndo(ctx, e)
	}
	return nil
}

// act is an entry of the log this person may see, and the one it all began with: for something that was
// taken back, or taken back again, what was done at first.
func (k *Kit) act(ctx context.Context, id int64) (e, root store.Entry, err error) {
	if e, err = k.entry(ctx, id); err != nil {
		return e, root, err
	}
	if k.App.MayAct != nil && !k.App.MayAct(ctx, e) {
		return store.Entry{}, root, fault.Missing("Diesen Eintrag", "This entry")
	}
	root, err = k.root(ctx, e)
	return e, root, err
}

func (k *Kit) root(ctx context.Context, e store.Entry) (_ store.Entry, err error) {
	for e.UndoOf != 0 && err == nil {
		e, err = k.entry(ctx, e.UndoOf)
	}
	return e, err
}

func (k *Kit) entry(ctx context.Context, id int64) (store.Entry, error) {
	es, err := k.DB.Log(ctx, store.LogQuery{Before: id + 1, Limit: 1}, who.From(ctx).Lang)
	if err == nil && (len(es) == 0 || es[0].ID != id) {
		err = fault.Missing("Diesen Eintrag", "This entry")
	}
	if err != nil {
		return store.Entry{}, err
	}
	return es[0], nil
}
