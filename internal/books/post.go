package books

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/jobs"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// Everything the office mails goes through here. It goes out in the company's name, answers reach the
// company, and each mail is kept as it was sent: so one that comes back is noticed, and what a customer
// answers finds its paper (answers.go).

// What a mail is about.
const (
	mailPaper    = "paper"    // a quote, an invoice or a cancellation
	mailReminder = "reminder" // about an invoice that is overdue
	mailAsk      = "ask"      // about a quote that went quiet
	mailOrder    = "order"    // the confirmation of an order
	mailAnswer   = "answer"   // to a question
	mailReceived = "received" // a customer's yes, or their withdrawal, has arrived
	mailMonth    = "month"    // to the tax advisor
)

// Sent is a mail as it went out.
type Sent struct {
	ID      int64   `json:"id"`
	Ref     string  `json:"-" db:"ref"`
	Kind    string  `json:"kind" jsonschema:"paper, reminder, ask: a question about a quiet quote, order: its confirmation, answer: to a question, received: a yes or a withdrawal arrived"`
	Name    string  `json:"-" db:"name"`
	To      string  `json:"to" db:"sent_to"`
	Subject string  `json:"subject"`
	Text    string  `json:"text"`
	Files   []int64 `json:"-" db:"files,json"`
	At      string  `json:"at"`
	Back    string  `json:"back,omitempty" jsonschema:"it did not arrive. gone: there is no such address; full: their mailbox is full; refused: their server did not take it"`
	Tries   int     `json:"-" db:"tries"`
	Again   bool    `json:"again,omitempty" jsonschema:"it came back and was sent once more"`
	// Soon says that nobody has to do anything about it yet.
	Soon bool `json:"soon,omitempty" db:"-" jsonschema:"their mailbox was full, and it goes out once more by itself the next day"`
	// Answers is the Message-ID of the customer's mail this one answers.
	Answers string `json:"-" db:"-"`
}

const sentCols = `SELECT id, ref, kind, name, sent_to, subject, text, files, at, back, tries, again FROM post `

// backOf is, in a query, why the last mail about a document did not arrive.
const backOf = `coalesce((SELECT o.back FROM post o WHERE o.ref='document/'||document.id ORDER BY o.id DESC LIMIT 1),'') AS back`

// mail sends a mail in the company's name and keeps it as it went out. Kind, Ref and Name of about say
// what it is about and to whom; the rest is the mail itself.
func (b *Books) mail(ctx context.Context, about Sent, m Mail, attach ...int64) error {
	c, err := b.company(ctx)
	if err != nil {
		return err
	}
	from, answers := b.sender(ctx, c)
	out := mail.Out{ID: mail.NewID(from.Address), To: []mail.Who{{Name: about.Name, Address: m.To}}, ReplyTo: answers, Subject: m.Subject, Text: m.Text, InReplyTo: about.Answers, Auto: about.Kind == mailReceived}
	if about.Answers != "" {
		out.References = []string{about.Answers}
	}
	files := []int64{}
	for _, id := range attach {
		if id == 0 {
			continue
		}
		f, raw, err := b.Files.Read(ctx, id)
		if err != nil {
			return err
		}
		files = append(files, id)
		out.Files = append(out.Files, mail.Attachment{Name: f.Name, Mime: f.Mime, Data: raw})
	}
	if err := b.Post(ctx, from, out); err != nil {
		return err
	}
	// It is on its way: whatever goes wrong from here on must not look as if it were not.
	if _, err := b.DB.Insert(ctx, "post", store.Set{"mail": out.ID, "ref": about.Ref, "kind": about.Kind, "name": about.Name, "sent_to": strings.ToLower(m.To), "subject": m.Subject, "text": m.Text,
		"files": files, "tries": max(1, about.Tries), "at": b.stamp()}); err != nil {
		slog.Warn("a mail went out and was not kept", "about", about.Ref, "error", err)
	}
	if err := b.Desk.Drop(ctx, about.Ref, "returned"); err != nil {
		slog.Warn("returned", "error", err)
	}
	return nil
}

