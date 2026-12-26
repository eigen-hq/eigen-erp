package books

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/einvoice"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// States of quotes and invoices.
const (
	draft     = "draft"
	sent      = "sent" // a quote on its way
	accepted  = "accepted"
	declined  = "declined"
	open      = "open" // an invoice waiting for its money
	paid      = "paid"
	cancelled = "cancelled"
	lost      = "lost" // will not be paid any more
)

// Document is a quote, an invoice or a cancellation.
type Document struct {
	ID       int64        `json:"id"`
	Kind     sales.Kind   `json:"kind" jsonschema:"quote, invoice or cancellation"`
	Step     sales.Step   `json:"step,omitempty" jsonschema:"part: a progress invoice, before the work is done; final: the last one, which takes off what was paid on the parts; left out: the usual invoice"`
	Number   string       `json:"number,omitempty" jsonschema:"empty while it is a draft"`
	State    string       `json:"state" jsonschema:"draft, sent, accepted or declined for quotes; draft, open, paid, cancelled or lost for invoices; merged: a progress invoice that was not paid in full and is in the final one now"`
	Partner  int64        `json:"partner,omitempty"`
	Project  int64        `json:"project,omitempty"`
	Contract int64        `json:"contract,omitempty"`
	Quote    int64        `json:"quote,omitempty" jsonschema:"the quote it came from"`
	Refers   int64        `json:"refers,omitempty" jsonschema:"the invoice a cancellation takes back"`
	Merged   int64        `json:"merged,omitempty" jsonschema:"the final invoice that accounts for this progress invoice"`
	Replaces int64        `json:"replaces,omitempty" jsonschema:"the invoice this one stands in for; what was paid on that one counts here"`
	Takes    *Takes       `json:"takes,omitempty" db:"-" jsonschema:"the invoice that is cancelled once this draft goes out, because it takes its place"`
	Title    string       `json:"title,omitempty"`
	Day      string       `json:"day"`
	Due      string       `json:"due,omitempty" jsonschema:"to be paid by; for a quote: good until"`
	Net      amount.Cents `json:"net" jsonschema:"what it adds by itself, without tax: for a final invoice less what its progress invoices brought already"`
	Gross    amount.Cents `json:"gross" jsonschema:"the same with tax"`
	Paid     amount.Cents `json:"paid"`
	Doc      sales.Doc    `json:"doc" db:"doc,json"`
	PDF      int64        `json:"pdf,omitempty" jsonschema:"the file as it went out"`
	XML      int64        `json:"xml,omitempty"`
	IssuedAt string       `json:"issuedAt,omitempty" db:"issued_at"`
	SentAt   string       `json:"sentAt,omitempty" db:"sent_at"`
	SentTo   string       `json:"sentTo,omitempty" db:"sent_to"`
	Chosen   []int        `json:"chosen,omitempty" db:"chosen,json" jsonschema:"on a quote accepted on the phone or by mail: the optional lines they took, by number"`
	Assumed  []string     `json:"assumed,omitempty" db:"assumed,json" jsonschema:"on a draft: what nobody said and I assumed. when: the work was done today; what: it was for the project that runs, or the same as last time; last: what it was and its price are those of the last invoice to them; vague: nothing says what it was for; net or gross: tax goes on top of the sum, or is in it. The card that takes the yes shows it and lets it be changed there, so do not ask about it"`
	// Guessed is all of it since the draft began, also what somebody has put right: the card offers it until the yes.
	Guessed   []string     `json:"guessed,omitempty" db:"guessed,json" jsonschema:"on a draft: what was assumed at some time, also where somebody has said it since"`
	Said      amount.Cents `json:"said,omitempty" jsonschema:"on a draft: the one sum they named for all of it"`
	AskedAt   string       `json:"askedAt,omitempty" db:"asked_at" jsonschema:"when the customer was asked about a quote they had not answered"`
	WaitUntil string       `json:"waitUntil,omitempty" db:"wait_until" jsonschema:"no reminder before this day"`
	Handed    string       `json:"handed,omitempty" jsonschema:"the month it went to the tax advisor with"`
	At        string       `json:"at"`
	Brought   bool         `json:"brought,omitempty" jsonschema:"an invoice the program before this one wrote: here only to be paid. Its paper, its tax and its revenue are there"`
	Whole     amount.Cents `json:"whole,omitempty" jsonschema:"of such an invoice: what it came to, where a part of it was paid before it came here"`
	Back      string       `json:"back,omitempty" jsonschema:"the last mail about it did not arrive. gone: there is no such address; full: their mailbox is full; refused: their server did not take it"`
}

const documentCols = `SELECT id, kind, step, number, state, partner, project, contract, quote, refers, merged, replaces, title, day, due, net, gross, paid, doc, pdf, xml, issued_at, sent_at, sent_to, chosen, assumed, guessed, said, asked_at, wait_until, handed, at, brought, whole, ` + backOf + ` FROM document `

// first are the drafts: they wait for us.
func (d DocumentLine) first() int {
	if d.State == draft {
		return 1
	}
	return 0
}

// DocumentLine is one of a list.
type DocumentLine struct {
	ID       int64        `json:"id"`
	Kind     sales.Kind   `json:"kind"`
	Step     sales.Step   `json:"step,omitempty"`
	Number   string       `json:"number,omitempty"`
	State    string       `json:"state"`
	Partner  int64        `json:"partner,omitempty"`
	Name     string       `json:"name" jsonschema:"who it is for"`
	Project  int64        `json:"project,omitempty"`
	Title    string       `json:"title,omitempty"`
	Day      string       `json:"day"`
	Due      string       `json:"due,omitempty"`
	Net      amount.Cents `json:"net"`
	Gross    amount.Cents `json:"gross"`
	Paid     amount.Cents `json:"paid"`
	SentAt   string       `json:"sentAt,omitempty" db:"sent_at"`
	Reminded int          `json:"reminded,omitempty" jsonschema:"how many reminders went out"`
	PaidOn   string       `json:"paidOn,omitempty" db:"paid_on"`
	Late     int          `json:"late,omitempty" db:"-" jsonschema:"days it is overdue"`
	Agreed   amount.Cents `json:"agreed,omitempty" db:"-" jsonschema:"an accepted quote with something to choose: what they said yes to, with tax"`
	Billed   bool         `json:"billed,omitempty" jsonschema:"on a quote: an invoice or a draft of one was written for this job"`
	Handed   string       `json:"handed,omitempty"`
	Back     string       `json:"back,omitempty" jsonschema:"the last mail about it did not arrive: gone, full or refused"`
}

const documentLines = `SELECT d.id, d.kind, d.step, d.number, d.state, d.partner, coalesce(p.name, d.doc->>'$.buyer.name', '') AS name, d.project, d.title, d.day, d.due, d.net, d.gross, d.paid, d.sent_at, d.handed,
  (SELECT max(level) FROM reminder r WHERE r.document=d.id) AS reminded,
  (SELECT max(day) FROM payment y WHERE y.document=d.id) AS paid_on,
  d.kind='quote' AND EXISTS (SELECT 1 FROM document i WHERE (i.quote=d.id OR i.quote IS NULL AND i.project=d.project) AND i.kind='invoice' AND i.state<>'cancelled') AS billed,
  coalesce((SELECT o.back FROM post o WHERE o.ref='document/'||d.id ORDER BY o.id DESC LIMIT 1),'') AS back
  FROM document d LEFT JOIN partner p ON p.id=d.partner `

// documents lists papers, drafts first, then the newest.
func (b *Books) documents(ctx context.Context, where string, args ...any) ([]DocumentLine, error) {
	l, _, err := b.documentsUpTo(ctx, onePage, where, args...)
	return l, err
}

// onePage is how many papers a page or an answer holds, wholeList how many a table to download does.
const onePage, wholeList = 1000, 20000

// documentsUpTo says as well whether there are more. What is still open is never among those left out.
func (b *Books) documentsUpTo(ctx context.Context, most int, where string, args ...any) ([]DocumentLine, bool, error) {
	l, err := store.All[DocumentLine](ctx, b.DB, documentLines+`WHERE `+where+` ORDER BY d.state IN ('draft','open','sent') DESC, d.day DESC, d.id DESC LIMIT `+itoa(most+1), args...)
	if err != nil {
		return l, false, err
	}
	more := len(l) > most
	l = l[:min(most, len(l))]
	slices.SortFunc(l, func(a, b DocumentLine) int {
		return cmp.Or(cmp.Compare(b.first(), a.first()), cmp.Compare(b.Day, a.Day), cmp.Compare(b.ID, a.ID))
	})
	today := b.Today()
	choice, err := store.All[Document](ctx, b.DB, documentCols+`WHERE kind='quote' AND state='accepted' AND doc LIKE '%"optional":true%'`)
	if err != nil {
		return l, more, err
	}
	for i := range l {
		if n := slices.IndexFunc(choice, func(d Document) bool { return d.ID == l[i].ID }); n >= 0 {
			d := choice[n]
			a, err := b.agreedOn(ctx, d)
			if err != nil {
				return l, more, err
			}
			if a.Gross != d.Gross {
				l[i].Agreed = a.Gross
			}
		}
		if l[i].Kind == sales.Invoice && l[i].State == open {
			if due, err := sales.ParseDay(l[i].Due); err == nil && !due.IsZero() {
				l[i].Late = max(0, due.Until(today))
			}
		}
	}
	return l, more, err
}

// Gap is something missing on a paper, with what to say about it.
type Gap struct {
	sales.Gap
	Says string `json:"says" jsonschema:"what is missing, for the person"`
}

// Mail is how a paper goes out.
type Mail struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
}

