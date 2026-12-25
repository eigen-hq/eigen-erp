package books

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/trip"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/scan"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// TripInfo is what someone says about a trip they made for the company.
type TripInfo struct {
	trip.Trip
	Person int64  `json:"person,omitempty" jsonschema:"who travelled, a contact with staff set"`
	Name   string `json:"name,omitempty" jsonschema:"or their name; person and name left out: whoever asks"`
	// Owner decides on which account of the tax advisor it goes.
	Owner   *bool  `json:"owner,omitempty" jsonschema:"whether they own the company and it is no GmbH, UG or AG; left out it is worked out"`
	Project int64  `json:"project,omitempty" jsonschema:"the project it was for"`
	Note    string `json:"note,omitempty"`
}

// TripView is a trip with the money for it, line by line.
type TripView struct {
	Trip  TripInfo         `json:"trip"`
	Lines []paper.SlipLine `json:"lines" jsonschema:"what there is money for, and how much"`
	Total amount.Cents     `json:"total"`
}

func (b *Books) tripOps() {
	op.Add(b.R, op.Op{Name: "createTrip", Kind: op.Write, Rare: true, Title: text("Reise eingetragen", "Entered a trip"), Does: text("Reise eintragen", "Enter a trip"),
		About: "Someone was on the road for the company, such as \"Tuesday with my own car to Weber in Bonn, 64 km there and back\" or \"Monday 7 to Wednesday 18 in Munich\". It works out the money for kilometres in their own vehicle and for meals away from home by the German tax rules, writes a slip for the tax advisor and enters it as money that person gets back. Receipts of the trip, such as train, hotel or parking, are handed in on their own with takeIn. For a trip of one day ask for the hours: over eight there is money for meals."},
		func(ctx context.Context, in TripInfo) (ExpenseView, error) { return b.saveTrip(ctx, Expense{}, in) })
	op.Add(b.R, op.Op{Name: "updateTrip", Kind: op.Write, Rare: true, Title: text("Reise geändert", "Changed a trip"), Does: text("Reise ändern", "Change a trip"),
		About: "Corrects a trip: days, hours, kilometres, meals somebody else paid, who it was. Only what you name changes; the money is worked out again and the slip written anew. To take a trip out, use discardExpense."},
		edit(b, func(ctx context.Context, in struct {
			ID     int64           `json:"id" jsonschema:"the expense it became"`
			Change Patch[TripInfo] `json:"change"`
		}) (ExpenseView, error) {
			e, err := b.expense(ctx, in.ID)
			if err != nil {
				return ExpenseView{}, err
			}
			if e.Doc.Trip == nil {
				return ExpenseView{}, fault.New(409, "no-trip", "Das ist keine Reise. | Es ist ein Beleg, den jemand geschickt hat. | Ändere den Beleg selbst.", "This is no trip. | It is a paper someone sent. | Change the paper itself.").Then("updateExpense")
			}
			if e.Handed != "" {
				return ExpenseView{}, handedStays()
			}
			old := e.trip()
			if in.Change.Has("person") || in.Change.Has("name") {
				old.Owner, old.Name = nil, ""
				if !in.Change.Has("person") {
					old.Person = 0
				}
			}
			info, err := in.Change.On(old)
			if err != nil {
				return ExpenseView{}, fault.Bad("Das passt hier nicht hinein. | Eine der Angaben hat nicht die richtige Form. | Sieh sie noch einmal durch.", "That does not fit in here. | One of the entries does not have the right form. | Look them over once more.").With(err)
			}
			return b.saveTrip(ctx, e, info)
		}))
	op.Add(b.R, op.Op{Name: "previewTrip", Kind: op.Read, Rare: true, Title: text("Reise ausgerechnet", "Worked out a trip"),
		About: "Works out what someone would get back for a trip, line by line, without entering it."},
		func(ctx context.Context, in struct {
			TripInfo
			Expense int64 `json:"expense,omitempty" jsonschema:"when it is about a trip that is entered already"`
		}) (TripView, error) {
			l := b.lang(ctx)
			t := in.TripInfo
			if t.Trip = t.Clean(); t.From.IsZero() || t.From.Until(t.Until) < 0 || t.From.Until(t.Until) > longest {
				return TripView{Trip: t, Lines: []paper.SlipLine{}}, nil // still being typed
			}
			p, err := b.traveller(ctx, t, false)
			if err != nil {
				return TripView{}, err
			}
			paid, err := b.paidDays(ctx, p.ID, in.Expense)
			if err != nil {
				return TripView{}, err
			}
			c, err := b.company(ctx)
			if err != nil {
				return TripView{}, err
			}
			if corporation(c.Seller.Name) {
				t.Owner = nil // nothing to decide
			} else if t.Owner == nil {
				t.Owner = new(owns(p, c))
			}
			if p.ID != 0 {
				t.Person, t.Name = p.ID, p.Name
			}
			return b.tripView(t, t.Count(paid), l), nil
		})
}

