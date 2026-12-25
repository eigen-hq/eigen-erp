package books

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/pay"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
)

// Transfer is a payment prepared for the bank.
type Transfer struct {
	ID       int64        `json:"id"`
	Batch    int64        `json:"batch"`
	File     int64        `json:"-" db:"file"`
	Expense  int64        `json:"expense,omitempty"`
	Document int64        `json:"document,omitempty"`
	Vat      string       `json:"vat,omitempty" jsonschema:"the month, quarter or advance whose VAT it pays"`
	Ref      string       `json:"ref" jsonschema:"comes back on the statement, so we recognize it"`
	Name     string       `json:"name"`
	IBAN     string       `json:"iban"`
	BIC      string       `json:"bic,omitempty"`
	Text     string       `json:"text"`
	Sum      amount.Cents `json:"sum"`
	Day      string       `json:"day"`
	State    string       `json:"state" jsonschema:"ready: prepared for the bank; sent: a person said they carried it out there; seen: it left the account"`
	At       string       `json:"at"`
	// Code is what the QR code says that every banking app reads.
	Code string `json:"code,omitempty" db:"-" jsonschema:"what the QR code for the banking app says"`
	// Stale: the account changed after it was prepared.
	Stale bool `json:"stale,omitempty" db:"-" jsonschema:"the account has changed since: this transfer no longer counts and must not be sent any more. When it was sent before, sentPayments says so"`
}

const transferCols = `SELECT id, batch, coalesce(file, 0) AS file, expense, document, vat, ref, name, iban, bic, text, sum, day, state, at FROM transfer `

// Payable is something we still have to pay.
type Payable struct {
	Ref   string       `json:"ref" jsonschema:"such as expense/3, document/12 for money that goes back to a customer, or vat/2026-11 for VAT that was reported"`
	Name  string       `json:"name" jsonschema:"who gets it"`
	What  string       `json:"what,omitempty" jsonschema:"what for"`
	Sum   amount.Cents `json:"sum" jsonschema:"what to transfer today; less than the bill when a discount still counts"`
	Saves amount.Cents `json:"saves,omitempty" jsonschema:"the discount in it for paying by early"`
	Early string       `json:"early,omitempty" jsonschema:"the last day for the discount"`
	Due   string       `json:"due,omitempty"`
	Late  int          `json:"late,omitempty" jsonschema:"days it is overdue"`
	IBAN  string       `json:"iban,omitempty" jsonschema:"where the money goes; empty: we do not know their account yet, or two are in question (accounts)"`
	// Accounts: the bill names another one than the contact has, and nobody has said which counts.
	Accounts *Accounts `json:"accounts,omitempty" jsonschema:"the bill names another account than the contact has now, so nothing can be transferred until the person picks one with chooseAccount: show them both"`
	// Stale is the account of a transfer that was prepared before the account changed.
	Stale string `json:"stale,omitempty" jsonschema:"a transfer to this account was prepared before the account changed. It no longer counts. Ask whether they sent it at the bank already: then nothing is to be paid again"`
	Text  string `json:"text" jsonschema:"what stands on the transfer"`
	Ready string `json:"ready,omitempty" jsonschema:"the day it was prepared for the bank; the statement will tell when it left"`
	Sent  bool   `json:"sent,omitempty" jsonschema:"somebody said that the bank has it"`
	// Missed is the day of a transfer the statement should show by now and does not.
	Missed  string `json:"missed,omitempty" jsonschema:"a transfer of this day was prepared or sent before, and the statement does not show it: they should look at their bank before it is paid again"`
	Page    int64  `json:"page,omitempty"`
	Partner int64  `json:"partner,omitempty"`
	// Fresh: nothing ever went to this account.
	Fresh bool `json:"fresh,omitempty" jsonschema:"nothing was ever paid to this account before: say so"`
	// Printed is the sum of a bill in another currency.
	Printed string `json:"printed,omitempty" jsonschema:"the sum of a bill in another currency: it cannot be prepared here, a person pays it at the bank as a transfer abroad, and sum is an estimate"`
}