// Payment is money for a paper.
type Payment struct {
	ID       int64        `json:"id"`
	Entry    int64        `json:"entry,omitempty"`
	Document int64        `json:"document,omitempty"`
	Expense  int64        `json:"expense,omitempty"`
	Day      string       `json:"day"`
	Sum      amount.Cents `json:"sum"`
	Early    amount.Cents `json:"early,omitempty" jsonschema:"let off for paying soon"`
	How      string       `json:"how" jsonschema:"bank, cash or word"`
	Handed   string       `json:"handed,omitempty"`
	Carried  bool         `json:"carried,omitempty" jsonschema:"it was paid on the cancelled invoice this one replaces"`
	At       string       `json:"at"`
}

const paymentCols = `SELECT id, entry, document, expense, day, sum, early, how, handed, carried, at FROM payment `

// Reminder is a letter that went out.
type Reminder struct {
	ID       int64        `json:"id"`
	Document int64        `json:"document"`
	Level    int          `json:"level"`
	Day      string       `json:"day"`
	Until    string       `json:"until"`
	Extra    amount.Cents `json:"extra,omitempty" jsonschema:"interest and fees asked for"`
	File     int64        `json:"file,omitempty"`
	At       string       `json:"at"`
}

// DocumentView is a paper with everything around it.
type DocumentView struct {
	Document
	Totals    sales.Totals   `json:"totals"`
	Gaps      []Gap          `json:"gaps" jsonschema:"what is missing before it may go out"`
	Mail      Mail           `json:"mail" jsonschema:"the mail it goes out with"`
	Payments  []Payment      `json:"payments"`
	Reminders []Reminder     `json:"reminders"`
	Letters   []Letter       `json:"letters" jsonschema:"the confirmation of the order and delivery notes"`
	Agreed    *Agreed        `json:"agreed,omitempty" jsonschema:"on an accepted quote: what they said yes to"`
	Related   []DocumentLine `json:"related" jsonschema:"the quote, the invoices or the cancellation that belong to it"`
	// Correction is the draft that takes its place once it goes out.
	Correction int64        `json:"correction,omitempty" jsonschema:"on an invoice that is being corrected: the draft that takes its place once it goes out"`
	Late       int          `json:"late,omitempty" jsonschema:"days it is overdue"`
	Hours      amount.Qty   `json:"hours,omitempty" jsonschema:"booked hours that are billed with it"`
	Costs      int          `json:"costs,omitempty" jsonschema:"how many of the project's costs it bills on"`
	Like       *Like        `json:"like,omitempty" jsonschema:"on a draft: the last invoice to them, whose line and price it took over"`
	Usual      vat.Key      `json:"usual,omitempty" jsonschema:"on a draft: the tax a line gets when nobody says another"`
	More       []Cost       `json:"more,omitempty" jsonschema:"on a draft for a project by the hour: what was bought for it and is not billed on yet; addCosts puts it on"`
	Job        *Job         `json:"job,omitempty" jsonschema:"how far the job is billed, when it is billed in several steps"`
	Given      amount.Cents `json:"given,omitempty" jsonschema:"what was given up of it"`
	Page       *paper.Page  `json:"page,omitempty" jsonschema:"word for word what stands on it, when asked for"`
	Link       *Link        `json:"link,omitempty" jsonschema:"the customer's own page for it, without an account"`
	Replies    []Reply      `json:"replies" jsonschema:"what the customer said, on that page or by mail"`
	Mails      []Sent       `json:"mails" jsonschema:"what went out about it, word for word, and whether it came back"`
}

// Draft is what a person or an AI says about a paper; the rest follows from the company, the customer and arithmetic.
type Draft struct {
	Kind    sales.Kind `json:"kind,omitempty" jsonschema:"quote or invoice; invoice when left out"`
	Step    sales.Step `json:"step,omitempty" jsonschema:"for a job billed in several steps: part asks for money before the work is done, final bills all of it and takes off what was paid on the parts by itself; left out: the usual invoice. For a quote or project use billQuote or billProject"`
	Partner int64      `json:"partner,omitempty" jsonschema:"the customer, by number"`
	// Customer by name: a known one is found, a new one added.
	Customer sales.Party  `json:"customer,omitzero" jsonschema:"instead of partner: name and address; a known customer is found by name, a new one is added"`
	Project  int64        `json:"project,omitempty"`
	Title    string       `json:"title,omitempty" jsonschema:"what it is about, in a few words"`
	Intro    string       `json:"intro,omitempty" jsonschema:"the sentence before the lines; empty: the usual one"`
	Outro    string       `json:"outro,omitempty" jsonschema:"a sentence at the end"`
	Lang     string       `json:"lang,omitempty" jsonschema:"de or en; empty: the customer's"`
	Contact  string       `json:"contact,omitempty" jsonschema:"the person it goes to, if another than usual"`
	Order    string       `json:"order,omitempty" jsonschema:"the customer's own order number"`
	Date     sales.Day    `json:"date,omitzero" jsonschema:"the day on the paper; empty: the day it goes out"`
	From     sales.Day    `json:"from,omitzero" jsonschema:"the day of the work, or its first day"`
	To       sales.Day    `json:"to,omitzero" jsonschema:"its last day"`
	Due      sales.Day    `json:"due,omitzero" jsonschema:"to be paid by, or for a quote good until; empty: as agreed with the customer"`
	Early    sales.Early  `json:"early,omitzero" jsonschema:"a discount for paying soon, if another than agreed"`
	Down     amount.Rate  `json:"down,omitempty" jsonschema:"on a quote: per cent to be paid with the order; the progress invoice for it is ready once they accept"`
	Sheet    string       `json:"sheet,omitempty" jsonschema:"on an invoice that bills booked hours: days sends a list of them along, names the same with who worked; left out: no list"`
	With     []int64      `json:"with,omitempty" jsonschema:"files that go along with it, by their number: PDF, PNG, JPG, CSV, XLSX or ODS, 10 MB in all"`
	Lines    []sales.Line `json:"lines,omitempty"`
	// Sum is all that was said: "an invoice for 480 euros".
	Sum   amount.Cents `json:"sum,omitempty" jsonschema:"when one sum was said for all of it, such as an invoice for 480 euros: that sum, with no price in lines. lines may stay empty, or hold one with a title that says what for"`
	SumIs string       `json:"sumIs,omitempty" jsonschema:"net or gross, only when they said whether tax is in the sum; left out: gross for a private person, net for a company"`
	// What was filled in because nobody said it (assume.go), and whether nobody said a word about the tax in the
	// sum, whatever an agent makes of it (heard.go).
	assumed []string
	untaxed bool
}

func (d Document) draft() Draft {
	return Draft{Kind: d.Kind, Step: d.Step, Down: d.Doc.Down, Partner: d.Partner, Project: d.Project, Title: d.Doc.Title, Intro: d.Doc.Intro, Outro: d.Doc.Outro, Lang: d.Doc.Lang, Contact: d.Doc.Buyer.Contact, Order: d.Doc.Order,
		Date: d.Doc.Date, From: d.Doc.From, To: d.Doc.To, Due: d.Doc.Due, Early: d.Doc.Early, Sheet: d.Doc.Sheet, With: picked(d.Doc.With), Lines: d.Doc.Lines}
}

// documentQuery narrows a list of papers.
type documentQuery struct {
	Kind    string `json:"kind,omitempty" jsonschema:"quote, invoice or cancellation"`
	State   string `json:"state,omitempty" jsonschema:"draft, sent, accepted, declined, open, paid, cancelled, lost, or overdue"`
	Partner int64  `json:"partner,omitempty"`
	Project int64  `json:"project,omitempty"`
	From    string `json:"from,omitempty" jsonschema:"dated on or after this day"`
	To      string `json:"to,omitempty" jsonschema:"dated on or before this day"`
	Text    string `json:"text,omitempty" jsonschema:"words that all stand in the number, the customer's name, the title or the lines, or the beginning of the sum"`
}

func (b *Books) findDocuments(ctx context.Context, most int, in documentQuery) ([]DocumentLine, bool, error) {
	state, late := in.State, ""
	if state == "overdue" {
		state, late = open, b.Today().String()
	}
	return b.documentsUpTo(ctx, most, `(?1='' OR d.kind=?1) AND (?2='' OR d.state=?2) AND (?3=0 OR d.partner=?3) AND (?4=0 OR d.project=?4) AND d.day>=?5 AND (?6='' OR d.day<=?6)
		AND (?7='' OR d.kind='invoice' AND d.due<?7) AND finds(?8, d.gross, d.number, d.title, coalesce(p.name, d.doc->>'$.buyer.name'), (SELECT group_concat(coalesce(x.value->>'$.title','')||' '||coalesce(x.value->>'$.text',''), ' ') FROM json_each(d.doc,'$.lines') x))`,
		in.Kind, state, in.Partner, in.Project, in.From, in.To, late, in.Text)
}

type documentID struct {
	ID int64 `json:"id"`
}

// paperID, projectID and billID name one by its number here, or by what is written on it.
type (
	paperID struct {
		ID int64 `json:"id" named:"paper"`
	}
	projectID struct {
		ID int64 `json:"id" named:"project"`
	}
	billID struct {
		ID int64 `json:"id" named:"bill"`
	}
)

// papersOut is a list of quotes and invoices.
type papersOut struct {
	Papers []DocumentLine `json:"papers"`
	More   bool           `json:"more,omitempty" jsonschema:"there are older ones: narrow it to see them"`
}

