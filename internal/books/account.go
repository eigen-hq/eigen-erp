package books

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/pay"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// A bill names an account, and so does the contact. Where the two differ, only a person says which one counts
// for that bill, and until then no transfer is made out. One place decides it: payables. The card, the QR code
// and the file for the bank all follow.

// Accounts are the two a payment could go to.
type Accounts struct {
	Bill    string `json:"bill" jsonschema:"the account on the bill"`
	Contact string `json:"contact" jsonschema:"the account the contact has now"`
	// Best is what we recommend.
	Best  string `json:"best,omitempty" jsonschema:"the one a person confirmed last: recommend it. Empty: nobody confirmed either of them, say so"`
	Since string `json:"since,omitempty" jsonschema:"the day the contact got its account"`
	By    string `json:"by,omitempty" jsonschema:"who confirmed it"`
}

// payTo is what a person picked for a bill, and the account they turned down. It counts as long as these are
// the two in question.
type payTo struct {
	IBAN string `json:"iban,omitempty"`
	Not  string `json:"not,omitempty"`
}

// bare is an account number as we compare it.
func bare(iban string) string { s, _ := pay.IBAN(iban); return s }

// accountFor is where the money for a bill goes: nowhere yet while two accounts are in question.
func accountFor(bill string, known []string, said payTo) (string, *Accounts) {
	bill = bare(bill)
	switch {
	case len(known) == 0:
		return bill, nil
	case bill == "" || bill == known[0]:
		return known[0], nil
	case said == payTo{bill, known[0]} || said == payTo{known[0], bill}:
		return said.IBAN, nil
	}
	return "", &Accounts{Bill: bill, Contact: known[0]}
}

// confirmed says when the contact got the account it has now, and whether a person decided that: they did it
// themself, or it was a step that always waits for their yes.
func (b *Books) confirmed(ctx context.Context, partner int64, a *Accounts) error {
	l, err := store.All[struct {
		At   string `json:"at"`
		Op   string `json:"op"`
		Via  string `json:"via"`
		Name string `json:"name"`
	}](ctx, b.DB, `SELECT coalesce(a.at,'') AS at, coalesce(a.op,'') AS op, coalesce(a.via,'') AS via, coalesce(a.by_name,'') AS name FROM kit_change c LEFT JOIN kit_act a ON a.id=c.act
		WHERE c.tbl='partner' AND c.rid=? AND (c.kind='i' OR c.after->>'$.ibans'->>'$[0]'=?2 AND coalesce(c.before->>'$.ibans'->>'$[0]','')<>?2) ORDER BY c.id DESC LIMIT 1`, partner, a.Contact)
	if err != nil || len(l) == 0 {
		return err
	}
	x := l[0]
	if now := store.Current(ctx); x.At == "" && now != nil { // it is what happens right now, and stands in the log only afterwards
		x.At, x.Op, x.Via, x.Name = b.stamp(), now.Op, string(who.From(ctx).Via), who.From(ctx).Name
	}
	a.Since = b.dayOf(x.At).String()
	if o := b.R.Get(x.Op); who.Via(x.Via) == who.Page || o != nil && o.Kind == op.Reach {
		a.Best, a.By = a.Contact, x.Name
	}
	return nil
}

// twoAccounts says whether a bill names another account than its contact has, decided or not.
func (b *Books) twoAccounts(ctx context.Context, e Expense) (bool, error) {
	if e.How != "transfer" || e.Partner == 0 || e.Doc.IBAN == "" {
		return false, nil
	}
	p, err := b.partner(ctx, e.Partner)
	return err == nil && len(p.IBANs) > 0 && p.IBANs[0] != bare(e.Doc.IBAN), err
}

// choiceCard is a question about accounts that is open.
type choiceCard struct {
	Ref   string   `json:"ref"`
	For   string   `json:"for" db:"for_sub"`
	Input chooseIn `json:"input" db:"input,json"`
}

