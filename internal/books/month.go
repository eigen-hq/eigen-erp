package books

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/accounts"
	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/datev"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/outlook"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// Month is a folder for the tax advisor: what was earned and spent, and whether a paper is missing.
type Month struct {
	Month string       `json:"month" jsonschema:"such as 2026-03"`
	State string       `json:"state" jsonschema:"running: not over yet; gaps: something is missing; ready: complete; handed: the tax advisor has it"`
	In    amount.Cents `json:"in" jsonschema:"earned, without tax"`
	Out   amount.Cents `json:"out" jsonschema:"spent, without tax"`
	// Tax is what the tax office gets, roughly: the tax advisor works it out for good.
	Tax      amount.Cents `json:"tax" jsonschema:"about what goes to the tax office for this month; below zero: it comes back"`
	Papers   int          `json:"papers" jsonschema:"invoices"`
	Bills    int          `json:"bills"`
	Entries  int          `json:"entries" jsonschema:"movements on the account"`
	Missing  int          `json:"missing"`
	Fresh    int          `json:"fresh" jsonschema:"what the tax advisor does not have yet"`
	HandedAt string       `json:"handedAt,omitempty"`
	SentTo   string       `json:"sentTo,omitempty"`
}

// MonthView is one with what is missing and what it is made of.
type MonthView struct {
	Month
	Gaps  []MonthGap   `json:"gaps"`
	Costs []MonthCost  `json:"costs" jsonschema:"where the money went, the largest first"`
	Files []files.File `json:"files" jsonschema:"what was handed over"`
	Mail  Mail         `json:"mail" jsonschema:"what the tax advisor gets to read"`
}

// MonthGap is something the tax advisor would ask about.
type MonthGap struct {
	Kind string       `json:"kind" jsonschema:"paper: a payment without a paper; unclear: nobody knows what money that came in is for; look: a bill waits for someone to look at it; meal: a business meal without what it was about or who was there; abroad: a bill in another currency whose payment was not found; draft: an invoice that never went out; statement: the bank statement is missing"`
	Ref  string       `json:"ref,omitempty"`
	Name string       `json:"name,omitempty"`
	Day  string       `json:"day,omitempty"`
	Sum  amount.Cents `json:"sum,omitempty"`
	Says string       `json:"says"`
}

// MonthCost is what went into one kind of cost.
type MonthCost struct {
	Category string       `json:"category"`
	Name     string       `json:"name"`
	Group    string       `json:"group"`
	Sum      amount.Cents `json:"sum"`
}

type monthRow struct {
	ID       int64        `json:"id"`
	Month    string       `json:"month"`
	Files    []files.File `json:"files" db:"files,json"`
	SentTo   string       `json:"sentTo" db:"sent_to"`
	HandedAt string       `json:"handedAt" db:"handed_at"`
	At       string       `json:"at"`
}

func parseMonth(s string) (from, to sales.Day, err error) {
	t, err := time.Parse("2006-01", s)
	if err != nil {
		return from, to, fault.Bad("Welcher Monat ist gemeint? | | Schreib ihn wie 2026-03.", "Which month is that? | | Write it like 2026-03.").With(err)
	}
	return sales.On(t.Year(), t.Month(), 1), endOfMonth(t.Year(), t.Month()), nil
}

func monthName(m, lang string) string {
	from, _, _ := parseMonth(m)
	if lang == "de" {
		return sales.MonthDE(from.Month()) + " " + itoa(from.Year())
	}
	return from.Format("January 2006")
}

// givenUp adds up what was given up of invoices: it was no income after all.
const givenUp = `coalesce(sum(CAST(round(1.0*l.sum*d.net/nullif(d.gross,0)) AS INTEGER)),0) AS net FROM loss l JOIN document d ON d.id=l.document`

