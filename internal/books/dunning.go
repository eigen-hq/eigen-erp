package books

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/dunning"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

type remindIn struct {
	Documents []int64 `json:"documents" jsonschema:"overdue invoices of one customer, by number"`
	Level     int     `json:"level,omitempty" jsonschema:"1 a friendly word, 2 a reminder, 3 the last one; left out: whichever is due"`
	Text      string  `json:"text,omitempty" jsonschema:"another first sentence"`
	To        string  `json:"to,omitempty" jsonschema:"another address than the customer's"`
	Subject   string  `json:"subject,omitempty" jsonschema:"another subject of the mail"`
	Mail      string  `json:"mail,omitempty" jsonschema:"another text of the mail; the letter goes with it either way"`
}

// ReminderView is a reminder as it would go out.
type ReminderView struct {
	Letter paper.Reminder `json:"-"`
	Page   paper.Page     `json:"page" jsonschema:"word for word what stands on the letter"`
	Name   string         `json:"name" jsonschema:"what it is called"`
	Text   string         `json:"text" jsonschema:"its first sentence"`
	Total  amount.Cents   `json:"total"`
	Mail   Mail           `json:"mail"`
	Sent   bool           `json:"sent,omitempty"`
	// Partner is who gets it, Gaps what is missing about us before it may go out.
	Partner int64 `json:"partner,omitempty"`
	Gaps    []Gap `json:"gaps,omitempty" jsonschema:"what is missing about the company before it may go out: enter it with updateCompany"`
}

func (b *Books) dunningOps() {
	op.Add(b.R, op.Op{Name: "getReminder", Kind: op.Read, Title: text("Erinnerung ansehen", "See a reminder"),
		About: "The reminder for overdue invoices of one customer as it would go out today, with what the law lets us ask for on top."},
		func(ctx context.Context, in remindIn) (ReminderView, error) {
			v, _, err := b.reminder(ctx, in)
			return v, err
		})
	op.Add(b.R, op.Op{Name: "sendReminder", Kind: op.Reach, Lasting: "Die Erinnerung ist beim Kunden.", Title: text("An Zahlung erinnert", "Reminded about a payment"),
		About: "Mails a customer a reminder about overdue invoices, with the letter as a PDF. Each invoice gets one letter per step."},
		b.remind, op.Card(func(ctx context.Context, in remindIn) (string, string) {
			v, docs, err := b.reminder(ctx, in)
			if err != nil {
				return "", ""
			}
			return v.title().Both(), ref("document", docs[0].ID)
		}), op.May(func(ctx context.Context, in remindIn) error { // an AI hears what is missing before it asks for a yes
			if !byAI(ctx) {
				return nil
			}
			v, _, err := b.reminder(ctx, in)
			if err != nil {
				return err
			}
			c, err := b.company(ctx)
			if err != nil {
				return err
			}
			return b.canRemind(c, v)
		}))
	op.Add(b.R, op.Op{Name: "waitWithReminder", Kind: op.Write, Title: text("Mit der Erinnerung gewartet", "Held a reminder back"),
		About: "Sends no reminder about an invoice before a day, for example because the customer promised to pay then."},
		func(ctx context.Context, in struct {
			ID    int64     `json:"id" jsonschema:"the invoice"`
			Until sales.Day `json:"until"`
			Reply int64     `json:"reply,omitempty" jsonschema:"where they said so by mail: that mail, from getDocument's replies"`
		}) (DocumentView, error) {
			d, err := b.document(ctx, in.ID)
			if err != nil {
				return DocumentView{}, err
			}
			store.Note(ctx, ref("document", d.ID), b.noted(d))
			if err := b.drop(ctx, ref("document", d.ID)); err != nil {
				return DocumentView{}, err
			}
			if err := b.settled(ctx, d.ID, in.Reply); err != nil {
				return DocumentView{}, err
			}
			if err := b.DB.Update(ctx, "document", d.ID, store.Set{"wait_until": in.Until.String()}); err != nil {
				return DocumentView{}, err
			}
			return b.view(ctx, d.ID)
		})
}

