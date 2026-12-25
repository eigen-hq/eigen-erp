package books

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/accounts"
	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/outlook"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
)

// Running costs: what the company pays again and again, whether or not anybody still thinks of it. Nobody
// keeps a list: it is found in the bills and on the account, and so is what became dearer.

// RunningCosts is the list.
type RunningCosts struct {
	Says  string        `json:"says" jsonschema:"what it comes to and what became dearer, in one or two sentences"`
	Month amount.Cents  `json:"month" jsonschema:"what it comes to in a month, with tax; what comes once a year with its twelfth"`
	Year  amount.Cents  `json:"year"`
	Costs []RunningCost `json:"costs" jsonschema:"the largest first"`
	Over  []RunningCost `json:"over" jsonschema:"what should have come again by now and did not: cancelled, or a bill nobody handed in"`
}

// RunningCost is something that is paid again and again.
type RunningCost struct {
	Name     string       `json:"name" jsonschema:"who gets the money"`
	Partner  int64        `json:"partner,omitempty"`
	What     string       `json:"what,omitempty" jsonschema:"what the last bill or the bank says it is for"`
	Category string       `json:"category,omitempty" jsonschema:"the kind of cost"`
	Kind     string       `json:"kind,omitempty" jsonschema:"the kind of cost, in words"`
	Months   int          `json:"months" jsonschema:"how many months from one to the next: 1, 3, 6 or 12"`
	Sum      amount.Cents `json:"sum" jsonschema:"what one costs, with tax"`
	Varies   bool         `json:"varies,omitempty" jsonschema:"each costs something else, such as power: sum is the middle of the last ones"`
	Month    amount.Cents `json:"month" jsonschema:"what that is in a month"`
	Year     amount.Cents `json:"year"`
	First    string       `json:"first" jsonschema:"the first one we know of"`
	Last     string       `json:"last"`
	Next     string       `json:"next" jsonschema:"when the next one comes"`
	Ref      string       `json:"ref" jsonschema:"the last one: a bill such as expense/12, or a movement on the account such as entry/7 when there is no bill"`
	Before   amount.Cents `json:"before,omitempty" jsonschema:"what one cost before it changed within the last twelve months"`
	Since    string       `json:"since,omitempty" jsonschema:"when it changed"`
	More     amount.Cents `json:"more,omitempty" jsonschema:"what the change comes to in a year; below zero: it became cheaper"`
}

func (b *Books) runningOps() {
	op.Add(b.R, op.Op{Name: "listRunningCosts", Kind: op.Read, Rare: true, Title: text("Laufende Kosten ansehen", "See the running costs"),
		About: "What the company pays again and again, every month, quarter or year: rent, insurance, software, power, subscriptions. Found by itself in the bills and on the account, with what each comes to in a year, when it comes next, and what became dearer. For questions such as which subscriptions there are, what the fixed costs are, or where money could be saved. Wages and taxes are not in it, and neither is material."},
		func(ctx context.Context, _ app.None) (RunningCosts, error) { return b.running(ctx) })
}

// notRunning are kinds of cost that follow the work: they come again, but nobody signed up for them.
var notRunning = []string{"goods", "meals", "mileage", "entertainment", "gifts"}

// neverRunning is money without a bill that is no cost, or that people are paid with.
var neverRunning = []string{"wages", "social", "wage-tax", "vat", "vat-ahead", "trade-tax", "income-tax", "transfer", "private"}

// spent is a bill or a movement in the search for what repeats.
type spent struct {
	Ref      string       `json:"ref"`
	Partner  int64        `json:"partner"`
	Name     string       `json:"name"`
	IBAN     string       `json:"iban"`
	What     string       `json:"what"`
	Category string       `json:"category"`
	Day      string       `json:"day"`
	Sum      amount.Cents `json:"sum"`
	Open     bool         `json:"open"`  // not known yet what belongs to it
	Until    string       `json:"until"` // the day up to which we know the account it is on
}