// openRow is what is known about something to pay before it is decided where the money goes.
type openRow struct {
	Ref     string       `json:"ref"`
	Name    string       `json:"name"`
	What    string       `json:"what"`
	Number  string       `json:"number"`
	Rest    amount.Cents `json:"rest"`
	Gross   amount.Cents `json:"gross"`
	Day     string       `json:"day"`
	Due     string       `json:"due"`
	IBAN    string       `json:"iban"`
	IBANs   []string     `json:"ibans" db:"ibans,json"`
	Page    int64        `json:"page"`
	Partner int64        `json:"partner"`
	Ready   string       `json:"ready"`
	Sent    bool         `json:"sent"`
	To      string       `json:"to"`
	Said    payTo        `json:"said" db:"said,json"`
	Early   sales.Early  `json:"early" db:"early,json"`
	Doc     expense.Doc  `json:"doc" db:"doc,json"`
}

// payables lists what we have to pay, the most urgent first; only one expense when given.
func (b *Books) payables(ctx context.Context, only int64) ([]Payable, error) {
	l, err := store.All[openRow](ctx, b.DB, `SELECT * FROM (
		SELECT 'expense/'||e.id AS ref, coalesce(w.name, p.name, e.doc->>'$.supplier.name', '') AS name, coalesce(e.doc->>'$.text','') AS what, e.number, e.gross-e.paid AS rest, e.gross, e.day, e.due,
			CASE WHEN e.how='person' THEN '' ELSE coalesce(e.doc->>'$.iban','') END AS iban, coalesce(w.ibans, p.ibans) AS ibans, coalesce(e.pages->>'$[0]',0) AS page, coalesce(e.person, e.partner) AS partner,
			(SELECT max(day) FROM transfer t WHERE t.expense=e.id AND t.state IN ('ready','sent')) AS ready, EXISTS(SELECT 1 FROM transfer t WHERE t.expense=e.id AND t.state='sent') AS sent, e.doc->'$.early' AS early, CASE WHEN e.how='transfer' THEN e.doc ELSE '{}' END AS doc,
			coalesce((SELECT iban FROM transfer t WHERE t.expense=e.id AND t.state IN ('ready','sent') ORDER BY id DESC LIMIT 1),'') AS "to", e.pay_to AS said
		FROM expense e LEFT JOIN partner p ON p.id=e.partner LEFT JOIN partner w ON w.id=e.person WHERE e.state='ok' AND e.how IN ('transfer','person') AND e.gross>e.paid AND (?1=0 OR e.id=?1)
		UNION ALL SELECT 'document/'||d.id, coalesce(p.name,''), d.number, d.number, d.paid-d.gross, 0, d.day, d.due, '', p.ibans, 0, d.partner,
			(SELECT max(day) FROM transfer t WHERE t.document=d.id AND t.state IN ('ready','sent')), EXISTS(SELECT 1 FROM transfer t WHERE t.document=d.id AND t.state='sent'), NULL, '{}',
			coalesce((SELECT iban FROM transfer t WHERE t.document=d.id AND t.state IN ('ready','sent') ORDER BY id DESC LIMIT 1),''), '{}'
		FROM document d LEFT JOIN partner p ON p.id=d.partner WHERE d.kind='cancellation' AND d.state='open' AND d.paid>d.gross AND ?1=0) ORDER BY due, rest DESC`, only)
	if err != nil {
		return nil, err
	}
	if only == 0 {
		tax, err := b.taxToPay(ctx)
		if err != nil {
			return nil, err
		}
		if len(tax) > 0 {
			l = append(l, tax...)
			slices.SortStableFunc(l, func(x, y openRow) int { return cmp.Compare(x.Due, y.Due) })
		}
	}
	today := b.Today()
	known, err := b.shownUntil(ctx)
	if err != nil {
		return nil, err
	}
	before, err := store.All[string](ctx, b.DB, `SELECT DISTINCT iban FROM entry WHERE sum<0 AND iban<>''`)
	if err != nil {
		return nil, err
	}
	out := []Payable{}
	for _, r := range l {
		p := Payable{Ref: r.Ref, Name: r.Name, What: r.What, Sum: r.Rest, Due: r.Due, Page: r.Page, Partner: r.Partner, Ready: r.Ready, Sent: r.Sent}
		if p.Text = r.Number; p.Text == "" {
			p.Text = strings.TrimSpace(r.What + " " + r.Day)
		}
		p.Printed = printed(r.Doc, b.lang(ctx))
		if due, err := sales.ParseDay(r.Due); err == nil && !due.IsZero() {
			p.Late = max(0, due.Until(today))
		}
		if day, err := sales.ParseDay(r.Day); err == nil && r.Early.Rate > 0 && r.Early.Rate < 5000 && r.Rest == r.Gross {
			if until := day.Plus(r.Early.Days); !until.Before(today.Time) {
				p.Saves = r.Rest.Percent(r.Early.Rate)
				p.Sum, p.Early = r.Rest-p.Saves, until.String()
			}
		}
		if t, err := sales.ParseDay(p.Ready); err == nil && !t.IsZero() && !known.IsZero() && t.Until(known) > 4 {
			p.Missed, p.Ready, p.Sent = p.Ready, "", false // the statement says that it never left the account
		}
		if p.IBAN, p.Accounts = accountFor(r.IBAN, r.IBANs, r.Said); p.Sent {
			p.IBAN, p.Accounts = r.To, nil // it went where it went
		} else if p.Ready != "" && r.To != p.IBAN {
			p.Ready, p.Stale = "", r.To
		}
		if p.Accounts != nil {
			if err := b.confirmed(ctx, p.Partner, p.Accounts); err != nil {
				return nil, err
			}
		}
		p.Fresh = p.IBAN != "" && !slices.Contains(before, p.IBAN)
		out = append(out, p)
	}
	return out, nil
}

