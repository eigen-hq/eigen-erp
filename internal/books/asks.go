package books

import (
	"cmp"
	"context"
	"reflect"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/pay"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/words"
)

// The questions before a yes. An assistant or the platform shows nothing but this one sentence, so it
// names what goes where: how much, to whom, to which address or account. Our own page shows the card
// below it as well.

// asks is a card's title for a call, and what it is about. A call that cannot be asked about keeps the
// operation's own title.
func asks[In any](f func(ctx context.Context, in In) (words.T, string, error)) op.Option[In] {
	return op.Card(func(ctx context.Context, in In) (string, string) {
		t, ref, err := f(ctx, in)
		if err != nil {
			return "", ""
		}
		return t.Both(), ref
	})
}

// by adds the address a mail goes to.
func by(t words.T, to string) words.T {
	if to = strings.TrimSpace(to); to == "" {
		return t
	}
	return text(t.De+" (Mail an "+to+")", t.En+" (mail to "+to+")")
}

func (b *Books) askSend(ctx context.Context, in sendIn) (words.T, string, error) {
	d, err := b.document(ctx, in.ID)
	if err != nil {
		return words.T{}, "", err
	}
	d, c, p, err := b.whole(ctx, d)
	if err != nil {
		return words.T{}, "", err
	}
	what := b.offered(d)
	return by(text(what.De+" verschicken", "Send "+what.En), cmp.Or(strings.TrimSpace(in.To), b.letter(c, p, d).To)), ref("document", d.ID), nil
}

func (b *Books) askIssue(ctx context.Context, in sendIn) (words.T, string, error) {
	d, err := b.document(ctx, in.ID)
	if err == nil {
		d, _, _, err = b.whole(ctx, d)
	}
	what := b.offered(d)
	return text(what.De+" ausstellen, ohne sie zu verschicken", "Issue "+what.En+" without sending it"), ref("document", d.ID), err
}

func (b *Books) askCancel(ctx context.Context, in cancelIn) (words.T, string, error) {
	d, err := b.document(ctx, in.ID)
	if err != nil {
		return words.T{}, "", err
	}
	what := b.offered(d)
	t := text(what.De+" stornieren", "Cancel "+what.En)
	if in.Again {
		t = text(what.De+" stornieren und neu schreiben", "Cancel "+what.En+" and write it again")
	}
	if !in.Quiet {
		t = by(t, d.SentTo)
	}
	return t, ref("document", d.ID), nil
}

func (b *Books) askWriteOff(ctx context.Context, in documentID) (words.T, string, error) {
	d, err := b.document(ctx, in.ID)
	open := d.Gross - d.Paid
	return text(b.nameIn(d, "de")+" aufgeben? Offen sind "+open.Text("de", "EUR"), "Give up on "+b.nameIn(d, "en")+"? "+open.Text("en", "EUR")+" are open"), ref("document", d.ID), err
}

func (b *Books) askRemind(ctx context.Context, in remindIn) (words.T, string, error) {
	v, docs, err := b.reminder(ctx, in)
	if err != nil {
		return words.T{}, "", err
	}
	return by(v.title(), v.Mail.To), ref("document", docs[0].ID), nil
}

func (b *Books) askFollowUp(ctx context.Context, in sendIn) (words.T, string, error) {
	d, m, err := b.followUp(ctx, in)
	return by(text("Nach dem "+b.nameIn(d, "de")+" fragen", "Ask about "+b.nameIn(d, "en")), m.To), ref("document", d.ID), err
}

func (b *Books) askOrder(ctx context.Context, in sendIn) (words.T, string, error) {
	d, _, _, m, err := b.order(ctx, in)
	return by(text("Auftrag bestätigen: "+b.nameIn(d, "de"), "Confirm the order: "+b.nameIn(d, "en")), m.To), ref("document", d.ID), err
}

func (b *Books) askAgain(ctx context.Context, in againIn) (words.T, string, error) {
	p, err := b.sent(ctx, in.ID)
	if err != nil {
		return words.T{}, "", err
	}
	to := cmp.Or(strings.TrimSpace(in.To), p.To)
	if strings.HasPrefix(p.Ref, "month/") { // a month goes to the tax advisor and nowhere else
		c, err := b.company(ctx)
		if err != nil {
			return words.T{}, "", err
		}
		to = c.Advisor.Email
	}
	return by(text("„"+p.Subject+"“ noch einmal schicken", "Send \""+p.Subject+"\" again"), to), p.Ref, nil
}