// askAccounts lays the question on the stack for every contact with such bills, and takes back what is settled.
func (b *Books) askAccounts(ctx context.Context) error {
	l, err := b.payables(ctx, 0)
	if err != nil {
		return err
	}
	cards, err := store.All[choiceCard](ctx, b.DB, `SELECT ref, for_sub, input FROM proposal WHERE op='chooseAccount' AND state IN ('open','later','failed')`)
	if err != nil {
		return err
	}
	asked := map[string]bool{}
	for _, first := range l {
		about := ref("partner", first.Partner)
		if first.Accounts == nil || asked[about] {
			continue // the next question about them comes after this one
		}
		asked[about] = true
		var bills []int64
		var names []string
		var stale bool
		for _, p := range l {
			if p.Partner != first.Partner || p.Accounts == nil || p.Accounts.Bill != first.Accounts.Bill {
				continue
			}
			id, _ := refID(p.Ref, "expense")
			bills, names, stale = append(bills, id), append(names, p.Text), stale || p.Stale != ""
		}
		if slices.ContainsFunc(cards, func(c choiceCard) bool {
			// Somebody asked for it and has it in front of them already.
			return c.Ref == about && c.For != "" && (c.Input.IBAN == first.Accounts.Bill || c.Input.IBAN == first.Accounts.Contact) &&
				!slices.ContainsFunc(c.Input.Bills, func(id int64) bool { return !slices.Contains(bills, id) })
		}) {
			continue
		}
		title, why := b.whichAccount(first, names, stale)
		if err := b.propose(ctx, desk.Proposal{Op: "chooseAccount", Kind: "chooseAccount", Ref: about, Rank: 65}, chooseIn{Bills: bills, IBAN: first.Accounts.Best}, title, why,
			text("Ich überweise nichts, solange das offen ist.", "I transfer nothing while this is open.")); err != nil {
			return err
		}
	}
	for _, c := range cards {
		if !asked[c.Ref] {
			if err := b.Desk.Drop(ctx, c.Ref, "chooseAccount"); err != nil {
				return err
			}
		}
	}
	return nil
}

// whichAccount asks for one of the two, with everything that helps to decide.
func (b *Books) whichAccount(p Payable, bills []string, stale bool) (title, why words.T) {
	a := p.Accounts
	list := strings.Join(bills, ", ")
	title = text("Auf welches Konto soll das Geld für "+p.Name+"?", "Which account should the money for "+p.Name+" go to?")
	why = text(counted(len(bills), "Die Rechnung "+list+" nennt", "Die Rechnungen "+list+" nennen")+" ein anderes Konto, als beim Kontakt steht.",
		counted(len(bills), "The bill "+list+" names", "The bills "+list+" name")+" another account than the contact has.")
	if since, err := sales.ParseDay(a.Since); a.Best != "" && err == nil {
		why.De += " Das beim Kontakt hat zuletzt jemand von euch bestätigt, am " + since.Text("de") + ". Ich empfehle dieses."
		why.En += " One of you confirmed the contact's last, on " + since.Text("en") + ". I recommend that one."
	} else {
		why.De += " Bestätigt hat noch niemand eins davon. Ruf dort am besten kurz an, unter einer Nummer, die du schon kennst."
		why.En += " Nobody has confirmed either of them yet. Best give them a short call, at a number you already know."
	}
	if stale {
		why.De += " Eine Überweisung war schon vorbereitet und gilt nicht mehr. Hast du sie bei der Bank schon abgeschickt, dann zahl nicht noch einmal: Sag bei den Ausgaben, dass sie abgeschickt ist."
		why.En += " A transfer was prepared already and no longer counts. If you have sent it at the bank, do not pay again: say so on the spending page."
	}
	return title, why
}

type chooseIn struct {
	Bills   []int64 `json:"bills" jsonschema:"the bills it is for, by number: expenses of one contact that name the same account"`
	IBAN    string  `json:"iban" jsonschema:"the account the money goes to: the one on the bill or the one the contact has, from listPayables"`
	Prepare bool    `json:"prepare,omitempty" jsonschema:"true when the person asked for the transfer: it is prepared with the same yes"`
}

type chosen struct {
	Payables []Payable `json:"payables" jsonschema:"the bills, as they are to be paid now"`
	Prepared *Batch    `json:"prepared,omitempty"`
}

