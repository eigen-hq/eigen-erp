package books

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/accounts"
	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// States of an expense.
const (
	reading = "reading"
	look    = "look" // a person has to look before it is paid
	fine    = "ok"
	gone    = "gone"
)

// Expense is a bill or a receipt we got.
type Expense struct {
	ID       int64        `json:"id"`
	State    string       `json:"state" jsonschema:"reading, look (a person has to), ok or gone"`
	Partner  int64        `json:"partner,omitempty" jsonschema:"the supplier"`
	Project  int64        `json:"project,omitempty"`
	Number   string       `json:"number,omitempty"`
	Day      string       `json:"day,omitempty"`
	Due      string       `json:"due,omitempty"`
	Gross    amount.Cents `json:"gross" jsonschema:"with tax; below zero when money comes back"`
	Paid     amount.Cents `json:"paid"`
	How      string       `json:"how" jsonschema:"transfer: we pay it; card: it leaves the account by itself (card, direct debit); cash; person: someone paid for the company and gets it back"`
	Person   int64        `json:"person,omitempty" jsonschema:"who paid for the company"`
	Doc      expense.Doc  `json:"doc" db:"doc,json"`
	Findings []Finding    `json:"findings" db:"findings,json"`
	File     int64        `json:"file,omitempty"`
	SHA      string       `json:"-" db:"sha"`
	Pages    []int64      `json:"pages" db:"pages,json" jsonschema:"pictures of its pages, by file"`
	Source   string       `json:"source,omitempty" jsonschema:"upload, hand, or the mail address it came to"`
	Sender   string       `json:"sender,omitempty"`
	Forged   bool         `json:"forged,omitempty" jsonschema:"the mail server found that the mail it came with is not from the address it names"`
	ReadBy   string       `json:"readBy,omitempty" db:"read_by" jsonschema:"data: it was an e-invoice; model; person; staff: whoever handed it in typed it, so somebody looks at it first"`
	Giver    string       `json:"-" db:"giver"` // their sign-in
	Asked    string       `json:"asked,omitempty" jsonschema:"since when the colleague who handed it in is asked for what is missing; after three days somebody who keeps the books is"`
	Note     string       `json:"note,omitempty"`
	Handed   string       `json:"handed,omitempty"`
	At       string       `json:"at"`
}

const expenseCols = `SELECT id, state, partner, project, number, day, due, gross, paid, how, person, doc, findings, file, sha, pages, source, sender, forged, giver, asked, read_by, note, handed, at FROM expense `

// Finding is something about a paper someone should know.
type Finding struct {
	expense.Finding
	// Fine: a person looked and said it is all right.
	Fine bool   `json:"fine,omitempty" jsonschema:"a person looked and it is all right"`
	Says string `json:"says" jsonschema:"what it is, for the person"`
}

// ExpenseLine is one of a list.
type ExpenseLine struct {
	ID       int64        `json:"id"`
	State    string       `json:"state"`
	Partner  int64        `json:"partner,omitempty"`
	Name     string       `json:"name"`
	Project  int64        `json:"project,omitempty"`
	Number   string       `json:"number,omitempty"`
	Text     string       `json:"text,omitempty"`
	Category Category     `json:"category,omitempty"`
	Kinds    []Category   `json:"kinds,omitempty" db:"kinds,json" jsonschema:"all of its kinds of cost, where there are several parts"`
	Day      string       `json:"day,omitempty"`
	Due      string       `json:"due,omitempty"`
	Gross    amount.Cents `json:"gross"`
	Paid     amount.Cents `json:"paid"`
	How      string       `json:"how"`
	Person   string       `json:"person,omitempty" jsonschema:"who paid for the company"`
	Page     int64        `json:"page,omitempty" jsonschema:"a picture of its first page, by file"`
	Findings int          `json:"findings,omitempty"`
	Handed   string       `json:"handed,omitempty"`
	Billed   int64        `json:"billed,omitempty" jsonschema:"the customer's invoice it is billed on with"`
	At       string       `json:"at"`
	Asked    string       `json:"asked,omitempty" jsonschema:"the colleague who handed it in and is asked first for what is missing"`
	Currency string       `json:"currency,omitempty" jsonschema:"when the paper is not in euros"`
	Printed  amount.Cents `json:"printed,omitempty" jsonschema:"the sum on it, in that currency"`
	Guess    bool         `json:"guess,omitempty" jsonschema:"gross is an estimate until the payment is found on the account"`
}

// billsOut is a list of bills and receipts.
type billsOut struct {
	Expenses []ExpenseLine `json:"expenses"`
	More     bool          `json:"more,omitempty" jsonschema:"there are older ones: narrow it to see them"`
}

const expenseLines = `SELECT e.id, e.state, e.partner, coalesce(p.name, nullif(e.doc->>'$.supplier.name',''), iif(coalesce(e.doc->>'$.text','')='', f.name, NULL), '') AS name, e.project, e.number, coalesce(e.doc->>'$.text','') AS text,
  coalesce(e.doc->>'$.splits[0].category','') AS category, (SELECT json_group_array(DISTINCT s.value->>'$.category') FROM json_each(e.doc,'$.splits') s) AS kinds, e.day, e.due, e.gross, e.paid, e.how, coalesce(w.name,'') AS person, coalesce(e.pages->>'$[0]',0) AS page,
  (SELECT count(*) FROM json_each(e.findings) x WHERE x.value->>'$.fine' IS NULL) AS findings, e.handed, e.billed, e.at,
  CASE WHEN e.asked<>'' THEN coalesce((SELECT name FROM kit_person WHERE sub=e.giver),'') ELSE '' END AS asked,
  CASE WHEN e.doc->'$.foreign' IS NOT NULL THEN e.doc->>'$.currency' ELSE '' END AS currency, CAST(round(coalesce(e.doc->>'$.foreign.gross',0)*100) AS INTEGER) AS printed,
  e.doc->'$.foreign' IS NOT NULL AND e.how IN ('card','transfer') AND coalesce(e.doc->>'$.foreign.by','') NOT IN ('bank','said') AS guess
  FROM expense e LEFT JOIN partner p ON p.id=e.partner LEFT JOIN partner w ON w.id=e.person LEFT JOIN kit_file f ON f.id=e.file `

func (b *Books) expenses(ctx context.Context, where string, args ...any) ([]ExpenseLine, error) {
	l, _, err := b.expensesUpTo(ctx, onePage, where, args...)
	return l, err
}

func (b *Books) expensesUpTo(ctx context.Context, most int, where string, args ...any) ([]ExpenseLine, bool, error) {
	l, err := store.All[ExpenseLine](ctx, b.DB, expenseLines+`WHERE `+where+` ORDER BY CASE e.state WHEN 'reading' THEN 0 WHEN 'look' THEN 1 ELSE 2 END, e.day DESC, e.id DESC LIMIT `+itoa(most+1), args...)
	return l[:min(most, len(l))], len(l) > most, err
}

// expenseQuery narrows a list of bills.
type expenseQuery struct {
	State    string   `json:"state,omitempty" jsonschema:"reading, look (somebody has to look at it first), ok, unpaid (of those that are ok) or gone; left out: all but gone"`
	Partner  int64    `json:"partner,omitempty"`
	Project  int64    `json:"project,omitempty"`
	Category Category `json:"category,omitempty"`
	From     string   `json:"from,omitempty"`
	To       string   `json:"to,omitempty"`
	Text     string   `json:"text,omitempty" jsonschema:"words that all stand in the supplier's name, the number, what it is for or the note, or the beginning of the sum"`
}