// reminder writes the letter without sending it.
func (b *Books) reminder(ctx context.Context, in remindIn) (ReminderView, []Document, error) {
	var v ReminderView
	c, err := b.company(ctx)
	if err != nil {
		return v, nil, err
	}
	var docs []Document
	level := in.Level
	today := b.Today()
	for _, id := range in.Documents {
		d, err := b.document(ctx, id)
		if err != nil {
			return v, nil, err
		}
		if d.Kind != sales.Invoice || d.State != open || len(docs) > 0 && docs[0].Partner != d.Partner {
			return v, nil, notOpen()
		}
		if d.Doc.Due.Until(today) <= 0 {
			return v, nil, fault.New(409, "not-due", "Diese Rechnung ist noch nicht fällig. | Bis "+d.Doc.Due.Long("de")+" hat der Kunde Zeit. | Warte so lange.", "This invoice is not due yet. | The customer has time until "+d.Doc.Due.Text("en")+". | Wait until then.")
		}
		n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM reminder WHERE document=?`, id)
		if err != nil {
			return v, nil, err
		}
		if in.Level == 0 {
			level = max(level, n+1)
		}
		docs = append(docs, d)
	}
	if len(docs) == 0 {
		return v, nil, fault.Bad("Um welche Rechnung geht es? | | Wähl eine überfällige aus.", "Which invoice is it about? | | Pick an overdue one.")
	}
	level = min(max(level, 1), max(1, len(c.Reminders)))
	step := Step{Days: 7}
	if level <= len(c.Reminders) {
		step = c.Reminders[level-1]
	}
	p, err := b.partner(ctx, docs[0].Partner)
	if err != nil {
		return v, nil, err
	}
	last := docs[0].Doc
	r := paper.Reminder{Level: min(3, level), Lang: last.Lang, Seller: c.Seller, Buyer: p.Party, Date: today, Until: today.Plus(step.Days), Intro: strings.TrimSpace(in.Text), Fee: step.Fee}
	if last.Buyer.Contact != "" {
		r.Buyer.Contact = last.Buyer.Contact
	}
	r.Buyer.Number = last.Buyer.Number
	for _, d := range docs {
		rest := d.Gross - d.Paid
		r.Owed = append(r.Owed, paper.Owed{Number: d.Number, Date: d.Doc.Date, Due: d.Doc.Due, Rest: rest})
		if step.Interest {
			r.Interest += dunning.Interest(rest, d.Doc.Due, today, !p.Private)
		}
	}
	if step.Interest && !p.Private {
		r.Lump = dunning.LumpSum
	}
	v = ReminderView{Letter: r, Page: b.page(c, r.Read), Name: r.Name(), Text: r.Text(), Total: r.Total(), Partner: p.ID}
	for _, g := range c.sender() {
		v.Gaps = append(v.Gaps, b.gap(ctx, g))
	}
	who := ""
	if r.Buyer.Contact != "" {
		who = " " + r.Buyer.Contact
	}
	var numbers []string
	l, list := r.Lang, ""
	for i, o := range r.Owed {
		numbers = append(numbers, o.Number)
		list += text(fmt.Sprintf("Rechnung %s vom %s, fällig am %s: %s\n", o.Number, o.Date.Text("de"), o.Due.Text("de"), o.Rest.Text("de", "EUR")),
			fmt.Sprintf("Invoice %s of %s, due on %s: %s\n", o.Number, o.Date.Text("en"), o.Due.Text("en"), o.Rest.Text("en", "EUR"))).In(l)
		if at := b.linkAt(c, docs[i]); at != "" {
			list += at + "\n"
		}
	}
	v.Mail = Mail{To: in.To, Subject: fmt.Sprintf("%s: %s %s", v.Name, paper.NameOf(sales.Invoice, "", l), strings.Join(numbers, ", "))}
	if v.Mail.To == "" {
		if v.Mail.To = docs[0].SentTo; v.Mail.To == "" {
			v.Mail.To = p.Party.Email
		}
	}
	v.Mail.Text = text("Guten Tag", "Hello").In(l) + who + ",\n\n" + v.Text + "\n\n" + list + "\n" +
		text(fmt.Sprintf("Offen sind %s. Bitte überweisen Sie den Betrag bis zum %s, die Einzelheiten stehen im Anhang.", v.Total.Text("de", "EUR"), r.Until.Text("de")),
			fmt.Sprintf("%s is open. Please transfer it by %s, the attached letter has the details.", v.Total.Text("en", "EUR"), r.Until.Text("en"))).In(l) + "\n\n" + b.goodbye(c, l)
	v.Mail.Subject, v.Mail.Text = cmp.Or(strings.TrimSpace(in.Subject), v.Mail.Subject), cmp.Or(strings.TrimSpace(in.Mail), v.Mail.Text)
	return v, docs, nil
}

func (b *Books) remind(ctx context.Context, in remindIn) (ReminderView, error) {
	b.once.Lock()
	defer b.once.Unlock()
	v, docs, err := b.reminder(ctx, in)
	if err != nil {
		return v, err
	}
	if err := b.asSeen(ctx, "sendReminder", []string{ref("document", docs[0].ID)}, in.Documents...); err != nil {
		return v, err
	}
	for _, d := range docs {
		n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM reminder WHERE document=? AND day=?`, d.ID, v.Letter.Date.String())
		if err != nil {
			return v, err
		}
		if n > 0 {
			return v, fault.New(409, "reminded-today",
				fmt.Sprintf("%s ist heute schon erinnert worden. | Zwei Schreiben zur selben Rechnung an einem Tag sehen nach einem Versehen aus. | Ab morgen geht das nächste.", v.Letter.Buyer.Name),
				fmt.Sprintf("%s was reminded today already. | Two letters about the same invoice on one day look like a mistake. | The next one can go from tomorrow on.", v.Letter.Buyer.Name))
		}
	}
	c, err := b.company(ctx)
	if err != nil {
		return v, err
	}
	if err := b.canRemind(c, v); err != nil {
		return v, err
	}
	for _, d := range docs {
		if v.Mail.Text, err = b.linked(ctx, c, d, v.Mail.Text); err != nil {
			return v, err
		}
	}
	pdf, err := v.Letter.Letter(b.look(ctx, c))
	if err != nil {
		return v, err
	}
	f, err := b.keep(ctx, v.Name+" "+v.Letter.Owed[0].Number+".pdf", pdf)
	if err != nil {
		return v, err
	}
	about := Sent{Kind: mailReminder, Ref: ref("document", docs[0].ID), Name: v.Letter.Buyer.Contact}
	for _, d := range docs[1:] {
		about.Also = append(about.Also, ref("document", d.ID))
	}
	ctx = firm(ctx)
	if err := b.mail(ctx, about, v.Mail, f.ID, docs[0].PDF); err != nil {
		return v, unsent(v.Name, v.Name, err)
	}
	v.Sent = true
	store.Note(ctx, ref("document", docs[0].ID), v.Name+", "+v.Letter.Buyer.Name)
	return v, b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		if err := b.agreed(ctx, docs[0].Partner); err != nil {
			return err
		}
		if p, err := b.partner(ctx, docs[0].Partner); err != nil {
			return err
		} else if err := b.firstAddress(ctx, p, v.Mail.To); err != nil {
			return err
		}
		for _, d := range docs {
			n, err := store.One[int](ctx, b.DB, `SELECT count(*)+1 FROM reminder WHERE document=?`, d.ID)
			if err != nil {
				return err
			}
			if _, err := b.DB.Insert(ctx, "reminder", store.Set{"document": d.ID, "level": n, "day": v.Letter.Date.String(), "until": v.Letter.Until.String(), "extra": v.Letter.Interest + v.Letter.Lump + v.Letter.Fee, "file": f.ID, "at": b.stamp()}); err != nil {
				return err
			}
			if err := b.drop(ctx, ref("document", d.ID)); err != nil {
				return err
			}
		}
		return nil
	})
}

