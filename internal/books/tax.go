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
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// The advance return for the VAT (Umsatzsteuer-Voranmeldung), ready to be uploaded or typed in. Whoever has a tax
// advisor never needs it; everyone else has it done in a minute.

// taxedOn is the day an invoice counts for the tax: when the work was done, also when it was written later
// (§ 13 Abs. 1 Nr. 1a UStG). One that stands in for a cancelled one counts on its own day, like the
// cancellation. The index document_taxed holds the same words.
const taxedOn = `CASE WHEN kind='invoice' AND replaces IS NULL AND coalesce(nullif(doc->>'$.to',''),nullif(doc->>'$.from',''),day)<day THEN coalesce(nullif(doc->>'$.to',''),nullif(doc->>'$.from',''),day) ELSE day END`

// taxed is one paper, or a payment on one, in the return.
type taxed struct {
	Day  string
	Ref  string
	Name string
	// Written is the day on the paper, where it counts on another one.
	Written string
	VatID   string
	vat.Amount
}

// taxedBetween finds everything that counts for the VAT between two days, in a handful of statements.
func (b *Books) taxedBetween(ctx context.Context, c Company, from, to string) ([]taxed, error) {
	var out []taxed
	if !c.Tax.smallOn(to) {
		sold, err := b.taxedSales(ctx, c, from, to)
		if err != nil {
			return nil, err
		}
		out = sold
	}
	bought, err := b.taxedBills(ctx, c, from, to)
	return append(out, bought...), err
}

func (b *Books) taxedSales(ctx context.Context, c Company, from, to string) ([]taxed, error) {
	var out []taxed
	// Sales to companies in the EU count with the invoice for everyone (§ 18b UStG). The rest does so too,
	// unless the company pays its tax once customers have paid.
	billed := func(k vat.Key) bool { return !c.Tax.Paid || k == vat.EUGoods || k == vat.EUService }
	add := func(t taxed, k vat.Key, net, tax amount.Cents) {
		t.Amount = vat.Amount{Box: vat.SoldAs(k), Net: net, Tax: tax}
		out = append(out, t)
	}
	docs, err := store.All[struct {
		ID     int64     `json:"id"`
		Day    string    `json:"day"`
		On     string    `json:"on"`
		Refers int64     `json:"refers"`
		Doc    sales.Doc `json:"doc" db:"doc,json"`
	}](ctx, b.DB, `SELECT id, day, `+taxedOn+` AS "on", coalesce(refers,0) AS refers, doc FROM document WHERE issued_at<>'' AND brought=0 AND kind<>'quote' AND step<>'part' AND `+taxedOn+` BETWEEN ? AND ?`, from, to)
	if err != nil {
		return nil, err
	}
	for _, d := range docs {
		t := taxed{Day: d.On, Ref: ref("document", d.ID), Name: d.Doc.Buyer.Name, VatID: d.Doc.Buyer.VatID}
		if d.On != d.Day {
			t.Written = d.Day
		}
		// What was paid on a part had its tax then. Without a tax it counts only now, and all of it.
		for _, g := range d.Doc.Own() {
			if g.Tax != 0 && billed(g.Vat) {
				add(t, g.Vat, g.Net, g.Tax)
			}
		}
		for _, g := range d.Doc.Totals().Groups {
			if g.Tax == 0 && billed(g.Vat) {
				add(t, g.Vat, g.Net, 0)
			}
		}
		if d.Doc.Kind != sales.Cancellation { // a discount on what is taken back is taken back as well
			continue
		}
		early, err := store.One[amount.Cents](ctx, b.DB, `SELECT coalesce(sum(early),0) FROM payment WHERE document=?`, d.Refers)
		if err != nil {
			return nil, err
		}
		for _, g := range partly(early, d.Doc.Own()) {
			if billed(g.Vat) {
				add(t, g.Vat, g.Net, g.Tax)
			}
		}
	}
	paid, err := store.All[struct {
		Document int64        `json:"document"`
		Day      string       `json:"day"`
		Sum      amount.Cents `json:"sum"`
		Early    amount.Cents `json:"early"`
		Before   amount.Cents `json:"before"`
		Part     bool         `json:"part"`
		Doc      sales.Doc    `json:"doc" db:"doc,json"`
	}](ctx, b.DB, `SELECT y.document, y.day, y.sum, y.early, (SELECT coalesce(sum(sum),0) FROM payment WHERE document=y.document AND id<y.id) AS before, d.step='part' AS part, d.doc
		FROM payment y JOIN document d ON d.id=y.document WHERE (? OR d.step='part' OR y.early>0) AND y.day BETWEEN ? AND ?`, c.Tax.Paid, from, to)
	if err != nil {
		return nil, err
	}
	for _, p := range paid {
		t := taxed{Day: p.Day, Ref: ref("document", p.Document), Name: p.Doc.Buyer.Name, VatID: p.Doc.Buyer.VatID}
		if c.Tax.Paid || p.Part {
			for _, g := range receivedOf(p.Doc, p.Before, p.Sum) {
				if c.Tax.Paid && !billed(g.Vat) || !c.Tax.Paid && g.Tax != 0 {
					add(t, g.Vat, g.Net, g.Tax)
				}
			}
		}
		if p.Part {
			continue
		}
		for _, g := range partly(p.Early, p.Doc.Own()) {
			if billed(g.Vat) {
				add(t, g.Vat, -g.Net, -g.Tax)
			}
		}
	}
	lost, err := store.All[struct {
		Document int64        `json:"document"`
		Day      string       `json:"day"`
		Sum      amount.Cents `json:"sum"`
		Doc      sales.Doc    `json:"doc" db:"doc,json"`
	}](ctx, b.DB, `SELECT l.document, l.day, l.sum, d.doc FROM loss l JOIN document d ON d.id=l.document WHERE d.step<>'part' AND l.day BETWEEN ? AND ?`, from, to)
	for _, l := range lost {
		t := taxed{Day: l.Day, Ref: ref("document", l.Document), Name: l.Doc.Buyer.Name, VatID: l.Doc.Buyer.VatID}
		for _, g := range l.Doc.Received(l.Sum) {
			if !billed(g.Vat) {
				continue
			}
			add(t, g.Vat, -g.Net, -g.Tax)
			if g.Tax != 0 {
				t.Amount = vat.Amount{Box: vat.GivenUp, Net: g.Net}
				out = append(out, t)
			}
		}
	}
	return out, err
}

