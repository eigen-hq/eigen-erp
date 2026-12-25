package books

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/elster"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// The VAT once it is reported: whether it is paid, how it gets to the tax office, and the special advance that
// buys a month more time for every return.

// VatPay is how the money gets to the tax office.
type VatPay struct {
	Sum   amount.Cents `json:"sum" jsonschema:"what is still to be paid; 0 once it is"`
	Name  string       `json:"name" jsonschema:"who it goes to"`
	IBAN  string       `json:"iban,omitempty" jsonschema:"their account; missing, and debit too: nobody knows yet how it gets paid. Ask, and note it with confirmCompany (tax.office)"`
	Debit bool         `json:"debit,omitempty" jsonschema:"the tax office takes it from the account by itself, nothing is to be done"`
	Ref   string       `json:"ref,omitempty" jsonschema:"what preparePayments takes; missing until it is reported"`
	Ready string       `json:"ready,omitempty" jsonschema:"the day a transfer was prepared for"`
	Sent  bool         `json:"sent,omitempty" jsonschema:"somebody said that the bank has it"`
	Paid  string       `json:"paid,omitempty" jsonschema:"the day it left the account"`
}

// taxOffice is where the tax goes: what a person said, or else the way it went the last time.
func (b *Books) taxOffice(ctx context.Context, c Company) (TaxOffice, error) {
	o := c.Tax.Office
	if o.IBAN == "" && !o.Debit {
		last, err := store.All[Entry](ctx, b.DB, `SELECT name, iban, text, reason FROM entry WHERE purpose IN ('vat','vat-ahead') AND sum<0 ORDER BY day DESC, id DESC LIMIT 1`)
		if err != nil {
			return o, err
		}
		for _, e := range last {
			if o.Name = cmp.Or(o.Name, e.Name); strings.Contains(strings.ToLower(e.Reason+" "+e.Text), "lastschrift") {
				o.Debit = true
			} else {
				o.IBAN = bare(e.IBAN)
			}
		}
	}
	o.Name = cmp.Or(o.Name, text("Finanzamt", "Tax office").In(b.Lang()))
	return o, nil
}

// reported is a return somebody sent, and what of it is not paid yet.
type reported struct {
	ID     int64          `json:"id"`
	Period string         `json:"period"`
	First  string         `json:"first"`
	Last   string         `json:"last"`
	Asked  []amount.Cents `json:"asked" db:"asked,json"`
	// Paid is the day the last money for it moved.
	Paid string `json:"-"`
}

func (r *reported) rest() (sum amount.Cents) {
	for _, x := range r.Asked {
		sum += x
	}
	return sum
}

// takes settles a sum that fits: all of it, or one of the times it was reported. Below zero is what came back.
func (r *reported) takes(sum amount.Cents) bool {
	if rest := r.rest(); rest != 0 && sum == rest {
		r.Asked = nil
		return true
	}
	if i := slices.Index(r.Asked, sum); i >= 0 {
		r.Asked = slices.Delete(r.Asked, i, i+1)
		return true
	}
	return false
}

// taxMove is money that went to the tax office, below zero what came back.
type taxMove struct {
	Day string       `json:"day"`
	Sum amount.Cents `json:"sum"`
	For string       `json:"for"` // the stretch, when it was our own transfer
}

// taxReported are the returns of the last months with what is still open, and the money that belongs to none
// of them. The account says it by itself, so nobody has to tick anything off.
func (b *Books) taxReported(ctx context.Context) (l []reported, other []taxMove, err error) {
	from := months(b.Today(), -15).String()
	if l, err = store.All[reported](ctx, b.DB, `SELECT id, period, first, last, asked FROM vat_return WHERE first>=? ORDER BY last, id`, from); err != nil {
		return nil, nil, err
	}
	moved, err := store.All[taxMove](ctx, b.DB, `SELECT e.day, -e.sum AS sum, coalesce((SELECT t.vat FROM transfer t WHERE t.ref=e.ref AND t.vat<>''),'') AS "for" FROM entry e WHERE e.purpose IN ('vat','vat-ahead','tax-back') AND e.day>=? ORDER BY e.day, e.id`, from)
	if err != nil {
		return nil, nil, err
	}
	of := func(period string) *reported {
		if i := slices.IndexFunc(l, func(r reported) bool { return r.Period == period }); i >= 0 {
			return &l[i]
		}
		return nil
	}
	for _, m := range moved {
		if r := of(m.For); r != nil {
			if r.Paid = m.Day; !r.takes(m.Sum) {
				r.Asked = append(r.Asked, -m.Sum)
			}
			continue
		}
		done := false
		for i := range l {
			if m.Day > l[i].Last && l[i].takes(m.Sum) {
				l[i].Paid, done = m.Day, true
				break
			}
		}
		if done {
			continue
		}
		var all amount.Cents // several in one go
		for i := range l {
			if m.Day > l[i].Last {
				all += l[i].rest()
			}
		}
		if all <= 0 || all != m.Sum {
			other = append(other, m)
			continue
		}
		for i := range l {
			if m.Day > l[i].Last && l[i].rest() != 0 {
				l[i].Asked, l[i].Paid = nil, m.Day
			}
		}
	}
	// A little more than was asked for is the surcharge for being late, one per cent a month.
	for _, m := range other {
		for i := range l {
			if rest := l[i].rest(); m.Day > l[i].Last && rest > 0 && m.Sum > rest && m.Sum <= rest+rest*3/100+100 {
				l[i].Asked, l[i].Paid = nil, m.Day
				break
			}
		}
	}
	// Where no statement ever came in, a person's word that it is sent has to do.
	told, err := store.All[Transfer](ctx, b.DB, transferCols+`WHERE vat<>'' AND state='seen' AND NOT EXISTS (SELECT 1 FROM entry e WHERE e.ref=transfer.ref)`)
	for _, t := range told {
		if r := of(t.Vat); r != nil && r.rest() > 0 {
			if r.Paid = t.Day; !r.takes(t.Sum) {
				r.Asked = append(r.Asked, -t.Sum)
			}
		}
	}
	return l, other, err
}

