package books

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/cell"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// HowtoView is the paper that says how this company handles its papers, with all its versions.
type HowtoView struct {
	Versions []HowtoVersion `json:"versions" jsonschema:"the newest first; every one stays"`
	Changed  []string       `json:"changed,omitempty" jsonschema:"what is different by now from what the newest version says; a new one is written by itself the next morning"`
	Yours    []Yours        `json:"yours" jsonschema:"what the app cannot do or know: the company has to settle it itself"`
	Missing  bool           `json:"missing,omitempty" jsonschema:"name or address of the company are missing, so there is no version yet"`
	Means    string         `json:"means" jsonschema:"what this paper is and is not"`
}

// HowtoVersion is one version.
type HowtoVersion struct {
	Version int        `json:"version"`
	Day     string     `json:"day"`
	Changed []string   `json:"changed" jsonschema:"what was new in it; empty for the first"`
	File    files.File `json:"file"`
}

// Yours is something a person has to settle.
type Yours struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// howtoFacts is what the document says about this company. A new version is written when one of them is another.
type howtoFacts struct {
	Seller    [8]string            `json:"seller"`
	Tax       Tax                  `json:"tax"`
	Start     int                  `json:"start"`
	Advisor   [3]string            `json:"advisor"`
	Admins    []string             `json:"admins"`
	Keepers   []string             `json:"keepers"`
	Readers   []string             `json:"readers,omitempty"`
	Model     bool                 `json:"model"`
	Mailboxes []string             `json:"mailboxes"`
	Answers   string               `json:"answers,omitempty"`
	Accounts  []paper.HowtoAccount `json:"accounts"`
	Numbers   [2]string            `json:"numbers"`
	Format    string               `json:"format"`
	Reminders []Step               `json:"reminders"`
	Alone     Alone                `json:"alone"`
	Hours     []string             `json:"hours"`
	URL       string               `json:"url"`
	Text      string               `json:"text"`
}

// howtoNames says what changed, in the order of the document.
var howtoNames = []struct {
	key  string
	name words.T
}{
	{"seller", text("Angaben zur Firma", "the company's details")},
	{"tax", text("Umsatzsteuer", "VAT")},
	{"start", text("Geschäftsjahr", "the business year")},
	{"advisor", text("Steuerberatung", "the tax advisor")},
	{"admins", text("Verwaltung des Programms", "who runs the app")},
	{"keepers", text("Wer die Bücher führt", "who keeps the books")},
	{"readers", text("Wer die Bücher nur ansieht", "who only looks at the books")},
	{"url", text("Adresse des Programms", "the app's address")},
	{"model", text("Lesen durch KI", "reading by AI")},
	{"alone", text("Was ohne Rückfrage hinausgeht", "what goes out without asking")},
	{"numbers", text("Muster der Nummern", "how papers are numbered")},
	{"format", text("Art der Rechnungen", "the format of invoices")},
	{"reminders", text("Mahnungen", "reminders")},
	{"mailboxes", text("Postfächer für Rechnungen", "mailboxes for bills")},
	{"answers", text("Postfach für Antworten von Kunden", "the mailbox customers answer to")},
	{"accounts", text("Bankkonten", "bank accounts")},
	{"hours", text("Herkunft der Stunden", "where hours come from")},
	{"text", text("Arbeitsweise des Programms", "how the app works")},
}

func (f howtoFacts) changed(from howtoFacts) (keys []string) {
	parts := func(f howtoFacts) (m map[string]json.RawMessage) {
		raw, _ := json.Marshal(f)
		_ = json.Unmarshal(raw, &m)
		return m
	}
	a, b := parts(from), parts(f)
	for _, n := range howtoNames {
		if string(a[n.key]) != string(b[n.key]) {
			keys = append(keys, n.key)
		}
	}
	return keys
}

func howtoWords(keys []string, lang string) []string {
	out := []string{}
	for _, n := range howtoNames {
		if slices.Contains(keys, n.key) {
			out = append(out, n.name.In(lang))
		}
	}
	return out
}