// longest is how many days a trip may have before it is surely a typing error.
const longest = 366

// trip is what was said about a trip that is entered.
func (e Expense) trip() TripInfo {
	in := TripInfo{Trip: *e.Doc.Trip, Person: e.Person, Name: e.Doc.Supplier.Name, Project: e.Project, Note: e.Note}
	if len(e.Doc.Splits) > 0 {
		in.Owner = &e.Doc.Splits[0].Owner
	}
	return in
}

// saveTrip enters a trip, or changes the one in e.
func (b *Books) saveTrip(ctx context.Context, e Expense, in TripInfo) (ExpenseView, error) {
	ask := func(de, en string) (ExpenseView, error) { return ExpenseView{}, fault.Bad(de, en) }
	in.Where, in.Purpose, in.Note = strings.TrimSpace(in.Where), strings.TrimSpace(in.Purpose), strings.TrimSpace(in.Note)
	if in.Country = strings.ToUpper(strings.TrimSpace(in.Country)); in.Km < 0 {
		in.Km = 0
	}
	for _, s := range []*string{&in.Leave, &in.Back} {
		if t, ok := trip.Clock(*s); ok {
			*s = fmt.Sprintf("%02d:%02d", int(t.Hours()), int(t.Minutes())%60)
		} else if *s != "" {
			return ask("Um wie viel Uhr war das? | Mit „"+*s+"“ kann ich nichts anfangen. | Schreib die Zeit so: 07:30.", "What time was that? | I can do nothing with \""+*s+"\". | Write the time like this: 07:30.")
		}
	}
	t := in.Clean()
	switch {
	case t.From.IsZero():
		return ask("Wann war die Reise? | Der Tag fehlt noch. | Trag ein, wann es losging.", "When was the trip? | The day is still missing. | Enter when it began.")
	case t.Where == "":
		return ask("Wohin ging es? | Das Finanzamt will das Ziel wissen. | Schreib den Ort dazu.", "Where did it go? | The tax office wants to know the place. | Add it.")
	case t.Purpose == "":
		return ask("Wofür war die Reise? | Das Finanzamt will den Anlass wissen. | Schreib in ein paar Worten dazu, bei wem und wozu.", "What was the trip for? | The tax office wants to know the reason. | Say in a few words with whom and what for.")
	case t.From.Until(t.Until) < 0:
		return ask("Die Reise endet vor ihrem Anfang. | Die Tage sind wohl vertauscht. | Sieh sie noch einmal an.", "The trip ends before it begins. | The days are probably mixed up. | Look at them once more.")
	case t.From.Until(t.Until) > longest:
		return ask("Das wäre mehr als ein Jahr unterwegs. | Vermutlich stimmt ein Datum nicht. | Sieh die Tage noch einmal an.", "That would be more than a year on the road. | One of the dates is probably wrong. | Look at the days once more.")
	}
	in.Trip = t
	c, err := b.company(ctx)
	if err != nil {
		return ExpenseView{}, err
	}
	err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		p, err := b.traveller(ctx, in, false)
		if err != nil {
			return err
		}
		owner := owns(p, c)
		if in.Owner != nil {
			owner = *in.Owner
		}
		paid, err := b.paidDays(ctx, p.ID, e.ID)
		if err != nil {
			return err
		}
		sums := t.Count(paid)
		if sums.Total() == 0 && !t.Abroad() {
			return nothingBack(t, sums)
		}
		if e.ID == 0 {
			giver := ""
			if !b.Keeps(ctx) {
				giver = who.From(ctx).Sub
			}
			if e.ID, err = b.DB.Insert(ctx, "expense", store.Set{"state": fine, "doc": "{}", "source": "trip", "giver": giver, "how": "person", "at": b.stamp()}); err != nil {
				return err
			}
			if e, err = b.expense(ctx, e.ID); err != nil {
				return err
			}
		}
		// The log is about the trip, also when it brings someone new.
		store.Note(ctx, ref("expense", e.ID), p.Name+", "+text(sums.Total().Text("de", "EUR"), sums.Total().Text("en", "EUR")).Both())
		if p, err = b.traveller(ctx, in, true); err != nil {
			return err
		}
		title := text("Reise nach ", "Trip to ").In(b.Lang()) + t.Where + ", " + t.Purpose
		e.Doc = expense.Doc{Supplier: sales.Party{Name: p.Name}, Number: text("Reise ", "Trip ").In(b.Lang()) + itoa(int(e.ID)), Date: t.Until, From: t.From, To: t.Until, Text: title, Gross: sums.Total(), Paid: true, Trip: &t, Money: &sums}
		if sums.Road > 0 {
			e.Doc.Splits = append(e.Doc.Splits, expense.Split{Category: "mileage", Tax: expense.None, Net: sums.Road, Owner: owner})
		}
		if sums.Food > 0 || sums.Road == 0 {
			e.Doc.Splits = append(e.Doc.Splits, expense.Split{Category: "meals", Tax: expense.None, Net: sums.Food, Owner: owner})
		}
		e.How, e.Person, e.Partner, e.Project, e.Note, e.ReadBy = "person", p.ID, 0, in.Project, in.Note, byStaff
		if b.Keeps(ctx) {
			e.ReadBy = "person"
		}
		if err := b.tripSlip(ctx, c, &e); err != nil {
			return err
		}
		if err := b.DB.Update(ctx, "expense", e.ID, store.Set{"file": e.File, "sha": e.SHA}); err != nil {
			return err
		}
		return b.judge(ctx, e, "", false)
	})
	if err != nil {
		return ExpenseView{}, err
	}
	b.matchSoon(ctx)
	return b.expenseView(ctx, e.ID)
}

