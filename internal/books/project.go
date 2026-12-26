package books

import (
	"context"
	"errors"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// Project is work for a customer, or our own.
type Project struct {
	ID         int64        `json:"id"`
	Number     string       `json:"number"`
	Name       string       `json:"name"`
	Partner    int64        `json:"partner,omitempty" jsonschema:"the customer; none: our own work"`
	About      string       `json:"about,omitempty"`
	Billing    string       `json:"billing" jsonschema:"hours: by the hour; fixed: a fixed price; none: not billed"`
	Rate       amount.Cents `json:"rate,omitempty" jsonschema:"for an hour, without tax"`
	Price      amount.Cents `json:"price,omitempty" jsonschema:"the fixed price, without tax"`
	Minutes    int          `json:"minutes,omitempty" jsonschema:"the time planned"`
	Activities []string     `json:"activities" db:"activities,json" jsonschema:"what people do on it, to choose from when they book time"`
	Managers   []string     `json:"managers" db:"managers,json" jsonschema:"who leads it, by user name"`
	Due        string       `json:"due,omitempty"`
	State      string       `json:"state" jsonschema:"open or done"`
	Sheet      string       `json:"sheet,omitempty" jsonschema:"how it is billed: days sends a list of the hours along, names the same with who worked"`
	PassOn     *bool        `json:"passOn,omitempty" db:"pass_on" jsonschema:"and what is bought for it goes on its invoices too; left out: nobody said yet"`
	Markup     amount.Rate  `json:"markup,omitempty" jsonschema:"with so many per cent on top"`
	At         string       `json:"at"`
}

// ProjectInfo is what people say about one.
type ProjectInfo struct {
	Name       string       `json:"name"`
	Partner    int64        `json:"partner,omitempty" jsonschema:"the customer, by number"`
	Customer   sales.Party  `json:"customer,omitzero" jsonschema:"instead of partner: name and address"`
	About      string       `json:"about,omitempty"`
	Billing    string       `json:"billing,omitempty" jsonschema:"hours: by the hour; fixed: a fixed price; none: not billed; left out: hours for a customer, none for our own"`
	Rate       amount.Cents `json:"rate,omitempty" jsonschema:"for an hour, without tax; left out: as agreed with the customer"`
	Price      amount.Cents `json:"price,omitempty" jsonschema:"the fixed price, without tax"`
	Minutes    int          `json:"minutes,omitempty" jsonschema:"the time planned: 40 hours are 2400"`
	Activities []string     `json:"activities,omitempty"`
	Managers   []string     `json:"managers,omitempty" jsonschema:"who leads it, by user name"`
	Due        sales.Day    `json:"due,omitzero" jsonschema:"when it should be done"`
	State      string       `json:"state,omitempty" jsonschema:"open or done"`
	Sheet      string       `json:"sheet,omitempty" jsonschema:"for work by the hour: what goes along with its invoices: days sends a list of the hours, names the same with who worked, empty text none"`
	PassOn     *bool        `json:"passOn,omitempty" jsonschema:"for work by the hour: what is bought for it goes on its invoices too"`
	Markup     amount.Rate  `json:"markup,omitempty" jsonschema:"with so many per cent on top"`
}

const projectCols = `SELECT id, number, name, partner, about, billing, rate, price, minutes, activities, managers, due, state, sheet, pass_on, markup, at FROM project `

// ProjectLine is one of a list, with how full it is.
type ProjectLine struct {
	ID      int64        `json:"id"`
	Number  string       `json:"number"`
	Name    string       `json:"name"`
	Partner int64        `json:"partner,omitempty"`
	Who     string       `json:"who,omitempty" jsonschema:"the customer's name"`
	Billing string       `json:"billing"`
	Rate    amount.Cents `json:"rate,omitempty"`
	Price   amount.Cents `json:"price,omitempty"`
	Minutes int          `json:"minutes,omitempty" jsonschema:"the time planned"`
	Worked  int          `json:"worked" jsonschema:"minutes booked"`
	Open    int          `json:"open" jsonschema:"minutes that could be billed and are not yet"`
	OpenSum amount.Cents `json:"openSum" db:"-" jsonschema:"what those come to, or what is left of the fixed price"`
	Billed  amount.Cents `json:"billed" jsonschema:"on issued invoices, without tax"`
	Spent   amount.Cents `json:"spent" jsonschema:"what was bought for it, without tax"`
	Costs   amount.Cents `json:"costs,omitempty" jsonschema:"of that, what is not billed on to the customer"`
	PassOn  *bool        `json:"passOn,omitempty" db:"pass_on" jsonschema:"it is billed on with the hours; left out: nobody said yet"`
	Markup  amount.Rate  `json:"markup,omitempty"`
	Last    string       `json:"last,omitempty" jsonschema:"the last day someone worked on it"`
	Due     string       `json:"due,omitempty"`
	State   string       `json:"state"`
	Manager string       `json:"manager,omitempty"`
}

func (b *Books) projects(ctx context.Context, where string, args ...any) ([]ProjectLine, error) {
	c, err := b.company(ctx)
	if err != nil {
		return nil, err
	}
	cost := `s.value->>'$.net'`
	if c.Tax.Small { // no tax comes back, so it is part of what things cost
		cost = `s.value->>'$.net'+s.value->>'$.vat'`
	}
	l, err := store.All[ProjectLine](ctx, b.DB, `SELECT p.id, p.number, p.name, p.partner, coalesce(c.name,'') AS who, p.billing, CASE WHEN p.rate<>0 THEN p.rate ELSE CAST(round(coalesce(c.terms->>'$.rate',0)*100) AS INTEGER) END AS rate, p.price, p.minutes, p.due, p.state,
		coalesce(p.managers->>'$[0]','') AS manager,
		coalesce((SELECT sum(minutes) FROM worked w WHERE w.project=p.id),0) AS worked,
		coalesce((SELECT sum(minutes) FROM worked w WHERE w.project=p.id AND billable AND approved AND document IS NULL),0) AS open,
		coalesce((SELECT max(day) FROM worked w WHERE w.project=p.id),'') AS last,
		coalesce((SELECT sum(net) FROM document d WHERE d.project=p.id AND d.kind<>'quote' AND d.issued_at<>''),0) AS billed,
		coalesce((SELECT sum(CAST(round(s.value->>'$.net'*100) AS INTEGER)) FROM expense e, json_each(e.doc,'$.splits') s WHERE e.project=p.id AND e.state='ok'),0) AS spent,
		coalesce((SELECT sum(CAST(round((`+cost+`)*100) AS INTEGER)) FROM expense e, json_each(e.doc,'$.splits') s WHERE e.project=p.id AND e.state='ok' AND e.gross>0 AND e.billed IS NULL),0) AS costs, p.pass_on, p.markup
		FROM project p LEFT JOIN partner c ON c.id=p.partner WHERE `+where+` ORDER BY p.state='open' DESC, last DESC, p.id DESC LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	for i := range l {
		p := &l[i]
		if p.Rate == 0 {
			p.Rate = c.Terms.Rate
		}
		switch p.Billing {
		case "hours":
			p.OpenSum = p.Rate.Times(hours(p.Open))
			if said(p.PassOn) && p.Costs > 0 {
				p.OpenSum += p.Costs + p.Costs.Percent(p.Markup)
			}
		case "fixed":
			p.OpenSum = max(0, p.Price-p.Billed)
		}
	}
	return l, err
}

func said(b *bool) bool { return b != nil && *b }

// hours is a time as a quantity.
func hours(minutes int) amount.Qty { return amount.Qty(amount.MulDiv(int64(minutes), 1000, 60)) }

// Worked is time someone worked on a project.
type Worked struct {
	ID       int64  `json:"id"`
	Project  int64  `json:"project"`
	Sub      string `json:"-" db:"sub"`
	Person   string `json:"person"`
	Day      string `json:"day"`
	Minutes  int    `json:"minutes"`
	Activity string `json:"activity,omitempty"`
	Note     string `json:"note,omitempty"`
	Billable bool   `json:"billable"`
	Document int64  `json:"document,omitempty" jsonschema:"the invoice it is on"`
	Source   string `json:"source,omitempty" jsonschema:"the app it was booked in; empty: here"`
	External string `json:"-" db:"external"`
	Approved bool   `json:"approved" jsonschema:"where time is approved, only approved time is billed"`
	At       string `json:"at"`
}

const workedCols = `SELECT id, project, sub, person, day, minutes, activity, note, billable, document, source, external, approved, at FROM worked `

// ProjectView is one with all that belongs to it.
type ProjectView struct {
	Project Project        `json:"project"`
	Sum     ProjectLine    `json:"sum"`
	Worked  []Worked       `json:"worked" jsonschema:"newest first"`
	Papers  []DocumentLine `json:"papers"`
	Bills   []ExpenseLine  `json:"bills" jsonschema:"what was bought for it"`
	Costs   []Cost         `json:"costs,omitempty" jsonschema:"for a customer's project by the hour: what of that is not billed on yet"`
	// Elsewhere names the app people book their time in; empty: here.
	Elsewhere string `json:"elsewhere,omitempty" jsonschema:"the app people book their time in; empty: here"`
}

func (b *Books) project(ctx context.Context, id int64) (Project, error) {
	p, err := store.One[Project](ctx, b.DB, projectCols+`WHERE id=?`, id)
	if err != nil {
		return p, fault.Missing("Dieses Projekt", "This project").With(err)
	}
	return p, nil
}

func (b *Books) projectView(ctx context.Context, id int64) (ProjectView, error) {
	p, err := b.project(ctx, id)
	if err != nil {
		return ProjectView{}, err
	}
	v := ProjectView{Project: p}
	l, err := b.projects(ctx, `p.id=?`, id)
	if err != nil {
		return v, err
	}
	v.Sum = l[0]
	if v.Worked, err = store.All[Worked](ctx, b.DB, workedCols+`WHERE project=? ORDER BY day DESC, id DESC LIMIT 1000`, id); err != nil {
		return v, err
	}
	for _, w := range v.Worked {
		if w.Source != "" {
			v.Elsewhere = w.Source
		}
	}
	if v.Elsewhere == "" {
		v.Elsewhere = b.hoursApp(ctx)
	}
	if v.Papers, err = b.documents(ctx, `d.project=?`, id); err != nil {
		return v, err
	}
	if v.Bills, err = b.expenses(ctx, `e.project=? AND e.state<>'gone'`, id); err != nil || p.Billing != "hours" || p.Partner == 0 {
		return v, err
	}
	c, err := b.company(ctx)
	if err != nil {
		return v, err
	}
	v.Costs, err = b.costsOf(ctx, id, sales.Day{}, c.Tax.Small)
	return v, err
}

type billIn struct {
	Project int64       `json:"project"`
	Until   sales.Day   `json:"until,omitzero" jsonschema:"time up to this day; left out: all of it"`
	By      string      `json:"by,omitempty" jsonschema:"how the lines are grouped: activity, person or day; activity when left out"`
	Share   amount.Rate `json:"share,omitempty" jsonschema:"of a fixed price: how many per cent to ask for now, before the work is done; left out: all that is left"`
	// Sum is for a project by the hour, or when a share is not what was agreed.
	Sum amount.Cents `json:"sum,omitempty" jsonschema:"instead of share, also for work billed by the hour: how much to ask for now, without tax"`
	// How it is billed is kept with the project and holds for the next time.
	Sheet  *string      `json:"sheet,omitempty" jsonschema:"for work by the hour: days sends a list of the hours along, names the same with who worked, empty text none; left out: as the last time"`
	Costs  *bool        `json:"costs,omitempty" jsonschema:"for work by the hour: also bill what was bought for the project and is not billed on yet; left out: as the last time"`
	Markup *amount.Rate `json:"markup,omitempty" jsonschema:"per cent on top of those costs; left out: as the last time"`
	Offer  bool         `json:"offer,omitempty" jsonschema:"also lay the draft among what waits for a yes, ready to go out"`
}

func sheetOf(s string) string {
	if s != sales.Days && s != sales.Names {
		return ""
	}
	return s
}

func markupOf(r amount.Rate) amount.Rate { return min(max(0, r), 100000) }

// how is what a project is billed like from now on, and what of it changed.
func (in billIn) how(p *Project) store.Set {
	was := *p
	if in.Sheet != nil {
		p.Sheet = sheetOf(*in.Sheet)
	}
	if in.Costs != nil {
		p.PassOn = in.Costs
	}
	if in.Markup != nil {
		p.Markup = markupOf(*in.Markup)
	}
	if was.Sheet == p.Sheet && was.PassOn == p.PassOn && was.Markup == p.Markup {
		return nil
	}
	s := store.Set{"sheet": p.Sheet, "markup": p.Markup}
	if p.PassOn != nil {
		s["pass_on"] = *p.PassOn
	}
	return s
}

func (b *Books) projectOps() {
	type list struct {
		Projects  []ProjectLine `json:"projects"`
		Elsewhere string        `json:"elsewhere,omitempty" jsonschema:"the app people book their time in; empty: here"`
	}
	op.Add(b.R, op.Op{Name: "listProjects", Kind: op.Read, Title: text("Projekte ansehen", "See projects"),
		About: "Projects, open ones first: for whom, how much time was planned and booked, what could be billed and is not yet, what was billed and spent."},
		func(ctx context.Context, in struct {
			State   string `json:"state,omitempty" jsonschema:"open, done, or unbilled: something could be billed"`
			Partner int64  `json:"partner,omitempty"`
			Text    string `json:"text,omitempty"`
		}) (list, error) {
			b.freshAll(ctx)
			state := in.State
			if state == "unbilled" {
				state = ""
			}
			l, err := b.projects(ctx, `(?1='' OR p.state=?1) AND (?2=0 OR p.partner=?2) AND (?3='' OR p.name LIKE '%'||?3||'%' OR p.number LIKE '%'||?3||'%' OR c.name LIKE '%'||?3||'%')`, state, in.Partner, in.Text)
			if in.State == "unbilled" {
				var some []ProjectLine
				for _, p := range l {
					if p.OpenSum > 0 {
						some = append(some, p)
					}
				}
				l = some
			}
			return list{l, b.hoursApp(ctx)}, err
		})
	op.Add(b.R, op.Op{Name: "getProject", Kind: op.Read, Title: text("Projekt ansehen", "See a project"),
		About: "One project with its booked time, invoices and what was bought for it."},
		func(ctx context.Context, in projectID) (ProjectView, error) {
			b.fresh(ctx, in.ID)
			return b.projectView(ctx, in.ID)
		})
	op.Add(b.R, op.Op{Name: "saveProject", Kind: op.Write, Title: text("Projekt gespeichert", "Saved a project"), Does: text("Projekt speichern", "Save a project"),
		About: "Adds a project or changes one: customer, price by the hour or fixed, planned time, who leads it, whether it is done. Where the cell has an app for working time, people can book on it there right away."},
		edit(b, func(ctx context.Context, in struct {
			ID     int64              `json:"id,omitempty" named:"project"`
			Change Patch[ProjectInfo] `json:"change"`
		}) (ProjectView, error) {
			old := ProjectInfo{State: "open"}
			if in.ID != 0 {
				p, err := b.project(ctx, in.ID)
				if err != nil {
					return ProjectView{}, err
				}
				old = ProjectInfo{Name: p.Name, Partner: p.Partner, About: p.About, Billing: p.Billing, Rate: p.Rate, Price: p.Price, Minutes: p.Minutes, Activities: p.Activities, Managers: p.Managers, State: p.State, Sheet: p.Sheet, PassOn: p.PassOn, Markup: p.Markup}
				old.Due, _ = sales.ParseDay(p.Due)
			}
			p, err := in.Change.On(old)
			if err != nil {
				return ProjectView{}, err
			}
			if p.Name = strings.TrimSpace(p.Name); p.Name == "" {
				return ProjectView{}, fault.Bad("Wie heißt das Projekt? | Ein Name fehlt noch. | Ein paar Worte genügen.", "What is the project called? | A name is still missing. | A few words are enough.")
			}
			known := b.introduce(ctx, p.Partner, p.Customer)
			err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				if p.Partner = known(ctx); p.Partner == 0 && p.Customer.Name != "" {
					who, err := b.meet(ctx, PartnerInfo{Party: p.Customer})
					if err != nil {
						return err
					}
					p.Partner = who.ID
				}
				switch {
				case p.Price != 0 && p.Billing == "":
					p.Billing = "fixed"
				case p.Billing == "fixed", p.Billing == "none", p.Billing == "hours":
				case p.Partner == 0:
					p.Billing = "none"
				default:
					p.Billing = "hours"
				}
				if p.State != "done" {
					p.State = "open"
				}
				if p.Activities == nil {
					p.Activities = []string{}
				}
				if p.Managers == nil {
					p.Managers = []string{}
					if me := who.From(ctx).Username; me != "" && in.ID == 0 {
						p.Managers = []string{me}
					}
				}
				s := store.Set{"name": p.Name, "partner": null(p.Partner), "about": p.About, "billing": p.Billing, "rate": p.Rate, "price": p.Price, "minutes": p.Minutes, "activities": p.Activities, "managers": p.Managers, "due": p.Due.String(), "state": p.State,
					"sheet": sheetOf(p.Sheet), "pass_on": nil, "markup": markupOf(p.Markup)}
				if p.PassOn != nil {
					s["pass_on"] = *p.PassOn
				}
				if in.ID == 0 {
					c, err := b.company(ctx)
					if err != nil {
						return err
					}
					if s["number"], err = b.number(ctx, c, "project", b.Today()); err != nil {
						return err
					}
					s["at"] = b.stamp()
					in.ID, err = b.DB.Insert(ctx, "project", s)
					if err != nil {
						return err
					}
				} else if err := b.DB.Update(ctx, "project", in.ID, s); err != nil {
					return err
				}
				store.Note(ctx, ref("project", in.ID), p.Name)
				return nil
			})
			if err != nil {
				return ProjectView{}, err
			}
			b.tellProject(ctx, in.ID)
			return b.projectView(ctx, in.ID)
		}))

	op.Add(b.R, op.Op{Name: "bookTime", Kind: op.Write, Later: true, Title: text("Zeit gebucht", "Booked time"), Does: text("Zeit buchen", "Book time"),
		About: "Books time someone worked on a project, or changes a booking when its id is given. Where the cell has an app for working time, people book there and it arrives here by itself."},
		func(ctx context.Context, in struct {
			ID       int64     `json:"id,omitempty"`
			Project  int64     `json:"project"`
			Day      sales.Day `json:"day,omitzero" jsonschema:"left out: today"`
			Minutes  int       `json:"minutes" jsonschema:"an hour and a half is 90"`
			Person   string    `json:"person,omitempty" jsonschema:"who worked; left out: whoever asks"`
			Activity string    `json:"activity,omitempty" jsonschema:"what kind of work, one of the project's activities if it has some"`
			Note     string    `json:"note,omitempty" jsonschema:"what was done"`
			Free     bool      `json:"free,omitempty" jsonschema:"not to be billed"`
		}) (Worked, error) {
			p, err := b.project(ctx, in.Project)
			if err != nil {
				return Worked{}, err
			}
			if in.Minutes <= 0 || in.Minutes > 24*60 {
				return Worked{}, fault.Bad("Wie lange war das? | Die Zeit fehlt oder ist länger als ein Tag. | Schreib sie in Stunden und Minuten.", "How long was that? | The time is missing or longer than a day. | Write it in hours and minutes.")
			}
			me := who.From(ctx)
			if in.Day.IsZero() {
				in.Day = b.Today()
			}
			store.Note(ctx, ref("project", p.ID), p.Name+", "+text(amount.Group(hours(in.Minutes).Decimal(), "de")+" Std.", amount.Group(hours(in.Minutes).Decimal(), "en")+" h").Both())
			s := store.Set{"project": p.ID, "day": in.Day.String(), "minutes": in.Minutes, "activity": strings.TrimSpace(in.Activity), "note": strings.TrimSpace(in.Note), "billable": !in.Free && p.Billing != "none"}
			if in.ID != 0 {
				w, err := b.booking(ctx, in.ID)
				if err != nil {
					return w, err
				}
				if in.Person != "" {
					s["person"] = in.Person
				}
				err = b.DB.Update(ctx, "worked", w.ID, s)
				if err != nil {
					return w, err
				}
			} else {
				s["person"], s["sub"], s["at"] = me.Name, me.Sub, b.stamp()
				if in.Person != "" && !strings.EqualFold(in.Person, me.Name) {
					s["person"], s["sub"] = in.Person, ""
				}
				if in.ID, err = b.DB.Insert(ctx, "worked", s); err != nil {
					return Worked{}, err
				}
			}
			return store.One[Worked](ctx, b.DB, workedCols+`WHERE id=?`, in.ID)
		})
	op.Add(b.R, op.Op{Name: "deleteTime", Kind: op.Write, Rare: true, Title: text("Zeitbuchung gelöscht", "Deleted booked time"), Does: text("Zeitbuchung löschen", "Delete booked time"),
		About: "Takes booked time away."},
		func(ctx context.Context, in documentID) (struct{}, error) {
			w, err := b.booking(ctx, in.ID)
			if err != nil {
				return struct{}{}, err
			}
			if p, err := b.project(ctx, w.Project); err == nil {
				store.Note(ctx, ref("project", p.ID), p.Name)
			}
			return struct{}{}, b.DB.Delete(ctx, "worked", w.ID)
		})
	op.Add(b.R, op.Op{Name: "billProject", Kind: op.Write, Rare: true, Title: text("Projekt abgerechnet", "Billed a project"), Does: text("Projekt abrechnen", "Bill a project"),
		About: "Writes the draft of an invoice for a project: the time that was not billed yet, grouped into lines, or a fixed price. For work by the hour a list of the hours can go along, and what was bought for the project can be billed on, with or without something on top. With share or sum it is a progress invoice (Abschlagsrechnung) that asks for a part before the work is done; the next one without them is the final invoice (Schlussrechnung), which takes off what was paid. sendDocument then sends it, with one yes."},
		func(ctx context.Context, in billIn) (DocumentView, error) {
			away := b.syncProject(ctx, in.Project)
			id, err := b.billProject(ctx, in)
			if fault.Of(err).Code == "nothing-to-bill" && errors.Is(away, errAway) {
				return DocumentView{}, fault.New(503, "hours-away", "Die Stunden sind gerade nicht zu sehen. | Die App, in der ihr sie bucht, antwortet nicht. Deshalb weiß ich nicht, ob etwas abzurechnen ist. | Versuch es in ein paar Minuten noch einmal.", "The hours cannot be seen right now. | The app you book them in does not answer, so I do not know whether there is something to bill. | Try again in a few minutes.").Then("billProject").With(away)
			}
			if err != nil {
				return DocumentView{}, err
			}
			if in.Offer {
				until := in.Until
				if until.IsZero() {
					until = b.Today()
				}
				if err := b.offerWork(ctx, in.Project, id, until); err != nil {
					return DocumentView{}, err
				}
			}
			return b.view(ctx, id)
		})
	op.Add(b.R, op.Op{Name: "fetchTime", Kind: op.Write, Rare: true, Title: text("Zeiten abgeholt", "Fetched time"), Does: text("Zeiten abholen", "Fetch time"),
		About: "Fetches the time people booked on projects in the cell's app for working time. It happens by itself every morning and whenever someone looks at projects, so nobody has to ask for it."},
		func(ctx context.Context, in struct {
			Project int64 `json:"project,omitempty" jsonschema:"left out: all open ones"`
		}) (struct{}, error) {
			if in.Project != 0 {
				return struct{}{}, hoursAway(b.syncProject(ctx, in.Project))
			}
			ids, err := b.openProjects(ctx)
			for _, id := range ids {
				if err := b.syncProject(ctx, id); err != nil {
					return struct{}{}, hoursAway(err)
				}
			}
			return struct{}{}, err
		})
}

// hoursAway is what a person hears who asked for the hours: without an app for them there is nothing to say.
func hoursAway(err error) error {
	if errors.Is(err, errAway) {
		return fault.New(503, "hours-away", "Die Stunden sind gerade nicht zu holen. | Die App, in der ihr sie bucht, antwortet nicht. Was hier steht, bleibt. | Morgens hole ich sie von selbst, oder versuch es in ein paar Minuten noch einmal.", "The hours cannot be fetched right now. | The app you book them in does not answer. What stands here stays. | I fetch them by myself every morning, or try again in a few minutes.").Then("fetchTime").With(err)
	}
	return nil
}

func (b *Books) booking(ctx context.Context, id int64) (Worked, error) {
	w, err := store.One[Worked](ctx, b.DB, workedCols+`WHERE id=?`, id)
	switch {
	case err != nil:
		return w, fault.Missing("Diese Zeit", "This time").With(err)
	case w.Document != 0:
		return w, fault.New(409, "billed", "Diese Zeit ist schon abgerechnet. | Sie steht auf einer Rechnung. | Storniere die Rechnung oder lösch den Entwurf, dann ist sie wieder frei.", "This time is billed already. | It is on an invoice. | Cancel the invoice or delete the draft, then it is free again.")
	case w.Source != "":
		return w, fault.New(409, "booked-elsewhere", "Diese Zeit wurde in einer anderen App gebucht. | Damit sie überall gleich ist, ändert man sie nur dort. | Öffne sie dort.", "This time was booked in another app. | So that it is the same everywhere, it is only changed there. | Open it there.")
	}
	return w, nil
}

// billProject writes the draft for what is not billed yet.
func (b *Books) billProject(ctx context.Context, in billIn) (int64, error) {
	b.once.Lock() // the same hours go into one invoice
	defer b.once.Unlock()
	p, err := b.project(ctx, in.Project)
	if err != nil {
		return 0, err
	}
	if p.Partner == 0 {
		return 0, fault.New(409, "no-customer", "Für wen ist das Projekt? | Es hat keinen Kunden, dem man es berechnen könnte. | Trag den Kunden ein.", "Who is the project for? | It has no customer to bill it to. | Enter the customer.").Then("saveProject")
	}
	l, err := b.projects(ctx, `p.id=?`, p.ID)
	if err != nil {
		return 0, err
	}
	sum := l[0]
	keep := in.how(&p)
	var bought []Cost
	d := Draft{Kind: sales.Invoice, Partner: p.Partner, Project: p.ID, Title: p.Name}
	list, err := store.All[Worked](ctx, b.DB, workedCols+`WHERE project=?1 AND billable AND approved AND document IS NULL AND (?2='' OR day<=?2) ORDER BY day, id`, p.ID, in.Until.String())
	if err != nil {
		return 0, err
	}
	if len(list) > 0 {
		d.From, _ = sales.ParseDay(list[0].Day)
		d.To, _ = sales.ParseDay(list[len(list)-1].Day)
	} else {
		d.From = b.Today()
	}
	parts, err := b.parts(ctx, Document{Project: p.ID, Partner: p.Partner})
	if err != nil {
		return 0, err
	}
	var asked amount.Cents // on parts that no final invoice accounts for yet
	for _, x := range parts {
		asked += x.Net
	}
	job := Document{Project: p.ID, Partner: p.Partner}
	waiting, err := b.waiting(ctx, job)
	if err != nil {
		return 0, err
	}
	var asks, drafted amount.Cents // in drafts that are not out yet: parts, and the rest
	var whole int64
	for _, x := range waiting {
		if x.Step == sales.Part {
			asks += x.Net
		} else {
			drafted, whole = drafted+x.Net, x.ID
		}
	}
	if d.Step, err = b.stepOf(ctx, job); err != nil {
		return 0, err
	}
	switch {
	case in.Share > 0 || in.Sum > 0:
		now := in.Sum
		if in.Share > 0 {
			if p.Billing != "fixed" {
				return 0, fault.Bad("Wie viel soll es jetzt sein? | Bei Arbeit nach Stunden steht vorher nicht fest, was das Ganze kostet. | Nenn einen Betrag statt eines Anteils.", "How much should it be now? | With work by the hour nobody knows beforehand what the whole will cost. | Name a sum instead of a share.")
			}
			now = p.Price.Percent(in.Share)
		}
		if left := p.Price - sum.Billed - asks; p.Billing == "fixed" && now > left-drafted {
			if now <= left {
				return 0, draftWaits()
			}
			return 0, tooMuchAsked(left)
		}
		lang, err := b.langOf(ctx, p.Partner)
		if err != nil {
			return 0, err
		}
		d.Step, d.From, d.To, list = sales.Part, sales.Day{}, sales.Day{}, nil
		d.Lines = partLines(p.Name, "", lang, in.Share, now, sales.Totals{Net: now, Groups: []sales.Group{{Net: now}}})
	case p.Billing == "fixed":
		left := p.Price - sum.Billed - drafted + asked // a final invoice names the whole price and takes the parts off
		if left <= 0 && whole != 0 {
			return whole, nil // it is waiting already
		}
		if left <= 0 {
			return 0, b.nothingToBill(ctx, p)
		}
		d.Lines = []sales.Line{{Title: p.Name, Text: p.About, Qty: amount.One, Unit: "flat", Price: left}}
	default:
		if said(p.PassOn) {
			c, err := b.company(ctx)
			if err != nil {
				return 0, err
			}
			if bought, err = b.costsOf(ctx, p.ID, in.Until, c.Tax.Small); err != nil {
				return 0, err
			}
		}
		if len(list) == 0 && len(bought) == 0 {
			return 0, b.nothingToBill(ctx, p)
		}
		if len(list) == 0 {
			d.From, d.To = bought[0].Day, bought[len(bought)-1].Day
		}
		if sum.Rate == 0 && len(list) > 0 {
			return 0, fault.New(409, "no-rate", "Was kostet eine Stunde? | Für dieses Projekt und diesen Kunden ist noch kein Stundensatz vereinbart. | Trag ihn beim Projekt ein.", "What does an hour cost? | There is no hourly rate for this project or customer yet. | Enter it with the project.").Then("saveProject")
		}
		type group struct {
			title   string
			minutes int
		}
		var order []*group
		by := map[string]*group{}
		for _, w := range list {
			key := w.Activity
			switch in.By {
			case "person":
				key = w.Person
			case "day":
				day, _ := sales.ParseDay(w.Day)
				key = day.Text(b.Lang())
				if w.Note != "" {
					key += ": " + w.Note
				}
			}
			if key == "" {
				key = p.Name
			}
			g := by[key]
			if g == nil {
				g = &group{title: key}
				by[key] = g
				order = append(order, g)
			}
			g.minutes += w.Minutes
		}
		for _, g := range order {
			d.Lines = append(d.Lines, sales.Line{Title: g.title, Qty: hours(g.minutes), Unit: "hour", Price: sum.Rate})
		}
		lang, err := b.langOf(ctx, p.Partner)
		if err != nil {
			return 0, err
		}
		d.Lines, d.Sheet = append(d.Lines, costLines(bought, p.Markup, lang)...), p.Sheet
	}
	var id int64
	err = b.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
		if id, err = b.create(ctx, d, nil); err != nil {
			return err
		}
		for _, w := range list {
			if err := b.DB.Update(ctx, "worked", w.ID, store.Set{"document": id}); err != nil {
				return err
			}
		}
		if keep != nil {
			return b.DB.Update(ctx, "project", p.ID, keep)
		}
		return nil
	})
	return id, err
}

// nothingToBill says why: nobody booked anything, somebody has not confirmed it yet, or all of it is out.
func (b *Books) nothingToBill(ctx context.Context, p Project) error {
	n, err := store.One[struct {
		All  int `json:"all"`
		Open int `json:"open"`
	}](ctx, b.DB, `SELECT count(*) AS "all", coalesce(sum(minutes) FILTER (WHERE billable AND NOT approved AND document IS NULL),0) AS open FROM worked WHERE project=?`, p.ID)
	switch {
	case err != nil:
		return err
	case p.Billing != "fixed" && n.Open > 0:
		return fault.New(409, "nothing-to-bill", "Die Stunden sind noch nicht bestätigt. | Es geht um "+amount.Group(hours(n.Open).Decimal(), "de")+" Std., und auf eine Rechnung kommen nur bestätigte. | Bestätigt sie dort, wo sie gebucht sind, dann geht es hier weiter.", "The hours are not confirmed yet. | It is about "+amount.Group(hours(n.Open).Decimal(), "en")+" h, and only confirmed ones go on an invoice. | Confirm them where they are booked, then it goes on from here.")
	case p.Billing != "fixed" && n.All == 0:
		return fault.New(409, "nothing-to-bill", "Hier ist noch nichts abzurechnen. | Auf dieses Projekt hat noch niemand Zeit gebucht. | Buch die erste Zeit, oder schreib eine Rechnung über einen festen Betrag.", "There is nothing to bill here yet. | Nobody has booked time on this project. | Book the first time, or write an invoice for a fixed sum.")
	}
	return fault.New(409, "nothing-to-bill", "Hier ist gerade nichts abzurechnen. | Alles steht schon auf einer Rechnung. | Sobald etwas dazukommt, geht es hier weiter.", "There is nothing to bill here right now. | Everything is on an invoice already. | Once something is added, it goes on from here.")
}
