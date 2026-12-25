package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/jobs"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// Everybody may ask what is kept about them, get a copy of it, and have deleted what nobody needs any more
// (GDPR, articles 15, 17 and 20). An app says once what it has about somebody, in parts (App.Person). From
// that come the copy (copy.go), the look at what would go, the deleting itself, and the answer they get.

// Somebody is all an app has about one person.
type Somebody struct {
	Name string
	// Mail is where an answer reaches them, Lang the language they read; empty: the company's.
	Mail, Lang string
	// Told: they have their answer already, such as in the reply to their own mail. Then there is no letter.
	Told bool
	// Du: one of the company's own, who is called by their first name.
	Du bool
	// Words name them too: other addresses, an old name. The talks with the agent, the cards and the log lose
	// what holds one of them, the name or the mail. A name of one word means others as well: it counts only in here.
	Words []string
	// Refs are things that go with them, beside the one they were asked for by.
	Refs []string
	// Parts are all there is, in the order people read it.
	Parts []Part
	// First is what is better done before they are deleted.
	First []words.T
	// Stop says why they cannot be deleted now, such as somebody who works here. A copy they get all the same.
	Stop error
	// Strip takes them out of what stays: the phone number of a customer whose invoices the law wants, their
	// name in a note about their company. It runs before the parts go, in the same transaction, and the log
	// forgets what it took.
	Strip func(ctx context.Context) error
	// What the law wants said along with a copy: what it is for, where it came from, who sees it, and how long
	// it stays where a part does not say so.
	For, From, Seen, Long words.T
}

// Part is something an app has about somebody: how to reach them, their messages, their invoices.
type Part struct {
	What words.T
	// Count is how many, where a number says something.
	Count int
	// Rows, by table, and Files are what is deleted with it. A file others need too is not in here.
	Rows  map[string][]int64
	Files []int64
	// Papers are files the app writes when they are asked for, such as a contract as a PDF. They go along in the copy.
	Papers []Paper
	// Head and Lines are the part as people read it in their copy. A cell is a text, a words.T, or what a
	// table.Sheet takes. Without them the rows go along as they are in the database.
	Head  []words.T
	Lines func(ctx context.Context) ([][]any, error)
	// Why says what makes it stay, with the law that wants it, and Until the last day of that; after it the
	// part goes by itself. The team reads it and the answer to them says it, so it speaks to neither.
	// Without a reason the part goes as soon as somebody asks.
	Why   words.T
	Until string
	// ID makes it a paper of which only a person knows whether it is still needed, such as an old letter: it
	// goes, unless somebody says that it is needed for a claim. Made is its day.
	ID, Made string
}

// Paper is a file that is written as it is taken along.
type Paper struct {
	Name  string
	Write func(ctx context.Context, w io.Writer) error
}

// Portion is a part as an answer names it.
type Portion struct {
	What  string `json:"what"`
	Count int    `json:"count,omitempty"`
	Until string `json:"until,omitempty" jsonschema:"the last day it stays; then it goes by itself"`
	Why   string `json:"why,omitempty" jsonschema:"why it stays"`
}

// Loose is a paper somebody has to say about whether it is still needed.
type Loose struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Made  string `json:"made,omitempty"`
}

// Letter is the answer somebody gets who asked to be forgotten.
type Letter struct {
	Subject string `json:"subject"`
	Text    string `json:"text"`
}

// Forgetting is what deleting somebody does.
type Forgetting struct {
	Name   string    `json:"name,omitempty"`
	Goes   []Portion `json:"goes" jsonschema:"what is deleted for good"`
	Stays  []Portion `json:"stays" jsonschema:"what has to stay for now, with the reason and the day it goes by itself"`
	Loose  []Loose   `json:"loose" jsonschema:"papers that go too, unless keep names them because they are needed for a claim"`
	First  []string  `json:"first" jsonschema:"what is better done before"`
	Mail   string    `json:"mail,omitempty" jsonschema:"where the answer goes with tell; missing: this app cannot send it, so somebody sends the letter another way"`
	Letter *Letter   `json:"letter,omitempty" jsonschema:"the answer they get, word for word"`
	Told   bool      `json:"told,omitempty" jsonschema:"the answer is on its way to them"`
}