func (b *Books) findExpenses(ctx context.Context, most int, in expenseQuery) ([]ExpenseLine, bool, error) {
	return b.expensesUpTo(ctx, most, `(?1='' AND e.state<>'gone' OR e.state=?1 OR ?1='unpaid' AND e.state='ok' AND e.gross<>e.paid AND e.how<>'cash') AND (?2=0 OR e.partner=?2) AND (?3=0 OR e.project=?3)
		AND (?4='' OR EXISTS (SELECT 1 FROM json_each(e.doc,'$.splits') s WHERE s.value->>'$.category'=?4)) AND e.day>=?5 AND (?6='' OR e.day<=?6)
		AND finds(?7, e.gross, coalesce(p.name, nullif(e.doc->>'$.supplier.name',''), f.name), e.number, e.doc->>'$.text', e.note)`,
		in.State, in.Partner, in.Project, string(in.Category), in.From, in.To, in.Text)
}

// ExpenseView is one with everything around it.
type ExpenseView struct {
	Expense
	Name     string    `json:"name" jsonschema:"the supplier"`
	Payer    string    `json:"payer,omitempty" jsonschema:"who paid for the company"`
	From     string    `json:"from,omitempty" jsonschema:"the colleague who handed it in themselves"`
	Payments []Payment `json:"payments"`
	// Pay is how it can be paid, when it still has to be.
	Pay *Payable `json:"pay,omitempty"`
	// Call is for a bill with another account than before.
	Call string `json:"call,omitempty" jsonschema:"only when the money should go to another account than before: the supplier's number as we knew it before this bill, to call and ask"`
	// Trip is what someone gets back for a trip, line by line.
	Trip *TripView `json:"trip,omitempty"`
}

// ExpenseInfo is what a person can say about an expense.
type ExpenseInfo struct {
	Supplier sales.Party     `json:"supplier,omitzero"`
	Number   string          `json:"number,omitempty" jsonschema:"the number on the paper"`
	Date     sales.Day       `json:"date,omitzero"`
	Due      sales.Day       `json:"due,omitzero"`
	Early    sales.Early     `json:"early,omitzero" jsonschema:"a discount for paying soon that the paper offers (Skonto): rate and days from its date"`
	Text     string          `json:"text,omitempty" jsonschema:"in a few words what it is for"`
	Gross    amount.Cents    `json:"gross" jsonschema:"the whole sum with tax as it is printed, in the currency of the paper, always above zero"`
	Currency string          `json:"currency,omitempty" jsonschema:"three letters, when the paper is not in euros; gross and splits are then in it"`
	Euros    amount.Cents    `json:"euros,omitempty" jsonschema:"only for another currency: what it really cost in euros, when someone knows. Never work it out: paid by card or transfer it comes by itself with the payment on the account"`
	Rate     amount.Course   `json:"rate,omitempty" jsonschema:"only for another currency, when the paper or a person says it: how much of the currency one euro is. It makes an estimate until the payment is found; left out there is a rough one"`
	Splits   []expense.Split `json:"splits,omitempty" jsonschema:"its parts by kind of cost and tax, each with net and vat or with gross; left out with one category and tax the sum is split by itself"`
	Category Category        `json:"category,omitempty" jsonschema:"what it is for, when it is one thing"`
	Tax      expense.Tax     `json:"tax,omitempty" jsonschema:"19, 7, none, reverse (a service from abroad, we owe the tax), eu-goods or import (the import VAT customs took, Einfuhrumsatzsteuer: all of the sum is tax and comes back; duty is none); left out, a new expense gets what is usual for its kind: say it when the paper or the person says it"`
	Credit   bool            `json:"credit,omitempty" jsonschema:"money comes back to us"`
	IBAN     string          `json:"iban,omitempty"`
	How      string          `json:"how,omitempty" jsonschema:"transfer, card (card or direct debit), cash, or person (someone paid for the company)"`
	Person   int64           `json:"person,omitempty" jsonschema:"who paid for the company, a contact with staff set"`
	Project  int64           `json:"project,omitempty"`
	Note     string          `json:"note,omitempty"`
	Occasion string          `json:"occasion,omitempty" jsonschema:"only for a business meal (category entertainment): what it was about, such as: Abstimmung neue Website. Without it and the guests the tax office does not accept the meal. Never make it up: ask"`
	Guests   string          `json:"guests,omitempty" jsonschema:"only for a business meal: the names of all who took part, our own people too, with their companies"`
}

func (e Expense) info() ExpenseInfo {
	d := e.Doc.Printed()
	in := ExpenseInfo{Supplier: d.Supplier, Number: d.Number, Date: d.Date, Due: d.Due, Early: d.Early, Text: d.Text, Gross: d.Gross, Splits: d.Splits, Credit: d.Credit, IBAN: d.IBAN, How: e.How, Person: e.Person, Project: e.Project, Note: e.Note}
	if d.Abroad() {
		in.Currency = d.Currency
		if d.Foreign != nil {
			in.Euros, in.Rate = d.Foreign.Euros, d.Foreign.Quote
		}
	}
	if d.Meal != nil {
		in.Occasion, in.Guests = d.Meal.Occasion, d.Meal.Guests
	}
	return in
}

// Taken is what became of a file.
type Taken struct {
	File    int64  `json:"file"`
	Kind    string `json:"kind" jsonschema:"expense, statement, or twin when we have it already"`
	Expense int64  `json:"expense,omitempty"`
	// New movements of a statement.
	New  int `json:"new,omitempty" jsonschema:"movements that were not known yet"`
	Seen int `json:"seen,omitempty" jsonschema:"movements on the statement"`
}

