package books

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// Contract is what is billed again and again.
type Contract struct {
	ID      int64        `json:"id"`
	Partner int64        `json:"partner"`
	Name    string       `json:"name"`
	Who     string       `json:"who" jsonschema:"the customer's name"`
	Project int64        `json:"project,omitempty"`
	Lines   []sales.Line `json:"lines" db:"lines,json"`
	Months  int          `json:"months"`
	Ahead   bool         `json:"ahead"`
	Next    string       `json:"next" jsonschema:"the first day of the time billed next"`
	Until   string       `json:"until,omitempty"`
	State   string       `json:"state" jsonschema:"on, paused or ended"`
	At      string       `json:"at"`
	Net     amount.Cents `json:"net" db:"-" jsonschema:"each time, without tax"`
}

// ContractInfo is what people say about it.
type ContractInfo struct {
	Partner  int64        `json:"partner,omitempty"`
	Customer sales.Party  `json:"customer,omitzero" jsonschema:"instead of partner: name and address"`
	Project  int64        `json:"project,omitempty"`
	Name     string       `json:"name" jsonschema:"what it is about, such as Wartung Website"`
	Lines    []sales.Line `json:"lines" jsonschema:"what is billed each time"`
	Months   int          `json:"months,omitempty" jsonschema:"every 1, 3, 6 or 12 months; 1 when left out"`
	Ahead    bool         `json:"ahead,omitempty" jsonschema:"billed at the start of each stretch, not at its end"`
	Next     sales.Day    `json:"next,omitzero" jsonschema:"the first day of the time billed next; left out: the first of this month"`
	Until    sales.Day    `json:"until,omitzero" jsonschema:"the last day it runs"`
	State    string       `json:"state,omitempty" jsonschema:"on, paused or ended"`
}

const contractCols = `SELECT c.id, c.partner, c.project, c.name, p.name AS who, c.lines, c.months, c.ahead, c.next, c.until, c.state, c.at FROM contract c JOIN partner p ON p.id=c.partner `

func (b *Books) contracts(ctx context.Context, where string, args ...any) ([]Contract, error) {
	l, err := store.All[Contract](ctx, b.DB, contractCols+`WHERE `+where+` ORDER BY c.state='on' DESC, c.next, c.id`, args...)
	for i := range l {
		l[i].Net = sales.Doc{Lines: l[i].Lines}.Totals().Net
	}
	return l, err
}