// partly is a part of a sum over the taxes of an invoice.
func partly(sum amount.Cents, groups []sales.Group) []sales.Group {
	if sum == 0 {
		return nil
	}
	var all amount.Cents
	for _, g := range groups {
		all += g.Net + g.Tax
	}
	var out []sales.Group
	rest := sum
	for i, g := range groups {
		part := rest
		if i < len(groups)-1 {
			part = sum.Share(g.Net+g.Tax, all)
		}
		rest -= part
		tax := part.Share(g.Tax, g.Net+g.Tax)
		out = append(out, sales.Group{Vat: g.Vat, Net: part - tax, Tax: tax})
	}
	return out
}

func (b *Books) taxedBills(ctx context.Context, c Company, from, to string) ([]taxed, error) {
	var out []taxed
	type bill struct {
		ID    int64        `json:"id"`
		Day   string       `json:"day"`
		At    string       `json:"at"`
		Early amount.Cents `json:"early"`
		Doc   expense.Doc  `json:"doc" db:"doc,json"`
		// Written is the day on the bill, when it counts later than that.
		Written string `json:"-"`
	}
	add := func(x bill, s expense.Split, sign amount.Cents) {
		t := taxed{Day: x.Day, Ref: ref("expense", x.ID), Name: x.Doc.Supplier.Name, Written: x.Written}
		small := c.Tax.smallOn(cmp.Or(x.Written, x.Day)) // what was bought then brings no tax back later
		put := func(box vat.Box, net, tax amount.Cents) {
			t.Amount = vat.Amount{Box: box, Net: sign * net, Tax: sign * tax}
			out = append(out, t)
		}
		owe := func(box, back vat.Box) {
			tax := s.Net.Percent(1900)
			put(box, s.Net, tax)
			if !small { // a small business owes this tax as well, and gets none of it back
				put(back, 0, -tax)
			}
		}
		switch s.Tax {
		case expense.Reverse:
			if from := origin(x.Doc.Supplier); from != "DE" && vat.InEU(from) {
				owe(vat.BoughtEU, vat.BackReverse)
			} else {
				owe(vat.BoughtReverse, vat.BackReverse)
			}
		case expense.EUGoods:
			owe(vat.BoughtEUGoods, vat.BackEUGoods)
		default:
			if s.Vat != 0 && !small {
				put(vat.Back, 0, -s.Vat)
			}
		}
	}
	done, err := store.All[struct {
		First string `json:"first"`
		Last  string `json:"last"`
		At    string `json:"at"`
	}](ctx, b.DB, `SELECT first, last, at FROM vat_return WHERE period NOT LIKE '%-advance'`)
	if err != nil {
		return nil, err
	}
	bills, err := store.All[bill](ctx, b.DB, `SELECT id, day, at, 0 AS early, doc FROM expense WHERE state='ok' AND (day BETWEEN ?1 AND ?2 OR ?3 AND at>=?1 AND substr(at,1,10)<=?2)`, from, to, len(done) > 0)
	if err != nil {
		return nil, err
	}
	for _, x := range bills {
		day, came := x.Day, x.Day
		for _, r := range done {
			if day >= r.First && day <= r.Last && x.At > r.At {
				// The return was out when the bill came. Its tax comes back with the month it is here
				// (§ 15 Abs. 1 Nr. 1 UStG), so nobody has to correct anything.
				came = b.dayOf(x.At).String()
			}
		}
		for _, s := range x.Doc.Splits {
			x.Day, x.Written = day, ""
			if s.Tax != expense.Reverse && s.Tax != expense.EUGoods && came != day {
				x.Day, x.Written = came, day
			}
			if x.Day >= from && x.Day <= to {
				add(x, s, sign(x.Doc))
			}
		}
	}
	early, err := store.All[bill](ctx, b.DB, `SELECT e.id, y.day, e.at, y.early, e.doc FROM payment y JOIN expense e ON e.id=y.expense WHERE y.early>0 AND y.day BETWEEN ? AND ?`, from, to)
	for _, x := range early {
		if x.Doc.Gross == 0 {
			continue
		}
		for _, s := range x.Doc.Splits { // what was not paid brings no tax back
			s.Net, s.Vat = x.Early.Share(s.Net, x.Doc.Gross), x.Early.Share(s.Vat, x.Doc.Gross)
			add(x, s, -sign(x.Doc))
		}
	}
	return out, err
}