func (b *Books) expenseOps() {
	type taken struct {
		Files []Taken `json:"files"`
	}
	type takeIn struct {
		Files   []int64 `json:"files" jsonschema:"uploaded files, by number"`
		Project int64   `json:"project,omitempty" jsonschema:"the project it was bought for"`
		Person  int64   `json:"person,omitempty" jsonschema:"who paid it for the company, a contact with staff set"`
		Note    string  `json:"note,omitempty"`
	}
	op.Add(b.R, op.Op{Name: "takeIn", Kind: op.Write, Later: true, Title: text("Papiere angenommen", "Took in papers"), Does: text("Papiere annehmen", "Take in papers"),
		About: "Takes files that were uploaded: bills, receipts, photos of them, e-invoices and bank statements. It sees by itself what each one is, reads, checks and sorts it, which takes a few seconds; getExpense then shows the result."},
		func(ctx context.Context, in takeIn) (taken, error) {
			var out taken
			for _, id := range in.Files {
				t, err := b.takeIn(ctx, id, "upload", "", store.Set{"project": null(in.Project), "person": null(in.Person), "note": in.Note})
				if err != nil {
					return out, err
				}
				out.Files = append(out.Files, t)
			}
			return out, nil
		}, op.May(func(ctx context.Context, in takeIn) error { return b.mayTake(ctx, in.Files...) }))
	op.Add(b.R, op.Op{Name: "listExpenses", Kind: op.Read, Title: text("Ausgaben ansehen", "See expenses"),
		About: "Bills and receipts, those to look at first, then the newest: from whom, what for, how much, whether it is paid, and in sums what all of them come to. Narrow it by state, supplier, project, category, days or words."},
		func(ctx context.Context, in expenseQuery) (billsOut, error) {
			l, more, err := b.findExpenses(ctx, onePage, in)
			return billsOut{l, more}, err
		})
	op.Add(b.R, op.Op{Name: "getExpense", Kind: op.Read, Title: text("Ausgabe ansehen", "See an expense"),
		About: "One bill or receipt: what it says, what we noticed about it, how it was or will be paid."},
		func(ctx context.Context, in billID) (ExpenseView, error) { return b.expenseView(ctx, in.ID) })
	op.Add(b.R, op.Op{Name: "createExpense", Kind: op.Write, Title: text("Ausgabe eingetragen", "Entered an expense"), Does: text("Ausgabe eintragen", "Enter an expense"),
		About: "Enters an expense there is no file for, such as a parking meter that gave no receipt. With a file use takeIn, for kilometres and days on the road createTrip."},
		func(ctx context.Context, in ExpenseInfo) (ExpenseView, error) {
			if err := badCoin(in.Currency); err != nil {
				return ExpenseView{}, err
			}
			id := int64(0)
			err := b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				var err error
				if id, err = b.DB.Insert(ctx, "expense", store.Set{"state": fine, "doc": "{}", "source": "hand", "read_by": "person", "at": b.stamp()}); err != nil {
					return err
				}
				if in.How == "" && in.Person != 0 {
					in.How = "person"
				}
				e, err := b.expense(ctx, id)
				if err != nil {
					return err
				}
				return b.said(ctx, e, in)
			})
			if err != nil {
				return ExpenseView{}, err
			}
			b.matchSoon(ctx)
			return b.expenseView(ctx, id)
		})
	op.Add(b.R, op.Op{Name: "updateExpense", Kind: op.Write, Title: text("Ausgabe geändert", "Changed an expense"), Does: text("Ausgabe ändern", "Change an expense"),
		About: "Corrects what was read from a bill or receipt, or says what it was for, how it was paid, for which project. Only what you name changes. What is said about a supplier's category is remembered for the next one. A business meal needs occasion and guests: ask for them when they are missing. A trip is changed with updateTrip."},
		edit(b, func(ctx context.Context, in struct {
			ID     int64              `json:"id" named:"bill"`
			Change Patch[ExpenseInfo] `json:"change"`
		}) (ExpenseView, error) {
			e, err := b.expense(ctx, in.ID)
			if err != nil {
				return ExpenseView{}, err
			}
			if e.Handed != "" && in.Change.beyond("note", "project") {
				return ExpenseView{}, handedStays()
			}
			if byAI(ctx) && e.newAccount() != "" && in.Change.beyond("note", "project", "text", "category") {
				return ExpenseView{}, needsYes("acceptAccount") // else the warning would go with the name
			}
			if byAI(ctx) && in.Change.beyond("note", "project", "text", "category") {
				if two, err := b.twoAccounts(ctx, e); err != nil {
					return ExpenseView{}, err
				} else if two {
					return ExpenseView{}, needsYes("chooseAccount") // else the question would go with the account
				}
			}
			if e.Doc.Trip != nil && in.Change.beyond("project", "note") {
				return ExpenseView{}, fault.New(409, "is-trip", "Das ist eine Reise. | Der Betrag ergibt sich aus Tagen und Kilometern, darum lässt er sich nicht eintragen. | Ändere die Reise selbst.", "This is a trip. | Its sum follows from days and kilometres, so it cannot be typed in. | Change the trip itself.").Then("updateTrip")
			}
			old := e.info()
			if !in.Change.Has("splits") && (in.Change.Has("gross") || in.Change.Has("category") || in.Change.Has("tax")) {
				// One thing changed: the split follows. With several parts the first one takes up a new sum.
				if len(old.Splits) > 0 {
					old.Category, old.Tax = Category(old.Splits[0].Category), old.Splits[0].Tax
				}
				if n := len(old.Splits); n > 1 && in.Change.Has("gross") && !in.Change.Has("tax") {
					old.Splits = slices.Clone(old.Splits)
					old.Splits[0].Net, old.Splits[0].Vat = 0, 0 // it gets what the others leave
				} else if n < 2 || in.Change.Has("tax") {
					old.Splits = nil
				}
			}
			info, err := in.Change.On(old)
			if err != nil {
				return ExpenseView{}, fault.Bad("Das passt hier nicht hinein. | Eine der Angaben hat nicht die richtige Form. | Sieh sie noch einmal durch.", "That does not fit in here. | One of the entries does not have the right form. | Look them over once more.").With(err)
			}
			if err := badCoin(info.Currency); err != nil {
				return ExpenseView{}, err
			}
			if in.Change.Has("gross") && info.Gross == 0 {
				return ExpenseView{}, fault.Bad("Wie hoch ist der Betrag? | Ohne ihn kann ich den Beleg nicht einsortieren. | Trag ein, was unten auf dem Beleg steht.", "What is the sum? | I cannot sort the paper without it. | Enter what it says at the bottom of the paper.")
			}
			if len(info.Splits) > 0 && in.Change.Has("category") {
				for i := range info.Splits {
					info.Splits[i].Category = string(info.Category)
				}
			}
			if err := b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error { return b.said(ctx, e, info) }); err != nil {
				return ExpenseView{}, err
			}
			b.matchSoon(ctx)
			return b.expenseView(ctx, in.ID)
		}))

	op.Add(b.R, op.Op{Name: "acceptExpense", Kind: op.Write, Decides: true, Title: text("Ausgabe geprüft", "Checked an expense"), Does: text("Sagen, dass ein Beleg stimmt", "Say that a bill is right"),
		About: "Says that what was noticed about a bill is all right after all, so it can be paid. The person decides that: they are asked, or the card about it waits on the stack. When it names another account than before, use acceptAccount."},
		func(ctx context.Context, in billID) (ExpenseView, error) {
			return b.acceptExpense(ctx, in.ID, false)
		})
	op.Add(b.R, op.Op{Name: "discardExpense", Kind: op.Write, Title: text("Beleg aussortiert", "Set a paper aside"), Does: text("Beleg aussortieren", "Set a paper aside"),
		About: "The paper is not ours, came twice or is no bill: it leaves the books. The file stays."},
		func(ctx context.Context, in struct {
			ID     int64  `json:"id" named:"bill"`
			Reason string `json:"reason,omitempty"`
		}) (struct{}, error) {
			e, err := b.expense(ctx, in.ID)
			if err != nil {
				return struct{}{}, err
			}
			if e.Handed != "" {
				return struct{}{}, handedStays()
			}
			store.Note(ctx, ref("expense", e.ID), b.billName(ctx, e))
			return struct{}{}, b.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
				if err := b.unpay(ctx, `expense=?`, e.ID); err != nil {
					return err
				}
				s := store.Set{"state": gone}
				if in.Reason != "" {
					s["note"] = strings.TrimSpace(e.Note + "\n" + in.Reason)
				}
				if err := b.DB.Update(ctx, "expense", e.ID, s); err != nil {
					return err
				}
				return b.drop(ctx, ref("expense", e.ID))
			})
		})
	op.Add(b.R, op.Op{Name: "listCategories", Kind: op.Read, Rare: true, Title: text("Arten von Ausgaben", "Kinds of expenses"),
		About: "The kinds of cost an expense can be, and what money without a paper can be for."},
		func(ctx context.Context, _ struct{}) (Kinds, error) {
			var k Kinds
			l := b.lang(ctx)
			uses, err := store.All[Kind](ctx, b.DB, `SELECT coalesce(s.value->>'$.category','') AS key, count(*) AS used FROM expense e, json_each(e.doc->'$.splits') s WHERE e.state='ok' GROUP BY 1`)
			if err != nil {
				return k, err
			}
			used := map[string]int{}
			for _, u := range uses {
				used[u.Key] = u.Used
			}
			for _, c := range accounts.Categories {
				k.Categories = append(k.Categories, Kind{Key: c.Key, Name: c.Name[l], Group: c.Group, Used: used[c.Key]})
			}
			for _, p := range accounts.Purposes {
				k.Purposes = append(k.Purposes, Kind{Key: p.Key, Name: p.Name[l], In: p.In})
			}
			return k, nil
		})
}

