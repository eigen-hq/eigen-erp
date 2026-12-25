package books

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// Calendar is what has its day here, for a person's own calendar: what is to be paid and until when,
// the reports to the tax office, when money should come, and until when a quote holds. One line for each
// day and kind, so that a calendar with meetings in it stays one. What is done is gone from it.
func (b *Books) Calendar(ctx context.Context) ([]app.Entry, error) {
	if !b.Keeps(ctx) {
		return nil, nil
	}
	lang := b.lang(ctx)
	var out []app.Entry
	for _, f := range []func(context.Context, string) ([]app.Entry, error){b.daysToPay, b.daysToReport, b.daysMoneyComes, b.daysQuotesEnd} {
		l, err := f(ctx, lang)
		if err != nil {
			return nil, err
		}
		out = append(out, l...)
	}
	return out, nil
}

// dated is one thing with its day.
type dated struct {
	Ref, Day, Name string
	Sum            amount.Cents
	// Says is the line of its own, in a list with others.
	Says string
}

// perDay makes one entry of what falls on one day: a single thing by its name, several as a sum with the
// list below.
func perDay(kind, lang string, l []dated, one func(dated) words.T, many func(n int, sum amount.Cents) words.T, all string) []app.Entry {
	byDay := map[string][]dated{}
	var days []string
	for _, x := range l {
		if byDay[x.Day] == nil {
			days = append(days, x.Day)
		}
		byDay[x.Day] = append(byDay[x.Day], x)
	}
	slices.Sort(days)
	var out []app.Entry
	for _, day := range days {
		on := byDay[day]
		e := app.Entry{UID: kind + "/" + day, Start: day, Ref: on[0].Ref, Title: one(on[0]).In(lang)}
		if len(on) > 1 {
			var sum amount.Cents
			var says []string
			for _, x := range on {
				sum += x.Sum
				says = append(says, x.Says)
			}
			e.Ref, e.Title, e.Note = all, many(len(on), sum).In(lang), strings.Join(says, "\n")
		}
		out = append(out, e)
	}
	return out
}

func (b *Books) daysToPay(ctx context.Context, lang string) ([]app.Entry, error) {
	l, err := b.payables(ctx, 0)
	if err != nil {
		return nil, err
	}
	var pay []dated
	for _, p := range l {
		if p.by() == "" || p.Ready != "" && p.Sent {
			continue // no day, or the bank has it
		}
		pay = append(pay, dated{Ref: p.Ref, Day: p.by(), Name: p.Name, Sum: p.Sum, Says: p.Name + ": " + p.Sum.Text(lang, "EUR")})
	}
	return perDay("pay", lang, pay,
		func(x dated) words.T {
			return text(x.Name+" bezahlen: "+x.Sum.Text("de", "EUR"), "Pay "+x.Name+": "+x.Sum.Text("en", "EUR"))
		},
		func(n int, sum amount.Cents) words.T {
			return text(fmt.Sprintf("%d Rechnungen bezahlen: %s", n, sum.Text("de", "EUR")), fmt.Sprintf("Pay %d bills: %s", n, sum.Text("en", "EUR")))
		}, "transfers"), nil
}

// daysToReport are the VAT returns nobody has filed yet, the one for the time running now, and the reports on
// sales to the EU that go with them. Whoever has a tax advisor leaves these days to them.
func (b *Books) daysToReport(ctx context.Context, lang string) ([]app.Entry, error) {
	c, err := b.company(ctx)
	if err != nil || c.taxStep() == 0 || c.Advisor.Email != "" {
		return nil, err
	}
	turns, err := b.taxTurns(ctx, c)
	if err != nil {
		return nil, err
	}
	first, err := b.firstDay(ctx)
	if err != nil || first.IsZero() {
		return nil, err
	}
	var out []app.Entry
	for _, p := range append(turns, c.taxPeriod(b.Today())) {
		if !p.Ahead && first.After(p.To.Time) {
			continue // the books start later
		}
		about := "vat/" + p.Key
		eu, err := b.soldToEU(ctx, c, p)
		if err != nil {
			return nil, err
		}
		for _, r := range eu {
			if r.Until >= b.Today().Plus(-7).String() { // nobody tells us when it is done
				out = append(out, app.Entry{UID: "eu/" + r.Period, Start: r.Until, Ref: about, Title: text("Verkäufe in die EU melden: "+r.Name, "Report sales to the EU: "+r.Name).In(lang)})
			}
		}
		if f, err := b.filed(ctx, p.Key); err != nil {
			return nil, err
		} else if f != nil {
			continue
		}
		out = append(out, app.Entry{UID: about, Start: c.taxDay(p).String(), Ref: about, Title: text("Umsatzsteuer melden und zahlen: "+p.name("de"), "Report and pay the VAT: "+p.name("en")).In(lang)})
	}
	return out, nil
}

func (b *Books) daysMoneyComes(ctx context.Context, lang string) ([]app.Entry, error) {
	l, err := store.All[Document](ctx, b.DB, documentCols+`WHERE kind='invoice' AND state='open' AND due>=? AND gross>paid ORDER BY due, id LIMIT 1000`, b.Today().Plus(-60).String())
	if err != nil {
		return nil, err
	}
	var in []dated
	for _, d := range l {
		in = append(in, dated{Ref: ref("document", d.ID), Day: cmp.Or(d.WaitUntil, d.Due), Name: d.Doc.Buyer.Name, Sum: d.Gross - d.Paid, Says: b.nameIn(d, lang) + ": " + (d.Gross-d.Paid).Text(lang, "EUR")})
	}
	return perDay("money", lang, in,
		func(x dated) words.T {
			return text(x.Name+" soll zahlen: "+x.Sum.Text("de", "EUR"), x.Name+" should pay: "+x.Sum.Text("en", "EUR"))
		},
		func(n int, sum amount.Cents) words.T {
			return text(fmt.Sprintf("%d Kunden sollen zahlen: %s", n, sum.Text("de", "EUR")), fmt.Sprintf("%d customers should pay: %s", n, sum.Text("en", "EUR")))
		}, "list/invoices"), nil
}

func (b *Books) daysQuotesEnd(ctx context.Context, lang string) ([]app.Entry, error) {
	l, err := store.All[Document](ctx, b.DB, documentCols+`WHERE kind='quote' AND state='sent' AND due>=? ORDER BY due, id LIMIT 1000`, b.Today().String())
	if err != nil {
		return nil, err
	}
	var out []app.Entry
	for _, d := range l {
		out = append(out, app.Entry{UID: ref("document", d.ID), Start: d.Due, Ref: ref("document", d.ID), Title: text("Letzter Tag: "+b.nameIn(d, "de"), "Last day: "+b.nameIn(d, "en")).In(lang)})
	}
	return out, nil
}