// month works out how a month stands.
func (b *Books) month(ctx context.Context, name string) (MonthView, error) {
	v := MonthView{Month: Month{Month: name}, Gaps: []MonthGap{}, Costs: []MonthCost{}, Files: []files.File{}}
	from, to, err := parseMonth(name)
	if err != nil {
		return v, err
	}
	c, err := b.company(ctx)
	if err != nil {
		return v, err
	}
	lang := b.lang(ctx)
	row, err := store.All[monthRow](ctx, b.DB, `SELECT id, month, files, sent_to, handed_at, at FROM month WHERE month=?`, name)
	if err != nil {
		return v, err
	}
	if len(row) > 0 {
		v.HandedAt, v.SentTo, v.Files = row[0].HandedAt, row[0].SentTo, row[0].Files
	}

	docs, err := store.All[Document](ctx, b.DB, documentCols+`WHERE kind<>'quote' AND issued_at<>'' AND brought=0 AND day BETWEEN ? AND ?`, from.String(), to.String())
	if err != nil {
		return v, err
	}
	for _, d := range docs {
		v.In += d.Net
		v.Papers++
		if d.Handed == "" {
			v.Fresh++
		}
	}
	tax, err := b.taxedBetween(ctx, c, from.String(), to.String())
	if err != nil {
		return v, err
	}
	v.Tax = taxOf(c, tax)
	gone, err := store.One[amount.Cents](ctx, b.DB, `SELECT `+givenUp+` WHERE l.day BETWEEN ? AND ?`, from.String(), to.String())
	if err != nil {
		return v, err
	}
	v.In -= gone
	bills, err := store.All[Expense](ctx, b.DB, expenseCols+`WHERE state='ok' AND day BETWEEN ? AND ?`, from.String(), to.String())
	if err != nil {
		return v, err
	}
	small := c.Tax.smallOn(from.Format("2006-01") + "-31")
	costs := map[string]amount.Cents{}
	for _, e := range bills {
		sign := amount.Cents(1)
		if e.Doc.Credit {
			sign = -1
		}
		for _, s := range e.Doc.Splits {
			costs[s.Category] += sign * s.Net
			v.Out += sign * s.Net
			if small { // no tax comes back, so it is a cost like the rest
				costs[s.Category] += sign * s.Vat
				v.Out += sign * s.Vat
			}
		}
		v.Bills++
		if e.Handed == "" {
			v.Fresh++
		}
	}
	plain, err := store.All[struct {
		Purpose string       `json:"purpose"`
		Lost    string       `json:"lost"`
		Sum     amount.Cents `json:"sum"`
	}](ctx, b.DB, `SELECT e.purpose, l.reason AS lost, sum(-e.sum) AS sum FROM entry e LEFT JOIN lost_paper l ON l.entry=e.id WHERE e.sum<0 AND (e.purpose<>'' OR l.id IS NOT NULL) AND e.day BETWEEN ? AND ? GROUP BY e.purpose, l.reason`, from.String(), to.String())
	if err != nil {
		return v, err
	}
	for _, x := range plain {
		cost, ok := accounts.CostOf(x.Purpose)
		if x.Purpose == "" {
			first, _, _ := strings.Cut(x.Lost, " ")
			cost, ok = accounts.Of(first).Key, true
		}
		if ok {
			costs[cost] += x.Sum
			v.Out += x.Sum
		}
	}
	for k, sum := range costs {
		cat := accounts.Of(k)
		if k == accounts.Wages.Key {
			cat = accounts.Wages
		}
		v.Costs = append(v.Costs, MonthCost{k, cat.Name[lang], cat.Group, sum})
	}
	slices.SortFunc(v.Costs, func(a, b MonthCost) int {
		if a.Sum != b.Sum {
			return int(b.Sum - a.Sum)
		}
		return strings.Compare(a.Category, b.Category)
	})
	if n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM entry WHERE day BETWEEN ? AND ?`, from.String(), to.String()); err != nil {
		return v, err
	} else {
		v.Entries = n
	}
	if n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM entry WHERE handed='' AND state='done' AND day BETWEEN ? AND ?`, from.String(), to.String()); err != nil {
		return v, err
	} else {
		v.Fresh += n
	}
	if v.Gaps, err = b.monthGaps(ctx, name, from, to); err != nil {
		return v, err
	}
	v.Missing = len(v.Gaps)
	v.State = v.stands(to.Before(b.Today().Time))
	v.Mail = b.monthMail(c, v)
	return v, nil
}

func (b *Books) monthGaps(ctx context.Context, name string, from, to sales.Day) ([]MonthGap, error) {
	out := []MonthGap{}
	lang := b.lang(ctx)
	add := func(kind, ref, name, day string, sum amount.Cents, says words.T) {
		out = append(out, MonthGap{kind, ref, name, day, sum, says.In(lang)})
	}
	if to.Before(b.Today().Time) {
		l, err := b.accounts(ctx)
		if err != nil {
			return out, err
		}
		for _, a := range l {
			if a.BalanceDay < to.String() {
				add("statement", ref("account", a.ID), a.Name, a.BalanceDay, 0, text("Der Kontoauszug bis "+to.Long("de")+" fehlt noch.", "The bank statement up to "+to.Text("en")+" is still missing."))
			}
		}
	}
	entries, err := b.entries(ctx, `e.state='open' AND l.id IS NULL AND e.day BETWEEN ? AND ?`, from.String(), to.String())
	if err != nil {
		return out, err
	}
	for _, e := range entries {
		name := e.Name
		if name == "" {
			name = e.Text
		}
		if e.Sum < 0 {
			add("paper", ref("entry", e.ID), name, e.Day, e.Sum, text("Bezahlt, aber der Beleg fehlt.", "Paid, but there is no receipt."))
		} else {
			add("unclear", ref("entry", e.ID), name, e.Day, e.Sum, text("Hier kam Geld, und ich weiß nicht wofür.", "Money came in here, and I do not know what for."))
		}
	}
	bills, err := b.expenses(ctx, `e.state IN ('look','reading') AND (e.day BETWEEN ?1 AND ?2 OR e.day='' AND e.at LIKE ?3||'%')`, from.String(), to.String(), name)
	if err != nil {
		return out, err
	}
	for _, e := range bills {
		if e.State == "reading" {
			add("look", ref("expense", e.ID), e.Name, e.Day, -e.Gross, text("Den lese ich gerade noch.", "I am still reading this one."))
		} else {
			add("look", ref("expense", e.ID), e.Name, e.Day, -e.Gross, text("Diesen Beleg müsstest du dir kurz ansehen.", "You would have to take a quick look at this one."))
		}
	}
	if err := b.billGaps(ctx, from, to, add); err != nil {
		return out, err
	}
	drafts, err := b.documents(ctx, `d.kind<>'quote' AND d.state='draft' AND d.contract IS NOT NULL AND d.day BETWEEN ? AND ?`, from.String(), to.String())
	for _, d := range drafts {
		add("draft", ref("document", d.ID), d.Name, d.Day, d.Gross, text("Diese Rechnung ist noch nicht verschickt.", "This invoice has not gone out yet."))
	}
	return out, err
}

