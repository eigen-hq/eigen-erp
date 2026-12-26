package books

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/accounts"
	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/table"
	"github.com/eigen-hq/eigen-kit/words"
)

// The lists of the app as a table to download: people sort, add up and pass on in Excel what no page of
// ours shows the way they need it.

type exportListIn struct {
	List     string   `json:"list" jsonschema:"sales (quotes and invoices), expenses, account (movements), customers, suppliers or prices"`
	Kind     string   `json:"kind,omitempty" jsonschema:"for sales: quote, invoice or cancellation"`
	State    string   `json:"state,omitempty" jsonschema:"as in listDocuments, listExpenses or listEntries"`
	Partner  int64    `json:"partner,omitempty"`
	Project  int64    `json:"project,omitempty"`
	Category Category `json:"category,omitempty"`
	Account  int64    `json:"account,omitempty"`
	Way      string   `json:"way,omitempty" jsonschema:"for account: in or out"`
	From     string   `json:"from,omitempty" jsonschema:"on or after this day"`
	To       string   `json:"to,omitempty" jsonschema:"on or before this day"`
	Text     string   `json:"text,omitempty"`
}

func (b *Books) tableOps() {
	op.Add(b.R, op.Op{Name: "exportList", Kind: op.Read, Rare: true, Title: text("Liste als Tabelle", "A list as a table"),
		About: `A list as a table with all its columns, for someone who wants it in Excel: quotes and invoices, expenses, the movements on the account, customers, suppliers or prices, narrowed like the list itself. To hand it over give them the link /api/table/exportList.xlsx?in={"list":"sales","from":"2026-01-01"} with what comes after in= URL-encoded; .csv works too. To look something up yourself use the lists (listDocuments, listExpenses, listEntries), they are shorter.`},
		b.exportList)
}

func (b *Books) exportList(ctx context.Context, in exportListIn) (table.Sheet, error) {
	switch in.List {
	case "sales":
		return b.salesTable(ctx, in)
	case "expenses":
		return b.expensesTable(ctx, in)
	case "account":
		return b.accountTable(ctx, in)
	case "customers", "suppliers":
		return b.partnersTable(ctx, in)
	case "prices":
		return b.pricesTable(ctx, in)
	}
	return table.Sheet{}, fault.Bad("Diese Liste kenne ich nicht. | Es gibt sie für Einnahmen, Ausgaben, Konto, Kunden, Lieferanten und Preise. | Nenn mir eine davon.", "I do not know this list. | There is one for sales, expenses, the account, customers, suppliers and prices. | Name one of them.")
}

// columns starts a table: German and English names in turns.
func columns(lang, de, en string, names ...string) table.Sheet {
	s := table.Sheet{Name: text(de, en).In(lang), Rows: [][]any{}}
	for i := 0; i < len(names); i += 2 {
		s.Head = append(s.Head, text(names[i], names[i+1]).In(lang))
	}
	return s
}

func money(c amount.Cents) table.Amount { return table.Amount(c) }

// dayCell is a day or an empty cell.
func dayCell(day string) any {
	if len(day) < 10 {
		return nil
	}
	return table.Date(day[:10])
}

var stands = map[string]words.T{
	draft: text("Entwurf", "Draft"), open: text("Offen", "Open"), paid: text("Bezahlt", "Paid"), cancelled: text("Storniert", "Cancelled"), lost: text("Aufgegeben", "Given up"), merged: text("In der Schlussrechnung", "In the final invoice"),
	sent: text("Verschickt", "Sent"), accepted: text("Angenommen", "Accepted"), declined: text("Abgelehnt", "Declined"),
	"reading": text("Wird gelesen", "Being read"), "look": text("Anzusehen", "To look at"), "gone": text("Verworfen", "Discarded"),
}