func sign(d expense.Doc) amount.Cents {
	if d.Credit {
		return -1
	}
	return 1
}

// origin is the country of a supplier, by its address or its VAT ID.
func origin(p sales.Party) string {
	if p.Country != "" {
		return strings.ToUpper(p.Country)
	}
	if len(p.VatID) > 2 {
		return strings.ToUpper(p.VatID[:2])
	}
	return ""
}

// taxOf is what a stretch comes to. A company that reports every month sees the sum of the form, so there is
// one number for it everywhere.
func taxOf(c Company, list []taxed) amount.Cents {
	var amounts []vat.Amount
	var sum amount.Cents
	for _, t := range list {
		amounts = append(amounts, t.Amount)
		sum += t.Tax
	}
	if c.taxStep() == 1 {
		_, sum = vat.Fill(amounts, "de")
	}
	return sum
}

// taxStep is how many months one return covers, none when there is only the one for the year. A small
// business reports only what it owes for others, by the quarter (§ 18 Abs. 4a UStG).
func (c Company) taxStep() int {
	switch {
	case c.Tax.Small || c.Tax.Every == "quarter":
		return 3
	case c.Tax.Every == "never":
		return 0
	}
	return 1
}

// taxPeriod is the stretch one return covers.
type taxPeriod struct {
	Key      string // 2026-11, 2026-Q4, or 2027-advance
	From, To sales.Day
	Ahead    bool // it is the special advance for a year
}

func (c Company) taxPeriod(day sales.Day) taxPeriod {
	c = c.on(day)
	if c.taxStep() != 3 {
		return taxPeriod{Key: day.Format("2006-01"), From: sales.On(day.Year(), day.Month(), 1), To: endOfMonth(day.Year(), day.Month())}
	}
	q := (int(day.Month()) - 1) / 3
	from := sales.On(day.Year(), time.Month(q*3+1), 1)
	return taxPeriod{Key: fmt.Sprintf("%d-Q%d", day.Year(), q+1), From: from, To: months(from, 3).Plus(-1)}
}

var quarter = regexp.MustCompile(`^(\d{4})-Q([1-4])$`)

// period finds the one a person means: a month, a quarter, or nothing for the one whose turn it is.
func (b *Books) taxPeriod(c Company, name string) (taxPeriod, error) {
	if name == "" {
		return c.taxPeriod(c.taxPeriod(b.Today()).From.Plus(-1)), nil
	}
	if m := quarter.FindStringSubmatch(strings.ToUpper(name)); m != nil {
		y, _ := strconv.Atoi(m[1])
		q, _ := strconv.Atoi(m[2])
		return c.taxPeriod(sales.On(y, time.Month(q*3-2), 1)), nil
	}
	if m := aheadKey.FindStringSubmatch(strings.ToLower(name)); m != nil {
		y, _ := strconv.Atoi(m[1])
		return aheadOf(y), nil
	}
	from, _, err := parseMonth(name)
	return c.taxPeriod(from), err
}

// name says it in words.
func (p taxPeriod) name(lang string) string {
	if p.Ahead {
		return text("Sondervorauszahlung ", "Special advance ").In(lang) + p.From.Format("2006")
	}
	first, last := monthName(p.From.Format("2006-01"), lang), monthName(p.To.Format("2006-01"), lang)
	if first == last {
		return first
	}
	first, _, _ = strings.Cut(first, " ")
	if lang == "de" {
		return first + " bis " + last
	}
	return first + " to " + last
}

// taxDay is the last day for the return and for the money: the tenth of the month after, a month later with
// a standing extension, and the next working day after a weekend (§ 18 UStG, § 46 UStDV, § 108 AO).
func (c Company) taxDay(p taxPeriod) sales.Day {
	if p.Ahead {
		return workday(sales.On(p.From.Year(), time.February, 10)) // when the first return would be due (§ 48 UStDV)
	}
	due := p.To.Plus(10)
	if c.Tax.Later && !c.on(p.To).Tax.Small {
		due = months(due, 1)
	}
	return workday(due)
}

func workday(d sales.Day) sales.Day {
	switch d.Weekday() {
	case time.Saturday:
		return d.Plus(2)
	case time.Sunday:
		return d.Plus(1)
	}
	return d
}

// VatView is a return as it is typed in, and how it stands.
type VatView struct {
	Period string       `json:"period" jsonschema:"such as 2026-11, or 2026-Q4 for a company that reports every quarter"`
	Name   string       `json:"name"`
	State  string       `json:"state" jsonschema:"running: not over yet; open: to be reported; filed: somebody reported it; changed: something came in after it was reported; nothing: a small business that owes nothing here; yearly: only the return for the year"`
	Until  string       `json:"until,omitempty" jsonschema:"the last day for the return and the money"`
	Lines  []vat.Line   `json:"lines" jsonschema:"the fields of the form in its order; what is not here stays empty"`
	Due    amount.Cents `json:"due" jsonschema:"what is to be paid (field 83); below zero: it comes back"`
	// Self: there is no tax advisor who does it.
	Self    bool       `json:"self" jsonschema:"nobody else reports it: the company has named no tax advisor"`
	Missing int        `json:"missing" jsonschema:"what is still open in these months and may change the numbers"`
	Notes   []string   `json:"notes" jsonschema:"what to know about these numbers"`
	Filed   *VatFiled  `json:"filed,omitempty" jsonschema:"what was reported"`
	Behind  []VatPaper `json:"behind,omitempty" jsonschema:"the papers behind one field, when box was named"`
	// Site is where it is reported.
	Site string    `json:"site,omitempty" jsonschema:"the page of the tax office where it is typed in or uploaded"`
	File *VatFile  `json:"file,omitempty" jsonschema:"what writeVatFile needs to know"`
	EU   *EUReport `json:"eu,omitempty" jsonschema:"the second report, on sales to companies in the EU (Zusammenfassende Meldung), when there were any"`
	Pay  *VatPay   `json:"pay,omitempty" jsonschema:"how the money gets to the tax office, and whether it did"`
	// Ahead is there for the special advance only.
	Ahead *VatAhead `json:"ahead,omitempty" jsonschema:"this is the special advance (Sondervorauszahlung), not a return: how it is worked out"`
}