// sender is whose name stands on a mail, and where answers go. The app has an address of its own that
// takes no mail, so answers go to the company's; where the app may write as that one, it does.
func (b *Books) sender(ctx context.Context, c Company) (from mail.Who, answers []mail.Who) {
	from = mail.Who{Name: c.Seller.Name, Address: "erp@localhost"}
	if b.Cell.Post != nil {
		from.Address = b.Cell.Post.Address
	}
	ours := strings.ToLower(strings.TrimSpace(cmp.Or(c.Seller.Email, who.From(ctx).Email)))
	if ours == "" {
		return from, nil
	}
	if n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM x_mailbox WHERE address=? AND writes`, ours); err == nil && n > 0 {
		from.Address = ours
		return from, nil
	}
	return from, []mail.Who{{Name: c.Seller.Name, Address: ours}}
}

// post hands a mail to the mail server. When we may no longer write as the company's address, it goes
// out from the app's own, and answers go to the company's all the same.
func (b *Books) post(ctx context.Context, from mail.Who, m mail.Out) error {
	if b.Cell.Post == nil {
		return b.Cell.Mail(ctx, m) // says what is missing
	}
	if !strings.EqualFold(from.Address, b.Cell.Post.Address) {
		box, err := b.Cell.SharedBox(from.Address, from.Name)
		if err != nil {
			return err
		}
		raw, err := box.Send(ctx, m)
		if err == nil {
			if err := box.File(ctx, raw, m.ID); err != nil { // it lies with what people wrote from there
				slog.Warn("sent mail", "address", from.Address, "error", err)
			}
			return nil
		}
		if fault.Of(err).Code != "mail-refused" {
			return err
		}
		slog.Warn("not sent as the company", "address", from.Address, "error", err)
		m.ReplyTo = []mail.Who{from}
	}
	own := *b.Cell.Post
	own.Name = from.Name
	_, err := own.Send(ctx, m)
	return err
}

// A mailbox that is full may have room the next day. After so many times a person hears of it.
const fullTries, fullWait = 3, 24 * time.Hour

func (b *Books) postOps() {
	jobs.Handle(b.Jobs, "once-more", 1, 5, b.onceMore)
	op.Add(b.R, op.Op{Name: "sendAgain", Kind: op.Reach, Lasting: "Die Mail ist unterwegs.", Title: text("Mail noch einmal verschickt", "Sent a mail again"),
		About: "Sends a mail that did not arrive once more, word for word: a paper, a reminder, or a month for the tax advisor. With another address it goes there, and the customer keeps the new one instead of the wrong one. getDocument lists the mails and why one came back."},
		b.sendAgain, op.Card(func(ctx context.Context, in againIn) (string, string) {
			p, err := b.sent(ctx, in.ID)
			if err != nil {
				return "", ""
			}
			return text("Noch einmal an "+cmp.Or(in.To, p.To)+" schicken", "Send it again to "+cmp.Or(in.To, p.To)).In(b.Lang()), p.Ref
		}))
}

type againIn struct {
	ID int64  `json:"id" jsonschema:"the mail, from getDocument's mails"`
	To string `json:"to,omitempty" jsonschema:"the right address; left out: the one the customer has now, or the same as before"`
}

func (b *Books) sent(ctx context.Context, id int64) (Sent, error) {
	p, err := store.One[Sent](ctx, b.DB, sentCols+`WHERE id=?`, id)
	if err != nil {
		return p, fault.Missing("Diese Mail", "This mail").With(err)
	}
	return p, nil
}

// newer says whether something went out about the same thing since: then a mail that came back is history.
func (b *Books) newer(ctx context.Context, p Sent) (bool, error) {
	n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM post WHERE ref=? AND kind=? AND id>? AND at>?`, p.Ref, p.Kind, p.ID, p.At)
	return n > 0, err
}

// onceMore sends a mail to a mailbox that was full the day before.
func (b *Books) onceMore(ctx context.Context, in documentID) error {
	b.once.Lock()
	defer b.once.Unlock()
	p, err := b.sent(ctx, in.ID)
	if err != nil || p.Again {
		return err
	}
	if newer, err := b.newer(ctx, p); err != nil || newer {
		return err
	}
	p.Tries++
	return b.repeat(store.Begin(ctx, &store.Act{Op: "sendAgain", Title: text("Mail noch einmal verschickt", "Sent a mail again"), Lasting: "Die Mail ist unterwegs."}), []Sent{p}, p.To)
}

// talking are the papers nobody is asked or reminded about just now: the mail with it did not arrive, or
// the customer wrote and it is our turn.
func (b *Books) talking(ctx context.Context) (map[string]bool, error) {
	l, err := store.All[string](ctx, b.DB, `SELECT ref FROM proposal WHERE kind IN ('returned','pays') AND state IN ('open','later','failed')
		UNION SELECT ref FROM post WHERE back='full' AND tries<? AND NOT again
		UNION SELECT 'document/'||r.document FROM proposal p JOIN reply r ON p.ref='reply/'||r.id WHERE p.state IN ('open','later','failed')
		UNION SELECT 'document/'||r.document FROM reply r WHERE r.kind='mail' AND r.means='' AND r.answered_at='' AND NOT EXISTS (SELECT 1 FROM proposal p WHERE p.ref='reply/'||r.id)`, fullTries)
	out := map[string]bool{}
	for _, r := range l {
		out[r] = true
	}
	return out, err
}

