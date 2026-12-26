package books

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// What waits for a person here, told where they see what waits in all their apps: the cards on the
// stack, and what is no card because only they know it or can do it.

// Short is how a card looks away from the app. It has buttons only where its title and its reason are
// enough to decide: what goes to a customer is read first, and an account is looked at.
func (b *Books) Short(ctx context.Context, p desk.Proposal) app.Short {
	no := text("Nein", "No")
	var s app.Short
	switch p.Kind {
	case "entry":
		s.Yes, s.No = text("Ja, gehört dazu", "Yes, it belongs"), no
	case "pays":
		s.Yes, s.No = text("So lange warten", "Wait until then"), text("Nicht warten", "Do not wait")
	case "declined":
		s.Yes = text("Alles klar", "All right")
	case "accepted":
		s.Yes, s.Urgent = text("Alles klar", "All right"), true // good news does not wait for the morning
	case "saidYes", "withdrawn", "question", "returned":
		s.Urgent = true // someone out there waits
	case "alone":
		if who.From(ctx).Admin { // what goes out alone is theirs to say
			s.Yes, s.No = text("Ja, mach das", "Yes, do that"), text("Weiter fragen", "Keep asking")
		}
	case "month":
		if v, err := b.month(ctx, strings.TrimPrefix(p.Ref, "month/")); err == nil && v.Missing == 0 {
			s.Yes, s.No = text("Übergeben", "Hand it over"), text("Nicht übergeben", "Do not hand it over")
		}
	case "vat":
		if c, err := b.company(ctx); err == nil {
			if period, err := b.taxPeriod(c, strings.TrimPrefix(p.Ref, "vat/")); err == nil {
				day := c.taxDay(period)
				s.Due, s.Urgent = day.String(), b.Today().Until(day) <= 1
			}
		}
	case "payments":
		s.Due = b.firstDue(ctx, p)
		s.Urgent = s.Due != "" && s.Due <= b.Today().String()
	}
	return s
}

// firstDue is when the first bill of a card with transfers is due, or its discount ends.
func (b *Books) firstDue(ctx context.Context, p desk.Proposal) string {
	var in struct {
		Refs []string `json:"refs"`
	}
	l, err := b.payables(ctx, 0)
	if err != nil || json.Unmarshal(p.Input, &in) != nil {
		return ""
	}
	first := ""
	for _, x := range l {
		if day := x.by(); day != "" && slices.Contains(in.Refs, x.Ref) && (first == "" || day < first) {
			first = day
		}
	}
	return first
}

// by is the day something has to be paid: while a discount counts, its last one.
func (p Payable) by() string { return cmp.Or(p.Early, p.Due) }

// Waiting is what waits for a person and is no card. It is asked for every few minutes and by the first
// page, so it only counts what is there.
func (b *Books) Waiting(ctx context.Context) ([]app.Waiting, error) {
	if !b.Keeps(ctx) {
		if b.Looks(ctx) {
			return nil, nil // what there is to do is done by those who keep the books
		}
		return b.ownWaiting(ctx)
	}
	var out []app.Waiting
	for _, f := range []func(context.Context) ([]app.Waiting, error){b.atTheBankToDo, b.payByHand, b.wantPapers, b.mealsToTell, b.lettersToFill, b.draftsToFinish, b.yearToTell} {
		l, err := f(ctx)
		if err != nil {
			return nil, err
		}
		out = append(out, l...)
	}
	return out, nil
}

// since is a day as the time something waits from.
func since(day string) string { return cmp.Or(day[:min(10, len(day))], "2000-01-01") + "T00:00:00Z" }

