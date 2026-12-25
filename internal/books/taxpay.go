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
	// Missed is a transfer the statement should show by now.
	Missed string `json:"missed,omitempty" jsonschema:"a transfer of this day was prepared or sent, and the statement does not show it: they should look at their bank before it is paid again"`
	Paid   string `json:"paid,omitempty" jsonschema:"the day it left the account"`
}

// taxCollector is how the ones who collect taxes call themselves on a statement.
var taxCollector = regexp.MustCompile(`(?i)finanz(amt|kasse|verwaltung|ministerium)|(steuer|landes(haupt|ober)?|bundes|amts|regierungs)kasse|\bfa\b`)

// taxOffice is where the tax goes: what a person said, or else the way it went the last time. An account is
// only learned from money that went to a tax office, so no supplier becomes one by its words.
func (b *Books) taxOffice(ctx context.Context, c Company) (TaxOffice, error) {
	o := c.Tax.Office
	if o.IBAN == "" && !o.Debit {
		last, err := store.All[struct {
			Name string `json:"name"`
			IBAN string `json:"iban"`
			Text string `json:"text"`
			Ours bool   `json:"ours"`
		}](ctx, b.DB, `SELECT name, iban, reason||' '||text AS text, EXISTS(SELECT 1 FROM transfer t WHERE t.ref=e.ref AND t.vat<>'') AS ours FROM entry e WHERE purpose IN ('vat','vat-ahead') AND sum<0 ORDER BY day DESC, id DESC LIMIT 24`)
		if err != nil {
			return o, err
		}
		for _, e := range last {
			if !e.Ours && !taxCollector.MatchString(e.Name) {
				continue
			}
			if o.Name = cmp.Or(o.Name, e.Name); strings.Contains(strings.ToLower(e.Text), "lastschrift") {
				o.Debit = true
			} else {
				o.IBAN = bare(e.IBAN)
			}
			break
		}
	}
	o.Name = cmp.Or(o.Name, text("Finanzamt", "Tax office").In(b.Lang()))
	return o, nil
}

// owed is what was to be paid for one time a return was reported.
type owed struct {
	Sum amount.Cents
	Day string
	// How it is paid: not yet, by a person's word, or as the statement shows. Money takes the place of a word.
	How paidHow
}

type paidHow int

const (
	notPaid paidHow = iota
	saidPaid
	seenPaid
)

// reported is a return somebody sent, and what of it is not paid yet.
type reported struct {
	ID      int64          `json:"id"`
	Period  string         `json:"period"`
	First   string         `json:"first"`
	Last    string         `json:"last"`
	Sums    []amount.Cents `json:"asked" db:"asked,json"`
	Days    []string       `json:"days" db:"days,json"`
	Settled int            `json:"settled"`
	// Paid is the day the last money for it moved.
	Paid string `json:"-"`

	asked    []owed
	due      sales.Day
	from, to string // the days money for it moves on, when nothing else says what it is for
}

func (r *reported) rest() (sum amount.Cents) {
	for _, x := range r.asked {
		if x.How == notPaid {
			sum += x.Sum
		}
	}
	return sum
}

func (r *reported) settle(how, from paidHow) {
	for i := range r.asked {
		if r.asked[i].How == from {
			r.asked[i].How = how
		}
	}
}

// takes settles a sum that fits: all that is open, or one of the times it was reported, and then what so far
// only somebody's word had settled. Below zero is what came back. Money is for what was reported by the day it
// moved, and only when nothing of that fits for what came later.
func (r *reported) takes(day string, sum amount.Cents, how paidHow) bool {
	if sum == 0 {
		return false
	}
	for _, by := range []string{day, "9999"} {
		for _, open := range []paidHow{notPaid, saidPaid} {
			if open >= how {
				break
			}
			var all amount.Cents
			var in []int
			one := -1
			for i, x := range r.asked {
				if x.How != open || i > 0 && x.Day > by {
					continue
				}
				if all, in = all+x.Sum, append(in, i); one < 0 && x.Sum == sum {
					one = i
				}
			}
			if all != sum {
				if in = nil; one >= 0 {
					in = []int{one}
				}
			}
			for _, i := range in {
				r.asked[i].How = how
			}
			if len(in) > 0 {
				return true
			}
		}
	}
	return false
}

func (r *reported) period() taxPeriod {
	first, _ := sales.ParseDay(r.First)
	last, _ := sales.ParseDay(r.Last)
	return taxPeriod{Key: r.Period, From: first, To: last, Ahead: aheadKey.MatchString(r.Period)}
}

