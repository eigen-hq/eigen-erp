package books

import (
	"context"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
)

// People and their AIs say "2026-041", "Weber" and "the kitchen", not 17. So every operation that wants the
// number of something here takes what is written on it or what it is called as well.
func (b *Books) names() {
	b.R.Named("partner", "their name", func(ctx context.Context, said string) (int64, error) {
		if id, ok := refID(said, "partner"); ok {
			return id, nil
		}
		crm := ""
		if strings.HasPrefix(said, "company/") {
			crm = said
		}
		p, err := b.findPartner(ctx, 0, crm, said)
		return p.ID, err
	})
	b.R.Named("project", "its number or name", b.projectCalled)
	b.R.Named("paper", "what is written on it, such as 2026-041", b.paperCalled)
	b.R.Named("document", "what is written on it, such as 2026-041", b.paperCalled)
	b.R.Named("bill", "the number the supplier gave it", b.billCalled)
}

type titled struct {
	ID     int64  `json:"id"`
	Number string `json:"number"`
	Name   string `json:"name"`
	Who    string `json:"who"`
}

func (b *Books) paperCalled(ctx context.Context, said string) (int64, error) {
	if id, ok := refID(said, "document"); ok {
		return id, nil
	}
	id, err := store.One[int64](ctx, b.DB, `SELECT id FROM document WHERE number=? COLLATE NOCASE ORDER BY brought, id DESC LIMIT 1`, said)
	if err != nil {
		return 0, fault.New(404, "no-such-number", "Ein Papier „"+said+"“ gibt es hier nicht. | Weder ein Angebot noch eine Rechnung trägt diese Nummer. | Such nach dem Kunden oder danach, worum es ging.",
			"There is no paper \""+said+"\" here. | Neither a quote nor an invoice has this number. | Look for the customer, or for what it was about.").Then("listDocuments").With(err)
	}
	return id, nil
}

func (b *Books) billCalled(ctx context.Context, said string) (int64, error) {
	if id, ok := refID(said, "expense"); ok {
		return id, nil
	}
	l, err := store.All[titled](ctx, b.DB, `SELECT id, number, coalesce(doc->>'$.supplier.name','') AS name, '' AS who FROM expense WHERE number=? COLLATE NOCASE AND state<>'gone' ORDER BY id DESC`, said)
	if err != nil {
		return 0, err
	}
	return theOne(l, fault.New(404, "no-such-number", "Einen Beleg „"+said+"“ gibt es hier nicht. | Keiner trägt diese Nummer. | Such nach dem Namen dessen, von dem er ist.",
		"There is no bill \""+said+"\" here. | None has this number. | Look for the name of who it is from.").Then("listExpenses"), said, "listExpenses")
}

func (b *Books) projectCalled(ctx context.Context, said string) (int64, error) {
	if id, ok := refID(said, "project"); ok {
		return id, nil
	}
	all, err := store.All[struct {
		titled
		Fits bool `json:"fits"`
	}](ctx, b.DB, `SELECT p.id, p.number, p.name, coalesce(c.name,'') AS who, finds(?, 0, p.number, p.name, c.name) AS fits FROM project p LEFT JOIN partner c ON c.id=p.partner ORDER BY p.state='open' DESC, p.id DESC`, said)
	if err != nil {
		return 0, err
	}
	none := fault.New(404, "no-such-project", "Ein Projekt „"+said+"“ gibt es hier nicht. | Keines heißt so oder trägt diese Nummer. | Sieh in der Liste der Projekte nach.",
		"There is no project \""+said+"\" here. | None is called that or has this number. | Look at the list of projects.").Then("listProjects")
	var exact, called, fit []titled
	for _, p := range all {
		if strings.EqualFold(p.Number, said) {
			exact = append(exact, p.titled)
		}
		if expense.Plain(p.Name) == expense.Plain(said) {
			called = append(called, p.titled)
		}
		if p.Fits {
			fit = append(fit, p.titled)
		}
	}
	for _, l := range [][]titled{exact, called, fit} {
		if len(l) > 0 {
			return theOne(l, none, said, "listProjects")
		}
	}
	return 0, none
}

// theOne is the only one that fits, or the question which.
func theOne(l []titled, none *fault.Fault, said, look string) (int64, error) {
	switch len(l) {
	case 0:
		return 0, none
	case 1:
		return l[0].ID, nil
	}
	var names []string
	for _, x := range l[:min(len(l), 4)] {
		n := strings.TrimSpace(x.Number + " " + x.Name)
		if x.Who != "" {
			n += " (" + x.Who + ")"
		}
		names = append(names, n)
	}
	last := len(names) - 1
	de, en := strings.Join(names[:last], ", ")+" oder "+names[last], strings.Join(names[:last], ", ")+" or "+names[last]
	return 0, fault.New(409, "which-one", "Was ist mit „"+said+"“ gemeint? | Es passt mehr als eins: "+de+". | Nenn es genauer, oder wähl es aus der Liste.",
		"What is meant by \""+said+"\"? | More than one fits: "+en+". | Say it more exactly, or pick it from the list.").Then(look)
}

// refOf is document/12 or expense/3 for whoever says so, and for whoever only knows the number on the paper.
func (b *Books) refOf(ctx context.Context, said string) (string, error) {
	said = strings.TrimSpace(said)
	for _, kind := range []string{"document/", "expense/", "vat"} {
		if strings.HasPrefix(said, kind) {
			return said, nil
		}
	}
	if id, err := b.paperCalled(ctx, said); err == nil {
		return ref("document", id), nil
	}
	id, err := b.billCalled(ctx, said)
	return ref("expense", id), err
}