// VatFile says what the file for ELSTER is made with, so a person can put it right.
type VatFile struct {
	Land    string        `json:"land" jsonschema:"the Land the tax office is in, as the address says or a person chose"`
	Number  string        `json:"number,omitempty" jsonschema:"the tax number the long way ELSTER wants it; missing when it does not fit the Land"`
	Missing bool          `json:"missing,omitempty" jsonschema:"the company has no tax number yet"`
	Lands   []elster.Land `json:"lands" jsonschema:"what there is to choose from"`
}

// VatFiled is what somebody reported.
type VatFiled struct {
	At  string       `json:"at"`
	Due amount.Cents `json:"due"`
}

// VatPaper is a paper behind a field.
type VatPaper struct {
	Ref  string       `json:"ref"`
	Name string       `json:"name"`
	Day  string       `json:"day" jsonschema:"when it counts"`
	Net  amount.Cents `json:"net,omitempty"`
	Tax  amount.Cents `json:"tax,omitempty"`
}

// EUReport goes to another office than the return: to the Bundeszentralamt für Steuern.
type EUReport struct {
	Period string   `json:"period"`
	Name   string   `json:"name"`
	Until  string   `json:"until"`
	Rows   []EUSold `json:"rows"`
}

// EUSold is what one customer got.
type EUSold struct {
	VatID string       `json:"vatId"`
	Name  string       `json:"name"`
	Kind  string       `json:"kind" jsonschema:"L: goods; S: services, as the form calls them"`
	Sum   amount.Cents `json:"sum" jsonschema:"in whole euros"`
}

type filedRow struct {
	ID    int64          `json:"id"`
	Lines []vat.Line     `json:"lines" db:"lines,json"`
	Due   amount.Cents   `json:"due" db:"sum"`
	At    string         `json:"at"`
	Asked []amount.Cents `json:"asked" db:"asked,json"`
}

func (b *Books) filed(ctx context.Context, period string) (*filedRow, error) {
	l, err := store.All[filedRow](ctx, b.DB, `SELECT id, lines, sum, at, asked FROM vat_return WHERE period=?`, period)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return &l[0], nil
}

// vatView writes the return for a stretch.
func (b *Books) vatView(ctx context.Context, c Company, p taxPeriod, box vat.Box) (VatView, error) {
	if p.Ahead {
		return b.aheadView(ctx, c, p, nil)
	}
	lang := b.lang(ctx)
	c = c.on(p.To)
	v := VatView{Period: p.Key, Name: p.name(lang), Until: c.taxDay(p).String(), Lines: []vat.Line{}, Notes: []string{}, Self: c.Advisor.Email == ""}
	if c.taxStep() == 0 {
		v.State, v.Until = "yearly", ""
		return v, nil
	}
	list, err := b.inReturn(ctx, c, p)
	if err != nil {
		return v, err
	}
	amounts := amountsOf(list)
	v.Lines, v.Due = vat.Fill(amounts, lang)
	note := func(t words.T) { v.Notes = append(v.Notes, t.In(lang)) }

	row, err := b.filed(ctx, p.Key)
	if err != nil {
		return v, err
	}
	plain, _ := vat.Fill(amounts, "de")
	switch {
	case row != nil:
		v.State, v.Filed = "filed", &VatFiled{At: row.At, Due: row.Due}
		if row.Due != v.Due || !slices.Equal(row.Lines, plain) {
			v.State = "changed"
			note(text("Seit der Meldung hat sich etwas geändert. Meldet diese Zahlen noch einmal und tragt bei Kennzahl 10 (Berichtigte Anmeldung) eine 1 ein.",
				"Something has changed since the report. Report these numbers once more and enter a 1 in field 10 (corrected return)."))
		}
	case c.Tax.Small && len(v.Lines) == 0:
		v.State = "nothing"
	case !p.To.Before(b.Today().Time):
		v.State = "running"
	default:
		v.State = "open"
	}
	if c.Tax.Small && len(v.Lines) > 0 {
		note(text("Diese Steuer schuldet ihr auch als Kleinunternehmer: Wer Leistungen oder Waren von Firmen im Ausland kauft, zahlt die Umsatzsteuer dafür selbst. Zurück bekommt ihr sie nicht.",
			"You owe this tax as a small business too: whoever buys services or goods from companies abroad pays the VAT on them. You do not get it back."))
	}
	if c.Tax.Later && c.taxStep() == 1 && p.To.Month() == time.December && !slices.ContainsFunc(v.Lines, func(l vat.Line) bool { return l.Box == vat.Ahead }) {
		note(text("Zieht die Sondervorauszahlung ab, die ihr für dieses Jahr gezahlt habt. Sie kommt in Kennzahl 39.", "Take off the special advance you paid for this year. It goes into field 39."))
	}
	names := func(is func(taxed) bool) string {
		var out []string
		for _, t := range list {
			if t.Written != "" && is(t) && !slices.Contains(out, t.Name) {
				out = append(out, t.Name)
			}
		}
		return strings.Join(out, ", ")
	}
	if who := names(func(t taxed) bool { return t.Written < p.From.String() }); who != "" {
		note(text("Diese Belege sind älter, waren aber bei der letzten Meldung noch nicht da und zählen deshalb hier: "+who+".", "These bills are older but were not here at the last report, so they count here: "+who+"."))
	}
	if who := names(func(t taxed) bool { return t.Written > p.To.String() }); who != "" {
		note(text("Hier zählt auch mit, was erst später berechnet wurde, weil die Arbeit in dieser Zeit fertig war: "+who+".", "What was billed later counts here too, because the work was done in this time: "+who+"."))
	}
	if v.State == "open" || v.State == "running" {
		if v.Missing, err = b.missingIn(ctx, p); err != nil {
			return v, err
		}
	}
	if box != "" {
		v.Behind = []VatPaper{}
		for _, t := range list {
			if t.Box == box {
				v.Behind = append(v.Behind, VatPaper{t.Ref, t.Name, t.Day, t.Net, t.Tax.Abs()})
			}
		}
		slices.SortStableFunc(v.Behind, func(x, y VatPaper) int { return cmp.Compare(y.Net.Abs()+y.Tax, x.Net.Abs()+x.Tax) })
	}
	if v.State == "open" || v.State == "filed" || v.State == "changed" {
		v.Site, v.File = elster.Form, vatFile(c)
	}
	if v.Pay, err = b.vatPay(ctx, c, v); err != nil {
		return v, err
	}
	v.EU, err = b.soldToEU(ctx, c, p.To)
	return v, err
}

