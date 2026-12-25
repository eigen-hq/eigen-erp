package books

import (
	"context"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// How often VAT is reported follows from what it came to in the year before (§ 18 Abs. 2 UStG): with more than
// vatMonthly every month, otherwise every quarter. Up to vatOff the tax office may let a company off.
const (
	vatMonthly amount.Cents = 9_000_00
	vatOff     amount.Cents = 2_000_00
)

// watchRhythm looks at the start of a year whether the VAT has to be reported more often than before, or less
// often: the tax office does not always write, and a return that comes late costs money.
func (b *Books) watchRhythm(ctx context.Context) error {
	c, err := b.company(ctx)
	if err != nil {
		return err
	}
	today := b.Today()
	first := sales.On(today.Year(), time.January, 1)
	step := c.on(first).taxStep()
	// A small business reports only what it owes for others, and a tax advisor knows the rhythm.
	if c.Advisor.Email != "" || today.Month() > time.March || step == 0 || c.on(first).Tax.Small || c.on(first.Plus(-1)).Tax.Small {
		return b.dropAll(ctx, "rhythm")
	}
	// What is reported for this year already says how often.
	told, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM vat_return WHERE last>=?`, first.String())
	if err != nil {
		return err
	}
	before, known, err := b.paidAhead(ctx, c, today.Year()-1)
	if err != nil {
		return err
	}
	began, err := b.firstDay(ctx)
	if err != nil {
		return err
	}
	last, sum := itoa(today.Year()-1), text(whole(before, "de"), whole(before, "en"))
	ask := func(every string, rank int, title, why, without words.T) error {
		change := map[string]any{"tax": map[string]any{"every": every, "from": first.String()}}
		return b.propose(ctx, desk.Proposal{Op: "updateCompany", Kind: "rhythm", Ref: "rhythm/" + itoa(today.Year()), Rank: rank}, map[string]any{"change": change}, title, why, without)
	}
	// The day the first return is due once it is the other rhythm.
	due := func(every string, p taxPeriod) sales.Day {
		n := c
		n.Tax.from(first.String(), func(w *TaxWas) { w.Every = every })
		return n.taxDay(p)
	}
	switch {
	case told > 0 || !known:
	case step == 3 && before > vatMonthly:
		d := due("month", monthOf(first))
		return ask("month", 60, text("Umsatzsteuer jetzt jeden Monat melden?", "Report VAT every month now?"),
			text("Für "+last+" waren es "+sum.De+" Umsatzsteuer. Sind es mehr als "+whole(vatMonthly, "de")+", will das Finanzamt sie im Jahr danach jeden Monat. Die Meldung für Januar ist dann am "+d.Long("de")+" fällig.",
				"For "+last+" the VAT came to "+sum.En+". When it is more than "+whole(vatMonthly, "en")+", the tax office wants it every month in the year after. The return for January is then due on "+d.Text("en")+"."),
			text("Eure Meldungen kämen zu spät. Dafür kann das Finanzamt einen Zuschlag verlangen.", "Your returns would come too late. The tax office can charge extra for that."))
	case step == 1 && before > 0 && before <= vatMonthly:
		d := due("quarter", quarterOf(first))
		why := text("Für "+last+" waren es "+sum.De+" Umsatzsteuer. Bis "+whole(vatMonthly, "de")+" reicht im Jahr danach eine Meldung im Vierteljahr. Die erste ist dann am "+d.Long("de")+" fällig, und ihr zahlt auch erst dann.",
			"For "+last+" the VAT came to "+sum.En+". Up to "+whole(vatMonthly, "en")+" one return a quarter is enough in the year after. The first is then due on "+d.Text("en")+", and you pay only then.")
		if before <= vatOff {
			why.De += " Bei so wenig kann euch das Finanzamt sogar ganz davon befreien, wenn ihr darum bittet."
			why.En += " With so little the tax office can even let you off entirely, if you ask for it."
		}
		if began.Year() == today.Year()-1 {
			why.De += " Habt ihr eure Firma erst " + last + " gegründet, bleibt es dieses Jahr noch bei jedem Monat."
			why.En += " If you only started the company in " + last + ", it stays every month this year."
		}
		return ask("quarter", 30, text("Umsatzsteuer nur noch jedes Vierteljahr melden?", "Report VAT only every quarter from now on?"), why,
			text("Ihr meldet weiter jeden Monat, obwohl es seltener reicht.", "You go on reporting every month, though less often is enough."))
	}
	return b.dropAll(ctx, "rhythm")
}