func (b *Books) documentOps() {
	op.Add(b.R, op.Op{Name: "listDocuments", Kind: op.Read, Title: text("Angebote und Rechnungen ansehen", "See quotes and invoices"),
		About: "Quotes, invoices and cancellations, drafts first, then the newest: who, what for, how much, what is paid, how late, and in sums what all of them come to. Narrow it by kind, state, customer, project, days or words."},
		func(ctx context.Context, in documentQuery) (papersOut, error) {
			l, more, err := b.findDocuments(ctx, onePage, in)
			return papersOut{l, more}, err
		})
	op.Add(b.R, op.Op{Name: "getDocument", Kind: op.Read, Title: text("Papier ansehen", "See a paper"),
		About: "One quote, invoice or cancellation with its lines, sums, what is missing before it may go out, the mail it goes with, payments, reminders and related papers. By id or by number."},
		func(ctx context.Context, in struct {
			ID     int64  `json:"id,omitempty" named:"paper"`
			Number string `json:"number,omitempty" jsonschema:"such as 2026-017"`
			Page   bool   `json:"page,omitempty" jsonschema:"also word for word what stands on the paper; only for showing it"`
		}) (DocumentView, error) {
			if in.ID == 0 {
				id, err := store.One[int64](ctx, b.DB, `SELECT id FROM document WHERE number=? COLLATE NOCASE`, strings.TrimSpace(in.Number))
				if err != nil {
					return DocumentView{}, fault.Missing("Dieses Papier", "This paper").With(err)
				}
				in.ID = id
			}
			v, err := b.view(ctx, in.ID)
			if b.Looks(ctx) {
				v = v.unlinked()
			}
			if err != nil || !in.Page {
				return v, err
			}
			c, err := b.company(ctx)
			if err != nil {
				return v, err
			}
			page := b.page(c, func(l paper.Look) paper.Page { return paper.Read(v.Doc, l) })
			v.Page = &page
			return v, nil
		})
	op.Add(b.R, op.Op{Name: "createDocument", Kind: op.Write, Title: text("Entwurf geschrieben", "Wrote a draft"), Does: text("Entwurf schreiben", "Write a draft"),
		About: "Writes a draft of a quote or an invoice. It gets no number and goes nowhere until sendDocument, which takes one yes: when the customer is meant to get it, call that next with the draft's id. Say the customer (a name is enough: whom the CRM knows comes with address and VAT ID), what was done and when, and the lines; tax, sums, due day and the usual sentences come by themselves, and so does the price of a line that names something from the price list (listPrices) and has none. When one sum was said for all of it (an invoice for 480 euros), give it as sum. When only an amount was said (twelve hours, as last time), a line with qty, unit and an empty title is enough: what it was and its price come from the last invoice to them. What nobody said about the day, what it was for and the tax is assumed by a rule and named in assumed: the card with the yes shows it, so go on without asking. Look at the answer's gaps: they say what is still missing."},
		func(ctx context.Context, in Draft) (DocumentView, error) {
			if err := units(in.Lines); err != nil {
				return DocumentView{}, err
			}
			if err := b.heard(ctx, sales.Doc{}, &in); err != nil {
				return DocumentView{}, err
			}
			if err := b.priced(ctx, in, in.Lines); err != nil {
				return DocumentView{}, err
			}
			known, id := b.introduce(ctx, in.Partner, in.Customer), int64(0)
			err := b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) (err error) {
				in.Partner = known(ctx)
				if err = b.begin(ctx, &in); err != nil {
					return err
				}
				id, err = b.create(ctx, in, nil)
				return err
			})
			if err != nil {
				return DocumentView{}, err
			}
			return b.view(ctx, id)
		})
	op.Add(b.R, op.Op{Name: "updateDocument", Kind: op.Write, Title: text("Entwurf geändert", "Changed a draft"), Does: text("Entwurf ändern", "Change a draft"),
		About: "Changes a draft. Only what you name changes; lines are replaced as a whole, so send all of them. An issued invoice cannot change: correctInvoice writes the draft that takes its place."},
		edit(b, func(ctx context.Context, in struct {
			ID     int64        `json:"id" named:"paper"`
			Change Patch[Draft] `json:"change"`
		}) (DocumentView, error) {
			d, err := b.document(ctx, in.ID)
			if err != nil {
				return DocumentView{}, err
			}
			if d.State != draft {
				return DocumentView{}, issuedStays(d)
			}
			dr, err := in.Change.On(d.draft())
			if err != nil {
				return DocumentView{}, fault.Bad("Das passt hier nicht hinein. | Eine der Angaben hat nicht die richtige Form. | Sieh sie noch einmal durch.", "That does not fit in here. | One of the entries does not have the right form. | Look them over once more.").With(err)
			}
			if err := b.heard(ctx, d.Doc, &dr); err != nil {
				return DocumentView{}, err
			}
			known := func(context.Context) int64 { return dr.Partner }
			if in.Change.Has("partner") || in.Change.Has("customer") {
				known = b.introduce(ctx, dr.Partner, dr.Customer)
			}
			err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				if dr.Partner = known(ctx); dr.Partner != d.Partner {
					if err := b.beginAgain(ctx, d, &dr); err != nil {
						return err
					}
				}
				return b.save(ctx, d.ID, dr, nil)
			})
			if err != nil {
				return DocumentView{}, err
			}
			if byAI(ctx) { // a yes is to what the card showed
				if err := b.drop(ctx, ref("document", d.ID)); err != nil {
					return DocumentView{}, err
				}
			}
			return b.view(ctx, d.ID)
		}))

	op.Add(b.R, op.Op{Name: "addCosts", Kind: op.Write, Rare: true, Title: text("Einkäufe mit auf die Rechnung genommen", "Put purchases on the invoice"), Does: text("Einkäufe mit auf die Rechnung nehmen", "Put purchases on the invoice"),
		About: "Puts what was bought for a project on a draft invoice of it, as lines of their own, so the customer pays for that too: material, tickets, someone else's work. getDocument lists under more what there is. From then on it goes along by itself whenever the project is billed."},
		edit(b, b.addCosts))
	op.Add(b.R, op.Op{Name: "deleteDraft", Kind: op.Write, Title: text("Entwurf gelöscht", "Deleted a draft"), Does: text("Entwurf löschen", "Delete a draft"),
		About: "Throws a draft away. Booked hours in it can be billed again. An issued paper is never deleted: cancelInvoice takes it back."},
		func(ctx context.Context, in paperID) (struct{}, error) {
			d, err := b.document(ctx, in.ID)
			if err != nil {
				return struct{}{}, err
			}
			if d.State != draft {
				return struct{}{}, issuedStays(d)
			}
			store.Note(ctx, ref("document", d.ID), b.noted(d))
			return struct{}{}, b.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
				for _, s := range []string{`UPDATE worked SET document=NULL WHERE document=?`, `UPDATE expense SET billed=NULL WHERE billed=?`} {
					if _, err := tx.ExecContext(ctx, s, d.ID); err != nil {
						return err
					}
				}
				if d.Replaces != 0 { // the money goes back to the cancelled invoice, and from there to the customer
					if err := b.carry(ctx, d.ID, d.Replaces, true); err != nil {
						return err
					}
				}
				if err := b.drop(ctx, ref("document", d.ID)); err != nil {
					return err
				}
				if err := b.DB.Delete(ctx, "document", d.ID); err != nil || d.Step != sales.Part {
					return err
				}
				return b.noParts(ctx, d)
			})
		})
	op.Add(b.R, op.Op{Name: "copyDocument", Kind: op.Write, Rare: true, Title: text("Papier kopiert", "Copied a paper"), Does: text("Papier kopieren", "Copy a paper"),
		About: "Makes a new draft with the same customer and lines: the same again, a changed quote, or, with kind invoice, the invoice for a quote (billQuote also bills a part of it). The quote counts as accepted then. sendDocument sends the draft, with one yes."},
		func(ctx context.Context, in struct {
			ID   int64      `json:"id" named:"paper"`
			Kind sales.Kind `json:"kind,omitempty" jsonschema:"quote or invoice; left out: the same as it is"`
		}) (DocumentView, error) {
			d, err := b.document(ctx, in.ID)
			if err != nil {
				return DocumentView{}, err
			}
			if err := d.notOurs(); err != nil {
				return DocumentView{}, err
			}
			var id int64
			if d.Kind == sales.Quote && in.Kind == sales.Invoice {
				id, err = b.billQuote(ctx, billQuoteIn{ID: d.ID})
			} else {
				id, err = b.copy(ctx, d, in.Kind)
			}
			if err != nil {
				return DocumentView{}, err
			}
			return b.view(ctx, id)
		})
	op.Add(b.R, op.Op{Name: "answerQuote", Kind: op.Write, Title: text("Antwort auf ein Angebot", "Answer to a quote"), Does: text("Antwort auf ein Angebot festhalten", "Note the answer to a quote"),
		About: "Notes that a customer said yes or no to a quote, on the phone or by mail. With optional lines on it, say which of them they took. Where a part of it is due with the order, the progress invoice for that is written as a draft; sendDocument sends it, with one yes."},
		func(ctx context.Context, in struct {
			ID     int64 `json:"id" named:"paper"`
			Yes    bool  `json:"yes"`
			Chosen []int `json:"chosen,omitempty" jsonschema:"the optional lines they took, by their number on the paper"`
			Reply  int64 `json:"reply,omitempty" jsonschema:"where they said so by mail: that mail, from getDocument's replies"`
		}) (DocumentView, error) {
			d, err := b.document(ctx, in.ID)
			if err != nil {
				return DocumentView{}, err
			}
			if d.Kind != sales.Quote || d.State == draft {
				return DocumentView{}, fault.New(409, "not-a-quote", "Dazu gibt es noch keine Antwort. | Es ist kein Angebot, das schon beim Kunden liegt. | Schick es zuerst.", "There is no answer to this yet. | It is not a quote the customer has. | Send it first.").Then("sendDocument")
			}
			st, chosen := declined, []int{}
			if in.Yes {
				st = accepted
				if chosen, err = options(d.Doc, in.Chosen); err != nil {
					return DocumentView{}, fault.Bad("Diese Auswahl passt nicht zum Angebot. | Dazu wählen lässt sich nur, was dort als wahlweise steht. | Nenn die Nummern dieser Zeilen.", "This choice does not fit the quote. | Only what it offers as optional can be chosen. | Name the numbers of those lines.")
				}
			}
			store.Note(ctx, ref("document", d.ID), b.noted(d))
			if err := b.drop(ctx, ref("document", d.ID)); err != nil {
				return DocumentView{}, err
			}
			if err := b.settled(ctx, d.ID, in.Reply); err != nil {
				return DocumentView{}, err
			}
			if err := b.DB.Update(ctx, "document", d.ID, store.Set{"state": st, "chosen": chosen}); err != nil {
				return DocumentView{}, err
			}
			if in.Yes && d.State != accepted && d.Doc.Down > 0 {
				if _, err := b.billQuote(ctx, billQuoteIn{ID: d.ID, Share: d.Doc.Down}); err != nil {
					return DocumentView{}, err
				}
			}
			if in.Yes && d.State != accepted {
				if err := b.offerOrder(ctx, d.ID); err != nil {
					return DocumentView{}, err
				}
			}
			return b.view(ctx, d.ID)
		})
	op.Add(b.R, op.Op{Name: "sendDocument", Kind: op.Reach, Counter: "cancelInvoice", Title: text("Papier verschickt", "Sent a paper"), Does: text("Papier verschicken", "Send a paper"),
		About: "Issues a draft (it gets its number and can no longer change) and mails it to the customer as a PDF with the e-invoice inside. Also sends an issued paper once more. Leave out subject and text for the usual ones: they bring the link to the customer's own page, where they can say yes to a quote or find what they need to pay."},
		b.send, asks(b.askSend), reads(b, b.readSend), op.Try(func(ctx context.Context, in sendIn) error { return b.complete(ctx, in, true) }),
		op.Right(func(ctx context.Context, in sendIn) sendIn {
			in.Text, in.To = b.signed(ctx, in.Text), b.whereTo(ctx, in)
			return in
		}))
	op.Add(b.R, op.Op{Name: "issueDocument", Kind: op.Final, Counter: "cancelInvoice", Title: issuedTitle, Does: text("Papier ausstellen", "Issue a paper"),
		About: "Issues a draft without sending it, for someone who hands it over themselves: it gets its number and its PDF and can no longer change."},
		func(ctx context.Context, in sendIn) (DocumentView, error) {
			if err := b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error { return b.issue(ctx, in.ID) }); err != nil {
				return DocumentView{}, err
			}
			return b.view(ctx, in.ID)
		}, asks(b.askIssue), reads(b, b.readIssue), op.Try(func(ctx context.Context, in sendIn) error { return b.complete(ctx, in, false) }))
	op.Add(b.R, op.Op{Name: "cancelInvoice", Kind: op.Final, Lasting: "Eine Stornorechnung bleibt in den Büchern.", Title: text("Rechnung storniert", "Cancelled an invoice"), Does: text("Rechnung stornieren", "Cancel an invoice"),
		About: "Takes an issued invoice back with a cancellation, the only way the law knows. It goes to the customer if the invoice did. Hours in it can be billed again. With again there is a new draft with the same content to correct (updateDocument, then sendDocument); what the customer paid already counts for that one, otherwise it goes back to them. When something on it is only wrong, take correctInvoice: that needs one yes for both papers."},
		b.cancel, asks(b.askCancel), reads(b, b.readCancel), op.Try(func(ctx context.Context, in cancelIn) error {
			_, err := b.canCancel(ctx, in.ID)
			return err
		}))
	op.Add(b.R, op.Op{Name: "writeOff", Kind: op.Reach, Rare: true, Title: text("Rechnung aufgegeben", "Gave up on an invoice"), Does: text("Rechnung aufgeben", "Give up on an invoice"),
		About: "An open invoice will not be paid any more: it leaves the open ones, and the tax advisor gets the booking that brings the tax back. When money comes after all, it is matched like any other."},
		b.writeOff, asks(b.askWriteOff), rehearse(b, b.writeOff))
}

