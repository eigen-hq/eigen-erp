package books

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
)

// "Write Weber an invoice for 480 euros and send it": a sum and a customer, and it is meant to go. The law
// wants more on the paper: the day of the work, what it was, the tax. Asking for each of them makes work
// of one sentence. So what nobody said is assumed by a rule, and the card that takes the yes shows it and
// lets it be changed there.
const (
	assumedWhen  = "when"  // the work was done today
	assumedWhat  = "what"  // it was for the project that runs, or the same as last time
	assumedVague = "vague" // nothing says what it was for
	assumedLast  = "last"  // what was done and its price are those of their last invoice
	assumedNet   = "net"   // tax goes on top of the sum
	assumedGross = "gross" // tax is in the sum
)

// assume fills in what an agent was not told. People who write a paper themselves see what is still empty.
func (b *Books) assume(ctx context.Context, in *Draft) error {
	if !byAI(ctx) {
		return nil
	}
	if in.Kind != sales.Quote && in.Step != sales.Part && in.From.IsZero() {
		if in.From = in.To; in.From.IsZero() {
			in.From = b.Today()
			in.assumed = append(in.assumed, assumedWhen)
		}
	}
	if in.Sum <= 0 || len(in.Lines) > 1 {
		return nil
	}
	if len(in.Lines) == 0 {
		in.Lines = []sales.Line{{}}
	}
	l := &in.Lines[0]
	if l.Title = cmp.Or(strings.TrimSpace(l.Title), strings.TrimSpace(in.Title)); l.Title != "" {
		return nil
	}
	title, said, err := b.whatFor(ctx, *in)
	if err != nil {
		return err
	}
	switch {
	case title == "":
		c, p, err := b.sides(ctx, in.Partner)
		if err != nil {
			return err
		}
		title = text("Leistung nach Absprache", "Work as agreed").In(b.fill(c, p, sales.Doc{Lang: in.Lang}).Lang)
		in.assumed = append(in.assumed, assumedVague)
	case !said:
		in.assumed = append(in.assumed, assumedWhat)
	}
	l.Title = title
	return nil
}

// begin fills in what a new invoice most likely says, so that whoever writes it starts with what is theirs to
// know: the work was done today, and it is what this customer was billed for last time, at the price they
// know. How much of it stays open, because that is what differs. It stands on the paper, to be changed there.
func (b *Books) begin(ctx context.Context, in *Draft) error {
	if in.Kind == sales.Quote || in.Step != "" || in.Project != 0 || in.Sum > 0 || len(in.Lines) > 1 {
		return nil
	}
	if len(in.Lines) == 0 {
		if byAI(ctx) { // it says what it knows with the next call
			return nil
		}
		if in.From.IsZero() && in.To.IsZero() {
			in.From = b.Today()
			in.assumed = append(in.assumed, assumedWhen)
		}
		in.Lines = []sales.Line{{}}
		defer func() {
			if in.Lines[0].Title == "" {
				in.Lines = nil
			}
		}()
	}
	// "Twelve hours for Weber": the line is there, and what it was and costs is as always.
	l, partner := &in.Lines[0], in.Partner
	if l.Title != "" || l.Price != 0 {
		return nil
	}
	if partner == 0 && in.Customer.Name != "" {
		p, _, err := b.sameOrNew(ctx, PartnerInfo{Party: in.Customer})
		if err != nil {
			return err
		}
		partner = p.ID
	}
	last, ok, err := b.lastTo(ctx, partner)
	if err != nil || !ok || l.Unit != "" && l.Unit != last.Line.Unit {
		return err
	}
	qty, tax := l.Qty, l.Vat // what was said stays
	if *l = last.Line; qty == 0 && l.Unit == "flat" {
		qty = amount.One
	}
	l.Qty, l.Vat = qty, cmp.Or(tax, l.Vat)
	in.assumed = append(in.assumed, assumedLast)
	return nil
}