func vatFile(c Company) *VatFile {
	f := &VatFile{Land: cmp.Or(c.Tax.Land, elster.LandOf(c.Seller.Zip)), Missing: strings.TrimSpace(c.Seller.TaxNumber) == "", Lands: elster.Lands}
	f.Number, _ = elster.Number(c.Seller.TaxNumber, f.Land)
	return f
}

// writeVat makes the file that fills in the form at ELSTER.
func (b *Books) writeVat(ctx context.Context, c Company, p taxPeriod) (files.File, error) {
	v, err := b.vatView(ctx, c, p, "")
	if err != nil {
		return files.File{}, err
	}
	switch {
	case v.File == nil:
		return files.File{}, nothingToReport(v)
	case v.File.Missing:
		return files.File{}, fault.New(409, "no-tax-number", "Dafür fehlt eure Steuernummer. | ELSTER erkennt euch daran. | Sie steht auf jedem Brief vom Finanzamt. Trag sie bei den Angaben zu eurer Firma ein.", "Your tax number is missing for this. | ELSTER knows you by it. | It stands on every letter from the tax office. Enter it with the details of your company.").Then("updateCompany")
	case v.File.Number == "":
		return files.File{}, fault.New(409, "tax-number-land", "Eure Steuernummer passt nicht zum Bundesland. | Jedes Land schreibt sie anders, und "+c.Seller.TaxNumber+" sieht nach einem anderen aus. | Wähl das Land, in dem euer Finanzamt ist, oder vergleich die Nummer mit einem Brief von dort.", "Your tax number does not fit the Land. | Each Land writes it another way, and "+c.Seller.TaxNumber+" looks like another one. | Choose the Land your tax office is in, or compare the number with a letter from there.").Then("updateCompany")
	}
	r := elster.Return{From: p.From, To: p.To, Number: v.File.Number, By: c.Seller.Party, Lines: v.Lines, Due: v.Due, Again: v.State == "changed", Written: b.Now()}
	raw, err := r.File()
	if err != nil {
		return files.File{}, err
	}
	name := "Umsatzsteuer " + p.name("de")
	if r.Again {
		name += ", berichtigt"
	}
	return b.keep(ctx, name+".xml", raw)
}

func nothingToReport(v VatView) error {
	if v.State == "running" {
		return fault.New(409, "still-running", v.Name+" ist noch nicht vorbei. | Es kommt noch etwas dazu, deshalb steht die Summe noch nicht fest. | Ab dem Tag danach geht es.", v.Name+" is not over yet. | More will come in, so the sum is not final. | From the day after it works.")
	}
	return fault.New(409, "nothing-to-report", "Hier gibt es nichts zu melden. | Für diese Zeit schuldet ihr keine Umsatzsteuer, oder ihr meldet nur einmal im Jahr. | Wie oft ihr meldet, steht in den Einstellungen.", "There is nothing to report here. | You owe no VAT for this time, or you report only once a year. | How often you report stands in the settings.").Then("updateCompany")
}

func (b *Books) missingIn(ctx context.Context, p taxPeriod) (int, error) {
	n := 0
	for m := p.From; !m.After(p.To.Time); m = months(m, 1) {
		gaps, err := b.monthGaps(ctx, m.Format("2006-01"), m, endOfMonth(m.Year(), m.Month()))
		if err != nil {
			return 0, err
		}
		n += len(gaps)
	}
	return n, nil
}

