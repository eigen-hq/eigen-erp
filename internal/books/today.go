package books

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/outlook"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// Today is how the company stands.
type Today struct {
	Says string `json:"says" jsonschema:"how things stand, in one or two sentences"`
	// Known: there is a bank account, so we know the balance.
	Known      bool            `json:"known" jsonschema:"there is a bank account with a statement, so the balance is known"`
	Balance    amount.Cents    `json:"balance"`
	BalanceDay string          `json:"balanceDay,omitempty"`
	Past       []outlook.Point `json:"past" jsonschema:"the balance at the end of each day so far"`
	Outlook    outlook.Outlook `json:"outlook" jsonschema:"where the balance is going: open invoices when that customer usually pays, bills, contracts, what comes every month, tax"`
	Owed       Heap            `json:"owed" jsonschema:"what customers still have to pay"`
	Late       Heap            `json:"late" jsonschema:"of that, what is overdue"`
	ToPay      Heap            `json:"toPay" jsonschema:"what we have to pay and nobody has prepared yet"`
	Prepared   Heap            `json:"prepared" jsonschema:"transfers that are ready, for a person to carry out at the bank"`
	Unbilled   Heap            `json:"unbilled" jsonschema:"work done and not billed yet"`
	Offered    Heap            `json:"offered" jsonschema:"quotes nobody answered yet"`
	Drafts     int             `json:"drafts"`
	Look       int             `json:"look" jsonschema:"bills that wait for someone to look at them"`
	Reading    int             `json:"reading" jsonschema:"bills being read right now"`
	Unclear    int             `json:"unclear" jsonschema:"movements on the account nobody has explained"`
	Gaps       []Gap           `json:"gaps" jsonschema:"what is missing before the first invoice may go out"`
	Todo       []Todo          `json:"todo" jsonschema:"what only a person can do or say, besides the prepared steps that wait for a yes: a transfer at the bank, a missing receipt"`
	Next       *Next           `json:"next,omitempty" jsonschema:"what to do when nothing waits for a yes: work nobody was billed for, or what helps when money will be missing"`
	Empty      bool            `json:"empty" jsonschema:"nothing has happened here yet"`
}

// Todo is something that waits for a person and is no card.
type Todo struct {
	Ref    string `json:"ref" jsonschema:"what it is about; it opens there"`
	Title  string `json:"title"`
	Why    string `json:"why"`
	Due    string `json:"due,omitempty"`
	Urgent bool   `json:"urgent,omitempty"`
}

// Heap is some papers and what they come to.
type Heap struct {
	Count int          `json:"count"`
	Sum   amount.Cents `json:"sum"`
}

const ahead = 60 // days the outlook goes

func (b *Books) todayOps() {
	op.Add(b.R, op.Op{Name: "getToday", Kind: op.Read, Title: text("Lage ansehen", "See how things stand"),
		About: "How the company stands: the balance so far and for the next 60 days with everything expected to come and go and its lowest point, what customers owe, what is overdue, what we have to pay, what could be billed, what to do next, and what waits for a person."},
		func(ctx context.Context, _ app.None) (Today, error) {
			b.freshAll(ctx)
			return b.today(ctx)
		})
}