// sendAgain is a person's way out of a mail that came back.
func (b *Books) sendAgain(ctx context.Context, in againIn) (Sent, error) {
	b.once.Lock()
	defer b.once.Unlock()
	p, err := b.sent(ctx, in.ID)
	if err != nil {
		return p, err
	}
	if p.Again {
		return p, fault.New(409, "sent-already", "Diese Mail ging schon noch einmal hinaus. | | Du musst nichts weiter tun.", "This mail went out once more already. | | There is nothing left to do.")
	}
	if err := b.canMail(); err != nil {
		return p, err
	}
	to := strings.ToLower(strings.TrimSpace(in.To))
	var customer Partner
	if id, ok := refID(p.Ref, "document"); ok {
		d, err := b.document(ctx, id)
		if err != nil {
			return p, err
		}
		if d.Partner != 0 {
			if customer, err = b.partner(ctx, d.Partner); err != nil {
				return p, err
			}
		}
		if to == "" {
			to = strings.ToLower(cmp.Or(customer.Party.Email, p.To))
		}
	} else { // a month goes to the tax advisor and nowhere else
		c, err := b.company(ctx)
		if err != nil {
			return p, err
		}
		to = strings.ToLower(c.Advisor.Email)
	}
	if !address(to) {
		return p, fault.Bad("Das ist keine Mailadresse. | | Prüf sie bitte noch einmal.", "This is not a mail address. | | Please check it once more.")
	}
	if p.Back == "gone" && to == p.To {
		return p, fault.New(409, "same-address", "Dort kommt sie wieder nicht an. | Die Adresse "+to+" gibt es nicht. | Trag eine andere ein.", "It will not arrive there either. | There is no address "+to+". | Enter another one.").Then("savePartner")
	}
	all := []Sent{p}
	if p.Kind == mailMonth { // a big month goes in several mails, and none of them arrived
		if all, err = store.All[Sent](ctx, b.DB, sentCols+`WHERE ref=? AND kind=? AND sent_to=? AND NOT again ORDER BY id`, p.Ref, p.Kind, p.To); err != nil {
			return p, err
		}
	}
	for i := range all {
		all[i].Tries = 1
	}
	if err := b.repeat(ctx, all, to); err != nil {
		return p, err
	}
	if customer.ID != 0 && to != p.To && (customer.Party.Email == "" || strings.EqualFold(customer.Party.Email, p.To)) {
		info := customer.info()
		info.Party.Email = to
		if _, err := b.savePartner(ctx, customer.ID, info); err != nil {
			return p, err
		}
	}
	return store.One[Sent](ctx, b.DB, sentCols+`WHERE ref=? AND kind=? ORDER BY id DESC LIMIT 1`, p.Ref, p.Kind)
}

// repeat sends mails once more, word for word.
func (b *Books) repeat(ctx context.Context, l []Sent, to string) error {
	for _, p := range l {
		name := p.Name
		if to != p.To {
			name = "" // it may be somebody else
		}
		if err := b.mail(ctx, Sent{Ref: p.Ref, Kind: p.Kind, Name: name, Tries: p.Tries}, Mail{To: to, Subject: p.Subject, Text: p.Text}, p.Files...); err != nil {
			return unsent("Die Mail", "The mail", err)
		}
		if err := b.DB.Update(ctx, "post", p.ID, store.Set{"again": true}); err != nil {
			return err
		}
		id, ok := refID(p.Ref, "document")
		if !ok {
			store.Note(ctx, p.Ref, p.Subject)
			continue
		}
		d, err := b.document(ctx, id)
		if err != nil {
			return err
		}
		store.Note(ctx, p.Ref, b.nameOf(d))
		s := store.Set{}
		if strings.EqualFold(d.SentTo, p.To) {
			s["sent_to"] = to
		}
		if p.Kind == mailPaper {
			s["sent_at"] = b.stamp()
		}
		if len(s) > 0 {
			if err := b.DB.Update(ctx, "document", id, s); err != nil {
				return err
			}
		}
	}
	return nil
}

