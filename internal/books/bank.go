package books

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/accounts"
	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/match"
	"github.com/eigen-hq/eigen-erp/internal/pay"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
)

const done = "done"

// Account is a bank account of the company.
type Account struct {
	ID         int64        `json:"id"`
	Name       string       `json:"name"`
	IBAN       string       `json:"iban,omitempty"`
	Balance    amount.Cents `json:"balance"`
	BalanceDay string       `json:"balanceDay,omitempty" db:"balance_day" jsonschema:"the day the balance is from: we know the account up to then"`
	At         string       `json:"at"`
}

// Entry is one movement on an account.
type Entry struct {
	ID      int64        `json:"id"`
	Account int64        `json:"account"`
	Key     string       `json:"-" db:"key"`
	Day     string       `json:"day"`
	Sum     amount.Cents `json:"sum" jsonschema:"above zero: money came in"`
	Name    string       `json:"name"`
	IBAN    string       `json:"iban,omitempty"`
	Text    string       `json:"text,omitempty"`
	Ref     string       `json:"-" db:"ref"`
	Reason  string       `json:"-" db:"reason"`
	State   string       `json:"state" jsonschema:"open: nobody knows yet what it is for; done"`
	Purpose string       `json:"purpose,omitempty" jsonschema:"what it is for when no paper belongs to it"`
	Why     string       `json:"why,omitempty" jsonschema:"how that was found: number, transfer, person, several, part, sum, currency (a paper in another currency), words, before, hand"`
	Hint    *match.Hit   `json:"hint,omitempty" db:"hint,json" jsonschema:"what it could be; a person decides"`
	Handed  string       `json:"handed,omitempty"`
	At      string       `json:"at"`
	// NoPaper says that nobody will find a paper for it.
	NoPaper bool   `json:"noPaper,omitempty" db:"no_paper"`
	Lost    string `json:"lost,omitempty" jsonschema:"why there is no paper"`
	Papers  []Paid `json:"papers" db:"-" jsonschema:"what it paid"`
	Says    string `json:"says,omitempty" db:"-" jsonschema:"what it is for, in words"`
}

// Paid is a paper a movement belongs to.
type Paid struct {
	Ref   string       `json:"ref" jsonschema:"such as document/12 or expense/3"`
	Name  string       `json:"name"`
	Sum   amount.Cents `json:"sum"`
	Early amount.Cents `json:"early,omitempty"`
}

const entryCols = `SELECT e.id, e.account, e.key, e.day, e.sum, e.name, e.iban, e.text, e.ref, e.reason, e.state, e.purpose, e.why, e.hint, e.handed, e.at, l.id IS NOT NULL AS no_paper, l.reason AS lost
  FROM entry e LEFT JOIN lost_paper l ON l.entry=e.id `

func (e Entry) bank() bank.Entry {
	d, _ := sales.ParseDay(e.Day)
	return bank.Entry{ID: e.Key, Day: d, Sum: e.Sum, Name: e.Name, IBAN: e.IBAN, Text: e.Text, Ref: e.Ref, Reason: e.Reason}
}

func (b *Books) entries(ctx context.Context, where string, args ...any) ([]Entry, error) {
	l, _, err := b.entriesUpTo(ctx, math.MaxInt32, where, args...)
	return l, err
}

// entriesUpTo says as well whether there are more. What nobody has explained yet is never among those left out.
func (b *Books) entriesUpTo(ctx context.Context, most int, where string, args ...any) ([]Entry, bool, error) {
	l, err := store.All[Entry](ctx, b.DB, entryCols+`WHERE `+where+` ORDER BY e.state='open' AND l.id IS NULL DESC, e.day DESC, e.id DESC LIMIT `+itoa(most+1), args...)
	more := len(l) > most
	l = l[:min(most, len(l))]
	slices.SortFunc(l, func(a, b Entry) int { return cmp.Or(cmp.Compare(b.Day, a.Day), cmp.Compare(b.ID, a.ID)) })
	for part := range slices.Chunk(l, 500) {
		if err := b.paid(ctx, part); err != nil {
			return l, more, err
		}
	}
	return l, more, err
}

// paid adds to movements what they pay.
func (b *Books) paid(ctx context.Context, l []Entry) error {
	at := map[int64]int{}
	ids := make([]int64, len(l))
	lang := b.lang(ctx)
	for i := range l {
		at[l[i].ID], ids[i] = i, l[i].ID
		if p, ok := accounts.Without(l[i].Purpose, l[i].Sum > 0); ok {
			l[i].Says = p.Name[lang]
		}
	}
	papers, err := store.All[struct {
		Entry int64        `json:"entry"`
		Ref   string       `json:"ref"`
		Name  string       `json:"name"`
		Sum   amount.Cents `json:"sum"`
		Early amount.Cents `json:"early"`
	}](ctx, b.DB, `SELECT y.entry, CASE WHEN y.document IS NULL THEN 'expense/'||y.expense ELSE 'document/'||y.document END AS ref,
		coalesce(d.number||' '||coalesce(p.name,''), coalesce(q.name,x.doc->>'$.supplier.name','')) AS name, y.sum, y.early
		FROM payment y LEFT JOIN document d ON d.id=y.document LEFT JOIN partner p ON p.id=d.partner LEFT JOIN expense x ON x.id=y.expense LEFT JOIN partner q ON q.id=x.partner
		WHERE y.entry IN (`+marks(len(ids))+`) ORDER BY y.id`, anys(ids)...)
	for _, p := range papers {
		e := &l[at[p.Entry]]
		e.Papers = append(e.Papers, Paid{p.Ref, p.Name, p.Sum, p.Early})
	}
	return err
}

func (b *Books) entry(ctx context.Context, id int64) (Entry, error) {
	l, err := b.entries(ctx, `e.id=?`, id)
	if err != nil || len(l) == 0 {
		return Entry{}, fault.Missing("Diese Bewegung", "This movement").With(err)
	}
	return l[0], nil
}