func (b *Books) monthMail(c Company, v MonthView) Mail {
	name := monthName(v.Month.Month, "de")
	hello := "Guten Tag,"
	if c.Advisor.Name != "" {
		hello = "Guten Tag " + c.Advisor.Name + ","
	}
	var t strings.Builder
	fmt.Fprintf(&t, "%s\n\nanbei unser %s: %s, %s und das Bankkonto mit %s. Die Buchungen lassen sich in DATEV einlesen, die Belege hängen daran.\n", hello, name,
		counted(v.Papers, "eine Rechnung", "%d Rechnungen"), counted(v.Bills, "ein Beleg", "%d Belege"), counted(v.Entries, "einer Bewegung", "%d Bewegungen"))
	if v.HandedAt != "" {
		t.Reset()
		fmt.Fprintf(&t, "%s\n\nzu unserem %s ist noch etwas dazugekommen. Anbei nur das, was neu ist.\n", hello, name)
	}
	if v.Missing > 0 {
		fmt.Fprintf(&t, "\n%s\n", counted(v.Missing, "Eine Sache fehlt noch, sie kommt nach:", "%d Sachen fehlen noch, sie kommen nach:"))
		for i, g := range v.Gaps {
			if i == 15 {
				fmt.Fprintf(&t, "und %d weitere\n", v.Missing-i)
				break
			}
			day, _ := sales.ParseDay(g.Day)
			line := strings.TrimSpace(day.Text("de") + " " + g.Name)
			if g.Kind == "statement" {
				line = "Kontoauszug " + g.Name
			}
			if g.Sum != 0 {
				line += ", " + g.Sum.Text("de", "EUR")
			}
			t.WriteString("- " + line + "\n")
		}
	}
	t.WriteString("\n" + b.goodbye(c, "de"))
	return Mail{To: c.Advisor.Email, Subject: name + ", " + c.Seller.Name, Text: t.String()}
}

func counted(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return fmt.Sprintf(many, n)
}

type handIn struct {
	Month   string `json:"month" jsonschema:"such as 2026-03"`
	To      string `json:"to,omitempty" jsonschema:"left out: the tax advisor's address"`
	Subject string `json:"subject,omitempty" jsonschema:"left out: the month and the company"`
	Message string `json:"message,omitempty" jsonschema:"left out: a short letter that also says what is still missing"`
	Self    bool   `json:"self,omitempty" jsonschema:"only make the files, to pass them on yourself"`
}

func (b *Books) monthOps() {
	type list struct {
		Months []Month `json:"months" jsonschema:"newest first"`
	}
	op.Add(b.R, op.Op{Name: "listMonths", Kind: op.Read, Rare: true, Title: text("Monate ansehen", "See months"),
		About: "Each month with what was earned and spent, about how much tax it makes, whether a paper is missing and whether the tax advisor has it."},
		func(ctx context.Context, _ app.None) (list, error) {
			l, err := b.monthList(ctx)
			return list{l}, err
		})
	op.Add(b.R, op.Op{Name: "getMonth", Kind: op.Read, Rare: true, Title: text("Einen Monat ansehen", "See a month"),
		About: "One month: what was earned and spent and on what, everything that is still missing for the tax advisor, the files that were handed over, and the letter that goes with them."},
		func(ctx context.Context, in struct {
			Month string `json:"month"`
		}) (MonthView, error) {
			return b.month(ctx, in.Month)
		})
	op.Add(b.R, op.Op{Name: "handOverMonth", Kind: op.Reach, Rare: true, Title: text("Monat an die Steuerberatung gegeben", "Handed a month to the tax advisor"), Does: text("Monat an die Steuerberatung geben", "Hand a month to the tax advisor"), Lasting: "Die Steuerberatung hat die Unterlagen.",
		About: "Sends a month to the tax advisor: the bookings for DATEV, customers and suppliers, all papers. What came in late for earlier months goes along. Papers that were handed over do not change any more."},
		func(ctx context.Context, in handIn) (MonthView, error) {
			if err := b.asSeen(ctx, "handOverMonth", []string{"month/" + in.Month}); err != nil {
				return MonthView{}, err
			}
			if err := b.handOver(ctx, in); err != nil {
				return MonthView{}, err
			}
			return b.month(ctx, in.Month)
		}, asks(b.askHandOver), reads(b, b.readHandOver), op.Try(func(ctx context.Context, in handIn) error {
			_, _, _, err := b.handing(ctx, in)
			return err
		}))
}

