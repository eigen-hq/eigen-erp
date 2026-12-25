package books

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/accounts"
	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/outlook"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// Year is how the business goes: a year in one view, by the same rules as its months.
type Year struct {
	Year int    `json:"year"`
	Says string `json:"says" jsonschema:"how the year goes, in one sentence"`
	// Means says what the numbers are, so that nobody takes them for the tax result.
	Means   string       `json:"means" jsonschema:"what these numbers are and are not; say it along when someone wants to rely on them"`
	Notes   []YearNote   `json:"notes" jsonschema:"what is not in the numbers yet"`
	Running bool         `json:"running" jsonschema:"the year is not over"`
	In      amount.Cents `json:"in" jsonschema:"earned, without tax"`
	Out     amount.Cents `json:"out" jsonschema:"spent, without tax"`
	Left    amount.Cents `json:"left" jsonschema:"what is left over; below zero: more was spent than earned"`
	// Before is the year before up to the same day, and only when it is here whole.
	Before    *YearBefore    `json:"before,omitempty" jsonschema:"the year before up to the same day of the year; missing when its papers are not here from its start"`
	Months    []YearMonth    `json:"months" jsonschema:"January to December, or up to this month"`
	Customers []YearCustomer `json:"customers" jsonschema:"who we earned most with, the best first"`
	Others    Heap           `json:"others" jsonschema:"all further customers together"`
	Costs     []YearCost     `json:"costs" jsonschema:"where the money went, the largest first; listSpending opens one"`
	Pays      YearPays       `json:"pays" jsonschema:"how fast customers paid this year"`
	Open      Heap           `json:"open" jsonschema:"invoices written up to the end of this year that are not paid today, with tax"`
	Late      Heap           `json:"late" jsonschema:"of those, what is overdue"`
	Years     []int          `json:"years" jsonschema:"the years there is something of, newest first"`
	Small     *SmallView     `json:"small,omitempty" jsonschema:"for a business without VAT: how far it is to the limits"`
}

// YearNote is something the numbers leave out, and where it can be set right.
type YearNote struct {
	Kind string `json:"kind" jsonschema:"unclear: payments without a paper; look: bills nobody looked at yet; wages: no bank account, so no wages; lost: invoices given up; small: costs with their tax"`
	Says string `json:"says"`
}

// YearBefore is the same stretch a year earlier.
type YearBefore struct {
	Year  int          `json:"year"`
	Until string       `json:"until" jsonschema:"the last day counted"`
	In    amount.Cents `json:"in"`
	Out   amount.Cents `json:"out"`
	Left  amount.Cents `json:"left"`
}

// YearMonth is a column of the picture.
type YearMonth struct {
	Month  string        `json:"month"`
	In     amount.Cents  `json:"in"`
	Out    amount.Cents  `json:"out"`
	Before *amount.Cents `json:"before,omitempty" jsonschema:"what was left over in the same month a year earlier; for the running month up to the same day"`
}

// YearCustomer is who we earned with.
type YearCustomer struct {
	ID     int64        `json:"id,omitempty" jsonschema:"the contact"`
	Name   string       `json:"name"`
	Sum    amount.Cents `json:"sum" jsonschema:"without tax"`
	Papers int          `json:"papers" jsonschema:"invoices"`
	Share  int          `json:"share" jsonschema:"per cent of what was earned"`
}

// YearCost is a kind of cost, beside what it was a year earlier.
type YearCost struct {
	MonthCost
	Before amount.Cents `json:"before,omitempty" jsonschema:"a year earlier, up to the same day"`
}

// YearPays is how fast the money came.
type YearPays struct {
	Papers int         `json:"papers" jsonschema:"invoices that were paid in full this year; the rest counts only from a few on"`
	Days   int         `json:"days" jsonschema:"days from the invoice to the last of its money, on average"`
	Late   int         `json:"late" jsonschema:"days after the due day, on average; below zero: before it"`
	InTime int         `json:"inTime" jsonschema:"how many of them were paid by the due day"`
	Before int         `json:"before,omitempty" jsonschema:"the days in the year before; missing when nobody paid then"`
	Slow   []SlowPayer `json:"slow" jsonschema:"who takes longest after the due day, at least two invoices each"`
}

// SlowPayer is a customer we wait for.
type SlowPayer struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Late   int    `json:"late" jsonschema:"days after the due day, on average"`
	Papers int    `json:"papers"`
}