// Batch is transfers on their way to the bank.
type Batch struct {
	Batch     int64      `json:"batch"`
	File      int64      `json:"file,omitempty" jsonschema:"the file with all of them, to upload at the bank (SEPA)"`
	Transfers []Transfer `json:"transfers"`
}

func (b *Books) payOps() {
	type list struct {
		Payables []Payable    `json:"payables"`
		Sum      amount.Cents `json:"sum"`
	}
	op.Add(b.R, op.Op{Name: "listPayables", Kind: op.Read, Title: text("Offene Zahlungen ansehen", "See what we have to pay"),
		About: "What we still have to pay, the most urgent first: bills, money colleagues laid out, money that goes back to customers, VAT once it is reported. With the discount for paying soon where one still counts. Where a bill names another account than the contact has, accounts holds both and only the person picks one (chooseAccount): never say where that money goes before they did."},
		func(ctx context.Context, _ app.None) (list, error) {
			l, err := b.payables(ctx, 0)
			out := list{Payables: l}
			for _, p := range l {
				if p.Ready == "" {
					out.Sum += p.Sum
				}
			}
			return out, err
		})
	op.Add(b.R, op.Op{Name: "preparePayments", Kind: op.Write, Title: text("Überweisungen vorbereitet", "Prepared transfers"), Does: text("Überweisungen vorbereiten", "Prepare transfers"),
		About: "Prepares transfers for what listPayables shows: a QR code for the banking app each, and one file for the bank with all of them. No money moves: a person carries it out at the bank, and the statement tells us when it left. Where you ask before, name the account of each. A bill with two accounts in question is refused: chooseAccount asks and prepares it with the same yes."},
		func(ctx context.Context, in struct {
			Refs []string  `json:"refs" jsonschema:"what to pay, such as expense/3 or vat/2026-11"`
			Day  sales.Day `json:"day,omitzero" jsonschema:"when the bank should carry it out; left out: at once"`
		}) (Batch, error) {
			return b.prepare(ctx, in.Refs, in.Day)
		})
	type batches struct {
		Batches []Batch `json:"batches" jsonschema:"what was prepared together, the newest first"`
	}
	op.Add(b.R, op.Op{Name: "sentPayments", Kind: op.Write, Rare: true, Title: text("Überweisungen bei der Bank abgeschickt", "Carried out transfers at the bank"), Does: text("Überweisungen als abgeschickt notieren", "Note transfers as sent at the bank"),
		About: "Notes that a person carried out prepared transfers at the bank, so nobody does it twice. Only when they said so. Where bank statements come in, nothing counts as paid by that: the statement tells. Where none ever came, their word counts, and paid says so."},
		func(ctx context.Context, in struct {
			Batch    int64 `json:"batch" jsonschema:"those that were prepared together, from getPayments"`
			Transfer int64 `json:"transfer,omitempty" jsonschema:"only this one of them, by its id; a stale one is only noted when it is named here"`
		}) (atBank, error) {
			b.once.Lock()
			defer b.once.Unlock()
			all, err := b.batches(ctx, `state='ready' AND batch=?`, in.Batch)
			if err != nil {
				return atBank{}, err
			}
			var names []string
			var ids []int64
			var sent []Transfer
			for _, x := range all {
				for _, t := range x.Transfers {
					if t.ID == in.Transfer || in.Transfer == 0 && !t.Stale {
						names, ids, sent = append(names, t.Name), append(ids, t.ID), append(sent, t)
					}
				}
			}
			if len(ids) == 0 {
				return atBank{}, fault.New(409, "none-ready", "Hier wartet nichts mehr auf die Bank. | Die Überweisungen sind schon abgeschickt oder stehen auf dem Kontoauszug. | Du musst nichts tun.", "Nothing waits for the bank here any more. | The transfers were sent already, or they are on the statement. | There is nothing to do.")
			}
			store.Note(ctx, "payments", strings.Join(names, ", "))
			known, err := b.shownUntil(ctx)
			if err != nil {
				return atBank{}, err
			}
			return atBank{Paid: known.IsZero()}, b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				if _, _, err := b.DB.Exec(ctx, `UPDATE transfer SET state='sent' WHERE id IN (`+marks(len(ids))+`)`, anys(ids)...); err != nil {
					return err
				}
				for _, t := range sent {
					if !known.IsZero() {
						break // the statement will tell
					}
					if err := b.paidByWord(ctx, t); err != nil {
						return err
					}
				}
				return b.askAccounts(ctx)
			})
		})
	op.Add(b.R, op.Op{Name: "getPayments", Kind: op.Read, Title: text("Vorbereitete Überweisungen ansehen", "See prepared transfers"),
		About: "Transfers that were prepared for the bank, that nobody has carried out yet as far as we know and that have not shown up on the account yet, with their QR codes and the file for the bank."},
		func(ctx context.Context, _ app.None) (batches, error) {
			l, err := b.waitingBatches(ctx)
			return batches{Batches: l}, err
		})
}

