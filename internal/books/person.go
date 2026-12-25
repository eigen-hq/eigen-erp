package books

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// What the books have about somebody, and how long the law wants it: a customer or supplier who is a person,
// the one we write to at a company, a colleague who gets money back. The kit makes the copy, the look at what
// would go, the deleting and the answer of it. An offer nobody took goes at once; an invoice stays eight years.

// How long the law wants what, counted from the end of the year it is from (§ 147 (3) and (4) AO, § 14b UStG).
const (
	proofYears  = 8 // invoices, bills, movements on the account
	letterYears = 6 // offers somebody took, contracts, what was written about them
)

var (
	taxWants  = text("Das Steuerrecht will Rechnungen, Belege und Kontobewegungen acht Jahre lang (§\u00a0147\u00a0AO).", "Tax law wants invoices, bills and bank transactions for eight years (§\u00a0147\u00a0AO).")
	lawWants  = text("Das Steuer- und Handelsrecht will Geschäftsbriefe sechs Jahre lang (§\u00a0147\u00a0AO, §\u00a0257\u00a0HGB).", "Tax and commercial law want business letters for six years (§\u00a0147\u00a0AO, §\u00a0257\u00a0HGB).")
	nameOnIt  = text("Name, Anschrift und Konto stehen auf den Belegen, die bleiben müssen.", "The name, the address and the account stand on the papers that have to stay.")
	jobBilled = text("Eine Rechnung, die bleiben muss, gehört dazu.", "An invoice that has to stay belongs to it.")
)

// Periods is how long the books keep what is in them about people.
func Periods() []app.Period {
	after := func(years int) words.T {
		return text(fmt.Sprintf("mindestens %d Jahre", years), fmt.Sprintf("at least %d years", years))
	}
	return []app.Period{
		{What: text("Rechnungen, Belege und Kontobewegungen", "Invoices, bills and bank transactions"), Until: after(proofYears),
			Why: text("So will es §\u00a0147\u00a0AO, gezählt ab dem Ende des Jahres. Bittet jemand um Löschung, gehen sie danach von selbst.", "§\u00a0147\u00a0AO wants it, counted from the end of the year. Where somebody asks to be deleted, they go by themselves after that.")},
		{What: text("Angenommene Angebote, Verträge und was dazu geschrieben wurde", "Offers that were accepted, contracts and what was written about them"), Until: after(letterYears),
			Why: text("Das sind Geschäftsbriefe (§\u00a0147\u00a0AO, §\u00a0257\u00a0HGB). Auch sie gehen danach von selbst, wenn jemand um Löschung bittet.", "These are business letters (§\u00a0147\u00a0AO, §\u00a0257\u00a0HGB). They too go by themselves after that where somebody asks to be deleted.")},
		{What: text("Entwürfe, Angebote ohne Auftrag, Telefonnummern und Notizen", "Drafts, offers nobody took, phone numbers and notes"), Until: text("bis sie jemand löscht", "until somebody deletes them"),
			Why: text("Bittet jemand um Löschung, gehen sie sofort.", "Where somebody asks to be deleted, they go at once.")},
	}
}

// PersonRef says in what form the operations about a person name one.
const PersonRef = "partner/12, from listPartners"

// pile gathers what is alike and goes on the same day: one part of what there is about somebody.
type pile struct {
	app.Part
	rank  int
	lines [][]any
}

type piles map[string]*pile

// on is the pile for this kind that stays until then; empty: it goes as soon as somebody asks.
func (l piles) on(rank int, what, why words.T, until string, head ...words.T) *pile {
	key := fmt.Sprint(rank, "/", until)
	p := l[key]
	if p == nil {
		p = &pile{rank: rank, Part: app.Part{What: what, Until: until, Head: head, Rows: map[string][]int64{}}}
		if until != "" {
			p.Why = why
		}
		l[key] = p
	}
	return p
}

func (p *pile) add(table string, id int64, line ...any) {
	p.Rows[table] = append(p.Rows[table], id)
	if line != nil {
		p.Count, p.lines = p.Count+1, append(p.lines, line)
	}
}

func (p *pile) with(files ...int64) {
	for _, f := range files {
		if f != 0 && !slices.Contains(p.Files, f) {
			p.Files = append(p.Files, f)
		}
	}
}