// Candidate is a paper a movement could belong to.
type Candidate struct {
	Ref  string       `json:"ref"`
	Name string       `json:"name"`
	Text string       `json:"text,omitempty"`
	Day  string       `json:"day"`
	Rest amount.Cents `json:"rest" jsonschema:"what is open on it"`
	Hint bool         `json:"hint,omitempty" jsonschema:"the likeliest"`
	// Printed is the sum on a paper in another currency. It is paid with whatever left the account.
	Printed string `json:"printed,omitempty" jsonschema:"the sum on a paper in another currency; rest is then only an estimate, and the whole movement pays it"`
	// Said: it counts as paid already, because somebody said so. The movement takes the place of that.
	Said string `json:"said,omitempty" jsonschema:"cash or word: it is down as paid already that way, and this movement would take the place of that"`
}

type assignIn struct {
	Entry  int64 `json:"entry"`
	Papers []struct {
		Ref string       `json:"ref" jsonschema:"such as document/12 or expense/3"`
		Sum amount.Cents `json:"sum,omitempty" jsonschema:"how much of it; left out: as much as is open and there"`
	} `json:"papers"`
	Rest string `json:"rest,omitempty" jsonschema:"when a customer paid a little less: early (a discount for paying soon) lets the rest go; left out, the rest stays open"`
}

// entryQuery narrows a list of movements.
type entryQuery struct {
	Account int64  `json:"account,omitempty"`
	State   string `json:"state,omitempty" jsonschema:"open, done or missing"`
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
	Text    string `json:"text,omitempty" jsonschema:"words that all stand in the name, the text or the papers it paid, or the beginning of the sum"`
}

func (b *Books) findEntries(ctx context.Context, most int, in entryQuery) ([]Entry, bool, error) {
	some := most
	if in.Text != "" {
		some = math.MaxInt32 // what a movement is for in words is known only once it is read
	}
	l, more, err := b.entriesUpTo(ctx, some, `(?1=0 OR e.account=?1) AND (?2='' OR ?2='missing' AND `+missing+` OR e.state=?2) AND e.day>=?3 AND (?4='' OR e.day<=?4)`, in.Account, in.State, in.From, in.To)
	if in.Text != "" {
		l = slices.DeleteFunc(l, func(e Entry) bool {
			texts := []string{e.Name, e.Text, e.Says}
			for _, p := range e.Papers {
				texts = append(texts, p.Name)
			}
			return !finds(in.Text, e.Sum, texts...)
		})
		l, more = l[:min(most, len(l))], len(l) > most
	}
	return l, more, err
}

// entriesOut is the accounts with a list of what moved on them.
type entriesOut struct {
	Accounts []Account `json:"accounts"`
	Entries  []Entry   `json:"entries"`
	More     bool      `json:"more,omitempty" jsonschema:"there are older ones: narrow it to see them"`
}