type atBank struct {
	Paid bool `json:"paid" jsonschema:"they count as paid now, because no bank statement ever came in that could tell"`
}

// waitingBatches are the transfers a person still has to carry out: those of what is open, however long they lie there.
func (b *Books) waitingBatches(ctx context.Context) ([]Batch, error) {
	l, err := b.batches(ctx, `state='ready'`)
	if err != nil || len(l) == 0 {
		return l, err
	}
	due, err := b.payables(ctx, 0)
	out := []Batch{}
	for _, x := range l {
		x.Transfers = slices.DeleteFunc(x.Transfers, func(t Transfer) bool {
			return !slices.ContainsFunc(due, func(p Payable) bool { return p.Ref == t.about() && (p.Ready != "" || p.Stale != "") })
		})
		if len(x.Transfers) > 0 {
			out = append(out, x)
		}
	}
	return out, err
}

// about is what a transfer pays.
func (t Transfer) about() string {
	if t.Vat != "" {
		return "vat/" + t.Vat
	}
	if t.Document != 0 {
		return ref("document", t.Document)
	}
	return ref("expense", t.Expense)
}

// paidByWord settles what a transfer paid because a person said it is out, with the discount it took.
func (b *Books) paidByWord(ctx context.Context, t Transfer) error {
	if t.Vat != "" {
		return b.DB.Update(ctx, "transfer", t.ID, store.Set{"state": "seen"})
	}
	o, err := b.openPaper(ctx, t.about())
	if err != nil {
		return err
	}
	return b.addPayment(ctx, t.about(), 0, t.Day, min(t.Sum, o.Rest), max(0, o.Rest-t.Sum), "word")
}