// nothingBack says why a trip brings no money, before it is entered for nothing.
func nothingBack(t trip.Trip, s trip.Sums) error {
	de, en := "Mit höchstens acht Stunden und ohne Kilometer im eigenen Auto gibt es nichts zurück.", "Up to eight hours and without kilometres in your own car nothing comes back."
	switch {
	case len(s.Days) > 0 && s.Days[0].Why == trip.NoTimes:
		de, en = "Bei einem Tag kommt es auf die Stunden an: Ab mehr als acht gibt es Geld fürs Essen.", "For one day the hours count: from more than eight on there is money for meals."
		return fault.Bad("Dafür gibt es so noch kein Geld zurück. | "+de+" | Trag ein, wann es losging und wann du zurück warst, oder die Kilometer im eigenen Auto.", "Nothing comes back for this yet. | "+en+" | Enter when you left and when you were back, or the kilometres in your own car.")
	case len(s.Days) > 0 && s.Days[0].Why == trip.Before:
		de, en = "Für diese Tage steht das Geld fürs Essen schon bei einer anderen Reise.", "Another trip has the money for meals on these days already."
	}
	return fault.Bad("Für diese Reise gibt es kein Geld zurück. | "+de+" | Belege für Bahn, Hotel oder Parken gibst du einzeln ab.", "Nothing comes back for this trip. | "+en+" | Hand in receipts for train, hotel or parking one by one.")
}

// owns says whether someone is the owner of a company that is no corporation, as far as its papers tell.
func owns(p Partner, c Company) bool {
	return !corporation(c.Seller.Name) && (expense.Same(p.Name, c.Seller.Contact) || expense.Same(p.Name, c.Seller.Name))
}

// corporation says whether a company is one whose owners work there like everybody else.
func corporation(name string) bool {
	forms := strings.FieldsFunc(strings.ReplaceAll(strings.ToLower(name), ".", ""), func(r rune) bool { return strings.ContainsRune(" ,()-&", r) })
	if slices.Contains(forms, "kg") {
		return false // also a GmbH & Co. KG belongs to its partners
	}
	return slices.ContainsFunc(forms, func(w string) bool {
		return slices.Contains([]string{"gmbh", "ggmbh", "mbh", "ug", "ag", "se", "eg", "ev", "kgaa", "ltd", "limited", "inc"}, w)
	})
}