func (b *Books) today(ctx context.Context) (Today, error) {
	v := Today{Past: []outlook.Point{}, Gaps: []Gap{}, Todo: []Todo{}}
	today := b.Today()
	c, err := b.companyView(ctx)
	if err != nil {
		return v, err
	}
	v.Gaps = c.Gaps
	if err := b.heaps(ctx, &v); err != nil {
		return v, err
	}
	if v.Known, err = b.past(ctx, &v); err != nil {
		return v, err
	}
	items, err := b.expected(ctx, c.Company, today)
	if err != nil {
		return v, err
	}
	v.Outlook = outlook.Look(today, v.Balance, ahead, items)
	if v.Outlook.Items == nil {
		v.Outlook.Items = []outlook.Item{}
	}
	// A first draft is only a look around: the welcome stays until the letterhead is complete.
	n, err := store.One[int](ctx, b.DB, `SELECT (SELECT count(*) FROM document WHERE state<>'draft')+(SELECT count(*) FROM expense)+(SELECT count(*) FROM entry)+(SELECT count(*) FROM worked)`)
	if err != nil {
		return v, err
	}
	drafts, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM document WHERE state='draft'`)
	v.Empty = n == 0 && (drafts == 0 || len(v.Gaps) > 0)
	v.Says = v.words().In(b.lang(ctx))
	if err != nil {
		return v, err
	}
	if v.Next, err = b.whatNext(ctx, &v); err != nil {
		return v, err
	}
	l, err := b.Waiting(ctx)
	for _, w := range l {
		v.Todo = append(v.Todo, Todo{w.Ref, w.Title, w.Why, w.Due, w.Urgent})
	}
	return v, err
}

func (b *Books) heaps(ctx context.Context, v *Today) error {
	today := b.Today().String()
	for _, x := range []struct {
		to  *Heap
		sql string
	}{
		{&v.Owed, `SELECT count(*) AS count, coalesce(sum(gross-paid),0) AS sum FROM document WHERE kind='invoice' AND state='open' AND ?<>''`},
		{&v.Late, `SELECT count(*) AS count, coalesce(sum(gross-paid),0) AS sum FROM document WHERE kind='invoice' AND state='open' AND due<?`},
		{&v.Offered, `SELECT count(*) AS count, coalesce(sum(net),0) AS sum FROM document WHERE kind='quote' AND state='sent' AND ?<>''`},
	} {
		h, err := store.One[Heap](ctx, b.DB, x.sql, today)
		if err != nil {
			return err
		}
		*x.to = h
	}
	l, err := b.payables(ctx, 0)
	if err != nil {
		return err
	}
	for _, p := range l {
		to := &v.ToPay
		if p.Sent {
			continue // the bank has it
		} else if p.Ready != "" {
			to = &v.Prepared
		}
		to.Count++
		to.Sum += p.Sum
	}
	ps, err := b.projects(ctx, `p.state='open' AND p.billing='hours'`)
	if err != nil {
		return err
	}
	for _, p := range ps {
		if p.OpenSum > 0 {
			v.Unbilled.Count++
			v.Unbilled.Sum += p.OpenSum
		}
	}
	n, err := store.One[struct {
		Drafts  int `json:"drafts"`
		Look    int `json:"look"`
		Reading int `json:"reading"`
		Unclear int `json:"unclear"`
	}](ctx, b.DB, `SELECT (SELECT count(*) FROM document WHERE state='draft') AS drafts, (SELECT count(*) FROM expense WHERE state='look' AND asked='') AS look, (SELECT count(*) FROM expense WHERE state='reading') AS reading,
		(SELECT count(*) FROM entry e LEFT JOIN lost_paper l ON l.entry=e.id WHERE e.state='open' AND l.id IS NULL) AS unclear`)
	v.Drafts, v.Look, v.Reading, v.Unclear = n.Drafts, n.Look, n.Reading, n.Unclear
	return err
}

// past works the balance back from the last statement, day by day.
func (b *Books) past(ctx context.Context, v *Today) (bool, error) {
	l, err := b.accounts(ctx)
	if err != nil {
		return false, err
	}
	known := false
	for _, a := range l {
		if a.BalanceDay == "" {
			continue
		}
		known = true
		v.Balance += a.Balance
		if v.BalanceDay == "" || a.BalanceDay < v.BalanceDay {
			v.BalanceDay = a.BalanceDay // as old as the oldest of them
		}
	}
	if !known {
		return false, nil
	}
	today := b.Today()
	from := today.Plus(-90)
	first, err := store.One[string](ctx, b.DB, `SELECT coalesce(min(day),'') FROM entry`)
	if err != nil {
		return true, err
	}
	if d, err := sales.ParseDay(first); err == nil && d.After(from.Time) {
		from = d
	}
	moved, err := store.All[struct {
		Day string       `json:"day"`
		Sum amount.Cents `json:"sum"`
	}](ctx, b.DB, `SELECT day, sum(sum) AS sum FROM entry WHERE day>=? GROUP BY day`, from.String())
	if err != nil {
		return true, err
	}
	on := map[string]amount.Cents{}
	for _, m := range moved {
		on[m.Day] = m.Sum
	}
	at := v.Balance
	for d := today; !d.Before(from.Time); d = d.Plus(-1) {
		v.Past = append(v.Past, outlook.Point{Day: d, Sum: at})
		at -= on[d.String()]
	}
	for i, j := 0, len(v.Past)-1; i < j; i, j = i+1, j-1 {
		v.Past[i], v.Past[j] = v.Past[j], v.Past[i]
	}
	return true, nil
}

// expected is all that will move on the account soon, as far as we know.
func (b *Books) expected(ctx context.Context, c Company, today sales.Day) ([]outlook.Item, error) {
	end := today.Plus(ahead)
	var out []outlook.Item
	habits, err := b.habits(ctx)
	if err != nil {
		return nil, err
	}
	docs, err := b.documents(ctx, `d.kind='invoice' AND d.state='open'`)
	if err != nil {
		return nil, err
	}
	there, err := b.arriving(ctx)
	if err != nil {
		return nil, err
	}
	for _, d := range docs {
		rest := d.Gross - d.Paid
		if rest -= min(rest, there[ref("document", d.ID)]); rest == 0 {
			continue
		}
		day, _ := sales.ParseDay(d.Due)
		if day.IsZero() {
			day, _ = sales.ParseDay(d.Day)
		}
		day = day.Plus(max(0, habits[d.Partner]))
		if day.Before(today.Time) {
			if day.Until(today) > 60 {
				continue // nobody should count on this money
			}
			day = today.Plus(7)
		}
		out = append(out, outlook.Item{Day: day, Sum: rest, Name: d.Name, Kind: "invoice", ID: ref("document", d.ID)})
	}
	bills, err := b.payables(ctx, 0)
	if err != nil {
		return nil, err
	}
	paying := map[string]bool{}
	for _, p := range bills {
		if p.Sum -= min(p.Sum, there[p.Ref]); p.Sum == 0 {
			continue
		}
		day, _ := sales.ParseDay(p.Due)
		if t, err := sales.ParseDay(p.Ready); err == nil && !t.IsZero() {
			day = t
		}
		if day.IsZero() {
			day = today.Plus(7)
		}
		paying[p.IBAN] = true
		if a := p.Accounts; a != nil {
			paying[a.Bill], paying[a.Contact] = true, true
		}
		out = append(out, outlook.Item{Day: day, Sum: -p.Sum, Name: p.Name, Kind: "bill", ID: p.Ref})
	}
	contracts, err := b.contracts(ctx, `c.state='on'`)
	if err != nil {
		return nil, err
	}
	for _, x := range contracts {
		p, err := b.partner(ctx, x.Partner)
		if err != nil {
			return nil, err
		}
		gross := b.fill(c, p, sales.Doc{Kind: sales.Invoice, Lines: x.Lines}).Totals().Gross
		from, _ := sales.ParseDay(x.Next)
		for i := 0; i < 6 && !from.IsZero() && !from.After(end.Time); i++ {
			next := outlook.Later(from, x.Months)
			made := from
			if !x.Ahead {
				made = next.Plus(-1)
			}
			if day := made.Plus(c.Terms.Days + max(0, habits[x.Partner])); !day.After(end.Time) && (x.Until == "" || from.String() <= x.Until) {
				out = append(out, outlook.Item{Day: day, Sum: gross, Name: x.Who, Kind: "contract", ID: ref("contract", x.ID)})
			}
			from = next
		}
	}
	entries, err := b.entries(ctx, `e.day>=?`, today.Plus(-400).String())
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	var list []bank.Entry
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		list = append(list, e.bank())
		// What customers pay comes with their invoices, what we owe with its bill, tax is worked out below.
		if len(e.Papers) > 0 && (e.Sum > 0 || paying[e.IBAN]) || (e.Purpose == "vat" || e.Purpose == "vat-ahead") && c.Tax.Every != "never" || strings.HasPrefix(e.Purpose, "transfer") {
			known[e.Key] = true
		}
	}
	out = append(out, outlook.Regular(list, today, end, func(e bank.Entry) bool { return known[e.ID] })...)
	tax, err := b.taxDue(ctx, c, today, end)
	return append(out, tax...), err
}

// arriving is what movements on the account probably pay, with only a yes missing: that money has moved
// already and is not expected again.
func (b *Books) arriving(ctx context.Context) (map[string]amount.Cents, error) {
	l, err := store.All[struct {
		Sum amount.Cents `json:"sum"`
		In  assignIn     `json:"input" db:"input,json"`
	}](ctx, b.DB, `SELECT abs(e.sum) AS sum, p.input FROM proposal p JOIN entry e ON p.ref='entry/'||e.id WHERE p.op='assignEntry' AND p.state IN ('open','later') AND e.state='open'`)
	out := map[string]amount.Cents{}
	for _, x := range l {
		for _, p := range x.In.Papers {
			part := p.Sum
			if part <= 0 || part > x.Sum {
				part = x.Sum
			}
			out[p.Ref] += part
			if len(x.In.Papers) > 1 && p.Sum <= 0 {
				continue // several at once: each is paid in full, or nobody would have suggested it
			}
			x.Sum -= part
		}
	}
	return out, err
}

// taxDue is the VAT that will move, on the day of each return, and the special advance. What is reported and
// has to be transferred stands among what we have to pay already.
func (b *Books) taxDue(ctx context.Context, c Company, today, end sales.Day) ([]outlook.Item, error) {
	if c.taxStep() == 0 {
		return nil, nil
	}
	var periods []taxPeriod
	soon := func(p taxPeriod) bool { due := c.taxDay(p); return due.After(today.Time) && !due.After(end.Time) }
	for p := c.taxPeriod(outlook.Later(today, -5)); !p.From.After(today.Time); p = c.taxPeriod(p.To.Plus(1)) {
		if soon(p) && !c.on(p.To).Tax.Small {
			periods = append(periods, p)
		}
	}
	for _, y := range []int{today.Year(), end.Year()} {
		if p := aheadOf(y); c.paysAhead(y) && soon(p) && (len(periods) == 0 || periods[len(periods)-1].Key != p.Key) {
			periods = append(periods, p)
		}
	}
	if len(periods) == 0 {
		return nil, nil
	}
	sent, _, err := b.taxReported(ctx)
	if err != nil {
		return nil, err
	}
	office, err := b.taxOffice(ctx, c)
	if err != nil {
		return nil, err
	}
	var out []outlook.Item
	for _, p := range periods {
		var sum amount.Cents
		if i := slices.IndexFunc(sent, func(r reported) bool { return r.Period == p.Key }); i >= 0 {
			if sum = sent[i].rest(); sum > 0 && !office.Debit {
				continue
			}
		} else if p.Ahead {
			v, err := b.aheadView(ctx, c, p, before{})
			if err != nil {
				return nil, err
			}
			sum = v.Due
		} else {
			list, err := b.inReturn(ctx, c.on(p.To), p)
			if err != nil {
				return nil, err
			}
			_, sum = vat.Fill(amountsOf(list), "de")
		}
		if sum != 0 {
			out = append(out, outlook.Item{Day: c.taxDay(p), Sum: -sum, Name: p.about(b.lang(ctx)), Kind: "tax"})
		}
	}
	return out, nil
}

// words says how things stand, the way a colleague would who has the books in front of them.
func (v Today) words() words.T {
	if v.Empty {
		return text("Hier ist noch nichts, und das ist in Ordnung. Gib mir eine Rechnung, die du bekommen hast, oder sag mir, was du jemandem berechnen willst.",
			"There is nothing here yet, and that is fine. Hand me a bill you got, or tell me what you want to charge someone for.")
	}
	var out words.T
	say := func(t words.T) {
		if out.De != "" {
			out.De, out.En = out.De+" ", out.En+" "
		}
		out.De, out.En = out.De+t.De, out.En+t.En
	}
	round := func(c amount.Cents, l string) string { return euros(c).In(l) }
	low := v.Outlook.Low
	if v.Known {
		switch {
		case low.Sum < 0 && v.Owed.Sum > 0:
			say(text(fmt.Sprintf("Am %s wird es eng auf dem Konto. Dann fehlen etwa %s. Kunden schulden uns noch %s.", dayOnly(low.Day, "de"), round(-low.Sum, "de"), round(v.Owed.Sum, "de")),
				fmt.Sprintf("It gets tight on %s. About %s will be missing on the account. Customers still owe us %s.", dayOnly(low.Day, "en"), round(-low.Sum, "en"), round(v.Owed.Sum, "en"))))
		case low.Sum < 0:
			say(text(fmt.Sprintf("Am %s wird es eng auf dem Konto. Dann fehlen etwa %s.", dayOnly(low.Day, "de"), round(-low.Sum, "de")),
				fmt.Sprintf("It gets tight on %s. About %s will be missing on the account.", dayOnly(low.Day, "en"), round(-low.Sum, "en"))))
		case low.Sum < v.Balance*9/10:
			say(text(fmt.Sprintf("Das Geld reicht. In den nächsten zwei Monaten werden es nie weniger als etwa %s.", round(low.Sum, "de")),
				fmt.Sprintf("The money lasts. It will not drop below about %s in the next two months.", round(low.Sum, "en"))))
		default:
			say(text("Auf dem Konto sieht es gut aus. In den nächsten zwei Monaten wird es eher mehr.", "The account looks good. It is more likely to grow over the next two months."))
		}
	}
	switch {
	case v.Late.Count == 1:
		say(text(fmt.Sprintf("Eine Rechnung über %s ist überfällig.", round(v.Late.Sum, "de")), fmt.Sprintf("One invoice for %s is overdue.", round(v.Late.Sum, "en"))))
	case v.Late.Count > 1:
		say(text(fmt.Sprintf("%d Rechnungen sind überfällig, zusammen %s.", v.Late.Count, round(v.Late.Sum, "de")), fmt.Sprintf("%d invoices are overdue, %s together.", v.Late.Count, round(v.Late.Sum, "en"))))
	case v.Owed.Count > 0:
		say(text("Niemand ist mit einer Zahlung zu spät.", "Nobody is late with a payment."))
	}
	if out.De == "" {
		switch {
		case v.Drafts == 1:
			say(text("Ein Entwurf ist noch nicht verschickt.", "One draft has not been sent yet."))
		case v.Drafts > 1:
			say(text(fmt.Sprintf("%d Entwürfe sind noch nicht verschickt.", v.Drafts), fmt.Sprintf("%d drafts have not been sent yet.", v.Drafts)))
		default:
			say(text("Wie viel Geld da ist, weiß ich noch nicht.", "I do not know yet how much money there is."))
		}
		say(text("Gib mir einen Kontoauszug, dann sage ich dir, ob es reicht.", "Give me a bank statement, and I tell you whether it lasts."))
	}
	return out
}
