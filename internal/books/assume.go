package books

import (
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
	assumedNet   = "net"   // tax goes on top of the sum
	assumedGross = "gross" // tax is in the sum
)

// assume fills in what an agent was not told. People who write a paper themselves see what is still empty.
func (b *Books) assume(ctx context.Context, in *Draft) ([]string, error) {
	if !byAI(ctx) {
		return nil, nil
	}
	var a []string
	if in.Kind != sales.Quote && in.Step != sales.Part && in.From.IsZero() {
		if in.From = in.To; in.From.IsZero() {
			in.From = b.Today()
			a = append(a, assumedWhen)
		}
	}
	if in.Sum <= 0 || len(in.Lines) > 1 {
		return a, nil
	}
	c, p, err := b.sides(ctx, in.Partner)
	if err != nil {
		return nil, err
	}
	if len(in.Lines) == 0 {
		in.Lines = []sales.Line{{Title: in.Title}}
	}
	l := &in.Lines[0]
	if strings.TrimSpace(l.Title) == "" {
		title, said, err := b.whatFor(ctx, *in)
		switch {
		case err != nil:
			return nil, err
		case title == "":
			title = text("Leistung nach Absprache", "Work as agreed").In(b.fill(c, p, sales.Doc{Lang: in.Lang}).Lang)
			a = append(a, assumedVague)
		case !said:
			a = append(a, assumedWhat)
		}
		l.Title = title
	}
	if in.SumIs == "" && b.taxOn(c, p, sales.Doc{Kind: in.Kind, Date: in.Date, From: in.From, To: in.To}, *l) > 0 {
		if p.Private {
			a = append(a, assumedGross)
		} else {
			a = append(a, assumedNet)
		}
	}
	return a, nil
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
	l.Qty, l.Unit, l.Price = amount.One, "flat", in.Sum
	if in.SumIs == assumedGross || in.SumIs == "" && p.Private {
		l.Price = without(in.Sum, b.taxOn(c, p, *d, *l))
	}
	return nil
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

// still are the assumptions that hold after a change: what somebody changed is assumed no more.
func still(a []string, was, now sales.Doc, sumIs string) []string {
	first := func(d sales.Doc) sales.Line {
		if len(d.Lines) == 0 {
			return sales.Line{}
		}
		return d.Lines[0]
	}
	return slices.DeleteFunc(slices.Clone(a), func(x string) bool {
		switch x {
		case assumedWhen:
			return was.From != now.From || was.To != now.To
		case assumedWhat, assumedVague:
			return first(was).Title != first(now).Title
		}
		return sumIs != "" || first(was).Price != first(now).Price
	})
}

// assumes says it where a yes is given in words.
func (d Document) assumes(l string) string {
	if d.State != draft || len(d.Assumed) == 0 {
		return ""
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
		case assumedNet, assumedGross:
			t := d.Doc.Totals()
			out = append(out, text(t.Net.Text(l, "EUR")+" ohne Umsatzsteuer, "+t.Gross.Text(l, "EUR")+" mit ihr.", t.Net.Text(l, "EUR")+" without VAT, "+t.Gross.Text(l, "EUR")+" with it.").In(l))
		}
	}
	return "\n\n" + text("Das hat niemand gesagt, ich habe es angenommen: ", "Nobody said this, I assumed it: ").In(l) + strings.Join(out, " ")
}