// traveller finds who was on the road among the people here. add: someone new becomes a contact.
func (b *Books) traveller(ctx context.Context, in TripInfo, add bool) (Partner, error) {
	if in.Person != 0 {
		return b.partner(ctx, in.Person)
	}
	info := PartnerInfo{Party: sales.Party{Name: strings.TrimSpace(in.Name)}, Staff: true}
	if info.Party.Name == "" {
		info.Party.Name = who.From(ctx).Name
	}
	if info.Party.Name == "" {
		if !add {
			return Partner{}, nil
		}
		return Partner{}, fault.Bad("Wer war unterwegs? | Ich muss wissen, wem das Geld zusteht. | Nenn den Namen dazu.", "Who was on the road? | I have to know who the money goes to. | Add the name.")
	}
	if !add {
		p, isNew, err := b.sameOrNew(ctx, info)
		if isNew {
			p.Name = info.Party.Name
		}
		return p, err
	}
	return b.meet(ctx, info)
}

// paidDays are the days for which other trips of a person have the money for meals.
func (b *Books) paidDays(ctx context.Context, person, but int64) (map[string]bool, error) {
	l, err := store.All[string](ctx, b.DB, `SELECT x.value->>'$.day' FROM expense e, json_each(e.doc,'$.money.days') x WHERE e.person=? AND e.id<>? AND e.state<>'gone' AND x.value->>'$.rate'>0`, person, but)
	out := map[string]bool{}
	for _, d := range l {
		out[d] = true
	}
	return out, err
}

// sameTrip finds the same trip entered before.
func (b *Books) sameTrip(ctx context.Context, e Expense) (string, error) {
	l, err := store.All[int64](ctx, b.DB, `SELECT id FROM expense WHERE person=? AND id<>? AND state<>'gone' AND doc->>'$.trip.from'=? AND doc->>'$.trip.until'=? AND doc->>'$.trip.where'=? COLLATE NOCASE ORDER BY id LIMIT 1`,
		e.Person, e.ID, e.Doc.Trip.From.String(), e.Doc.Trip.Until.String(), e.Doc.Trip.Where)
	if err != nil || len(l) == 0 {
		return "", err
	}
	return ref("expense", l[0]), nil
}

// tripView lists the money line by line in the words of the reader.
func (b *Books) tripView(t TripInfo, s trip.Sums, lang string) TripView {
	v := TripView{Trip: t, Lines: []paper.SlipLine{}, Total: s.Total()}
	money := func(c amount.Cents) string { return c.Text(lang, "EUR") }
	if t.Km > 0 {
		with := map[trip.Vehicle]words.T{trip.Car: text("Mit dem eigenen Auto", "In their own car"), trip.Motorcycle: text("Mit dem eigenen Motorrad oder Roller", "On their own motorcycle or scooter"), trip.Other: text("Nicht mit dem eigenen Fahrzeug, dafür gibt es nichts", "Not in their own vehicle, nothing for that")}[t.Vehicle]
		v.Lines = append(v.Lines, paper.SlipLine{Title: text("Gefahrene Kilometer", "Kilometres driven").In(lang), Text: with.In(lang), Sum: amount.Group(t.Km.Decimal(), lang) + "\u00a0km × " + money(s.PerKm), Is: money(s.Road)})
	}
	for i, d := range s.Days {
		x := paper.SlipLine{Title: weekday(d.Day, lang), Text: dayWords(t, s, i).In(lang), Is: money(d.Sum())}
		if d.Cut > 0 {
			x.Sum = money(d.Rate) + " − " + money(d.Cut)
			x.Text += ", " + mealWords(t.Trip, d.Day).In(lang)
		}
		v.Lines = append(v.Lines, x)
	}
	return v
}

func weekday(d sales.Day, lang string) string {
	if lang == "en" {
		return d.Format("Monday, 2 January")
	}
	return []string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"}[d.Weekday()] + d.Format(", 02.01.")
}