// cameBack hears from a mail server that a mail of ours did not arrive.
func (b *Books) cameBack(ctx context.Context, r mail.Returned) error {
	if len(r.To) == 0 {
		return nil // only late: the server goes on trying
	}
	for _, id := range r.IDs {
		l, err := store.All[Sent](ctx, b.DB, sentCols+`WHERE mail=? AND back=''`, id)
		if err != nil {
			return err
		}
		if len(l) == 0 {
			continue // not ours, or known
		}
		p := l[0]
		ctx := store.Begin(ctx, &store.Act{Op: "cameBack", Title: text("Eine Mail kam nicht an", "A mail did not arrive")})
		err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
			p.Back = cmp.Or(r.Why, "refused")
			if err := b.DB.Update(ctx, "post", p.ID, store.Set{"back": p.Back}); err != nil {
				return err
			}
			if newer, err := b.newer(ctx, p); err != nil || newer {
				return err
			}
			return b.sayBack(ctx, p)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// sayBack decides what follows from a mail that did not arrive: wait a day, or ask a person.
func (b *Books) sayBack(ctx context.Context, p Sent) error {
	what, without := text("Die Unterlagen für "+monthName(strings.TrimPrefix(p.Ref, "month/"), "de"), "The papers for "+monthName(strings.TrimPrefix(p.Ref, "month/"), "en")), text("Die Steuerberatung hat den Monat dann nicht.", "The tax advisor does not have the month then.")
	whom := text("eurer Steuerberatung", "your tax advisor")
	if id, ok := refID(p.Ref, "document"); ok {
		d, err := b.document(ctx, id)
		if err != nil {
			return err
		}
		store.Note(ctx, p.Ref, b.nameOf(d))
		if over := d.State == paid || d.State == cancelled || d.State == merged || d.State == lost; over && (p.Kind == mailPaper || p.Kind == mailReminder) {
			return nil // it no longer matters
		}
		name := func(l string) string { return paper.NameOf(d.Kind, d.Step, l) + " " + d.Number }
		whom = text(d.Doc.Buyer.Name, d.Doc.Buyer.Name)
		switch p.Kind {
		case mailPaper:
			what, without = text(name("de"), name("en")), text("Ich erinnere so lange nicht an die Zahlung, denn der Kunde weiß nichts davon.", "I send no reminder until then, because the customer does not know about it.")
			if d.Kind != "invoice" {
				without = text("Der Kunde hat es dann nicht.", "The customer does not have it then.")
			}
		case mailReminder:
			what, without = text("Die Erinnerung an "+name("de"), "The reminder about "+strings.ToLower(name("en"))), text("Der Kunde weiß dann nicht, dass noch etwas offen ist.", "The customer does not know then that something is open.")
		case mailAsk:
			what, without = text("Die Nachfrage zu "+name("de"), "The question about "+strings.ToLower(name("en"))), text("Es bleibt dann still.", "It stays quiet then.")
		case mailOrder:
			what, without = text("Die Bestätigung zu "+name("de"), "The confirmation of "+strings.ToLower(name("en"))), text("Der Kunde hat sie dann nicht.", "The customer does not have it then.")
		default:
			what, without = text("Die Antwort zu "+name("de"), "The answer about "+strings.ToLower(name("en"))), text("Der Kunde wartet dann weiter.", "The customer goes on waiting then.")
		}
	} else {
		store.Note(ctx, p.Ref, p.Subject)
	}
	var why words.T
	switch p.Back {
	case "gone":
		why = text("Die Adresse "+p.To+" gibt es nicht. Oft ist es ein Tippfehler, oder jemand arbeitet dort nicht mehr.", "There is no address "+p.To+". Often it is a typo, or somebody no longer works there.")
	case "full":
		if p.Tries < fullTries {
			return b.Jobs.Add(ctx, "once-more", itoa(int(p.ID)), documentID{p.ID}, time.Now().Add(fullWait))
		}
		why = text(fmt.Sprintf("Das Postfach %s ist voll. Ich habe es %d Tage lang jeden Tag versucht.", p.To, fullTries), fmt.Sprintf("The mailbox %s is full. I tried every day for %d days.", p.To, fullTries))
	default:
		why = text("Der Mailserver von "+p.To+" hat sie abgelehnt. Vielleicht passt eine andere Adresse, sonst hilft ein Anruf.", "The mail server of "+p.To+" did not take it. Perhaps another address works, otherwise a call helps.")
	}
	return b.propose(ctx, desk.Proposal{Op: "sendAgain", Kind: "returned", Ref: p.Ref, Rank: 92}, againIn{ID: p.ID}, text(what.De+" kam bei "+whom.De+" nicht an", what.En+" did not reach "+whom.En), why, without)
}