// moneyFor are the days between which money without a word belongs to a return. What moves up to the day the
// one before was due is for that one.
func (c Company) moneyFor(p taxPeriod) (from, to string) {
	first := p.To.Plus(1)
	if before := c.taxDay(taxPeriod{From: p.From, To: p.From.Plus(-1)}).Plus(1); !p.Ahead && before.After(first.Time) {
		first = before
	}
	return first.String(), c.taxDay(p).Plus(100).String()
}

// late says whether a sum is what is open and the surcharge for being late, one per cent a month.
func (r *reported) late(sum amount.Cents) bool {
	rest := r.rest()
	return rest > 0 && sum > rest && sum <= rest+rest*3/100+100
}

// taxMove is money that went to the tax office, below zero what came back.
type taxMove struct {
	Day  string       `json:"day"`
	Sum  amount.Cents `json:"sum"`
	For  string       `json:"for"` // the stretch, when it was our own transfer
	Text string       `json:"text"`
	// named is the stretch the words on it name.
	named taxPeriod
}

// taxReported are the returns with what is still open, and the money that belongs to none of them. The
// account says it by itself, so nobody has to tick anything off.
func (b *Books) taxReported(ctx context.Context) (l []reported, other []taxMove, err error) {
	c, err := b.company(ctx)
	if err != nil {
		return nil, nil, err
	}
	if l, err = store.All[reported](ctx, b.DB, `SELECT id, period, first, last, asked, days, settled FROM vat_return ORDER BY last, id`); err != nil {
		return nil, nil, err
	}
	for i := range l {
		r := &l[i]
		for j, x := range r.Sums {
			how := notPaid
			if j < r.Settled {
				how = saidPaid
			}
			r.asked = append(r.asked, owed{x, r.Days[j], how})
		}
		r.from, r.to = c.moneyFor(r.period())
		r.due = c.taxDay(r.period())
	}
	moved, err := store.All[taxMove](ctx, b.DB, `SELECT e.day, -e.sum AS sum, coalesce((SELECT t.vat FROM transfer t WHERE t.ref=e.ref AND t.vat<>''),'') AS "for", e.text FROM entry e WHERE e.purpose IN ('vat','vat-ahead','tax-back') ORDER BY e.day, e.id`)
	if err != nil {
		return nil, nil, err
	}
	// Where somebody said that a transfer is sent and the bank left our name for it out, money that fits is that one.
	told, err := store.All[Transfer](ctx, b.DB, transferCols+`WHERE vat<>'' AND state='seen' AND NOT EXISTS (SELECT 1 FROM entry e WHERE e.ref=transfer.ref)`)
	if err != nil {
		return nil, nil, err
	}
	of := func(period string) *reported {
		if i := slices.IndexFunc(l, func(r reported) bool { return r.Period == period }); i >= 0 {
			return &l[i]
		}
		return nil
	}
	for _, t := range told {
		day, _ := sales.ParseDay(t.Day)
		from, to := day.Plus(-3).String(), day.Plus(30).String()
		if i := slices.IndexFunc(moved, func(m taxMove) bool { return m.For == "" && m.Sum == t.Sum && m.Day >= from && m.Day <= to }); i >= 0 {
			moved[i].For = t.Vat
		} else if r := of(t.Vat); r != nil && r.rest() > 0 {
			if r.Paid = t.Day; !r.takes(t.Day, t.Sum, saidPaid) {
				r.asked = append(r.asked, owed{-t.Sum, t.Day, notPaid})
			}
		}
	}
	pay := func(r *reported, m taxMove) {
		if r.Paid = max(r.Paid, m.Day); r.takes(m.Day, m.Sum, seenPaid) {
			return
		}
		if r.late(m.Sum) {
			r.settle(seenPaid, notPaid)
			return
		}
		r.asked = append(r.asked, owed{-m.Sum, m.Day, notPaid})
	}
	for _, m := range moved {
		if r := of(m.For); r != nil {
			pay(r, m)
			continue
		}
		if m.named = namedPeriod(m.Text); m.named.Key != "" {
			if r := of(m.named.Key); r != nil {
				pay(r, m)
			} else if i := slices.IndexFunc(l, func(r reported) bool { // a month of the quarter that is reported
				return !m.named.Ahead && !aheadKey.MatchString(r.Period) && r.First <= m.named.From.String() && r.Last >= m.named.To.String()
			}); i >= 0 {
				pay(&l[i], m)
			} else {
				other = append(other, m)
			}
			continue
		}
		// Nothing says what it is for: the return that was due the nearest, as long as the sum fits.
		best, far := -1, 0
		for i := range l {
			if m.Day < l[i].from || m.Day > l[i].to {
				continue
			}
			day, _ := sales.ParseDay(m.Day)
			if away := max(day.Until(l[i].due), l[i].due.Until(day)); best < 0 || away < far {
				if try := (reported{asked: slices.Clone(l[i].asked)}); try.takes(m.Day, m.Sum, seenPaid) || try.late(m.Sum) {
					best, far = i, away
				}
			}
		}
		if best >= 0 {
			pay(&l[best], m)
			continue
		}
		var all amount.Cents // several in one go
		in := func(r *reported) bool { return m.Day >= r.from && m.Day <= r.to && r.rest() != 0 }
		for i := range l {
			if in(&l[i]) {
				all += l[i].rest()
			}
		}
		if all <= 0 || all != m.Sum {
			other = append(other, m)
			continue
		}
		for i := range l {
			if in(&l[i]) {
				l[i].settle(seenPaid, notPaid)
				l[i].Paid = m.Day
			}
		}
	}
	return l, other, nil
}