// atTheBankToDo are transfers that were prepared and that nobody has carried out as far as we know. What
// was prepared today they have in hand.
func (b *Books) atTheBankToDo(ctx context.Context) ([]app.Waiting, error) {
	l, err := b.waitingBatches(ctx)
	if err != nil {
		return nil, err
	}
	bills, err := b.payables(ctx, 0)
	if err != nil {
		return nil, err
	}
	today := b.Today().String()
	var names []string
	var sum amount.Cents
	var batches []int64
	at, due := "", ""
	for _, x := range l {
		for _, t := range x.Transfers {
			if t.Stale {
				continue // it no longer counts, the bill is to be paid anew
			}
			if names, sum = append(names, t.Name), sum+t.Sum; !slices.Contains(batches, x.Batch) {
				batches = append(batches, x.Batch)
			}
			if at == "" || t.At < at {
				at = t.At
			}
			for _, p := range bills {
				if p.Ref == t.about() && p.Due != "" && (due == "" || p.Due < due) {
					due = p.Due
				}
			}
		}
	}
	if len(names) == 0 || since(at) == since(today) && (due == "" || due > today) {
		return nil, nil
	}
	lang := b.lang(ctx)
	title := text(fmt.Sprintf("%d Überweisungen bei der Bank abschicken: %s", len(names), sum.Text("de", "EUR")), fmt.Sprintf("Send %d transfers at the bank: %s", len(names), sum.Text("en", "EUR")))
	if len(names) == 1 {
		title = text(fmt.Sprintf("Überweisung an %s bei der Bank abschicken: %s", names[0], sum.Text("de", "EUR")), fmt.Sprintf("Send the transfer to %s at the bank: %s", names[0], sum.Text("en", "EUR")))
	}
	day, _ := sales.ParseDay(at[:10])
	why := text("Seit dem "+day.Long("de")+" vorbereitet.", "Prepared since "+day.Text("en")+".")
	if at[:10] == today {
		why = text("Heute vorbereitet.", "Prepared today.")
	}
	why.De, why.En = why.De+" Den letzten Schritt machst du bei deiner Bank, mit der Datei oder dem Code fürs Handy.", why.En+" The last step is yours at your bank, with the file or the code for your phone."
	w := app.Waiting{Ref: "transfers", Title: title.In(lang), Why: why.In(lang), Due: due, Urgent: due != "" && due <= today, At: at}
	if len(batches) == 1 {
		w.Actions = []app.Action{{Title: text("Ist abgeschickt", "It is sent").In(lang), Tool: "sentPayments", Arguments: map[string]any{"batch": batches[0]}}}
	}
	return []app.Waiting{w}, nil
}

// payByHand are bills due soon that we cannot prepare a transfer for.
func (b *Books) payByHand(ctx context.Context) ([]app.Waiting, error) {
	l, err := b.payables(ctx, 0)
	if err != nil {
		return nil, err
	}
	lang, today, soon := b.lang(ctx), b.Today().String(), b.Today().Plus(4).String()
	var out []app.Waiting
	for _, p := range l {
		if p.Ready != "" || p.Accounts != nil || p.IBAN != "" && p.Printed == "" || p.by() == "" || p.by() > soon || len(out) == 5 {
			continue
		}
		day, _ := sales.ParseDay(p.by())
		title := text(p.Name+" bezahlen: "+p.Sum.Text("de", "EUR"), "Pay "+p.Name+": "+p.Sum.Text("en", "EUR"))
		why := text("Fällig am "+day.Long("de")+". Das Konto von "+p.Name+" kenne ich nicht. Trag es ein, dann bereite ich die Überweisung vor.", "Due on "+day.Text("en")+". I do not know the account of "+p.Name+". Enter it, and I prepare the transfer.")
		if strings.HasPrefix(p.Ref, "vat/") {
			why = text("Fällig am "+day.Long("de")+", "+p.What+". Das Konto des Finanzamts kenne ich noch nicht. Es steht auf jedem Brief von dort. Trag es ein, dann bereite ich die Überweisung vor.", "Due on "+day.Text("en")+", "+p.What+". I do not know the account of the tax office yet. It stands on every letter from there. Enter it, and I prepare the transfer.")
		}
		if p.Printed != "" {
			title = text(p.Name+" bezahlen: "+p.Printed, "Pay "+p.Name+": "+p.Printed)
			why = text("Fällig am "+day.Long("de")+". Der Betrag ist nicht in Euro, deshalb überweist du ihn selbst bei deiner Bank. Die Zahlung erkenne ich dann.", "Due on "+day.Text("en")+". The sum is not in euros, so you transfer it yourself at your bank. I recognize the payment then.")
		}
		out = append(out, app.Waiting{Ref: p.Ref, Title: title.In(lang), Why: why.In(lang), Due: p.by(), Urgent: p.by() <= today, At: since(p.by())})
	}
	return out, nil
}

