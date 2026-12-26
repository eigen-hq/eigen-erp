package books

import (
	"context"
	"fmt"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/outlook"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// What an AI reads of the long answers. It reads an answer again with every step it takes, so what only a page
// draws stays out: our own letterhead on every invoice, the balance of each day behind the chart, the picture
// of a receipt. A list for it ends after some lines and begins with what all of them come to, so that no model
// ever adds up a column. A field here hides the one of the same name in the long type.

// lines is how much of a list an AI gets. Whoever needs more narrows it, or wants the file.
const lines = 40

// out marks a field that an AI does not get.
type out = *struct{}

// Come is what the papers of a list come to.
type Come struct {
	Kind  string       `json:"kind,omitempty"`
	Count int          `json:"count"`
	In    amount.Cents `json:"in,omitempty"`
	Out   amount.Cents `json:"out,omitempty"`
	Net   amount.Cents `json:"net,omitempty"`
	Gross amount.Cents `json:"gross,omitempty"`
	Open  amount.Cents `json:"open,omitempty"`
}

// part cuts a list for an AI and says what it left out. all: nothing older is missing behind it.
func part[T any](l []T, all bool, narrow string) ([]T, string) {
	if len(l) <= lines && all {
		return l, ""
	}
	n := fmt.Sprintf("the first %d of %d", min(lines, len(l)), len(l))
	if !all {
		n += " and more that are older"
	}
	return l[:min(lines, len(l))], "These are " + n + ". sums are those of all " + fmt.Sprint(len(l)) + ". Narrow it" + narrow + ", or give the person the whole list as a file (exportList)."
}

func each[T, S any](l []T, f func(T) S) []S {
	s := make([]S, len(l))
	for i, x := range l {
		s[i] = f(x)
	}
	return s
}

type briefPaper struct {
	DocumentLine
	Paid   amount.Cents `json:"paid,omitempty"`
	SentAt string       `json:"sentAt,omitempty"`
	Handed out          `json:"handed,omitempty"`
}

func shortPaper(d DocumentLine) briefPaper {
	return briefPaper{DocumentLine: d, Paid: d.Paid, SentAt: onlyDay(d.SentAt)}
}

// onlyDay is the day of a moment.
func onlyDay(at string) string { return at[:min(len(at), len("2006-01-02"))] }

func paperSums(l []DocumentLine) []Come {
	var sums []Come
	for _, kind := range []sales.Kind{sales.Invoice, sales.Cancellation, sales.Quote} {
		c, draft := Come{Kind: string(kind)}, Come{Kind: string(kind) + ", draft"}
		for _, d := range l {
			if d.Kind != kind {
				continue
			}
			to := &c
			if d.State == "draft" {
				to = &draft
			}
			to.Count, to.Net, to.Gross = to.Count+1, to.Net+d.Net, to.Gross+d.Gross
			if kind != sales.Quote && d.State == "open" {
				to.Open += d.Gross - d.Paid
			}
		}
		for _, c := range []Come{c, draft} {
			if c.Count > 0 {
				sums = append(sums, c)
			}
		}
	}
	return sums
}

type briefBill struct {
	ExpenseLine
	Kinds  []Category   `json:"kinds,omitempty"`
	Paid   amount.Cents `json:"paid,omitempty"`
	Page   out          `json:"page,omitempty"`
	Handed out          `json:"handed,omitempty"`
	At     out          `json:"at,omitempty"`
}

func shortBill(e ExpenseLine) briefBill {
	b := briefBill{ExpenseLine: e, Kinds: e.Kinds, Paid: e.Paid}
	if len(b.Kinds) < 2 {
		b.Kinds = nil // category says it
	}
	return b
}

func billSums(l []ExpenseLine) []Come {
	c := Come{Count: len(l)}
	for _, e := range l {
		if c.Gross += e.Gross; e.State != gone && (e.How == "transfer" || e.How == "person") {
			c.Open += e.Gross - e.Paid
		}
	}
	return []Come{c}
}

type briefEntry struct {
	Entry
	IBAN   out         `json:"iban,omitempty"`
	Handed out         `json:"handed,omitempty"`
	At     out         `json:"at,omitempty"`
	Why    string      `json:"why,omitempty"`
	Papers []briefPaid `json:"papers"`
}

type briefPaid struct {
	Paid
	Sum amount.Cents `json:"sum,omitempty"`
}

func shortEntry(e Entry) briefEntry {
	b := briefEntry{Entry: e, Why: e.Why}
	if e.State == "done" {
		b.Why = "" // how it was found matters while somebody has to decide
	}
	for _, p := range e.Papers {
		s := briefPaid{Paid: p, Sum: p.Sum}
		if len(e.Papers) == 1 && p.Sum == e.Sum.Abs() {
			s.Sum = 0 // all of it
		}
		b.Papers = append(b.Papers, s)
	}
	return b
}

func entrySums(l []Entry) []Come {
	c := Come{Count: len(l)}
	for _, e := range l {
		if e.Sum > 0 {
			c.In += e.Sum
		} else {
			c.Out -= e.Sum
		}
	}
	return []Come{c}
}

type briefPartner struct {
	PartnerLine
	Owes  amount.Cents `json:"owes,omitempty"`
	Late  amount.Cents `json:"late,omitempty"`
	Owed  amount.Cents `json:"owed,omitempty"`
	Look  amount.Cents `json:"look,omitempty"`
	Sold  amount.Cents `json:"sold,omitempty"`
	SoldB amount.Cents `json:"soldBefore,omitempty"`
	Net   amount.Cents `json:"net,omitempty"`
	Spent amount.Cents `json:"spent,omitempty"`
	SpenB amount.Cents `json:"spentBefore,omitempty"`
}

func shortPartner(p PartnerLine) briefPartner {
	return briefPartner{p, p.Owes, p.Late, p.Owed, p.Look, p.Sold, p.SoldBefore, p.Net, p.Spent, p.SpentBefore}
}

// moved is money expected to move, with the balance after its day.
type moved struct {
	outlook.Item
	Then *amount.Cents `json:"then,omitempty"`
}

// ahead60 is the outlook in words: what comes and goes, and what is left at the end of each such day.
type ahead60 struct {
	Items []moved       `json:"items"`
	Low   outlook.Point `json:"low"`
	End   outlook.Point `json:"end"`
}

func shortOutlook(o outlook.Outlook) ahead60 {
	a := ahead60{Low: o.Low}
	then := map[string]amount.Cents{}
	for _, p := range o.Points {
		then[p.Day.String()], a.End = p.Sum, p
	}
	for i, x := range o.Items {
		m := moved{Item: x}
		if sum, ok := then[x.Day.String()]; ok && (i == len(o.Items)-1 || o.Items[i+1].Day != x.Day) {
			m.Then = &sum
		}
		a.Items = append(a.Items, m)
	}
	return a
}

type briefWorked struct {
	Worked
	Project  out   `json:"project,omitempty"`
	At       out   `json:"at,omitempty"`
	Billable *bool `json:"billable,omitempty"`
	Approved *bool `json:"approved,omitempty"`
}

func shortWorked(w Worked) briefWorked {
	b, no := briefWorked{Worked: w}, false
	if !w.Billable {
		b.Billable = &no
	}
	if !w.Approved {
		b.Approved = &no
	}
	return b
}

// doing is what one person did of one thing on a project.
type doing struct {
	Person   string `json:"person"`
	Activity string `json:"activity,omitempty"`
	Minutes  int    `json:"minutes"`
}

func hoursOf(l []Worked) []doing {
	var hs []doing
	at := map[[2]string]int{}
	for _, w := range l {
		k := [2]string{w.Person, w.Activity}
		i, ok := at[k]
		if !ok {
			i = len(hs)
			at[k], hs = i, append(hs, doing{Person: w.Person, Activity: w.Activity})
		}
		hs[i].Minutes += w.Minutes
	}
	return hs
}

// briefDoc is what stands on a paper, without who we are: getCompany says that.
type briefDoc struct {
	sales.Doc
	Kind   out `json:"kind,omitempty"`
	Number out `json:"number,omitempty"`
	Seller out `json:"seller,omitempty"`
	Title  out `json:"title,omitempty"`
}

type briefSent struct {
	Sent
	Text string `json:"text,omitempty"`
}

type briefView struct {
	DocumentView
	Doc     briefDoc     `json:"doc"`
	Mail    *Mail        `json:"mail,omitempty"`
	Mails   []briefSent  `json:"mails"`
	Related []briefPaper `json:"related"`
	Handed  out          `json:"handed,omitempty"`
	At      out          `json:"at,omitempty"`
	Usual   out          `json:"usual,omitempty"`
}

func shortView(v DocumentView) briefView {
	b := briefView{DocumentView: v, Doc: briefDoc{Doc: v.Doc}, Mail: &v.Mail, Related: each(v.Related, shortPaper)}
	for i, m := range v.Mails {
		s := briefSent{Sent: m, Text: m.Text}
		if i > 2 {
			s.Text = "" // the subject says which it was
		}
		b.Mails = append(b.Mails, s)
	}
	if v.SentAt != "" {
		b.Mail = nil // mails has it as it went out
	}
	return b
}

// briefly gives every operation its short answer.
func (b *Books) briefly() {
	for _, o := range b.R.All() {
		if o.Brief == nil {
			o.Brief = brief
		}
	}
}

// brief is what an AI reads of an answer. It goes by what the answer is and not by who gives it: a paper is
// the same thing whether somebody looked at it, wrote it or sent it.
func brief(_ context.Context, a any) any {
	switch a := a.(type) {
	case Today:
		return struct {
			Today
			Past    out     `json:"past,omitempty"`
			Outlook ahead60 `json:"outlook"`
		}{Today: a, Outlook: shortOutlook(a.Outlook)}
	case papersOut:
		l, says := part(a.Papers, !a.More, " by kind, state, customer, project, days or words")
		return struct {
			Says   string       `json:"says,omitempty"`
			Sums   []Come       `json:"sums"`
			Papers []briefPaper `json:"papers"`
		}{says, paperSums(a.Papers), each(l, shortPaper)}
	case billsOut:
		l, says := part(a.Expenses, !a.More, " by state, supplier, project, category, days or words")
		return struct {
			Says     string      `json:"says,omitempty"`
			Sums     []Come      `json:"sums"`
			Expenses []briefBill `json:"expenses"`
		}{says, billSums(a.Expenses), each(l, shortBill)}
	case entriesOut:
		l, says := part(a.Entries, !a.More, " by state, days or words")
		return struct {
			Says     string       `json:"says,omitempty"`
			Accounts []Account    `json:"accounts"`
			Sums     []Come       `json:"sums"`
			Entries  []briefEntry `json:"entries"`
		}{says, a.Accounts, entrySums(a.Entries), each(l, shortEntry)}
	case partnersOut:
		l, says := a.Partners, ""
		if len(l) > lines {
			l, says = l[:lines], fmt.Sprintf("These are the first %d of %d. Look for one by name, place or mail address.", lines, a.Total)
		}
		return struct {
			partnersOut
			Partners []briefPartner `json:"partners"`
			Removed  []briefPartner `json:"removed,omitempty"`
			Says     string         `json:"says,omitempty"`
		}{a, each(l, shortPartner), each(a.Removed, shortPartner), says}
	case PartnerView:
		papers, old := part(a.Papers, true, "")
		bills, older := part(a.Bills, true, "")
		b := struct {
			PartnerView
			Sum      briefPartner `json:"sum"`
			Papers   []briefPaper `json:"papers"`
			PaperSum []Come       `json:"papersComeTo,omitempty"`
			Bills    []briefBill  `json:"bills"`
			BillSum  []Come       `json:"billsComeTo,omitempty"`
			Says     string       `json:"says,omitempty"`
		}{PartnerView: a, Sum: shortPartner(a.Sum), Papers: each(papers, shortPaper), PaperSum: paperSums(a.Papers), Bills: each(bills, shortBill)}
		if len(a.Bills) > 0 {
			b.BillSum = billSums(a.Bills)
		}
		if old+older != "" {
			b.Says = fmt.Sprintf("Only the first %d of each. listDocuments and listExpenses with partner narrow them; the sums are those of all.", lines)
		}
		return b
	case ProjectView:
		b := struct {
			ProjectView
			Hours  []doing       `json:"hours"`
			Worked []briefWorked `json:"worked"`
			Papers []briefPaper  `json:"papers"`
			Bills  []briefBill   `json:"bills"`
			Says   string        `json:"says,omitempty"`
		}{ProjectView: a, Hours: hoursOf(a.Worked), Papers: each(a.Papers, shortPaper), Bills: each(a.Bills, shortBill)}
		b.Worked = each(a.Worked[:min(lines, len(a.Worked))], shortWorked)
		if len(a.Worked) > lines {
			b.Says = fmt.Sprintf("worked are the newest %d of %d bookings; hours are all of them, in minutes by person and activity.", lines, len(a.Worked))
		}
		return b
	case DocumentView:
		return shortView(a)
	}
	return a
}