// Spending is what is behind one kind of cost in a year.
type Spending struct {
	Year     int            `json:"year"`
	Category string         `json:"category"`
	Name     string         `json:"name"`
	Sum      amount.Cents   `json:"sum"`
	By       []SpendingBy   `json:"by" jsonschema:"to whom it went, the largest first"`
	Items    []SpendingItem `json:"items" jsonschema:"the papers and movements, newest first, up to 500"`
}

// SpendingBy is what went to one of them.
type SpendingBy struct {
	Name  string       `json:"name"`
	Count int          `json:"count"`
	Sum   amount.Cents `json:"sum"`
}

// SpendingItem is one paper or movement.
type SpendingItem struct {
	Ref  string       `json:"ref"`
	Name string       `json:"name"`
	Day  string       `json:"day"`
	Sum  amount.Cents `json:"sum"`
}

// monthSum is a month with its kinds of cost.
type monthSum struct {
	Month
	costs map[string]amount.Cents
}

// monthSums adds up the months of a stretch at once, by the same rules as month does for one: a
// handful of statements, however many months. What is missing is counted by monthMissing.
func (b *Books) monthSums(ctx context.Context, c Company, from, to string) (map[string]*monthSum, error) {
	out := map[string]*monthSum{}
	at := func(m string) *monthSum {
		s, ok := out[m]
		if !ok {
			s = &monthSum{Month: Month{Month: m}, costs: map[string]amount.Cents{}}
			out[m] = s
		}
		return s
	}
	docs, err := store.All[struct {
		Month  string       `json:"month"`
		Net    amount.Cents `json:"net"`
		Papers int          `json:"papers"`
		Fresh  int          `json:"fresh"`
	}](ctx, b.DB, `SELECT substr(day,1,7) AS month, sum(net) AS net, count(*) AS papers, sum(handed='') AS fresh
		FROM document WHERE kind<>'quote' AND issued_at<>'' AND brought=0 AND day BETWEEN ? AND ? GROUP BY 1`, from, to)
	if err != nil {
		return nil, err
	}
	for _, d := range docs {
		s := at(d.Month)
		s.In, s.Papers = d.Net, d.Papers
		s.Fresh += d.Fresh
	}
	gone, err := store.All[struct {
		Month string       `json:"month"`
		Net   amount.Cents `json:"net"`
	}](ctx, b.DB, `SELECT substr(l.day,1,7) AS month, `+givenUp+` WHERE l.day BETWEEN ? AND ? GROUP BY 1`, from, to)
	if err != nil {
		return nil, err
	}
	for _, g := range gone {
		at(g.Month).In -= g.Net
	}
	bills, err := store.All[struct {
		Month string `json:"month"`
		Bills int    `json:"bills"`
		Fresh int    `json:"fresh"`
	}](ctx, b.DB, `SELECT substr(day,1,7) AS month, count(*) AS bills, sum(handed='') AS fresh FROM expense WHERE state='ok' AND day BETWEEN ? AND ? GROUP BY 1`, from, to)
	if err != nil {
		return nil, err
	}
	for _, e := range bills {
		s := at(e.Month)
		s.Bills = e.Bills
		s.Fresh += e.Fresh
	}
	parts, err := store.All[struct {
		Month    string       `json:"month"`
		Category string       `json:"category"`
		Net      amount.Cents `json:"net"`
		Vat      amount.Cents `json:"vat"`
	}](ctx, b.DB, `SELECT substr(e.day,1,7) AS month, coalesce(s.value->>'$.category','') AS category, `+splitSum("net")+` AS net, `+splitSum("vat")+` AS vat
		FROM expense e, json_each(e.doc,'$.splits') s WHERE e.state='ok' AND e.day BETWEEN ? AND ? GROUP BY 1, 2`, from, to)
	if err != nil {
		return nil, err
	}
	for _, p := range parts {
		s := at(p.Month)
		if c.Tax.smallOn(p.Month + "-31") { // no tax comes back, so it is a cost like the rest
			p.Net += p.Vat
		}
		s.costs[p.Category] += p.Net
		s.Out += p.Net
	}
	plain, err := store.All[struct {
		Month   string       `json:"month"`
		Purpose string       `json:"purpose"`
		Lost    string       `json:"lost"`
		Sum     amount.Cents `json:"sum"`
	}](ctx, b.DB, `SELECT substr(e.day,1,7) AS month, e.purpose, coalesce(l.reason,'') AS lost, sum(-e.sum) AS sum FROM entry e LEFT JOIN lost_paper l ON l.entry=e.id
		WHERE e.sum<0 AND (e.purpose<>'' OR l.id IS NOT NULL) AND e.day BETWEEN ? AND ? GROUP BY 1, 2, 3`, from, to)
	if err != nil {
		return nil, err
	}
	for _, x := range plain {
		if k, ok := plainCost(x.Purpose, x.Lost); ok {
			s := at(x.Month)
			s.costs[k] += x.Sum
			s.Out += x.Sum
		}
	}
	moves, err := store.All[struct {
		Month   string `json:"month"`
		Entries int    `json:"entries"`
		Fresh   int    `json:"fresh"`
	}](ctx, b.DB, `SELECT substr(day,1,7) AS month, count(*) AS entries, sum(handed='' AND state='done') AS fresh FROM entry WHERE day BETWEEN ? AND ? GROUP BY 1`, from, to)
	for _, e := range moves {
		s := at(e.Month)
		s.Entries = e.Entries
		s.Fresh += e.Fresh
	}
	return out, err
}