type forgetIn struct {
	Ref  string   `json:"ref" jsonschema:"who, such as person/12"`
	Keep []string `json:"keep,omitempty" jsonschema:"ids of loose papers that are still needed for a claim"`
	Tell bool     `json:"tell,omitempty" jsonschema:"write to them what was deleted, what stays, why and until when: the law gives them an answer within a month"`
}

// lawful is why a deletion somebody has a right to does not come back.
var lawful = words.T{De: "Es ist für immer weg, wie es das Gesetz will.", En: "It is gone for good, as the law wants it."}.Both()

// colleague begins the ref of somebody who works with the app; the rest is their sub.
const colleague = "colleague/"

// offer adds an operation, unless the app has its own of this name.
func offer[I, O any](k *Kit, o op.Op, f func(ctx context.Context, in I) (O, error), opts ...op.Option[I]) {
	if k.R.Get(o.Name) == nil {
		op.Add(k.R, o, f, opts...)
	}
}

// people adds what everybody has a right to. After Setup: an app may do it its own way.
func (k *Kit) people() {
	if k.App.Periods != nil {
		offer(k, op.Op{Name: "listPeriods", Kind: op.Read, Rare: true, Title: words.T{De: "Wie lange was bleibt", En: "How long things stay"},
			About: "How long the app keeps what it knows about people, and why, before it deletes it by itself. For everybody who asks how long something stays."},
			func(ctx context.Context, _ None) (Periods, error) { return k.periods(ctx), nil })
	}
	if k.App.Person == nil {
		return // what the app does not say it has, no copy may call everything
	}
	refs := ""
	if k.App.PersonRef != "" {
		refs = " ref is " + k.App.PersonRef + "."
	}
	const what = " into one file: a page to read, their files, and all of it once more for programs. It answers what is in it and where to download it, not the data itself."
	lasting := words.T{De: "Es ist eine Kopie und geht nach einem Monat von selbst.", En: "It is a copy, and goes by itself after a month."}.Both()
	offer(k, op.Op{Name: "exportMe", Kind: op.Write, Rare: true, Lasting: lasting, Title: words.T{De: "Eigene Daten zusammengestellt", En: "Put together one's own data"}, Does: words.T{De: "Eigene Daten zusammenstellen", En: "Put together one's own data"},
		About: "Puts everything the app has about the person who asks" + what + " For somebody who works here and wants to know what is stored about them."},
		func(ctx context.Context, _ None) (Copy, error) {
			return k.export(ctx, whose{colleague + who.From(ctx).Sub})
		})
	offer(k, op.Op{Name: "exportPerson", Kind: op.Write, Rare: true, Lasting: lasting, Title: words.T{De: "Alles über jemanden zusammengestellt", En: "Put together everything about somebody"}, Does: words.T{De: "Alles über jemanden zusammenstellen", En: "Put together everything about somebody"},
		About: "Puts everything the app has about somebody" + what + " It is the copy the law gives everybody (GDPR, articles 15 and 20): use it when somebody asks what there is about them, and attach the file to the answer. Others may be named in it, so a person looks through it before it goes out. A colleague gets their own with exportMe." + refs},
		k.export, op.May(func(ctx context.Context, in whose) error { _, err := k.somebody(ctx, in.Ref); return err }))
	may := op.May(func(ctx context.Context, in forgetIn) error { _, err := k.leaves(ctx, in.Ref); return err })
	offer(k, op.Op{Name: "lookAtForgetting", Kind: op.Read, Rare: true, Title: words.T{De: "Nachgesehen, was gelöscht werden kann", En: "Looked at what can be deleted"}, Does: words.T{De: "Nachsehen, was gelöscht werden kann", En: "Look at what can be deleted"},
		About: "What forgetPerson would do with the same input: what goes for good, what has to stay, why and until when, which loose papers go too, what is better done before (first), and the answer they would get. It changes nothing. Tell the person before you ask for their yes." + refs},
		func(ctx context.Context, in forgetIn) (Forgetting, error) {
			s, err := k.leaves(ctx, in.Ref)
			if err != nil {
				return Forgetting{}, err
			}
			went, err := k.DB.Named(ctx, s.gone(in.Ref))
			if err != nil {
				return Forgetting{}, err
			}
			return k.forgetting(s, in.Keep, went)
		}, may)
	offer(k, op.Op{Name: "forgetPerson", Kind: op.Final, Rare: true, Lasting: lawful, Title: words.T{De: "Daten eines Menschen gelöscht", En: "Deleted somebody's data"}, Does: words.T{De: "Daten eines Menschen löschen", En: "Delete somebody's data"},
		About: "Deletes for good what nobody needs any more about somebody who asks for it (GDPR, article 17) or is in here by mistake: out of the history, the cards and the talks too, out of this one a little later. What a law wants stays, and goes by itself on the day the answer names. Call lookAtForgetting first." + refs},
		k.forget, may,
		op.Card(func(ctx context.Context, in forgetIn) (string, string) {
			s, err := k.somebody(ctx, in.Ref)
			if err != nil {
				return "", ""
			}
			return words.T{De: "Daten von " + s.Name + " löschen", En: "Delete the data of " + s.Name}.Both(), in.Ref
		}))
	jobs.Handle(k.Jobs, "hush", 1, 5, func(ctx context.Context, in hush) error {
		if last := store.Parse(k.lastWord(ctx, in.Talk)); time.Since(last) < 30*time.Minute {
			return jobs.Again{At: time.Now().Add(time.Hour)} // they are still talking
		}
		return k.DB.Hush(ctx, in.Questions)
	})
	k.Jobs.Daily("partings", 4, -1, k.partings)
}