// wantPapers asks for what the account does not explain: a statement for the month that is over, papers
// for what was paid, and what money that came in is for. What a card asks about is left to the card.
func (b *Books) wantPapers(ctx context.Context) ([]app.Waiting, error) {
	lang := b.lang(ctx)
	var out []app.Waiting
	l, err := b.lateStatement(ctx)
	if err != nil {
		return nil, err
	}
	out = append(out, l...)
	open, err := b.entries(ctx, `e.state='open' AND l.id IS NULL AND NOT EXISTS (SELECT 1 FROM proposal p WHERE p.ref='entry/'||e.id AND p.state IN ('open','later'))`)
	if err != nil {
		return nil, err
	}
	var paid, came []Entry
	for _, e := range open {
		if e.Sum < 0 {
			paid = append(paid, e)
		} else {
			came = append(came, e)
		}
	}
	// The matter stays the same while the number changes, so nobody is told of each one.
	ask := func(ref string, l []Entry, title func(Entry) words.T, many, why words.T) {
		if len(l) == 0 {
			return
		}
		say, first := title(l[0]), l[0].Day
		if len(l) > 1 {
			var names []string
			for _, e := range l {
				if first = min(first, e.Day); len(names) < 3 && !slices.Contains(names, e.who()) {
					names = append(names, e.who())
				}
			}
			say = text(fmt.Sprintf(many.De, len(l)), fmt.Sprintf(many.En, len(l)))
			why.De, why.En = strings.Join(names, ", ")+". "+why.De, strings.Join(names, ", ")+". "+why.En
		}
		out = append(out, app.Waiting{Ref: ref, Title: say.In(lang), Why: why.In(lang), At: since(first)})
	}
	ask("account/papers", paid, func(e Entry) words.T {
		sum := -e.Sum
		return text("Beleg zu "+sum.Text("de", "EUR")+" an "+e.who()+" fehlt", "The receipt for "+sum.Text("en", "EUR")+" to "+e.who()+" is missing")
	}, text("Zu %d Zahlungen fehlt der Beleg", "%d payments have no receipt"),
		text("Gib mir den Beleg, oder sag mir, wofür das Geld war. Ohne ihn wird der Monat nicht vollständig.", "Hand me the receipt, or tell me what the money was for. Without it the month stays incomplete."))
	ask("account/unclear", came, func(e Entry) words.T {
		return text("Wofür sind die "+e.Sum.Text("de", "EUR")+" von "+e.who()+"?", "What are the "+e.Sum.Text("en", "EUR")+" from "+e.who()+" for?")
	}, text("Bei %d Eingängen weiß ich nicht, wofür sie sind", "I do not know what %d incoming payments are for"),
		text("Gehört das Geld zu einer Rechnung, gilt sie so lange als unbezahlt.", "If the money belongs to an invoice, that one counts as unpaid until then."))
	return out, nil
}

// who is who a movement came from or went to, as the bank wrote it.
func (e Entry) who() string { return cmp.Or(e.Name, e.Text) }

// lateStatement asks for the statement of the month that is over, where people hand them in and the month is still ours.
func (b *Books) lateStatement(ctx context.Context) ([]app.Waiting, error) {
	today := b.Today()
	end := sales.On(today.Year(), today.Month(), 1).Plus(-1)
	known, err := b.shownUntil(ctx)
	if err != nil || today.Day() < 2 || known.IsZero() || !known.Before(end.Time) {
		return nil, err
	}
	n, err := store.One[int](ctx, b.DB, `SELECT (SELECT count(*) FROM proposal WHERE kind='statement' AND (state IN ('open','later') OR state='no' AND at>=?))+(SELECT count(*) FROM month WHERE month=?)`, end.Plus(1).String(), end.Format("2006-01"))
	if err != nil || n > 0 {
		return nil, err
	}
	lang := b.lang(ctx)
	return []app.Waiting{{Ref: "account/statement", At: since(end.String()),
		Title: text("Kontoauszug bis "+end.Long("de")+" hereingeben", "Hand in the bank statement up to "+end.Text("en")).In(lang),
		Why:   text("Mein letzter ist vom "+known.Long("de")+". Danach weiß ich, wer bezahlt hat, und kann den Monat abschließen.", "My last one is of "+known.Text("en")+". After that I know who has paid, and I can close the month.").In(lang)}}, nil
}