// euMonthly is what goods to the EU may come to in a quarter before they are reported each month
// (§ 18a Abs. 1 UStG).
const euMonthly amount.Cents = 5000000

// soldToEU is the report about sales to companies in the EU for the quarter a return ends, or for the month
// where there were many goods. It is due on the 25th, and no extension moves that.
func (b *Books) soldToEU(ctx context.Context, c Company, to sales.Day) (*EUReport, error) {
	if c.Tax.Small {
		return nil, nil
	}
	whole := c
	whole.Tax.Every = "quarter"
	p := whole.taxPeriod(to)
	of := func(from, to sales.Day) ([]EUSold, amount.Cents, error) {
		list, err := b.taxedSales(ctx, c, from.String(), to.String())
		var rows []EUSold
		var goods amount.Cents
		for _, t := range list {
			kind := map[vat.Box]string{vat.SoldEUGoods: "L", vat.SoldEUService: "S"}[t.Box]
			if kind == "" {
				continue
			}
			if kind == "L" {
				goods += t.Net
			}
			i := slices.IndexFunc(rows, func(x EUSold) bool { return x.VatID == t.VatID && x.Kind == kind })
			if i < 0 {
				i, rows = len(rows), append(rows, EUSold{VatID: t.VatID, Name: t.Name, Kind: kind})
			}
			rows[i].Sum += t.Net
		}
		for i := range rows {
			rows[i].Sum = rows[i].Sum / 100 * 100
		}
		slices.SortFunc(rows, func(x, y EUSold) int { return cmp.Or(cmp.Compare(x.VatID, y.VatID), cmp.Compare(x.Kind, y.Kind)) })
		return rows, goods, err
	}
	rows, goods, err := of(p.From, p.To)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	if goods > euMonthly {
		p = taxPeriod{Key: to.Format("2006-01"), From: sales.On(to.Year(), to.Month(), 1), To: endOfMonth(to.Year(), to.Month())}
		if rows, _, err = of(p.From, p.To); err != nil || len(rows) == 0 {
			return nil, err
		}
	} else if to.Before(p.To.Time) {
		return nil, nil // it comes with the last month of the quarter
	}
	return &EUReport{Period: p.Key, Name: p.name(b.lang(ctx)), Until: workday(p.To.Plus(25)).String(), Rows: rows}, nil
}

type vatIn struct {
	Period string  `json:"period,omitempty" jsonschema:"a month such as 2026-11, a quarter such as 2026-Q4, or 2027-advance for the special advance of a year; empty: the month or quarter whose turn it is"`
	Box    vat.Box `json:"box,omitempty" jsonschema:"the number of a field, to see the papers behind it"`
	before
}

// before is only for the special advance.
type before struct {
	Before *amount.Cents `json:"before,omitempty" jsonschema:"only for the special advance (such as 2027-advance), and only when ahead says that it is not known: what the person says they paid in advance in the year before, altogether. In the first year of a company: what they expect for this one"`
}

type periodIn struct {
	Period string `json:"period,omitempty" jsonschema:"a month such as 2026-11 or a quarter such as 2026-Q4; empty: the one whose turn it is"`
}

type fileIn struct {
	Period string        `json:"period" jsonschema:"such as 2026-11, 2026-Q4 or 2027-advance"`
	Due    *amount.Cents `json:"due,omitempty" jsonschema:"what was to be paid when they looked, so that nothing else is noted when it has changed since"`
	before
}

// viewOf is vatView with what a person said about the year before.
func (b *Books) viewOf(ctx context.Context, c Company, p taxPeriod, box vat.Box, said before) (VatView, error) {
	if p.Ahead {
		return b.aheadView(ctx, c, p, said.Before)
	}
	return b.vatView(ctx, c, p, box)
}

