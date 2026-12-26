package books

import (
	"context"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/einvoice"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// What goes along with a paper: files a person adds, and the list of the hours it bills. And what was
// bought for a project, billed on to the customer.

// most is what goes along with one paper at most. Many mail servers take no more than that in one mail.
const most = 10 << 20

// enclosures are the files a person picked, each under a name of its own.
func (b *Books) enclosures(ctx context.Context, partner int64, ids []int64) ([]sales.Enclosure, error) {
	var out []sales.Enclosure
	size, names, seen := int64(0), map[string]bool{}, map[int64]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		f, err := b.Files.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM document WHERE (pdf=?1 OR xml=?1) AND partner IS NOT NULL AND partner<>?2`, id, partner); err != nil {
			return nil, err
		} else if n > 0 {
			return nil, fault.New(409, "somebody-elses", "Das ist das Papier eines anderen Kunden. | „"+f.Name+"“ geht niemanden sonst etwas an. | Nimm eine andere Datei.", "This is another customer's paper. | \""+f.Name+"\" is nobody else's business. | Take another file.")
		}
		if einvoice.Kind(f.Name) == "" {
			return nil, fault.New(415, "cannot-go-along",
				"„"+f.Name+"“ kann nicht mitgehen. | Mit Rechnungen dürfen nur PDF, Bilder als PNG oder JPG und Tabellen reisen, sonst weist die Buchhaltung des Kunden sie ab. | Speichere die Datei als PDF und nimm die.",
				"\""+f.Name+"\" cannot go along. | Only PDFs, pictures as PNG or JPG and spreadsheets may travel with an invoice, or the customer's bookkeeping turns it away. | Save the file as a PDF and take that.")
		}
		if size += f.Size; size > most {
			return nil, fault.New(413, "too-much-along",
				"Das ist zu viel für eine Mail. | Zusammen dürfen die Anlagen 10 MB haben, mehr nehmen viele Postfächer nicht an. | Lass eine weg oder nimm kleinere Fassungen.",
				"That is too much for one mail. | The files may have 10 MB in all, many mailboxes take no more. | Leave one out or take smaller versions.")
		}
		ext := path.Ext(f.Name)
		name := f.Name
		for n := 2; names[strings.ToLower(name)]; n++ {
			name = strings.TrimSuffix(f.Name, ext) + " " + strconv.Itoa(n) + ext
		}
		names[strings.ToLower(name)] = true
		out = append(out, sales.Enclosure{File: id, Name: name})
	}
	return out, nil
}

// picked are the files a person added, without what the app made.
func picked(l []sales.Enclosure) []int64 {
	var out []int64
	for _, e := range l {
		if !e.Made {
			out = append(out, e.File)
		}
	}
	return out
}

// hoursOn is the time an invoice bills.
func (b *Books) hoursOn(ctx context.Context, id int64) ([]paper.Time, error) {
	l, err := store.All[Worked](ctx, b.DB, workedCols+`WHERE document=? ORDER BY day, person, id`, id)
	if err != nil {
		return nil, err
	}
	out := make([]paper.Time, len(l))
	for i, w := range l {
		out[i] = paper.Time{What: w.Activity, Note: w.Note, Who: w.Person, Minutes: w.Minutes}
		out[i].Day, _ = sales.ParseDay(w.Day)
	}
	return out, nil
}

// along makes the list of hours when a paper goes out, and reads what an e-invoice that comes alone has to carry.
func (b *Books) along(ctx context.Context, c Company, d *Document, inside bool) ([]einvoice.File, error) {
	if d.Doc.Sheet != "" {
		time, err := b.hoursOn(ctx, d.ID)
		if err != nil {
			return nil, err
		}
		raw, err := paper.Hours{Doc: d.Doc, Time: time}.PDF(b.look(ctx, c))
		if err != nil {
			return nil, err
		}
		f, err := b.keep(ctx, paper.HoursName(d.Doc.Lang)+" "+d.Number+".pdf", raw)
		if err != nil {
			return nil, err
		}
		d.Doc.With = append(d.Doc.With, sales.Enclosure{File: f.ID, Name: f.Name, Made: true})
	}
	if !inside {
		return nil, nil
	}
	var out []einvoice.File
	for _, e := range d.Doc.With {
		_, raw, err := b.Files.Read(ctx, e.File)
		if err != nil {
			return nil, err
		}
		out = append(out, einvoice.File{Name: e.Name, Data: raw})
	}
	return out, nil
}

// Sheet shows the list of hours of a draft before it goes out.
func (b *Books) Sheet(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/hours/{id}", func(w http.ResponseWriter, r *http.Request) {
		p, err := b.Auth.Person(r)
		if err == nil {
			err = b.showHours(w, r.WithContext(who.With(r.Context(), p)))
		}
		if err != nil {
			b.Fail(w, r, err)
		}
	})
}

func (b *Books) showHours(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if !b.Keeps(ctx) {
		return b.keepersOnly(ctx)
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	d, err := b.document(ctx, id)
	if err != nil {
		return err
	}
	d, c, _, err := b.whole(ctx, d)
	if err != nil {
		return err
	}
	time, err := b.hoursOn(ctx, id)
	if err != nil {
		return err
	}
	raw, err := paper.Hours{Doc: d.Doc, Time: time}.PDF(b.look(ctx, c))
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "application/pdf")
	h.Set("Content-Disposition", "inline")
	h.Set("Cache-Control", "no-store")
	_, err = w.Write(raw)
	return err
}

// Cost is something bought for a project that can be billed on.
type Cost struct {
	ID   int64        `json:"id" jsonschema:"the bill"`
	Day  sales.Day    `json:"day,omitzero"`
	Text string       `json:"text"`
	Sum  amount.Cents `json:"sum" jsonschema:"what it cost, without the tax that comes back"`
}

// costsOf are those of a project that nobody billed on yet, up to a day.
func (b *Books) costsOf(ctx context.Context, project int64, until sales.Day, small bool) ([]Cost, error) {
	l, err := store.All[Expense](ctx, b.DB, expenseCols+`WHERE project=?1 AND state='ok' AND billed IS NULL AND (?2='' OR day<=?2) ORDER BY day, id`, project, until.String())
	if err != nil {
		return nil, err
	}
	var out []Cost
	for _, e := range l {
		c := Cost{ID: e.ID, Text: e.Doc.Text, Sum: passes(e.Doc, small)}
		if c.Sum <= 0 { // money that came back is no cost to pass on
			continue
		}
		if e.guessed() { // it is passed on at what it really cost, once the account knows
			continue
		}
		c.Day, _ = sales.ParseDay(e.Day)
		if c.Text == "" && len(e.Doc.Splits) > 0 {
			c.Text = costName(e.Doc.Splits[0].Category).Name[b.Lang()]
		}
		out = append(out, c)
	}
	return out, nil
}

// passes is what an expense cost us: without the tax we get back, with it for a company that gets none back.
func passes(d expense.Doc, small bool) amount.Cents {
	if small {
		return d.Net() + d.Vat()
	}
	return d.Net()
}

// passOn keeps the bills and the lines that pass them on in step: a line that comes takes its bill, one
// that goes sets it free, and no bill is on two invoices.
func (b *Books) passOn(ctx context.Context, now Document, lines []sales.Line) error {
	want := map[int64]bool{}
	for i := range lines {
		if l := &lines[i]; now.Kind != sales.Invoice || want[l.Bill] {
			l.Bill = 0
		} else if l.Bill != 0 {
			want[l.Bill] = true
		}
	}
	has, err := store.All[int64](ctx, b.DB, `SELECT id FROM expense WHERE billed=?`, now.ID)
	if err != nil {
		return err
	}
	_, still, err := b.corrects(ctx, now)
	if err != nil {
		return err
	}
	for _, id := range has {
		if !want[id] {
			if err := b.DB.Update(ctx, "expense", id, store.Set{"billed": nil}); err != nil {
				return err
			}
		}
		delete(want, id)
	}
	for id := range want {
		free, err := store.One[bool](ctx, b.DB, `SELECT count(*) FROM expense WHERE id=? AND state='ok' AND (billed IS NULL OR billed=? OR billed=?)`, id, now.ID, now.Replaces)
		if err != nil {
			return err
		}
		if !free {
			return fault.New(409, "passed-on", "Einer der Belege steht schon auf einer anderen Rechnung. | Sonst würde der Kunde ihn zweimal bezahlen. | Nimm die Zeile weg, oder schreib sie ohne den Beleg.", "One of the bills is on another invoice already. | Otherwise the customer would pay for it twice. | Take the line away, or write it without the bill.").Then("getExpense")
		}
		if with, err := store.One[int64](ctx, b.DB, `SELECT coalesce(billed,0) FROM expense WHERE id=?`, id); err != nil {
			return err
		} else if still && with == now.Replaces {
			continue // it stays with the invoice that still holds, and comes along when this one takes its place
		}
		if err := b.DB.Update(ctx, "expense", id, store.Set{"billed": now.ID}); err != nil {
			return err
		}
	}
	return nil
}

// more is what was bought for the project of a draft and is not on any invoice yet. Where they said that
// it is never billed on, nobody hears of it unless asked.
func (b *Books) more(ctx context.Context, c Company, d Document, asked bool) ([]Cost, error) {
	if d.State != draft || d.Kind != sales.Invoice || d.Step == sales.Part || d.Project == 0 {
		return nil, nil
	}
	p, err := b.project(ctx, d.Project)
	if err != nil || p.Billing != "hours" || !asked && p.PassOn != nil && !*p.PassOn {
		return nil, err
	}
	return b.costsOf(ctx, p.ID, sales.Day{}, c.Tax.Small)
}

// aboutCosts says on a card what became of what was bought for the project: it is on the invoice, or it
// could be and nobody said so yet.
func (b *Books) aboutCosts(ctx context.Context, project, doc int64) (words.T, error) {
	v, err := b.view(ctx, doc)
	if err != nil {
		return words.T{}, err
	}
	if v.Costs > 0 {
		return text(" Dazu kommt, was für das Projekt gekauft wurde.", " What was bought for the project comes with them."), nil
	}
	p, err := b.project(ctx, project)
	if err != nil || p.PassOn != nil {
		return words.T{}, err
	}
	var sum amount.Cents
	for _, c := range v.More {
		sum += c.Sum
	}
	if sum == 0 {
		return words.T{}, nil
	}
	return text(" Für "+sum.Text("de", "EUR")+" wurde dafür auch eingekauft. Das steht noch nicht mit darauf, auf der Seite der Rechnung geht das mit einem Klick.",
		" Things for "+sum.Text("en", "EUR")+" were bought for it too. They are not on it yet; one click on the invoice's page adds them."), nil
}

type costsIn struct {
	ID     int64        `json:"id" jsonschema:"the draft" named:"paper"`
	Bills  []int64      `json:"bills,omitempty" jsonschema:"which, by the number of the bill; left out: all that are not billed on yet"`
	Markup *amount.Rate `json:"markup,omitempty" jsonschema:"per cent on top; left out: as the last time for this project"`
}

// addCosts puts what was bought for a project on a draft for it.
func (b *Books) addCosts(ctx context.Context, in costsIn) (DocumentView, error) {
	d, err := b.document(ctx, in.ID)
	if err != nil {
		return DocumentView{}, err
	}
	if d.State != draft {
		return DocumentView{}, issuedStays(d)
	}
	c, err := b.company(ctx)
	if err != nil {
		return DocumentView{}, err
	}
	l, err := b.more(ctx, c, d, true)
	if err != nil {
		return DocumentView{}, err
	}
	if in.Bills != nil {
		l = slices.DeleteFunc(l, func(x Cost) bool { return !slices.Contains(in.Bills, x.ID) })
	}
	if len(l) == 0 {
		return DocumentView{}, fault.New(409, "nothing-to-pass-on", "Hier ist nichts weiterzuberechnen. | Alles, was für das Projekt gekauft wurde, steht schon auf einer Rechnung, oder die Rechnung gehört zu keinem Projekt nach Stunden. | Ordne den Beleg dem Projekt zu, dann geht es.", "There is nothing to bill on here. | Everything bought for the project is on an invoice already, or this invoice belongs to no project by the hour. | Put the bill with the project, then it works.").Then("updateExpense")
	}
	p, err := b.project(ctx, d.Project)
	if err != nil {
		return DocumentView{}, err
	}
	on := true
	keep := billIn{Costs: &on, Markup: in.Markup}.how(&p)
	lang := d.Doc.Lang
	if lang == "" {
		if lang, err = b.langOf(ctx, d.Partner); err != nil {
			return DocumentView{}, err
		}
	}
	dr := d.draft()
	dr.Lines = append(dr.Lines, costLines(l, p.Markup, lang)...)
	err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		if keep != nil {
			if err := b.DB.Update(ctx, "project", p.ID, keep); err != nil {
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
}

// lines are they as an invoice shows them. What is added on top is in the price and stands nowhere.
func costLines(l []Cost, markup amount.Rate, lang string) []sales.Line {
	var out []sales.Line
	for _, c := range l {
		x := sales.Line{Title: c.Text, Qty: amount.One, Unit: "flat", Price: c.Sum + c.Sum.Percent(markup), Bill: c.ID}
		if !c.Day.IsZero() {
			x.Text = map[bool]string{true: "of ", false: "vom "}[lang == "en"] + c.Day.Text(lang)
		}
		out = append(out, x)
	}
	return out
}