// mealsToTell are business meals nobody has said enough about for the tax office.
func (b *Books) mealsToTell(ctx context.Context) ([]app.Waiting, error) {
	// A colleague who handed it in is asked first.
	l, err := b.someExpenses(ctx, `state='ok' AND handed='' AND day>=? AND findings LIKE '%'||?||'%' AND (giver='' OR at<?)`, b.Today().Plus(-62).String(), expense.NoOccasion, store.Time(b.Now().Add(-giverFirst)))
	if err != nil {
		return nil, err
	}
	lang := b.lang(ctx)
	var out []app.Waiting
	for _, e := range l {
		if !e.asks(expense.NoOccasion) || len(out) == 3 {
			continue
		}
		day, _ := sales.ParseDay(e.Day)
		out = append(out, app.Waiting{Ref: ref("expense", e.ID), At: since(e.Day),
			Title: text("Essen bei "+e.Doc.Supplier.Name+" am "+day.Long("de")+": Wer war dabei, und worum ging es?", "Meal at "+e.Doc.Supplier.Name+" on "+day.Text("en")+": who was there, and what was it about?").In(lang),
			Why:   text("Ohne Anlass und Namen erkennt das Finanzamt die Bewirtung nicht an.", "Without the occasion and the names the tax office does not accept a business meal.").In(lang)})
	}
	return out, nil
}

// yearToTell asks a small business that starts here within a year for what came in before: the limits count
// the whole year, and nobody else will notice.
func (b *Books) yearToTell(ctx context.Context) ([]app.Waiting, error) {
	c, err := b.company(ctx)
	if err != nil || !c.Tax.Small {
		return nil, err
	}
	v, err := b.smallView(ctx, c, b.Today().Year())
	if err != nil || v.Since == "" || v.Earlier != nil || v.Came > smallYear {
		return nil, err // over the limit it changes nothing any more
	}
	lang, year := b.lang(ctx), itoa(v.Year)
	first, _ := sales.ParseDay(v.Since)
	since := text(strings.TrimSuffix(first.Long("de"), " "+year), strings.TrimSuffix(first.Long("en"), " "+year))
	return []app.Waiting{{Ref: "year/" + year, At: v.Since + "T00:00:00Z",
		Title: text("Was habt ihr "+year+" vor dem "+since.De+" eingenommen?", "What did you take in during "+year+" before "+since.En+"?").In(lang),
		Why:   text("Für die Grenze als Kleinunternehmer zählt das ganze Jahr, und ich kenne nur, was seitdem kam. War es nichts, trag eine Null ein.", "The limit of a small business counts the whole year, and I only know what came since. If it was nothing, enter a zero.").In(lang)}}, nil
}

// lettersToFill is what is missing on our papers while a first one waits to go out, or someone is to be reminded.
func (b *Books) lettersToFill(ctx context.Context) ([]app.Waiting, error) {
	first, err := store.One[string](ctx, b.DB, `SELECT coalesce(min(at),'') FROM document WHERE state='draft' OR kind='invoice' AND state='open' AND due<?`, b.Today().String())
	if err != nil || first == "" {
		return nil, err
	}
	c, err := b.companyView(ctx)
	if err != nil || len(c.Gaps) == 0 {
		return nil, err
	}
	var says []string
	for _, g := range c.Gaps {
		says = append(says, g.Says)
	}
	return []app.Waiting{{Ref: "start", At: first, Title: text("Für Rechnungen und Erinnerungen fehlt noch etwas", "Something is missing for invoices and reminders").In(b.lang(ctx)), Why: strings.Join(says, " ")}}, nil
}