func (b *Books) bankOps() {
	op.Add(b.R, op.Op{Name: "listEntries", Kind: op.Read, Title: text("Konto ansehen", "See the account"),
		About: "The company's bank accounts with their balance, and the movements on them, newest first: who, how much, and which paper or purpose it belongs to; sums say what came in and went out. state open are those nobody has explained yet; missing are payments we have no paper for."},
		func(ctx context.Context, in entryQuery) (entriesOut, error) {
			var out entriesOut
			var err error
			if out.Accounts, err = b.accounts(ctx); err != nil {
				return out, err
			}
			out.Entries, out.More, err = b.findEntries(ctx, onePage, in)
			return out, err
		})
	type entryOut struct {
		Entry      Entry       `json:"entry"`
		Candidates []Candidate `json:"candidates" jsonschema:"open papers it could belong to, the likeliest first"`
	}
	op.Add(b.R, op.Op{Name: "getEntry", Kind: op.Read, Title: text("Bewegung ansehen", "See a movement"),
		About: "One movement on the account, what it belongs to, and the open papers it could belong to."},
		func(ctx context.Context, in documentID) (entryOut, error) {
			e, err := b.entry(ctx, in.ID)
			if err != nil {
				return entryOut{}, err
			}
			c, err := b.candidates(ctx, e)
			return entryOut{e, c}, err
		})
	op.Add(b.R, op.Op{Name: "assignEntry", Kind: op.Write, Title: text("Zahlung zugeordnet", "Matched a payment"), Does: text("Zahlung zuordnen", "Match a payment"),
		About: "Says which invoices or bills a movement on the account pays. Several papers for one payment and several payments for one paper are fine."},
		func(ctx context.Context, in assignIn) (Entry, error) {
			e, err := b.entry(ctx, in.Entry)
			if err != nil {
				return e, err
			}
			err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				if err := b.free(ctx, e); err != nil {
					return err
				}
				left := e.Sum.Abs()
				var parts []match.Part
				for _, p := range in.Papers {
					if p.Ref, err = b.refOf(ctx, p.Ref); err != nil {
						return err
					}
					if slices.ContainsFunc(parts, func(x match.Part) bool { return x.ID == p.Ref && (p.Sum <= 0 || p.Sum == x.Sum) }) {
						continue // each paper once
					}
					o, err := b.openPaper(ctx, p.Ref)
					if told, ok, err2 := b.told(ctx, p.Ref, cmp.Or(p.Sum, left)); err2 != nil {
						return err2
					} else if ok {
						o, err = told, nil
					}
					if err != nil {
						return err
					}
					for _, x := range parts { // one paper named twice: what was said to be paid, and the rest of it
						if x.ID == p.Ref && o.Said.IsZero() && p.Sum > o.Rest {
							return notOpen()
						}
					}
					if o.In != (e.Sum > 0) {
						return fault.New(409, "wrong-way", "Das passt nicht zusammen. | Hier kam Geld herein, das Papier will aber welches hinaus, oder umgekehrt. | Nimm ein anderes Papier.", "These do not belong together. | Money came in here while the paper wants it out, or the other way round. | Pick another paper.")
					}
					sum := p.Sum
					if o.Currency != "" {
						sum = left // whatever left the account is what it cost
					} else if sum <= 0 {
						sum = min(left, o.Rest)
					}
					if sum <= 0 || sum > left {
						return fault.New(409, "too-much", "So viel war es nicht. | Die Teile ergeben mehr, als auf dem Konto bewegt wurde. | Verteil es neu.", "It was not that much. | The parts come to more than what moved on the account. | Share it out again.")
					}
					left -= sum
					part := match.Part{ID: p.Ref, Sum: sum}
					if in.Rest == "early" && o.Rest > sum && o.Currency == "" {
						if byAI(ctx) && (o.Rest-sum)*10 > o.Rest {
							return needsYes("writeOff") // that is no discount, it is giving up on money
						}
						part.Early = o.Rest - sum
					}
					parts = append(parts, part)
				}
				if len(parts) == 0 {
					return fault.Bad("Wozu gehört die Zahlung? | Es ist kein Papier ausgewählt. | Wähl eine Rechnung oder einen Beleg.", "What does the payment belong to? | No paper is picked. | Pick an invoice or a bill.")
				}
				return b.pays(ctx, e, parts, "hand")
			})
			if err != nil {
				return e, err
			}
			return b.entry(ctx, e.ID)
		})
	op.Add(b.R, op.Op{Name: "setPurpose", Kind: op.Write, Rare: true, Title: text("Bewegung erklärt", "Explained a movement"), Does: text("Bewegung erklären", "Explain a movement"),
		About: "Says what a movement without a paper is for, such as wages, tax, private or between own accounts, or a cost with a contract behind it instead of a bill, such as rent or insurance (keys from listCategories). The next one from the same sender is recognized."},
		func(ctx context.Context, in struct {
			Entry   int64  `json:"entry"`
			Purpose string `json:"purpose"`
		}) (Entry, error) {
			e, err := b.entry(ctx, in.Entry)
			if err != nil {
				return e, err
			}
			p, ok := accounts.Without(in.Purpose, e.Sum > 0)
			if !ok {
				return e, fault.Bad("Das passt nicht zu dieser Bewegung. | | Such etwas anderes aus.", "That does not fit this movement. | | Pick something else.").Then("listCategories")
			}
			if e.Handed != "" {
				return e, handedStays()
			}
			store.Note(ctx, ref("entry", e.ID), text(e.what("de"), e.what("en")).Both())
			err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				if err := b.free(ctx, e); err != nil {
					return err
				}
				if err := b.drop(ctx, ref("entry", e.ID)); err != nil {
					return err
				}
				return b.DB.Update(ctx, "entry", e.ID, store.Set{"state": done, "purpose": p.Key, "why": "hand", "hint": ""})
			})
			if err != nil {
				return e, err
			}
			b.matchSoon(ctx)
			return b.entry(ctx, e.ID)
		})
	op.Add(b.R, op.Op{Name: "releaseEntry", Kind: op.Write, Rare: true, Title: text("Zuordnung gelöst", "Released a payment"), Does: text("Zuordnung lösen", "Release a payment"),
		About: "Takes back what a movement was matched with, so it is open again. It is not matched by itself again."},
		func(ctx context.Context, in struct {
			Entry int64 `json:"entry"`
		}) (Entry, error) {
			e, err := b.entry(ctx, in.Entry)
			if err != nil {
				return e, err
			}
			if e.Handed != "" {
				return e, handedStays()
			}
			store.Note(ctx, ref("entry", e.ID), text(e.what("de"), e.what("en")).Both())
			err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				if err := b.free(ctx, e); err != nil {
					return err
				}
				return b.DB.Update(ctx, "entry", e.ID, store.Set{"state": open, "purpose": "", "why": "hand", "hint": ""})
			})
			if err != nil {
				return e, err
			}
			return b.entry(ctx, e.ID)
		})
	op.Add(b.R, op.Op{Name: "noPaper", Kind: op.Write, Title: text("Beleg fehlt endgültig", "No paper to be had"), Does: text("Festhalten, dass ein Beleg fehlt", "Note that there is no paper to be had"),
		About: "Says that there is no paper for a payment and none will come, so nobody asks again. It costs the tax in it."},
		func(ctx context.Context, in struct {
			Entry    int64    `json:"entry"`
			Category Category `json:"category,omitempty" jsonschema:"what it was for"`
			Reason   string   `json:"reason,omitempty"`
		}) (Entry, error) {
			e, err := b.entry(ctx, in.Entry)
			if err != nil {
				return e, err
			}
			store.Note(ctx, ref("entry", e.ID), text(e.what("de"), e.what("en")).Both())
			if _, _, err := b.DB.Exec(ctx, `INSERT INTO lost_paper (entry, reason, at) VALUES (?,?,?) ON CONFLICT(entry) DO UPDATE SET reason=excluded.reason`, e.ID, strings.TrimSpace(string(in.Category)+" "+in.Reason), b.stamp()); err != nil {
				return e, err
			}
			return b.entry(ctx, e.ID)
		})
	op.Add(b.R, op.Op{Name: "recordPayment", Kind: op.Write, Title: text("Zahlung eingetragen", "Recorded a payment"), Does: text("Zahlung eintragen", "Record a payment"),
		About: "Notes that a paper was paid without a movement on a known account: in cash, or because someone says so. With a bank statement this happens by itself."},
		func(ctx context.Context, in struct {
			Ref string       `json:"ref" jsonschema:"the paper, such as document/12 or expense/3, or the number written on it"`
			Sum amount.Cents `json:"sum,omitempty" jsonschema:"left out: all that is open; for a paper in another currency what it cost in euros"`
			Day sales.Day    `json:"day,omitzero" jsonschema:"left out: today"`
			How string       `json:"how,omitempty" jsonschema:"cash, or word (someone says so); word when left out"`
		}) (Paid, error) {
			b.once.Lock()
			defer b.once.Unlock()
			ref, err := b.refOf(ctx, in.Ref)
			if err != nil {
				return Paid{}, err
			}
			in.Ref = ref
			o, err := b.openPaper(ctx, in.Ref)
			if err != nil {
				return Paid{}, err
			}
			if o.Currency != "" && in.Sum <= 0 {
				id, _ := refID(in.Ref, "expense")
				e, err := b.expense(ctx, id)
				if err != nil {
					return Paid{}, err
				}
				if in.Sum = e.Doc.Gross; e.guessed() {
					return Paid{}, needEuros(e.Doc, "recordPayment")
				}
			}
			if in.Sum <= 0 || in.Sum > o.Rest && o.Currency == "" {
				in.Sum = o.Rest
			}
			if in.How != "cash" {
				in.How = "word"
			}
			if in.Day.IsZero() {
				in.Day = b.Today()
			}
			store.Note(ctx, in.Ref, strings.TrimSpace(o.Name+" "+o.Number))
			return Paid{Ref: in.Ref, Name: o.Name, Sum: in.Sum}, b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				return b.addPayment(ctx, in.Ref, 0, in.Day.String(), in.Sum, 0, in.How)
			})
		})
	op.Add(b.R, op.Op{Name: "saveAccount", Kind: op.Write, Title: text("Konto gespeichert", "Saved an account"), Does: text("Konto speichern", "Save an account"),
		About: "Adds a bank account of the company or changes its name. Accounts also appear by themselves with their first statement."},
		func(ctx context.Context, in struct {
			ID   int64  `json:"id,omitempty"`
			Name string `json:"name"`
			IBAN string `json:"iban,omitempty"`
		}) (Account, error) {
			s := store.Set{"name": strings.TrimSpace(in.Name)}
			if in.IBAN != "" {
				clean, err := pay.IBAN(in.IBAN)
				if err != nil {
					return Account{}, badIBAN(err)
				}
				s["iban"] = clean
			}
			var err error
			if in.ID == 0 {
				s["at"] = b.stamp()
				in.ID, err = b.DB.Insert(ctx, "account", s)
			} else {
				err = b.DB.Update(ctx, "account", in.ID, s)
			}
			if err != nil {
				return Account{}, err
			}
			store.Note(ctx, "account", in.Name)
			return store.One[Account](ctx, b.DB, `SELECT id, name, iban, balance, balance_day, at FROM account WHERE id=?`, in.ID)
		})
	op.Add(b.R, op.Op{Name: "matchPayments", Kind: op.Write, Title: text("Zahlungen zugeordnet", "Matched payments"), Does: text("Zahlungen zuordnen", "Match payments"),
		About: "Looks through all unexplained movements once more and matches what is certain. It also happens by itself whenever a statement or a paper comes in."},
		func(ctx context.Context, _ app.None) (struct {
			Found int `json:"found"`
		}, error) {
			n, err := b.matchAll(ctx)
			return struct {
				Found int `json:"found"`
			}{n}, err
		})
}