func (b *Books) taxOps() {
	op.Add(b.R, op.Op{Name: "getVat", Kind: op.Read, Title: text("Umsatzsteuer ansehen", "See the VAT return"),
		About: "The advance VAT return (Umsatzsteuer-Voranmeldung) of a month or a quarter, field by field as it is typed in at ELSTER, with what is to be paid and until when, and the report on sales to companies in the EU (Zusammenfassende Meldung). Also whether it is paid and how, and with period 2027-advance the special advance (Sondervorauszahlung) for the month more time. The app does not send it: a person does, or the tax advisor. Once it is reported and pay has a ref, preparePayments makes the transfer."},
		func(ctx context.Context, in vatIn) (VatView, error) {
			c, err := b.company(ctx)
			if err != nil {
				return VatView{}, err
			}
			p, err := b.taxPeriod(c, in.Period)
			if err != nil {
				return VatView{}, err
			}
			return b.viewOf(ctx, c, p, in.Box, in.before)
		})
	op.Add(b.R, op.Op{Name: "writeVatFile", Kind: op.Write, Title: text("Datei für ELSTER erstellt", "Made the file for ELSTER"),
		About: "Makes the file that fills in the advance VAT return at ELSTER: a person signs in there, opens the form, uploads it, checks the numbers and sends it. The upload alone reports nothing. With the tax number of the company, which each Land writes another way."},
		func(ctx context.Context, in periodIn) (files.File, error) {
			c, err := b.company(ctx)
			if err != nil {
				return files.File{}, err
			}
			p, err := b.taxPeriod(c, in.Period)
			if err != nil {
				return files.File{}, err
			}
			store.Note(ctx, "vat/"+p.Key, text(p.name("de"), p.name("en")).Both())
			return b.writeVat(ctx, c, p)
		})
	op.Add(b.R, op.Op{Name: "fileVat", Kind: op.Write, Title: text("Umsatzsteuer als gemeldet notiert", "Noted the VAT as reported"),
		About: "Notes that a person reported the VAT of a month or a quarter to the tax office, with the numbers as they stand. Only when they said so. It does not report anything itself. Should something come in later that changes the numbers, the app says so."},
		func(ctx context.Context, in fileIn) (VatView, error) {
			c, err := b.company(ctx)
			if err != nil {
				return VatView{}, err
			}
			p, err := b.taxPeriod(c, in.Period)
			if err != nil {
				return VatView{}, err
			}
			v, err := b.viewOf(ctx, c, p, "", in.before)
			if err != nil {
				return v, err
			}
			switch {
			case v.Ahead != nil && !v.Ahead.Known:
				return v, fault.New(409, "year-before-unknown", fmt.Sprintf("Wie viel Umsatzsteuer habt ihr %d vorausgezahlt? | Davon ist ein Elftel fällig, und meine Bücher reichen nicht so weit zurück. | Trag die Summe ein. Sie steht im Umsatzsteuerbescheid oder bei ELSTER in euren Meldungen.", v.Ahead.Year-1), fmt.Sprintf("How much VAT did you pay in advance in %d? | An eleventh of it is due, and my books do not go back that far. | Enter the sum. It stands in the VAT assessment, or at ELSTER with your returns.", v.Ahead.Year-1)).Then("getVat")
			case v.State == "yearly" || v.State == "nothing" || v.State == "running":
				return v, nothingToReport(v)
			case in.Due != nil && *in.Due != v.Due:
				return v, fault.New(409, "numbers-changed", "Die Zahlen haben sich gerade geändert. | Inzwischen kam etwas dazu, jetzt sind es "+v.Due.Text("de", "EUR")+". | Schau sie dir noch einmal an und vergleich sie mit dem, was du gemeldet hast.", "The numbers have just changed. | Something came in meanwhile, now it is "+v.Due.Text("en", "EUR")+". | Look at them once more and compare them with what you reported.").Then("getVat")
			}
			if v.Ahead != nil {
				err = b.keepReturn(ctx, p, v.Lines, v.Due)
			} else {
				err = b.fileVat(ctx, c, p)
			}
			if err != nil {
				return v, err
			}
			return b.vatView(ctx, c, p, "")
		})
}

func (b *Books) fileVat(ctx context.Context, c Company, p taxPeriod) error {
	list, err := b.inReturn(ctx, c.on(p.To), p)
	if err != nil {
		return err
	}
	lines, due := vat.Fill(amountsOf(list), "de")
	return b.keepReturn(ctx, p, lines, due)
}

// keepReturn notes what was reported, and what is to be paid for it now.
func (b *Books) keepReturn(ctx context.Context, p taxPeriod, lines []vat.Line, due amount.Cents) error {
	return b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		s := store.Set{"first": p.From.String(), "last": p.To.String(), "lines": lines, "sum": due, "at": b.stamp(), "asked": []amount.Cents{due}}
		row, err := b.filed(ctx, p.Key)
		if err != nil {
			return err
		}
		if row != nil {
			s["asked"] = append(row.Asked, due-row.Due)
			err = b.DB.Update(ctx, "vat_return", row.ID, s)
		} else {
			s["period"] = p.Key
			_, err = b.DB.Insert(ctx, "vat_return", s)
		}
		if err != nil {
			return err
		}
		store.Note(ctx, "vat/"+p.Key, text(p.name("de"), p.name("en")).Both())
		if err := b.drop(ctx, "vat/"+p.Key); err != nil {
			return err
		}
		return b.payDue(ctx) // the money is due the same day
	})
}

// remindVat lays the return on the stack once a stretch is over: as soon as nothing is missing in it, and
// with gaps a few days before it is due. It also looks whether what was reported still holds.
func (b *Books) remindVat(ctx context.Context) error {
	c, err := b.company(ctx)
	if err != nil {
		return err
	}
	if c.taxStep() == 0 || c.Advisor.Email != "" { // only once a year, or not our work
		return b.dropAll(ctx, "vat")
	}
	now, _ := b.taxPeriod(c, "")
	turns := []taxPeriod{now}
	done, err := store.All[string](ctx, b.DB, `SELECT first FROM vat_return WHERE period<>? AND first>=? AND period NOT LIKE '%-advance'`, now.Key, months(now.From, -12).String())
	if err != nil {
		return err
	}
	for _, first := range done {
		if day, err := sales.ParseDay(first); err == nil {
			turns = append(turns, c.taxPeriod(day))
		}
	}
	if y := b.Today().Year(); c.paysAhead(y) && b.Today().Before(sales.On(y, time.April, 1).Time) {
		turns = append(turns, aheadOf(y))
	}
	for _, p := range turns {
		if err := b.remindOf(ctx, c, p); err != nil {
			return err
		}
	}
	return nil
}