func (b *Books) howtoOps() {
	b.Jobs.Daily("howto", 5, -1, b.keepHowto)
	op.Add(b.R, op.Op{Name: "getHowto", Kind: op.Read, Rare: true, Title: text("Verfahrensdokumentation ansehen", "See how papers are handled"),
		About: "The paper the tax office wants from every company (Verfahrensdokumentation, GoBD): how invoices and bills come in, are read, checked, kept and handed over. The app writes it by itself from the company's settings. Answers its versions as PDF files, what changed in each, and what the company still has to settle itself."},
		func(ctx context.Context, _ app.None) (HowtoView, error) { return b.howto(ctx) })
	op.Add(b.R, op.Op{Name: "writeHowto", Kind: op.Write, Rare: true, Lasting: "Jede Fassung bleibt liegen, weil sie zeigt, wie es damals war.", Title: text("Verfahrensdokumentation geschrieben", "Wrote down how papers are handled"), Does: text("Verfahrensdokumentation schreiben", "Write down how papers are handled"),
		About: "Writes a new version of the Verfahrensdokumentation right away, when something in it changed. Nothing changed: the newest one stays as it is. It also happens by itself every morning."},
		func(ctx context.Context, _ app.None) (HowtoView, error) {
			c, err := b.company(ctx)
			if err != nil {
				return HowtoView{}, err
			}
			if !c.placed() {
				return HowtoView{}, fault.New(409, "company-missing", "Dafür fehlen noch Name und Anschrift der Firma. | Sie stehen oben auf dem Papier. | Trag sie in den Einstellungen ein, dann schreibe ich es.", "The company's name and address are still missing. | They stand at the top of the paper. | Enter them in the settings, then I will write it.").Then("updateCompany")
			}
			if err := b.writeHowto(ctx, c); err != nil {
				return HowtoView{}, err
			}
			return b.howto(ctx)
		})
}

func (c Company) placed() bool {
	return c.Seller.Name != "" && c.Seller.Street != "" && c.Seller.City != ""
}

type howtoRow struct {
	Version int        `json:"version"`
	Day     string     `json:"day"`
	Facts   howtoFacts `json:"facts" db:"facts,json"`
	Changed []string   `json:"changed" db:"changed,json"`
	File    int64      `json:"file"`
}

func (b *Books) howtoRows(ctx context.Context) ([]howtoRow, error) {
	return store.All[howtoRow](ctx, b.DB, `SELECT version, day, facts, changed, file FROM howto ORDER BY version DESC`)
}