func (b *Books) salesTable(ctx context.Context, in exportListIn) (table.Sheet, error) {
	lang := b.lang(ctx)
	s := columns(lang, "Angebote und Rechnungen", "Quotes and invoices", "Nummer", "Number", "Art", "Kind", "Datum", "Date", "Kunde", "Customer", "Titel", "Title", "Netto", "Net", "Umsatzsteuer", "VAT", "Brutto", "Gross",
		"Bezahlt", "Paid", "Offen", "Open", "Fällig", "Due", "Bezahlt am", "Paid on", "Gültig bis", "Valid until", "Status", "Status")
	l, _, err := b.findDocuments(ctx, wholeList, documentQuery{Kind: in.Kind, State: in.State, Partner: in.Partner, Project: in.Project, From: in.From, To: in.To})
	for _, d := range l {
		if !finds(in.Text, d.Gross, d.Name, d.Title, d.Number) { // in what the table shows, unlike the search for a line
			continue
		}
		var got, rest, paidOn, due, until any
		if d.Kind == sales.Quote {
			until = dayCell(d.Due)
		} else {
			due = dayCell(d.Due)
		}
		if d.Kind != sales.Quote && d.State != draft {
			got = money(d.Paid)
			if rest = money(0); d.State == open {
				rest = money(d.Gross - d.Paid)
			} else if d.State == paid {
				paidOn = dayCell(d.PaidOn)
			}
		}
		state := stands[d.State].In(lang)
		if d.Late > 0 {
			state = text("Überfällig", "Overdue").In(lang)
		}
		s.Rows = append(s.Rows, []any{d.Number, paper.NameOf(d.Kind, d.Step, lang), dayCell(d.Day), d.Name, d.Title, money(d.Net), money(d.Gross - d.Net), money(d.Gross), got, rest, due, paidOn, until, state})
	}
	return s, err
}

func (b *Books) expensesTable(ctx context.Context, in exportListIn) (table.Sheet, error) {
	lang := b.lang(ctx)
	s := columns(lang, "Ausgaben", "Expenses", "Datum", "Date", "Von", "From", "Nummer", "Number", "Wofür", "What for", "Art", "Kind", "Netto", "Net", "Umsatzsteuer", "VAT", "Brutto", "Gross", "Bezahlt", "Paid", "Offen", "Open",
		"Fällig", "Due", "Ausgelegt von", "Paid by", "Status", "Status")
	state := in.State
	if state == "look" {
		state = "" // what is still being read is about to be looked at
	}
	l, _, err := b.findExpenses(ctx, wholeList, expenseQuery{State: state, Partner: in.Partner, Project: in.Project, Category: in.Category, From: in.From, To: in.To})
	if err != nil {
		return s, err
	}
	taxes, err := store.All[struct {
		ID    int64        `json:"id"`
		Vat   amount.Cents `json:"vat"`
		Kinds string       `json:"kinds"`
	}](ctx, b.DB, `SELECT e.id, `+splitSum("vat")+` AS vat, group_concat(DISTINCT coalesce(s.value->>'$.category','')) AS kinds FROM expense e, json_each(e.doc,'$.splits') s GROUP BY e.id`)
	if err != nil {
		return s, err
	}
	at := map[int64]int{}
	for i, t := range taxes {
		at[t.ID] = i
	}
	for _, e := range l {
		if in.State == "look" && e.State == fine || !finds(in.Text, e.Gross, e.Name, e.Text, e.Number) {
			continue
		}
		var tax amount.Cents
		var kinds []string
		if i, ok := at[e.ID]; ok {
			tax = taxes[i].Vat
			for k := range strings.SplitSeq(taxes[i].Kinds, ",") {
				if k != "" {
					kinds = append(kinds, accounts.Of(k).Name[lang])
				}
			}
		}
		state := stands[e.State]
		if e.State == fine {
			if state = stands[open]; e.Paid == e.Gross {
				state = stands[paid]
			}
		}
		s.Rows = append(s.Rows, []any{dayCell(e.Day), e.Name, e.Number, e.Text, strings.Join(kinds, ", "), money(e.Gross - tax), money(tax), money(e.Gross), money(e.Paid), money(e.Gross - e.Paid), dayCell(e.Due), e.Person, state.In(lang)})
	}
	return s, nil
}

func (b *Books) accountTable(ctx context.Context, in exportListIn) (table.Sheet, error) {
	lang := b.lang(ctx)
	s := columns(lang, "Kontobewegungen", "Bank transactions", "Datum", "Date", "Name", "Name", "Verwendungszweck", "Text", "Betrag", "Amount", "Gehört zu", "Belongs to", "Konto", "Account")
	l, _, err := b.findEntries(ctx, wholeList, entryQuery{Account: in.Account, State: in.State, From: in.From, To: in.To, Text: in.Text})
	if err != nil {
		return s, err
	}
	banks, err := b.accounts(ctx)
	if err != nil {
		return s, err
	}
	for _, e := range l {
		if in.Way == "in" && e.Sum < 0 || in.Way == "out" && e.Sum > 0 {
			continue
		}
		var to []string
		for _, p := range e.Papers {
			to = append(to, p.Name)
		}
		if len(to) == 0 && e.Says != "" {
			to = append(to, e.Says)
		}
		name := ""
		if i := slices.IndexFunc(banks, func(a Account) bool { return a.ID == e.Account }); i >= 0 {
			name = banks[i].Name
		}
		s.Rows = append(s.Rows, []any{dayCell(e.Day), e.Name, e.Text, money(e.Sum), strings.Join(to, ", "), name})
	}
	return s, nil
}

