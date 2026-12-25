package books

import (
	"context"
	"slices"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// What a small business may take in and stay one (§ 19 UStG): with more than smallYear in a year it is none
// from the next January, with more than smallTop none from the very sale that brings it there. In its first
// year smallYear works like smallTop. What counts is the money that came in, without tax.
const (
	smallYear amount.Cents = 25_000_00
	smallTop  amount.Cents = 100_000_00
)

// forSale is the company as it stands when what a paper is about is done: that decides about its VAT, not the
// day it is written. A quote without days counts by the last one it is good for, the work comes after that.
func (b *Books) forSale(c Company, d sales.Doc) Company {
	written := d.Date
	if written.IsZero() {
		written = b.Today()
	}
	switch {
	case !d.To.IsZero():
		return c.on(d.To)
	case !d.From.IsZero():
		return c.on(d.From)
	case d.Kind != sales.Quote:
		return c.on(written)
	case !d.Due.IsZero():
		return c.on(d.Due)
	}
	return c.on(written.Plus(c.QuoteDays))
}

// SmallView is how a small business stands to its limits in a year.
type SmallView struct {
	Year  int          `json:"year"`
	Came  amount.Cents `json:"came" jsonschema:"what customers paid in this year, without tax; this is what the limits are about"`
	Open  amount.Cents `json:"open" jsonschema:"what is billed and not paid yet: it counts once it comes in"`
	Limit amount.Cents `json:"limit" jsonschema:"above it the company adds VAT from the next January on; in its very first year at once"`
	Top   amount.Cents `json:"top" jsonschema:"above it VAT is due at once, with the very invoice that brings it there"`
	// Since says that the year began before our books.
	Since string `json:"since,omitempty" jsonschema:"the books here begin on this day of the year; missing: the year is here whole"`
	// Earlier is what someone said about the time before.
	Earlier *amount.Cents `json:"earlier,omitempty" jsonschema:"what came in before since, counted in came; missing with a since: nobody said it yet, so ask and set it with updateCompany (tax.earlier)"`
	Until   string        `json:"until,omitempty" jsonschema:"the last day as a small business, when that is settled"`
	Passed  string        `json:"passed,omitempty" jsonschema:"the day the money went over the limit"`
	Over    string        `json:"over,omitempty" jsonschema:"the invoice whose money went over the top"`
	Says    string        `json:"says" jsonschema:"where this leaves the company"`

	past int64 // the invoice whose money went over the limit
	over int64
	day  string // when that one was paid
}

func (b *Books) smallView(ctx context.Context, c Company, year int) (SmallView, error) {
	v := SmallView{Year: year, Limit: smallYear, Top: smallTop, Until: c.Tax.Until}
	from, to := yearSpan(year)
	came, err := store.All[struct {
		Document int64        `json:"document"`
		Day      string       `json:"day"`
		Sum      amount.Cents `json:"sum"`
		Net      amount.Cents `json:"net"`
		Doc      sales.Doc    `json:"doc" db:"doc,json"`
	}](ctx, b.DB, `SELECT y.document, y.day, y.sum, d.doc FROM payment y JOIN document d ON d.id=y.document WHERE d.gross<>0 AND y.day BETWEEN ? AND ? ORDER BY y.day, y.id`, from, to)
	if err != nil {
		return v, err
	}
	first, err := b.firstDay(ctx)
	if err != nil {
		return v, err
	}
	if !first.IsZero() && first.Year() == year && first.After(sales.On(year, time.January, 31).Time) {
		v.Since = first.String()
	}
	if e := c.Tax.Earlier; e.Year == year {
		v.Earlier, v.Came = &e.Sum, e.Sum
	}
	for _, p := range came {
		p.Net = smallNet(p.Doc, p.Sum)
		if v.Came += p.Net; v.Came <= smallYear {
			v.past, v.Passed = 0, ""
		} else if v.past == 0 {
			v.past, v.Passed = p.Document, p.Day
		}
		if v.Came <= smallTop {
			v.over, v.day = 0, "" // under it, or under it again because money went back
		} else if v.over == 0 {
			v.over, v.day = p.Document, p.Day
		}
	}
	if v.over != 0 {
		v.Over = ref("document", v.over)
	}
	open, err := store.All[struct {
		Rest amount.Cents `json:"rest"`
		Doc  sales.Doc    `json:"doc" db:"doc,json"`
	}](ctx, b.DB, `SELECT gross-paid AS rest, doc FROM document WHERE kind='invoice' AND state='open' AND day<=?`, to)
	if err != nil {
		return v, err
	}
	for _, d := range open {
		v.Open += smallNet(d.Doc, d.Rest)
	}
	v.Says = v.words().In(b.lang(ctx))
	return v, nil
}

// smallNet is what of a payment counts for the limits: without tax, and without what is taxed in another
// country or free of tax by its nature, such as teaching, healing and letting (§ 19 Abs. 2 UStG). Money that goes
// back counts down.
func smallNet(d sales.Doc, sum amount.Cents) (net amount.Cents) {
	if _, gross := d.Totals().Own(); gross < 0 {
		sum = -sum
	} else if gross == 0 {
		return 0
	}
	for _, g := range partly(sum, d.Own()) {
		switch g.Vat {
		case vat.EUService, vat.Abroad, vat.Exempt:
		default:
			net += g.Net
		}
	}
	return net
}

func (v SmallView) words() words.T {
	next := itoa(v.Year + 1)
	limit := text(whole(v.Limit, "de"), whole(v.Limit, "en"))
	switch {
	case v.Until != "":
		last, _ := sales.ParseDay(v.Until)
		return text("Bis zum "+last.Long("de")+" seid ihr Kleinunternehmer. Was ihr danach leistet, berechnet ihr mit Umsatzsteuer.", "Up to "+last.Text("en")+" you are a small business. What you do after that is billed with VAT.")
	case v.over != 0:
		return text("Das sind mehr als "+whole(v.Top, "de")+". Schon die Rechnung, die euch darüber gebracht hat, braucht Umsatzsteuer.", "That is more than "+whole(v.Top, "en")+". The very invoice that brought you there needs VAT.")
	case v.Came > v.Limit:
		return text("Das sind mehr als "+limit.De+". Deshalb kommt ab dem 1. Januar "+next+" Umsatzsteuer auf eure Rechnungen.", "That is more than "+limit.En+". So your invoices carry VAT from 1 January "+next+" on.")
	case v.Came+v.Open > v.Limit:
		return text("Kommt alles Offene noch dieses Jahr herein, sind es mehr als "+limit.De+". Dann braucht ihr ab dem 1. Januar "+next+" Umsatzsteuer auf euren Rechnungen.", "If all that is open still comes in this year, it is more than "+limit.En+". Then your invoices need VAT from 1 January "+next+" on.")
	}
	left := v.Limit - v.Came - v.Open
	return text("Bis "+limit.De+" sind es noch "+whole(left, "de")+". Bleibt ihr darunter, geht es auch "+next+" ohne Umsatzsteuer weiter.", whole(left, "en")+" are left up to "+limit.En+". If you stay below, you go on without VAT in "+next+" as well.")
}

type leaveSmall struct {
	From string `json:"from" jsonschema:"the first day with VAT, such as 2027-01-01: 1 January after a year with more than 25,000 euros; the day of the payment that went over 100,000 euros; in the very first year of a business the day of the one that went over 25,000"`
}

// LeftSmall is what changes with the VAT.
type LeftSmall struct {
	Until string  `json:"until" jsonschema:"the last day without VAT"`
	Again []int64 `json:"again" jsonschema:"invoices that went out without VAT though they need it: for each one the correction is on the stack"`
}

func (b *Books) smallOps() {
	op.Add(b.R, op.Op{Name: "getSmallBusiness", Kind: op.Read, Rare: true, Title: text("Grenzen für Kleinunternehmer ansehen", "See the limits of a small business"),
		About: "For a small business without VAT (Kleinunternehmer, § 19 UStG): what came in this year, how far it is to the limits of 25,000 and 100,000 euros and what follows from it. Answers whether they may stay one and from when their invoices need VAT."},
		func(ctx context.Context, in struct {
			Year int `json:"year,omitempty" jsonschema:"left out: this year"`
		}) (SmallView, error) {
			if in.Year == 0 {
				in.Year = b.Today().Year()
			}
			if in.Year < 1990 || in.Year > b.Today().Year()+1 {
				return SmallView{}, badYear()
			}
			c, err := b.company(ctx)
			if err != nil {
				return SmallView{}, err
			}
			return b.smallView(ctx, c, in.Year)
		})
	op.Add(b.R, op.Op{Name: "leaveSmallBusiness", Kind: op.Write, Rare: true, Title: text("Umsatzsteuer ab einem festen Tag", "VAT from a day on"), Does: text("Umsatzsteuer ab einem festen Tag berechnen", "Charge VAT from a day on"),
		About: "A small business starts to add VAT from a day on, also one that is still to come. Until then everything stays. After that new invoices, quotes and contracts carry VAT by the day the work is done, and the company reports it every quarter. Invoices that went out without it though they need it are put on the stack to be written again. Look at getSmallBusiness for the right day first."},
		edit(b, b.leaveSmall))
}

func (b *Books) leaveSmall(ctx context.Context, in leaveSmall) (LeftSmall, error) {
	out := LeftSmall{Again: []int64{}}
	from, err := sales.ParseDay(in.From)
	if err != nil || from.IsZero() {
		return out, fault.Bad("Ab wann soll Umsatzsteuer dazukommen? | Mir fehlt der erste Tag. | Nach einem Jahr mit mehr als 25.000 € ist es der 1. Januar.", "From when on shall VAT be added? | I am missing the first day. | After a year with more than 25,000 euros it is 1 January.")
	}
	today := b.Today()
	if from.Before(sales.On(today.Year()-1, time.January, 1).Time) || from.After(sales.On(today.Year()+1, time.December, 31).Time) {
		return out, fault.Bad("Dieser Tag liegt zu weit weg. | Ich kann bis zum Anfang des letzten Jahres zurück und bis zum Ende des nächsten voraus. | Sieh ihn noch einmal durch.", "This day is too far away. | I can go back to the start of last year and ahead to the end of next year. | Look it over once more.")
	}
	c, err := b.company(ctx)
	if err != nil {
		return out, err
	}
	if !c.Tax.Small && c.Tax.Until == "" {
		return out, fault.New(409, "not-small", "Ihr berechnet schon Umsatzsteuer. | Als Kleinunternehmer seid ihr hier nicht eingetragen. | Es ist nichts zu tun.", "You already charge VAT. | You are not entered as a small business here. | There is nothing to do.")
	}
	out.Until = from.Plus(-1).String()
	err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		if _, err := b.changeCompany(ctx, Patch[Company]{raw: map[string]any{"tax": map[string]any{"until": out.Until}}}); err != nil {
			return err
		}
		if err := b.dropAll(ctx, "small"); err != nil {
			return err
		}
		out.Again, err = b.untaxed(ctx, from)
		return err
	})
	return out, err
}