// handing is what goes to the tax advisor and the mail with it, or what keeps it from going.
func (b *Books) handing(ctx context.Context, in handIn) (v MonthView, c Company, m Mail, err error) {
	if v, err = b.month(ctx, in.Month); err != nil {
		return v, c, m, err
	}
	if c, err = b.company(ctx); err != nil {
		return v, c, m, err
	}
	m = v.Mail
	m.To, m.Subject, m.Text = cmp.Or(in.To, c.Advisor.Email), cmp.Or(in.Subject, m.Subject), cmp.Or(in.Message, m.Text)
	switch {
	case v.State == "running":
		return v, c, m, fault.New(409, "month-running", "Der Monat läuft noch. | Es kommen noch Belege und Zahlungen dazu. | Ich melde mich, sobald er vorbei und vollständig ist.", "The month is still running. | Papers and payments are still to come. | I will tell you once it is over and complete.")
	case v.State == "handed" && v.Fresh == 0:
		if n, err := b.unhanded(ctx, in.Month); err != nil || n == 0 {
			return v, c, m, cmp.Or(err, nothingNew())
		}
	}
	switch {
	case in.Self:
		return v, c, m, nil
	case m.To == "":
		return v, c, m, fault.New(409, "no-advisor", "Wohin soll der Monat gehen? | Die Adresse der Steuerberatung fehlt noch. | Trag sie einmal ein, oder lade die Dateien selbst herunter.", "Where should the month go? | The tax advisor's address is still missing. | Enter it once, or download the files yourself.").Then("updateCompany")
	}
	return v, c, m, b.canMail()
}

func nothingNew() error {
	return fault.New(409, "nothing-new", "Es gibt nichts Neues zu übergeben. | Die Steuerberatung hat schon alles aus diesem Monat. | Kommt noch ein Beleg dazu, kannst du ihn nachreichen.", "There is nothing new to hand over. | The tax advisor has everything of this month. | When another bill comes in, you can send it on.")
}

// unhanded counts what the tax advisor may not have yet, up to the end of a month.
func (b *Books) unhanded(ctx context.Context, name string) (int, error) {
	_, to, err := parseMonth(name)
	if err != nil {
		return 0, err
	}
	return store.One[int](ctx, b.DB, `SELECT (SELECT count(*) FROM document WHERE kind<>'quote' AND issued_at<>'' AND brought=0 AND handed='' AND day<=?1)
		+(SELECT count(*) FROM expense WHERE state='ok' AND handed='' AND day<=?1) +(SELECT count(*) FROM payment WHERE handed='' AND day<=?1)
		+(SELECT count(*) FROM entry WHERE handed='' AND day<=?1) +(SELECT count(*) FROM loss WHERE handed='' AND day<=?1)`, to.String())
}

// handOver makes the files of a month and sends them.
func (b *Books) handOver(ctx context.Context, in handIn) error {
	_, c, m, err := b.handing(ctx, in)
	if err != nil {
		return err
	}
	store.Note(ctx, "month/"+in.Month, text(monthName(in.Month, "de"), monthName(in.Month, "en")).Both())
	ctx = firm(ctx)
	var made []files.File
	err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		if made, err = b.bundle(ctx, c, in.Month); err != nil {
			return err
		}
		if len(made) == 0 {
			return nothingNew()
		}
		row, err := store.All[monthRow](ctx, b.DB, `SELECT id, month, files, sent_to, handed_at, at FROM month WHERE month=?`, in.Month)
		if err != nil {
			return err
		}
		s := store.Set{"month": in.Month, "handed_at": b.stamp(), "sent_to": m.To, "files": made}
		if in.Self {
			s["sent_to"] = ""
		}
		if len(row) == 0 {
			s["at"] = b.stamp()
			_, err = b.DB.Insert(ctx, "month", s)
		} else {
			s["files"] = append(slices.Clone(made), row[0].Files...)
			err = b.DB.Update(ctx, "month", row[0].ID, s)
		}
		if err != nil {
			return err
		}
		if err := b.drop(ctx, "month/"+in.Month); err != nil || in.Self {
			return err
		}
		// Sent last and inside: when the mail does not go out, nothing counts as handed over.
		return b.mailFiles(ctx, in.Month, m, made)
	})
	return err
}

// mailLimit is what one mail carries: most mailboxes refuse more than 25 MB, and sending makes files a third larger.
const mailLimit = 15 << 20

func (b *Books) mailFiles(ctx context.Context, month string, m Mail, list []files.File) error {
	var parts [][]int64
	size := int64(mailLimit)
	for _, f := range list {
		if size+f.Size > mailLimit {
			parts, size = append(parts, nil), 0
		}
		parts[len(parts)-1] = append(parts[len(parts)-1], f.ID)
		size += f.Size
	}
	for i, ids := range parts {
		x := m
		if len(parts) > 1 {
			x.Subject += fmt.Sprintf(" (%d von %d)", i+1, len(parts))
		}
		if err := b.mail(ctx, Sent{Kind: mailMonth, Ref: "month/" + month}, x, ids...); err != nil {
			return unsent("Der Monat", "The month", m.To, err)
		}
	}
	return nil
}

// diverse stands in for whoever has no account of their own.
const diverse = -1