func (l piles) parts() []app.Part {
	all := make([]*pile, 0, len(l))
	for _, p := range l {
		all = append(all, p)
	}
	slices.SortFunc(all, func(a, b *pile) int { return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(b.Until, a.Until)) })
	out := make([]app.Part, len(all))
	for i, p := range all {
		if len(p.Head) > 0 {
			p.Lines = func(context.Context) ([][]any, error) { return p.lines, nil }
		}
		out[i] = p.Part
	}
	return out
}

// lastDay is the last day of a period of whole years that begins when the year of this day is over.
func lastDay(day string, years int) string {
	y, _ := strconv.Atoi(day[:min(4, len(day))])
	return fmt.Sprintf("%d-12-31", y+years)
}

// ofYear names things by the year they are from.
func ofYear(de, en, day string) words.T {
	y := day[:min(4, len(day))]
	return text(de+" aus "+y, en+" of "+y)
}

// Person is what there is about partner/<id>, or about a colleague by their sign-in.
func (b *Books) Person(ctx context.Context, ref string) (app.Somebody, error) {
	if sub, ok := strings.CutPrefix(ref, "colleague/"); ok {
		return b.colleague(ctx, sub)
	}
	id, ok := refID(ref, "partner")
	if !ok {
		return app.Somebody{}, fault.Missing("Dieser Kontakt", "This contact")
	}
	p, err := b.partner(ctx, id)
	if err != nil {
		return app.Somebody{}, err
	}
	l, err := b.everything(ctx, p)
	if err != nil {
		return app.Somebody{}, err
	}
	s := app.Somebody{Name: p.Name, Mail: p.Party.Email, Lang: p.Lang,
		For:  text("Um Angebote und Rechnungen zu schreiben, Rechnungen zu bezahlen und die Bücher zu führen, wie es das Gesetz verlangt.", "To write quotes and invoices, to pay bills and to keep the books as the law demands."),
		From: text("Aus dem, was Sie uns gesagt und geschickt haben, aus unseren Kontoauszügen und aus unserer Kundenverwaltung.", "From what you told and sent us, from our bank statements and from our customer list."),
		Seen: text("Unsere Buchhaltung, unsere Steuerberatung und unsere Bank, auf Verlangen das Finanzamt.", "Our bookkeeping, our tax advisor and our bank, and the tax office where it asks."),
		Long: text("Wo kein Tag steht, bleibt es, bis Sie um Löschung bitten. In den Kontoauszügen als Datei und in den Unterlagen für die Steuerberatung steht Ihr Name so lange, wie das Gesetz diese verlangt.", "Where no day is given, it stays until you ask us to delete it. In the files of our bank statements and in what our tax advisor got, your name stays for as long as the law wants those."),
	}
	if len(strings.Fields(p.Party.Contact)) > 1 {
		s.Words = append(s.Words, p.Party.Contact)
	}
	twice, err := store.All[Partner](ctx, b.DB, `WITH RECURSIVE same(id) AS (SELECT id FROM partner WHERE merged=?1 UNION SELECT p.id FROM partner p JOIN same ON p.merged=same.id) `+partners+`WHERE id IN (SELECT id FROM same) ORDER BY id`, p.ID)
	if err != nil {
		return app.Somebody{}, err
	}
	for _, x := range twice {
		on := l.on(12, text("Doppelte Einträge, die ihr zusammengeführt habt", "Double entries you merged"), words.T{}, "", text("Name", "Name"), text("Anschrift", "Address"), text("E-Mail", "Mail"), text("Telefon", "Phone"), text("Konto", "Account"), text("Notiz", "Note"))
		on.add("partner", x.ID, x.Name, strings.TrimLeft(x.Party.Street+", "+strings.TrimSpace(x.Party.Zip+" "+x.Party.City), ", "), x.Party.Email, x.Party.Phone, strings.Join(x.IBANs, ", "), x.Note)
		s.Words = append(s.Words, x.Name, x.Party.Email)
		s.Refs = append(s.Refs, "partner/"+itoa(int(x.ID)))
	}
	parts := l.parts()
	until, now := "", false
	for _, x := range parts {
		until = max(until, x.Until)
		if now = now || x.Until == ""; x.Until == "" || x.Until < b.Today().String() {
			for t, kind := range map[string]string{"document": "document", "expense": "expense", "project": "project", "contract": "contract"} {
				for _, id := range x.Rows[t] {
					s.Refs = append(s.Refs, kind+"/"+itoa(int(id)))
				}
			}
		}
	}
	field, value := text("Angabe", "Detail"), text("Inhalt", "Content")
	own := app.Part{What: text("Name, Anschrift und Konto", "Name, address and account"), Rows: map[string][]int64{"partner": {p.ID}}, Head: []words.T{field, value}, Lines: details(
		"Name", "Name", p.Party.Name, "Straße", "Street", p.Party.Street, "Ort", "City", strings.TrimSpace(p.Party.Zip+" "+p.Party.City), "Land", "Country", p.Party.Country, "USt-IdNr.", "VAT ID", p.Party.VatID, "Steuernummer", "Tax number", p.TaxNumber,
		"Kundennummer", "Customer number", number(p.Customer), "Lieferantennummer", "Supplier number", number(p.Supplier), "Konto", "Account", strings.Join(p.IBANs, ", "))}
	if until >= b.Today().String() || until != "" && !now { // it stays as long as the last of the others, and goes in the same night
		own.Until, own.Why = until, nameOnIt
	}
	s.Parts = []app.Part{own}
	if p.Party.Contact+p.Party.Email+p.Party.Phone+p.Note != "" {
		s.Parts = append(s.Parts, app.Part{What: text("Ansprechpartner, Telefon, Mailadresse und Notizen", "Contact, phone, mail address and notes"), Head: []words.T{field, value},
			Lines: details("Ansprechpartner", "Contact", p.Party.Contact, "Telefon", "Phone", p.Party.Phone, "E-Mail", "Mail", p.Party.Email, "Notiz", "Note", p.Note)})
	}
	s.Parts = append(s.Parts, parts...)
	s.Strip = func(ctx context.Context) error {
		p.Party.Contact, p.Party.Email, p.Party.Phone = "", "", ""
		return b.DB.Update(ctx, "partner", p.ID, store.Set{"party": p.Party, "note": "", "crm": "", "sub": "", "gone": true})
	}
	s.First, s.Stop, err = b.beforeLeaving(ctx, p)
	return s, err
}

