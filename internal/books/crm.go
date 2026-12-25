package books

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/auth"
	"github.com/eigen-hq/eigen-kit/cell"
	"github.com/eigen-hq/eigen-kit/who"
)

// The cell's CRM knows customers before the first invoice does: whoever writes one types a name, and
// address, VAT ID and the place for invoices come along. Any app that offers findCompanies will do,
// and without one everything is typed here.

// crmCompany is the part of the CRM's answer we use.
type crmCompany struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Street      string `json:"street"`
	Zip         string `json:"zip"`
	City        string `json:"city"`
	Country     string `json:"country"`
	Phone       string `json:"phone"`
	VAT         string `json:"vat"`
	BillingMail string `json:"billingMail"`
	Sole        bool   `json:"sole"`

	people []Contact
}

func (c crmCompany) info() PartnerInfo {
	return PartnerInfo{CRM: "company/" + itoa(int(c.ID)), Private: c.Sole && c.VAT == "", Party: sales.Party{
		Name: c.Name, Street: c.Street, Zip: c.Zip, City: c.City, Country: c.Country, Phone: c.Phone, VatID: clean(c.VAT), Email: c.BillingMail}}
}

// How asking the CRM went.
const (
	crmAsked = "asked"
	crmNone  = "none"
	crmAway  = "away"
)

// inCRM looks for companies there, as the person at work. Whatever goes wrong, work goes on without; how
// it went is said along, because "not there" and "could not look" are two things.
func (b *Books) inCRM(ctx context.Context, name string, limit int) (l []crmCompany, how string) {
	if name = strings.TrimSpace(name); len(name) < 2 || who.From(ctx).Sub == "" {
		return nil, ""
	}
	if b.Demo && b.Cell.Tools == "" {
		var fits []crmCompany
		for _, c := range demoCRM {
			if strings.Contains(strings.ToLower(c.Name), strings.ToLower(name)) {
				fits = append(fits, c)
			}
		}
		return fits, crmAsked
	}
	ctx, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	var out struct {
		Companies []crmCompany `json:"companies"`
	}
	if _, err := b.use(ctx, "findCompanies", map[string]any{"q": name, "limit": limit}, &out); errors.Is(err, cell.ErrOff) {
		return nil, crmNone
	} else if err != nil {
		return nil, crmAway
	}
	return out.Companies, crmAsked
}

// Contact is someone the CRM knows at a customer.
type Contact struct {
	Name  string `json:"name"`
	Role  string `json:"role,omitempty" jsonschema:"what they do there"`
	Email string `json:"email"`
}

// contacts are the people with a mail address the CRM knows at a customer, for a paper that has
// nowhere to go yet: those who work there today, the one last in touch first, as the CRM gives them.
func (b *Books) contacts(ctx context.Context, p Partner) []Contact {
	id, linked := strings.CutPrefix(p.CRM, "company/")
	if !linked || p.Party.Email != "" {
		return nil
	}
	if b.Demo && b.Cell.Tools == "" {
		for _, c := range demoCRM {
			if itoa(int(c.ID)) == id {
				return c.people
			}
		}
		return nil
	}
	ctx, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	// The company is asked for where it was found: other apps have a getCompany too.
	t, err := b.tool(ctx, "findCompanies")
	n, bad := strconv.ParseInt(id, 10, 64)
	if err != nil || bad != nil {
		return nil
	}
	var out struct {
		People []struct {
			Name  string   `json:"name"`
			Role  string   `json:"role"`
			Mails []string `json:"mails"`
			Left  string   `json:"left"`
		} `json:"people"`
	}
	if err := b.Cell.Use(ctx, strings.TrimSuffix(t, "findCompanies")+"getCompany", map[string]any{"id": n}, &out); err != nil {
		slog.Warn("the people at a customer", "error", err)
		return nil
	}
	var l []Contact
	for _, x := range out.People {
		if len(x.Mails) > 0 && x.Left == "" {
			l = append(l, Contact{x.Name, x.Role, x.Mails[0]})
		}
	}
	return l
}