func (b *Books) contractOps() {
	type list struct {
		Contracts []Contract `json:"contracts"`
	}
	op.Add(b.R, op.Op{Name: "listContracts", Kind: op.Read, Title: text("Verträge ansehen", "See contracts"),
		About: "What is billed again and again: to whom, what, how much each time, and when next."},
		func(ctx context.Context, _ app.None) (list, error) {
			l, err := b.contracts(ctx, `1`)
			return list{l}, err
		})
	op.Add(b.R, op.Op{Name: "saveContract", Kind: op.Write, Title: text("Vertrag gespeichert", "Saved a contract"),
		About: "Adds something that is billed again and again, or changes, pauses or ends it. Its invoices then come by themselves: as a prepared step, or straight to the customer when the company set that."},
		edit(b, func(ctx context.Context, in struct {
			ID     int64               `json:"id,omitempty"`
			Change Patch[ContractInfo] `json:"change"`
		}) (Contract, error) {
			first := b.Today()
			first = sales.On(first.Year(), first.Month(), 1)
			old := ContractInfo{Months: 1, Ahead: true, Next: first, State: "on"}
			if in.ID != 0 {
				l, err := b.contracts(ctx, `c.id=?`, in.ID)
				if err != nil || len(l) == 0 {
					return Contract{}, fault.Missing("Dieser Vertrag", "This contract").With(err)
				}
				c := l[0]
				old = ContractInfo{Partner: c.Partner, Project: c.Project, Name: c.Name, Lines: c.Lines, Months: c.Months, Ahead: c.Ahead, State: c.State}
				old.Next, _ = sales.ParseDay(c.Next)
				old.Until, _ = sales.ParseDay(c.Until)
			}
			c, err := in.Change.On(old)
			if err != nil {
				return Contract{}, err
			}
			switch c.Months {
			case 1, 3, 6, 12:
			default:
				c.Months = 1
			}
			switch c.State {
			case "on", "paused", "ended":
			default:
				c.State = "on"
			}
			c.Partner = b.introduce(ctx, c.Partner, c.Customer)
			err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				if c.Partner == 0 {
					p, err := b.meet(ctx, PartnerInfo{Party: c.Customer})
					if err != nil {
						return err
					}
					c.Partner = p.ID
				}
				p, err := b.partner(ctx, c.Partner)
				if err != nil {
					return err
				}
				if c.Name = strings.TrimSpace(c.Name); c.Name == "" && len(c.Lines) > 0 {
					c.Name = c.Lines[0].Title
				}
				if c.Name == "" || len(c.Lines) == 0 {
					return fault.Bad("Was wird jedes Mal berechnet? | Es steht noch keine Leistung darin. | Nenn mindestens eine mit ihrem Preis.", "What is billed each time? | Nothing is listed in it yet. | Name at least one thing and its price.")
				}
				for i := range c.Lines {
					c.Lines[i].Bill = 0 // what is bought once is not billed again and again
				}
				s := store.Set{"partner": c.Partner, "project": null(c.Project), "name": c.Name, "lines": c.Lines, "months": c.Months, "ahead": c.Ahead, "next": c.Next.String(), "until": c.Until.String(), "state": c.State}
				if in.ID == 0 {
					s["at"] = b.stamp()
					in.ID, err = b.DB.Insert(ctx, "contract", s)
				} else {
					err = b.DB.Update(ctx, "contract", in.ID, s)
				}
				if err == nil && byAI(ctx) {
					err = b.unsure(ctx, c.Partner, true)
				}
				store.Note(ctx, ref("contract", in.ID), c.Name+", "+p.Name)
				return err
			})
			if err != nil {
				return Contract{}, err
			}
			if err := b.Jobs.Add(ctx, "contracts", "all", struct{}{}, b.Now()); err != nil {
				return Contract{}, err
			}
			l, err := b.contracts(ctx, `c.id=?`, in.ID)
			if err != nil || len(l) == 0 {
				return Contract{}, err
			}
			return l[0], nil
		}))

}

func months(d sales.Day, n int) sales.Day {
	first := sales.On(d.Year(), d.Month(), 1).AddDate(0, n, 0)
	last := first.AddDate(0, 1, -1).Day()
	return sales.On(first.Year(), first.Month(), min(d.Time.Day(), last))
}

// billContracts writes the invoices of contracts whose time has come.
func (b *Books) billContracts(ctx context.Context) error {
	c, err := b.company(ctx)
	if err != nil {
		return err
	}
	l, err := b.contracts(ctx, `c.state='on'`)
	if err != nil {
		return err
	}
	today := b.Today()
	for _, x := range l {
		for range 12 { // what was missed is made up for, but not years of it
			from, err := sales.ParseDay(x.Next)
			if err != nil || from.IsZero() {
				break
			}
			next := months(from, x.Months)
			to := next.Plus(-1)
			if until, _ := sales.ParseDay(x.Until); !until.IsZero() {
				if from.After(until.Time) {
					if err := b.DB.Update(ctx, "contract", x.ID, store.Set{"state": "ended"}); err != nil {
						return err
					}
					break
				}
			}
			if x.Ahead && from.After(today.Time) || !x.Ahead && to.After(today.Time) {
				break
			}
			ctx := store.Begin(ctx, &store.Act{Op: "billContract", Title: text("Rechnung aus einem Vertrag geschrieben", "Wrote the invoice of a contract")})
			var id int64
			err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				var err error
				if id, err = b.create(ctx, Draft{Partner: x.Partner, Project: x.Project, Title: x.Name, From: from, To: to, Lines: x.Lines}, store.Set{"contract": x.ID}); err != nil {
					return err
				}
				return b.DB.Update(ctx, "contract", x.ID, store.Set{"next": next.String()})
			})
			if err != nil {
				return err
			}
			x.Next = next.String()
			if c.Alone.Contracts && b.mayAlone(ctx, x.Partner) {
				ctx := store.Begin(ctx, &store.Act{Op: "sendDocument", Title: text("Papier verschickt", "Sent a paper"), Counter: "cancelInvoice"})
				if _, err := b.send(ctx, sendIn{ID: id}); err == nil {
					continue
				}
			}
			if err := b.offer(ctx, id, text("Der Vertrag „"+x.Name+"“ ist wieder dran: "+from.TextTo(to, "de")+".", "The contract \""+x.Name+"\" is due again: "+from.TextTo(to, "en")+"."), 30); err != nil {
				return err
			}
		}
	}
	return nil
}

