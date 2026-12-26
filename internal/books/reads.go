package books

import (
	"cmp"
	"context"
	"errors"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// What stands below a question. Whoever is asked in their assistant has no page in front of them, so this is
// all they see before their yes: what is on the paper, the mail word for word, and what they should know
// about a new account. And what is asked before the question: whether it would work at all.

// reads is the text below a question, in the language of whoever is asked. Where it cannot be written the
// title stands alone.
func reads[In any](b *Books, f func(ctx context.Context, in In, l string) (string, error)) op.Option[In] {
	return op.Reads(func(ctx context.Context, in In) string {
		s, err := f(ctx, in, b.lang(ctx))
		if err != nil {
			return ""
		}
		return s
	})
}

var errTakenBack = errors.New("taken back")

// rehearse carries a step out and takes it back again. What it says no to is heard before a person is asked
// for a yes. Only for steps that do nothing but write to the database.
func rehearse[In, O any](b *Books, f func(ctx context.Context, in In) (O, error)) op.Option[In] {
	return op.Try(func(ctx context.Context, in In) error {
		b.edits.Lock()
		defer b.edits.Unlock()
		err := b.DB.Do(who.As(ctx, who.Page), func(ctx context.Context, _ *store.Tx) error {
			return cmp.Or(second(f(ctx, in)), errTakenBack)
		})
		if errors.Is(err, errTakenBack) {
			return nil
		}
		return err
	})
}

func second[O any](_ O, err error) error { return err }

// inFull is a mail below a question, word for word.
func inFull(m Mail, l string) string {
	return text("Betreff: ", "Subject: ").In(l) + m.Subject + "\n\n" + m.Text
}

// linesRead are the lines that are read below a question; the paper itself has all of them.
const linesRead = 12

// onPaper is what a paper says, for whoever cannot see it: line by line, with the sum and the day.
func onPaper(d Document, l string) string {
	t := d.Doc.Totals()
	out := []string{text("Darauf steht:", "It says:").In(l)}
	for i, x := range d.Doc.Lines {
		if i == linesRead {
			n := len(d.Doc.Lines) - i
			out = append(out, text(counted(n, "• und noch eine Zeile", "• und noch %d Zeilen"), counted(n, "• and one more line", "• and %d more lines")).In(l))
			break
		}
		s := "• " + cmp.Or(x.Title, firstLine(x.Text)) + ": "
		if x.Qty != amount.One || x.Unit != "piece" && x.Unit != "flat" {
			s += amountOf(x, l) + " × " + x.Price.Text(l, "EUR") + " = "
		}
		s += x.Net().Text(l, "EUR")
		if x.Optional {
			s += text(" (auf Wunsch, zählt nicht mit)", " (on request, not counted)").In(l)
		}
		out = append(out, s)
	}
	sum := text("Zusammen "+t.Gross.Text(l, "EUR"), "Together "+t.Gross.Text(l, "EUR")).In(l)
	if t.Tax != 0 {
		sum += text(", darin "+t.Tax.Text(l, "EUR")+" Umsatzsteuer", ", "+t.Tax.Text(l, "EUR")+" of it VAT").In(l)
	}
	if t.Due != t.Gross {
		sum += text(". Noch zu zahlen: "+t.Due.Text(l, "EUR"), ". Left to pay: "+t.Due.Text(l, "EUR")).In(l)
	}
	switch {
	case d.Doc.Due.IsZero():
	case d.Kind == sales.Quote:
		sum += text(". Gültig bis "+d.Doc.Due.Text(l), ". Good until "+d.Doc.Due.Text(l)).In(l)
	case d.Kind == sales.Invoice && t.Due > 0:
		sum += text(". Zahlbar bis "+d.Doc.Due.Text(l), ". Due by "+d.Doc.Due.Text(l)).In(l)
	}
	return strings.Join(append(out, sum+"."), "\n")
}

// amountOf is the quantity of a line in words: 12 hours.
func amountOf(x sales.Line, l string) string {
	u := sales.UnitOf(x.Unit)
	unit := u.Many[l]
	if x.Qty == amount.One {
		unit = u.One[l]
	}
	return amount.Group(x.Qty.Decimal(), l) + " " + unit
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}

func (b *Books) readSend(ctx context.Context, in sendIn, l string) (string, error) {
	d, err := b.document(ctx, in.ID)
	if err != nil {
		return "", err
	}
	d, c, p, err := b.whole(ctx, d)
	if err != nil {
		return "", err
	}
	s := onPaper(d, l) + "\n\n" + inFull(b.mailWith(c, p, d, in), l)
	if d.Number == "" {
		s += "\n\n" + text("(An die Stelle von … kommt die Nummer.)", "(The number takes the place of …)").In(l)
	}
	return s + d.assumes(l) + d.Takes.reads(l), nil
}

// reads says what else happens with the yes to an invoice that takes the place of another one.
func (t *Takes) reads(l string) string {
	if t == nil {
		return ""
	}
	s := text("Die Rechnung "+t.Number+" wird damit storniert, denn diese tritt an ihre Stelle.", "This cancels invoice "+t.Number+", because this one takes its place.")
	if t.Along {
		s = text(s.De+" Die Stornorechnung geht in derselben Mail mit.", s.En+" The cancellation goes in the same mail.")
	}
	return "\n\n" + s.In(l)
}

func (b *Books) readIssue(ctx context.Context, in sendIn, l string) (string, error) {
	d, err := b.document(ctx, in.ID)
	if err == nil {
		d, _, _, err = b.whole(ctx, d)
	}
	return onPaper(d, l) + d.assumes(l) + d.Takes.reads(l), err
}

func (b *Books) readRemind(ctx context.Context, in remindIn, l string) (string, error) {
	v, _, err := b.reminder(ctx, in)
	return inFull(v.Mail, l), err
}

func (b *Books) readFollowUp(ctx context.Context, in sendIn, l string) (string, error) {
	_, m, err := b.followUp(ctx, in)
	return inFull(m, l), err
}

func (b *Books) readOrder(ctx context.Context, in sendIn, l string) (string, error) {
	d, _, c, m, err := b.order(ctx, in)
	if err != nil {
		return "", err
	}
	m.Text = b.linked(c, d, m.Text)
	return onPaper(d, l) + "\n\n" + inFull(m, l), nil
}

func (b *Books) readAgain(ctx context.Context, in againIn, l string) (string, error) {
	p, err := b.sent(ctx, in.ID)
	if err != nil {
		return "", err
	}
	said, err := b.alive(ctx, p)
	return inFull(Mail{Subject: p.Subject, Text: said}, l), err
}

func (b *Books) readReply(ctx context.Context, in answerIn, l string) (string, error) {
	_, _, m, err := b.answer(ctx, in)
	return inFull(m, l), err
}

func (b *Books) readHandOver(ctx context.Context, in handIn, l string) (string, error) {
	v, _, m, err := b.handing(ctx, in)
	if err != nil {
		return "", err
	}
	if in.Self {
		n := v.Missing
		if n == 0 {
			return "", nil
		}
		return text(counted(n, "Es fehlt noch ein Beleg.", "Es fehlen noch %d Belege."), counted(n, "One paper is still missing.", "%d papers are still missing.")).In(l), nil
	}
	return inFull(m, l), nil
}

// readCancel says what a cancellation does beside the paper itself.
func (b *Books) readCancel(ctx context.Context, in cancelIn, l string) (string, error) {
	d, err := b.document(ctx, in.ID)
	if err != nil {
		return "", err
	}
	came, err := b.came(ctx, d)
	if err != nil {
		return "", err
	}
	out := []string{text("Die Rechnung bleibt in den Büchern, eine Stornorechnung hebt sie auf.", "The invoice stays in the books, a cancellation takes it back.").In(l)}
	switch {
	case in.Again && came > 0:
		out = append(out, text("Ein neuer Entwurf mit demselben Inhalt entsteht. Was schon bezahlt ist, "+came.Text(l, "EUR")+", zählt für ihn.", "A new draft with the same content comes of it. What is paid already, "+came.Text(l, "EUR")+", counts for that one.").In(l))
	case in.Again:
		out = append(out, text("Ein neuer Entwurf mit demselben Inhalt entsteht.", "A new draft with the same content comes of it.").In(l))
	case came > 0:
		out = append(out, text(came.Text(l, "EUR")+" hat der Kunde schon bezahlt. Das Geld geht an ihn zurück.", "The customer has paid "+came.Text(l, "EUR")+" already. The money goes back to them.").In(l))
	}
	if d.SentTo == "" || in.Quiet {
		out = append(out, text("Der Kunde bekommt davon keine Mail.", "The customer gets no mail about it.").In(l))
	}
	return strings.Join(out, "\n"), nil
}

// beCareful is what to do before money goes to another account than before.
var beCareful = text("Gefälschte Rechnungen mit einem anderen Konto sind ein häufiger Betrug. Hat dir der Lieferant dieses Konto selbst genannt? Wenn nicht, ruf dort kurz an, aber nicht unter der Nummer von der Rechnung oder der Mail.",
	"Forged bills with another account are a common fraud. Did the supplier give you this account themself? If not, give them a short call, but not at the number on the bill or in the mail.")

func soFar(p Partner, l string) string {
	if len(p.IBANs) == 0 {
		return ""
	}
	return text("Bisher: "+spaced(p.IBANs[0]), "Until now: "+spaced(p.IBANs[0])).In(l) + "\n"
}

func (b *Books) readAccount(ctx context.Context, in accountChange, l string) (string, error) {
	p, err := b.partner(ctx, in.ID)
	return soFar(p, l) + beCareful.In(l), err
}

func (b *Books) readChoice(ctx context.Context, in chooseIn, l string) (string, error) {
	var out []string
	for i, id := range in.Bills {
		pays, err := b.payables(ctx, id)
		if err != nil || len(pays) == 0 {
			return "", err
		}
		x := pays[0]
		if i == 0 && x.Accounts != nil {
			out = append(out, text("Auf der Rechnung: "+spaced(x.Accounts.Bill), "On the bill: "+spaced(x.Accounts.Bill)).In(l), text("Beim Kontakt: "+spaced(x.Accounts.Contact), "With the contact: "+spaced(x.Accounts.Contact)).In(l))
			if since, err := sales.ParseDay(x.Accounts.Since); x.Accounts.Best != "" && err == nil {
				out = append(out, text("Das beim Kontakt hat zuletzt jemand von euch bestätigt, am "+since.Text(l)+".", "One of you confirmed the contact's last, on "+since.Text(l)+".").In(l))
			}
			if spelled(in.IBAN) == spaced(x.Accounts.Bill) {
				out = append(out, beCareful.In(l))
			}
		}
	}
	if in.prepares() {
		out = append(out, text("Die Überweisung liegt danach bereit. Geld bewegt sich erst, wenn du sie bei der Bank ausführst.", "The transfer is ready afterwards. No money moves before you carry it out at the bank.").In(l))
	}
	return strings.Join(out, "\n"), nil
}

// readBill is everything that is odd about a bill.
func (e Expense) readBill(l string) string {
	var out []string
	for _, f := range e.Findings {
		if f.Stop && !f.Fine {
			out = append(out, findingWords(f.Finding).In(l))
		}
	}
	return strings.Join(out, "\n")
}

func (b *Books) readMerge(ctx context.Context, in merge2, l string) (string, error) {
	var both []string
	for _, id := range []int64{in.Keep, in.Gone} {
		p, err := b.partner(ctx, id)
		if err != nil {
			return "", err
		}
		s := []string{p.Name}
		for _, x := range []string{p.Party.Street, strings.TrimSpace(p.Party.Zip + " " + p.Party.City), p.Party.Email, p.Party.VatID} {
			if x != "" {
				s = append(s, x)
			}
		}
		if len(p.IBANs) > 0 {
			s = append(s, spaced(p.IBANs[0]))
		}
		both = append(both, strings.Join(s, ", "))
	}
	return text("Bleibt: "+both[0]+"\nGeht darin auf: "+both[1], "Stays: "+both[0]+"\nGoes into it: "+both[1]).In(l), nil
}

// readCompany shows words that customers will read, where they are what changes.
func (b *Books) readCompany(ctx context.Context, in companyChange, l string) (string, error) {
	old, err := b.settings(ctx)
	if err != nil {
		return "", err
	}
	n, err := in.Change.On(old)
	if err != nil {
		return "", err
	}
	next, err := b.numbered(ctx, old.Numbers, n.Numbers, l)
	if err != nil {
		return "", err
	}
	var out []string
	add := func(when bool, head words.T, said string) {
		if when && strings.TrimSpace(said) != "" {
			out = append(out, head.In(l)+"\n"+said)
		}
	}
	add(n.Greeting != old.Greeting, text("Unter den Mails steht künftig:", "Mails end with this from now on:"), n.Greeting)
	add(n.Numbers != old.Numbers, text("So geht es mit den Nummern weiter:", "This is how the numbers go on:"), next)
	add(n.Online.Withdrawal != old.Online.Withdrawal, text("Zum Widerrufsrecht lesen Kunden künftig:", "About the right of withdrawal customers read from now on:"), n.Online.Withdrawal)
	return strings.Join(out, "\n\n"), nil
}

// numbered says for each pattern that changes which number comes next, and which one came next so far.
func (b *Books) numbered(ctx context.Context, old, n Numbers, l string) (string, error) {
	var out []string
	for _, k := range []struct {
		kind string
		what words.T
	}{{"invoice", text("Rechnung", "Invoice")}, {"quote", text("Angebot", "Quote")}, {"project", text("Projekt", "Project")}} {
		if old.of(k.kind) == n.of(k.kind) {
			continue
		}
		var next [2]string
		for i, p := range []string{n.of(k.kind), old.of(k.kind)} {
			name, write := counterOf(p, k.kind, b.Today())
			last, err := b.last(ctx, name)
			if err != nil {
				return "", err
			}
			next[i] = write(last + 1)
		}
		out = append(out, k.what.In(l)+": "+next[0]+text(", bisher wäre es ", ", so far it would be ").In(l)+next[1])
	}
	return strings.Join(out, "\n"), nil
}