// chase looks every day whom to remind. It never does so blindly: without a recent statement
// someone may have paid long ago, and then it asks for the statement first.
func (b *Books) chase(ctx context.Context) error {
	c, err := b.company(ctx)
	if err != nil {
		return err
	}
	today := b.Today()
	l, err := store.All[Document](ctx, b.DB, documentCols+`WHERE kind='invoice' AND state='open' AND due<? AND (wait_until='' OR wait_until<=?) ORDER BY partner, due`, today.String(), today.String())
	if err != nil || len(l) == 0 {
		return err
	}
	steps := make([]dunning.Step, len(c.Reminders))
	for i, s := range c.Reminders {
		steps[i] = dunning.Step(s)
	}
	type group struct {
		docs  []Document
		level int
	}
	var groups []*group
	by := map[int64]*group{}
	maybe, err := b.maybePaid(ctx)
	if err != nil {
		return err
	}
	talking, lost, err := b.talking(ctx)
	if err != nil {
		return err
	}
	for _, d := range l {
		if maybe[ref("document", d.ID)] {
			continue // money came in that could be theirs: that question comes first
		}
		if talking[ref("document", d.ID)] {
			continue // they never got it, or they wrote and it is our turn: a reminder would be rude
		}
		days, err := store.All[string](ctx, b.DB, `SELECT day FROM reminder WHERE document=? ORDER BY day`, d.ID)
		if err != nil {
			return err
		}
		var sentDays []sales.Day
		for _, s := range days {
			x, _ := sales.ParseDay(s)
			sentDays = append(sentDays, x)
		}
		n, ok := dunning.Next(steps, d.Doc.Due, sentDays, today)
		if !ok {
			if len(sentDays) >= len(steps) && len(steps) > 0 && sentDays[len(sentDays)-1].Plus(steps[len(steps)-1].Days).Until(today) > 0 {
				if err := b.stuck(ctx, d); err != nil {
					return err
				}
			}
			continue
		}
		g := by[d.Partner]
		if g == nil {
			g = &group{}
			by[d.Partner] = g
			groups = append(groups, g)
		}
		g.docs, g.level = append(g.docs, d), max(g.level, n)
	}
	if len(groups) == 0 || len(c.sender()) > 0 { // the first page asks for what is missing about us
		return nil
	}
	if stale, day, err := b.stale(ctx, 4); err != nil {
		return err
	} else if stale {
		return b.wantStatement(ctx, day)
	}
	for _, g := range groups {
		in := remindIn{Level: g.level}
		var rest amount.Cents
		for _, d := range g.docs {
			in.Documents = append(in.Documents, d.ID)
			rest += d.Gross - d.Paid
		}
		v, _, err := b.reminder(ctx, in)
		if err != nil {
			slog.Error("reminder", "document", in.Documents[0], "error", err) // the other customers are reminded all the same
			continue
		}
		if c.Alone.Reminders && g.level == 1 && v.Mail.To != "" && b.mayAlone(ctx, g.docs[0].Partner) && !slices.ContainsFunc(g.docs, func(d Document) bool { return d.Brought || lost[ref("document", d.ID)] }) { // of one from the program before nobody here knows whether it was asked for already
			ctx := store.Begin(ctx, &store.Act{Op: "sendReminder", Title: text("An Zahlung erinnert", "Reminded about a payment"), Lasting: "Die Erinnerung ist beim Kunden."})
			if _, err := b.remind(ctx, in); err == nil {
				continue
			} else if !undeliverable(err) {
				return err // the mail server is away: all of them wait for it
			}
		}
		late := g.docs[0].Doc.Due.Until(today)
		name := v.Letter.Buyer.Name
		many := len(g.docs) > 1
		one := func(de, en, des, ens string) (string, string) {
			if many {
				return des, ens
			}
			return de, en
		}
		noMail := words.T{}
		if v.Mail.To == "" {
			noMail = text(" Wohin sie gehen soll, musst du mir sagen: Eine Mailadresse habe ich dort nicht.", " You have to tell me where it should go: I have no mail address there.")
		}
		wde, wen := one(fmt.Sprintf("Die Rechnung %s ist seit %d Tagen fällig.", g.docs[0].Number, late), fmt.Sprintf("Invoice %s is %d days overdue.", g.docs[0].Number, late),
			fmt.Sprintf("%d Rechnungen sind fällig, die älteste seit %d Tagen.", len(g.docs), late), fmt.Sprintf("%d invoices are due, the oldest for %d days.", len(g.docs), late))
		if err := b.propose(ctx, desk.Proposal{Op: "sendReminder", Kind: "reminder", Ref: ref("document", g.docs[0].ID), Rank: 50 + g.level}, in,
			v.title(),
			text(wde+noMail.De, wen+noMail.En), text("Das Geld fehlt weiter, und mit der Zeit wird es schwerer, es zu bekommen.", "The money stays away, and with time it gets harder to get.")); err != nil {
			return err
		}
	}
	return nil
}