// untaxed puts on the stack what went out without VAT though the work was done after a company was a small
// business. An issued invoice never changes, so each is taken back and written again.
func (b *Books) untaxed(ctx context.Context, from sales.Day) ([]int64, error) {
	out := []int64{}
	c, err := b.company(ctx)
	if err != nil {
		return out, err
	}
	v, err := b.smallView(ctx, c, from.Year())
	if err != nil {
		return out, err
	}
	// The very sale that went over the limit needs the tax already.
	first := int64(0)
	switch from.String() {
	case v.day:
		first = v.over
	case v.Passed:
		first = v.past
	}
	l, err := store.All[Document](ctx, b.DB, documentCols+`WHERE kind='invoice' AND issued_at<>'' AND brought=0 AND merged IS NULL AND state IN ('open','paid') AND (`+workedOn+`>=? OR id=?) ORDER BY day, id`, from.String(), first)
	if err != nil {
		return out, err
	}
	for _, d := range l {
		done := d.Doc.To
		if done.IsZero() {
			done = d.Doc.From
		}
		if done.IsZero() {
			done = d.Doc.Date
		}
		if done.Before(from.Time) && d.ID != first || !slices.ContainsFunc(d.Doc.Lines, func(l sales.Line) bool { return l.Vat == vat.SmallTrade }) {
			continue
		}
		out = append(out, d.ID)
		title := text(b.nameIn(d, "de")+" mit Umsatzsteuer neu schreiben", "Write "+b.nameIn(d, "en")+" again with VAT")
		why := text("Sie ging ohne Umsatzsteuer hinaus, gehört aber schon in die Zeit danach. Ich storniere sie und lege einen neuen Entwurf an. Den siehst du dir an, bevor er zum Kunden geht.", "It went out without VAT, but it belongs to the time after that. I cancel it and write a new draft. You look at that before it goes to the customer.")
		if err := b.propose(ctx, desk.Proposal{Op: "cancelInvoice", Kind: "untaxed", Ref: ref("document", d.ID), Rank: 65}, cancelIn{ID: d.ID, Again: true, Taxed: true}, title, why,
			text("Ihr schuldet dem Finanzamt die Steuer trotzdem und zahlt sie selbst.", "You still owe the tax office the VAT and pay it yourselves.")); err != nil {
			return out, err
		}
	}
	return out, nil
}

