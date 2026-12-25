package books

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
)

// recent is for how many days the rate of a payment is good enough for an estimate.
const recent = 180

// ours says whether an expense leaves our own account, which then tells what it cost.
func (e Expense) ours() bool { return e.How == "card" || e.How == "transfer" }

// guessed says whether the euros of an expense are still an estimate the bank will replace.
func (e Expense) guessed() bool {
	return e.Doc.Abroad() && e.ours() && (e.Doc.Foreign == nil || !e.Doc.Foreign.Final())
}

// euros turns a paper in another currency into euros as well as we know: what left the account counts
// first, then what a person said, then an estimate. Nothing is asked for outside.
func (b *Books) euros(ctx context.Context, e *Expense) error {
	d := &e.Doc
	if d.Currency = coin(d.Currency); !d.Abroad() {
		*d = d.Printed()
		d.Foreign = nil
		return nil
	}
	if d.Foreign == nil {
		d.Foreign = &expense.Foreign{Gross: d.Gross, Splits: d.Splits, Tax: d.ForeignTax}
	}
	f := d.Foreign
	if e.ours() {
		got, err := store.One[amount.Cents](ctx, b.DB, `SELECT coalesce(sum(sum),0) FROM payment WHERE expense=?`, e.ID)
		if err != nil {
			return err
		}
		if got > 0 {
			*d = d.Euros(expense.Bank, got, 0)
			return nil
		}
	}
	switch {
	case f.Euros > 0:
		*d = d.Euros(expense.Said, f.Euros, 0)
	case f.Quote > 0:
		*d = d.Euros(expense.Quoted, 0, f.Quote)
	default:
		last, err := store.All[string](ctx, b.DB, `SELECT doc->>'$.foreign.rate' FROM expense WHERE id<>? AND state='ok' AND doc->>'$.currency'=? AND doc->>'$.foreign.by'='bank' AND day>=? ORDER BY day DESC, id DESC LIMIT 1`,
			e.ID, d.Currency, b.Today().Plus(-recent).String())
		if err != nil {
			return err
		}
		var rate amount.Course
		if len(last) > 0 && json.Unmarshal([]byte(last[0]), &rate) == nil && rate > 0 {
			*d = d.Euros(expense.Last, 0, rate)
		} else {
			*d = d.Euros(expense.Rough, 0, expense.RoughRate(d.Currency))
		}
	}
	return nil
}

// worthOf works out once more what a bill in another currency comes to, for those of older versions.
func (b *Books) worthOf(ctx context.Context, in documentID) error {
	e, err := b.expense(ctx, in.ID)
	if err != nil || e.Handed != "" || e.State == gone || !e.Doc.Abroad() || e.Doc.Foreign != nil {
		return err
	}
	ctx = store.Begin(ctx, &store.Act{Op: "worthOf", Title: text("Einen Beleg in Euro umgerechnet", "Worked out a bill in euros")})
	return b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		if err := b.judge(ctx, e, "", false); err != nil {
			return err
		}
		return b.settleExpense(ctx, e.ID)
	})
}

// coin writes a currency the way banks do: three letters.
func coin(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if c := map[string]string{"€": "EUR", "$": "USD", "US$": "USD", "£": "GBP", "¥": "JPY", "FR.": "CHF", "SFR": "CHF"}[s]; c != "" {
		return c
	}
	return s
}

func badCoin(s string) error {
	if s = coin(s); s == "" || len(s) == 3 && strings.Trim(s, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") == "" {
		return nil
	}
	return fault.Bad("Welche Währung ist das? | „"+s+"“ kenne ich nicht. | Schreib die drei Buchstaben, zum Beispiel USD oder CHF.", "Which currency is that? | I do not know \""+s+"\". | Write its three letters, such as USD or CHF.")
}

// needEuros asks what a paper in another currency cost.
func needEuros(d expense.Doc, oper string) error {
	p := d.Printed().Gross
	return fault.New(409, "needs-euros",
		"Wie viel war das in Euro? | Auf dem Beleg stehen "+p.Text("de", d.Currency)+", und ich kenne nur einen ungefähren Betrag oder gar keinen. | Trag ein, was es wirklich gekostet hat.",
		"How much was that in euros? | The paper says "+p.Text("en", d.Currency)+", and I only know about how much that is, or not at all. | Enter what it really cost.").Then(oper)
}

// printed names the printed sum of a paper in another currency, for the tax advisor: "20,00 $".
func printed(d expense.Doc, lang string) string {
	if !d.Abroad() {
		return ""
	}
	return d.Printed().Gross.Text(lang, d.Currency)
}

// meal keeps what someone said about a business meal, with who said it and when.
func meal(old *expense.Meal, occasion, guests, by string, on sales.Day) *expense.Meal {
	occasion, guests = strings.TrimSpace(occasion), strings.TrimSpace(guests)
	switch {
	case occasion == "" && guests == "":
		return nil
	case old != nil && old.Occasion == occasion && old.Guests == guests:
		return old
	}
	return &expense.Meal{Occasion: occasion, Guests: guests, By: by, On: on}
}