// bundle writes the files of everything up to the end of a month that the tax advisor does not
// have yet, and marks it.
func (b *Books) bundle(ctx context.Context, c Company, name string) ([]files.File, error) {
	_, to, err := parseMonth(name)
	if err != nil {
		return nil, err
	}
	o := datev.Office{Chart: c.Advisor.Chart, Advisor: c.Advisor.Office, Client: c.Advisor.Client, Name: c.Seller.Name, Made: b.Now()}
	by := map[string][]datev.Booking{}
	add := func(k datev.Booking) { m := k.Day.Format("2006-01"); by[m] = append(by[m], k) }
	contacts := map[int]datev.Contact{}
	var papers []datev.Paper
	sizes := map[string]int64{}
	people := map[int64]Partner{}
	account := func(id int64, customer bool) (int, error) {
		first := accounts.FirstSupplier
		if customer {
			first = accounts.FirstCustomer
		}
		if id == 0 {
			return first + diverse, nil
		}
		p, ok := people[id]
		if !ok {
			if p, err = b.partner(ctx, id); err != nil {
				return 0, err
			}
		}
		n, err := b.accountNumber(ctx, p, customer)
		if err != nil {
			return 0, err
		}
		if customer {
			p.Customer = n
		} else {
			p.Supplier = n
		}
		people[id] = p
		x := datev.Contact{Account: n, Party: p.Party}
		if !customer && len(p.IBANs) > 0 {
			x.IBAN = p.IBANs[0]
		}
		contacts[n] = x
		return n, nil
	}
	paper := func(id int64) (string, error) {
		if id == 0 {
			return "", nil
		}
		f, err := b.Files.Get(ctx, id)
		if err != nil {
			return "", err
		}
		g := datev.GUID(f.SHA256)
		if _, have := sizes[g]; !have {
			sizes[g] = f.Size
			papers = append(papers, datev.Paper{GUID: g, Name: f.Name, Data: func() ([]byte, error) { _, data, err := b.Files.Read(ctx, id); return data, err }})
		}
		return g, nil
	}

	docs, err := store.All[Document](ctx, b.DB, documentCols+`WHERE kind<>'quote' AND issued_at<>'' AND brought=0 AND handed='' AND day<=? ORDER BY day, id`, to.String())
	if err != nil {
		return nil, err
	}
	for _, d := range docs {
		n, err := account(d.Partner, true)
		if err != nil {
			return nil, err
		}
		file := d.PDF
		if file == 0 {
			file = d.XML
		}
		g, err := paper(file)
		if err != nil {
			return nil, err
		}
		if d.Step == sales.Part { // nothing is booked before the money comes
			if err := b.moveAdvance(ctx, o.Chart, d, func(sum amount.Cents, back bool, key vat.Key) {
				add(datev.Booking{Sum: sum, Credit: back, Account: accounts.Advance(o.Chart, key), Contra: n, Day: d.Doc.Date, Paper: d.Number, Text: "Abschlag berichtigt " + d.Doc.Buyer.Name, File: g})
			}); err != nil {
				return nil, err
			}
			if err := b.DB.Update(ctx, "document", d.ID, store.Set{"handed": name}); err != nil {
				return nil, err
			}
			continue
		}
		for _, x := range d.Doc.Totals().Groups {
			k := datev.Booking{Sum: x.Net + x.Tax, Account: n, Contra: accounts.Income(o.Chart, x.Vat), Day: d.Doc.Date, Paper: d.Number, Due: d.Doc.Due, Text: d.Doc.Buyer.Name, File: g}
			if x.Vat == vat.EUService || x.Vat == vat.EUGoods {
				k.VatID = d.Doc.Buyer.VatID
			}
			add(k)
		}
		if d.Kind == sales.Cancellation { // a discount on what is taken back is taken back as well
			was, err := b.document(ctx, d.Refers)
			if err != nil {
				return nil, err
			}
			came, err := b.came(ctx, was)
			if err != nil {
				return nil, err
			}
			if early := was.Paid - came; early > 0 {
				b.shareEarly(early, groupsOf(was), func(sum amount.Cents, key vat.Key) {
					add(datev.Booking{Sum: sum, Credit: true, Account: accounts.EarlyGiven(o.Chart, key), Contra: n, Day: d.Doc.Date, Paper: d.Number, Text: "Skonto zurück " + d.Doc.Buyer.Name, File: g})
				})
			}
		}
		// What was paid before the work was done is taken up now.
		for _, e := range d.Doc.Before {
			for _, x := range e.Groups {
				add(datev.Booking{Sum: x.Net + x.Tax, Account: accounts.Advance(o.Chart, x.Vat), Contra: n, Day: d.Doc.Date, Paper: d.Number, Text: "Abschlag " + e.Number + " " + d.Doc.Buyer.Name, File: g})
			}
		}
		if err := b.DB.Update(ctx, "document", d.ID, store.Set{"handed": name}); err != nil {
			return nil, err
		}
	}
	if err := b.bookLosses(ctx, o.Chart, name, to, account, add); err != nil {
		return nil, err
	}

	bills, err := store.All[Expense](ctx, b.DB, expenseCols+`WHERE state='ok' AND handed='' AND day<=? ORDER BY day, id`, to.String())
	if err != nil {
		return nil, err
	}
	for _, e := range bills {
		if e.guessed() || e.asks(expense.NoOccasion) {
			continue // it comes along once the account says what it cost, or someone what the meal was about
		}
		n, err := account(e.creditor(), false)
		if err != nil {
			return nil, err
		}
		g, err := paper(e.File)
		if err != nil {
			return nil, err
		}
		day, _ := sales.ParseDay(e.Day)
		what := b.bookedAs(ctx, e)
		beside, err := b.mealSlip(ctx, c, e)
		if err != nil {
			return nil, err
		}
		slip, err := paper(beside)
		if err != nil {
			return nil, err
		}
		for _, s := range e.Doc.Splits {
			if c.Tax.smallOn(e.Day) { // no tax comes back, so it is a cost like the rest
				s.Net, s.Vat = s.Gross(), 0
				if s.Tax == expense.Full || s.Tax == expense.Reduced || s.Tax == expense.Import {
					s.Tax = expense.None
				}
			}
			rest := s.Gross()
			posts := accounts.Cost(o.Chart, s)
			for i, p := range posts {
				sum := rest
				if i < len(posts)-1 {
					sum = s.Gross().Percent(p.Share)
				}
				rest -= sum
				g := g
				if i > 0 && slip != "" { // a booking carries one paper: the bill hangs on the first half, what it was about on the second
					g = slip
				}
				add(datev.Booking{Sum: sum, Credit: e.Doc.Credit, Account: p.Account, Contra: n, Key: p.Key, Day: day, Paper: e.Number, Due: e.Doc.Due, Text: what, File: g})
			}
		}
		if e.How == "cash" {
			add(datev.Booking{Sum: e.Doc.Gross, Credit: !e.Doc.Credit, Account: accounts.Cash.In(o.Chart), Contra: n, Day: day, Paper: e.Number, Text: what, File: g})
		}
		if err := b.DB.Update(ctx, "expense", e.ID, store.Set{"handed": name}); err != nil {
			return nil, err
		}
	}

	banks, err := b.accounts(ctx)
	if err != nil {
		return nil, err
	}
	bankAt := map[int64]int{}
	for i, a := range banks {
		bankAt[a.ID] = accounts.Bank.In(o.Chart) + 10*i
	}
	list, err := b.entries(ctx, `e.handed='' AND (e.state='done' OR l.id IS NOT NULL) AND e.day<=?`, to.String())
	if err != nil {
		return nil, err
	}
	slices.Reverse(list)
	pays, err := store.All[Payment](ctx, b.DB, paymentCols+`WHERE handed='' AND day<=? ORDER BY id`, to.String())
	if err != nil {
		return nil, err
	}
	ofEntry := map[int64][]Payment{}
	for _, p := range pays {
		ofEntry[p.Entry] = append(ofEntry[p.Entry], p)
	}
	settle := func(p Payment, money int, in bool, text string) (int, error) {
		day, _ := sales.ParseDay(p.Day)
		k := datev.Booking{Sum: p.Sum, Credit: !in, Account: money, Day: day, Text: text}
		if p.Document != 0 {
			d, err := b.document(ctx, p.Document)
			if err != nil {
				return 0, err
			}
			if k.Contra, err = account(d.Partner, true); err != nil {
				return 0, err
			}
			k.Paper = d.Number
			if d.Step == sales.Part {
				if k.File, err = paper(d.PDF); err != nil {
					return 0, err
				}
				groups, err := b.split(ctx, d, p)
				if err != nil {
					return 0, err
				}
				if money == 0 {
					// Nobody knows yet where the money lies. The advance and its tax are due all the same, so it
					// waits on the account for money under way.
					k.Account = accounts.Under.In(o.Chart)
				}
				for _, g := range groups {
					k := k
					k.Sum, k.Contra = (g.Net + g.Tax).Abs(), accounts.Advance(o.Chart, g.Vat)
					add(k)
				}
				return k.Contra, b.DB.Update(ctx, "payment", p.ID, store.Set{"handed": name})
			}
			if p.Early > 0 {
				b.shareEarly(p.Early, groupsOf(d), func(sum amount.Cents, key vat.Key) {
					add(datev.Booking{Sum: sum, Account: accounts.EarlyGiven(o.Chart, key), Contra: k.Contra, Day: day, Paper: d.Number, Text: "Skonto " + text})
				})
			}
		} else {
			e, err := b.expense(ctx, p.Expense)
			if err != nil {
				return 0, err
			}
			if k.Contra, err = account(e.creditor(), false); err != nil {
				return 0, err
			}
			k.Paper = e.Number
			if p.Early > 0 && len(e.Doc.Splits) > 0 {
				add(datev.Booking{Sum: p.Early, Account: k.Contra, Contra: accounts.EarlyTaken(o.Chart, e.Doc.Splits[0].Tax), Day: day, Paper: e.Number, Text: "Skonto " + text})
			}
		}
		if money != 0 {
			add(k)
		}
		return k.Contra, b.DB.Update(ctx, "payment", p.ID, store.Set{"handed": name})
	}
	for _, p := range ofEntry[0] { // without a movement: in cash, or on someone's word
		money := 0
		if p.How == "cash" {
			money = accounts.Cash.In(o.Chart)
		}
		in, err := b.comesIn(ctx, p)
		if err != nil {
			return nil, err
		}
		if _, err := settle(p, money, in, ""); err != nil {
			return nil, err
		}
	}
	for _, e := range list {
		day, _ := sales.ParseDay(e.Day)
		at := bankAt[e.Account]
		rest, contra := e.Sum, 0
		for _, p := range ofEntry[e.ID] {
			if contra, err = settle(p, at, e.Sum > 0, e.Name); err != nil {
				return nil, err
			}
			if e.Sum > 0 {
				rest -= p.Sum
			} else {
				rest += p.Sum
			}
		}
		if rest != 0 {
			what := e.what("de")
			if p, ok := accounts.Without(e.Purpose, e.Sum > 0); ok {
				contra = p.Pair.In(o.Chart)
			} else if contra == 0 { // a payment whose paper is lost: a cost without tax
				cat, _, _ := strings.Cut(e.Lost, " ")
				contra = accounts.Of(cat).In(o.Chart)
				what = "Beleg fehlt: " + what
			}
			add(datev.Booking{Sum: rest, Account: at, Contra: contra, Day: day, Text: what})
		}
		if err := b.DB.Update(ctx, "entry", e.ID, store.Set{"handed": name}); err != nil {
			return nil, err
		}
	}
	if len(by) == 0 {
		return nil, nil
	}

	var out []files.File
	put := func(name string, data []byte) error {
		f, err := b.keep(ctx, name, data)
		out = append(out, f)
		return err
	}
	var all []string
	for m := range by {
		all = append(all, m)
	}
	slices.Sort(all)
	for _, m := range all {
		from, end, _ := parseMonth(m)
		o.YearStart = sales.On(from.Year(), time.Month(max(1, c.Advisor.Start)), 1)
		if o.YearStart.After(from.Time) {
			o.YearStart = sales.On(from.Year()-1, o.YearStart.Month(), 1)
		}
		slices.SortStableFunc(by[m], func(a, b datev.Booking) int { return a.Day.Compare(b.Day.Time) })
		title := monthName(m, "de")
		file := "Buchungen"
		if m != name {
			title += " Nachtrag"
			file = "Buchungen_Nachtrag"
		}
		if err := put(fmt.Sprintf("EXTF_%s_%s.csv", file, m), datev.Bookings(o, title, from, end, by[m])); err != nil {
			return nil, err
		}
	}
	var persons []datev.Contact
	for _, x := range contacts {
		persons = append(persons, x)
	}
	slices.SortFunc(persons, func(a, b datev.Contact) int { return a.Account - b.Account })
	if len(persons) > 0 {
		if err := put(fmt.Sprintf("EXTF_Stammdaten_%s.csv", name), datev.Contacts(o, persons)); err != nil {
			return nil, err
		}
	}
	for i := 0; len(papers) > 0; i++ {
		n, size := 0, int64(0)
		for n < len(papers) && (n == 0 || size+sizes[papers[n].GUID] < mailLimit*9/10) {
			size += sizes[papers[n].GUID]
			n++
		}
		var zip bytes.Buffer
		if err := datev.Papers(&zip, o, "Belege "+monthName(name, "de"), papers[:n]); err != nil {
			return nil, err
		}
		file := "Belege_" + name
		if i > 0 || n < len(papers) {
			file += "_" + itoa(i+1)
		}
		if err := put(file+".zip", zip.Bytes()); err != nil {
			return nil, err
		}
		papers = papers[n:]
	}
	return out, nil
}