// offer lays a finished draft on the stack, ready to go out.
func (b *Books) offer(ctx context.Context, id int64, why words.T, rank int) error {
	d, err := b.document(ctx, id)
	if err != nil {
		return err
	}
	if d, _, _, err = b.whole(ctx, d); err != nil {
		return err
	}
	without := text("Sie bleibt ein Entwurf, und wir bekommen dafür kein Geld.", "It stays a draft, and we get no money for it.")
	if d.Kind == sales.Quote {
		without = text("Es bleibt ein Entwurf, und der Kunde bekommt kein Angebot.", "It stays a draft, and the customer gets no quote.")
	}
	return b.propose(ctx, desk.Proposal{Op: "sendDocument", Kind: "document", Ref: ref("document", id), Rank: rank}, documentID{id}, b.offered(d), why, without)
}

func (b *Books) offered(d Document) words.T {
	return text(b.nameIn(d, "de")+" über "+d.Gross.Text("de", "EUR"), b.nameIn(d, "en")+" for "+d.Gross.Text("en", "EUR"))
}

// retitle keeps the sum on a card true: the draft under it was changed, or the tax on it.
func (b *Books) retitle(c store.Changed) {
	if !slices.Contains(c.Tables, "document") && !slices.Contains(c.Tables, "setting") {
		return
	}
	ctx := who.With(context.Background(), who.Person{Via: who.Rule})
	cards, err := store.All[struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
		Paper int64  `json:"paper"`
		Kind  string `json:"kind"`
		To    string `json:"to"`
	}](ctx, b.DB, `SELECT p.id, p.title, p.kind, coalesce(json_extract(p.input,'$.to'),'') AS "to", d.id AS paper FROM proposal p JOIN document d ON p.ref='document/'||d.id WHERE p.op='sendDocument' AND p.kind IN ('document','sendDocument') AND p.state IN ('open','later') AND d.state='draft'`)
	if err != nil || len(cards) == 0 {
		return
	}
	go func() { // whoever hears of a change does not write in it
		for _, x := range cards {
			d, err := b.document(ctx, x.Paper)
			if err == nil {
				d, _, _, err = b.whole(ctx, d)
			}
			title := b.offered(d).Both()
			if x.Kind == "sendDocument" && err == nil {
				var t words.T
				t, _, err = b.askSend(ctx, sendIn{ID: x.Paper, To: x.To})
				title = t.Both()
			}
			if err == nil && title != "" && title != x.Title {
				_, _, err = b.DB.Exec(ctx, `UPDATE proposal SET title=? WHERE id=?`, title, x.ID)
			}
			if err != nil {
				slog.Error("the title of a card", "proposal", x.ID, "error", err)
			}
		}
	}()
}

// endOfMonth is the last day of a month.
func endOfMonth(y int, m time.Month) sales.Day { return sales.On(y, m+1, 1).Plus(-1) }