// Kind is a kind of cost or a purpose, in words.
type Kind struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Group string `json:"group,omitempty"`
	In    bool   `json:"in,omitempty" jsonschema:"money that comes in"`
	Used  int    `json:"used,omitempty" jsonschema:"how often it occurred here"`
}

// Kinds are all of them.
type Kinds struct {
	Categories []Kind `json:"categories"`
	Purposes   []Kind `json:"purposes"`
}

func handedStays() error {
	return fault.New(409, "handed-over", "Das liegt schon bei der Steuerberatung. | Was übergeben ist, bleibt auch hier stehen. | Sag dort Bescheid, sie buchen es um.", "The tax advisor already has this. | What was handed over stays here too. | Tell them, they will correct it.")
}

func (b *Books) someExpenses(ctx context.Context, where string, args ...any) ([]Expense, error) {
	return store.All[Expense](ctx, b.DB, expenseCols+`WHERE `+where+` ORDER BY day, id`, args...)
}

func (b *Books) expense(ctx context.Context, id int64) (Expense, error) {
	e, err := store.One[Expense](ctx, b.DB, expenseCols+`WHERE id=?`, id)
	if err != nil {
		return e, fault.Missing("Dieser Beleg", "This paper").With(err)
	}
	return e, nil
}

func (b *Books) expenseView(ctx context.Context, id int64) (ExpenseView, error) {
	e, err := b.expense(ctx, id)
	if err != nil {
		return ExpenseView{}, err
	}
	l := b.lang(ctx)
	for i := range e.Findings {
		e.Findings[i].Says = findingWords(e.Findings[i].Finding).In(l)
	}
	v := ExpenseView{Expense: e, Name: e.Doc.Supplier.Name}
	if e.Partner != 0 {
		if p, err := b.partner(ctx, e.Partner); err == nil {
			v.Name = p.Name
			if e.newAccount() != "" {
				v.Call = p.Party.Phone
			}
		}
	}
	if e.Person != 0 {
		if p, err := b.partner(ctx, e.Person); err == nil {
			v.Payer = p.Name
		}
	}
	if e.Giver != "" {
		v.From = b.nameOf(ctx, e.Giver)
	}
	if v.Payments, err = store.All[Payment](ctx, b.DB, paymentCols+`WHERE expense=? ORDER BY day, id`, id); err != nil {
		return v, err
	}
	if e.Doc.Trip != nil {
		x := b.tripView(e.trip(), *e.Doc.Money, l)
		v.Trip = &x
	}
	if e.State == fine {
		l, err := b.payables(ctx, id)
		if err != nil {
			return v, err
		}
		if len(l) > 0 {
			v.Pay = &l[0]
		}
	}
	return v, nil
}

// billName is how the log and the cards name a bill, in the language of whoever reads it.
func (b *Books) billName(ctx context.Context, e Expense) string {
	return text(b.billIn(ctx, e, "de"), b.billIn(ctx, e, "en")).Both()
}

func (b *Books) billIn(ctx context.Context, e Expense, lang string) string {
	name := e.Doc.Supplier.Name
	if name == "" && e.Doc.NoReceipt {
		name = e.Doc.Text
	} else if name == "" && e.File != 0 {
		if f, err := b.Files.Get(ctx, e.File); err == nil {
			name = f.Name
		}
	} else if name == "" {
		name = e.Sender
	}
	if p := printed(e.Doc, lang); p != "" && !e.Doc.Foreign.Final() {
		name += ", " + p
	} else if e.Doc.Gross != 0 {
		name += ", " + e.Doc.Gross.Text(lang, "EUR")
	}
	return name
}

// takeIn sees what a file is and starts what follows.
func (b *Books) takeIn(ctx context.Context, file int64, source, sender string, more store.Set) (Taken, error) {
	out := Taken{File: file}
	f, raw, err := b.Files.Read(ctx, file)
	if err != nil {
		return out, err
	}
	if st, err := bank.Read(raw); err == nil {
		if source != "upload" { // whoever knows our address could write our bank account
			return out, fault.New(403, "mailed-statement",
				"Kontoauszüge nehme ich nicht aus Mails. | Jeder könnte einen schicken. | Lade ihn bei der Bank und gib ihn mir hier.",
				"I do not take bank statements out of mails. | Anybody could send one. | Get it from the bank and hand it to me here.")
		}
		out.Kind = "statement"
		store.Note(ctx, "account", f.Name)
		if out.New, out.Seen, err = b.addStatements(ctx, st); err == nil {
			err = b.keepStatement(ctx, f, st)
		}
		b.matchSoon(ctx)
		return out, err
	}
	if !strings.HasPrefix(f.Mime, "image/") && f.Mime != "application/pdf" && !strings.Contains(f.Mime, "xml") && path.Ext(strings.ToLower(f.Name)) != ".xml" {
		return out, fault.New(415, "unknown-file",
			"Mit „"+f.Name+"“ kann ich nichts anfangen. | Ich lese PDF, Fotos, E-Rechnungen und Kontoauszüge. | Speichere es als PDF und gib es mir noch einmal.",
			"I can do nothing with \""+f.Name+"\". | I read PDFs, photos, e-invoices and bank statements. | Save it as a PDF and hand it to me again.")
	}
	if old, err := store.All[int64](ctx, b.DB, `SELECT id FROM expense WHERE sha=? AND state<>'gone' LIMIT 1`, f.SHA256); err != nil {
		return out, err
	} else if len(old) > 0 {
		out.Kind, out.Expense = "twin", old[0]
		return out, nil
	}
	s := store.Set{"state": reading, "doc": "{}", "file": file, "sha": f.SHA256, "source": source, "sender": sender, "at": b.stamp()}
	for k, v := range more {
		s[k] = v
	}
	if p, ok := s["person"]; ok && p != nil {
		s["how"] = "person"
	}
	out.Kind = "expense"
	err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		if out.Expense, err = b.DB.Insert(ctx, "expense", s); err != nil {
			return err
		}
		store.Note(ctx, ref("expense", out.Expense), f.Name)
		return b.Jobs.Add(ctx, "read", itoa(int(out.Expense)), documentID{out.Expense}, b.Now())
	})
	return out, err
}