// splitSum adds up a part of the splits in cents: the document holds euros.
func splitSum(name string) string {
	return `coalesce(sum(CAST(round(coalesce(s.value->>'$.` + name + `',0)*100) AS INTEGER) * CASE WHEN e.doc->>'$.credit' THEN -1 ELSE 1 END),0)`
}

// plainCost is the kind of cost of money that went out without a paper of its own; none when it is
// no cost, such as a loan paid back.
func plainCost(purpose, lost string) (string, bool) {
	if purpose == "" {
		first, _, _ := strings.Cut(lost, " ")
		return accounts.Of(first).Key, true
	}
	return accounts.CostOf(purpose)
}

func costName(key string) accounts.Category {
	if key == accounts.Wages.Key {
		return accounts.Wages
	}
	return accounts.Of(key)
}

// monthMissing counts for each month what monthGaps would list.
func (b *Books) monthMissing(ctx context.Context, from, to string) (map[string]int, error) {
	l, err := store.All[struct {
		Month string `json:"month"`
		Count int    `json:"count"`
	}](ctx, b.DB, `SELECT month, count(*) AS count FROM (
		SELECT substr(e.day,1,7) AS month FROM entry e LEFT JOIN lost_paper l ON l.entry=e.id WHERE e.state='open' AND l.id IS NULL AND e.day BETWEEN ?1 AND ?2
		UNION ALL SELECT CASE WHEN day='' THEN substr(at,1,7) ELSE substr(day,1,7) END FROM expense WHERE state IN ('look','reading')
		UNION ALL SELECT substr(day,1,7) FROM document WHERE kind<>'quote' AND state='draft' AND contract IS NOT NULL AND day BETWEEN ?1 AND ?2) GROUP BY 1`, from, to)
	out := map[string]int{}
	for _, x := range l {
		out[x.Month] = x.Count
	}
	return out, err
}

// monthList is every month there is something of, newest first, three years back at most.
func (b *Books) monthList(ctx context.Context) ([]Month, error) {
	out := []Month{}
	first, err := b.firstDay(ctx)
	if err != nil {
		return out, err
	}
	c, err := b.company(ctx)
	if err != nil {
		return out, err
	}
	today := b.Today()
	now := sales.On(today.Year(), today.Month(), 1)
	from, to := outlook.Later(now, -35).String(), endOfMonth(now.Year(), now.Month()).String()
	sums, err := b.monthSums(ctx, c, from, to)
	if err != nil {
		return out, err
	}
	taxes, err := b.taxedBetween(ctx, c, from, to)
	if err != nil {
		return out, err
	}
	tax := map[string][]taxed{}
	for _, t := range taxes {
		tax[t.Day[:7]] = append(tax[t.Day[:7]], t)
	}
	missing, err := b.monthMissing(ctx, from, to)
	if err != nil {
		return out, err
	}
	banks, err := b.accounts(ctx)
	if err != nil {
		return out, err
	}
	rows, err := store.All[monthRow](ctx, b.DB, `SELECT id, month, files, sent_to, handed_at, at FROM month`)
	if err != nil {
		return out, err
	}
	handed := map[string]monthRow{}
	for _, r := range rows {
		handed[r.Month] = r
	}
	for i := range 36 {
		day := outlook.Later(now, -i)
		end, name := endOfMonth(day.Year(), day.Month()), day.Format("2006-01")
		if i > 0 && (first.IsZero() || end.Before(first.Time)) {
			break
		}
		m := Month{Month: name}
		if s := sums[name]; s != nil {
			m = s.Month
		}
		m.Tax = taxOf(c, tax[name])
		m.HandedAt, m.SentTo, m.Missing = handed[name].HandedAt, handed[name].SentTo, missing[name]
		over := end.Before(today.Time)
		for _, a := range banks {
			if over && a.BalanceDay < end.String() {
				m.Missing++
			}
		}
		if m.State = m.stands(over); i == 0 || m.Papers+m.Bills+m.Entries+m.Missing > 0 {
			out = append(out, m)
		}
	}
	return out, nil
}

