package books

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/outlook"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// Next is what to do when nothing waits for a yes. "All done" is only true when it is: work nobody was
// billed for, or money that will be missing, is said here, with the one step that helps.
type Next struct {
	Title string `json:"title"`
	Why   string `json:"why"`
	Do    string `json:"do,omitempty" jsonschema:"what the step is called; left out: nothing to do, it happens by itself"`
	Ref   string `json:"ref,omitempty" jsonschema:"where it is done"`
	// Project is billed until a day: billProject with offer lays the invoice out for a yes.
	Project int64  `json:"project,omitempty" jsonschema:"the project to bill, with billProject"`
	Until   string `json:"until,omitempty"`
}

// monthEnd is the last day of the month before this one: work up to it should be billed by now.
func (b *Books) monthEnd() sales.Day {
	today := b.Today()
	return sales.On(today.Year(), today.Month(), 1).Plus(-1)
}

// unbilledWork is work by the hour on one project that nobody was billed for.
type unbilledWork struct {
	Project int64        `json:"project"`
	Name    string       `json:"name"`
	Partner int64        `json:"partner"`
	Who     string       `json:"who"`
	Offered string       `json:"offered"`
	Minutes int          `json:"minutes"`
	Last    string       `json:"last"`
	Rate    amount.Cents `json:"rate"`
}

func (w unbilledWork) sum() amount.Cents { return w.Rate.Times(hours(w.Minutes)) }

// openWork finds it, the most money first. Work of a project without a customer is in it too.
func (b *Books) openWork(ctx context.Context, until sales.Day) ([]unbilledWork, error) {
	c, err := b.company(ctx)
	if err != nil {
		return nil, err
	}
	l, err := store.All[unbilledWork](ctx, b.DB, `SELECT p.id AS project, p.name, coalesce(p.partner,0) AS partner, coalesce(c.name,'') AS who, p.offered, sum(w.minutes) AS minutes, max(w.day) AS last,
		coalesce(nullif(p.rate,0),nullif(CAST(round(coalesce(c.terms->>'$.rate',0)*100) AS INTEGER),0),?) AS rate
		FROM worked w JOIN project p ON p.id=w.project LEFT JOIN partner c ON c.id=p.partner
		WHERE p.billing='hours' AND w.billable AND w.approved AND w.document IS NULL AND w.day<=? GROUP BY p.id ORDER BY sum(w.minutes)*rate DESC, p.id`, c.Terms.Rate, until.String())
	return l, err
}

// billMonth lays the invoice for the work of the months that are over on the stack: right after a month has
// ended, and later when hours for it come late. Once for each project and month, so what somebody threw away
// does not come back the next morning.
func (b *Books) billMonth(ctx context.Context) error {
	until := b.monthEnd()
	month := until.Format("2006-01")
	l, err := b.openWork(ctx, until)
	if err != nil {
		return err
	}
	for _, x := range l {
		if x.Partner == 0 || x.Offered >= month {
			continue
		}
		ctx := store.Begin(ctx, &store.Act{Op: "billProject", Title: text("Gebuchte Stunden zu einer Rechnung gemacht", "Turned booked hours into an invoice")})
		id, err := b.billProject(ctx, billIn{Project: x.Project, Until: until})
		if err != nil {
			slog.Info("not billed", "project", x.Project, "error", err)
			continue
		}
		if err := b.DB.Update(ctx, "project", x.Project, store.Set{"offered": month}); err != nil {
			return err
		}
		if err := b.offerWork(ctx, x.Project, id, until); err != nil {
			return err
		}
	}
	return nil
}

// offerWork lays the invoice for booked hours on the stack.
func (b *Books) offerWork(ctx context.Context, project, id int64, until sales.Day) error {
	n, err := store.One[int](ctx, b.DB, `SELECT coalesce(sum(minutes),0) FROM worked WHERE document=?`, id)
	if err != nil {
		return err
	}
	h := hours(n)
	by := text("bis zum "+dayOnly(until, "de"), "until "+dayOnly(until, "en"))
	if until.Plus(1).Day() == 1 {
		by = text("bis Ende "+monthName(until.Format("2006-01"), "de"), "until the end of "+monthName(until.Format("2006-01"), "en"))
	}
	why := text(fmt.Sprintf("Das sind die %s Stunden, die %s gebucht und noch nicht berechnet sind.", amount.Group(h.Decimal(), "de"), by.De),
		fmt.Sprintf("These are the %s hours booked %s and not billed yet.", amount.Group(h.Decimal(), "en"), by.En))
	more, err := b.aboutCosts(ctx, project, id)
	if err != nil {
		return err
	}
	return b.offer(ctx, id, text(why.De+more.De, why.En+more.En), 35)
}

// dayOnly is a day without its year, for one that is near.
func dayOnly(d sales.Day, lang string) string {
	s := d.Long(lang)
	return s[:len(s)-len(" 2006")]
}

// euros is a sum as people say it, without cents. The sign stays on the line of its number.
func euros(c amount.Cents) words.T {
	n := itoa(int((c + 50) / 100))
	return text(amount.Group(n, "de")+"\u00a0€", "€"+amount.Group(n, "en"))
}