func number(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// details are details with their names, in threes: German, English, the detail. What is empty is left out.
func details(l ...string) func(context.Context) ([][]any, error) {
	return func(context.Context) ([][]any, error) {
		var out [][]any
		for i := 0; i+2 < len(l); i += 3 {
			if l[i+2] != "" {
				out = append(out, []any{text(l[i], l[i+1]), l[i+2]})
			}
		}
		return out, nil
	}
}

// beforeLeaving says what is better settled before somebody is forgotten, and what has to be.
func (b *Books) beforeLeaving(ctx context.Context, p Partner) (first []words.T, stop, err error) {
	x, err := store.One[struct {
		Contract string       `json:"contract"`
		Owe      amount.Cents `json:"owe"`
		Owed     amount.Cents `json:"owed"`
		Look     int          `json:"look"`
		Project  string       `json:"project"`
	}](ctx, b.DB, `SELECT coalesce((SELECT name FROM contract WHERE partner=?1 AND state<>'ended' LIMIT 1),'') AS contract,
		(SELECT coalesce(sum(gross-paid),0) FROM document WHERE partner=?1 AND kind='invoice' AND state='open') AS owe,
		(SELECT coalesce(sum(gross-paid),0) FROM expense WHERE state='ok' AND (how='person' AND person=?1 OR how<>'person' AND partner=?1)) AS owed,
		(SELECT count(*) FROM expense WHERE partner=?1 AND state IN ('reading','look')) AS look,
		coalesce((SELECT name FROM project WHERE partner=?1 AND state='open' LIMIT 1),'') AS project`, p.ID)
	if err != nil {
		return nil, nil, err
	}
	if x.Contract != "" {
		stop = fault.New(409, "contract-runs", "Mit "+p.Name+" läuft noch ein Vertrag. | „"+x.Contract+"“ schreibt weiter Rechnungen, und dafür braucht es Name und Anschrift. | Beende den Vertrag, dann kann gelöscht werden.", "There is still a contract with "+p.Name+". | \""+x.Contract+"\" goes on writing invoices, and they need the name and the address. | End the contract, then this can be deleted.").Then("saveContract")
	}
	if x.Owe > 0 {
		first = append(first, text(x.Owe.Text("de", "EUR")+" sind noch nicht bezahlt. Ohne Mailadresse kann ich danach nicht mehr erinnern.", x.Owe.Text("en", "EUR")+" are not paid yet. Without a mail address I cannot remind them afterwards."))
	}
	if x.Owed > 0 {
		first = append(first, text("Wir schulden noch "+x.Owed.Text("de", "EUR")+". Bezahl das zuerst.", "We still owe "+x.Owed.Text("en", "EUR")+". Pay that first."))
	}
	if x.Look > 0 {
		first = append(first, text("Es liegt noch ein Beleg da, den jemand ansehen muss.", "There is still a bill somebody has to look at."))
	}
	if x.Project != "" {
		first = append(first, text("Das Projekt „"+x.Project+"“ läuft noch. Schließ es erst ab.", "The project \""+x.Project+"\" is still open. Close it first."))
	}
	if p.CRM != "" {
		first = append(first, text("In eurer Kundenverwaltung (CRM) steht der Kontakt auch. Dort löscht man ihn extra.", "Your CRM has this contact too. It is deleted there separately."))
	}
	return first, stop, nil
}

// everything is all there is about a contact beside their own entry, in piles by the day they may go.
func (b *Books) everything(ctx context.Context, p Partner) (piles, error) {
	l := piles{}
	when, title, sum, no, state, what := text("Datum", "Date"), text("Titel", "Title"), text("Betrag", "Amount"), text("Nummer", "Number"), text("Stand", "Status"), text("Wofür", "What for")
	docs, err := store.All[struct {
		ID      int64             `json:"id"`
		Kind    sales.Kind        `json:"kind"`
		Step    sales.Step        `json:"step"`
		State   string            `json:"state"`
		Number  string            `json:"number"`
		Title   string            `json:"title"`
		Day     string            `json:"day"`
		Said    string            `json:"said"`
		Gross   amount.Cents      `json:"gross"`
		PDF     int64             `json:"pdf"`
		XML     int64             `json:"xml"`
		Project int64             `json:"project"`
		With    []sales.Enclosure `json:"with" db:"with,json"`
	}](ctx, b.DB, `SELECT id, kind, step, state, number, title, day, coalesce((SELECT max(at) FROM reply WHERE document=d.id),'') AS said, gross, pdf, xml, coalesce(project,0) AS project, coalesce(doc->'$.with','[]') AS "with" FROM document d WHERE partner=? ORDER BY day, id`, p.ID)
	if err != nil {
		return nil, err
	}
	of, jobs := map[int64]*pile{}, map[int64]string{}
	var picks []int64 // files a person chose to go along: others may have got them too
	for _, d := range docs {
		var on *pile
		head := []words.T{when, no, text("Art", "Kind"), title, sum, state}
		switch {
		case d.State == draft:
			on = l.on(4, text("Entwürfe", "Drafts"), words.T{}, "", head...)
		case d.Kind != sales.Quote:
			on = l.on(1, ofYear("Rechnungen", "Invoices", d.Day), taxWants, lastDay(d.Day, proofYears), head...)
		case d.State == accepted:
			day := max(d.Day, d.Said)
			on = l.on(2, ofYear("Angenommene Angebote", "Accepted offers", day), lawWants, lastDay(day, letterYears), head...)
		default:
			on = l.on(3, text("Angebote ohne Auftrag", "Offers without an order"), words.T{}, "", head...)
		}
		of[d.ID] = on
		on.add("document", d.ID, dayCell(d.Day), d.Number, text(paper.NameOf(d.Kind, d.Step, "de"), paper.NameOf(d.Kind, d.Step, "en")), d.Title, money(d.Gross), stands[d.State])
		on.with(d.PDF, d.XML)
		for _, e := range d.With {
			if e.Made {
				on.with(e.File)
			} else {
				picks = append(picks, e.File)
			}
		}
		if d.Project != 0 {
			jobs[d.Project] = max(jobs[d.Project], on.Until)
		}
	}
	shared, err := b.shared(ctx, p.ID, picks)
	if err != nil {
		return nil, err
	}
	for _, d := range docs {
		for _, e := range d.With {
			if !e.Made && !shared[e.File] {
				of[d.ID].with(e.File)
			}
		}
	}
	bills, err := store.All[struct {
		ID     int64        `json:"id"`
		State  string       `json:"state"`
		Name   string       `json:"name"`
		Number string       `json:"number"`
		Text   string       `json:"text"`
		Day    string       `json:"day"`
		Gross  amount.Cents `json:"gross"`
		File   int64        `json:"file"`
		Pages  []int64      `json:"pages" db:"pages,json"`
	}](ctx, b.DB, `SELECT id, state, coalesce(doc->>'$.supplier.name','') AS name, number, coalesce(doc->>'$.text','') AS text, coalesce(nullif(day,''),at) AS day, gross, file, pages FROM expense WHERE partner=?1 OR person=?1 ORDER BY day, id`, p.ID)
	if err != nil {
		return nil, err
	}
	paid := map[int64]*pile{}
	for _, e := range bills {
		head := []words.T{when, text("Von", "From"), no, what, sum}
		on := l.on(7, text("Verworfene Belege", "Discarded bills"), words.T{}, "", head...)
		if e.State != "gone" {
			on = l.on(6, ofYear("Belege", "Bills", e.Day), taxWants, lastDay(e.Day, proofYears), head...)
		}
		paid[e.ID] = on
		on.add("expense", e.ID, dayCell(e.Day), e.Name, e.Number, e.Text, money(e.Gross))
		on.with(e.File)
		on.with(e.Pages...)
	}
	if n := l["7/"]; n != nil && n.Count == 0 {
		delete(l, "7/")
	}
	if err := b.hanging(ctx, p.ID, of, paid); err != nil {
		return nil, err
	}
	if err := b.correspondence(ctx, p.ID, l, of); err != nil {
		return nil, err
	}
	if err := b.moved(ctx, p, l); err != nil {
		return nil, err
	}
	contracts, err := store.All[struct {
		ID      int64  `json:"id"`
		Name    string `json:"name"`
		Until   string `json:"until"`
		Project int64  `json:"project"`
	}](ctx, b.DB, `SELECT id, name, coalesce(nullif(until,''), next) AS until, coalesce(project,0) AS project FROM contract WHERE partner=? ORDER BY id`, p.ID)
	if err != nil {
		return nil, err
	}
	for _, c := range contracts {
		on := l.on(9, text("Verträge", "Contracts"), lawWants, lastDay(c.Until, letterYears), text("Name", "Name"), text("Bis", "Until"))
		on.add("contract", c.ID, c.Name, dayCell(c.Until))
	}
	projects, err := store.All[struct {
		ID     int64  `json:"id"`
		Number string `json:"number"`
		Name   string `json:"name"`
		About  string `json:"about"`
		Hours  int    `json:"hours"`
	}](ctx, b.DB, `SELECT id, number, name, about, (SELECT coalesce(sum(minutes),0) FROM worked WHERE project=p.id) AS hours FROM project p WHERE partner=? ORDER BY id`, p.ID)
	if err != nil {
		return nil, err
	}
	for _, x := range projects {
		on := l.on(10, text("Projekte mit ihren Stunden", "Projects with their hours"), jobBilled, jobs[x.ID], no, text("Name", "Name"), text("Beschreibung", "Description"), text("Stunden", "Hours"))
		on.add("project", x.ID, x.Number, x.Name, x.About, float64(x.Hours)/60)
		hours, err := store.All[int64](ctx, b.DB, `SELECT id FROM worked WHERE project=?1 AND (document IS NULL OR document NOT IN (SELECT id FROM document WHERE partner=?2))`, x.ID, p.ID)
		if err != nil {
			return nil, err
		}
		for _, h := range hours {
			on.add("worked", h)
		}
	}
	return l, nil
}

// shared are those of these files that others need as well.
func (b *Books) shared(ctx context.Context, partner int64, files []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	if len(files) == 0 {
		return out, nil
	}
	l, err := store.All[int64](ctx, b.DB, `SELECT DISTINCT w.value->>'$.file' FROM document d, json_each(d.doc,'$.with') w WHERE d.partner IS NOT ?`, partner)
	for _, f := range l {
		out[f] = true
	}
	return out, err
}

// hanging puts what hangs on a paper on the same pile: payments, reminders, letters, links, the hours it bills.
func (b *Books) hanging(ctx context.Context, partner int64, of, paid map[int64]*pile) error {
	const mine = `IN (SELECT id FROM document WHERE partner=?1)`
	l, err := store.All[struct {
		Table   string `json:"tbl"`
		ID      int64  `json:"id"`
		Paper   int64  `json:"paper"`
		Expense int64  `json:"expense"`
		File    int64  `json:"file"`
	}](ctx, b.DB, `SELECT 'payment' AS tbl, id, coalesce(document,0) AS paper, coalesce(expense,0) AS expense, 0 AS file FROM payment WHERE document `+mine+` OR expense IN (SELECT id FROM expense WHERE partner=?1 OR person=?1)
		UNION ALL SELECT 'reminder', id, document, 0, file FROM reminder WHERE document `+mine+`
		UNION ALL SELECT 'letter', id, document, 0, file FROM letter WHERE document `+mine+`
		UNION ALL SELECT 'link', id, document, 0, 0 FROM link WHERE document `+mine+`
		UNION ALL SELECT 'loss', id, document, 0, 0 FROM loss WHERE document `+mine+`
		UNION ALL SELECT 'worked', id, document, 0, 0 FROM worked WHERE document `+mine, partner)
	for _, x := range l {
		on := of[x.Paper]
		if x.Expense != 0 {
			on = paid[x.Expense]
		}
		on.add(x.Table, x.ID)
		on.with(x.File)
	}
	return err
}

// correspondence is what went back and forth about their papers. They are letters: six years, and never
// longer than the paper they are about.
func (b *Books) correspondence(ctx context.Context, partner int64, l piles, of map[int64]*pile) error {
	mails, err := store.All[struct {
		Table   string  `json:"tbl"`
		ID      int64   `json:"id"`
		Paper   int64   `json:"paper"`
		At      string  `json:"at"`
		Subject string  `json:"subject"`
		Text    string  `json:"text"`
		Files   []int64 `json:"files" db:"files,json"`
	}](ctx, b.DB, `SELECT 'post' AS tbl, p.id, d.id AS paper, p.at, p.subject, p.text, '[]' AS files FROM document d JOIN post p ON p.ref='document/'||d.id WHERE d.partner=?1
		UNION ALL SELECT 'reply', r.id, r.document, r.at, r.subject, r.text, r.files FROM reply r JOIN document d ON d.id=r.document WHERE d.partner=?1 ORDER BY 4`, partner)
	for _, m := range mails {
		head := []words.T{text("Wann", "When"), text("Von", "From"), text("Betreff", "Subject"), text("Text", "Text")}
		from := text("uns", "us")
		if m.Table == "reply" {
			from = text("Ihnen", "you")
		}
		until := of[m.Paper].Until
		what := text("Mails und Antworten zu Angeboten ohne Auftrag", "Mails and answers about offers without an order")
		if until != "" {
			until = min(until, lastDay(m.At, letterYears))
			y, _ := strconv.Atoi(until[:4])
			what = ofYear("Mails und Antworten", "Mails and answers", strconv.Itoa(y-letterYears))
		}
		on := l.on(5, what, lawWants, until, head...)
		on.add(m.Table, m.ID, m.At, from, m.Subject, m.Text)
		on.with(m.Files...)
	}
	return err
}

// moved is what went over the bank account: what came from them or went to them, and what was prepared.
func (b *Books) moved(ctx context.Context, p Partner, l piles) error {
	when, what, sum := text("Datum", "Date"), text("Verwendungszweck", "Text"), text("Betrag", "Amount")
	type row struct {
		ID   int64        `json:"id"`
		Day  string       `json:"day"`
		Name string       `json:"name"`
		IBAN string       `json:"iban"`
		Text string       `json:"text"`
		Sum  amount.Cents `json:"sum"`
		More int64        `json:"more"`
	}
	const papers = `(document IN (SELECT id FROM document WHERE partner=?1) OR expense IN (SELECT id FROM expense WHERE partner=?1 OR person=?1))`
	// A movement that pays somebody else as well is on nobody's pile.
	entries, err := store.All[row](ctx, b.DB, `SELECT e.id, e.day, e.name, e.iban, e.text, e.sum, coalesce((SELECT id FROM lost_paper WHERE entry=e.id),0) AS more FROM entry e
		WHERE (e.iban<>'' AND e.iban IN (SELECT value FROM json_each((SELECT ibans FROM partner WHERE id=?1))) OR e.name=?2 COLLATE NOCASE OR e.id IN (SELECT entry FROM payment WHERE `+papers+`))
		AND NOT EXISTS (SELECT 1 FROM payment WHERE entry=e.id AND NOT coalesce(`+papers+`,0)) ORDER BY e.day, e.id`, p.ID, p.Name)
	if err != nil {
		return err
	}
	for _, e := range entries {
		on := l.on(8, ofYear("Kontobewegungen", "Bank transactions", e.Day), taxWants, lastDay(e.Day, proofYears), when, text("Name", "Name"), text("Konto", "Account"), what, sum)
		on.add("entry", e.ID, dayCell(e.Day), e.Name, e.IBAN, e.Text, money(e.Sum))
		if e.More != 0 {
			on.add("lost_paper", e.More)
		}
	}
	// The file for the bank may hold others of the same day. When it goes, the time of all of them is over.
	orders, err := store.All[row](ctx, b.DB, `SELECT id, day, name, iban, text, sum, coalesce(file,0) AS more FROM transfer WHERE `+papers+` ORDER BY day, id`, p.ID)
	for _, t := range orders {
		on := l.on(11, ofYear("Vorbereitete Überweisungen", "Prepared transfers", t.Day), taxWants, lastDay(t.Day, proofYears), when, text("Name", "Name"), text("Konto", "Account"), what, sum)
		on.add("transfer", t.ID, dayCell(t.Day), t.Name, t.IBAN, t.Text, money(t.Sum))
		on.with(t.More)
	}
	return err
}

// colleague is what the books have about somebody who works here: money they get back, their trips, and the hours
// they booked. It is part of the copy they fetch of their own data.
func (b *Books) colleague(ctx context.Context, sub string) (app.Somebody, error) {
	var s app.Somebody
	me, err := store.One[struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}](ctx, b.DB, `SELECT name, email FROM kit_person WHERE sub=?`, sub)
	if err != nil {
		return s, err
	}
	// By their sign-in, else by their mail address or a name only one of them has.
	l, err := store.All[Partner](ctx, b.DB, partners+`WHERE staff=1 AND (sub=?3 OR sub='' AND (?1<>'' AND party->>'$.email'=?1 COLLATE NOCASE OR name=?2 COLLATE NOCASE AND (SELECT count(*) FROM kit_person WHERE name=?2 COLLATE NOCASE)=1)) ORDER BY sub=''`, me.Email, me.Name, sub)
	if err != nil {
		return s, err
	}
	contact := int64(0)
	if len(l) == 1 || len(l) > 1 && l[0].Sub != "" {
		contact = l[0].ID
		x, err := b.Person(ctx, ref("partner", contact))
		if err != nil {
			return s, err
		}
		s.Parts = x.Parts
	}
	gave, err := store.All[Expense](ctx, b.DB, expenseCols+`WHERE giver=? AND person IS NOT ? ORDER BY at, id`, sub, null(contact))
	if err != nil {
		return s, err
	}
	if len(gave) > 0 {
		s.Parts = append(s.Parts, app.Part{What: text("Belege, die du abgegeben hast und die Firma bezahlt", "Receipts you handed in and the company pays"), Count: len(gave), Head: []words.T{text("Abgegeben", "Handed in"), text("Von wem", "From"), text("Wofür", "What for"), text("Betrag", "Sum")},
			Lines: func(context.Context) (out [][]any, err error) {
				for _, e := range gave {
					out = append(out, []any{dayCell(e.At), e.Doc.Supplier.Name, e.Doc.Text, money(e.Gross)})
				}
				return out, nil
			}})
	}
	hours, err := store.All[Worked](ctx, b.DB, workedCols+`WHERE sub=? ORDER BY day, id`, sub)
	if len(hours) > 0 {
		s.Parts = append(s.Parts, app.Part{What: text("Stunden, die du gebucht hast", "Hours you booked"), Count: len(hours), Head: []words.T{text("Tag", "Day"), text("Minuten", "Minutes"), text("Tätigkeit", "Activity"), text("Notiz", "Note")},
			Lines: func(context.Context) (out [][]any, err error) {
				for _, w := range hours {
					out = append(out, []any{dayCell(w.Day), int64(w.Minutes), w.Activity, w.Note})
				}
				return out, nil
			}})
	}
	s.Seen = text("Was du ausgelegt hast und deine Reisen sehen alle, die mit der Buchhaltung arbeiten, und die Steuerberatung.", "What you paid for the company and your trips are seen by everybody who works with the books, and by the tax advisor.")
	return s, err
}