// stands says how a month is, by what it is made of.
func (m Month) stands(over bool) string {
	switch {
	case m.HandedAt != "":
		return "handed"
	case !over:
		return "running"
	case m.Fresh == 0 && m.Papers+m.Bills+m.Entries > 0 && m.Missing == 0: // it went along with a later one
		return "handed"
	case m.Missing > 0:
		return "gaps"
	}
	return "ready"
}

// firstDay is when the first paper or movement here is from.
func (b *Books) firstDay(ctx context.Context) (sales.Day, error) {
	s, err := store.One[string](ctx, b.DB, `SELECT coalesce(min(day),'') FROM (SELECT min(day) AS day FROM document WHERE issued_at<>'' AND brought=0 UNION ALL SELECT min(day) FROM expense WHERE state='ok' AND day<>'' UNION ALL SELECT min(day) FROM entry)`)
	if err != nil {
		return sales.Day{}, err
	}
	d, _ := sales.ParseDay(s)
	return d, nil
}

func (b *Books) yearOps() {
	type yearIn struct {
		Year int `json:"year,omitempty" jsonschema:"such as 2026; left out: this year"`
	}
	op.Add(b.R, op.Op{Name: "getYear", Kind: op.Read, Rare: true, Title: text("Ein Jahr ansehen", "See a year"),
		About: "How the business goes: what a year brought in, what it cost and what is left, month by month and beside the year before; the best customers, where the money goes, how fast customers pay and what is still open. Answers how it is going this year, who our best customers are and what costs most. The numbers are papers by their date, not the result for the tax office: say so when it matters."},
		func(ctx context.Context, in yearIn) (Year, error) {
			if in.Year == 0 {
				in.Year = b.Today().Year()
			}
			return b.year(ctx, in.Year)
		})
	op.Add(b.R, op.Op{Name: "listSpending", Kind: op.Read, Rare: true, Title: text("Ausgaben einer Art ansehen", "See what one kind of cost is made of"),
		About: "What is behind one kind of cost in a year: to whom it went, and every bill or movement. The keys come from getYear."},
		func(ctx context.Context, in struct {
			Year     int    `json:"year,omitempty" jsonschema:"left out: this year"`
			Category string `json:"category" jsonschema:"the key of a kind of cost, or wages"`
		}) (Spending, error) {
			if in.Year == 0 {
				in.Year = b.Today().Year()
			}
			return b.spending(ctx, in.Year, in.Category)
		})
}

func badYear() error {
	return fault.Bad("Welches Jahr ist gemeint? | | Schreib es mit vier Ziffern, wie 2026.", "Which year is that? | | Write it with four digits, like 2026.")
}

func yearSpan(y int) (from, to string) {
	return fmt.Sprintf("%04d-01-01", y), fmt.Sprintf("%04d-12-31", y)
}