// acceptExpense takes a paper as it is; account: also the new account it names.
func (b *Books) acceptExpense(ctx context.Context, id int64, account bool) (ExpenseView, error) {
	e, err := b.expense(ctx, id)
	if err != nil {
		return ExpenseView{}, err
	}
	if e.Handed != "" {
		return ExpenseView{}, handedStays()
	}
	if !account && e.newAccount() != "" {
		return ExpenseView{}, needsYes("acceptAccount")
	}
	if e.ReadBy == "" {
		return ExpenseView{}, fault.New(409, "unread", "Das hat noch niemand gelesen. | Betrag und Datum fehlen. | Trag sie ein, dann ist es erledigt.", "Nobody has read this yet. | Sum and date are missing. | Enter them, then it is done.").Then("updateExpense")
	}
	guess := e.Doc.Abroad() && !e.ours() && !e.Doc.Foreign.Final()
	if guess && e.Doc.Gross == 0 {
		return ExpenseView{}, needEuros(e.Doc, "updateExpense")
	}
	if byAI(ctx) {
		if !op.CanAsk(ctx) {
			return ExpenseView{}, fault.New(403, "needs-yes",
				"Das sieht sich ein Mensch an. | An dem Beleg stimmt etwas nicht. | Die Karte dazu liegt schon auf dem Stapel.",
				"A person looks at this. | Something about this bill is off. | The card about it is on the stack already: show it.")
		}
		l := b.lang(ctx)
		if err := op.Asked(ctx, op.Question{Title: words.Read(b.question(ctx, e).Both(), l), Text: e.readBill(l)}); err != nil {
			return ExpenseView{}, err
		}
		ctx = op.Granted(who.As(ctx, who.Page))
	}
	if guess {
		// Nobody will tell us better what it cost, so the estimate a person agreed to stands.
		e.Doc.Foreign.Euros = e.Doc.Gross
		e.Doc = e.Doc.Euros(expense.Said, e.Doc.Gross, 0)
	}
	store.Note(ctx, ref("expense", e.ID), b.billName(ctx, e))
	for i := range e.Findings {
		e.Findings[i].Fine = true
		// The account a person confirmed is the supplier's from now on.
		if e.Findings[i].Code == expense.NewIBAN && e.Partner != 0 {
			p, err := b.partner(ctx, e.Partner)
			if err != nil {
				return ExpenseView{}, err
			}
			if err := b.DB.Update(ctx, "partner", p.ID, store.Set{"ibans": union([]string{e.Findings[i].Seen}, p.IBANs)}); err != nil {
				return ExpenseView{}, err
			}
		}
	}
	if err := b.DB.Update(ctx, "expense", e.ID, store.Set{"state": fine, "findings": e.Findings, "doc": e.Doc}); err != nil {
		return ExpenseView{}, err
	}
	if err := b.drop(ctx, ref("expense", e.ID)); err != nil {
		return ExpenseView{}, err
	}
	if (e.Forged || e.ReadBy == byStaff) && e.Partner == 0 && e.Doc.Trip == nil { // now it is somebody's
		if e, err = b.expense(ctx, e.ID); err != nil {
			return ExpenseView{}, err
		}
		if err := b.judge(ctx, e, "", false); err != nil {
			return ExpenseView{}, err
		}
	}
	if err := b.dueAnew(ctx); err != nil {
		return ExpenseView{}, err
	}
	b.matchSoon(ctx)
	return b.expenseView(ctx, e.ID)
}

// said takes over what a person said about an expense, and learns from it.
func (b *Books) said(ctx context.Context, e Expense, in ExpenseInfo) error {
	was := e.Doc.Printed()
	d := was
	d.Foreign, d.Currency = nil, coin(in.Currency)
	d.Supplier, d.Number, d.Date, d.Due, d.Text, d.Gross, d.Splits, d.Credit, d.IBAN = in.Supplier, in.Number, in.Date, in.Due, in.Text, in.Gross.Abs(), in.Splits, in.Credit, in.IBAN
	if e.Doc.Before > 0 && d.Gross == e.Doc.Printed().Gross+e.Doc.Before {
		d.Before = 0 // there is no earlier invoice, so all of it belongs to this one
	}
	if len(d.Splits) == 0 {
		t := in.Tax
		if t == "" {
			kind := string(in.Category)
			if kind == "" {
				kind, _ = accounts.Guess(in.Supplier.Name, in.Text)
			}
			if t = expense.Full; slices.Contains([]string{"insurance", "car-insurance", "fees", "bank", "interest"}, kind) {
				t = expense.None // as a rule there is none in them
			}
		}
		s := expense.SplitGross(d.Gross, t)
		s.Category = string(in.Category)
		d.Splits = []expense.Split{s}
	}
	d = d.Parted()
	if d.NoReceipt {
		d = d.Untaxed()
		if s := &d.Splits[0]; s.Category == "" { // no model sees it, so what is named first says what it is
			s.Category = accounts.First(in.Text)
		}
	}
	if d.Abroad() { // what is said is what is printed; the euros follow
		d.Foreign = &expense.Foreign{Gross: d.Gross, Splits: d.Splits, Tax: d.ForeignTax, Euros: in.Euros.Abs(), Quote: expense.Upright(d.Currency, in.Rate)}
	}
	if d.Early = in.Early; in.Early.Rate < 0 || in.Early.Rate >= 5000 || in.Early.Days < 0 || in.Early.Days > 365 {
		return fault.Bad("Wie viel Skonto ist das? | So hoch oder so lange gibt es keins. | Trag ein, was auf der Rechnung steht, zum Beispiel 2 % in 10 Tagen.", "How much is that discount? | None is that high or lasts that long. | Enter what the bill says, such as 2 % within 10 days.")
	}
	d.Meal = meal(d.Meal, in.Occasion, in.Guests, who.From(ctx).Name, b.Today())
	if d.Supplier.Name != e.Doc.Supplier.Name {
		e.Partner = 0
	}
	switch in.How {
	case "transfer", "card", "cash", "person":
		e.How = in.How
	}
	if e.Person = in.Person; e.Person != 0 && in.How != "cash" && in.How != "card" {
		e.How = "person"
	} else if e.How == "person" && e.Person == 0 {
		return fault.Bad("Wer hat das ausgelegt? | Ich muss wissen, wem das Geld zusteht. | Wähl den Menschen aus.", "Who paid this for the company? | I have to know who the money goes to. | Pick the person.")
	}
	d.Paid, d.Debit = e.How == "cash" || e.How == "person", e.How == "card"
	d.Cash = e.How == "cash"
	if e.How == "transfer" {
		d.Paid, d.Debit = false, false
	}
	e.Project, e.Note, e.Doc = in.Project, in.Note, d
	if e.unread() && d.Gross == 0 { // too little to go by: it is kept, and the paper still gets read
		store.Note(ctx, ref("expense", e.ID), b.billName(ctx, e))
		return b.DB.Update(ctx, "expense", e.ID, store.Set{"doc": d, "project": null(e.Project), "person": null(e.Person), "how": e.How, "note": e.Note})
	}
	if b.Keeps(ctx) {
		e.ReadBy = "person"
	} else if e.ReadBy == "" || was.Gross != d.Gross || was.Date != d.Date || was.Supplier.Name != d.Supplier.Name || coin(was.Currency) != coin(d.Currency) {
		e.ReadBy = byStaff // what it was for they may add without anybody looking again
	}
	if d.NoReceipt {
		if err := b.ownSlip(ctx, &e); err != nil {
			return err
		}
	}
	return b.judge(ctx, e, "", true)
}