// dayWords says why a day brings what it does.
func dayWords(t TripInfo, s trip.Sums, i int) words.T {
	switch s.Days[i].Why {
	case trip.Whole:
		return text("Den ganzen Tag unterwegs", "Away all day")
	case trip.Edge:
		if i == 0 {
			return text("Tag der Abreise", "Day of leaving")
		}
		return text("Tag der Rückreise", "Day of coming back")
	case trip.Long:
		return text("Länger als acht Stunden unterwegs, "+t.Leave+" bis "+t.Back, "Away for more than eight hours, "+t.Leave+" to "+t.Back)
	case trip.Night:
		return text("Über Nacht länger als acht Stunden unterwegs, "+t.Leave+" bis "+t.Back, "Away through the night for more than eight hours, "+t.Leave+" to "+t.Back)
	case trip.Short:
		return text("Höchstens acht Stunden, dafür gibt es nichts fürs Essen", "Eight hours at most, nothing for meals")
	case trip.NoTimes:
		return text("Mit Uhrzeiten gibt es ab mehr als acht Stunden Geld fürs Essen", "With the hours filled in there is money for meals from more than eight hours on")
	case trip.Before:
		return text("Das Geld fürs Essen steht schon bei einer anderen Reise", "Another trip has the money for meals already")
	case trip.Months:
		return text("Nach drei Monaten am selben Ort gibt es nichts mehr fürs Essen", "After three months at the same place nothing more for meals")
	}
	return text("Der Satz des Landes fehlt noch", "The country's rate is still missing")
}

// mealWords names the meals of a day somebody else paid.
func mealWords(t trip.Trip, day sales.Day) words.T {
	var de, en []string
	for _, m := range t.Meals {
		if !m.Day.Equal(day.Time) {
			continue
		}
		if m.Breakfast {
			de, en = append(de, "Frühstück"), append(en, "breakfast")
		}
		if m.Lunch {
			de, en = append(de, "Mittagessen"), append(en, "lunch")
		}
		if m.Dinner {
			de, en = append(de, "Abendessen"), append(en, "dinner")
		}
	}
	return text(strings.Join(de, " und ")+" war bezahlt", strings.Join(en, " and ")+" was paid for")
}

// tripSlip writes the paper for a trip, because nobody else gives one, and keeps it with its picture.
func (b *Books) tripSlip(ctx context.Context, c Company, e *Expense) error {
	t := e.trip()
	v := b.tripView(t, *e.Doc.Money, "de")
	where := t.Where
	if t.Abroad() {
		where += " (" + t.Country + ")"
	}
	when := t.From.Text("de")
	if t.Until != t.From {
		when = t.From.TextTo(t.Until, "de")
	}
	s := paper.Slip{Name: "Reisekosten " + itoa(int(e.ID)), Title: t.Purpose, Seller: c.Seller, Who: []string{t.Name}, Day: b.Today(), Lines: v.Lines, Total: paper.Field{Label: "Zu erstatten", Value: v.Total.Text("de", "EUR")},
		Facts: []paper.Field{{Label: "Ziel", Value: where}, {Label: "Zeitraum", Value: when}}}
	for _, f := range []paper.Field{{Label: "Abfahrt", Value: t.Leave}, {Label: "Rückkehr", Value: t.Back}} {
		if f.Value != "" {
			f.Value += " Uhr"
			s.Facts = append(s.Facts, f)
		}
	}
	days, first := e.Doc.Money.Days, len(v.Lines)-len(e.Doc.Money.Days)
	for i, d := range days { // the year belongs on a paper that is kept for ten
		s.Lines[first+i].Title += d.Day.Format("2006")
	}
	if len(days) > 0 && days[0].Why == trip.NoTimes { // a hint for the screen, nothing for a paper
		s.Lines = s.Lines[:first]
	}
	by := who.From(ctx).Name
	if by == "" {
		by = t.Name
	}
	s.Notes = append(s.Notes, "Pauschalen nach § 9 Einkommensteuergesetz. Eingetragen von "+by+" am "+b.Today().Text("de")+".")
	raw, err := s.PDF(b.look(ctx, c))
	if err != nil {
		return err
	}
	return b.slipFile(ctx, e, s.Name+" "+t.Name, raw)
}

// slipFile keeps a slip as the paper of an expense, with a picture of each page for the screen.
func (b *Books) slipFile(ctx context.Context, e *Expense, name string, raw []byte) error {
	f, err := b.keep(ctx, name+".pdf", raw)
	if err != nil {
		return err
	}
	e.File, e.SHA, e.Pages = f.ID, f.SHA256, []int64{}
	p, err := scan.Read(ctx, raw, true)
	if err != nil {
		return err
	}
	for i, pic := range p.Pictures {
		x, err := b.keep(ctx, fmt.Sprintf("%s, %d.jpg", name, i+1), pic)
		if err != nil {
			return err
		}
		e.Pages = append(e.Pages, x.ID)
	}
	return nil
}