// creditor is who gets the money of a bill: the supplier, or whoever paid for us.
func (e Expense) creditor() int64 {
	if e.How == "person" && e.Person != 0 {
		return e.Person
	}
	return e.Partner
}

// moveAdvance takes an advance the tax advisor has already to another tax rate, when the part it was paid on
// was cancelled and written again with that rate.
func (b *Books) moveAdvance(ctx context.Context, chart accounts.Chart, d Document, add func(sum amount.Cents, back bool, key vat.Key)) error {
	if d.Replaces == 0 {
		return nil
	}
	was, err := b.document(ctx, d.Replaces)
	if err != nil {
		return err
	}
	l, err := store.All[Payment](ctx, b.DB, paymentCols+`WHERE document=? AND carried AND handed<>'' ORDER BY id`, d.ID)
	if err != nil {
		return err
	}
	for _, p := range l {
		before, err := b.split(ctx, was, p)
		if err != nil {
			return err
		}
		after, err := b.split(ctx, d, p)
		if err != nil {
			return err
		}
		if slices.EqualFunc(before, after, func(x, y sales.Group) bool {
			return accounts.Advance(chart, x.Vat) == accounts.Advance(chart, y.Vat) && x.Net == y.Net && x.Tax == y.Tax
		}) {
			continue
		}
		for _, g := range before {
			add(g.Net+g.Tax, false, g.Vat)
		}
		for _, g := range after {
			add(g.Net+g.Tax, true, g.Vat)
		}
	}
	return nil
}