// How the bank and people write what a payment to the tax office is for.
var (
	monthNumber = regexp.MustCompile(`(?:^|[^\d./-])(0?[1-9]|1[0-2]) *[/.-] *(?:20)?([23]\d)(?:$|[^\d./-]|[.,](?:$| ))`)
	monthWord   = regexp.MustCompile(`(?i)\b(jan(?:uar|uary)?|feb(?:ruar|ruary)?|m(?:ä|ae|a)?rz|mär|mar(?:ch)?|apr(?:il)?|ma[iy]|jun[ie]?|jul[iy]?|aug(?:ust)?|sept?(?:ember)?|o[kc]t(?:ober)?|nov(?:ember)?|de[zc](?:ember)?)\.? *(?:20)?([23]\d)\b`)
	quarterWord = regexp.MustCompile(`(?i)\b(?:([1-4]) *\.? *(?:vj|vierteljahr|quartal|q)|q ?([1-4]))\.? *[/.]? *(?:20)?([23]\d)\b`)
	aheadWord   = regexp.MustCompile(`(?i)sondervorausz[a-z]*\D{0,12}20([23]\d)\b`)
)

// monthStarts tells the twelve apart, in German and English.
var monthStarts = func() (out []*regexp.Regexp) {
	for _, s := range []string{"ja", "f", "m(ä|a?e?r)", "ap", "ma[iy]", "jun", "jul", "au", "s", "o", "n", "d"} {
		out = append(out, regexp.MustCompile("(?i)^"+s))
	}
	return out
}()