// year works out how a year goes.
func (b *Books) year(ctx context.Context, y int) (Year, error) {
	v := Year{Year: y, Notes: []YearNote{}, Months: []YearMonth{}, Customers: []YearCustomer{}, Costs: []YearCost{}, Years: []int{}, Pays: YearPays{Slow: []SlowPayer{}}}
	today := b.Today()
	if y < 1990 || y > today.Year()+1 {
		return v, badYear()
	}
	c, err := b.company(ctx)
	if err != nil {
		return v, err
	}
	lang := b.lang(ctx)
	first, err := b.firstDay(ctx)
	if err != nil {
		return v, err
	}
	for i := today.Year(); !first.IsZero() && i >= first.Year(); i-- {
		v.Years = append(v.Years, i)
	}
	if len(v.Years) == 0 {
		v.Years = append(v.Years, today.Year())
	}
	from, to := yearSpan(y)
	sums, err := b.monthSums(ctx, c, from, to)
	if err != nil {
		return v, err
	}
	v.Running = y >= today.Year()

	// The year before counts up to the same day, and only when it is here from its start: a business
	// that began to use this in autumn has not earned twice as much since.
	var before map[string]*monthSum
	old := sales.On(y-1, time.January, 1)
	if !first.IsZero() && first.Before(old.AddDate(0, 1, 0)) {
		x := YearBefore{Year: y - 1, Until: fmt.Sprintf("%04d-12-31", y-1)}
		if v.Running {
			x.Until = min(fmt.Sprintf("%04d%s", y-1, today.String()[4:]), endOfMonth(y-1, today.Month()).String())
		}
		if before, err = b.monthSums(ctx, c, old.String(), x.Until); err != nil {
			return v, err
		}
		for _, s := range before {
			x.In += s.In
			x.Out += s.Out
		}
		if x.Left = x.In - x.Out; x.In != 0 || x.Out != 0 {
			v.Before = &x
		}
	}

	costs := map[string]*YearCost{}
	for m := range 12 {
		if v.Running && m > int(today.Month())-1 && sums[fmt.Sprintf("%04d-%02d", y, m+1)] == nil {
			break
		}
		x := YearMonth{Month: fmt.Sprintf("%04d-%02d", y, m+1)}
		if s := sums[x.Month]; s != nil {
			x.In, x.Out = s.In, s.Out
			for k, sum := range s.costs {
				if costs[k] == nil {
					cat := costName(k)
					costs[k] = &YearCost{MonthCost: MonthCost{Category: k, Name: cat.Name[lang], Group: cat.Group}}
				}
				costs[k].Sum += sum
			}
		}
		if v.Before != nil && (!v.Running || m < int(today.Month())) {
			var left amount.Cents
			if s := before[fmt.Sprintf("%04d-%02d", y-1, m+1)]; s != nil {
				left = s.In - s.Out
			}
			x.Before = &left
		}
		v.In += x.In
		v.Out += x.Out
		v.Months = append(v.Months, x)
	}
	v.Left = v.In - v.Out
	for _, s := range before {
		for k, sum := range s.costs {
			if v.Before != nil && costs[k] != nil {
				costs[k].Before += sum
			}
		}
	}
	for _, k := range costs {
		v.Costs = append(v.Costs, *k)
	}
	slices.SortFunc(v.Costs, func(a, b YearCost) int {
		if a.Sum != b.Sum {
			return int(b.Sum - a.Sum)
		}
		return strings.Compare(a.Category, b.Category)
	})

	people, err := store.All[YearCustomer](ctx, b.DB, `SELECT coalesce(d.partner,0) AS id, coalesce(p.name, d.doc->>'$.buyer.name','') AS name, sum(d.sum) AS sum, sum(d.paper) AS papers, 0 AS share
		FROM (SELECT partner, doc, net AS sum, kind='invoice' AS paper FROM document WHERE kind<>'quote' AND issued_at<>'' AND brought=0 AND day BETWEEN ?1 AND ?2
			UNION ALL SELECT x.partner, x.doc, -CAST(round(1.0*l.sum*x.net/nullif(x.gross,0)) AS INTEGER), 0 FROM loss l JOIN document x ON x.id=l.document WHERE l.day BETWEEN ?1 AND ?2) d
		LEFT JOIN partner p ON p.id=d.partner GROUP BY coalesce(d.partner, d.doc->>'$.buyer.name') HAVING sum(d.sum)<>0 ORDER BY 3 DESC, 1`, from, to)
	if err != nil {
		return v, err
	}
	for i, p := range people {
		if i < 10 && p.Sum > 0 {
			if v.In > 0 {
				p.Share = int((p.Sum*100 + v.In/2) / v.In)
			}
			v.Customers = append(v.Customers, p)
			continue
		}
		v.Others.Count++
		v.Others.Sum += p.Sum
	}
	if v.Pays, err = b.yearPays(ctx, y); err != nil {
		return v, err
	}
	if v.Open, v.Late, err = b.yearOpen(ctx, to, today.String()); err != nil {
		return v, err
	}
	if v.Notes, err = b.yearNotes(ctx, c, from, to, sums); err != nil {
		return v, err
	}
	if c.Tax.smallOn(from) {
		small, err := b.smallView(ctx, c, y)
		if err != nil {
			return v, err
		}
		v.Small = &small
	}
	v.Means = text("Rechnungen und Belege ohne Umsatzsteuer nach ihrem Datum, auch wenn sie noch nicht bezahlt sind. Löhne kommen vom Konto. Das ist nicht das Ergebnis für das Finanzamt: Abschreibungen, Steuern auf den Gewinn, Kredite und was jemand privat entnimmt, sind nicht dabei.",
		"Invoices and bills without VAT by their date, also when they are not paid yet. Wages come from the account. This is not the result for the tax office: depreciation, taxes on profit, loans and what someone takes out privately are not in it.").In(lang)
	v.Says = v.words().In(lang)
	return v, nil
}