func (b *Books) writeOff(ctx context.Context, in paperID) (DocumentView, error) {
	d, err := b.document(ctx, in.ID)
	if err != nil {
		return DocumentView{}, err
	}
	if d.Kind != sales.Invoice || d.State != open {
		return DocumentView{}, notOpen()
	}
	store.Note(ctx, ref("document", d.ID), b.noted(d))
	err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		if err := b.DB.Update(ctx, "document", d.ID, store.Set{"state": lost}); err != nil {
			return err
		}
		if err := b.lose(ctx, d, d.Gross-d.Paid, b.Today()); err != nil {
			return err
		}
		return b.drop(ctx, ref("document", d.ID))
	})
	if err != nil {
		return DocumentView{}, err
	}
	return b.view(ctx, d.ID)
}

func notOpen() error {
	return fault.New(409, "not-open", "Hier ist nichts mehr offen. | Das Papier ist bezahlt, storniert oder noch ein Entwurf. | Unter Einnahmen steht, wie es damit steht.", "Nothing is open here any more. | The paper is paid, cancelled or still a draft. | The page Income says where it stands.")
}

func issuedStays(d Document) error {
	if d.Brought {
		return d.notOurs()
	}
	if d.Kind == sales.Quote {
		return fault.New(409, "issued", "Dieses Angebot liegt schon beim Kunden. | Was dort ankam, soll auch hier so bleiben. | Mach eine Kopie und ändere die.", "The customer already has this quote. | What they got should stay the same here. | Make a copy and change that.").Then("copyDocument")
	}
	return fault.New(409, "issued", "Diese Rechnung ist schon ausgestellt. | Das Gesetz verbietet, sie noch zu ändern oder zu löschen. | Berichtige sie: Du änderst einen Entwurf, und der Kunde bekommt das Storno und die richtige Rechnung in einer Mail.", "This invoice is already issued. | The law does not allow changing or deleting it. | Correct it: you change a draft, and the customer gets the cancellation and the right invoice in one mail.").Then("correctInvoice")
}

// notOurs is for what one can only do with a paper that was written here.
func (d Document) notOurs() error {
	if !d.Brought {
		return nil
	}
	return fault.New(409, "brought-along", "Diese Rechnung hat euer früheres Programm geschrieben. | Hier steht sie nur, damit ihr Geld ankommt. Ihr Papier und ihre Steuer liegen dort. | Mach es dort, und nimm sie hier von der Liste, wenn sie nicht mehr gilt.", "This invoice was written by the program you used before. | It is here only so that its money arrives. Its paper and its tax are there. | Do it there, and take it off the list here if it no longer holds.").Then("removeBrought")
}

func (b *Books) document(ctx context.Context, id int64) (Document, error) {
	d, err := store.One[Document](ctx, b.DB, documentCols+`WHERE id=?`, id)
	if err != nil {
		return d, fault.Missing("Dieses Papier", "This paper").With(err)
	}
	return d, nil
}

// create writes a new draft. more sets columns a person does not choose, such as the contract it comes from.
func (b *Books) create(ctx context.Context, in Draft, more store.Set) (id int64, err error) {
	if in.Kind != sales.Quote {
		in.Kind = sales.Invoice
	}
	err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		if in.Partner == 0 && in.Customer.Name != "" {
			p, err := b.meet(ctx, PartnerInfo{Party: in.Customer})
			if err != nil {
				return err
			}
			in.Partner = p.ID
		}
		if in.Partner == 0 && in.Project != 0 {
			p, err := b.project(ctx, in.Project)
			if err != nil {
				return err
			}
			in.Partner = p.Partner
		}
		if err := b.assume(ctx, &in); err != nil {
			return err
		}
		if id, err = b.DB.Insert(ctx, "document", store.Set{"kind": in.Kind, "state": draft, "day": b.Today().String(), "doc": "{}", "at": b.stamp()}); err != nil {
			return err
		}
		return b.save(ctx, id, in, more)
	})
	return id, err
}

// meet finds a partner by what is known about them and adds what is new, or makes a new one.
func (b *Books) meet(ctx context.Context, in PartnerInfo) (Partner, error) {
	p, _, err := b.sameOrNew(ctx, in)
	if err != nil {
		return p, err
	}
	return b.addTo(ctx, p, in)
}

// meetSupplier is meet for who sent a bill.
func (b *Books) meetSupplier(ctx context.Context, in PartnerInfo) (Partner, error) {
	p, _, err := b.sameSupplier(ctx, in)
	if err != nil {
		return p, err
	}
	return b.addTo(ctx, p, in)
}

// addTo adds to a partner what was not known before.
func (b *Books) addTo(ctx context.Context, p Partner, in PartnerInfo) (Partner, error) {
	var err error
	info := p.info()
	fresh := Change(in)
	if p.ID == 0 {
		info.Lang = b.speaks(in) // the CRM may know the country of whom we had only the name
	} else {
		// What we know already stays: this only fills what was empty.
		have := Change(info)
		merge(fresh.raw, have.raw)
	}
	if info, err = fresh.On(info); err != nil {
		return p, err
	}
	if p.ID != 0 && fmt.Sprint(info) == fmt.Sprint(p.info()) {
		return p, nil
	}
	// An address out of a stranger's bill or from an AI: the next thing that goes there is shown first.
	if p.ID != 0 && info.Party.Email != p.Party.Email && who.From(ctx).Via != who.Page {
		if err := b.unsure(ctx, p.ID, true); err != nil {
			return p, err
		}
	}
	return b.savePartner(ctx, p.ID, info)
}