// taxToPay are the reported returns that somebody has to transfer.
func (b *Books) taxToPay(ctx context.Context) ([]openRow, error) {
	l, _, err := b.taxReported(ctx)
	if err != nil || !slices.ContainsFunc(l, func(r reported) bool { return r.rest() > 0 }) {
		return nil, err
	}
	c, err := b.company(ctx)
	if err != nil {
		return nil, err
	}
	o, err := b.taxOffice(ctx, c)
	if err != nil || o.Debit {
		return nil, err
	}
	under, err := store.All[Transfer](ctx, b.DB, transferCols+`WHERE vat<>'' AND state IN ('ready','sent') ORDER BY id`)
	var out []openRow
	for _, r := range l {
		if r.rest() <= 0 {
			continue
		}
		p, err := b.taxPeriod(c, r.Period)
		if err != nil {
			return nil, err
		}
		x := openRow{Ref: "vat/" + r.Period, Name: o.Name, What: p.about(b.lang(ctx)), Number: p.words(c), Rest: r.rest(), Gross: r.rest(), Due: c.taxDay(p).String()}
		if o.IBAN != "" {
			x.IBANs = []string{o.IBAN}
		}
		for _, t := range under {
			if t.Vat == r.Period {
				x.Ready, x.Sent, x.To = max(x.Ready, t.Day), x.Sent || t.State == "sent", t.IBAN
			}
		}
		out = append(out, x)
	}
	return out, err
}

// words are what stands on a transfer to the tax office: who, which tax, and what time it is for.
func (p taxPeriod) words(c Company) string {
	what := "USt " + p.From.Format("01/2006")
	switch {
	case p.Ahead:
		what = "USt-Sondervorauszahlung " + p.From.Format("2006")
	case p.From.Month() != p.To.Month():
		what = fmt.Sprintf("USt %d. Vj. %d", int(p.To.Month())/3, p.To.Year())
	}
	if n := strings.TrimSpace(c.Seller.TaxNumber); n != "" {
		return "St.-Nr. " + n + " " + what
	}
	return c.Seller.Name + " " + what
}

// about says what the money is for.
func (p taxPeriod) about(lang string) string {
	if p.Ahead {
		return p.name(lang)
	}
	return text("Umsatzsteuer für "+p.name("de"), "VAT for "+p.name("en")).In(lang)
}