// yearPays is how fast the invoices were paid whose money was complete in a year.
func (b *Books) yearPays(ctx context.Context, y int) (YearPays, error) {
	out := YearPays{Slow: []SlowPayer{}}
	from, _ := yearSpan(y - 1)
	_, to := yearSpan(y)
	l, err := store.All[struct {
		Year   int     `json:"year"`
		ID     int64   `json:"id"`
		Name   string  `json:"name"`
		Papers int     `json:"papers"`
		Days   float64 `json:"days"`
		Dated  int     `json:"dated"`
		Late   float64 `json:"late"`
		InTime int     `json:"inTime"`
	}](ctx, b.DB, `SELECT CAST(substr(last,1,4) AS INTEGER) AS year, id, name, count(*) AS papers, sum(julianday(last)-julianday(day)) AS days,
		sum(due<>'') AS dated, coalesce(sum(CASE WHEN due<>'' THEN julianday(last)-julianday(due) END),0) AS late, sum(due='' OR last<=due) AS inTime
		FROM (SELECT coalesce(d.partner,0) AS id, coalesce(p.name,'') AS name, d.day, d.due, max(y.day) AS last FROM document d JOIN payment y ON y.document=d.id LEFT JOIN partner p ON p.id=d.partner
			WHERE d.kind='invoice' AND d.state='paid' GROUP BY d.id) WHERE last BETWEEN ? AND ? GROUP BY 1, 2`, from, to)
	if err != nil {
		return out, err
	}
	round := func(sum float64, n int) int {
		if n == 0 {
			return 0
		}
		if sum < 0 {
			return -int(-sum/float64(n) + 0.5)
		}
		return int(sum/float64(n) + 0.5)
	}
	var days, late, was float64
	var dated, papers int
	for _, x := range l {
		if x.Year != y {
			was += x.Days
			papers += x.Papers
			continue
		}
		out.Papers += x.Papers
		out.InTime += x.InTime
		days += x.Days
		late += x.Late
		dated += x.Dated
		if n := round(x.Late, x.Dated); x.ID != 0 && x.Dated >= 2 && n > 0 {
			out.Slow = append(out.Slow, SlowPayer{x.ID, x.Name, n, x.Papers})
		}
	}
	out.Days, out.Late, out.Before = round(days, out.Papers), round(late, dated), round(was, papers)
	slices.SortFunc(out.Slow, func(a, b SlowPayer) int {
		if a.Late != b.Late {
			return b.Late - a.Late
		}
		return int(a.ID - b.ID)
	})
	out.Slow = out.Slow[:min(3, len(out.Slow))]
	return out, nil
}

func (b *Books) yearOpen(ctx context.Context, to, today string) (open, late Heap, err error) {
	x, err := store.One[struct {
		Count   int          `json:"count"`
		Sum     amount.Cents `json:"sum"`
		Late    int          `json:"late"`
		LateSum amount.Cents `json:"lateSum"`
	}](ctx, b.DB, `SELECT count(*) AS count, coalesce(sum(gross-paid),0) AS sum, coalesce(sum(due<>'' AND due<?2),0) AS late, coalesce(sum(CASE WHEN due<>'' AND due<?2 THEN gross-paid END),0) AS lateSum
		FROM document WHERE kind='invoice' AND state='open' AND day<=?1`, to, today)
	return Heap{x.Count, x.Sum}, Heap{x.Late, x.LateSum}, err
}