func (b *Books) askHandOver(ctx context.Context, in handIn) (words.T, string, error) {
	c, err := b.company(ctx)
	if err != nil {
		return words.T{}, "", err
	}
	de, en, about := monthName(in.Month, "de"), monthName(in.Month, "en"), "month/"+in.Month
	if in.Self {
		return text("Dateien für "+de+" fertig machen? Danach ändert sich dort nichts mehr", "Make the files for "+en+"? Nothing changes in there afterwards"), about, nil
	}
	whom := text(cmp.Or(c.Advisor.Name, "die Steuerberatung"), cmp.Or(c.Advisor.Name, "the tax advisor"))
	return by(text("Alle Unterlagen für "+de+" an "+whom.De+" geben", "Give all papers for "+en+" to "+whom.En), cmp.Or(in.To, c.Advisor.Email)), about, nil
}

func (b *Books) askAccount(ctx context.Context, in accountChange) (words.T, string, error) {
	p, err := b.partner(ctx, in.ID)
	if err != nil {
		return words.T{}, "", err
	}
	var sum amount.Cents
	for _, id := range in.Bills {
		e, err := b.expense(ctx, id)
		if err != nil {
			return words.T{}, "", err
		}
		sum += e.Gross - e.Paid
	}
	if sum != 0 {
		return text("Geld für "+p.Name+" künftig auf ein anderes Konto, auch die offenen "+sum.Text("de", "EUR")+"? "+spelled(in.IBAN), "Money for "+p.Name+" to another account from now on, the open "+sum.Text("en", "EUR")+" too? "+spelled(in.IBAN)), ref("partner", p.ID), nil
	}
	return toAccount(p.Name, in.IBAN), ref("partner", p.ID), nil
}

func toAccount(name, iban string) words.T {
	return text("Geld für "+name+" künftig auf ein anderes Konto? "+spelled(iban), "Money for "+name+" to another account from now on? "+spelled(iban))
}

func (b *Books) askChoice(ctx context.Context, in chooseIn) (words.T, string, error) {
	var p Partner
	var sum amount.Cents
	for _, id := range in.Bills {
		e, err := b.expense(ctx, id)
		if err != nil {
			return words.T{}, "", err
		}
		sum += e.Gross - e.Paid
		if p.ID == 0 {
			if p, err = b.partner(ctx, e.Partner); err != nil {
				return words.T{}, "", err
			}
		}
	}
	t := text("Sollen "+sum.Text("de", "EUR")+" für "+p.Name+" auf dieses Konto? "+spelled(in.IBAN), "Should "+sum.Text("en", "EUR")+" for "+p.Name+" go to this account? "+spelled(in.IBAN))
	return t, ref("partner", p.ID), nil
}

func (b *Books) askNumber(ctx context.Context, in nextNumber) (words.T, string, error) {
	c, err := b.company(ctx)
	if err != nil {
		return words.T{}, "", err
	}
	_, write := counterOf(c.Numbers.of(in.Kind), in.Kind, b.Today())
	what := map[string]words.T{"quote": text("das nächste Angebot", "the next quote"), "project": text("das nächste Projekt", "the next project")}[in.Kind]
	if what.Empty() {
		what = text("die nächste Rechnung", "the next invoice")
	}
	return text("Soll "+what.De+" die Nummer "+write(in.Next)+" bekommen?", "Should "+what.En+" get the number "+write(in.Next)+"?"), "company", nil
}

// spelled is an account the way banks print it, also one an AI wrote with spaces or in small letters.
func spelled(iban string) string {
	if clean, err := pay.IBAN(iban); err == nil {
		iban = clean
	}
	return spaced(iban)
}

// askCompany names everything a yes would change about where money and papers go and what leaves alone,
// so that nothing travels along unseen.
func (b *Books) askCompany(ctx context.Context, in companyChange) (words.T, string, error) {
	old, err := b.settings(ctx)
	if err != nil {
		return words.T{}, "", err
	}
	n, err := in.Change.On(old)
	return old.asks(n), "company", err
}