// judge sorts and checks an expense and keeps the result: whom it is from, what it is for, what is
// odd about it, and whether a person has to look. guess is the model's idea of what it is for.
func (b *Books) judge(ctx context.Context, e Expense, guess string, byHand bool) error {
	c, err := b.company(ctx)
	if err != nil {
		return err
	}
	if err := b.euros(ctx, &e); err != nil {
		return err
	}
	d := &e.Doc
	k := expense.Known{Today: b.Today(), Name: c.Seller.Name, VatID: c.Seller.VatID}
	ok := map[string]bool{}
	for _, f := range e.Findings {
		if f.Fine {
			ok[f.Code+f.Seen] = true // what they saw, not whatever comes in its place
		}
	}
	alike := func(id int64, sure bool) error {
		k.Twin = ref("expense", id)
		if sure {
			return nil
		}
		x, err := b.expense(ctx, id)
		if err == nil {
			k.Alike = b.billName(ctx, x)
		}
		return err
	}
	// What somebody has to look at first: who sent it, and what a colleague typed in for themselves.
	var first []expense.Finding
	if e.Forged {
		first = append(first, expense.Finding{Code: Forged, Seen: e.Sender, Stop: true})
	}
	if e.ReadBy == byStaff {
		name, sum := b.nameOf(ctx, e.Giver), d.Printed()
		what := ""
		switch {
		case d.NoReceipt:
			what = "no-receipt"
		case d.Trip != nil:
			what = "trip"
		}
		first = append(first, expense.Finding{Code: Claimed, Seen: text(name+", "+sum.Gross.Text("de", coin(sum.Currency)), name+", "+sum.Gross.Text("en", coin(sum.Currency))).Both(), Expected: what, Stop: true})
	}
	doubtful := slices.ContainsFunc(first, func(f expense.Finding) bool { return !ok[f.Code+f.Seen] })
	var p Partner
	if d.Trip != nil { // it is from ourselves, and the money goes to the one who travelled
		if k.Trip, err = b.sameTrip(ctx, e); err != nil {
			return err
		}
	} else if d.Supplier.Name != "" && !d.Own(k) {
		if e.Partner == 0 && doubtful {
			// It is nobody's before a person says so. What we know of whom it names still tells what is odd.
			old, fresh, err := b.sameSupplier(ctx, PartnerInfo{Party: d.Supplier})
			if err != nil {
				return err
			}
			if !fresh {
				p = old
			}
		} else if e.Partner == 0 {
			s := d.Supplier
			if old, fresh, err := b.sameSupplier(ctx, PartnerInfo{Party: s}); err == nil && !fresh {
				if old.Party.Email == "" && b.sells(ctx, old.ID) {
					s.Email = "" // our invoices go to them: a bill does not say where
				}
				if d.IBAN != "" && len(old.IBANs) > 0 && !slices.Contains(old.IBANs, d.IBAN) {
					s.Phone, s.Email, s.Contact = "", "", "" // whoever changes the account does not say whom to call about it
				}
			}
			if p, err = b.meetSupplier(ctx, PartnerInfo{Party: s, TaxNumber: d.TaxNumber}); err != nil {
				// An odd VAT ID on a bill is a finding, no reason to stop.
				s.VatID = ""
				if p, err = b.meetSupplier(ctx, PartnerInfo{Party: s, TaxNumber: d.TaxNumber}); err != nil {
					return err
				}
			}
			e.Partner = p.ID
		} else if p, err = b.partner(ctx, e.Partner); err != nil {
			return err
		}
	}
	for i := range d.Splits {
		s := &d.Splits[i]
		if s.Category != "" && accounts.Known(s.Category) {
			continue
		}
		s.Category = string(p.Category)
		if s.Category == "" {
			s.Category, _ = accounts.Guess(p.Name, d.Text, s.Text)
		}
		if s.Category == "" && accounts.Known(guess) {
			s.Category = guess
		}
		if s.Category == "" {
			s.Category = "other"
		}
	}
	if d.Foreign != nil { // the kinds of cost are the same in both currencies
		for i := range d.Foreign.Splits {
			d.Foreign.Splits[i].Category = d.Splits[i].Category
		}
	}
	if p.ID != 0 {
		if k.IBANs = p.IBANs; len(k.IBANs) == 0 {
			// The name of somebody we know with another VAT ID: their account counts.
			if k.IBANs, err = b.accountsOf(ctx, p); err != nil {
				return err
			}
		}
		if byHand && len(d.Splits) == 1 && d.Splits[0].Category != string(p.Category) {
			if err := b.DB.Update(ctx, "partner", p.ID, store.Set{"category": d.Splits[0].Category}); err != nil {
				return err
			}
		}
		usual, err := store.One[amount.Cents](ctx, b.DB, `SELECT coalesce(CAST(avg(gross) AS INTEGER),0) FROM (SELECT gross FROM expense WHERE partner=? AND state='ok' AND id<>? ORDER BY day DESC LIMIT 6) HAVING count(*)>=3`, p.ID, e.ID)
		if err == nil {
			k.Usual = usual
		}
		if k.Steady, err = b.steady(ctx, e, p.ID); err != nil {
			return err
		}
		twin, err := store.All[int64](ctx, b.DB, `SELECT id FROM expense WHERE partner=?1 AND id<>?2 AND state<>'gone' AND (?3<>'' AND number=?3 OR ?3='' AND day=?4 AND CAST(round(coalesce(doc->>'$.foreign.gross'*100, abs(gross))) AS INTEGER)=?5) ORDER BY id LIMIT 1`, p.ID, e.ID, d.Number, d.Date.String(), d.Printed().Gross)
		if err != nil {
			return err
		}
		if len(twin) > 0 {
			if err := alike(twin[0], d.Number != ""); err != nil {
				return err
			}
		}
	}
	if e.Giver != "" && k.Twin == "" && d.Trip == nil {
		// Entered without a receipt, and then the receipt turned up, or the other way round.
		twin, err := store.All[int64](ctx, b.DB, `SELECT id FROM expense WHERE giver=?1 AND id<>?2 AND state<>'gone' AND day=?3 AND gross=?4 AND (?5 OR coalesce(doc->>'$.noReceipt',0)) AND coalesce(doc->>'$.trip','')='' ORDER BY id LIMIT 1`, e.Giver, e.ID, d.Date.String(), d.Gross, d.NoReceipt)
		if err != nil {
			return err
		}
		if len(twin) > 0 {
			if err := alike(twin[0], false); err != nil {
				return err
			}
		}
	}
	if d.Before > 0 && p.ID != 0 {
		l, err := store.All[amount.Cents](ctx, b.DB, `SELECT CAST(round(coalesce(doc->>'$.foreign.gross'*100, gross)) AS INTEGER) FROM expense WHERE partner=? AND id<>? AND state<>'gone' AND gross>0 AND day<=? ORDER BY day DESC LIMIT 12`, p.ID, e.ID, d.Date.String())
		if err != nil {
			return err
		}
		k.Before = makes(l, d.Before)
	}
	e.Findings, e.State = []Finding{}, fine
	for _, f := range append(first, expense.Check(*d, k)...) {
		x := Finding{Finding: f, Fine: ok[f.Code+f.Seen]}
		if f.Code == expense.Overdue && e.How != "transfer" {
			continue
		}
		if f.Code == expense.OtherCurrency && e.ours() && d.Gross != 0 {
			continue // the account tells what it cost
		}
		e.Findings = append(e.Findings, x)
		if f.Stop && !x.Fine {
			e.State = look
		}
	}
	if d.Gross == 0 || d.Date.IsZero() {
		e.State = look
	}
	if e.State == fine && d.IBAN != "" && p.ID != 0 && len(p.IBANs) == 0 && e.How == "transfer" && !b.sells(ctx, p.ID) {
		if err := b.DB.Update(ctx, "partner", p.ID, store.Set{"ibans": []string{d.IBAN}}); err != nil {
			return err
		}
	}
	gross := d.Gross
	if d.Credit {
		gross = -gross
	}
	due := d.Due
	if e.How == "transfer" && due.IsZero() && !d.Date.IsZero() {
		due = d.Date.Plus(14) // when we pay it; the paper names no day, and that stays so
	}
	s := store.Set{"state": e.State, "partner": null(e.Partner), "project": null(e.Project), "number": d.Number, "day": d.Date.String(), "due": due.String(), "gross": gross, "how": e.How, "person": null(e.Person),
		"doc": *d, "findings": e.Findings, "read_by": e.ReadBy, "note": e.Note, "pages": e.Pages}
	if e.Pages == nil {
		s["pages"] = []int64{}
	}
	if e.How == "cash" {
		s["paid"] = gross
	} else if e.Paid == e.Gross && e.Gross != 0 && e.How != "cash" {
		got, err := store.One[amount.Cents](ctx, b.DB, `SELECT coalesce(sum(sum+early),0) FROM payment WHERE expense=?`, e.ID)
		if err != nil {
			return err
		}
		if gross < 0 {
			got = -got
		}
		s["paid"] = got
	}
	e.Gross = gross
	store.Note(ctx, ref("expense", e.ID), b.billName(ctx, e))
	if err := b.DB.Update(ctx, "expense", e.ID, s); err != nil {
		return err
	}
	if err := b.askAbout(ctx, e); err != nil {
		return err
	}
	return b.dueAnew(ctx)
}