func (b *Books) chooseAccount(ctx context.Context, in chooseIn) (chosen, error) {
	var out chosen
	if in.IBAN == "" {
		return out, fault.New(400, "no-account", "Welches der beiden Konten gilt? | Noch ist keins gewählt. | Tippe eins an.", "Which of the two accounts counts? | None is picked yet. | Tap one.")
	}
	to, err := pay.IBAN(in.IBAN)
	if err != nil {
		return out, badIBAN(err)
	}
	refs := []string{}
	err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		for _, id := range in.Bills {
			e, err := b.expense(ctx, id)
			if err != nil {
				return err
			}
			l, err := b.payables(ctx, id)
			if err != nil {
				return err
			}
			if len(l) == 0 {
				return notOpen()
			}
			if l[0].Sent {
				return atTheBank(l[0].Name)
			}
			p, err := b.partner(ctx, e.Partner)
			if err != nil {
				return err
			}
			pair := []string{bare(e.Doc.IBAN), ""}
			if len(p.IBANs) > 0 {
				pair[1] = p.IBANs[0]
			}
			i := slices.Index(pair, to)
			if i < 0 {
				return fault.New(409, "another-account",
					"Dieses Konto steht weder auf der Rechnung noch beim Kontakt. | "+spaced(to)+" kenne ich für "+p.Name+" nicht. | Ist es neu, trag es zuerst beim Kontakt ein.",
					"This account is neither on the bill nor with the contact. | I do not know "+spaced(to)+" for "+p.Name+". | If it is new, enter it with the contact first.").Then("changeAccount")
			}
			store.Note(ctx, ref("expense", id), p.Name)
			if err := b.DB.Update(ctx, "expense", id, store.Set{"pay_to": payTo{IBAN: to, Not: pair[1-i]}}); err != nil {
				return err
			}
			refs = append(refs, ref("expense", id))
		}
		if len(refs) == 0 {
			return fault.Bad("Um welche Rechnung geht es? | Es ist keine genannt. | Wähl mindestens eine.", "Which bill is it about? | None is named. | Pick at least one.")
		}
		if in.Prepare {
			batch, err := b.prepare(ctx, refs, sales.Day{})
			if err != nil {
				return err
			}
			out.Prepared = &batch
		}
		l, err := b.payables(ctx, 0)
		if err != nil {
			return err
		}
		for _, p := range l {
			if slices.Contains(refs, p.Ref) {
				out.Payables = append(out.Payables, p)
			}
		}
		if in.Prepare {
			return b.askAccounts(ctx)
		}
		return b.payDue(ctx) // it can be paid now, so it goes to the others that are due
	})
	return out, err
}

func (b *Books) accountOps() {
	op.Add(b.R, op.Op{Name: "chooseAccount", Kind: op.Reach, Title: text("Konto für eine Zahlung gewählt", "Picked the account for a payment"),
		About: "For bills whose payable has accounts: the bill names another account than the contact has, and only the person says which one counts. Show both, recommend the one a person confirmed last, never decide it yourself. It holds for these bills only and for everything about them: card, QR code and the file for the bank. Did they ask for the transfer, say prepare, and the same yes prepares it."},
		edit(b, b.chooseAccount),
		op.Card(func(ctx context.Context, in chooseIn) (string, string) {
			if len(in.Bills) == 0 {
				return "", ""
			}
			e, err := b.expense(ctx, in.Bills[0])
			if err != nil {
				return "", ""
			}
			p, err := b.partner(ctx, e.Partner)
			if err != nil {
				return "", ""
			}
			return text("Auf welches Konto soll das Geld für "+p.Name+"?", "Which account should the money for "+p.Name+" go to?").In(b.Lang()), ref("partner", p.ID)
		}))
}

// atTheBank keeps a transfer that is on its way from being made out once more.
func atTheBank(name string) error {
	return fault.New(409, "at-the-bank",
		fmt.Sprintf("Die Überweisung an %s ist schon bei der Bank. | Noch einmal vorbereitet würde sie doppelt bezahlt. | Hat die Bank sie nicht ausgeführt? Dann nimm „Bei der Bank abgeschickt“ im Verlauf zurück.", name),
		fmt.Sprintf("The transfer to %s is at the bank already. | Prepared again it would be paid twice. | Did the bank not carry it out? Then undo \"Carried out at the bank\" in the history.", name)).Then("undo")
}