// save writes a draft: what the person said stays apart from what follows by itself.
func (b *Books) save(ctx context.Context, id int64, in Draft, more store.Set) error {
	now, err := b.document(ctx, id)
	if err != nil {
		return err
	}
	c, err := b.company(ctx)
	if err != nil {
		return err
	}
	var p Partner
	if in.Partner == 0 && in.Customer.Name != "" {
		if p, err = b.meet(ctx, PartnerInfo{Party: in.Customer}); err != nil {
			return err
		}
		in.Partner = p.ID
	} else if in.Partner != 0 {
		if p, err = b.partner(ctx, in.Partner); err != nil {
			return err
		}
	}
	d := sales.Doc{Kind: in.Kind, Lang: in.Lang, Title: strings.TrimSpace(in.Title), Intro: strings.TrimSpace(in.Intro), Outro: strings.TrimSpace(in.Outro), Order: in.Order,
		Date: in.Date, From: in.From, To: in.To, Due: in.Due, Early: in.Early, Lines: in.Lines}
	switch {
	case in.Kind == sales.Quote:
		d.Down = min(max(0, in.Down), 10000)
	case in.Step == sales.Part, in.Step == sales.Final:
		d.Step = in.Step
	}
	if in.Kind == sales.Invoice {
		d.Sheet = sheetOf(in.Sheet)
	}
	if d.With, err = b.enclosures(ctx, now.Partner, in.With); err != nil {
		return err
	}
	if now.Paid != 0 && now.Step != d.Step {
		return fault.New(409, "step-stays", "Das bleibt, was es war. | Auf der stornierten Rechnung ist schon Geld eingegangen, und das ist als "+paper.NameOf(sales.Invoice, now.Step, "de")+" gebucht. | Lösch den Entwurf, dann geht das Geld zurück, und schreib die Rechnung neu.", "This stays what it was. | Money came in on the cancelled invoice, and it is booked as "+paper.NameOf(sales.Invoice, now.Step, "en")+". | Delete the draft, then the money goes back, and write the invoice again.").Then("deleteDraft")
	}
	if in.Contact != p.Party.Contact {
		d.Buyer.Contact = in.Contact
	}
	if !d.To.IsZero() && d.To.Before(d.From.Time) {
		d.From, d.To = d.To, d.From
	}
	if d.Lines == nil {
		d.Lines = []sales.Line{}
	}
	if err := units(d.Lines); err != nil {
		return err
	}
	if err := b.allOf(c, p, &d, in); err != nil {
		return err
	}
	for i := range d.Lines {
		l := &d.Lines[i]
		if math.Abs(float64(l.Price)*float64(l.Qty)) > 1e16 { // a hundred billion: beyond that the sums are wrong
			return fault.Bad("So große Beträge kann ich nicht rechnen. | Menge mal Preis ist mehr, als eine Rechnung fassen kann. | Sieh beides noch einmal durch.", "I cannot work with sums that big. | Quantity times price is more than an invoice can hold. | Look both over once more.")
		}
		l.Title, l.Text = strings.TrimSpace(l.Title), strings.TrimSpace(l.Text)
		then := b.forSale(c, d)
		if l.Unit = sales.UnitOf(l.Unit).Key; l.Vat == b.auto(then, p, *l) || l.Vat == vat.SmallTrade && !then.Tax.Small {
			l.Vat = "" // what the rule says anyway follows the customer from now on
		}
	}
	was := now.Doc
	now.Kind, now.Step, now.Partner, now.Project, now.Doc = d.Kind, d.Step, in.Partner, in.Project, b.fill(c, p, d)
	if id, ok := more["quote"].(int64); ok {
		now.Quote = id
	}
	if id, ok := more["replaces"].(int64); ok {
		now.Replaces = id
	}
	if _, still, err := b.corrects(ctx, now); err != nil {
		return err
	} else if still && in.Kind == sales.Quote { // a quote takes no invoice's place
		now.Replaces, more = 0, store.Set{"replaces": nil}
	}
	if err := b.passOn(ctx, now, d.Lines); err != nil {
		return err
	}
	if err := b.whatCame(ctx, &now); err != nil {
		return err
	}
	full := now.Doc
	net, gross := full.Totals().Own()
	s := store.Set{"kind": d.Kind, "step": d.Step, "doc": d, "partner": null(in.Partner), "project": null(in.Project), "title": d.Title, "net": net, "gross": gross, "day": full.Date.String(), "due": full.Due.String()}
	assumed, said := b.assumedNow(ctx, c, p, d, was, now, in)
	s["assumed"], s["said"], s["guessed"] = assumed, said, guessed(now.Guessed, assumed, d, said)
	for k, v := range more {
		s[k] = v
	}
	store.Note(ctx, ref("document", id), strings.TrimSpace(text(paper.NameOf(d.Kind, d.Step, "de"), paper.NameOf(d.Kind, d.Step, "en")).Both()+" "+p.Name))
	return b.DB.Update(ctx, "document", id, s)
}