// shownUntil is the last day the statements of the account we pay from cover; empty where none ever came in.
func (b *Books) shownUntil(ctx context.Context) (sales.Day, error) {
	c, err := b.company(ctx)
	if err != nil {
		return sales.Day{}, err
	}
	day, err := store.One[string](ctx, b.DB, `SELECT coalesce((SELECT balance_day FROM account WHERE iban<>'' AND iban=? AND balance_day<>'' LIMIT 1), (SELECT max(balance_day) FROM account), '')`, c.Seller.IBAN)
	if err != nil {
		return sales.Day{}, err
	}
	d, _ := sales.ParseDay(day)
	return d, nil
}

// batches are prepared transfers as they lie there, the newest first. One whose account changed since carries
// no code, and the file it is in is not offered any more.
func (b *Books) batches(ctx context.Context, where string, args ...any) ([]Batch, error) {
	out := []Batch{}
	l, err := store.All[Transfer](ctx, b.DB, transferCols+`WHERE `+where+` ORDER BY batch DESC, id`, args...)
	if err != nil || len(l) == 0 {
		return out, err
	}
	due, err := b.payables(ctx, 0)
	if err != nil {
		return out, err
	}
	for _, t := range l {
		if n := len(out); n == 0 || out[n-1].Batch != t.Batch {
			out = append(out, Batch{Batch: t.Batch, File: t.File})
		}
		x := &out[len(out)-1]
		if t.Stale = slices.ContainsFunc(due, func(p Payable) bool { return p.Ref == t.about() && p.Stale != "" }); t.Stale {
			x.File = 0
		} else {
			t.Code, _ = pay.GiroCode(t.Name, t.IBAN, t.BIC, t.Sum, t.Text)
		}
		x.Transfers = append(x.Transfers, t)
	}
	return out, nil
}

