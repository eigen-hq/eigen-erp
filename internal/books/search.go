package books

import (
	"context"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// One search over everything, for whoever does not know which list a thing is on: people's own assistants and
// the search of the cell, which opens a hit with one press. It compares like every other search here (find.go).
// What a thing is and how it stands are among its words, so "open invoices Weber" finds what it says.

// Hit is one thing a search found.
type Hit struct {
	Ref   string       `json:"ref" jsonschema:"what it is and its id, such as document/12"`
	Title string       `json:"title"`
	Text  string       `json:"text,omitempty" jsonschema:"the most important about it in one line"`
	URL   string       `json:"url" jsonschema:"where it opens"`
	Day   string       `json:"day,omitempty"`
	Sum   amount.Cents `json:"sum,omitempty" jsonschema:"what it comes to, with tax; of a contract each time, without"`
}

type found struct {
	Found []Hit `json:"found"`
	More  bool  `json:"more,omitempty" jsonschema:"there is more: narrow it"`
}

type searchIn struct {
	Text  string `json:"text" jsonschema:"words that all have to fit: names, numbers, what it is for, the beginning of a sum, also what it is and how it stands, such as open invoices Weber"`
	Limit int    `json:"limit,omitempty" jsonschema:"how many at most, 10 when left out"`
}

// What people call a kind of thing and how it stands, in every form they write it.
const (
	calledPartner  = "kunde kunden kundin kundinnen lieferant lieferanten lieferantin kontakt kontakte customer customers supplier suppliers contact contacts"
	calledProject  = "projekt projekte project projects"
	calledContract = "vertrag verträge vertrags contract contracts"
	calledInvoice  = "rechnung rechnungen ausgangsrechnung ausgangsrechnungen invoice invoices"
	calledQuote    = "angebot angebote angebots quote quotes offer offers"
	calledCancel   = "storno stornos stornorechnung stornorechnungen stornierung cancellation cancellations"
	calledExpense  = "beleg belege rechnung rechnungen eingangsrechnung eingangsrechnungen ausgabe ausgaben quittung quittungen bill bills receipt receipts expense expenses invoice invoices"
	calledEntry    = "zahlung zahlungen buchung buchungen kontobewegung kontobewegungen payment payments movement movements"
	calledOpen     = "offen offene offenes offener offenen unbezahlt unbezahlte unbezahltes unbezahlter unbezahlten open unpaid"
	calledLate     = "überfällig überfällige überfälliges überfälliger überfälligen overdue late"
	calledPaid     = "bezahlt bezahlte bezahltes bezahlter bezahlten paid"
	calledDraft    = "entwurf entwürfe draft drafts"
	calledDone     = "fertig fertige fertiges fertigen erledigt done"
	calledYes      = "angenommen angenommene angenommenes angenommenen accepted"
	calledNo       = "abgelehnt abgelehnte abgelehntes abgelehnten declined"
	calledBack     = "storniert stornierte stornierten cancelled"
)

// says are the words of the search that call a thing so. Half a word does not: whoever begins to type "Rei" looks
// for Reinhardt, and not for every invoice there is.
func (in searchIn) says(called string) string {
	all := searched(called)
	return strings.Join(slices.DeleteFunc(searched(in.Text), func(w string) bool { return !slices.Contains(all, w) }), " ")
}

func (b *Books) searchOps() {
	op.Add(b.R, op.Op{Name: "search", Kind: op.Read, Title: text("Überall suchen", "Search everywhere"),
		About: "Finds anything in the books by a few words: contacts, projects, quotes, invoices, bills, contracts and movements on the account, a few of each. For all of one kind, or sums, take its list."},
		b.search)
}

func (b *Books) search(ctx context.Context, in searchIn) (found, error) {
	if len(searched(in.Text)) == 0 {
		return found{}, fault.Bad("Wonach soll ich suchen? | | Schreib einen Namen, eine Nummer oder einen Betrag.", "What are you looking for? | | Write a name, a number or a sum.")
	}
	if in.Limit <= 0 {
		in.Limit = 10
	}
	in.Limit = min(in.Limit, lines)
	in.Text = telling(in.Text)
	var kinds [][]Hit
	for _, f := range []func(context.Context, searchIn) ([]Hit, error){b.partnerHits, b.projectHits, b.paperHits, b.billHits, b.contractHits, b.entryHits} {
		l, err := f(ctx, in)
		if err != nil {
			return found{}, err
		}
		kinds = append(kinds, l)
	}
	take, left := make([]int, len(kinds)), in.Limit
	for more := true; more && left > 0; { // one of each in turn, so that a hundred invoices never hide the contact
		more = false
		for i, l := range kinds {
			if left > 0 && take[i] < len(l) {
				take[i]++
				left--
				more = true
			}
		}
	}
	out := found{Found: []Hit{}}
	for i, l := range kinds {
		out.Found = append(out.Found, l[:take[i]]...)
		out.More = out.More || take[i] < len(l)
	}
	return out, nil
}

// telling leaves out the words between the words, unless there are no others.
func telling(s string) string {
	some := slices.DeleteFunc(strings.Fields(s), func(w string) bool { return slices.Contains(between, strings.ToLower(w)) })
	if len(some) == 0 {
		return s
	}
	return strings.Join(some, " ")
}

var between = strings.Fields("a alle all an aus bei das der die für from in mit of the to und and über von vom with zu")

// hit puts one together: what does not apply stays out of its line.
func (b *Books) hit(kind string, id int64, title string, says ...string) Hit {
	r := ref(kind, id)
	some := says[:0]
	for _, s := range says {
		if s = strings.TrimSpace(s); s != "" && s != title {
			some = append(some, s)
		}
	}
	return Hit{Ref: r, Title: title, Text: strings.Join(some, ", "), URL: strings.TrimRight(b.Config.URL, "/") + "/to/" + r}
}

func (b *Books) partnerHits(ctx context.Context, in searchIn) ([]Hit, error) {
	l, err := store.All[PartnerLine](ctx, b.DB, `SELECT * FROM (`+partnerLines+`WHERE gone=0 AND (finds(?3, 0, name, party->>'city', party->>'email', party->>'contact', ?4) OR trim(?3) IN (CAST(customer AS TEXT), CAST(supplier AS TEXT), customer_was, supplier_was)))
		ORDER BY late>0 DESC, owes+owed>0 DESC, sold+sold_before+spent+spent_before DESC, name COLLATE NOCASE LIMIT ?5`, b.Today().String(), b.newYear(), in.Text, in.says(calledPartner), in.Limit+1)
	lang := who.From(ctx).Lang
	return each(l, func(p PartnerLine) Hit {
		var staff, owes, owed words.T
		if p.Staff {
			staff = text("arbeitet hier", "works here")
		}
		if p.Owes > 0 {
			owes = text("schuldet uns "+p.Owes.Text("de", ""), "owes us "+p.Owes.Text("en", ""))
		}
		if p.Late > 0 {
			owes = text(owes.De+" (überfällig: "+p.Late.Text("de", "")+")", owes.En+" (overdue: "+p.Late.Text("en", "")+")")
		}
		if p.Owed > 0 {
			owed = text("bekommt noch "+p.Owed.Text("de", ""), "still gets "+p.Owed.Text("en", ""))
		}
		return b.hit("partner", p.ID, p.Name, staff.In(lang), p.City, p.Email, owes.In(lang), owed.In(lang))
	}), err
}

func (b *Books) projectHits(ctx context.Context, in searchIn) ([]Hit, error) {
	l, err := b.projects(ctx, `finds(?1, 0, p.name, p.number, c.name, ?2, iif(p.state='open', ?3, ?4))`, in.Text, in.says(calledProject), in.says(calledOpen), in.says(calledDone))
	lang := who.From(ctx).Lang
	return each(l[:min(len(l), in.Limit+1)], func(p ProjectLine) Hit {
		state, open := text("läuft", "under way"), words.T{}
		if p.State != "open" {
			state = text("fertig", "done")
		}
		if p.OpenSum > 0 {
			open = text(p.OpenSum.Text("de", "")+" noch nicht abgerechnet", p.OpenSum.Text("en", "")+" not billed yet")
		}
		return b.hit("project", p.ID, p.Name, p.Number, p.Who, state.In(lang), open.In(lang))
	}), err
}

var paperState = map[string]words.T{"draft": text("Entwurf", "draft"), "open": text("offen", "open"), "paid": text("bezahlt", "paid"), "cancelled": text("storniert", "cancelled"), "lost": text("aufgegeben", "given up"),
	merged: text("in der Schlussrechnung", "in the final invoice"), "sent": text("verschickt", "sent"), "accepted": text("angenommen", "accepted"), "declined": text("abgelehnt", "declined")}

func (b *Books) paperHits(ctx context.Context, in searchIn) ([]Hit, error) {
	l, _, err := b.documentsUpTo(ctx, in.Limit+1, `finds(?1, d.gross, d.number, d.title, coalesce(p.name, d.doc->>'$.buyer.name'), (SELECT group_concat(coalesce(x.value->>'$.title','')||' '||coalesce(x.value->>'$.text',''), ' ') FROM json_each(d.doc,'$.lines') x),
		CASE d.kind WHEN 'invoice' THEN ?3 WHEN 'quote' THEN ?4 ELSE ?5 END,
		CASE d.state WHEN 'open' THEN ?6 WHEN 'sent' THEN ?6 WHEN 'paid' THEN ?7 WHEN 'draft' THEN ?8 WHEN 'accepted' THEN ?9 WHEN 'declined' THEN ?10 WHEN 'cancelled' THEN ?11 END,
		iif(d.kind='invoice' AND d.state='open' AND d.due<?2, ?12, ''))`, in.Text, b.Today().String(), in.says(calledInvoice), in.says(calledQuote), in.says(calledCancel),
		in.says(calledOpen), in.says(calledPaid), in.says(calledDraft), in.says(calledYes), in.says(calledNo), in.says(calledBack), in.says(calledLate))
	lang := who.From(ctx).Lang
	return each(l, func(d DocumentLine) Hit {
		title := strings.TrimSpace(paper.NameOf(d.Kind, d.Step, lang) + " " + d.Number)
		if d.Name != "" {
			title += text(" an ", " to ").In(lang) + d.Name
		}
		state := paperState[d.State].In(lang)
		switch {
		case d.State == "open" && d.Late > 0:
			state = text(counted(d.Late, "seit einem Tag überfällig", "seit %d Tagen überfällig"), counted(d.Late, "one day overdue", "%d days overdue")).In(lang)
		case d.State == "open" && d.Paid != 0:
			state = text("davon "+d.Paid.Text("de", "")+" bezahlt", d.Paid.Text("en", "")+" of it paid").In(lang)
		}
		h := b.hit("document", d.ID, title, d.Gross.Text(lang, ""), state, d.Title, dayIn(d.Day, lang))
		h.Day, h.Sum = d.Day, d.Gross
		return h
	}), err
}

func (b *Books) billHits(ctx context.Context, in searchIn) ([]Hit, error) {
	l, _, err := b.expensesUpTo(ctx, in.Limit+1, `e.state<>'gone' AND finds(?1, e.gross, coalesce(p.name, nullif(e.doc->>'$.supplier.name',''), f.name), e.number, e.doc->>'$.text', e.note, ?2, iif(e.how IN ('transfer','person') AND e.gross<>e.paid, ?3, ?4), iif(e.how='transfer' AND e.gross<>e.paid AND e.due<>'' AND e.due<?5, ?6, ''))`,
		in.Text, in.says(calledExpense), in.says(calledOpen), in.says(calledPaid), b.Today().String(), in.says(calledLate))
	lang := who.From(ctx).Lang
	return each(l, func(e ExpenseLine) Hit {
		title, number, state := e.Name, "", text("bezahlt", "paid")
		if title == "" {
			title = text("Beleg", "Bill").In(lang)
		}
		if e.Number != "" {
			number = text("Nr. ", "no. ").In(lang) + e.Number
		}
		switch {
		case e.State == reading:
			state = text("wird gerade gelesen", "being read")
		case e.State == look:
			state = text("wartet auf Durchsicht", "waits for a look")
		case (e.How == "transfer" || e.How == "person") && e.Gross != e.Paid:
			state = text("noch nicht bezahlt", "not paid yet")
		}
		h := b.hit("expense", e.ID, title, e.Gross.Text(lang, ""), state.In(lang), e.Text, number, dayIn(e.Day, lang))
		h.Day, h.Sum = e.Day, e.Gross
		return h
	}), err
}

func (b *Books) contractHits(ctx context.Context, in searchIn) ([]Hit, error) {
	l, err := b.contracts(ctx, `finds(?1, 0, c.name, p.name, ?2)`, in.Text, in.says(calledContract))
	lang := who.From(ctx).Lang
	return each(l[:min(len(l), in.Limit+1)], func(c Contract) Hit {
		every := text(counted(c.Months, "jeden Monat", "alle %d Monate"), counted(c.Months, "every month", "every %d months"))
		state := map[string]words.T{"paused": text("ruht", "paused"), "ended": text("beendet", "ended")}[c.State]
		h := b.hit("contract", c.ID, c.Name, c.Who, c.Net.Text(lang, "")+" "+every.In(lang), state.In(lang))
		h.Sum = c.Net
		return h
	}), err
}

// entryHits leaves out what a paper belongs to: that is found as the paper.
func (b *Books) entryHits(ctx context.Context, in searchIn) ([]Hit, error) {
	l, _, err := b.entriesUpTo(ctx, in.Limit+1, `NOT EXISTS (SELECT 1 FROM payment y WHERE y.entry=e.id) AND finds(?1, e.sum, e.name, e.text, ?2, iif(e.state='open',?3,''))`, in.Text, in.says(calledEntry), in.says(calledOpen))
	lang := who.From(ctx).Lang
	return each(l, func(e Entry) Hit {
		way, state := text("eingegangen", "came in"), words.T{}
		if e.Sum < 0 {
			way = text("abgegangen", "went out")
		}
		if e.State == "open" {
			state = text("noch nicht zugeordnet", "nobody said yet what it is for")
		}
		title := e.Name
		if title == "" {
			title = short(firstLine(e.Text), 60)
		}
		h := b.hit("entry", e.ID, title, e.Sum.Abs().Text(lang, "")+" "+way.In(lang), state.In(lang), short(firstLine(e.Text), 120), dayIn(e.Day, lang))
		h.Day, h.Sum = e.Day, e.Sum
		return h
	}), err
}

// dayIn is a day as people read it, "" for none.
func dayIn(day, lang string) string {
	d, err := sales.ParseDay(day)
	if err != nil || day == "" {
		return ""
	}
	return d.Long(lang)
}