func (b *Books) running(ctx context.Context) (RunningCosts, error) {
	v := RunningCosts{Costs: []RunningCost{}, Over: []RunningCost{}}
	today, lang := b.Today(), b.lang(ctx)
	all, moves, err := b.spendings(ctx, outlook.Later(today, -40), 0)
	if err != nil {
		return v, err
	}
	for _, s := range outlook.Again(moves) {
		x := all[s.At[len(s.At)-1]]
		next, over := s.Next(moves, today)
		if x.Until != "" && x.Until < today.String() { // an old statement says nothing about what came since
			seen, _ := sales.ParseDay(x.Until)
			_, over = s.Next(moves, seen)
		}
		c := RunningCost{Name: x.Name, Partner: x.Partner, What: x.What, Category: x.Category, Months: s.Months, Sum: s.Usual(moves), Varies: !s.Steady(moves), First: all[s.At[0]].Day, Last: x.Day, Next: next.String(), Ref: x.Ref}
		if p, ok := accounts.Without(x.Category, false); ok {
			c.Kind = p.Name[lang]
		}
		c.Name = cmp.Or(c.Name, c.Kind)
		c.Year = c.Sum * amount.Cents(12/s.Months)
		c.Month = c.Year / 12
		if n := s.Changed(moves); n > 0 && !moves[s.At[n]].Day.Before(outlook.Later(today, -12).Time) {
			c.Before, c.Since = moves[s.At[n-1]].Sum, all[s.At[n]].Day
			c.More = (c.Sum - c.Before) * amount.Cents(12/s.Months)
		}
		if over {
			if !next.Before(outlook.Later(today, -6).Time) {
				v.Over = append(v.Over, c)
			}
			continue
		}
		v.Costs = append(v.Costs, c)
		v.Year += c.Year
	}
	v.Month = v.Year / 12
	for _, l := range [][]RunningCost{v.Costs, v.Over} {
		slices.SortStableFunc(l, func(a, b RunningCost) int {
			return cmp.Or(cmp.Compare(b.Year, a.Year), cmp.Compare(a.Name, b.Name))
		})
	}
	v.Says = v.words(lang)
	return v, nil
}

func (v RunningCosts) words(lang string) string {
	if len(v.Costs) == 0 {
		return text("Noch wiederholt sich nichts. Nach drei Monaten mit Belegen oder Kontoauszügen steht hier, was immer wieder abgeht.", "Nothing repeats yet. After three months of bills or bank statements this shows what goes out again and again.").In(lang)
	}
	says := text(fmt.Sprintf("Rund %s im Monat gehen immer wieder raus, %s im Jahr.", whole(v.Month, "de"), whole(v.Year, "de")), fmt.Sprintf("About %s a month goes out again and again, %s a year.", whole(v.Month, "en"), whole(v.Year, "en"))).In(lang)
	var names []string
	var more amount.Cents
	for _, c := range v.Costs {
		if c.More > 0 {
			names, more = append(names, c.Name), more+c.More
		}
	}
	switch len(names) {
	case 0:
		return says
	case 1:
		return says + " " + text(fmt.Sprintf("%s ist teurer geworden, das macht %s mehr im Jahr.", names[0], whole(more, "de")), fmt.Sprintf("%s became dearer, which is %s more a year.", names[0], whole(more, "en"))).In(lang)
	}
	return says + " " + text(fmt.Sprintf("%d davon sind teurer geworden, das macht zusammen %s mehr im Jahr.", len(names), whole(more, "de")), fmt.Sprintf("%d of them became dearer, together %s more a year.", len(names), whole(more, "en"))).In(lang)
}