// beginAgain does it for a draft that goes to somebody else now: what stood there from the last invoice to the
// one before goes, with their price. How much it is stays.
func (b *Books) beginAgain(ctx context.Context, d Document, in *Draft) error {
	if d.Quote != 0 || d.Contract != 0 || d.Replaces != 0 {
		return nil
	}
	if slices.Contains(d.Assumed, assumedLast) && len(d.Doc.Lines) > 0 && len(in.Lines) > 0 && in.Lines[0].Title == d.Doc.Lines[0].Title && in.Lines[0].Price == d.Doc.Lines[0].Price {
		more := in.Lines[1:]
		in.Lines = []sales.Line{{Qty: in.Lines[0].Qty, Unit: in.Lines[0].Unit}}
		if err := b.begin(ctx, in); err != nil {
			return err
		}
		if in.Lines[0].Title == "" {
			in.Lines = nil
		}
		in.Lines = append(in.Lines, more...)
	}
	if len(in.Lines) > 0 {
		return nil
	}
	return b.begin(ctx, in)
}

// Like is the invoice a draft took its line from.
type Like struct {
	ID     int64      `json:"id"`
	Number string     `json:"number"`
	Day    string     `json:"day"`
	Line   sales.Line `json:"-" db:"line,json"`
}

// lastTo is the last invoice to a customer, when it was about one thing. Where it was about several, nobody
// knows which of them it is this time; the price list has them. The price is what they pay today: a new one on
// the list counts more than an old invoice.
func (b *Books) lastTo(ctx context.Context, partner int64) (Like, bool, error) {
	l, err := store.All[Like](ctx, b.DB, `SELECT id, number, day, line FROM (
		SELECT d.id, d.number, d.day, d.doc->'$.lines[0]' AS line, json_array_length(d.doc,'$.lines') AS n FROM document d
		WHERE d.partner=? AND d.kind='invoice' AND d.issued_at<>'' AND d.step='' AND d.brought=0 AND d.state<>'cancelled' AND NOT EXISTS (SELECT 1 FROM worked w WHERE w.document=d.id)
		ORDER BY d.day DESC, d.id DESC LIMIT 1) WHERE n=1`, partner)
	if err != nil || len(l) == 0 || l[0].Line.Title == "" || l[0].Line.Price <= 0 || l[0].Line.Bill != 0 {
		return Like{}, false, err
	}
	x := &l[0].Line
	// The words below were about that time, and so was the tax: today's follows from who buys and who sells.
	x.Unit, x.Text, x.Vat = sales.UnitOf(x.Unit).Key, "", ""
	list, err := b.prices(ctx, partner)
	if err != nil {
		return Like{}, false, err
	}
	for _, p := range list {
		if priceName(p.Title, p.Unit) == priceName(x.Title, x.Unit) {
			x.Price, x.Vat = cmp.Or(p.Theirs, p.Price), p.Vat
		}
	}
	return l[0], true, nil
}

// whatFor finds what a sum is likely for: the project they named, the only one that runs for this customer,
// or what the last invoice to them was about.
func (b *Books) whatFor(ctx context.Context, in Draft) (title string, said bool, err error) {
	if in.Project != 0 {
		x, err := b.project(ctx, in.Project)
		return x.Name, true, err
	}
	if in.Partner == 0 {
		return "", false, nil
	}
	runs, err := store.All[string](ctx, b.DB, `SELECT name FROM project WHERE partner=? AND state='open' LIMIT 2`, in.Partner)
	if err != nil || len(runs) == 1 {
		return strings.Join(runs, ""), false, err
	}
	last, err := store.All[string](ctx, b.DB, `SELECT coalesce(json_extract(doc,'$.lines[0].title'),'') FROM document WHERE partner=? AND kind=? AND number<>'' AND step='' ORDER BY day DESC, id DESC LIMIT 1`, in.Partner, sales.Invoice)
	return strings.Join(last, ""), false, err
}