// comesIn says whether a payment brings money: from a customer, or back from a supplier.
func (b *Books) comesIn(ctx context.Context, p Payment) (bool, error) {
	if p.Document != 0 {
		d, err := b.document(ctx, p.Document)
		return d.Kind != sales.Cancellation, err
	}
	e, err := b.expense(ctx, p.Expense)
	return e.Doc.Credit, err
}

func groupsOf(d Document) []sales.Group { return d.Doc.Own() }

// bookLosses books what was given up of invoices, which brings its tax back, and what came after all.
func (b *Books) bookLosses(ctx context.Context, c accounts.Chart, name string, to sales.Day, account func(int64, bool) (int, error), add func(datev.Booking)) error {
	l, err := store.All[struct {
		ID       int64        `json:"id"`
		Document int64        `json:"document"`
		Day      string       `json:"day"`
		Sum      amount.Cents `json:"sum"`
	}](ctx, b.DB, `SELECT id, document, day, sum FROM loss WHERE handed='' AND day<=? ORDER BY day, id`, to.String())
	if err != nil {
		return err
	}
	for _, x := range l {
		d, err := b.document(ctx, x.Document)
		if err != nil {
			return err
		}
		if d.Step != sales.Part { // a part that nobody paid was never booked
			n, err := account(d.Partner, true)
			if err != nil {
				return err
			}
			day, _ := sales.ParseDay(x.Day)
			for _, g := range d.Doc.Received(x.Sum) {
				add(datev.Booking{Sum: g.Net + g.Tax, Account: accounts.BadDebt(c, g.Vat), Contra: n, Day: day, Paper: d.Number, Text: "Forderungsausfall " + d.Doc.Buyer.Name})
			}
		}
		if err := b.DB.Update(ctx, "loss", x.ID, store.Set{"handed": name}); err != nil {
			return err
		}
	}
	return nil
}