// watchSmall says in time when a small business is none any more: people find out from the tax office
// otherwise, a year later, and pay the tax out of their own pocket.
func (b *Books) watchSmall(ctx context.Context) error {
	c, err := b.company(ctx)
	if err != nil {
		return err
	}
	if !c.Tax.Small {
		return b.dropAll(ctx, "small")
	}
	today := b.Today()
	now, err := b.smallView(ctx, c, today.Year())
	if err != nil {
		return err
	}
	last, err := b.smallView(ctx, c, today.Year()-1)
	if err != nil {
		return err
	}
	ask := func(about string, rank int, from sales.Day, title, why words.T) error {
		return b.propose(ctx, desk.Proposal{Op: "leaveSmallBusiness", Kind: "small", Ref: "small/" + about, Rank: rank}, leaveSmall{From: from.String()}, title, why,
			text("Auf euren Rechnungen fehlt die Steuer. Das Finanzamt will sie trotzdem, und ihr zahlt sie selbst.", "The tax is missing on your invoices. The tax office wants it all the same, and you pay it yourselves."))
	}
	year := itoa(today.Year())
	switch {
	case now.over != 0:
		d, err := b.document(ctx, now.over)
		if err != nil {
			return err
		}
		from, _ := sales.ParseDay(now.day)
		return ask(year+"/top", 75, from, text("Ab sofort Umsatzsteuer berechnen?", "Charge VAT from now on?"),
			text("Mit der Zahlung zu "+b.nameIn(d, "de")+" habt ihr "+year+" mehr als "+whole(smallTop, "de")+" eingenommen. Damit seid ihr seit dem "+from.Long("de")+" keine Kleinunternehmer mehr.", "With the payment for "+b.nameIn(d, "en")+" you have taken in more than "+whole(smallTop, "en")+" in "+year+". So you are no small business any more since "+from.Text("en")+"."))
	case c.Tax.Until != "":
		return b.dropAll(ctx, "small")
	case last.Came > smallYear:
		return ask(year+"/now", 75, sales.On(today.Year(), time.January, 1), text("Seit dem 1. Januar braucht ihr Umsatzsteuer", "You need VAT since 1 January"),
			text("Ihr habt "+itoa(last.Year)+" "+whole(last.Came, "de")+" eingenommen, und ab "+whole(smallYear, "de")+" ist man im nächsten Jahr kein Kleinunternehmer mehr.", "You took in "+whole(last.Came, "en")+" in "+itoa(last.Year)+", and above "+whole(smallYear, "en")+" one is no small business any more in the next year."))
	case now.Came > smallYear:
		next := itoa(today.Year() + 1)
		return ask(next, 50, sales.On(today.Year()+1, time.January, 1), text("Bald braucht ihr Umsatzsteuer", "You will need VAT soon"),
			text("Ihr habt "+year+" schon mehr als "+whole(smallYear, "de")+" eingenommen, Glückwunsch! Im nächsten Jahr seid ihr damit keine Kleinunternehmer mehr. Bis dahin bleibt alles, wie es ist, danach rechne ich die Steuer von selbst dazu.", "You have taken in more than "+whole(smallYear, "en")+" in "+year+", congratulations! That makes you no small business any more next year. Until then everything stays as it is, after that I add the tax by myself."))
	}
	return b.dropAll(ctx, "small")
}