func (b *Books) prepare(ctx context.Context, refs []string, day sales.Day) (Batch, error) {
	var out Batch
	c, err := b.company(ctx)
	if err != nil {
		return out, err
	}
	if day.IsZero() || day.Before(b.Today().Time) {
		day = b.Today()
	}
	err = b.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
		all, err := b.payables(ctx, 0)
		if err != nil {
			return err
		}
		if out.Batch, err = store.One[int64](ctx, b.DB, `SELECT coalesce(max(batch),0)+1 FROM transfer`); err != nil {
			return err
		}
		o := pay.Order{ID: "S" + itoa(int(out.Batch)) + "-" + b.Now().UTC().Format("20060102150405"), Name: c.Seller.Name, IBAN: c.Seller.IBAN, BIC: c.Seller.BIC, Made: b.Now(), On: day.Time}
		var names []string
		for _, r := range union(refs, nil) { // each once
			var p *Payable
			for i := range all {
				if all[i].Ref == r {
					p = &all[i]
				}
			}
			if p == nil {
				return notOpen()
			}
			if p.Sent {
				return atTheBank(p.Name)
			}
			if p.Printed != "" {
				return fault.New(409, "other-currency",
					fmt.Sprintf("%s bekommt %s, keine Euro. | So eine Überweisung kann ich nicht vorbereiten. | Überweise den Betrag bei deiner Bank ins Ausland. Ich erkenne die Zahlung, sobald sie auf dem Konto steht.", p.Name, p.Printed),
					fmt.Sprintf("%s gets %s, not euros. | I cannot prepare such a transfer. | Transfer it abroad at your bank. I recognize the payment as soon as it is on the account.", p.Name, p.Printed))
			}
			if a := p.Accounts; a != nil {
				return fault.New(409, "two-accounts",
					fmt.Sprintf("Auf welches Konto soll das Geld für %s? | Auf der Rechnung %s steht %s, beim Kontakt %s. | Wähl das richtige, dann geht es weiter.", p.Name, p.Text, spaced(a.Bill), spaced(a.Contact)),
					fmt.Sprintf("Which account should the money for %s go to? | The bill %s names %s, the contact has %s. | Pick the right one, then it goes on.", p.Name, p.Text, spaced(a.Bill), spaced(a.Contact))).Then("chooseAccount")
			}
			if p.IBAN == "" && strings.HasPrefix(p.Ref, "vat/") {
				return fault.New(409, "no-iban", "Wohin soll das Geld für das Finanzamt? | Das Konto kenne ich noch nicht. | Trag es ein, es steht auf jedem Brief vom Finanzamt. Bucht das Finanzamt selbst ab, sag mir das.", "Where should the money for the tax office go? | I do not know its account yet. | Enter it, it stands on every letter from the tax office. If the tax office takes the money by itself, tell me so.").Then("confirmCompany")
			}
			if p.IBAN == "" {
				return fault.New(409, "no-iban",
					fmt.Sprintf("Wohin soll das Geld für %s? | Die Kontonummer kenne ich noch nicht. | Trag sie beim Kontakt ein.", p.Name),
					fmt.Sprintf("Where should the money for %s go? | I do not know their account yet. | Enter it with the contact.", p.Name)).Then("savePartner")
			}
			t := Transfer{Batch: out.Batch, Ref: code(), Name: p.Name, IBAN: p.IBAN, Text: p.Text, Sum: p.Sum, Day: day.String(), State: "ready", At: b.stamp()}
			t.Expense, _ = refID(r, "expense")
			t.Document, _ = refID(r, "document")
			t.Vat, _ = strings.CutPrefix(r, "vat/")
			if t.Vat == r {
				t.Vat = ""
			}
			// Prepared before: that file would pay it a second time, so it goes.
			if _, err := tx.ExecContext(ctx, `UPDATE transfer SET file=NULL WHERE batch IN (SELECT batch FROM transfer WHERE state='ready' AND (expense=? OR document=? OR vat<>'' AND vat=?))`, null(t.Expense), null(t.Document), t.Vat); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM transfer WHERE state IN ('ready','sent') AND (expense=? OR document=? OR vat<>'' AND vat=?)`, null(t.Expense), null(t.Document), t.Vat); err != nil {
				return err
			}
			if t.ID, err = b.DB.Insert(ctx, "transfer", store.Set{"batch": t.Batch, "expense": null(t.Expense), "document": null(t.Document), "vat": t.Vat, "ref": t.Ref, "name": t.Name, "iban": t.IBAN, "text": t.Text, "sum": t.Sum, "day": t.Day, "at": t.At}); err != nil {
				return err
			}
			if t.Code, err = pay.GiroCode(t.Name, t.IBAN, t.BIC, t.Sum, t.Text); err != nil {
				return badIBAN(err)
			}
			out.Transfers = append(out.Transfers, t)
			o.Transfers = append(o.Transfers, pay.Transfer{ID: t.Ref, Name: t.Name, IBAN: t.IBAN, Text: t.Text, Sum: t.Sum})
			names = append(names, t.Name)
		}
		if len(out.Transfers) == 0 {
			return fault.Bad("Was soll bezahlt werden? | Es ist nichts ausgewählt. | Wähl mindestens eine Zahlung.", "What should be paid? | Nothing is picked. | Pick at least one payment.")
		}
		store.Note(ctx, "payments", strings.Join(names, ", "))
		if err := b.restDue(ctx); err != nil {
			return err
		}
		if o.IBAN == "" {
			return nil // the codes work without our own account, the file does not
		}
		raw, err := pay.SEPA(o)
		if err != nil {
			return err
		}
		f, err := b.keep(ctx, fmt.Sprintf("%s %s.xml", text("Überweisungen", "Transfers").In(b.Lang()), day), raw)
		if err != nil {
			return err
		}
		out.File = f.ID
		_, err = tx.ExecContext(ctx, `UPDATE transfer SET file=? WHERE batch=?`, f.ID, out.Batch)
		return err
	})
	return out, err
}

// code names a transfer so that nobody else's has the same.
func code() string { return "EG" + rand.Text()[:14] }

// restDue takes the card about what is due off the desk and lays down what is left of it: whoever prepares one
// bill has not decided about the others.
func (b *Books) restDue(ctx context.Context) error {
	n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM proposal WHERE ref='payments' AND kind='payments' AND state='open'`)
	if err != nil {
		return err
	}
	if err := b.Desk.Drop(ctx, "payments", ""); err != nil || n == 0 {
		return err
	}
	return b.payDue(ctx)
}