func (b *Books) howto(ctx context.Context) (HowtoView, error) {
	l := b.lang(ctx)
	v := HowtoView{Versions: []HowtoVersion{}, Means: text(
		"Die Finanzverwaltung möchte von jeder Firma aufgeschrieben haben, wie sie mit Rechnungen und Belegen umgeht. Ich schreibe es aus euren Einstellungen und halte es aktuell. Es ist keine Rechtsberatung. Lies es einmal im Jahr durch und lass die Steuerberatung darüber sehen.",
		"The German tax office wants every company to write down how it handles invoices and bills. I write it from your settings and keep it up to date, in German, because that is what the tax office reads. It is no legal advice. Read it once a year and let your tax advisor look it over.").In(l)}
	c, err := b.company(ctx)
	if err != nil {
		return v, err
	}
	rows, err := b.howtoRows(ctx)
	if err != nil {
		return v, err
	}
	for _, r := range rows {
		f, err := b.Files.Get(ctx, r.File)
		if err != nil {
			return v, err
		}
		v.Versions = append(v.Versions, HowtoVersion{Version: r.Version, Day: r.Day, Changed: howtoWords(r.Changed, l), File: f})
	}
	v.Missing = !c.placed()
	var last howtoFacts
	if len(rows) > 0 {
		last = rows[0].Facts
		now, err := b.howtoFacts(ctx, c, last)
		if err != nil {
			return v, err
		}
		v.Changed = howtoWords(now.changed(last), l)
	}
	cash, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM payment WHERE how='cash'`)
	if err != nil {
		return v, err
	}
	yours := []struct{ title, text words.T }{
		{text("Wer prüft und wer zahlt", "Who checks and who pays"), text("Legt fest, wer Rechnungen prüft und wer bei der Bank freigibt, am besten zwei Personen, und wer im Urlaub vertritt.", "Settle who checks bills and who releases payments at the bank, best two people, and who stands in during holidays.")},
		{text("Papier wegwerfen", "Throwing paper away"), text("Hebt das Papier auf, bis ihr aufgeschrieben habt, wer fotografiert, wie die Lesbarkeit geprüft wird und wann es weg darf.", "Keep the paper until you have written down who takes the photo, how it is checked and when the paper may go.")},
		{text("Sicherung ausprobieren", "Try the backup"), text("Ob und wohin gesichert wird, bestimmt die Plattform. Seht dort nach, und stellt einmal im Jahr probeweise etwas wieder her.", "The platform decides whether and where backups go. Look there, and restore something once a year to try it.")},
		{text("Mails und Verträge", "Mails and agreements"), text("Aufträge, Lieferscheine und Absprachen, die nur in Postfächern liegen, müsst ihr dort sechs bis acht Jahre aufheben.", "Orders, delivery notes and agreements that only lie in mailboxes have to be kept there for six to eight years.")},
	}
	if cash > 0 {
		yours = append(yours, struct{ title, text words.T }{text("Bargeld", "Cash"), text("Ein Kassenbuch führe ich nicht. Habt ihr eine Kasse, braucht sie eines und eine eigene Beschreibung.", "I keep no cash book. If you have a till, it needs one and a description of its own.")})
	}
	for _, y := range yours {
		v.Yours = append(v.Yours, Yours{y.title.In(l), y.text.In(l)})
	}
	return v, nil
}

// howtoFacts looks up what the document says now. What cannot be asked at the moment is as it was.
func (b *Books) howtoFacts(ctx context.Context, c Company, last howtoFacts) (howtoFacts, error) {
	s, a := c.Seller, c.Advisor
	f := howtoFacts{
		Seller: [8]string{s.Name, s.Street, s.Zip, s.City, s.Country, s.Register, s.TaxNumber, s.VatID},
		Tax:    c.Tax, Start: max(a.Start, 1), Advisor: [3]string{a.Name, a.Email, string(a.Chart)}, Admins: []string{}, Keepers: []string{}, Model: b.AI.Ready(), Mailboxes: last.Mailboxes, Answers: last.Answers, Accounts: []paper.HowtoAccount{},
		Numbers: [2]string{c.Numbers.Invoice, c.Numbers.Quote}, Format: c.Terms.Format, Reminders: c.Reminders, Alone: c.Alone, URL: b.Config.URL, Text: paper.HowtoText(),
	}
	people, err := b.keepers(ctx)
	if err != nil {
		return f, err
	}
	for _, p := range people {
		if p.Admin {
			f.Admins = append(f.Admins, p.Name)
		} else if p.Keeps {
			f.Keepers = append(f.Keepers, p.Name)
		} else if p.Looks {
			f.Readers = append(f.Readers, p.Name)
		}
	}
	boxes := b.pretend
	if !b.Demo {
		boxes, err = b.Cell.Shared(ctx)
	}
	if err == nil || errors.Is(err, cell.ErrOff) {
		f.Mailboxes, f.Answers = []string{}, ""
		for _, a := range boxes {
			x, err := b.box(ctx, a)
			if err != nil {
				return f, err
			}
			if x.Bills {
				f.Mailboxes = append(f.Mailboxes, a)
			}
			if x.Writes && strings.EqualFold(a, strings.TrimSpace(s.Email)) {
				f.Answers = a
			}
		}
	} else {
		slog.Info("mailboxes not seen", "error", err)
		f.Mailboxes = append([]string{}, f.Mailboxes...)
	}
	slices.Sort(f.Mailboxes)
	accounts, err := b.accounts(ctx)
	if err != nil {
		return f, err
	}
	for _, x := range accounts {
		f.Accounts = append(f.Accounts, paper.HowtoAccount{Name: x.Name, IBAN: x.IBAN})
	}
	f.Hours, err = store.All[string](ctx, b.DB, `SELECT DISTINCT source FROM worked WHERE source<>'' ORDER BY 1`)
	if f.Hours == nil {
		f.Hours = []string{}
	}
	return f, err
}

// keepHowto writes the first version once there is something to write about, and a new one when
// something that matters changed.
func (b *Books) keepHowto(ctx context.Context) error {
	c, err := b.company(ctx)
	if err != nil || !c.placed() {
		return err
	}
	n, err := store.One[int](ctx, b.DB, `SELECT (SELECT count(*) FROM document WHERE issued_at<>'') + (SELECT count(*) FROM expense WHERE state='ok')`)
	if err != nil || n == 0 {
		return err
	}
	ctx = store.Begin(ctx, &store.Act{Op: "writeHowto", Title: text("Verfahrensdokumentation geschrieben", "Wrote down how papers are handled"), Lasting: "Jede Fassung bleibt liegen, weil sie zeigt, wie es damals war."})
	return b.writeHowto(ctx, c)
}

func (b *Books) writeHowto(ctx context.Context, c Company) error {
	rows, err := b.howtoRows(ctx)
	if err != nil {
		return err
	}
	h := paper.Howto{Version: 1, Day: b.Today()}
	var last howtoFacts
	if len(rows) > 0 {
		h.Version, last = rows[0].Version+1, rows[0].Facts
	}
	f, err := b.howtoFacts(ctx, c, last)
	if err != nil {
		return err
	}
	var changed []string
	if len(rows) > 0 {
		if changed = f.changed(last); len(changed) == 0 {
			return nil
		}
	}
	h.History = append(h.History, paper.HowtoEdition{Version: h.Version, Day: h.Day, Changed: howtoWords(changed, "de")})
	for _, r := range rows {
		d, err := sales.ParseDay(r.Day)
		if err != nil {
			return err
		}
		h.History = append(h.History, paper.HowtoEdition{Version: r.Version, Day: d, Changed: howtoWords(r.Changed, "de")})
	}
	h.App, h.Release, h.URL, h.Seller = b.App.Title, b.App.Version, strings.TrimPrefix(f.URL, "https://"), c.Seller
	h.Small, h.Every, h.Later, h.Paid = c.Tax.Small, c.Tax.Every, c.Tax.Later, c.Tax.Paid
	h.Start = strings.Fields(monthName(fmt.Sprintf("2026-%02d", f.Start), "de"))[0]
	h.Advisor = paper.HowtoAdvisor{Name: c.Advisor.Name, Email: c.Advisor.Email, Chart: string(c.Advisor.Chart)}
	h.Admins, h.Keepers, h.Readers, h.Model, h.Mailboxes, h.Answers, h.Accounts, h.Hours = f.Admins, f.Keepers, f.Readers, f.Model, f.Mailboxes, f.Answers, f.Accounts, f.Hours
	h.Invoice, h.Quote, h.XRechnung = c.Numbers.Invoice, c.Numbers.Quote, c.Terms.Format == "xrechnung"
	h.Contracts, h.Remind, h.Ask, h.Months = c.Alone.Contracts, c.Alone.Reminders, c.Alone.Quotes, c.Alone.Months
	for _, r := range c.Reminders {
		h.Reminders = append(h.Reminders, paper.HowtoStep(r))
	}
	pdf, err := h.PDF(b.look(ctx, c))
	if err != nil {
		return fmt.Errorf("howto: %w", err)
	}
	store.Note(ctx, "howto", fmt.Sprintf("%s %d", text("Fassung", "Version").Both(), h.Version))
	return b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		file, err := b.keep(ctx, fmt.Sprintf("Verfahrensdokumentation, Fassung %d vom %s.pdf", h.Version, h.Day.String()), pdf)
		if err != nil {
			return err
		}
		if changed == nil {
			changed = []string{}
		}
		_, err = b.DB.Insert(ctx, "howto", store.Set{"version": h.Version, "day": h.Day.String(), "facts": f, "changed": changed, "file": file.ID, "at": b.stamp()})
		return err
	})
}