// shareEarly spreads a discount over the taxes of an invoice.
func (b *Books) shareEarly(sum amount.Cents, groups []sales.Group, f func(amount.Cents, vat.Key)) {
	var all amount.Cents
	for _, g := range groups {
		all += g.Net + g.Tax
	}
	rest := sum
	for i, g := range groups {
		part := rest
		if i < len(groups)-1 && all != 0 {
			part = amount.Cents(amount.MulDiv(int64(sum), int64(g.Net+g.Tax), int64(all)))
		}
		rest -= part
		f(part, g.Vat)
	}
}

// closeMonths looks after the last month once it is over: a complete one goes to the tax advisor,
// and by the eighth also one with gaps, because the tax return is due on the tenth.
func (b *Books) closeMonths(ctx context.Context) error {
	c, err := b.company(ctx)
	if err != nil {
		return err
	}
	today := b.Today()
	if today.Day() < 2 || c.Advisor.Email == "" {
		return nil
	}
	name := outlook.Later(sales.On(today.Year(), today.Month(), 1), -1).Format("2006-01")
	v, err := b.month(ctx, name)
	if err != nil || v.HandedAt != "" || v.Papers+v.Bills+v.Entries == 0 {
		return err
	}
	in := handIn{Month: name}
	if v.State == "ready" && c.Alone.Months {
		ctx := store.Begin(ctx, &store.Act{Op: "handOverMonth", Title: text("Monat an die Steuerberatung gegeben", "Handed a month to the tax advisor"), Lasting: "Die Steuerberatung hat die Unterlagen."})
		if err := b.handOver(ctx, in); err == nil {
			return nil
		}
	}
	who := c.Advisor.Name
	if who == "" {
		who = c.Advisor.Email
	}
	p := desk.Proposal{Op: "handOverMonth", Kind: "month", Ref: "month/" + name, Rank: 40}
	de, en := monthName(name, "de"), monthName(name, "en")
	switch {
	case v.State == "ready":
		return b.propose(ctx, p, in, text(de+" an "+who+" schicken", "Send "+en+" to "+who),
			text(fmt.Sprintf("Der Monat ist vollständig: %d Rechnungen, %d Belege, jede Bewegung auf dem Konto ist erklärt.", v.Papers, v.Bills), fmt.Sprintf("The month is complete: %d invoices, %d bills, every movement on the account is explained.", v.Papers, v.Bills)),
			text("Die Steuerberatung wartet. Die Meldung ans Finanzamt ist meist am 10. fällig.", "The tax advisor waits. The return to the tax office is usually due on the 10th."))
	case today.Day() >= 8 && today.Day() < 25:
		return b.propose(ctx, p, in, text(de+" an "+who+" schicken, auch wenn etwas fehlt", "Send "+en+" to "+who+", even with gaps"),
			text(counted(v.Missing, "Eine Sache fehlt noch, ", "%d Sachen fehlen noch, ")+"die reiche ich nach. Die Meldung ans Finanzamt ist meist am 10. fällig.", counted(v.Missing, "One thing is missing, ", "%d things are missing, ")+"I will hand them in later. The return to the tax office is usually due on the 10th."),
			text("Die Steuerberatung kann den Monat nicht melden.", "The tax advisor cannot report the month."))
	}
	return nil
}