// vatPay says how a return gets paid; nothing when there is nothing to pay.
func (b *Books) vatPay(ctx context.Context, c Company, v VatView) (*VatPay, error) {
	if !v.Self || v.State != "open" && v.State != "filed" && v.State != "changed" {
		return nil, nil
	}
	o, err := b.taxOffice(ctx, c)
	if err != nil {
		return nil, err
	}
	out := &VatPay{Sum: v.Due, Name: o.Name, IBAN: o.IBAN, Debit: o.Debit}
	if v.Filed != nil {
		l, _, err := b.taxReported(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range l {
			if r.Period == v.Period {
				out.Sum, out.Paid = max(0, r.rest()), r.Paid
			}
		}
		under, err := store.All[Transfer](ctx, b.DB, transferCols+`WHERE vat=? AND state IN ('ready','sent') ORDER BY id`, v.Period)
		if err != nil {
			return nil, err
		}
		for _, t := range under {
			out.Ready, out.Sent = t.Day, t.State == "sent"
		}
		out.Ref = "vat/" + v.Period
	}
	if out.Sum <= 0 && out.Paid == "" {
		return nil, nil
	}
	return out, nil
}

// VatAhead is the special advance: whoever reports every month and has a month longer for it pays an eleventh of
// last year's VAT ahead, and gets it back with the return for December (§ 47 UStDV).
type VatAhead struct {
	Year int `json:"year" jsonschema:"the year it is for"`
	// Before is what the year before came to.
	Before amount.Cents `json:"before,omitempty" jsonschema:"all advance payments of the year before together; the advance is an eleventh of it"`
	Known  bool         `json:"known" jsonschema:"false: the books do not cover the year before, so ask what was paid in advance then and pass it as before"`
}

var aheadKey = regexp.MustCompile(`^(\d{4})-advance$`)

// aheadOf is the special advance for a year. It counts on the first of January.
func aheadOf(year int) taxPeriod {
	d := sales.On(year, time.January, 1)
	return taxPeriod{Key: strconv.Itoa(year) + "-advance", From: d, To: d, Ahead: true}
}

// paysAhead says whether a company pays it.
func (c Company) paysAhead(year int) bool {
	c = c.on(sales.On(year, time.January, 1))
	return c.Tax.Later && c.taxStep() == 1
}

// aheadView works it out.
func (b *Books) aheadView(ctx context.Context, c Company, p taxPeriod, before *amount.Cents) (VatView, error) {
	lang, year := b.lang(ctx), p.From.Year()
	v := VatView{Period: p.Key, Name: p.name(lang), Until: c.taxDay(p).String(), Lines: []vat.Line{}, Notes: []string{}, Self: c.Advisor.Email == "", Ahead: &VatAhead{Year: year}}
	row, err := b.filed(ctx, p.Key)
	switch {
	case err != nil:
		return v, err
	case row != nil:
		v.State, v.Due, v.Filed, v.Ahead.Known = "filed", row.Due, &VatFiled{At: row.At, Due: row.Due}, true
	case !c.paysAhead(year):
		v.State, v.Until = "nothing", ""
		return v, nil
	case b.Today().Year() < year:
		v.State = "running"
	default:
		v.State = "open"
	}
	if row == nil {
		if before != nil {
			v.Ahead.Before, v.Ahead.Known = max(0, *before), true
		} else if v.Ahead.Before, v.Ahead.Known, err = b.paidAhead(ctx, c, year-1); err != nil {
			return v, err
		}
		v.Due = v.Ahead.Before / 11 / 100 * 100 // the form takes whole euros
	}
	v.Site = elster.Ahead
	v.Lines = append(v.Lines, vat.Line{Box: vat.AheadSum, Name: v.Name, Base: v.Due})
	if v.State != "filed" {
		v.Notes = append(v.Notes, text(fmt.Sprintf("Das ist der Preis für den Monat mehr Zeit: Ihr zahlt ein Elftel der Umsatzsteuer von %d voraus. Mit der Meldung für Dezember %d ziehe ich es wieder ab.", year-1, year),
			fmt.Sprintf("This is the price for the month more time: you pay an eleventh of the VAT of %d ahead. I take it off again with the return for December %d.", year-1, year)).In(lang))
	}
	v.Pay, err = b.vatPay(ctx, c, v)
	return v, err
}

// paidAhead is what the returns of a year came to, before its own special advance was taken off. It is only known when
// the books cover the whole year.
func (b *Books) paidAhead(ctx context.Context, c Company, year int) (amount.Cents, bool, error) {
	first, err := b.firstDay(ctx)
	if err != nil || first.IsZero() || first.After(sales.On(year, time.January, 31).Time) {
		return 0, false, err
	}
	var sum amount.Cents
	for p := c.taxPeriod(sales.On(year, time.January, 1)); p.From.Year() == year; p = c.taxPeriod(p.To.Plus(1)) {
		row, err := b.filed(ctx, p.Key)
		if err != nil {
			return 0, false, err
		}
		if row != nil {
			sum += row.Due
			for _, l := range row.Lines {
				if l.Box == vat.Ahead {
					sum += l.Tax
				}
			}
			continue
		}
		if c.on(p.To).taxStep() == 0 {
			continue
		}
		list, err := b.taxedBetween(ctx, c.on(p.To), p.From.String(), p.To.String())
		if err != nil {
			return 0, false, err
		}
		_, due := vat.Fill(amountsOf(list), "de")
		sum += due
	}
	return max(0, sum), true, nil
}

func amountsOf(l []taxed) []vat.Amount {
	out := make([]vat.Amount, len(l))
	for i, t := range l {
		out[i] = t.Amount
	}
	return out
}

// inReturn is what goes into a return: what counts in its time, and in December the special advance comes off.
func (b *Books) inReturn(ctx context.Context, c Company, p taxPeriod) ([]taxed, error) {
	list, err := b.taxedBetween(ctx, c, p.From.String(), p.To.String())
	if err != nil || p.To.Month() != time.December || c.taxStep() != 1 {
		return list, err
	}
	a := aheadOf(p.To.Year())
	row, err := b.filed(ctx, a.Key)
	if err == nil && row != nil && row.Due > 0 {
		list = append(list, taxed{Day: p.To.String(), Ref: "vat/" + a.Key, Name: a.name(b.lang(ctx)), Amount: vat.Amount{Box: vat.Ahead, Tax: -row.Due}})
	}
	return list, err
}

// taxLeft takes a movement that carries the name we gave a transfer to the tax office.
func (b *Books) taxLeft(ctx context.Context, e Entry) (bool, error) {
	if e.Ref == "" || e.Sum >= 0 {
		return false, nil
	}
	l, err := store.All[Transfer](ctx, b.DB, transferCols+`WHERE vat<>'' AND ref=?`, e.Ref)
	if err != nil || len(l) == 0 {
		return false, err
	}
	store.Note(ctx, ref("entry", e.ID), text(e.what("de"), e.what("en")).Both())
	purpose := "vat"
	if aheadKey.MatchString(l[0].Vat) {
		purpose = "vat-ahead"
	}
	return true, b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		if err := b.DB.Update(ctx, "transfer", l[0].ID, store.Set{"state": "seen"}); err != nil {
			return err
		}
		return b.DB.Update(ctx, "entry", e.ID, store.Set{"state": done, "purpose": purpose, "why": "transfer"})
	})
}