// chaseSoon looks whom to remind once it is settled what is here now: someone may take it back at once.
func (b *Books) chaseSoon(ctx context.Context) {
	if err := b.Jobs.Add(ctx, "late", "all", struct{}{}, b.Now().Add(20*time.Second)); err != nil {
		slog.Error("remind", "error", err)
	}
}

// maybePaid are the papers a movement could belong to that nobody has decided on.
func (b *Books) maybePaid(ctx context.Context) (map[string]bool, error) {
	l, err := store.All[string](ctx, b.DB, `SELECT p.value->>'$.id' FROM entry e, json_each(e.hint,'$.parts') p WHERE e.state='open' AND e.hint<>''`)
	out := map[string]bool{}
	for _, r := range l {
		out[r] = true
	}
	return out, err
}

// stuck: all letters are out and nothing came. A person decides what is next.
func (b *Books) stuck(ctx context.Context, d Document) error {
	return b.propose(ctx, desk.Proposal{Op: "writeOff", Kind: "stuck", Ref: ref("document", d.ID), Rank: 45}, documentID{d.ID},
		text(b.nameIn(d, "de")+" wird wohl nicht bezahlt. Aufgeben?", b.nameIn(d, "en")+" will probably not be paid. Give up on it?"),
		text("Alle Erinnerungen sind verschickt, es kam nichts. Ein Anruf hilft oft, sonst ein Mahnbescheid vom Gericht (online-mahnantrag.de). Aufgeben holt wenigstens die Steuer zurück.", "All reminders are out and nothing came. A call often helps, otherwise an order from the court (online-mahnantrag.de). Giving up at least brings the tax back."),
		text("Sie bleibt als offen stehen.", "It stays open."))
}