// missing picks payments out that should have a paper and have none.
const missing = `(e.sum<0 AND e.state='open' AND l.id IS NULL)`

func (e Entry) what(lang string) string {
	name := e.Name
	if name == "" {
		name = e.Text
	}
	return name + ", " + e.Sum.Text(lang, "EUR")
}

func (b *Books) accounts(ctx context.Context) ([]Account, error) {
	return store.All[Account](ctx, b.DB, `SELECT id, name, iban, balance, balance_day, at FROM account ORDER BY id`)
}

// addStatements takes over what is new on statements.
func (b *Books) addStatements(ctx context.Context, list []bank.Statement) (fresh, seen int, err error) {
	err = b.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
		c, err := b.company(ctx)
		if err != nil {
			return err
		}
		for _, st := range list {
			all, err := b.accounts(ctx)
			if err != nil {
				return err
			}
			var a Account
			for _, x := range all {
				if st.IBAN != "" && x.IBAN == st.IBAN || st.IBAN == "" && len(all) == 1 {
					a = x
				}
			}
			if a.ID == 0 {
				a.IBAN = st.IBAN
				if a.IBAN == "" && len(all) == 0 {
					a.IBAN = c.Seller.IBAN
				}
				a.Name = text("Geschäftskonto", "Business account").In(b.Lang())
				if len(all) > 0 {
					a.Name = fmt.Sprintf("%s %d", text("Konto", "Account").In(b.Lang()), len(all)+1)
				}
				if a.ID, err = b.DB.Insert(ctx, "account", store.Set{"name": a.Name, "iban": a.IBAN, "at": b.stamp()}); err != nil {
					return err
				}
			}
			var moved amount.Cents
			last := a.BalanceDay
			here, twins, err := b.known(ctx, a.ID, st.Entries)
			if err != nil {
				return err
			}
			for _, e := range st.Entries {
				seen++
				if here[e.ID] {
					continue
				}
				if i := slices.IndexFunc(twins, e.Same); i >= 0 {
					twins = slices.Delete(twins, i, i+1)
					continue
				}
				r, err := tx.ExecContext(ctx, `INSERT INTO entry (account, key, day, sum, name, iban, text, ref, reason, at) VALUES (?,?,?,?,?,?,?,?,?,?) ON CONFLICT(account, key) DO NOTHING`,
					a.ID, e.ID, e.Day.String(), int64(e.Sum), e.Name, e.IBAN, e.Text, e.Ref, e.Reason, b.stamp())
				if err != nil {
					return err
				}
				if n, _ := r.RowsAffected(); n > 0 {
					fresh++
					moved += e.Sum
					last = max(last, e.Day.String())
				}
			}
			switch {
			case !st.BalanceDay.IsZero() && st.BalanceDay.String() >= a.BalanceDay:
				err = b.DB.Update(ctx, "account", a.ID, store.Set{"balance": st.Balance, "balance_day": st.BalanceDay.String()})
			case st.BalanceDay.IsZero() && last != "":
				// The file does not say: what moved is added to what we knew.
				err = b.DB.Update(ctx, "account", a.ID, store.Set{"balance": a.Balance + moved, "balance_day": last})
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
	return fresh, seen, err
}

// known is what we have from the days of these movements: which of them are here already, by their keys, and what came
// in another kind of file, where one of them may have a twin.
func (b *Books) known(ctx context.Context, account int64, l []bank.Entry) (here map[string]bool, twins []bank.Entry, err error) {
	if len(l) == 0 {
		return nil, nil, nil
	}
	first, last := l[0].Day.String(), ""
	keys := map[string]bool{}
	for _, e := range l {
		first, last, keys[e.ID] = min(first, e.Day.String()), max(last, e.Day.String()), true
	}
	old, err := store.All[Entry](ctx, b.DB, entryCols+`WHERE e.account=? AND e.day BETWEEN ? AND ? ORDER BY e.id`, account, first, last)
	here = map[string]bool{}
	for _, e := range old {
		if keys[e.Key] {
			here[e.Key] = true
		} else {
			twins = append(twins, e.bank())
		}
	}
	return here, twins, err
}

// openPapers is everything that still waits for money, in or out.
func (b *Books) openPapers(ctx context.Context) ([]match.Open, error) {
	type row struct {
		Ref      string       `json:"ref"`
		In       bool         `json:"in"`
		Number   string       `json:"number"`
		Customer int          `json:"customer"`
		Rest     amount.Cents `json:"rest"`
		Name     string       `json:"name"`
		IBANs    []string     `json:"ibans" db:"ibans,json"`
		Day      string       `json:"day"`
		Due      string       `json:"due"`
		Gross    amount.Cents `json:"gross"`
		Lost     bool         `json:"lost"`
		Also     []string     `json:"also" db:"also,json"`
		Early    struct {
			Rate amount.Rate `json:"rate"`
			Days int         `json:"days"`
		} `json:"early" db:"early,json"`
		Currency string           `json:"currency"`
		Foreign  *expense.Foreign `json:"foreign" db:"foreign,json"`
	}
	l, err := store.All[row](ctx, b.DB, `SELECT 'document/'||d.id AS ref, d.gross-d.paid>0 AS "in", d.number, p.customer, abs(d.gross-d.paid) AS rest, coalesce(p.name,'') AS name, p.ibans, d.day, d.due, abs(d.gross) AS gross, d.doc->'$.early' AS early, '' AS currency, NULL AS "foreign",
			d.state='lost' AS lost, (SELECT json_group_array(number) FROM document x WHERE x.merged=d.id OR x.id=d.replaces) AS also
		FROM document d LEFT JOIN partner p ON p.id=d.partner WHERE d.kind<>'quote' AND d.state IN ('open','lost') AND d.gross<>d.paid
		UNION ALL SELECT 'expense/'||e.id, e.gross-e.paid<0 OR e.gross=0 AND e.doc->>'$.credit'=1, e.number, NULL, abs(e.gross-e.paid), coalesce(w.name, p.name, ''), coalesce(w.ibans, p.ibans), e.day, e.due, abs(e.gross), e.doc->'$.early',
			coalesce(e.doc->>'$.currency',''), CASE WHEN e.how<>'person' THEN e.doc->'$.foreign' END, 0, '[]'
		FROM expense e LEFT JOIN partner p ON p.id=e.partner LEFT JOIN partner w ON w.id=e.person WHERE e.state IN ('ok','look') AND e.how<>'cash' AND (e.gross<>e.paid OR e.gross=0 AND e.paid=0 AND e.how<>'person' AND e.doc->'$.foreign' IS NOT NULL)`)
	if err != nil {
		return nil, err
	}
	var out []match.Open
	for _, r := range l {
		o := match.Open{ID: r.Ref, In: r.In, Number: r.Number, Rest: r.Rest, Name: r.Name, IBANs: r.IBANs, Lost: r.Lost, Also: r.Also}
		if r.Customer != 0 {
			o.Customer = itoa(r.Customer)
		}
		o.Date, _ = sales.ParseDay(r.Day)
		o.Due, _ = sales.ParseDay(r.Due)
		if r.Early.Rate != 0 && r.Rest == r.Gross && !o.Date.IsZero() {
			o.Early, o.EarlyUntil = r.Rest-r.Rest.Percent(r.Early.Rate), o.Date.Plus(r.Early.Days)
		}
		if r.Foreign != nil {
			o.Currency, o.Printed, o.Spread = r.Currency, r.Foreign.Gross, r.Foreign.Spread()
		}
		out = append(out, o)
	}
	// Our own transfers come back with the name we gave them.
	ready, err := store.All[Transfer](ctx, b.DB, transferCols+`WHERE state IN ('ready','sent')`)
	for _, t := range ready {
		id := ref("expense", t.Expense)
		if t.Document != 0 {
			id = ref("document", t.Document)
		}
		for i := range out {
			if out[i].ID == id {
				out = append(out, match.Open{ID: id, In: false, Ref: t.Ref, Rest: t.Sum, Name: t.Name, IBANs: []string{t.IBAN}})
				break
			}
		}
	}
	return out, err
}

func (b *Books) openPaper(ctx context.Context, ref string) (match.Open, error) {
	all, err := b.openPapers(ctx)
	if err != nil {
		return match.Open{}, err
	}
	for _, o := range all {
		if o.ID == ref {
			return o, nil
		}
	}
	// A bill in another currency has cost what left the account, also when that happens twice.
	if id, ok := refID(ref, "expense"); ok {
		e, err := b.expense(ctx, id)
		if err != nil {
			return match.Open{}, err
		}
		if e.Doc.Abroad() && e.ours() && e.Handed == "" && e.Doc.Foreign != nil && (e.State == fine || e.State == look) {
			return match.Open{ID: ref, In: e.Doc.Credit, Number: e.Number, Name: b.billName(ctx, e), Currency: e.Doc.Currency, Printed: e.Doc.Foreign.Gross}, nil
		}
	}
	return match.Open{}, notOpen()
}

func (b *Books) candidates(ctx context.Context, e Entry) ([]Candidate, error) {
	all, err := b.openPapers(ctx)
	if err != nil || e.State == done {
		return nil, err
	}
	hint := map[string]bool{}
	if e.Hint != nil {
		for _, p := range e.Hint.Parts {
			hint[p.ID] = true
		}
	}
	told, err := b.toldPapers(ctx)
	if err != nil {
		return nil, err
	}
	for _, o := range told {
		if o.Rest == e.Sum.Abs() {
			all = append(all, o)
		}
	}
	var first, near, rest []Candidate
	for _, o := range all {
		if o.In != (e.Sum > 0) || o.Ref != "" {
			continue
		}
		c := Candidate{Ref: o.ID, Name: o.Name, Text: o.Number, Day: o.Date.String(), Rest: o.Rest, Hint: hint[o.ID]}
		if o.Currency != "" {
			c.Printed = o.Printed.Text(b.lang(ctx), o.Currency)
		}
		if o.Cash {
			c.Said = "cash"
		} else if !o.Said.IsZero() {
			c.Said = "word"
		}
		switch {
		case c.Hint:
			first = append(first, c)
		case o.Rest == e.Sum.Abs():
			near = append(near, c)
		default:
			rest = append(rest, c)
		}
	}
	out := append(append(first, near...), rest...)
	return out[:min(len(out), 30)], nil
}

// addPayment settles a paper with money.
func (b *Books) addPayment(ctx context.Context, paper string, entry int64, day string, sum, early amount.Cents, how string) error {
	s := store.Set{"entry": null(entry), "day": day, "sum": sum, "early": early, "how": how, "at": b.stamp()}
	id, document := refID(paper, "document")
	if document {
		s["document"] = id
		if d, err := b.document(ctx, id); err != nil {
			return err
		} else if d.Step == sales.Part {
			s["early"] = amount.Cents(0) // the final invoice asks for what is left
		}
	} else if id, _ = refID(paper, "expense"); id != 0 {
		s["expense"] = id
	}
	if _, err := b.DB.Insert(ctx, "payment", s); err != nil {
		return err
	}
	if document {
		if err := b.settle(ctx, id); err != nil {
			return err
		}
	} else if err := b.settleExpense(ctx, id); err != nil {
		return err
	}
	return b.reminded(ctx, paper)
}

// settleExpense works out again what is paid of a bill.
func (b *Books) settleExpense(ctx context.Context, id int64) error {
	e, err := b.expense(ctx, id)
	if err != nil {
		return err
	}
	got, err := store.One[amount.Cents](ctx, b.DB, `SELECT coalesce(sum(sum+early),0) FROM payment WHERE expense=?`, id)
	if err != nil {
		return err
	}
	if e.Doc.Credit {
		got = -got
	}
	if e.How == "cash" {
		got = e.Gross
	}
	// A paper in another currency cost what left the account. It is paid with that, whatever the estimate was.
	if e.Doc.Abroad() && e.ours() {
		if e.Handed != "" {
			if got != 0 {
				got = e.Gross // the tax advisor has the sum already, a few cents of a difference are theirs
			}
		} else if err := b.judge(ctx, e, "", false); err != nil {
			return err
		}
	}
	if err := b.DB.Update(ctx, "expense", id, store.Set{"paid": got}); err != nil {
		return err
	}
	return b.Jobs.Add(ctx, "due", "", struct{}{}, time.Time{})
}

// pays books a movement on the papers it belongs to.
func (b *Books) pays(ctx context.Context, e Entry, parts []match.Part, why string) error {
	purpose := ""
	for _, p := range parts {
		there, way, err := b.arrived(ctx, e, p)
		if err != nil {
			return err
		}
		if there {
			purpose = way
			continue
		}
		if err := b.addPayment(ctx, p.ID, e.ID, e.Day, p.Sum, p.Early, "bank"); err != nil {
			return err
		}
	}
	if err := b.learnIBAN(ctx, e, parts); err != nil {
		return err
	}
	if why == "transfer" {
		if _, _, err := b.DB.Exec(ctx, `UPDATE transfer SET state='seen' WHERE ref=?`, e.Ref); err != nil {
			return err
		}
	}
	store.Note(ctx, ref("entry", e.ID), text(e.what("de"), e.what("en")).Both())
	if err := b.drop(ctx, ref("entry", e.ID)); err != nil {
		return err
	}
	return b.DB.Update(ctx, "entry", e.ID, store.Set{"state": done, "why": why, "hint": "", "purpose": purpose})
}

// toldPapers are the papers that count as paid because somebody said so, or in cash, while no movement shows it.
// The movement may still come: money on the account somebody saw, or a receipt that was not paid in cash after all.
func (b *Books) toldPapers(ctx context.Context) ([]match.Open, error) {
	l, err := store.All[struct {
		Ref    string       `json:"ref"`
		In     bool         `json:"in"`
		Number string       `json:"number"`
		Name   string       `json:"name"`
		Nr     int          `json:"nr"`
		IBANs  []string     `json:"ibans" db:"ibans,json"`
		Day    string       `json:"day"`
		Sum    amount.Cents `json:"sum"`
		Cash   bool         `json:"cash"`
	}](ctx, b.DB, `SELECT 'document/'||d.id AS ref, d.kind<>'cancellation' AS "in", d.number, coalesce(p.name,'') AS name, p.customer AS nr, p.ibans, y.day, y.sum, y.how='cash' AS cash
		FROM payment y JOIN document d ON d.id=y.document LEFT JOIN partner p ON p.id=d.partner WHERE y.entry IS NULL AND (y.how='word' OR y.how='cash' AND y.handed='')
		UNION ALL SELECT 'expense/'||e.id, e.gross<0, e.number, coalesce(w.name, p.name, ''), NULL, coalesce(w.ibans, p.ibans), y.day, y.sum, y.how='cash'
		FROM payment y JOIN expense e ON e.id=y.expense LEFT JOIN partner p ON p.id=e.partner LEFT JOIN partner w ON w.id=e.person WHERE y.entry IS NULL AND (y.how='word' OR y.how='cash' AND y.handed='') AND e.how<>'cash'
		UNION ALL SELECT 'expense/'||e.id, e.gross<0, e.number, coalesce(p.name, ''), NULL, p.ibans, e.day, abs(e.gross), 1
		FROM expense e LEFT JOIN partner p ON p.id=e.partner WHERE e.how='cash' AND e.handed='' AND e.gross<>0 AND e.state IN ('ok','look') AND e.doc->'$.foreign' IS NULL AND e.doc->'$.trip' IS NULL`)
	if err != nil {
		return nil, err
	}
	out := make([]match.Open, 0, len(l))
	for _, x := range l {
		o := match.Open{ID: x.Ref, In: x.In, Number: x.Number, Name: x.Name, IBANs: x.IBANs, Rest: x.Sum, Cash: x.Cash}
		if x.Nr != 0 {
			o.Customer = itoa(x.Nr)
		}
		o.Said, _ = sales.ParseDay(x.Day)
		o.Date, o.Due = o.Said, o.Said
		out = append(out, o)
	}
	return out, nil
}

// told is such a paper with this very sum.
func (b *Books) told(ctx context.Context, ref string, sum amount.Cents) (match.Open, bool, error) {
	l, err := b.toldPapers(ctx)
	i := slices.IndexFunc(l, func(o match.Open) bool { return o.ID == ref && o.Rest == sum })
	if err != nil || i < 0 {
		return match.Open{}, false, err
	}
	return l[i], true, nil
}

// arrived puts a movement in the place of what somebody only told us was paid. The purpose is for the rare
// case that the tax advisor has the word already: there the money is under way, and now it is there.
func (b *Books) arrived(ctx context.Context, e Entry, p match.Part) (bool, string, error) {
	if id, ok := refID(p.ID, "expense"); ok {
		x, err := b.expense(ctx, id)
		if err != nil {
			return false, "", err
		}
		if x.How == "cash" && x.Handed == "" { // it left the account, so it was not cash
			x.Doc.Cash, x.Doc.Paid, x.Doc.Debit = false, false, true
			return false, "", b.DB.Update(ctx, "expense", id, store.Set{"how": "card", "doc": x.Doc, "paid": amount.Cents(0)})
		}
	}
	kind, id, _ := strings.Cut(p.ID, "/")
	if kind != "document" && kind != "expense" {
		return false, "", nil
	}
	l, err := store.All[Payment](ctx, b.DB, paymentCols+`WHERE `+kind+`=? AND entry IS NULL AND sum=? AND (how='word' OR how='cash' AND handed='') ORDER BY how DESC, id LIMIT 1`, id, p.Sum)
	if err != nil || len(l) == 0 {
		return false, "", err
	}
	s, purpose := store.Set{"entry": e.ID, "how": "bank", "day": e.Day}, ""
	if y := l[0]; y.Handed != "" {
		s["handed"] = "" // on a word alone nothing was booked
		if y.Document != 0 {
			d, err := b.document(ctx, y.Document)
			if err != nil {
				return false, "", err
			}
			if d.Step == sales.Part { // but the tax on an advance was
				delete(s, "handed")
				delete(s, "day")
				purpose = "transfer"
				if e.Sum > 0 {
					purpose = "transfer-in"
				}
			}
		}
	}
	return true, purpose, b.DB.Update(ctx, "payment", l[0].ID, s)
}

// learnIBAN remembers from which account someone pays, so the next payment is recognized.
func (b *Books) learnIBAN(ctx context.Context, e Entry, parts []match.Part) error {
	if e.IBAN == "" || e.Sum < 0 {
		return nil // whom we pay we know; an account to pay to is only learned from their bill
	}
	id, ok := refID(parts[0].ID, "document")
	if !ok {
		return nil
	}
	d, err := b.document(ctx, id)
	if err != nil || d.Partner == 0 || d.State != paid {
		return err // a cent in a customer's name says nothing about their account
	}
	p, err := b.partner(ctx, d.Partner)
	if err != nil {
		return err
	}
	// The one we know stays the first: money that goes back goes there.
	if u := union(p.IBANs, []string{e.IBAN}); len(u) != len(p.IBANs) {
		return b.DB.Update(ctx, "partner", p.ID, store.Set{"ibans": u})
	}
	return nil
}

// unpay takes payments away again.
func (b *Books) unpay(ctx context.Context, where string, args ...any) error {
	l, err := store.All[Payment](ctx, b.DB, paymentCols+`WHERE `+where, args...)
	if err != nil {
		return err
	}
	for _, p := range l {
		if p.Handed != "" {
			return handedStays()
		}
		if p.Document != 0 {
			if err := b.uncounted(ctx, p); err != nil {
				return err
			}
		}
		if err := b.DB.Delete(ctx, "payment", p.ID); err != nil {
			return err
		}
		if p.Document != 0 {
			err = b.settle(ctx, p.Document)
		} else {
			err = b.settleExpense(ctx, p.Expense)
		}
		if err != nil {
			return err
		}
		if p.Entry != 0 {
			if err := b.DB.Update(ctx, "entry", p.Entry, store.Set{"state": open, "why": "hand"}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *Books) free(ctx context.Context, e Entry) error { return b.unpay(ctx, `entry=?`, e.ID) }

// matchSoon looks for payments once what is under way is through.
func (b *Books) matchSoon(ctx context.Context) {
	if err := b.Jobs.Add(ctx, "match", "all", struct{}{}, b.Now()); err != nil {
		slog.Error("match", "error", err)
	}
}

// matchAll goes through every movement nobody has explained. What is certain is booked, each as an
// act of its own that can be taken back; what is not is asked. What a person took back is left alone.
func (b *Books) matchAll(ctx context.Context) (int, error) {
	b.matching.Lock() // a statement that comes in and somebody who asks for it would both book the same payment
	defer b.matching.Unlock()
	list, err := b.entries(ctx, `e.state='open' AND e.why<>'hand' AND NOT EXISTS (SELECT 1 FROM kit_act a JOIN kit_act u ON u.undo_of=a.id WHERE a.ref='entry/'||e.id AND a.via='rule')`)
	if err != nil || len(list) == 0 {
		return 0, err
	}
	look := func() ([]match.Open, error) {
		l, err := b.openPapers(ctx)
		if err != nil {
			return nil, err
		}
		told, err := b.toldPapers(ctx)
		return append(l, told...), err
	}
	papers, err := look()
	if err != nil {
		return 0, err
	}
	found := 0
	for i := len(list) - 1; i >= 0; i-- { // the oldest first
		e := list[i]
		if still, err := store.One[bool](ctx, b.DB, `SELECT EXISTS (SELECT 1 FROM entry WHERE id=? AND state='open')`, e.ID); err != nil {
			return found, err
		} else if !still {
			continue // a person was faster
		}
		act := store.Begin(ctx, &store.Act{Op: "matchPayment", Title: text("Zahlung zugeordnet", "Matched a payment")})
		if tax, err := b.taxLeft(act, e); err != nil {
			return found, err
		} else if tax {
			found++
			continue
		}
		hit, ok := match.Find(e.bank(), papers)
		switch {
		case ok && hit.Sure:
			for i, p := range hit.Parts { // a transfer that took the discount
				if hit.Why == "transfer" {
					for _, o := range papers {
						if o.ID == p.ID && o.Ref == "" && o.Rest > p.Sum && o.Early == p.Sum {
							hit.Parts[i].Early = o.Rest - p.Sum
						}
					}
				}
			}
			if err := b.DB.Do(act, func(ctx context.Context, _ *store.Tx) error { return b.pays(ctx, e, hit.Parts, hit.Why) }); err != nil {
				return found, err
			}
			found++
			if papers, err = look(); err != nil {
				return found, err
			}
		case ok:
			if err := b.askEntry(store.Begin(ctx, &store.Act{Op: "matchPayment", Title: text("Nach einer Zahlung gefragt", "Asked about a payment")}), e, hit); err != nil {
				return found, err
			}
		default:
			purpose, why, err := b.purposeOf(ctx, e)
			if err != nil {
				return found, err
			}
			if purpose == "" {
				continue
			}
			act := store.Begin(ctx, &store.Act{Op: "matchPayment", Title: text("Bewegung erklärt", "Explained a movement")})
			store.Note(act, ref("entry", e.ID), text(e.what("de"), e.what("en")).Both())
			if err := b.DB.Update(act, "entry", e.ID, store.Set{"state": done, "purpose": purpose, "why": why}); err != nil {
				return found, err
			}
			found++
		}
	}
	return found, nil
}

// ofBill are the words of a payment for a bill.
var ofBill = regexp.MustCompile(`(?i)\b(rechnung\w*|rechn|rg|re|r-?nr|kunden\w*|kd|invoice|bill|inkl|incl|einschl|zzgl|plus|netto|brutto|net|gross)\b`)

// purposeOf explains a movement without a paper: by what a person said about the same sender before, or by its words.
func (b *Books) purposeOf(ctx context.Context, e Entry) (purpose, why string, err error) {
	if e.IBAN != "" || e.Name != "" {
		before, err := store.All[string](ctx, b.DB, `SELECT purpose FROM entry WHERE state='done' AND purpose<>'' AND why='hand' AND (sum>0)=? AND (iban<>'' AND iban=? OR iban='' AND name=? COLLATE NOCASE) ORDER BY day DESC LIMIT 1`, e.Sum > 0, e.IBAN, e.Name)
		if err != nil {
			return "", "", err
		}
		if len(before) > 0 {
			return before[0], "before", nil
		}
	}
	if own, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM account WHERE iban<>'' AND iban=?`, e.IBAN); err != nil {
		return "", "", err
	} else if own > 0 {
		if e.Sum > 0 {
			return "transfer-in", "words", nil
		}
		return "transfer", "words", nil
	}
	p, ok := accounts.GuessPurpose(e.Sum > 0, e.Name, e.Text, e.Reason)
	if !ok || (p == "vat" || p == "vat-ahead") && !taxCollector.MatchString(e.Name) && ofBill.MatchString(e.Text+" "+e.Reason) {
		return "", "", nil // a bill that names its tax goes to no tax office
	}
	return p, "words", nil
}

// askEntry asks a person whether a payment belongs to what it looks like.
func (b *Books) askEntry(ctx context.Context, e Entry, hit match.Hit) error {
	if e.Hint == nil || fmt.Sprint(*e.Hint) != fmt.Sprint(hit) {
		store.Note(ctx, ref("entry", e.ID), text(e.what("de"), e.what("en")).Both())
		if err := b.DB.Update(ctx, "entry", e.ID, store.Set{"hint": hit}); err != nil {
			return err
		}
	}
	in := map[string]any{"entry": e.ID}
	var parts []map[string]any
	var names []string
	for _, p := range hit.Parts {
		parts = append(parts, map[string]any{"ref": p.ID, "sum": p.Sum})
		names = append(names, b.paperName(ctx, p.ID))
		if p.Early > 0 {
			in["rest"] = "early"
		}
	}
	in["papers"] = parts
	what := strings.Join(names, ", ")
	why := text("Der Betrag passt, aber der Name oder die Nummer nicht.", "The sum fits, but the name or the number does not.")
	switch hit.Why {
	case "part":
		why = text("Der Name passt, aber der Betrag ist ein anderer.", "The name fits, but the sum is different.")
	case "several":
		why = text("Zusammen ergeben sie genau diesen Betrag.", "Together they come to exactly this sum.")
	case "currency":
		why = text("Der Beleg ist in einer anderen Währung. Der Betrag kann passen, aber sicher bin ich nicht.", "The paper is in another currency. The sum can be right, but I am not certain.")
	case "number":
		why = text("Die Nummer passt, aber der Betrag ist ein anderer.", "The number fits, but the sum is different.")
	}
	title, without := text("Gehört die Zahlung von "+e.what("de")+" zu "+what+"?", "Does the payment of "+e.what("en")+" belong to "+what+"?"),
		text("Die Rechnung bleibt offen, und irgendwann erinnere ich daran.", "The invoice stays open, and at some point I send a reminder.")
	if hit.Why == "cash" {
		title = text("Ging "+what+" doch über das Konto?", "Did "+what+" go through the account after all?")
		why = text("Eingetragen ist: bar bezahlt. Auf dem Konto steht aber genau dieser Betrag, "+e.what("de")+".", "It is down as paid in cash. But the account shows exactly this sum, "+e.what("en")+".")
		without = text("Die Bewegung auf dem Konto bleibt ungeklärt.", "The movement on the account stays unexplained.")
	}
	return b.propose(ctx, desk.Proposal{Op: "assignEntry", Kind: "entry", Ref: ref("entry", e.ID), Rank: 40}, in, title, why, without)
}

func (b *Books) paperName(ctx context.Context, r string) string {
	if id, ok := refID(r, "document"); ok {
		if d, err := b.document(ctx, id); err == nil {
			return b.noted(d)
		}
	}
	if id, ok := refID(r, "expense"); ok {
		if e, err := b.expense(ctx, id); err == nil {
			return b.billName(ctx, e)
		}
	}
	return r
}