// hush is a talk in which somebody was forgotten: its questions that name them, for when it is over.
type hush struct {
	Talk      int64   `json:"talk"`
	Questions []int64 `json:"questions"`
}

func (k *Kit) lastWord(ctx context.Context, talk int64) string {
	at, _ := store.One[string](ctx, k.DB, `SELECT last_at FROM kit_talk WHERE id=?`, talk)
	return at
}

// somebody asks the app about a person, and the kit about a colleague.
func (k *Kit) somebody(ctx context.Context, ref string) (Somebody, error) {
	if sub, ok := strings.CutPrefix(ref, colleague); ok {
		return k.colleague(ctx, sub)
	}
	s, err := k.App.Person(ctx, k, ref)
	if errors.Is(err, store.ErrNone) {
		err = fault.Missing("Diesen Menschen", "This person").With(err)
	}
	return s, err
}

// leaves is somebody who can be deleted now.
func (k *Kit) leaves(ctx context.Context, ref string) (Somebody, error) {
	if strings.HasPrefix(ref, colleague) {
		return Somebody{}, fault.New(409, "account-elsewhere",
			"Dieses Konto löscht man in der Console. | Wer hier arbeitet, hat dort sein Konto. Ist es weg, geht einen Monat später auch hier alles, was niemand mehr braucht. | Jemand aus der Verwaltung löscht es dort unter Menschen.",
			"This account is deleted in the console. | Whoever works here has their account there. A month after it is gone, everything here that nobody needs goes too. | An admin deletes it there, under People.")
	}
	s, err := k.somebody(ctx, ref)
	if err == nil {
		err = s.Stop
	}
	return s, err
}

// gone is what names them beside the app's own rows.
func (s Somebody) gone(ref string) store.Gone {
	g := store.Gone{Rows: map[string][]int64{}, Refs: append([]string{ref}, s.Refs...), Words: slices.Clone(s.Words)}
	if len(strings.Fields(s.Name)) > 1 {
		g.Words = append(g.Words, s.Name)
	}
	if s.Mail != "" {
		g.Words = append(g.Words, s.Mail)
	}
	return g
}

func (k *Kit) today() string { return time.Now().In(k.Config.Zone).Format(time.DateOnly) }

// over says that the last day it had to stay has passed.
func (p Part) over(today string) bool { return p.Until != "" && p.Until < today }

func (p Part) portion() Portion {
	return Portion{What: p.What.Both(), Count: p.Count, Until: p.Until, Why: p.Why.Both()}
}