// makes says whether some of the sums make up one, to the cent for each.
func makes(l []amount.Cents, sum amount.Cents) bool {
	if sum.Abs() <= 2 {
		return true
	}
	for i, x := range l {
		if x <= sum+2 && makes(l[i+1:], sum-x) {
			return true
		}
	}
	return false
}

// sells says whether they are a customer: papers of ours go to them, and refunds.
func (b *Books) sells(ctx context.Context, partner int64) bool {
	n, err := store.One[int](ctx, b.DB, `SELECT (SELECT count(*) FROM document WHERE partner=?1)+(SELECT count(*) FROM contract WHERE partner=?1)`, partner)
	return err != nil || n > 0
}

// askAbout lays a paper on the stack that a person has to look at, or takes it off again.
func (b *Books) askAbout(ctx context.Context, e Expense) error {
	asked, err := b.askGiver(ctx, e)
	if err != nil {
		return err
	}
	if e.State != look || asked {
		return b.drop(ctx, ref("expense", e.ID))
	}
	kind, oper, title := "expense", "acceptExpense", b.question(ctx, e)
	var in any = documentID{e.ID}
	if e.newAccount() != "" {
		kind, oper = "account", "acceptAccount"
	} else if e.onlyEuros() {
		kind, oper, title = "euros", "updateExpense", text("Wie viel war das in Euro: "+b.billName(ctx, e)+"?", "How much was that in euros: "+b.billName(ctx, e)+"?")
		in = map[string]any{"id": e.ID, "change": map[string]any{"euros": e.Doc.Gross}}
	}
	for _, k := range []string{"unread", "expense", "account", "euros"} {
		if k == kind {
			continue
		}
		if err := b.Desk.Drop(ctx, ref("expense", e.ID), k); err != nil {
			return err
		}
	}
	why := text("Ich konnte Betrag oder Datum nicht erkennen.", "I could not make out the sum or the date.")
	for _, f := range e.Findings {
		if f.Stop && !f.Fine {
			if why = findingWords(f.Finding); f.Code == Claimed && e.How == "person" {
				why = text(why.De+" Stimmt alles, geht das Geld mit der nächsten Überweisung zurück.", why.En+" If all is right, the money goes back with the next transfer.")
			}
			break
		}
	}
	without := text("Ich zahle ihn nicht und frage nicht weiter danach.", "I do not pay it and do not ask about it again.")
	if kind == "account" {
		without = text("Diese Rechnung bleibt liegen.", "This bill stays unpaid.")
	}
	return b.propose(ctx, desk.Proposal{Op: oper, Kind: kind, Ref: ref("expense", e.ID), Rank: 60}, in, title, why, without)
}

// onlyEuros says whether nothing else keeps a paper than what it cost in euros.
func (e Expense) onlyEuros() bool {
	n := 0
	for _, f := range e.Findings {
		if f.Stop && !f.Fine {
			if n++; f.Code != expense.OtherCurrency {
				return false
			}
		}
	}
	return n > 0 && !e.Doc.Date.IsZero()
}