// sides are the two a paper is between; without a customer yet, a nameless one.
func (b *Books) sides(ctx context.Context, partner int64) (c Company, p Partner, err error) {
	if c, err = b.company(ctx); err == nil && partner != 0 {
		p, err = b.partner(ctx, partner)
	}
	return c, p, err
}

// taxOn is the rate that goes on a line.
func (b *Books) taxOn(c Company, p Partner, d sales.Doc, l sales.Line) amount.Rate {
	if l.Vat == "" {
		l.Vat = b.auto(b.forSale(c, d), p, l)
	}
	t, _ := vat.Of(l.Vat)
	return t.Rate
}

// allOf makes one sum the price of the one thing on a paper. A person is told prices with tax in them, a
// company without, unless somebody said how it is meant.
func (b *Books) allOf(c Company, p Partner, d *sales.Doc, in Draft) error {
	if in.Sum <= 0 {
		return nil
	}
	if len(d.Lines) > 1 {
		return fault.Bad("Eine Summe für alles passt nur zu einer Zeile. | Auf diesem Papier stehen mehrere, und wie sie sich verteilt, weiß ich nicht. | Nenn den Preis je Zeile.", "One sum for all of it fits only one line. | There are several on this paper, and I do not know how to spread it. | Give the price of each line.")
	}
	if len(d.Lines) == 0 {
		d.Lines = []sales.Line{{Title: d.Title}}
	}
	l := &d.Lines[0]
	if l.Vat == "" {
		l.Vat = b.auto(b.forSale(c, *d), p, *l) // a thing counts as goods by its unit, which may go below
	}
	price := in.Sum
	if b.inSum(p, in) {
		price = without(in.Sum, b.taxOn(c, p, *d, *l))
	}
	l.Discount, l.Optional = 0, false // the sum is what it comes to
	if l.Qty > 0 && l.Qty != amount.One {
		// Twelve hours for 480 euros are 40 each. Where it does not come out even, the hours are named and the sum holds.
		each := amount.Cents(amount.MulDiv(int64(price), int64(amount.One), int64(l.Qty)))
		if l.Price = each; l.Net() == price {
			return nil
		}
		if l.Text == "" {
			l.Text = amountOf(*l, cmp.Or(d.Lang, p.Lang, "de"))
		}
	}
	if l.Qty != amount.One || l.Unit == "" {
		l.Unit = "flat"
	}
	l.Qty, l.Price = amount.One, price
	return nil
}

// inSum says whether tax is in the sum they named.
func (b *Books) inSum(p Partner, in Draft) bool {
	return in.SumIs == assumedGross || in.SumIs == "" && p.Private
}

// without takes the tax out of a sum. Not every sum can be met to the cent; then it is one cent less.
func without(sum amount.Cents, r amount.Rate) amount.Cents {
	all := amount.Cents(10000 + int64(r))
	n := (sum*10000 + all/2) / all
	for with(n, r) > sum {
		n--
	}
	return n
}

func with(net amount.Cents, r amount.Rate) amount.Cents {
	return net + (net*amount.Cents(r)+5000)/10000
}

// assumedNow is what counts as assumed after a draft was saved: what somebody changed is assumed no more,
// and a sum an agent passes on without a word about the tax is assumed again.
func (b *Books) assumedNow(ctx context.Context, c Company, p Partner, d, was sales.Doc, now Document, in Draft) ([]string, amount.Cents) {
	first := func(d sales.Doc) sales.Line {
		if len(d.Lines) == 0 {
			return sales.Line{}
		}
		return d.Lines[0]
	}
	other := first(was).Price != first(d).Price || first(was).Qty != first(d).Qty || len(d.Lines) > 1
	a := append([]string{}, in.assumed...)
	for _, x := range now.Assumed {
		var gone bool
		switch x {
		case assumedWhen:
			gone = was.From != d.From || was.To != d.To
		case assumedWhat, assumedVague:
			gone = first(was).Title != first(d).Title
		case assumedLast:
			gone = first(was).Title != first(d).Title || first(was).Price != first(d).Price
		default:
			gone = other || in.Sum > 0
		}
		if !gone && !slices.Contains(a, x) {
			a = append(a, x)
		}
	}
	if in.Sum <= 0 {
		if other {
			return a, 0
		}
		return a, now.Said
	}
	if byAI(ctx) && (in.SumIs == "" || in.untaxed) && b.taxOn(c, p, d, first(d)) > 0 {
		if b.inSum(p, in) {
			a = append(a, assumedGross)
		} else {
			a = append(a, assumedNet)
		}
	}
	return a, in.Sum
}