// divide says what goes and what stays; loose are those of what goes that a person may keep.
func (s Somebody) divide(keep []string, today string) (goes, loose, stays []Part) {
	for _, p := range s.Parts {
		switch {
		case p.over(today):
			goes = append(goes, p)
		case p.ID != "" && !slices.Contains(keep, p.ID):
			loose = append(loose, p)
		case p.ID != "" && p.Why.Empty():
			p.Why = words.T{De: "Wird noch für einen Anspruch gebraucht (Art. 17 Abs. 3 e DSGVO).", En: "Still needed for a claim (GDPR, article 17 (3) e)."}
			stays = append(stays, p)
		case p.Why.Empty():
			goes = append(goes, p)
		default:
			stays = append(stays, p)
		}
	}
	return goes, loose, stays
}

var papers = words.T{De: "Abgelegte Papiere", En: "Filed papers"}

// forgetting says what deleting them does. went is what names them beside the app's own rows.
func (k *Kit) forgetting(s Somebody, keep []string, went store.Went) (Forgetting, error) {
	out := Forgetting{Name: s.Name}
	goes, loose, stays := s.divide(keep, k.today())
	for _, p := range goes {
		out.Goes = append(out.Goes, p.portion())
	}
	for _, x := range []struct {
		what words.T
		n    int
	}{
		{papers, len(loose)},
		{words.T{De: "Fragen an den Assistenten, in denen der Name steht", En: "Questions to the assistant that hold the name"}, went.Talks},
		{words.T{De: "Schritte dazu, vorbereitet oder erledigt", En: "Steps about it, prepared or done"}, went.Cards},
	} {
		if x.n > 0 {
			out.Goes = append(out.Goes, Portion{What: x.what.Both(), Count: x.n})
		}
	}
	if len(out.Goes) == 0 {
		return out, fault.New(409, "all-gone",
			"Hier ist nichts mehr, was gehen kann. | Was noch da ist, muss bleiben. | Es geht von selbst, sobald seine Zeit um ist.",
			"There is nothing left here that can go. | What is still here has to stay. | It goes by itself once its time is up.")
	}
	for _, p := range stays {
		out.Stays = append(out.Stays, p.portion())
	}
	for _, p := range s.Parts { // also those keep names: who said so may think again
		if p.ID != "" && !p.over(k.today()) {
			out.Loose = append(out.Loose, Loose{ID: p.ID, Title: p.What.Both(), Made: p.Made})
		}
	}
	for _, f := range s.First {
		out.First = append(out.First, f.Both())
	}
	if k.Cell.Post != nil {
		out.Mail = s.Mail
	}
	if !s.Told {
		out.Letter = k.letter(s, out)
	}
	return out, nil
}

// letter tells them what was deleted, what stays, why and until when, and what they can do about it (GDPR, article 12).
func (k *Kit) letter(s Somebody, f Forgetting) *Letter {
	lang := cmp.Or(s.Lang, k.Lang())
	t := func(de, en string) string { return words.T{De: de, En: en}.In(lang) }
	you := func(du, sie, en string) string {
		if s.Du {
			return t(du, en)
		}
		return t(sie, en)
	}
	line := func(p Portion) string {
		l := "- " + words.Read(p.What, lang)
		if p.Count > 0 {
			l += fmt.Sprintf(" (%d)", p.Count)
		}
		return l
	}
	first, _, _ := strings.Cut(s.Name, " ")
	l := []string{
		strings.TrimSpace(you("Hallo "+first, "Guten Tag "+s.Name, "Hello "+s.Name)) + ",", "",
		you("du hast uns gebeten, deine Daten zu löschen. Das haben wir getan. Für immer gelöscht sind:", "Sie haben uns gebeten, Ihre Daten zu löschen. Das haben wir getan. Für immer gelöscht sind:", "you asked us to delete your data. We have done so. Deleted for good are:"), "",
	}
	for _, p := range f.Goes {
		l = append(l, line(p))
	}
	l = append(l, "")
	if len(f.Stays) > 0 {
		l = append(l, t("Das bleibt noch bei uns:", "This stays with us for now:"), "")
		days := 0
		for _, p := range f.Stays {
			x := line(p)
			if p.Until != "" {
				x += t(", bis ", ", until ") + dayOf(p.Until, lang)
				days++
			}
			l = append(l, x+". "+words.Read(p.Why, lang))
		}
		l = append(l, "")
		switch days {
		case 0:
		case len(f.Stays):
			l = append(l, t("Danach löschen wir es von selbst.", "After that we delete it by ourselves."))
		default:
			l = append(l, t("Wo ein Tag steht, löschen wir es danach von selbst.", "Where a day is given, we delete it by ourselves after that."))
		}
	} else {
		l = append(l, t("Mehr hatten wir nicht.", "There was nothing else."))
	}
	l = append(l, t("In unseren Sicherungen steht das Gelöschte noch, bis sie überschrieben werden.", "Our backups still hold what was deleted, until they are written over."), "",
		you("Bist du damit nicht einverstanden, schreib uns einfach. Du kannst dich auch bei einer Datenschutzbehörde beschweren, zum Beispiel bei der an deinem Wohnort.",
			"Sind Sie damit nicht einverstanden, schreiben Sie uns einfach. Sie können sich auch bei einer Datenschutzbehörde beschweren, zum Beispiel bei der an Ihrem Wohnort.",
			"If you do not agree, just write to us. You can also complain to a data protection authority, such as the one where you live."), "",
		t("Viele Grüße", "Kind regards"))
	if c := k.Company(context.Background()); c != "" {
		l = append(l, c)
	}
	return &Letter{Subject: you("Deine Daten sind gelöscht", "Ihre Daten sind gelöscht", "Your data is deleted"), Text: strings.Join(l, "\n")}
}