func (c Company) asks(n Company) words.T {
	var ask, all []words.T // the question where it is the only one, and the line where there are several
	add := func(when bool, q, line words.T) {
		if when {
			ask, all = append(ask, q), append(all, line)
		}
	}
	to := func(address string) string { return cmp.Or(address, "–") }
	add(n.Seller.IBAN != c.Seller.IBAN,
		text("Sollen Kunden künftig auf ein anderes Konto zahlen? "+spelled(n.Seller.IBAN), "Should customers pay to another account from now on? "+spelled(n.Seller.IBAN)),
		text("Kunden zahlen auf das Konto "+to(spelled(n.Seller.IBAN)), "Customers pay to the account "+to(spelled(n.Seller.IBAN))))
	add(n.Seller.Email != c.Seller.Email,
		text("Sollen Kunden künftig an eine andere Adresse antworten? "+n.Seller.Email, "Should customers answer to another address from now on? "+n.Seller.Email),
		text("Kunden antworten an "+to(n.Seller.Email), "Customers answer to "+to(n.Seller.Email)))
	add(n.Advisor.Email != c.Advisor.Email,
		text("Sollen fertige Monate künftig an eine andere Adresse gehen? "+n.Advisor.Email, "Should finished months go to another address from now on? "+n.Advisor.Email),
		text("Fertige Monate gehen an "+to(n.Advisor.Email), "Finished months go to "+to(n.Advisor.Email)))
	add(n.Tax.Office.IBAN != c.Tax.Office.IBAN,
		text("Soll die Umsatzsteuer künftig auf dieses Konto gehen? "+spelled(n.Tax.Office.IBAN), "Should the VAT go to this account from now on? "+spelled(n.Tax.Office.IBAN)),
		text("Die Umsatzsteuer geht auf das Konto "+to(spelled(n.Tax.Office.IBAN)), "The VAT goes to the account "+to(spelled(n.Tax.Office.IBAN))))
	add(n.Tax.Office.Debit && !c.Tax.Office.Debit,
		text("Bucht das Finanzamt die Umsatzsteuer selbst ab?", "Does the tax office take the VAT from the account by itself?"),
		text("Das Finanzamt bucht die Umsatzsteuer selbst ab", "The tax office takes the VAT from the account by itself"))
	alone := func(now, then bool, what words.T) {
		add(then && !now, text("Soll ich das künftig ohne Rückfrage verschicken? "+what.De, "Should I send this without asking from now on? "+what.En),
			text("Ohne Rückfrage geht hinaus: "+what.De, "Goes out without asking: "+what.En))
		add(now && !then, text("Soll ich davor künftig wieder fragen? "+what.De, "Should I ask before this again from now on? "+what.En),
			text("Nur noch mit Rückfrage: "+what.De, "Only after asking: "+what.En))
	}
	alone(c.Alone.Contracts, n.Alone.Contracts, text("Rechnungen aus Verträgen", "Invoices of contracts"))
	alone(c.Alone.Reminders, n.Alone.Reminders, text("Die erste, freundliche Erinnerung", "The first, friendly reminder"))
	alone(c.Alone.Quotes, n.Alone.Quotes, text("Eine Nachfrage, wenn ein Angebot still bleibt", "A question when a quote stays quiet"))
	alone(c.Alone.Months, n.Alone.Months, text("Vollständige Monate an die Steuerberatung", "Complete months to the tax advisor"))
	add(n.Online.Links != c.Online.Links,
		text("Ändern, ob Kunden eine eigene Seite zu ihren Papieren bekommen?", "Change whether customers get a page of their own for their papers?"),
		text("Neu: ob Kunden eine eigene Seite zu ihren Papieren bekommen", "New: whether customers get a page of their own for their papers"))
	add(n.Online.Withdrawal != c.Online.Withdrawal,
		text("Den Text zum Widerrufsrecht ändern, den Kunden lesen?", "Change the words about the right of withdrawal customers read?"),
		text("Neu: der Text zum Widerrufsrecht", "New: the words about the right of withdrawal"))
	// What stands on papers that leave without asking.
	was, is := c, n
	if c.Seller.IBAN != n.Seller.IBAN {
		was.Seller.Bank, was.Seller.BIC = n.Seller.Bank, n.Seller.BIC
	}
	was.Seller.IBAN, was.Seller.Email, was.Tax.Office = n.Seller.IBAN, n.Seller.Email, n.Tax.Office
	for _, x := range []struct {
		other bool
		what  words.T
	}{
		{was.Seller != is.Seller, text("die Angaben zur Firma im Briefkopf", "the company's details on its letters")},
		{was.Greeting != is.Greeting, text("der Gruß unter den Mails", "how mails end")},
		{!reflect.DeepEqual(was.Tax, is.Tax), text("die Steuer auf Rechnungen", "the tax on invoices")},
		{!reflect.DeepEqual(was.Terms, is.Terms), text("wie viel Zeit Kunden zum Zahlen haben und was sonst üblich ist", "how long customers have to pay and what else is usual")},
		{was.Numbers != is.Numbers, text("wie Rechnungen und Angebote nummeriert werden", "how invoices and quotes are numbered")},
		{!reflect.DeepEqual(was.Reminders, is.Reminders), text("wann und wie erinnert wird", "when and how customers are reminded")},
	} {
		add(x.other, text("Das ändern? Neu: "+x.what.De, "Change this? New: "+x.what.En), text("Neu: "+x.what.De, "New: "+x.what.En))
	}
	switch len(all) {
	case 0:
		return text("Diese Angaben zur Firma ändern?", "Change these details of the company?")
	case 1:
		return ask[0]
	}
	de, en := make([]string, len(all)), make([]string, len(all))
	for i, x := range all {
		de[i], en[i] = x.De, x.En
	}
	return text("Das alles ändern? "+strings.Join(de, ". ")+".", "Change all of this? "+strings.Join(en, ". ")+".")
}