// whoReports puts the right things on the stack once it is somebody else who reports the tax: the tax advisor
// gets months, everybody else the numbers.
func (b *Books) whoReports(ctx context.Context) error {
	c, err := b.company(ctx)
	if err != nil {
		return err
	}
	if c.Advisor.Email == "" {
		if err := b.dropAll(ctx, "month"); err != nil {
			return err
		}
	}
	if err := b.watchSmall(ctx); err != nil {
		return err
	}
	return b.remindVat(ctx)
}

// dropAll takes every open step of a kind off the stack.
func (b *Books) dropAll(ctx context.Context, kind string) error {
	refs, err := store.All[string](ctx, b.DB, `SELECT DISTINCT ref FROM proposal WHERE kind=? AND state IN ('open','later','failed')`, kind)
	for _, r := range refs {
		if err := b.Desk.Drop(ctx, r, kind); err != nil {
			return err
		}
	}
	return err
}

func (b *Books) remindOf(ctx context.Context, c Company, p taxPeriod) error {
	about, until := "vat/"+p.Key, c.taxDay(p)
	v, err := b.vatView(ctx, c, p, "")
	if err != nil {
		return err
	}
	if v.State != "open" && v.State != "changed" {
		return b.drop(ctx, about)
	}
	if v.State == "open" {
		last := p.To
		if p.Ahead {
			last = until
		}
		if first, err := b.firstDay(ctx); err != nil || first.IsZero() || first.After(last.Time) {
			return err // the books start later
		}
		// Money that moved between us and the tax office, and pays nothing else, says it was reported.
		_, moved, err := b.taxReported(ctx)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(moved, func(m taxMove) bool { return m.Sum == v.Due && m.Sum != 0 && m.Day > p.To.String() }) {
			ctx := store.Begin(ctx, &store.Act{Op: "fileVat", Title: text("Umsatzsteuer als gemeldet notiert, weil das Geld geflossen ist", "Noted the VAT as reported, because the money has moved")})
			if p.Ahead {
				return b.keepReturn(ctx, p, v.Lines, v.Due)
			}
			return b.fileVat(ctx, c, p)
		}
	}
	no, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM proposal WHERE ref=? AND state='no'`, about)
	if err != nil || no > 0 {
		return err
	}
	left := b.Today().Until(until)
	if v.State == "open" && v.Missing > 0 && left > 4 {
		return b.drop(ctx, about)
	}
	if v.Ahead != nil {
		title, why, without := b.aheadWords(v, until)
		in, rank := map[string]any{"period": p.Key}, 40
		if v.Ahead.Known {
			in["due"] = v.Due
		}
		if left <= 3 {
			rank = 70
		}
		return b.propose(ctx, desk.Proposal{Op: "fileVat", Kind: "vat", Ref: about, Rank: rank}, in, title, why, without)
	}
	money := func(lang string) string { return v.Due.Abs().Text(lang, "EUR") }
	title := text("Umsatzsteuer für "+p.name("de")+" melden: "+money("de"), "Report the VAT for "+p.name("en")+": "+money("en"))
	why := text("Bis "+until.Text("de")+" muss es beim Finanzamt sein. Alle Zahlen stehen bereit, auch als Datei, die du bei ELSTER nur noch hochlädst.", "It has to be with the tax office by "+until.Text("en")+". All numbers are ready, also as a file that you only upload at ELSTER.")
	if left < 0 {
		why = text("Das war am "+until.Text("de")+" fällig. Alle Zahlen stehen bereit, auch als Datei, die du bei ELSTER nur noch hochlädst.", "This was due on "+until.Text("en")+". All numbers are ready, also as a file that you only upload at ELSTER.")
	}
	rank := 45
	switch {
	case v.State == "changed":
		title = text("Umsatzsteuer für "+p.name("de")+" berichtigen: "+money("de"), "Correct the VAT for "+p.name("en")+": "+money("en"))
		why = text("Gemeldet waren "+v.Filed.Due.Text("de", "EUR")+". Seitdem kam etwas dazu, das in diese Zeit gehört.", "You reported "+v.Filed.Due.Text("en", "EUR")+". Something that belongs into this time has come in since.")
		if !c.Tax.Later && !c.Tax.Small {
			why.De += " Passiert das öfter, hilft eine Dauerfristverlängerung: Dann habt ihr für jede Meldung einen Monat länger Zeit."
			why.En += " If this happens often, ask for a standing extension (Dauerfristverlängerung): you then have a month longer for each report."
		}
	case v.Missing > 0:
		why.De += counted(v.Missing, " Eine Sache ist noch offen und kann", " %d Sachen sind noch offen und können") + " die Zahlen noch ändern."
		why.En += counted(v.Missing, " One thing is still open and may", " %d things are still open and may") + " change the numbers."
	}
	if v.State == "open" && left <= 3 {
		rank = 70
	}
	switch {
	case v.Due < 0:
		title = text(title.De+" zurück", title.En+" back")
	case v.Due == 0 && v.State == "open":
		title = text("Umsatzsteuer für "+p.name("de")+" melden: nichts zu zahlen", "Report the VAT for "+p.name("en")+": nothing to pay")
	}
	return b.propose(ctx, desk.Proposal{Op: "fileVat", Kind: "vat", Ref: about, Rank: rank}, map[string]any{"period": p.Key, "due": v.Due}, title, why,
		text("Kommt die Meldung zu spät, kann das Finanzamt einen Zuschlag verlangen.", "When the report is late, the tax office may ask for a surcharge."))
}