// spendings is what went out since a day, each once: a bill, or a movement no bill belongs to. partner
// narrows it to one.
func (b *Books) spendings(ctx context.Context, from sales.Day, partner int64) ([]spent, []outlook.Move, error) {
	all, err := store.All[spent](ctx, b.DB, `SELECT 'expense/'||e.id AS ref, coalesce(e.partner,0) AS partner, coalesce(p.name, e.doc->>'$.supplier.name','') AS name, '' AS iban, coalesce(e.doc->>'$.text','') AS what,
			coalesce(e.doc->>'$.splits[0].category','') AS category, e.day, e.gross AS sum, e.paid=0 AND e.how IN ('transfer','card') AS open, '' AS until
		FROM expense e LEFT JOIN partner p ON p.id=e.partner WHERE e.state='ok' AND e.gross>0 AND e.day>=?1 AND e.doc->'$.trip' IS NULL AND (?2=0 OR e.partner=?2) ORDER BY e.day, e.id`, from.String(), partner)
	if err != nil {
		return nil, nil, err
	}
	moved, err := store.All[spent](ctx, b.DB, `SELECT 'entry/'||e.id AS ref, 0 AS partner, e.name, e.iban, e.text AS what, e.purpose AS category, e.day, -e.sum AS sum, e.state='open' AS open, a.balance_day AS until
		FROM entry e JOIN account a ON a.id=e.account WHERE e.sum<0 AND e.day>=? AND NOT EXISTS (SELECT 1 FROM payment y WHERE y.entry=e.id) ORDER BY e.day, e.id`, from.String())
	if err != nil {
		return nil, nil, err
	}
	who, err := b.payees(ctx)
	if err != nil {
		return nil, nil, err
	}
	bills := all[:len(all):len(all)]
	for _, m := range moved {
		if m.Partner, m.Name = who(m.IBAN, m.Name); partner != 0 && m.Partner != partner || slices.Contains(neverRunning, m.Category) {
			continue
		}
		if m.Category == "" {
			if m.Category, _ = accounts.Guess(m.Name, m.What); m.Category == "" {
				first, _, _ := strings.Cut(m.What, " ") // "Miete Werkstatt" is a rent, whatever a workshop does
				m.Category, _ = accounts.Guess(first)
			}
		}
		// It may pay a bill, and only nobody has said so yet: that is one cost and not two.
		if twin := slices.IndexFunc(bills, func(x spent) bool {
			return x.Open && m.Open && x.Partner != 0 && x.Partner == m.Partner && x.Sum == m.Sum && apart(x.Day, m.Day) < 40
		}); twin >= 0 {
			bills[twin].Open = false
			continue
		}
		all = append(all, m)
	}
	all = slices.DeleteFunc(all, func(x spent) bool { return slices.Contains(notRunning, x.Category) })
	moves := make([]outlook.Move, len(all))
	for i, x := range all {
		day, _ := sales.ParseDay(x.Day)
		moves[i] = outlook.Move{Who: x.who(), Day: day, Sum: x.Sum}
	}
	return all, moves, nil
}

// steady is what the bills before one cost that comes again and again, when this one is the first to cost
// something else. Prices in other currencies move by themselves and say nothing.
func (b *Books) steady(ctx context.Context, e Expense, partner int64) (amount.Cents, error) {
	if e.Doc.Abroad() || e.Doc.Credit || e.Doc.Date.IsZero() || len(e.Doc.Splits) > 0 && slices.Contains(notRunning, e.Doc.Splits[0].Category) {
		return 0, nil
	}
	all, moves, err := b.spendings(ctx, outlook.Later(e.Doc.Date, -40), partner)
	if err != nil {
		return 0, err
	}
	var before []outlook.Move
	for i, x := range all {
		if x.Ref != ref("expense", e.ID) && moves[i].Day.Before(e.Doc.Date.Time) {
			before = append(before, moves[i])
		}
	}
	before = append(before, outlook.Move{Who: ref("partner", partner), Day: e.Doc.Date, Sum: e.Doc.Gross})
	for _, s := range outlook.Again(before) {
		if last := len(s.At) - 1; s.At[last] == len(before)-1 && s.Changed(before) == last {
			return before[s.At[last-1]].Sum, nil
		}
	}
	return 0, nil
}

// who is the same for all that goes to one side.
func (x spent) who() string {
	if x.Partner != 0 {
		return ref("partner", x.Partner)
	}
	return cmp.Or(x.IBAN, expense.Plain(x.Name), x.Category)
}

func apart(a, b string) int {
	x, _ := sales.ParseDay(a)
	y, _ := sales.ParseDay(b)
	return max(x.Until(y), y.Until(x))
}

// payees says who of our contacts somebody on a bank statement is: by the account, else by the name.
func (b *Books) payees(ctx context.Context) (func(iban, name string) (int64, string), error) {
	l, err := store.All[struct {
		ID    int64    `json:"id"`
		Name  string   `json:"name"`
		IBANs []string `json:"ibans" db:"ibans,json"`
	}](ctx, b.DB, `SELECT id, name, ibans FROM partner WHERE gone=0`)
	byIBAN, byName, names := map[string]int64{}, map[string]int64{}, map[int64]string{}
	for _, p := range l {
		names[p.ID] = p.Name
		for _, i := range p.IBANs {
			byIBAN[i] = p.ID
		}
		if n := expense.Plain(p.Name); n != "" {
			byName[n] = p.ID
		}
	}
	return func(iban, name string) (int64, string) {
		id := byIBAN[iban]
		if id == 0 {
			id = byName[expense.Plain(name)]
		}
		return id, cmp.Or(names[id], name)
	}, err
}