// findingWords says what is odd about a paper.
func findingWords(f expense.Finding) words.T {
	say := text
	money := func(s string) (string, string) {
		s, coin, _ := strings.Cut(s, " ") // "20.00 USD"
		c, _ := amount.Parse(s)
		return c.Text("de", coin), c.Text("en", coin)
	}
	sde, sen := money(f.Seen)
	ede, een := money(f.Expected)
	switch f.Code {
	case expense.Ours:
		return say("Die haben wir selbst geschrieben, da ist nichts zu bezahlen. Vermutlich ist sie aus Versehen hier.", "We wrote this one ourselves, there is nothing to pay. It is probably here by mistake.")
	case expense.Twin:
		if f.Expected != "" {
			return say("Den gleichen Betrag gibt es für diesen Tag schon einmal: "+words.Read(f.Expected, "de")+". Vielleicht ist es dasselbe.", "The same sum is here for this day already: "+words.Read(f.Expected, "en")+". Maybe it is the same thing.")
		}
		return say("Diese Rechnung haben wir schon einmal bekommen.", "We already got this bill once.")
	case expense.NewIBAN:
		return say(fmt.Sprintf("Das Geld soll auf ein anderes Konto als bisher: %s statt %s. So arbeiten auch Betrüger. Ruf dort lieber kurz an, aber nicht unter der Nummer von dieser Rechnung.", spaced(f.Seen), spaced(f.Expected)),
			fmt.Sprintf("The money should go to another account than before: %s instead of %s. Fraudsters work like that too. Better call them, but not at the number on this bill.", spaced(f.Seen), spaced(f.Expected)))
	case expense.BadIBAN:
		return say("In der Kontonummer steckt ein Fehler, dorthin kann man nichts überweisen.", "There is a mistake in the account number, nothing can be paid to it.")
	case expense.SumOff:
		return say(fmt.Sprintf("Die Teile ergeben %s, unten stehen aber %s.", sde, ede), fmt.Sprintf("The parts come to %s, but the total says %s.", sen, een))
	case expense.TaxOff:
		return say(fmt.Sprintf("Die Steuer passt nicht zum Satz: %s statt %s.", sde, ede), fmt.Sprintf("The tax does not fit its rate: %s instead of %s.", sen, een))
	case expense.NotOurs:
		return say(fmt.Sprintf("Die Rechnung ist auf „%s“ ausgestellt, nicht auf uns. So gibt es keine Steuer zurück.", f.Seen), fmt.Sprintf("The bill is made out to \"%s\", not to us. The tax does not come back that way.", f.Seen))
	case expense.NoTaxID:
		return say("Die Steuernummer des Lieferanten fehlt. Ohne sie gibt es die Steuer nicht zurück.", "The supplier's tax number is missing. Without it the tax does not come back.")
	case expense.NoNumber:
		return say("Die Rechnungsnummer fehlt. Ohne sie gibt es die Steuer nicht zurück.", "The invoice number is missing. Without it the tax does not come back.")
	case expense.NoDate:
		return say("Es steht kein Datum darauf.", "There is no date on it.")
	case expense.NoSupplier:
		return say("Es steht nicht darauf, von wem es ist.", "It does not say who it is from.")
	case expense.BadVatID:
		return say("Die Steuernummer des Lieferanten sieht falsch aus.", "The supplier's VAT ID looks wrong.")
	case expense.Unusual:
		return say(fmt.Sprintf("Das ist viel mehr als sonst, meist sind es etwa %s.", ede), fmt.Sprintf("This is much more than usual, mostly it is about %s.", een))
	case expense.Dearer:
		return say(fmt.Sprintf("Das ist teurer geworden: %s statt bisher %s.", sde, ede), fmt.Sprintf("This became dearer: %s instead of %s until now.", sen, een))
	case expense.ForeignTax:
		return say(fmt.Sprintf("Darin stecken %s Steuer eines anderen Landes. Hier bekommen wir sie nicht zurück.", sde), fmt.Sprintf("%s of another country's tax is in it. We do not get that back here.", sen))
	case expense.OtherCurrency:
		if f.Expected == "" || f.Expected == amount.Cents(0).Decimal() {
			return say(fmt.Sprintf("Darauf stehen %s, und ich weiß nicht, wie viel das in Euro ist. Trag ein, was es gekostet hat.", sde), fmt.Sprintf("It says %s, and I do not know how much that is in euros. Enter what it cost.", sen))
		}
		return say(fmt.Sprintf("Darauf stehen %s, das sind etwa %s. Wenn du es genauer weißt, trag den Betrag in Euro ein.", sde, ede), fmt.Sprintf("It says %s, which is about %s. If you know it more exactly, enter the sum in euros.", sen, een))
	case expense.OtherPage:
		if f.Seen == "-" {
			return say("In den Daten dieser Rechnung steht ein anderer Betrag als auf der Seite. Vergleich beide, bevor du zahlst.", "The data of this invoice names another sum than its page. Compare the two before you pay.")
		}
		return say("Auf der Seite steht das Konto "+spaced(f.Seen)+", in den Daten der Rechnung ein anderes. So arbeiten auch Betrüger. Ruf dort lieber kurz an, aber nicht unter der Nummer von dieser Rechnung.",
			"The page names the account "+spaced(f.Seen)+", the data of the invoice another one. Fraudsters work like that too. Better call them, but not at the number on this bill.")
	case expense.NoOccasion:
		switch f.Seen {
		case "occasion":
			return say("Worum ging es bei dem Essen? Ohne den Anlass erkennt das Finanzamt die Bewirtung nicht an.", "What was the meal about? Without the occasion the tax office does not accept it.")
		case "guests":
			return say("Wer war bei dem Essen dabei? Ohne die Namen erkennt das Finanzamt die Bewirtung nicht an.", "Who took part in the meal? Without the names the tax office does not accept it.")
		}
		return say("Worum ging es bei dem Essen, und wer war dabei? Ohne das erkennt das Finanzamt die Bewirtung nicht an.", "What was the meal about, and who took part? Without that the tax office does not accept it.")
	case expense.SameTrip:
		return say("Diese Reise steht schon einmal in den Büchern, mit denselben Tagen und demselben Ziel.", "This trip is in the books already, with the same days and the same place.")
	case expense.NoAllowance:
		return say("Für Essen im Ausland gilt der Satz des Landes, und den kenne ich nicht. Er steht in der Liste des Finanzministeriums. Trag ihn bei der Reise ein, sonst bleibt es bei den Kilometern.", "Abroad the country's own rate for meals counts, and I do not know it. It is in the ministry of finance's list. Enter it with the trip, otherwise only the kilometres count.")
	case expense.NoEarlier:
		return say(fmt.Sprintf("Hier sind %s abgezogen, die sie schon früher verlangt haben. Deshalb zählt nur der Rest. Die Rechnung darüber habe ich nicht. Schick sie mir, sonst fehlen diese Kosten und die Steuer daraus in den Büchern. Gibt es keine, trag hier den ganzen Betrag ein.", sde),
			fmt.Sprintf("%s they asked for earlier is taken off here, so only the rest counts. I do not have the invoice about it. Send it to me, otherwise that cost and the tax in it are missing in the books. If there is none, enter the whole sum here.", sen))
	case expense.Overdue:
		return say("Der Tag zum Bezahlen ist schon vorbei.", "The day to pay has passed.")
	case expense.Future:
		return say("Das Datum liegt in der Zukunft.", "The date is in the future.")
	case Forged:
		return say(fmt.Sprintf("Die Mail dazu nennt %s als Absender, kommt aber nicht von dort. Das hat euer Mailserver festgestellt. So arbeiten Betrüger. Ruf dort lieber kurz an, aber nicht unter der Nummer von dieser Rechnung.", f.Seen),
			fmt.Sprintf("The mail with it names %s as its sender but does not come from there. Your mail server found that. Fraudsters work like that. Better call them, but not at the number on this bill.", f.Seen))
	case Claimed:
		de, en := "Betrag, Tag oder Geschäft sind von Hand berichtigt. Vergleich sie mit dem Beleg.", "The sum, the day or the shop was corrected by hand. Compare them with the receipt."
		switch f.Expected {
		case "no-receipt":
			de, en = "Dafür gab es keinen Beleg, deshalb habe ich einen Eigenbeleg geschrieben. Die Steuer darin bekommt ihr nicht zurück.", "There was no receipt for this, so I wrote a paper of our own. You do not get the tax in it back."
		case "trip":
			de, en = "Die Reise ist selbst eingetragen.", "They entered the trip themselves."
		}
		return say(de, en)
	case Unread:
		return say("Das konnte ich nicht lesen.", "I could not read this.")
	case Waits:
		why := say("Das KI-Modell antwortet gerade nicht.", "The AI model does not answer right now.")
		switch f.Seen {
		case "no-model":
			why = say("Es ist kein KI-Modell verbunden.", "No AI model is connected.")
		case "model-limit":
			why = say("Für diese Stunde ist die KI aufgebraucht.", "The AI is used up for this hour.")
		case "model-unpaid":
			why = say("Das Guthaben für das KI-Modell ist aufgebraucht.", "The credit for the AI model is used up.")
		case "model-locked":
			why = say("Das KI-Modell lässt mich nicht hinein.", "The AI model does not let me in.")
		case "model-refuses":
			why = say("Das KI-Modell nimmt Belege gerade nicht an.", "The AI model does not accept papers right now.")
		}
		return say(why.De+" Sobald es geht, lese ich ihn von selbst. Wenn es eilt, trag ihn selbst ein.", why.En+" As soon as it works, I read it by myself. If it is urgent, type it in yourself.")
	}
	return say("Daran ist etwas ungewöhnlich.", "Something about it is unusual.")
}

// Findings of ours about papers nobody has read: one that cannot be read, and one that waits for the
// model, with the fault that keeps it.
const (
	Unread = "unread"
	Forged = "forged"
	Waits  = "waits"
)

func spaced(iban string) string {
	var out []string
	for part := range slices.Chunk([]byte(iban), 4) {
		out = append(out, string(part))
	}
	return strings.Join(out, "\u00a0") // one number, so it stays on one line
}