// partnersTable has the columns the import knows, so a list can go to Excel and come back.
func (b *Books) partnersTable(ctx context.Context, in exportListIn) (table.Sheet, error) {
	lang := b.lang(ctx)
	number, de, en := "customer", "Kunden", "Customers"
	year, before := strconv.Itoa(b.Today().Year()), strconv.Itoa(b.Today().Year()-1)
	s := columns(lang, de, en, "Kundennummer", "Customer number", "Name", "Name", "Ansprechpartner", "Contact", "Straße", "Street", "PLZ", "Postcode", "Ort", "City", "Land", "Country", "E-Mail", "E-mail", "Telefon", "Phone", "USt-IdNr.", "VAT ID", "In Rechnung gestellt "+year, "Billed in "+year, "In Rechnung gestellt "+before, "Billed in "+before, "Offen", "Open")
	if in.List == "suppliers" {
		number = "supplier"
		s = columns(lang, "Lieferanten", "Suppliers", "Lieferantennummer", "Supplier number", "Name", "Name", "Ansprechpartner", "Contact", "Straße", "Street", "PLZ", "Postcode", "Ort", "City", "Land", "Country", "E-Mail", "E-mail", "Telefon", "Phone", "USt-IdNr.", "VAT ID", "Ausgegeben "+year, "Spent in "+year, "Ausgegeben "+before, "Spent in "+before, "Offen", "Open")
	}
	l, err := b.findPartners(ctx, number, in.Text, "")
	if err != nil {
		return s, err
	}
	parties, err := store.All[struct {
		ID     int64       `json:"id"`
		Number *int        `json:"number"`
		Party  sales.Party `json:"party" db:"party,json"`
	}](ctx, b.DB, `SELECT id, `+number+` AS number, party FROM partner WHERE gone=0`)
	at := map[int64]int{}
	for i, p := range parties {
		at[p.ID] = i
	}
	slices.SortFunc(l, func(a, b PartnerLine) int { return cmp.Compare(table.Fold(a.Name), table.Fold(b.Name)) })
	for _, line := range l {
		p := parties[at[line.ID]]
		sum, last, rest := line.Sold, line.SoldBefore, line.Owes
		if in.List == "suppliers" {
			sum, last, rest = line.Spent, line.SpentBefore, line.Owed
		}
		s.Rows = append(s.Rows, []any{p.Number, line.Name, p.Party.Contact, p.Party.Street, p.Party.Zip, p.Party.City, p.Party.Country, p.Party.Email, p.Party.Phone, p.Party.VatID, money(sum), money(last), money(rest)})
	}
	return s, err
}

func (b *Books) pricesTable(ctx context.Context, in exportListIn) (table.Sheet, error) {
	lang := b.lang(ctx)
	s := columns(lang, "Preise", "Prices", "Bezeichnung", "Name", "Beschreibung", "Description", "Einheit", "Unit", "Preis netto", "Net price", "USt-Satz", "VAT rate", "Zuletzt berechnet", "Last billed")
	c, err := b.company(ctx)
	if err != nil {
		return s, err
	}
	l, err := b.prices(ctx, in.Partner)
	for _, p := range l {
		if p.has(in.Text) {
			tax := ""
			if k := cmp.Or(p.Vat, c.Tax.Usual, vat.Full); k == vat.Exempt {
				tax = text("steuerfrei", "exempt").In(lang)
			} else if t, ok := vat.Of(k); ok && !c.Tax.Small {
				tax = t.Short[lang]
			}
			s.Rows = append(s.Rows, []any{p.Title, p.Text, sales.UnitOf(p.Unit).One[lang], money(p.Price), tax, dayCell(p.Last)})
		}
	}
	return s, err
}