// stale says whether what we know about the account is older than so many days, and from when it is.
func (b *Books) stale(ctx context.Context, days int) (bool, string, error) {
	l, err := b.accounts(ctx)
	if err != nil || len(l) == 0 {
		return false, "", err // nobody uses statements here
	}
	day := ""
	for _, a := range l {
		day = max(day, a.BalanceDay)
	}
	d, err := sales.ParseDay(day)
	if err != nil || d.IsZero() {
		return true, "", nil //nolint:nilerr // no day is old enough
	}
	return d.Until(b.Today()) > days, day, nil
}

func (b *Books) wantStatement(ctx context.Context, day string) error {
	d, _ := sales.ParseDay(day)
	last := text("Mein letzter ist vom "+d.Long("de")+". ", "My last one is of "+d.Text("en")+". ")
	if d.IsZero() {
		last = words.T{}
	}
	// A no is one for this month: without the account nobody would ever be reminded again.
	return b.propose(ctx, desk.Proposal{Kind: "statement", Ref: "account", Rank: 70}, map[string]string{"month": b.Today().String()[:7]},
		text("Gib mir bitte den neuen Kontoauszug", "Please hand me the new bank statement"),
		text(last.De+"Einige Rechnungen sind fällig, vielleicht sind sie längst bezahlt. Ich möchte niemanden zu Unrecht erinnern.", last.En+"Some invoices are due, perhaps they are paid already. I do not want to remind anyone wrongly."),
		text("Ich erinnere so lange niemanden.", "I remind nobody until then."))
}

// reminded takes the open question about a paper off the stack once money came for it.
func (b *Books) reminded(ctx context.Context, paper string) error {
	if id, ok := refID(paper, "document"); ok {
		d, err := b.document(ctx, id)
		if err != nil {
			return err
		}
		if d.State == paid {
			return b.drop(ctx, paper)
		}
		return b.Desk.Drop(ctx, paper, "reminder")
	}
	return nil
}

func (v ReminderView) title() words.T {
	return text(v.Letter.NameIn("de")+" an "+v.Letter.Buyer.Name+" über "+v.Total.Text("de", "EUR"), v.Letter.NameIn("en")+" to "+v.Letter.Buyer.Name+" for "+v.Total.Text("en", "EUR"))
}

// canRemind says what keeps a reminder from going out.
func (b *Books) canRemind(c Company, v ReminderView) error {
	if g := c.sender(); len(g) > 0 {
		var de, en []string
		for _, x := range g {
			w := gapWords(x)
			de, en = append(de, w.De), append(en, w.En)
		}
		return fault.New(409, "not-ready", "Auf der Erinnerung steht noch nicht alles über euch. | "+strings.Join(de, " ")+" | Trag es in den Einstellungen ein, dann kann sie raus.",
			"The reminder does not say everything about you yet. | "+strings.Join(en, " ")+" | Enter it in the settings, then it can go out.").Then("updateCompany")
	}
	if v.Mail.To == "" {
		return noAddress(v.Letter.Buyer.Name)
	}
	return b.canMail()
}