// guessed is what the card offers to be put right: all that was assumed since the draft began, as long as it is
// still a question. Whoever said "tax is in it" by a slip finds the way back, also tomorrow.
func guessed(before, now []string, d sales.Doc, said amount.Cents) []string {
	out := []string{}
	for _, x := range append(slices.Clone(before), now...) {
		if x == assumedLast { // the card asks what it was; the price stands on the paper beside it
			x = assumedWhat
		}
		switch {
		case slices.Contains(out, x),
			x == assumedWhen && d.From.IsZero(),
			(x == assumedWhat || x == assumedVague) && (len(d.Lines) != 1 || slices.Contains(out, assumedWhat) || slices.Contains(out, assumedVague)),
			(x == assumedNet || x == assumedGross) && (said <= 0 || slices.Contains(out, assumedNet) || slices.Contains(out, assumedGross)):
		default:
			out = append(out, x)
		}
	}
	return out
}

// assumes says it where a yes is given in words.
func (d Document) assumes(l string) string {
	if d.State != draft {
		return ""
	}
	cent := ""
	if d.Said-d.Gross == 1 {
		cent = "\n\n" + text("Genau "+d.Said.Text(l, "EUR")+" gehen mit der Umsatzsteuer nicht auf, es ist ein Cent weniger.", "With VAT it cannot come to exactly "+d.Said.Text(l, "EUR")+", it is one cent less.").In(l)
	}
	if len(d.Assumed) == 0 {
		return cent
	}
	var out []string
	for _, a := range d.Assumed {
		switch a {
		case assumedWhen:
			out = append(out, text("Geleistet am "+d.Doc.From.Text(l)+".", "Done on "+d.Doc.From.Text(l)+".").In(l))
		case assumedVague:
			out = append(out, text("Wofür es war, steht nur als „"+d.Doc.Lines[0].Title+"“ darauf; besser ist, was ihr gemacht habt.", "What it was for only says \""+d.Doc.Lines[0].Title+"\"; better is what you did.").In(l))
		case assumedWhat:
			out = append(out, text("Wofür: "+d.Doc.Lines[0].Title+".", "What for: "+d.Doc.Lines[0].Title+".").In(l))
		case assumedLast:
			x, less := d.Doc.Lines[0], text("", "")
			if x.Discount != 0 {
				less = text(" abzüglich Rabatt", " less a discount")
			}
			out = append(out, text(x.Title+" zu "+x.Price.Text(l, "EUR")+less.De+", wie auf der letzten Rechnung.", x.Title+" at "+x.Price.Text(l, "EUR")+less.En+", as on the last invoice.").In(l))
		case assumedNet, assumedGross:
			t := d.Doc.Totals()
			out = append(out, text(t.Net.Text(l, "EUR")+" ohne Umsatzsteuer, "+t.Gross.Text(l, "EUR")+" mit ihr.", t.Net.Text(l, "EUR")+" without VAT, "+t.Gross.Text(l, "EUR")+" with it.").In(l))
		}
	}
	return "\n\n" + text("Das hat niemand gesagt, ich habe es angenommen: ", "Nobody said this, I assumed it: ").In(l) + strings.Join(out, " ") + cent
}