// forget deletes what can go: all of it, or nothing. The answer to them is the last step before it holds.
func (k *Kit) forget(ctx context.Context, in forgetIn) (out Forgetting, err error) {
	return out, k.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
		s, err := k.leaves(ctx, in.Ref)
		if err != nil {
			return err
		}
		in.Tell = in.Tell && !s.Told
		if in.Tell && (s.Mail == "" || k.Cell.Post == nil) {
			return fault.New(409, "no-way-to-tell",
				"Eine Antwort kann ich hier nicht schicken. | Es gibt keine Mailadresse, oder diese App verschickt keine Mails. Gelöscht ist noch nichts. | Lösch ohne Antwort und schick den Text auf einem anderen Weg.",
				"I cannot send an answer from here. | There is no mail address, or this app sends no mail. Nothing is deleted yet. | Delete without an answer and send the text another way.")
		}
		goes, loose, stays := s.divide(in.Keep, k.today())
		g := s.gone(in.Ref)
		g.Talk = desk.Talk(ctx)
		if g.Kept, err = k.strip(ctx, s, stays); err != nil {
			return err
		}
		went, err := k.erase(ctx, g, append(goes, loose...))
		if err != nil {
			return err
		}
		if out, err = k.forgetting(s, in.Keep, went); err != nil {
			return err
		}
		if err := k.due(ctx, tx, in.Ref, stays); err != nil {
			return err
		}
		if len(went.Rest) > 0 {
			if err := k.Jobs.Add(ctx, "hush", fmt.Sprintf("%d/%d", g.Talk, went.Rest[len(went.Rest)-1]), hush{g.Talk, went.Rest}, time.Now().Add(time.Hour)); err != nil {
				return err
			}
		}
		if in.Tell {
			if err := k.tell(ctx, s, out.Letter); err != nil {
				return err
			}
		}
		// Whoever reads this knows who it was. Written down once more it would name them again.
		out = Forgetting{Goes: out.Goes, Stays: out.Stays, Told: in.Tell}
		return nil
	})
}

// strip takes out of what stays all that does not have to, and answers the tables of which the log keeps what it says.
func (k *Kit) strip(ctx context.Context, s Somebody, stays []Part) ([]string, error) {
	kept := map[string]bool{}
	for _, p := range stays {
		for t := range p.Rows {
			kept[t] = true
		}
	}
	if s.Strip != nil {
		if err := s.Strip(ctx); err != nil {
			return nil, err
		}
		took, err := k.DB.Touched(ctx)
		if err != nil {
			return nil, err
		}
		if err := k.DB.Silence(ctx, took); err != nil {
			return nil, err
		}
		maps.DeleteFunc(kept, func(t string, _ bool) bool { return took[t] != nil })
	}
	return slices.Sorted(maps.Keys(kept)), nil
}

