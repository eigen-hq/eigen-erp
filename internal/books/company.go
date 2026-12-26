package books

import (
	"context"
	"encoding/json"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/accounts"
	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/dunning"
	"github.com/eigen-hq/eigen-erp/internal/elster"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/pay"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// Company is what the office knows about its own company, and how it wants things done.
type Company struct {
	Seller sales.Seller `json:"seller" jsonschema:"the company itself, as it stands on its letters"`
	Look   Look         `json:"look"`
	Tax    Tax          `json:"tax"`
	Terms  Terms        `json:"terms" jsonschema:"what customers get when nothing else is agreed"`
	// QuoteDays a quote is good for.
	QuoteDays int     `json:"quoteDays" jsonschema:"days a quote is good for"`
	Numbers   Numbers `json:"numbers"`
	Reminders []Step  `json:"reminders" jsonschema:"the letters to someone who does not pay, the friendly one first"`
	Advisor   Advisor `json:"advisor"`
	Alone     Alone   `json:"alone"`
	Greeting  string  `json:"greeting" jsonschema:"how the company ends its mails, such as Viele Grüße, Mia Sommer"`
	Online    Online  `json:"online" jsonschema:"what customers may do on their own page for a paper"`
}

// Look is what the letters look like.
type Look struct {
	Color string `json:"color,omitempty" jsonschema:"the colour of headlines, as #rrggbb"`
	Logo  int64  `json:"logo,omitempty" jsonschema:"the logo, an uploaded PNG or SVG by its number"`
}

// Tax is how the company stands to the tax office.
type Tax struct {
	Small bool `json:"small,omitempty" jsonschema:"a small business that adds no tax (§ 19 UStG); with until it follows from the day"`
	// From is only said, never kept.
	From string `json:"from,omitempty" jsonschema:"only together with a change of small, every or paid: the first day it counts, such as 2027-01-01. Left out, it counts from the first day that is not reported yet"`
	// Until settles when that ends, also ahead of time.
	Until string  `json:"until,omitempty" jsonschema:"the last day as a small business, such as 2026-12-31; set it with leaveSmallBusiness"`
	Usual vat.Key `json:"usual,omitempty" jsonschema:"the tax most sales have"`
	// Every says how often the advance return goes out: month, quarter, never.
	Every string `json:"every,omitempty" jsonschema:"how often VAT is reported to the tax office: month, quarter or never. It holds for whole years: month when the VAT of the year before came to more than 9,000 euros, otherwise quarter; a new company reports every month in the year it starts and in the next one. never only when the tax office let the company off, which it can do up to 2,000 euros"`
	// Paid is right for small companies the tax office allowed it (Ist-Versteuerung).
	Paid  bool `json:"paid,omitempty" jsonschema:"VAT is owed once customers have paid, not once they are billed (Ist-Versteuerung)"`
	Later bool `json:"later,omitempty" jsonschema:"one month more time for it (Dauerfristverlängerung)"`
	// Land says how to read the tax number, where the address does not say it already.
	Land string `json:"land,omitempty" jsonschema:"the Land the tax office is in, such as BE or NW; only when it is another one than that of the address"`
	// Office is where the tax is paid to.
	Office TaxOffice `json:"office,omitzero" jsonschema:"how the VAT gets paid. Left empty it follows the last payment on the account"`
	// Earlier counts for the limits of a small business in the year our books begin.
	Earlier TaxEarlier `json:"earlier,omitzero" jsonschema:"for a small business whose books here begin within a year: what customers paid before that, so the limits count the whole year"`
	// Past is how it was before, the oldest first.
	Past []TaxWas `json:"past,omitempty" jsonschema:"how it was up to a day; the app keeps it by itself"`

	all *Tax // everything, where the rest shows one day
}

// TaxOffice is where the tax is paid to, and who moves the money.
type TaxOffice struct {
	Name  string `json:"name,omitempty" jsonschema:"who the money goes to, as their letters say, such as Finanzamt Mitte"`
	IBAN  string `json:"iban,omitempty" jsonschema:"the account of the tax office, from one of its letters"`
	Debit bool   `json:"debit,omitempty" jsonschema:"the tax office takes the money from our account by itself (SEPA-Lastschriftmandat), so nothing is transferred"`
}

// TaxEarlier is what came in somewhere else before our books began.
type TaxEarlier struct {
	Year int          `json:"year"`
	Sum  amount.Cents `json:"sum" jsonschema:"what customers paid in that year before the first paper here, without tax"`
}

// Terms is what is agreed about paying.
type Terms struct {
	Days  int          `json:"days,omitempty" jsonschema:"days to pay"`
	Early sales.Early  `json:"early,omitzero" jsonschema:"a discount for paying soon (Skonto): rate and days"`
	Rate  amount.Cents `json:"rate,omitempty" jsonschema:"for one hour of work"`
	// Format of invoices: zugferd (a PDF that software can read) or xrechnung for authorities.
	Format string `json:"format,omitempty" jsonschema:"zugferd: a PDF that software can read too, right for nearly everyone; xrechnung: data only, for authorities"`
}

// Numbers are the patterns of numbers: {YYYY} is the year, {000} counts.
type Numbers struct {
	Invoice string `json:"invoice" jsonschema:"such as {YYYY}-{000}"`
	Quote   string `json:"quote"`
	Project string `json:"project"`
}

// Step is one reminder.
type Step struct {
	After    int          `json:"after" jsonschema:"days after the day it was due, or after the letter before"`
	Days     int          `json:"days" jsonschema:"days the customer gets now"`
	Interest bool         `json:"interest,omitempty" jsonschema:"ask for interest and the flat 40 euros the law allows"`
	Fee      amount.Cents `json:"fee,omitempty"`
}

// Advisor is the tax advisor.
type Advisor struct {
	Name  string `json:"name,omitempty"`
	Email string `json:"email,omitempty" jsonschema:"where a finished month goes"`
	// Chart, Office and Client are what their program wants to know.
	Chart  accounts.Chart `json:"chart,omitempty" jsonschema:"the chart of accounts they use: 03 or 04"`
	Office int            `json:"office,omitempty" jsonschema:"their DATEV number (Beraternummer)"`
	Client int            `json:"client,omitempty" jsonschema:"our number there (Mandantennummer)"`
	Start  int            `json:"start,omitempty" jsonschema:"the month the business year starts, 1 for January"`
}

// Alone is what goes out without asking.
type Alone struct {
	Contracts bool `json:"contracts,omitempty" jsonschema:"invoices of contracts go out by themselves"`
	Reminders bool `json:"reminders,omitempty" jsonschema:"the first, friendly reminder goes out by itself"`
	Quotes    bool `json:"quotes,omitempty" jsonschema:"customers are asked once, by itself, about a quote they have not answered"`
	Months    bool `json:"months,omitempty" jsonschema:"a complete month goes to the tax advisor by itself"`
}

func usual() Company {
	c := Company{
		Tax:       Tax{Usual: vat.Full, Every: "month"},
		Terms:     Terms{Days: 14, Format: "zugferd"},
		QuoteDays: 30,
		Numbers:   Numbers{Invoice: "{YYYY}-{000}", Quote: "A-{YYYY}-{000}", Project: "P-{000}"},
		Advisor:   Advisor{Chart: accounts.SKR03, Start: 1},
	}
	c.Seller.Country = "DE"
	for _, s := range dunning.Usual {
		c.Reminders = append(c.Reminders, Step(s))
	}
	return c
}

// company is the company as it stands today.
func (b *Books) company(ctx context.Context) (Company, error) {
	c, err := b.settings(ctx)
	return c.on(b.Today()), err
}

// settings reads how the company wants it, with what is usual where nobody said.
func (b *Books) settings(ctx context.Context) (Company, error) {
	c := usual()
	rows, err := store.All[struct {
		Name  string          `json:"name"`
		Value json.RawMessage `json:"value" db:"value,json"`
	}](ctx, b.DB, `SELECT name, value FROM setting WHERE name NOT IN ('keepers','others')`)
	if err != nil {
		return c, err
	}
	p := Patch[Company]{raw: map[string]any{}}
	for _, r := range rows {
		var v any
		if err := json.Unmarshal(r.Value, &v); err != nil {
			return c, err
		}
		p.raw[r.Name] = v
	}
	if c, err = p.On(c); err == nil && c.Seller.Name == "" {
		c.Seller.Name = b.Company(ctx)
	}
	return c, err
}

// CompanyView is the company with what it still has to say before its first invoice.
type CompanyView struct {
	Company Company `json:"company"`
	Gaps    []Gap   `json:"gaps" jsonschema:"what is missing before an invoice may go out"`
	// Next are the numbers the next papers get.
	Next Numbers `json:"next" jsonschema:"the numbers the next papers get"`
	Mail bool    `json:"mail" jsonschema:"mail can be sent from here"`
	// Links says whether customers can open their pages now, also where nobody set it.
	Links bool `json:"links" jsonschema:"customers can open their own page for a paper"`
	// Office is how the VAT gets paid as things stand, also where nobody said so.
	Office TaxOffice `json:"office" jsonschema:"how the VAT gets paid as things stand, also when it only follows the last payment on the account"`
	// Admins is empty for those who may change everything here.
	Admins []string `json:"admins,omitempty" jsonschema:"only these people change the bank account, the tax advisor's address, what goes out without asking and the numbers; missing: the person asking may"`
	// Page is an example of a letter, when asked for.
	Page *paper.Page `json:"page,omitempty"`
	// Soon is a change to the tax that is settled and has not begun.
	Soon *TaxNext `json:"soon,omitempty" jsonschema:"what changes about the tax on a day to come"`
	// Billed says that a change about being a small business needs its first day.
	Billed bool `json:"billed,omitempty" jsonschema:"invoices went out already"`
}

// sample is an invoice as it would look today, to see the letterhead on it.
func (b *Books) sample(v CompanyView) *paper.Page {
	c, lang, day := v.Company, b.Lang(), b.Today()
	key := c.Tax.Usual
	if c.Tax.Small {
		key = vat.SmallTrade
	} else if key == "" {
		key = vat.Full
	}
	price := c.Terms.Rate
	if price == 0 {
		price = 8000
	}
	p := b.page(c, func(look paper.Look) paper.Page {
		return paper.Read(sales.Doc{Kind: sales.Invoice, Lang: lang, Number: v.Next.Invoice, Seller: c.Seller, Date: day, From: day, Due: day.Plus(c.Terms.Days), Early: c.Terms.Early,
			Buyer: sales.Party{Name: text("Buchhandlung am Park", "Park Bookshop").In(lang), Contact: "Jana Lorenz", Street: "Parkweg 12", Zip: "50968", City: "Köln", Country: "DE"},
			Lines: []sales.Line{
				{Title: text("Beratung vor Ort", "Advice on site").In(lang), Qty: amount.One * 3 / 2, Unit: "hour", Price: price, Vat: key},
				{Title: text("Anfahrt", "Travel").In(lang), Qty: amount.One, Unit: "flat", Price: 3500, Vat: key},
			}}, look)
	})
	return &p
}

var (
	pattern = regexp.MustCompile(`^[^{}]*(\{YY(YY)?\}[^{}]*)?\{0+\}[^{}]*$`)
	color   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

func (b *Books) companyOps() {
	op.Add(b.R, op.Op{Name: "getCompany", Kind: op.Read, Title: text("Die eigene Firma ansehen", "See the company"),
		About: "The company itself: address, tax numbers and bank account as they stand on its letters, terms, number patterns, reminder steps, the tax advisor, what goes out without asking, and what is still missing before the first invoice."},
		func(ctx context.Context, in struct {
			Page bool `json:"page,omitempty" jsonschema:"also an invoice as an example of how the letters look"`
		}) (CompanyView, error) {
			v, err := b.companyView(ctx)
			if err == nil && in.Page {
				v.Page = b.sample(v)
			}
			return v, err
		})
	op.Add(b.R, op.Op{Name: "updateCompany", Kind: op.Write, Rare: true, Title: text("Angaben zur Firma geändert", "Changed the company's details"), Does: text("Angaben zur Firma ändern", "Change the company's details"),
		About: "Changes what is said about the company or how it wants things done. Only what you name changes. Another bank account of the company, another address for finished months, what goes out without asking, how papers are numbered and what customers may do online take a person's yes: use confirmCompany for those. The bank account, that address, what goes out without asking and the number patterns are for admins only."},
		edit(b, func(ctx context.Context, in struct {
			Change Patch[Company] `json:"change"`
		}) (CompanyView, error) {
			return b.changeCompany(ctx, in.Change)
		}))

	op.Add(b.R, op.Op{Name: "setNextNumber", Kind: op.Reach, Rare: true, Admin: true, Title: text("Nächste Nummer festgelegt", "Set the next number"), Does: text("Nächste Nummer festlegen", "Set the next number"),
		About: "Sets the count the next invoice, quote or project gets, for a company that wrote papers elsewhere before. It never goes back behind a number already given."},
		b.setNextNumber, asks(b.askNumber), rehearse(b, b.setNextNumber))
}

type nextNumber struct {
	Kind string `json:"kind" jsonschema:"invoice, quote or project"`
	Next int    `json:"next" jsonschema:"the count only, such as 118"`
}

func (b *Books) setNextNumber(ctx context.Context, in nextNumber) (CompanyView, error) {
	c, err := b.company(ctx)
	if err != nil {
		return CompanyView{}, err
	}
	name, _ := counterOf(c.Numbers.of(in.Kind), in.Kind, b.Today())
	last, err := b.last(ctx, name)
	if err != nil {
		return CompanyView{}, err
	}
	if in.Next <= last {
		return CompanyView{}, fault.New(409, "number-used",
			"Diese Nummer ist schon vergeben. | Rechnungsnummern dürfen nie zweimal vorkommen. | Nimm eine höhere.",
			"This number is already taken. | Invoice numbers may never come up twice. | Pick a higher one.")
	}
	_, write := counterOf(c.Numbers.of(in.Kind), in.Kind, b.Today())
	store.Note(ctx, "company", write(in.Next))
	if _, _, err := b.DB.Exec(ctx, `INSERT INTO counter (name, last) VALUES (?,?) ON CONFLICT(name) DO UPDATE SET last=excluded.last`, name, in.Next-1); err != nil {
		return CompanyView{}, err
	}
	return b.companyView(ctx)
}

// changeCompany keeps what is new about the company.
func (b *Books) changeCompany(ctx context.Context, change Patch[Company]) (CompanyView, error) {
	c, err := b.settings(ctx)
	if err != nil {
		return CompanyView{}, err
	}
	old := c
	if c, err = change.On(c); err != nil {
		return CompanyView{}, fault.Bad("Das passt hier nicht hinein. | Eine der Angaben hat nicht die richtige Form. | Sieh sie noch einmal durch.", "That does not fit in here. | One of the entries does not have the right form. | Look them over once more.").With(err)
	}
	tax, _ := change.raw["tax"].(map[string]any)
	if to, _ := tax["office"].(map[string]any); to["iban"] != nil && to["debit"] == nil && c.Tax.Office.IBAN != "" {
		c.Tax.Office.Debit = false // whoever names an account transfers to it
	}
	if err := c.check(); err != nil {
		return CompanyView{}, err
	}
	if err := b.keepPast(ctx, old, &c, tax); err != nil {
		return CompanyView{}, err
	}
	if c.Look.Logo != old.Look.Logo {
		if err := b.mayTake(ctx, c.Look.Logo); err != nil {
			return CompanyView{}, err
		}
	}
	if why, only := old.reserved(c); only && !who.From(ctx).Admin {
		return CompanyView{}, b.adminsOnly(ctx, why)
	}
	if byAI(ctx) && old.delicate(c) {
		return CompanyView{}, needsYes("confirmCompany")
	}
	raw, _ := json.Marshal(c)
	var all map[string]json.RawMessage
	if err := json.Unmarshal(raw, &all); err != nil {
		return CompanyView{}, err
	}
	store.Note(ctx, "company", c.Seller.Name)
	err = b.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
		for name := range change.raw {
			v, ok := all[name]
			if !ok {
				v = json.RawMessage(`null`)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO setting (name, value) VALUES (?,?) ON CONFLICT(name) DO UPDATE SET value=excluded.value`, name, string(v)); err != nil {
				return err
			}
		}
		if old.Advisor.Email != c.Advisor.Email || !reflect.DeepEqual(old.Tax, c.Tax) {
			return b.Jobs.Add(ctx, "who-reports", "", struct{}{}, time.Time{})
		}
		return nil
	})
	if err != nil {
		return CompanyView{}, err
	}
	if len(old.sender()) > 0 && len(c.sender()) == 0 {
		b.chaseSoon(ctx) // now it can say who writes and where the money goes
	}
	return b.companyView(ctx)
}

// sender is what is missing about us on a letter that asks for money.
func (c Company) sender() []sales.Gap {
	d := sales.Doc{Kind: sales.Invoice, Seller: c.Seller, Lines: []sales.Line{{Title: "x", Qty: amount.One, Price: 1, Vat: vat.Full}}}
	return slices.DeleteFunc(d.Gaps(), func(g sales.Gap) bool { return g.Where != "company" || g.Name == "seller-tax" })
}

func (c *Company) check() error {
	for _, p := range []string{c.Numbers.Invoice, c.Numbers.Quote, c.Numbers.Project} {
		if !pattern.MatchString(p) {
			return fault.Bad("Mit diesem Muster kann ich nicht zählen. | Es braucht eine Stelle, die hochzählt. | Schreib zum Beispiel {YYYY}-{000}, das wird 2026-001.", "I cannot count with this pattern. | It needs a place that counts up. | Write {YYYY}-{000}, for example, which becomes 2026-001.")
		}
	}
	if digits := regexp.MustCompile(`\{0+\}`); digits.ReplaceAllString(c.Numbers.Invoice, "{}") == digits.ReplaceAllString(c.Numbers.Quote, "{}") {
		return fault.Bad("Rechnungen und Angebote brauchen eigene Nummern. | Mit demselben Muster bekämen zwei Papiere dieselbe Nummer. | Setz bei Angeboten zum Beispiel A- davor.", "Invoices and quotes need numbers of their own. | With the same pattern two papers would get one number. | Put A- in front of quotes, for example.")
	}
	if c.Seller.IBAN != "" {
		clean, err := pay.IBAN(c.Seller.IBAN)
		if err != nil {
			return badIBAN(err)
		}
		c.Seller.IBAN = clean
	}
	if c.Tax.Office.IBAN != "" {
		clean, err := pay.IBAN(c.Tax.Office.IBAN)
		if err != nil {
			return badIBAN(err)
		}
		c.Tax.Office.IBAN = clean
	}
	if c.Seller.VatID != "" {
		clean, ok := vat.Shape(c.Seller.VatID)
		if !ok {
			return badVatID()
		}
		c.Seller.VatID = clean
	}
	if c.Look.Color != "" && !color.MatchString(c.Look.Color) {
		c.Look.Color = ""
	}
	if _, err := sales.ParseDay(c.Tax.Until); err != nil {
		c.Tax.Until = ""
	}
	if c.Tax.Land != "" && !elster.Known(c.Tax.Land) {
		c.Tax.Land = ""
	}
	return nil
}

func badIBAN(err error) error {
	return fault.New(400, "bad-iban",
		"In dieser Kontonummer steckt ein Tippfehler. | Die Prüfziffer der IBAN passt nicht zu den übrigen Ziffern. | Vergleich sie noch einmal mit der Vorlage.",
		"There is a typing error in this account number. | The check digits of the IBAN do not fit the rest. | Compare it once more with where you have it from.").With(err)
}

func badVatID() error {
	return fault.New(400, "bad-vat-id",
		"So sieht keine Umsatzsteuer-Nummer aus. | In Deutschland beginnt sie mit DE und hat neun Ziffern, in anderen Ländern der EU ist es ähnlich. | Vergleich sie noch einmal mit der Vorlage.",
		"This is not what a VAT ID looks like. | In Germany it starts with DE and has nine digits, other EU countries are similar. | Compare it once more with where you have it from.")
}

func (n Numbers) of(kind string) string {
	switch kind {
	case "quote":
		return n.Quote
	case "project":
		return n.Project
	}
	return n.Invoice
}

func (b *Books) companyView(ctx context.Context) (CompanyView, error) {
	c, err := b.company(ctx)
	if err != nil {
		return CompanyView{}, err
	}
	v := CompanyView{Company: c, Mail: b.Cell.Post != nil || b.Demo, Links: b.online(ctx, c), Soon: c.taxNext(b.Today())}
	if v.Billed, err = store.One[bool](ctx, b.DB, `SELECT EXISTS(SELECT 1 FROM document WHERE kind='invoice' AND issued_at<>'' AND brought=0)`); err != nil {
		return v, err
	}
	if !who.From(ctx).Admin {
		if v.Admins = b.admins(ctx); len(v.Admins) == 0 {
			v.Admins = []string{text("Verwaltung", "admins").In(b.lang(ctx))}
		}
	}
	if v.Office, err = b.taxOffice(ctx, c); err != nil {
		return v, err
	}
	d := sales.Doc{Kind: sales.Invoice, Seller: c.Seller, Lines: []sales.Line{{Title: "x", Qty: amount.One, Price: 1, Vat: vat.Full}}}
	for _, g := range d.Gaps() {
		if g.Where == "company" {
			v.Gaps = append(v.Gaps, b.gap(ctx, g))
		}
	}
	for kind, to := range map[string]*string{"invoice": &v.Next.Invoice, "quote": &v.Next.Quote, "project": &v.Next.Project} {
		name, write := counterOf(c.Numbers.of(kind), kind, b.Today())
		last, err := b.last(ctx, name)
		if err != nil {
			return v, err
		}
		*to = write(last + 1)
	}
	return v, nil
}

func (b *Books) last(ctx context.Context, counter string) (int, error) {
	n, err := store.All[int](ctx, b.DB, `SELECT last FROM counter WHERE name=?`, counter)
	if err != nil || len(n) == 0 {
		return 0, err
	}
	return n[0], nil
}

// counterOf says which row of numbers a pattern counts in on a day, and how a count is written.
func counterOf(p, kind string, d sales.Day) (string, func(int) string) {
	name, year := kind, d.String()[:4]
	if strings.Contains(p, "{YY") {
		name += "/" + year
	}
	return name, func(n int) string {
		s := strings.NewReplacer("{YYYY}", year, "{YY}", year[2:]).Replace(p)
		i, j := strings.IndexByte(s, '{'), strings.IndexByte(s, '}')
		if i < 0 || j < i {
			return s
		}
		count := itoa(n)
		for len(count) < j-i-1 {
			count = "0" + count
		}
		return s[:i] + count + s[j+1:]
	}
}

// number gives out the next number, in the transaction that needs it, so none is ever left out.
func (b *Books) number(ctx context.Context, c Company, kind string, d sales.Day) (string, error) {
	name, write := counterOf(c.Numbers.of(kind), kind, d)
	last, err := b.last(ctx, name)
	if err != nil {
		return "", err
	}
	for { // an invoice that was brought along may have it already
		n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM document WHERE number=? COLLATE NOCASE`, write(last+1))
		if err != nil {
			return "", err
		}
		if n == 0 {
			break
		}
		last++
	}
	_, _, err = b.DB.Exec(ctx, `INSERT INTO counter (name, last) VALUES (?,?) ON CONFLICT(name) DO UPDATE SET last=excluded.last`, name, last+1)
	return write(last + 1), err
}

// look is the company's look with the logo as a file.
func (b *Books) look(ctx context.Context, c Company) paper.Look {
	l := paper.Look{Color: c.Look.Color}
	if c.Look.Logo != 0 {
		if f, err := b.Files.Get(ctx, c.Look.Logo); err == nil {
			l.Logo = b.Files.Path(f.SHA256)
		}
	}
	return l
}

// page is a letter as the app shows it.
func (b *Books) page(c Company, read func(paper.Look) paper.Page) paper.Page {
	p := read(paper.Look{Color: c.Look.Color})
	p.LogoFile = c.Look.Logo
	return p
}