// namedPeriod reads the stretch a payment to the tax office is for, such as "USt 11/2026", "UMS.ST NOV 26" or
// "4. Vj. 26". Nothing when it names none, or more than one.
func namedPeriod(s string) taxPeriod {
	found := map[string]taxPeriod{}
	day := func(year string, month int) sales.Day {
		y, _ := strconv.Atoi(year)
		return sales.On(2000+y, time.Month(month), 1)
	}
	add := func(p taxPeriod) { found[p.Key] = p }
	if m := aheadWord.FindStringSubmatch(s); m != nil {
		return aheadOf(day(m[1], 1).Year())
	}
	for _, m := range quarterWord.FindAllStringSubmatch(s, -1) {
		q, _ := strconv.Atoi(m[1] + m[2])
		add(quarterOf(day(m[3], q*3)))
	}
	for _, m := range monthWord.FindAllStringSubmatch(s, -1) {
		if i := slices.IndexFunc(monthStarts, func(re *regexp.Regexp) bool { return re.MatchString(m[1]) }); i >= 0 {
			add(monthOf(day(m[2], i+1)))
		}
	}
	for _, m := range monthNumber.FindAllStringSubmatch(strings.ReplaceAll(quarterWord.ReplaceAllString(s, " "), " ", "  "), -1) {
		n, _ := strconv.Atoi(m[1])
		add(monthOf(day(m[2], n)))
	}
	if len(found) != 1 {
		return taxPeriod{}
	}
	for _, p := range found {
		return p
	}
	return taxPeriod{}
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
		p := r.period()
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
		known, err := b.shownUntil(ctx)
		if err != nil {
			return nil, err
		}
		for _, t := range under {
			out.Ready, out.Sent, out.Missed = t.Day, t.State == "sent", ""
			if day, err := sales.ParseDay(t.Day); err == nil && !known.IsZero() && day.Until(known) > 4 {
				out.Ready, out.Sent, out.Missed = "", false, t.Day // the statement says that it never left the account
			}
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
	// Since is there for a business that began in the course of that year.
	Since string `json:"since,omitempty" jsonschema:"the month the business began, when that was in the course of the year before: what was paid is scaled up to a whole year"`
	Known bool   `json:"known" jsonschema:"false: the books do not cover the year before, so ask what was paid in advance then and pass it as before"`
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
func (b *Books) aheadView(ctx context.Context, c Company, p taxPeriod, said before) (VatView, error) {
	lang, year := b.lang(ctx), p.From.Year()
	v := VatView{Period: p.Key, Name: p.name(lang), Until: c.taxDay(p).String(), Lines: []vat.Line{}, Notes: []string{}, Self: c.Advisor.Email == "", Ahead: &VatAhead{Year: year}}
	row, err := b.filed(ctx, p.Key)
	switch {
	case err != nil:
		return v, err
	case row != nil:
		v.State, v.Due, v.Filed, v.Ahead.Known = "filed", row.Due, &VatFiled{At: row.At, Due: row.Due}, true
	case c.on(sales.On(year, time.January, 1)).taxStep() != 1:
		v.State, v.Until, v.Site = "nothing", "", elster.Ahead
		return v, nil
	case b.Today().Year() < year:
		v.State = "running"
	case !c.Tax.Later:
		v.State = "offer"
	default:
		v.State = "open"
	}
	if row == nil || said.Before != nil {
		if said.Before != nil {
			v.Ahead.Before, v.Ahead.Known = max(0, *said.Before), true
		} else if v.Ahead.Before, v.Ahead.Known, err = b.paidAhead(ctx, c, year-1); err != nil {
			return v, err
		}
		whole := v.Ahead.Before
		if since, _, err := parseMonth(said.Since); err == nil && said.Since != "" && since.Year() == year-1 && since.Month() > time.January {
			// A part of a year counts as if it had been a whole one, a month begun as a full one (§ 47 Abs. 2 UStDV).
			v.Ahead.Since = since.Format("2006-01")
			whole = whole * 12 / amount.Cents(13-int(since.Month()))
		}
		v.Due = whole / 11 / 100 * 100 // the form takes whole euros
		if row != nil && v.Due != row.Due {
			v.State = "changed"
			v.Notes = append(v.Notes, text("Gemeldet waren "+row.Due.Text("de", "EUR")+". Meldet die neue Summe noch einmal und tragt bei Kennzahl 10 (Berichtigte Anmeldung) eine 1 ein.", "You reported "+row.Due.Text("en", "EUR")+". Report the new sum once more and enter a 1 in field 10 (corrected return).").In(lang))
		}
	}
	v.Site = elster.Ahead
	v.Lines = append(v.Lines, vat.Line{Box: vat.AheadSum, Name: v.Name, Base: v.Due})
	if row == nil {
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

func amountsOf(l []taxed) (out []vat.Amount) {
	for _, t := range l {
		if !t.Bare {
			out = append(out, t.Amount)
		}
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
	if err := b.DB.Update(ctx, "vat_return", row.ID, store.Set{"settled": len(row.Asked)}); err != nil {
		return err
	}
	if err := b.dropTransfers(ctx, p, "ready", "sent"); err != nil {
		return err
	}
	return b.dueAnew(ctx)
}

// dropTransfers takes back what was prepared for a return, together with the files it is in: they would pay
// what is not due any more.
func (b *Books) dropTransfers(ctx context.Context, p taxPeriod, states ...string) error {
	where := ` WHERE vat=? AND state IN (` + marks(len(states)) + `)`
	args := append([]any{p.Key}, anys(states)...)
	if _, _, err := b.DB.Exec(ctx, `UPDATE transfer SET file=NULL WHERE batch IN (SELECT batch FROM transfer`+where+`)`, args...); err != nil {
		return err
	}
	_, _, err := b.DB.Exec(ctx, `DELETE FROM transfer`+where, args...)
	return err
}

func (b *Books) taxPayOps() {
	op.Add(b.R, op.Op{Name: "settleVat", Kind: op.Write, Rare: true, Title: text("Umsatzsteuer als bezahlt notiert", "Noted the VAT as paid"), Does: text("Umsatzsteuer als bezahlt notieren", "Note the VAT as paid"),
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
	why = text("Bis "+until.Long("de")+" muss sie beim Finanzamt sein, damit ihr weiter einen Monat länger Zeit für die Umsatzsteuer habt.", "It has to be with the tax office by "+until.Text("en")+", so that you keep the month more time for the VAT.")
	if v.Ahead.Known {
		title.De += ": " + v.Due.Text("de", "EUR")
		title.En += ": " + v.Due.Text("en", "EUR")
		why.De += " Es ist ein Elftel der Umsatzsteuer vom Vorjahr und kommt mit der Meldung für Dezember zurück."
		why.En += " It is an eleventh of last year's VAT and comes back with the return for December."
	} else {
		why.De += " Dafür brauche ich eine Zahl von dir: was ihr im Vorjahr vorausgezahlt habt."
		why.En += " I need one number from you for it: what you paid in advance last year."
	}
	return title, why, text("Das Finanzamt kann die längere Frist zurücknehmen.", "The tax office may take the longer time back.")
}