// whatNext finds it. What earns money goes first, and nothing is claimed that was not looked up.
func (b *Books) whatNext(ctx context.Context, v *Today) (*Next, error) {
	lang := b.lang(ctx)
	say := func(title, why, do words.T, n Next) (*Next, error) {
		n.Title, n.Why, n.Do = title.In(lang), why.In(lang), do.In(lang)
		return &n, nil
	}
	work := func(x unbilledWork, more int) words.T {
		h := hours(x.Minutes)
		last, _ := sales.ParseDay(x.Last)
		s := text(fmt.Sprintf("%s: %s Stunden, zuletzt am %s.", x.Name, amount.Group(h.Decimal(), "de"), dayOnly(last, "de")), fmt.Sprintf("%s: %s hours, the last on %s.", x.Name, amount.Group(h.Decimal(), "en"), dayOnly(last, "en")))
		if x.Who != "" {
			s = text(x.Who+", "+s.De, x.Who+", "+s.En)
		}
		if more == 1 {
			s = text(s.De+" Danach kommt noch ein Projekt.", s.En+" One more project comes after it.")
		} else if more > 1 {
			s = text(fmt.Sprintf("%s Danach kommen noch %d Projekte.", s.De, more), fmt.Sprintf("%s %d more projects come after it.", s.En, more))
		}
		return s
	}
	bill := func(l []unbilledWork, until sales.Day, title func(sum words.T) words.T) (*Next, error) {
		x := l[0]
		n := Next{Ref: ref("project", x.Project)}
		if x.Partner == 0 {
			return say(title(euros(x.sum())), work(x, len(l)-1), text("Kunden eintragen", "Enter the customer"), n)
		}
		n.Project, n.Until = x.Project, until.String()
		return say(title(euros(x.sum())), work(x, len(l)-1), text("Rechnung vorbereiten", "Prepare the invoice"), n)
	}

	// Work of the months before is not billed: that is money they earned and nobody asked for.
	old, err := b.worth(ctx, b.monthEnd())
	if err != nil {
		return nil, err
	}
	if len(old) > 0 {
		return bill(old, b.monthEnd(), func(sum words.T) words.T {
			return text("Für "+sum.De+" Arbeit fehlt noch die Rechnung.", "Nobody has been billed for "+sum.En+" of work yet.")
		})
	}
	now, err := b.worth(ctx, b.Today())
	if err != nil {
		return nil, err
	}

	if low := v.Outlook.Low; v.Known && low.Sum < 0 {
		by := text("Bis zum "+dayOnly(low.Day, "de"), "By "+dayOnly(low.Day, "en"))
		if v.Late.Sum > 0 { // theirs by right, and a call is quicker than the next letter
			l, err := b.documents(ctx, `d.kind='invoice' AND d.state='open' AND d.due<?`, b.Today().String())
			if err != nil {
				return nil, err
			}
			if len(l) > 0 {
				x := l[0]
				for _, d := range l[1:] {
					if d.Gross-d.Paid > x.Gross-x.Paid {
						x = d
					}
				}
				sum := euros(x.Gross - x.Paid)
				return say(text(x.Name+" schuldet euch noch "+sum.De+".", x.Name+" still owes you "+sum.En+"."),
					text(fmt.Sprintf("%s wird es eng, und die Rechnung ist seit %d Tagen überfällig. Ein Anruf hilft jetzt mehr als der nächste Brief.", by.De, x.Late), fmt.Sprintf("%s it gets tight, and the invoice is %d days overdue. A call helps more now than the next letter.", by.En, x.Late)),
					text("Rechnung ansehen", "See the invoice"), Next{Ref: ref("document", x.ID)})
			}
		}
		if len(now) > 0 {
			return bill(now, b.Today(), func(sum words.T) words.T {
				return text("Für "+sum.De+" Arbeit könnt ihr jetzt schon die Rechnung schreiben.", "You can bill "+sum.En+" of work right now.")
			})
		}
		var most outlook.Item
		for _, i := range v.Outlook.Items {
			if !i.Day.After(low.Day.Time) && i.Sum < most.Sum {
				most = i
			}
		}
		if most.Sum < 0 {
			sum := euros(-most.Sum)
			title := text(by.De+" geht am meisten an "+most.Name+": "+sum.De+".", by.En+" the most goes to "+most.Name+": "+sum.En+".")
			if most.Kind == "bill" {
				return say(title, text("Frag dort nach etwas mehr Zeit, bevor die Rechnung fällig ist. Das klappt oft, und den neuen Tag trägst du auf der Rechnung ein.", "Ask them for a little more time before the bill is due. That often works, and you enter the new day on the bill."),
					text("Rechnung ansehen", "See the bill"), Next{Ref: most.ID})
			}
			return say(title, text("Unter „Womit ich rechne“ steht alles, was kommt und geht. Stimmt davon etwas nicht, sag es mir.", "\"What I count on\" lists all that comes and goes. If something there is wrong, tell me."), words.T{}, Next{})
		}
	}

	if len(now) > 0 {
		var sum amount.Cents
		mine := true
		for _, x := range now {
			sum += x.sum()
			mine = mine && x.Partner != 0
		}
		if first := sales.On(b.Today().Year(), b.Today().Month()+1, 1); mine {
			return say(text("Der Tisch ist leer.", "The desk is clear."),
				text(fmt.Sprintf("Die Rechnung für die %s Arbeit aus diesem Monat lege ich dir am %s hin.", euros(sum).De, dayOnly(first, "de")), fmt.Sprintf("I will lay the invoice for the %s of work from this month here on %s.", euros(sum).En, dayOnly(first, "en"))), words.T{}, Next{})
		}
	}
	return nil, nil
}

// worth is the open work that comes to money: without a price for the hour nobody can say what is missing.
func (b *Books) worth(ctx context.Context, until sales.Day) ([]unbilledWork, error) {
	l, err := b.openWork(ctx, until)
	out := l[:0]
	for _, x := range l {
		if x.sum() > 0 {
			out = append(out, x)
		}
	}
	return out, err
}