func null(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// auto is the tax the rule gives a line.
func (b *Books) auto(c Company, p Partner, l sales.Line) vat.Key {
	goods := false
	switch l.Unit {
	case "piece", "kg", "l", "m", "m2", "m3", "kwh":
		goods = true
	}
	return vat.For(vat.Sale{Small: c.Tax.Small, Country: p.Party.Country, VatID: p.Party.VatID, Goods: goods, Usual: c.Tax.Usual})
}

// fill makes a draft whole as it would go out today.
func (b *Books) fill(c Company, p Partner, d sales.Doc) sales.Doc {
	t := c.terms(p)
	contact := d.Buyer.Contact
	d.Seller, d.Buyer = c.Seller, p.Party
	if contact != "" {
		d.Buyer.Contact = contact
	}
	if p.Customer != 0 {
		d.Buyer.Number = itoa(p.Customer)
	}
	if d.Lang == "" {
		if d.Lang = p.Lang; d.Lang == "" {
			d.Lang = "de"
		}
	}
	if d.Date.IsZero() {
		d.Date = b.Today()
	}
	if d.Kind == sales.Quote {
		d.Early = sales.Early{}
		if d.Due.IsZero() {
			d.Due = d.Date.Plus(c.QuoteDays)
		}
	} else {
		if d.Due.IsZero() {
			d.Due = d.Date.Plus(t.Days)
		}
		if d.Early.IsZero() {
			d.Early = t.Early
		}
		if d.Step == sales.Part { // its tax is booked with the money, a discount belongs on the last invoice
			d.Early = sales.Early{}
		}
	}
	if d.Intro == "" {
		d.Intro = usualIntro(d)
	}
	d.Lines = append([]sales.Line{}, d.Lines...)
	then := b.forSale(c, d)
	for i := range d.Lines {
		if d.Lines[i].Vat == "" {
			d.Lines[i].Vat = b.auto(then, p, d.Lines[i])
		}
	}
	return d
}

func usualIntro(d sales.Doc) string {
	switch {
	case d.Kind == sales.Quote && d.Lang == "en":
		return "thank you for your interest. This is what we offer:"
	case d.Kind == sales.Quote:
		return "vielen Dank für Ihre Anfrage. Das bieten wir Ihnen an:"
	case d.Step == sales.Part && d.Lang == "en":
		return "thank you for your order. As agreed, we ask for this progress payment:"
	case d.Step == sales.Part:
		return "vielen Dank für Ihren Auftrag. Wie vereinbart bitten wir um diesen Abschlag:"
	case d.Step == sales.Final && d.Lang == "en":
		return "the work is done, thank you for your trust. This is our final invoice:"
	case d.Step == sales.Final:
		return "die Arbeit ist abgeschlossen, vielen Dank für Ihr Vertrauen. Hier ist unsere Schlussrechnung:"
	case d.Lang == "en":
		return "thank you for your trust. For our work we charge:"
	}
	return "vielen Dank für Ihr Vertrauen. Für unsere Leistung berechnen wir:"
}

// whole is the paper as it went out, or as it would go out today.
func (b *Books) whole(ctx context.Context, d Document) (Document, Company, Partner, error) {
	c, err := b.company(ctx)
	if err != nil {
		return d, c, Partner{}, err
	}
	var p Partner
	if d.Partner != 0 {
		if p, err = b.partner(ctx, d.Partner); err != nil {
			return d, c, p, err
		}
	}
	if d.IssuedAt == "" {
		d.Doc = b.fill(c, p, d.Doc)
		if err := b.whatCame(ctx, &d); err != nil {
			return d, c, p, err
		}
		if d.Doc.Sheet != "" {
			from, err := b.holder(ctx, d)
			if err != nil {
				return d, c, p, err
			}
			n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM worked WHERE document=?`, from)
			if err != nil {
				return d, c, p, err
			}
			if n == 0 {
				d.Doc.Sheet = "" // no hours, no list
			}
		}
		d.Net, d.Gross = d.Doc.Totals().Own()
		d.Day, d.Due = d.Doc.Date.String(), d.Doc.Due.String()
	}
	d.Takes, err = b.takes(ctx, d)
	return d, c, p, err
}

func (b *Books) view(ctx context.Context, id int64) (DocumentView, error) {
	d, err := b.document(ctx, id)
	if err != nil {
		return DocumentView{}, err
	}
	d, c, p, err := b.whole(ctx, d)
	if err != nil {
		return DocumentView{}, err
	}
	v := DocumentView{Document: d, Totals: d.Doc.Totals(), Mail: b.letter(c, p, d)}
	if d.IssuedAt == "" {
		v.Usual = b.auto(b.forSale(c, d.Doc), p, sales.Line{})
		for _, g := range b.gaps(c, p, d) {
			v.Gaps = append(v.Gaps, b.gap(ctx, g))
		}
		if slices.Contains(d.Assumed, assumedLast) {
			if x, ok, err := b.lastTo(ctx, d.Partner); err != nil {
				return v, err
			} else if ok && len(d.Doc.Lines) > 0 && x.Line.Title == d.Doc.Lines[0].Title && x.Line.Price == d.Doc.Lines[0].Price {
				v.Like = &x
			}
		}
	}
	if v.Correction, err = b.correction(ctx, id); err != nil {
		return v, err
	}
	if v.Payments, err = store.All[Payment](ctx, b.DB, paymentCols+`WHERE document=? ORDER BY day, id`, id); err != nil {
		return v, err
	}
	if v.Reminders, err = store.All[Reminder](ctx, b.DB, `SELECT id, document, level, day, until, extra, file, at FROM reminder WHERE document=? ORDER BY level`, id); err != nil {
		return v, err
	}
	if v.Letters, err = b.letters(ctx, id); err != nil {
		return v, err
	}
	if v.Mails, err = store.All[Sent](ctx, b.DB, sentCols+`WHERE ref=?1 OR EXISTS (SELECT 1 FROM json_each(also) WHERE value=?1) ORDER BY id`, ref("document", id)); err != nil {
		return v, err
	}
	for i, m := range v.Mails {
		v.Mails[i].Soon = m.Back == "full" && m.Tries < fullTries && !m.Again
	}
	if v.Agreed, err = b.agreedOn(ctx, v.Document); err != nil {
		return v, err
	}
	job := int64(0) // a project billed in steps: its parts and its final invoice belong together
	if d.Step != "" && d.Quote == 0 {
		job = d.Project
	}
	if v.Related, err = b.documents(ctx, `d.id<>?1 AND (d.id IN (?2,?3,?4,?5) OR d.quote=?1 OR d.refers=?1 OR d.merged=?1 OR d.replaces=?1 OR ?2<>0 AND d.quote=?2 OR ?6<>0 AND d.project=?6 AND d.step<>'')`, id, d.Quote, d.Refers, d.Merged, d.Replaces, job); err != nil {
		return v, err
	}
	if v.Job, err = b.job(ctx, d); err != nil {
		return v, err
	}
	if v.Given, err = store.One[amount.Cents](ctx, b.DB, `SELECT coalesce(sum(sum),0) FROM loss WHERE document=?`, id); err != nil {
		return v, err
	}
	from, err := b.holder(ctx, d)
	if err != nil {
		return v, err
	}
	if v.Costs, err = store.One[int](ctx, b.DB, `SELECT count(*) FROM expense WHERE billed=?`, from); err != nil {
		return v, err
	}
	if v.More, err = b.more(ctx, c, d, false); err != nil {
		return v, err
	}
	minutes, err := store.One[int](ctx, b.DB, `SELECT coalesce(sum(minutes),0) FROM worked WHERE document=?`, from)
	if err != nil {
		return v, err
	}
	v.Hours = hours(minutes)
	if due, err := sales.ParseDay(d.Due); err == nil && !due.IsZero() && d.Kind == sales.Invoice && d.State == open {
		v.Late = max(0, due.Until(b.Today()))
	}
	return v, b.withLink(ctx, c, p, &v)
}

// nameOf is what a person calls it: "Rechnung 2026-017, Weber GmbH".
// noted is how the log names a paper: whoever reads it later gets it in their language.
func (b *Books) noted(d Document) string { return text(b.nameIn(d, "de"), b.nameIn(d, "en")).Both() }

func (b *Books) nameIn(d Document, lang string) string {
	n := paper.NameOf(d.Kind, d.Step, lang)
	if d.Number != "" {
		n += " " + d.Number
	}
	name := d.Doc.Buyer.Name
	if name == "" && d.Partner != 0 {
		if p, err := b.partner(context.Background(), d.Partner); err == nil {
			name = p.Name
		}
	}
	if name != "" {
		n += text(" an ", " to ").In(lang) + name
	}
	return n
}

// letter is the mail a paper goes out with.
func (b *Books) letter(c Company, p Partner, d Document) Mail {
	l := d.Doc.Lang
	de := l != "en"
	who := ""
	if d.Doc.Buyer.Contact != "" {
		who = " " + d.Doc.Buyer.Contact
	}
	pick := func(a, b string) string {
		if de {
			return a
		}
		return b
	}
	number := d.Number
	if number == "" {
		number = "…"
	}
	what := paper.NameOf(d.Kind, d.Step, l) + " " + number
	m := Mail{To: p.Party.Email, Subject: what + pick(" von ", " from ") + c.Seller.Name}
	if d.SentTo != "" {
		m.To = d.SentTo
	}
	money := d.Doc.Totals().Due.Text(l, "EUR")
	about := ""
	if d.Doc.Title != "" {
		about = pick(" für „"+d.Doc.Title+"“", " for \""+d.Doc.Title+"\"")
	}
	var body string
	switch d.Kind {
	case sales.Quote:
		body = pick(fmt.Sprintf("anbei unser Angebot %s%s über %s. Es gilt bis %s.\n\nPasst es so? Eine kurze Antwort genügt, dann legen wir los. Wenn etwas anders sein soll, schreiben Sie uns einfach.", number, about, money, d.Doc.Due.Text(l)),
			fmt.Sprintf("please find attached our quote %s%s. It comes to %s and is good until %s.\n\nDoes it suit you? A short reply is enough and we start. If something should be different, just write to us.", number, about, money, d.Doc.Due.Text(l)))
	case sales.Cancellation:
		body = pick(fmt.Sprintf("anbei die Stornorechnung %s. Sie hebt unsere Rechnung %s vollständig auf, zu zahlen ist dafür nichts mehr.", number, d.Doc.Refers),
			fmt.Sprintf("please find attached cancellation %s. It takes back our invoice %s in full, nothing is left to pay for it.", number, d.Doc.Refers))
	default:
		body = pick("anbei unsere "+what+about, "please find attached our "+strings.ToLower(what)+about) + b.owed(d, money)
	}
	m.Text = pick("Guten Tag", "Hello") + who + ",\n\n" + b.invite(c, p, d, body) + "\n\n" + b.goodbye(c, l)
	return m
}

// owed is what a mail says about the money of an invoice.
func (b *Books) owed(d Document, money string) string {
	l, t := d.Doc.Lang, d.Doc.Totals()
	until := d.Doc.Due.Text(l)
	s := text(" über "+money+", zahlbar bis "+until+".", ". It comes to "+money+", due by "+until+".")
	thanks := text("Vielen Dank für die gute Zusammenarbeit.", "Thank you for working with us.")
	off := t.Before + d.Doc.Paid
	switch {
	case off > 0 && t.Due <= 0:
		s = text(". Was Sie schon bezahlt haben, deckt sie ganz, es ist nichts mehr offen.", ". What you have paid already covers it in full, nothing is left to pay.")
	case off > 0:
		s = text(". Was Sie schon bezahlt haben, ist abgezogen. Es bleiben "+money+", zahlbar bis "+until+".", ". What you have paid already is taken off. "+money+" is left, due by "+until+".")
	case d.Step == sales.Part:
		thanks = text("Die Schlussrechnung zieht diesen Abschlag wieder ab.", "The final invoice will take this payment off.")
	}
	if d.Doc.Refers != "" {
		s = text(s.De+" Sie ersetzt die Rechnung "+d.Doc.Refers+".", s.En+" It replaces invoice "+d.Doc.Refers+".")
		if d.Takes != nil && d.Takes.Along {
			s = text(s.De+" Die Stornorechnung dazu liegt bei.", s.En+" The cancellation of that one is attached too.")
		}
	}
	return s.In(l) + "\n\n" + thanks.In(l)
}

type sendIn struct {
	ID      int64  `json:"id" named:"paper"`
	To      string `json:"to,omitempty" jsonschema:"another address than the customer's"`
	Subject string `json:"subject,omitempty"`
	Text    string `json:"text,omitempty" jsonschema:"the mail's text; … in it becomes the number, {link} the address of the customer's own page for it"`
}

// firstAddress keeps the first mail address someone gives for a customer: it is theirs.
func (b *Books) firstAddress(ctx context.Context, p Partner, to string) error {
	if p.ID == 0 || p.Party.Email != "" {
		return nil
	}
	info := p.info()
	info.Party.Email = to
	_, err := b.savePartner(ctx, p.ID, info)
	return err
}

func noAddress(name string) error {
	return fault.New(409, "no-address",
		"Wohin soll das gehen? | Bei "+name+" steht noch keine Mailadresse. | Schreib die Adresse dazu, dann geht es los.",
		"Where should this go? | There is no mail address for "+name+" yet. | Add the address and off it goes.").Then("savePartner")
}

// canGo says what keeps a paper from going out by mail. What is missing on it is said before the address.
func (b *Books) canGo(ctx context.Context, c Company, p Partner, d Document, to string) error {
	if err := b.canMail(); err != nil {
		return err
	}
	if d.IssuedAt == "" {
		d.Doc.Buyer.Email = cmp.Or(d.Doc.Buyer.Email, to) // it becomes theirs in a moment
		if g := b.gaps(c, p, d); len(g) > 0 {
			return b.notReady(ctx, g)
		}
	}
	if to == "" {
		return noAddress(d.Doc.Buyer.Name)
	}
	return nil
}

// whereTo is the address a paper goes to when an AI names none and the customer has none here: of whom the CRM
// knows there, the one we were last in touch with. It stands on the card before anybody says yes, with the others
// beside it.
func (b *Books) whereTo(ctx context.Context, in sendIn) string {
	d, err := b.document(ctx, in.ID)
	if in.To != "" || err != nil || d.Partner == 0 || d.SentTo != "" {
		return in.To
	}
	if p, err := b.partner(ctx, d.Partner); err == nil {
		if l := b.contacts(ctx, p); len(l) > 0 {
			return l[0].Email
		}
	}
	return in.To
}

// complete keeps an AI from asking for a yes that then does nothing: it hears what is missing instead.
func (b *Books) complete(ctx context.Context, in sendIn, mail bool) error {
	d, err := b.document(ctx, in.ID)
	if err == nil {
		err = d.notOurs()
	}
	if err != nil {
		return err
	}
	if err := b.canTakePlace(ctx, d); err != nil {
		return err
	}
	d, c, p, err := b.whole(ctx, d)
	switch {
	case err != nil:
		return err
	case mail:
		return b.canGo(ctx, c, p, d, cmp.Or(strings.TrimSpace(in.To), b.letter(c, p, d).To))
	case d.IssuedAt == "":
		if g := b.gaps(c, p, d); len(g) > 0 {
			return b.notReady(ctx, g)
		}
	}
	return nil
}

func (b *Books) canMail() error {
	if b.Cell.Post == nil && !b.Demo {
		return fault.New(409, "no-mail",
			"Ich kann noch keine Mails verschicken. | In der Zelle ist dafür noch kein Mailserver eingeschaltet. | Stell das Papier aus und lade es herunter, oder schalte Mail in der Plattform ein.",
			"I cannot send mail yet. | The cell has no mail server switched on for it. | Issue the paper and download it, or switch mail on in the platform.").Then("issueDocument")
	}
	return nil
}

// mailWith is the mail a paper goes out with, in somebody's own words where they have some.
func (b *Books) mailWith(c Company, p Partner, d Document, in sendIn) Mail {
	m, number := b.letter(c, p, d), cmp.Or(d.Number, "…")
	if in.Subject != "" {
		m.Subject = strings.ReplaceAll(in.Subject, "…", number)
	}
	if in.Text != "" {
		m.Text = strings.ReplaceAll(in.Text, "…", number)
	}
	m.Text = b.linked(c, d, m.Text)
	return m
}

// send issues what is still a draft and mails it.
func (b *Books) send(ctx context.Context, in sendIn) (DocumentView, error) {
	before, err := b.document(ctx, in.ID)
	if err == nil {
		err = before.notOurs()
	}
	if err != nil {
		return DocumentView{}, err
	}
	b.once.Lock()
	defer b.once.Unlock()
	if err := b.asSeen(ctx, "sendDocument", []string{ref("document", in.ID)}, in.ID); err != nil {
		return DocumentView{}, err
	}
	d, err := b.document(ctx, in.ID)
	if err != nil {
		return DocumentView{}, err
	}
	if d.SentAt != before.SentAt {
		return b.view(ctx, d.ID) // somebody else pressed it at the same moment
	}
	d, c, p, err := b.whole(ctx, d)
	if err != nil {
		return DocumentView{}, err
	}
	fresh := d.IssuedAt == ""
	to := strings.TrimSpace(in.To)
	if to == "" {
		to = b.letter(c, p, d).To
	}
	if d.SentAt != "" && d.SentTo == to && in.Subject+in.Text == "" && b.Now().Sub(store.Parse(d.SentAt)) < time.Minute {
		return b.view(ctx, d.ID) // the same press once more: nobody sends the same mail twice within a minute
	}
	if err := b.canGo(ctx, c, p, d, to); err != nil {
		return DocumentView{}, err
	}
	if fresh { // an act of its own: what was not sent in the end must not stand in the log as sent
		err := b.DB.Do(store.Begin(ctx, &store.Act{Op: "issueDocument", Title: issuedTitle, Counter: "cancelInvoice"}), func(ctx context.Context, _ *store.Tx) error {
			if err := b.firstAddress(ctx, p, to); err != nil {
				return err
			}
			return b.issue(ctx, d.ID)
		})
		if err != nil {
			return DocumentView{}, err
		}
		if d, err = b.document(ctx, d.ID); err != nil {
			return DocumentView{}, err
		}
	}
	old, also, elsewhere, err := b.alsoGoes(ctx, d)
	if err != nil {
		return DocumentView{}, err
	}
	if d.Takes, err = b.takes(ctx, d); err != nil {
		return DocumentView{}, err
	}
	m := b.mailWith(c, p, d, in)
	files := append([]int64{d.PDF, d.XML}, also...)
	for _, e := range d.Doc.With {
		files = append(files, e.File)
	}
	about := Sent{Kind: mailPaper, Ref: ref("document", d.ID), Name: d.Doc.Buyer.Contact, About: b.noted(d)}
	if len(also) > 0 {
		about.Also = []string{ref("document", old.ID)}
	}
	m.To = to
	ctx = firm(ctx)
	if err := b.mail(ctx, about, m, files...); err != nil {
		return DocumentView{}, unsent(b.nameIn(d, "de"), b.nameIn(d, "en"), to, err)
	}
	gone := []int64{d.ID}
	if len(also) > 0 {
		gone = append(gone, old.ID)
	}
	for _, id := range gone {
		if err := b.DB.Update(ctx, "document", id, store.Set{"sent_at": b.stamp(), "sent_to": to}); err != nil {
			return DocumentView{}, err
		}
	}
	if elsewhere != "" { // it went to the wrong customer, and they hear that it no longer holds
		if err := b.mailCancellation(ctx, old.ID, elsewhere); err != nil {
			return DocumentView{}, err
		}
	}
	if err := b.agreed(ctx, d.Partner); err != nil {
		return DocumentView{}, err
	}
	return b.view(ctx, d.ID)
}

// issuedTitle is what the log says of a paper that got its number.
var issuedTitle = text("Papier ausgestellt", "Issued a paper")

// unsent says that something is ready and did not leave. Trying again helps when the mail server was busy,
// and never when it does not take the address.
func unsent(de, en, to string, err error) error {
	f := fault.Of(err)
	if undeliverable(err) && f.Code == "mail-refused" {
		return fault.New(409, "address-refused",
			de+" ist fertig, aber noch nicht verschickt. | Der Mailserver nimmt nichts für "+to+" an. Meist ist die Adresse falsch geschrieben, oder es gibt sie nicht mehr. | Prüf die Adresse und verschick es dann noch einmal.",
			en+" is ready, but not sent yet. | The mail server takes nothing for "+to+". Mostly the address is misspelled, or it is gone. | Check the address, then send it again.").Then("savePartner").With(f)
	}
	if f.Code == "mail-too-big" {
		return f
	}
	return fault.New(502, "not-sent",
		de+" ist fertig, aber noch nicht verschickt. | Der Mailserver hat sie nicht angenommen. Nichts ist verloren. | Versuch es gleich noch einmal, oder lade das PDF herunter.",
		en+" is ready, but not sent yet. | The mail server did not take it. Nothing is lost. | Try again in a moment, or download the PDF.").With(f)
}

// gaps is what is missing before a paper may go out, also for the form the customer wants it in.
func (b *Books) gaps(c Company, p Partner, d Document) []sales.Gap {
	g := d.Doc.Gaps()
	if d.Kind != sales.Quote && c.terms(p).Format == string(einvoice.XRechnung) {
		for _, x := range d.Doc.Authority() {
			if !slices.ContainsFunc(g, func(o sales.Gap) bool { return o.Name == x.Name }) {
				g = append(g, x)
			}
		}
	}
	return g
}

func (b *Books) notReady(ctx context.Context, gaps []sales.Gap) error {
	var de, en []string
	for _, g := range gaps {
		w := gapWords(g)
		de, en = append(de, w.De), append(en, w.En)
	}
	next := map[string]string{"company": "updateCompany", "customer": "savePartner", "document": "updateDocument"}[gaps[0].Where]
	if gaps[0].Name == "seller-iban" && byAI(ctx) {
		next = "confirmCompany"
	}
	return fault.New(409, "not-ready",
		"Das Papier ist noch nicht ganz fertig. | "+strings.Join(de, " ")+" | Ergänze das, dann kann es raus.",
		"The paper is not quite ready yet. | "+strings.Join(en, " ")+" | Add that, then it can go out.").Then(next)
}

// issue turns a draft into the paper that stays: number, day, PDF and e-invoice. It runs in a
// transaction, so a number is only used up when all of it worked.
func (b *Books) issue(ctx context.Context, id int64) error {
	d, err := b.document(ctx, id)
	if err != nil {
		return err
	}
	if d.IssuedAt != "" {
		return nil
	}
	if d, err = b.inItsPlace(ctx, d); err != nil {
		return err
	}
	d, c, p, err := b.whole(ctx, d)
	if err != nil {
		return err
	}
	if gaps := b.gaps(c, p, d); len(gaps) > 0 {
		return b.notReady(ctx, gaps)
	}
	if err := b.oneJob(ctx, d); err != nil {
		return err
	}
	if d.Kind != sales.Quote && p.ID != 0 {
		n, err := b.accountNumber(ctx, p, true)
		if err != nil {
			return err
		}
		d.Doc.Buyer.Number = itoa(n)
	}
	if err := b.write(ctx, c, p, &d); err != nil {
		return err
	}
	st := open
	if d.Kind == sales.Quote {
		st = sent
	}
	err = b.DB.Update(ctx, "document", id, store.Set{"number": d.Number, "doc": d.Doc, "day": d.Doc.Date.String(), "due": d.Doc.Due.String(), "net": d.Net, "gross": d.Gross,
		"pdf": d.PDF, "xml": d.XML, "issued_at": b.stamp(), "state": st, "assumed": []string{}, "guessed": []string{}, "said": 0}) // the yes was to all of it
	if err != nil {
		return err
	}
	store.Note(ctx, ref("document", id), b.noted(d))
	if err := b.drop(ctx, ref("document", id)); err != nil {
		return err
	}
	if d.Kind == sales.Quote {
		return nil
	}
	if d.Step == sales.Final {
		if err := b.merge(ctx, d); err != nil {
			return err
		}
	}
	if err := b.tooMuch(ctx, d); err != nil {
		return err
	}
	if err := b.settle(ctx, id); err != nil {
		return err
	}
	return b.billed(ctx, id)
}

// write gives a paper its number and makes its files.
func (b *Books) write(ctx context.Context, c Company, p Partner, d *Document) error {
	kind := "invoice"
	if d.Kind == sales.Quote {
		kind = "quote"
	}
	var err error
	if d.Number, err = b.number(ctx, c, kind, d.Doc.Date); err != nil {
		return err
	}
	d.Doc.Number = d.Number
	name := paper.NameOf(d.Kind, d.Step, d.Doc.Lang) + " " + d.Number
	alone := d.Kind != sales.Quote && c.terms(p).Format == string(einvoice.XRechnung)
	inside, err := b.along(ctx, c, d, alone)
	if err != nil {
		return err
	}
	var pdf, xml []byte
	if d.Kind == sales.Quote {
		pdf, err = paper.PDF(d.Doc, b.look(ctx, c), nil)
	} else {
		pdf, _, err = paper.Invoice(d.Doc, b.look(ctx, c))
		if err == nil && alone {
			xml, err = einvoice.Write(d.Doc, einvoice.XRechnung, inside...)
		}
	}
	if err != nil {
		return fault.New(500, "no-paper",
			"Das Papier ließ sich nicht schreiben. | Etwas darin nimmt die Form einer E-Rechnung nicht an. Nichts ist verloren, es bleibt ein Entwurf. | Frag mich danach, ich sehe es mir mit dir an.",
			"The paper could not be written. | Something in it does not fit the form of an e-invoice. Nothing is lost, it stays a draft. | Ask me about it, I will look at it with you.").With(err)
	}
	f, err := b.keep(ctx, name+".pdf", pdf)
	if err != nil {
		return err
	}
	d.PDF = f.ID
	if xml != nil {
		if f, err = b.keep(ctx, name+".xml", xml); err != nil {
			return err
		}
		d.XML = f.ID
	}
	return nil
}

func (b *Books) keep(ctx context.Context, name string, data []byte) (files.File, error) {
	return b.Files.Put(ctx, strings.NewReplacer("/", "-", "\\", "-").Replace(name), strings.NewReader(string(data)))
}

type cancelIn struct {
	ID    int64 `json:"id" named:"paper"`
	Again bool  `json:"again,omitempty" jsonschema:"also make a new draft with the same content, to correct it"`
	Quiet bool  `json:"quiet,omitempty" jsonschema:"do not mail the cancellation to the customer"`
	Taxed bool  `json:"taxed,omitempty" jsonschema:"the new draft carries VAT: for an invoice that went out without it as from a small business, though it needs it"`
}

// canCancel is the invoice, or what keeps it from being cancelled.
func (b *Books) canCancel(ctx context.Context, id int64) (Document, error) {
	d, err := b.document(ctx, id)
	if err == nil {
		err = d.notOurs()
	}
	if err != nil {
		return d, err
	}
	if d.Kind != sales.Invoice || (d.State != open && d.State != paid && d.State != lost) {
		return d, fault.New(409, "not-to-cancel", "Das lässt sich nicht stornieren. | Es ist keine ausgestellte Rechnung, oder sie ist schon storniert. | Einen Entwurf kannst du einfach löschen.", "This cannot be cancelled. | It is not an issued invoice, or it is cancelled already. | A draft can simply be deleted.")
	}
	if d.Merged != 0 {
		f, err := b.document(ctx, d.Merged)
		if err != nil {
			return d, err
		}
		return d, fault.New(409, "in-final", "Diese Abschlagsrechnung steckt schon in der Schlussrechnung "+f.Number+". | Was darauf bezahlt wurde, ist dort abgezogen. | Storniere zuerst die Schlussrechnung.", "This progress invoice is in the final invoice "+f.Number+" already. | What was paid on it is taken off there. | Cancel the final invoice first.").Then("cancelInvoice")
	}
	return d, nil
}

// Cancelled is a cancellation and what came of it.
type Cancelled struct {
	Cancellation DocumentView `json:"cancellation"`
	Draft        int64        `json:"draft,omitempty" jsonschema:"the new draft, when it is written again"`
	Carried      amount.Cents `json:"carried,omitempty" jsonschema:"what the customer paid already and now counts for the new draft"`
	Refund       amount.Cents `json:"refund,omitempty" jsonschema:"what the customer paid already and gets back"`
}

func (b *Books) cancel(ctx context.Context, in cancelIn) (Cancelled, error) {
	var out Cancelled
	b.once.Lock()
	defer b.once.Unlock()
	d, err := b.canCancel(ctx, in.ID)
	if err != nil {
		return out, err
	}
	var x int64
	var came amount.Cents
	err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) (err error) {
		x, out.Draft, came, err = b.takeBack(ctx, d.ID, func(ctx context.Context, d Document) (int64, error) {
			if id, err := b.correction(ctx, d.ID); err != nil || id != 0 || !in.Again {
				return id, err // the one they began already keeps its hours and its money
			}
			return b.again(ctx, d, in.Taxed)
		})
		return err
	})
	if err != nil {
		return out, err
	}
	if out.Draft != 0 {
		n, err := b.document(ctx, out.Draft)
		if err != nil {
			return out, err
		}
		if n.Partner == d.Partner {
			out.Carried = came
		}
	}
	out.Refund = came - out.Carried
	if d.SentTo != "" && !in.Quiet && b.canMail() == nil {
		if err := b.mailCancellation(ctx, x, d.SentTo); err != nil {
			return out, err
		}
	}
	out.Cancellation, err = b.view(ctx, x)
	return out, err
}

// again writes an invoice once more as a draft that takes its place.
func (b *Books) again(ctx context.Context, d Document, taxed bool) (int64, error) {
	in := d.draft()
	if taxed {
		c, err := b.company(ctx)
		if err != nil {
			return 0, err
		}
		p, err := b.partner(ctx, d.Partner)
		if err != nil {
			return 0, err
		}
		c.Tax.Small = false
		for i := range in.Lines {
			if l := &in.Lines[i]; l.Vat == vat.SmallTrade {
				l.Vat = b.auto(c, p, *l)
			}
		}
	}
	in.Date, in.Due = sales.Day{}, sales.Day{}
	more := store.Set{"replaces": d.ID}
	if d.Quote != 0 {
		more["quote"] = d.Quote
	}
	if d.Contract != 0 {
		more["contract"] = d.Contract
	}
	return b.create(ctx, in, more)
}

func (b *Books) copy(ctx context.Context, d Document, kind sales.Kind) (int64, error) {
	if kind == sales.Invoice {
		if err := b.taken(ctx, &d); err != nil {
			return 0, err
		}
	}
	in := d.draft()
	in.Date, in.Due, in.Intro, in.Sheet, in.With = sales.Day{}, sales.Day{}, "", "", nil
	for i := range in.Lines {
		in.Lines[i].Bill = 0 // it was passed on once
	}
	more := store.Set{}
	if d.Kind == sales.Invoice { // a copy is a job of its own
		in.Step = ""
	}
	if kind != "" && kind != d.Kind {
		in.Kind, in.Outro = kind, ""
		if kind == sales.Invoice {
			more["quote"] = d.ID
			lines := []sales.Line{}
			for _, l := range in.Lines {
				if !l.Optional {
					lines = append(lines, l)
				}
			}
			in.Lines = lines
			var err error
			if in.Step, err = b.stepOf(ctx, Document{Quote: d.ID}); err != nil {
				return 0, err
			}
			if err := b.agreedTo(ctx, d); err != nil {
				return 0, err
			}
		}
	}
	return b.create(ctx, in, more)
}

// came is the money that really came in on an invoice: what it was let off for paying soon was never paid,
// so nobody gets it back.
func (b *Books) came(ctx context.Context, d Document) (amount.Cents, error) {
	early, err := store.One[amount.Cents](ctx, b.DB, `SELECT coalesce(sum(early),0) FROM payment WHERE document=?`, d.ID)
	return d.Paid - early, err
}

// settle works out again what is paid of a paper, after a payment came or went.
func (b *Books) settle(ctx context.Context, id int64) error {
	d, err := b.document(ctx, id)
	if err != nil {
		return err
	}
	got, err := store.One[amount.Cents](ctx, b.DB, `SELECT coalesce(sum(sum+early),0) FROM payment WHERE document=?`, id)
	if err != nil {
		return err
	}
	s := store.Set{"paid": got}
	if d.Kind == sales.Cancellation {
		o, err := b.document(ctx, d.Refers)
		if err != nil {
			return err
		}
		came, err := b.came(ctx, o)
		if err != nil {
			return err
		}
		got = d.Gross + came - got
		s["paid"] = got
	}
	switch d.State {
	case lost: // money came after all, or went again
		day := b.Today()
		if last, err := store.One[string](ctx, b.DB, `SELECT coalesce(max(day),'') FROM payment WHERE document=?`, id); err != nil {
			return err
		} else if x, _ := sales.ParseDay(last); got > d.Paid && !x.IsZero() {
			day = x
		}
		if err := b.lose(ctx, d, max(0, d.Gross-got), day); err != nil {
			return err
		}
		if got >= d.Gross {
			s["state"] = paid
		}
	case open, paid:
		s["state"] = open
		if got == d.Gross || d.Kind == sales.Invoice && got > d.Gross {
			s["state"] = paid
		}
	}
	if err := b.DB.Update(ctx, "document", id, s); err != nil || d.State != cancelled {
		return err
	}
	// What was not theirs after all is not paid back to them either.
	back, err := store.All[int64](ctx, b.DB, `SELECT id FROM document WHERE refers=? AND kind='cancellation'`, id)
	for _, x := range back {
		if err := b.settle(ctx, x); err != nil {
			return err
		}
	}
	return err
}