func (k *Kit) tell(ctx context.Context, s Somebody, l *Letter) error {
	ctx, stop := context.WithTimeout(ctx, 20*time.Second) // nobody else can write meanwhile
	defer stop()
	out := mail.Out{To: []mail.Who{{Name: s.Name, Address: s.Mail}}, Subject: l.Subject, Text: l.Text}
	// It asks them to write back, and nobody reads the app's own mailbox: that goes where people reach the
	// company (App.Answers), or to whoever deletes them.
	if k.App.Answers != nil {
		out.ReplyTo = k.answers(ctx)
	} else if me := who.From(ctx); me.Email != "" {
		out.ReplyTo = []mail.Who{{Name: me.Name, Address: me.Email}}
	}
	_, err := k.Cell.Post.Send(ctx, out)
	if err == nil {
		return nil
	}
	return fault.New(502, "not-told",
		"Die Antwort ging nicht hinaus, deshalb ist auch noch nichts gelöscht. | Der Mailserver hat sie nicht angenommen. | Versuch es in ein paar Minuten noch einmal. Oder lösch ohne Antwort und schick den Text auf einem anderen Weg.",
		"The answer did not go out, so nothing is deleted yet either. | The mail server did not take it. | Try again in a few minutes. Or delete without an answer and send the text another way.").With(err)
}

// erase deletes these parts with their files, and the copies somebody made of them.
func (k *Kit) erase(ctx context.Context, g store.Gone, parts []Part) (store.Went, error) {
	var gone []int64
	for _, p := range parts {
		for t, ids := range p.Rows {
			g.Rows[t] = append(g.Rows[t], ids...)
		}
		gone = append(gone, p.Files...)
	}
	went, err := k.DB.Erase(ctx, g)
	if err != nil {
		return went, err
	}
	for _, r := range g.Refs {
		copies, err := store.All[int64](ctx, k.DB, `SELECT id FROM kit_file WHERE copy_of=?`, r)
		if err != nil {
			return went, err
		}
		gone = append(gone, copies...)
	}
	for _, id := range gone {
		if err := k.Files.Forget(ctx, id); err != nil && fault.Of(err).Status != 404 {
			return went, err
		}
	}
	return went, nil
}

// due remembers when the first of what stays has had its time.
func (k *Kit) due(ctx context.Context, tx *store.Tx, ref string, stays []Part) error {
	due := ""
	for _, p := range stays {
		if p.Until != "" && (due == "" || p.Until < due) {
			due = p.Until
		}
	}
	q, args := `DELETE FROM x_parting WHERE ref=?`, []any{ref}
	if due != "" {
		q, args = `INSERT INTO x_parting (ref, due) VALUES (?,?) ON CONFLICT(ref) DO UPDATE SET due=excluded.due`, append(args, due)
	}
	_, err := tx.ExecContext(ctx, q, args...)
	return err
}

// partings deletes at night what had to stay of somebody and has had its time, as they were told. Where one is
// back since, a customer again, nothing else goes.
func (k *Kit) partings(ctx context.Context) error {
	refs, err := store.All[string](ctx, k.DB, `SELECT ref FROM x_parting WHERE due<?`, k.today())
	errs := []error{err}
	for _, ref := range refs {
		act := &store.Act{Op: "forgetPerson", Title: words.T{De: "Gelöscht, was seine Zeit gehabt hat", En: "Deleted what has had its time"}, Lasting: lawful}
		if err := k.DB.Do(store.Begin(ctx, act), func(ctx context.Context, tx *store.Tx) error {
			s, err := k.App.Person(ctx, k, ref)
			if errors.Is(err, store.ErrNone) || err != nil && fault.Of(err).Status == 404 {
				return k.due(ctx, tx, ref, nil)
			}
			if err != nil {
				return err
			}
			var over, rest []Part
			for _, p := range s.Parts {
				if p.over(k.today()) {
					over = append(over, p)
				} else {
					rest = append(rest, p)
				}
			}
			g := s.gone(ref)
			if len(rest) > 0 {
				g.Refs, g.Words = nil, nil
			}
			if _, err := k.erase(ctx, g, over); err != nil {
				return err
			}
			return k.due(ctx, tx, ref, rest)
		}); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", ref, err))
		}
	}
	return errors.Join(errs...)
}