// settleTax notes that a return is paid, where the account cannot say so.
func (b *Books) settleTax(ctx context.Context, p taxPeriod) error {
	row, err := b.filed(ctx, p.Key)
	if err != nil {
		return err
	}
	if row == nil {
		return fault.New(409, "not-reported", "Das ist noch nicht gemeldet. | Bezahlt wird, was gemeldet ist. | Hak zuerst die Meldung ab, dann die Zahlung.", "This is not reported yet. | What is paid is what was reported. | Tick off the report first, then the payment.").Then("fileVat")
	}
	store.Note(ctx, "vat/"+p.Key, text(p.name("de"), p.name("en")).Both())
	if err := b.DB.Update(ctx, "vat_return", row.ID, store.Set{"asked": []amount.Cents{}}); err != nil {
		return err
	}
	return b.dueAnew(ctx)
}

func (b *Books) taxPayOps() {
	op.Add(b.R, op.Op{Name: "settleVat", Kind: op.Write, Title: text("Umsatzsteuer als bezahlt notiert", "Noted the VAT as paid"),
		About: "Notes that the VAT of a month, a quarter or the special advance is paid, for when it did not go through an account the app sees. Only when the person said so. Usually it is not needed: the app sees it on the statement."},
		edit(b, func(ctx context.Context, in struct {
			Period string `json:"period" jsonschema:"such as 2026-11, 2026-Q4 or 2027-advance"`
		}) (VatView, error) {
			c, err := b.company(ctx)
			if err != nil {
				return VatView{}, err
			}
			p, err := b.taxPeriod(c, in.Period)
			if err != nil {
				return VatView{}, err
			}
			if err := b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error { return b.settleTax(ctx, p) }); err != nil {
				return VatView{}, err
			}
			return b.vatView(ctx, c, p, "")
		}))
}

// aheadWords is what the card about the special advance says.
func (b *Books) aheadWords(v VatView, until sales.Day) (title, why, without words.T) {
	year := strconv.Itoa(v.Ahead.Year)
	title = text("Sondervorauszahlung für "+year+" melden", "Report the special advance for "+year)
	why = text("Bis "+until.Text("de")+" muss sie beim Finanzamt sein, damit ihr weiter einen Monat länger Zeit für die Umsatzsteuer habt.", "It has to be with the tax office by "+until.Text("en")+", so that you keep the month more time for the VAT.")
	if v.Ahead.Known {
		title.De += ": " + v.Due.Text("de", "EUR")
		title.En += ": " + v.Due.Text("en", "EUR")
		why.De += " Es ist ein Elftel der Umsatzsteuer vom Vorjahr und kommt mit der Meldung für Dezember zurück."
		why.En += " It is an eleventh of last year's VAT and comes back with the return for December."
	} else {
		why.De += " Dafür brauche ich eine Zahl von dir: was ihr im Vorjahr vorausgezahlt habt."
		why.En += " I need one number from you for it: what you paid in advance last year."
	}
	return title, why, text("Ohne sie kann das Finanzamt die längere Frist zurücknehmen.", "Without it the tax office may take the longer time back.")
}