// yearNotes says what the numbers leave out.
func (b *Books) yearNotes(ctx context.Context, c Company, from, to string, sums map[string]*monthSum) ([]YearNote, error) {
	out := []YearNote{}
	lang := b.lang(ctx)
	say := func(kind string, t words.T) { out = append(out, YearNote{kind, t.In(lang)}) }
	x, err := store.One[struct {
		Unclear int          `json:"unclear"`
		Gone    amount.Cents `json:"gone"`
		Look    int          `json:"look"`
		Later   int          `json:"later"`
		Gave    amount.Cents `json:"gave"`
		Banks   int          `json:"banks"`
	}](ctx, b.DB, `SELECT u.n AS unclear, u.s AS gone, (SELECT count(*) FROM expense WHERE state IN ('look','reading') AND (day BETWEEN ?1 AND ?2 OR day='' AND substr(at,1,10) BETWEEN ?1 AND ?2)) AS look,
		o.n AS later, o.s AS gave, (SELECT count(*) FROM account) AS banks
		FROM (SELECT count(*) AS n, coalesce(sum(-e.sum),0) AS s FROM entry e LEFT JOIN lost_paper l ON l.entry=e.id WHERE e.state='open' AND l.id IS NULL AND e.sum<0 AND e.day BETWEEN ?1 AND ?2) u,
		(SELECT count(DISTINCT d.id) AS n, coalesce(sum(CAST(round(1.0*l.sum*d.net/nullif(d.gross,0)) AS INTEGER)),0) AS s FROM loss l JOIN document d ON d.id=l.document WHERE d.day BETWEEN ?1 AND ?2 AND l.day>?2) o`, from, to)
	if err != nil {
		return out, err
	}
	if x.Unclear > 0 {
		say("unclear", text(counted(x.Unclear, "Eine Zahlung", "%d Zahlungen")+" über "+whole(x.Gone, "de")+counted(x.Unclear, " hat", " haben")+" noch keinen Beleg und "+counted(x.Unclear, "fehlt", "fehlen")+" deshalb in den Ausgaben.",
			counted(x.Unclear, "One payment", "%d payments")+" of "+whole(x.Gone, "en")+counted(x.Unclear, " has", " have")+" no receipt yet and "+counted(x.Unclear, "is", "are")+" therefore missing in what was spent."))
	}
	if x.Look > 0 {
		say("look", text(counted(x.Look, "Ein Beleg wartet noch darauf, dass jemand ihn ansieht. Er zählt", "%d Belege warten noch darauf, dass jemand sie ansieht. Sie zählen")+" erst danach.",
			counted(x.Look, "One bill still waits for someone to look at it. It counts", "%d bills still wait for someone to look at them. They count")+" only after that."))
	}
	if x.Gave > 0 {
		say("lost", text("In den Einnahmen stecken "+whole(x.Gave, "de")+" aus "+counted(x.Later, "einer Rechnung", "%d Rechnungen")+", die ihr erst danach aufgegeben habt. Abgezogen wird das in dem Jahr, in dem ihr es entschieden habt.",
			"What was earned holds "+whole(x.Gave, "en")+" from "+counted(x.Later, "an invoice", "%d invoices")+" you gave up on only later. It is taken off in the year you decided that."))
	}
	if x.Banks == 0 && len(sums) > 0 {
		say("wages", text("Ohne Kontoauszug weiß ich nichts von Löhnen und Abgaben. Gib mir einen, dann zählen sie mit.", "Without a bank statement I know nothing of wages and duties. Hand me one, and they count too."))
	}
	if c.Tax.smallOn(to) && len(sums) > 0 {
		say("small", text("Als Kleinunternehmer bekommt ihr keine Umsatzsteuer zurück, deshalb zählt sie bei den Ausgaben mit.", "As a small business you get no VAT back, so it counts in what was spent."))
	}
	return out, nil
}

// whole is a sum in whole euros, where a glance is enough.
func whole(c amount.Cents, lang string) string {
	n, minus := (c.Abs()+50)/100, ""
	if c < 0 && n > 0 {
		minus = "-"
	}
	if s := amount.Group(itoa(int(n)), lang); lang == "de" {
		return minus + s + " €"
	} else {
		return minus + "€" + s
	}
}

