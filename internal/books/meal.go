package books

import (
	"context"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/words"
)

// bookedAs is the text of a bill's booking. The tax advisor sees only its first sixty letters in the
// list, so what decides how it is booked comes first.
func (b *Books) bookedAs(ctx context.Context, e Expense) string {
	name, d := e.Doc.Supplier.Name, e.Doc
	if name == "" {
		name = b.billIn(ctx, e, "de")
	}
	switch {
	case d.Trip != nil:
		return name + ", " + d.Text
	case d.Entertains() && d.Meal != nil:
		return name + ", " + strings.Join(filled(d.Meal.Occasion, d.Meal.Guests), ", ")
	case d.Abroad():
		// With the printed sum and the rate the tax can be worked out at another one.
		return name + ", " + printed(d, "de") + " zum Kurs " + amount.Group(d.Foreign.Rate.Decimal(), "de") + " " + d.Text
	}
	return strings.TrimSpace(b.billIn(ctx, e, "de") + " " + d.Text)
}

func filled(s ...string) (out []string) {
	for _, x := range s {
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}

// mealSlip writes what a business meal was about on a paper of its own: the restaurant's bill does not
// say it, and the tax office wants both to name each other. It answers nothing for any other expense.
func (b *Books) mealSlip(ctx context.Context, c Company, e Expense) (int64, error) {
	d := e.Doc
	if !d.Entertains() || d.Meal == nil {
		return 0, nil
	}
	s := paper.Slip{Name: "Angaben zur Bewirtung", Title: "Gehört zum Beleg von " + d.Supplier.Name, Seller: c.Seller, Day: d.Meal.On}
	for _, f := range []paper.Field{{Label: "Tag", Value: d.Date.Text("de")}, {Label: "Beleg Nr.", Value: d.Number}, {Label: "Betrag", Value: d.Gross.Text("de", "EUR")}} {
		if f.Value != "" {
			s.Facts = append(s.Facts, f)
		}
	}
	where := strings.Join(filled(d.Supplier.Name, d.Supplier.Street, strings.TrimSpace(d.Supplier.Zip+" "+d.Supplier.City)), ", ")
	for _, f := range []paper.Field{{Label: "Wo", Value: where}, {Label: "Anlass", Value: d.Meal.Occasion}, {Label: "Teilnehmer", Value: d.Meal.Guests}} {
		if f.Value != "" {
			s.Says = append(s.Says, f)
		}
	}
	by := "Eingetragen"
	if d.Meal.By != "" {
		by += " von " + d.Meal.By
	}
	s.Notes = []string{by + " am " + d.Meal.On.Text("de") + "."}
	raw, err := s.PDF(b.look(ctx, c))
	if err != nil {
		return 0, err
	}
	f, err := b.keep(ctx, "Bewirtung "+d.Date.String()+" "+d.Supplier.Name+".pdf", raw)
	return f.ID, err
}

// billGaps are what the bills of a month still need before they are complete.
func (b *Books) billGaps(ctx context.Context, from, to sales.Day, add func(kind, ref, name, day string, sum amount.Cents, says words.T)) error {
	bills, err := b.someExpenses(ctx, `state='ok' AND handed='' AND day BETWEEN ? AND ?`, from.String(), to.String())
	if err != nil {
		return err
	}
	for _, e := range bills {
		switch {
		case e.guessed() && to.Plus(7).Before(b.Today().Time):
			add("abroad", ref("expense", e.ID), e.Doc.Supplier.Name, e.Day, -e.Gross, text("Der Beleg ist nicht in Euro, und ich finde die Zahlung nicht.", "This bill is not in euros, and I cannot find its payment."))
		case e.asks(expense.NoOccasion):
			add("meal", ref("expense", e.ID), e.Doc.Supplier.Name, e.Day, -e.Gross, text("Bei der Bewirtung fehlt, worum es ging oder wer dabei war.", "It is missing what the business meal was about or who was there."))
		}
	}
	return nil
}

// asks says whether a finding is there that nobody has called all right.
func (e Expense) asks(code string) bool {
	for _, f := range e.Findings {
		if f.Code == code && !f.Fine {
			return true
		}
	}
	return false
}