// dueAnew brings the cards about what is to be paid up to date when a paper or an account on them changed.
func (b *Books) dueAnew(ctx context.Context) error {
	n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM proposal WHERE ref='payments' AND kind='payments' AND state='open'`)
	if err != nil {
		return err
	}
	if n == 0 {
		return b.askAccounts(ctx)
	}
	return b.payDue(ctx)
}

// payDue lays the transfers of the next days on the stack, before one is late or a discount is gone.
func (b *Books) payDue(ctx context.Context) error {
	if err := b.askAccounts(ctx); err != nil {
		return err
	}
	l, err := b.payables(ctx, 0)
	if err != nil {
		return err
	}
	soon := b.Today().Plus(4).String()
	var refs, names, fresh, missed []string
	var sum, saves amount.Cents
	to, taxes := "", 0
	for _, p := range l {
		if p.Ready != "" || p.IBAN == "" || p.Printed != "" || p.Due > soon && (p.Early == "" || p.Early > soon) {
			continue
		}
		if refs = append(refs, p.Ref); !slices.Contains(names, p.Name) {
			names = append(names, p.Name)
		}
		to = p.IBAN
		if sum, saves = sum+p.Sum, saves+p.Saves; p.Missed != "" && !slices.Contains(missed, p.Name) {
			missed = append(missed, p.Name)
		}
		if tax := strings.HasPrefix(p.Ref, "vat/"); tax {
			taxes++
		} else if p.Fresh {
			fresh = union(fresh, []string{p.Name + " (" + spaced(p.IBAN) + ")"})
		}
	}
	if len(refs) == 0 {
		return b.drop(ctx, "payments")
	}
	list := strings.Join(names, ", ")
	de, en := fmt.Sprintf("%d Rechnungen bezahlen, zusammen %s", len(refs), sum.Text("de", "EUR")), fmt.Sprintf("Pay %d bills, %s together", len(refs), sum.Text("en", "EUR"))
	if taxes > 0 {
		de, en = fmt.Sprintf("%d Zahlungen erledigen, zusammen %s", len(refs), sum.Text("de", "EUR")), fmt.Sprintf("Make %d payments, %s together", len(refs), sum.Text("en", "EUR"))
	}
	if len(refs) == 1 {
		de, en = fmt.Sprintf("%s bezahlen: %s", list, sum.Text("de", "EUR")), fmt.Sprintf("Pay %s: %s", list, sum.Text("en", "EUR"))
	}
	why := text("In den nächsten Tagen fällig: "+list+".", "Due in the next days: "+list+".")
	if len(refs) == 1 { // an assistant asks with these words and shows no card
		why = text("In den nächsten Tagen fällig. Das Geld geht auf "+spaced(to)+".", "Due in the next days. The money goes to "+spaced(to)+".")
	}
	switch {
	case len(fresh) == 1 && len(refs) == 1:
		why = text("In den nächsten Tagen fällig. Das Geld geht zum ersten Mal auf "+spaced(to)+". Hast du das bestellt?", "Due in the next days. The money goes to "+spaced(to)+" for the first time. Did you order that?")
	case len(fresh) > 0:
		why.De += " Zum ersten Mal auf dieses Konto: " + strings.Join(fresh, ", ") + ". Hast du das bestellt?"
		why.En += " For the first time to this account: " + strings.Join(fresh, ", ") + ". Did you order that?"
	}
	if len(missed) > 0 {
		why.De += " Schau vorher bei deiner Bank nach: Für " + strings.Join(missed, ", ") + " war schon einmal eine Überweisung fertig, auf dem Kontoauszug steht sie aber nicht."
		why.En += " Look at your bank first: a transfer for " + strings.Join(missed, ", ") + " was ready once before, but the statement does not show it."
	}
	if saves > 0 {
		why.De += " Das Skonto spart " + saves.Text("de", "EUR") + "."
		why.En += " Paying now saves " + saves.Text("en", "EUR") + "."
	}
	return b.propose(ctx, desk.Proposal{Op: "preparePayments", Kind: "payments", Ref: "payments", Rank: 55}, map[string]any{"refs": refs}, text(de, en), why,
		text("Bald kommen die ersten Mahnungen.", "The first reminders will come soon."))
}