// words says how the year goes. A share of the year before is only named where it means something:
// not from a loss, and not when it is many times over.
func (v Year) words() words.T {
	y := itoa(v.Year)
	if v.In == 0 && v.Out == 0 {
		if v.Running {
			return text(y+" ist noch nichts gebucht.", "Nothing is booked for "+y+" yet.")
		}
		return text("Aus "+y+" ist hier nichts.", "There is nothing here from "+y+".")
	}
	var out words.T
	left := func(l string) string { return whole(v.Left.Abs(), l) }
	switch {
	case v.Left >= 0 && v.Running:
		out = text(y+" bleiben bisher "+left("de")+" übrig", "You have "+left("en")+" left so far in "+y)
	case v.Left >= 0:
		out = text(y+" blieben "+left("de")+" übrig", "You had "+left("en")+" left in "+y)
	case v.Running:
		out = text(y+" fehlen bisher "+left("de"), "You are "+left("en")+" short so far in "+y)
	default:
		out = text(y+" fehlten am Ende "+left("de"), "You were "+left("en")+" short at the end of "+y)
	}
	if b := v.Before; b != nil {
		diff := v.Left - b.Left
		more, much := text("mehr", "more"), diff.Abs()
		if diff < 0 {
			more = text("weniger", "less")
		}
		de, en := "im Vorjahr", "the year before"
		if v.Running {
			de, en = "im Vorjahr um diese Zeit", "at this time last year"
		}
		switch {
		case b.Left > 0 && much*100 < b.Left || much == 0:
			out = text(out.De+", so viel wie "+de, out.En+", as much as "+en)
		case b.Left > 0 && v.Left >= 0 && much <= 2*b.Left:
			n := itoa(int((much*100 + b.Left/2) / b.Left))
			out = text(out.De+", "+n+" % "+more.De+" als "+de, out.En+", "+n+"% "+more.En+" than "+en)
		case v.Left >= 0 || diff < 0:
			out = text(out.De+", "+whole(much, "de")+" "+more.De+" als "+de, out.En+", "+whole(much, "en")+" "+more.En+" than "+en)
		default: // still short, but by less
			out = text(out.De+", "+whole(much, "de")+" besser als "+de, out.En+", "+whole(much, "en")+" better than "+en)
		}
	}
	out.De, out.En = out.De+".", out.En+"."
	return out
}

// spending opens one kind of cost.
func (b *Books) spending(ctx context.Context, y int, category string) (Spending, error) {
	v := Spending{Year: y, Category: category, By: []SpendingBy{}, Items: []SpendingItem{}}
	if y < 1990 || y > b.Today().Year()+1 {
		return v, badYear()
	}
	if category != accounts.Wages.Key && category != "" && !accounts.Known(category) {
		return v, fault.Missing("Diese Art von Ausgabe", "This kind of cost")
	}
	c, err := b.company(ctx)
	if err != nil {
		return v, err
	}
	lang := b.lang(ctx)
	v.Name = costName(category).Name[lang]
	from, to := yearSpan(y)
	cost := splitSum("net")
	for _, s := range c.Tax.smallSpans() { // by the month, like the sums of the year
		cost += "+CASE WHEN substr(e.day,1,7)||'-01'>='" + s[0] + "' AND ('" + s[1] + "'='' OR substr(e.day,1,7)||'-31'<='" + s[1] + "') THEN " + splitSum("vat") + " ELSE 0 END"
	}
	type item struct {
		SpendingItem
		Purpose string `json:"purpose"`
		Lost    string `json:"lost"`
	}
	l, err := store.All[item](ctx, b.DB, `SELECT 'expense/'||e.id AS ref, coalesce(p.name, e.doc->>'$.supplier.name','') AS name, e.day, `+cost+` AS sum, '' AS purpose, '' AS lost
		FROM expense e LEFT JOIN partner p ON p.id=e.partner, json_each(e.doc,'$.splits') s WHERE e.state='ok' AND e.day BETWEEN ?1 AND ?2 AND coalesce(s.value->>'$.category','')=?3 GROUP BY e.id
		UNION ALL SELECT 'entry/'||e.id, CASE WHEN e.name='' THEN e.text ELSE e.name END, e.day, -e.sum, e.purpose, coalesce(l.reason,'') FROM entry e LEFT JOIN lost_paper l ON l.entry=e.id
		WHERE e.sum<0 AND (e.purpose<>'' OR l.id IS NOT NULL) AND e.day BETWEEN ?1 AND ?2 ORDER BY 3 DESC, 1`, from, to, category)
	if err != nil {
		return v, err
	}
	by := map[string]*SpendingBy{}
	for _, x := range l {
		if strings.HasPrefix(x.Ref, "entry/") {
			if k, ok := plainCost(x.Purpose, x.Lost); !ok || k != category {
				continue
			}
		}
		v.Sum += x.Sum
		if by[x.Name] == nil {
			by[x.Name] = &SpendingBy{Name: x.Name}
		}
		by[x.Name].Count++
		by[x.Name].Sum += x.Sum
		if len(v.Items) < 500 {
			v.Items = append(v.Items, x.SpendingItem)
		}
	}
	for _, x := range by {
		v.By = append(v.By, *x)
	}
	slices.SortFunc(v.By, func(a, b SpendingBy) int {
		if a.Sum != b.Sum {
			return int(b.Sum - a.Sum)
		}
		return strings.Compare(a.Name, b.Name)
	})
	return v, nil
}