// introduce makes sure we know a customer as well as the CRM does, before a paper is written for them. It
// looks them up; what it returns writes them down together with the paper, so one that is refused leaves
// nobody behind, and says who that is, or 0 when the name is all there is.
func (b *Books) introduce(ctx context.Context, partner int64, party sales.Party) func(context.Context) int64 {
	as := func(context.Context) int64 { return partner }
	var p Partner
	var err error
	if partner != 0 {
		p, err = b.partner(ctx, partner)
		party = p.Party
	} else if party.Name != "" && party.Street == "" {
		p, _, err = b.sameOrNew(ctx, PartnerInfo{Party: party})
	}
	if err != nil || party.Name == "" || party.Street != "" || p.Party.Street != "" || p.Staff {
		return as
	}
	// Its search wants the words in a row, so a longer name is looked up by its first word too.
	first, _, _ := strings.Cut(party.Name, " ")
	for _, q := range slices.Compact([]string{party.Name, first}) {
		var fits []crmCompany
		found, _ := b.inCRM(ctx, q, 20)
		for _, c := range found {
			if strings.EqualFold(c.Name, party.Name) {
				fits = []crmCompany{c}
				break
			}
			if expense.Means(party.Name, c.Name, c.City) {
				fits = append(fits, c)
			}
		}
		if len(fits) == 0 {
			continue
		}
		if len(fits) > 1 { // two that could be meant: better none than the wrong one
			return as
		}
		return func(ctx context.Context) int64 {
			known, err := b.addTo(ctx, p, fits[0].info())
			if err != nil {
				slog.Warn("a company from the CRM", "error", err)
				return partner
			}
			return known.ID
		}
	}
	return as
}

// toolList remembers for a few minutes which tools of other apps someone may use: asking takes a
// moment, and people type. What went wrong is remembered for a shorter while.
type toolList struct {
	names []string
	err   error
	at    time.Time
	until time.Time
}

func (l toolList) find(name string) string {
	for _, t := range l.names {
		if a, n, ok := strings.Cut(t, "_"); ok && a != ourName && n == name {
			return t
		}
	}
	return ""
}

// An app that was just installed takes a moment to be there: who is missing is looked for again soon.
const lookAgain = 20 * time.Second

// errAway: the other apps cannot be asked right now.
var errAway = errors.New("the tools of the other apps are away")

// tool finds another app's tool by what it is called there.
func (b *Books) tool(ctx context.Context, name string) (string, error) {
	if b.Cell.Tools == "" {
		return "", cell.ErrOff
	}
	sub := who.From(ctx).Sub
	b.toolsMu.Lock()
	l := b.tools[sub]
	b.toolsMu.Unlock()
	if now := time.Now(); now.After(l.until) || l.err == nil && l.find(name) == "" && now.After(l.at.Add(lookAgain)) {
		all, err := b.Cell.OtherTools(ctx)
		l = toolList{at: time.Now(), until: time.Now().Add(3 * time.Minute)}
		if err != nil && !errors.Is(err, cell.ErrOff) {
			l.err, l.until = fmt.Errorf("%w: %w", errAway, err), time.Now().Add(lookAgain)
			if errors.Is(err, auth.ErrAway) { // that is known at once, and the next call may bring its own token
				l.until = time.Time{}
			}
			slog.Warn("other apps", "error", err)
		}
		for _, t := range all {
			l.names = append(l.names, t.Name)
		}
		b.toolsMu.Lock()
		if b.tools == nil {
			b.tools = map[string]toolList{}
		}
		b.tools[sub] = l
		b.toolsMu.Unlock()
	}
	if l.err != nil {
		return "", l.err
	}
	if t := l.find(name); t != "" {
		return t, nil
	}
	return "", cell.ErrOff
}
