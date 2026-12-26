package books

import (
	"context"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// Who somebody is among those we know. A quote that reaches the wrong customer cannot be taken back, and
// somebody who is here twice is merged with a click: so a name that is only alike is somebody else, and
// where a name alone could mean two, a person is asked.

// sameOrNew finds the partner this is about, by what cannot be a coincidence, or makes room for a new one.
func (b *Books) sameOrNew(ctx context.Context, in PartnerInfo) (Partner, bool, error) {
	return b.among(ctx, in, false)
}

// sameSupplier is sameOrNew for who sent a bill: that may come from any of their branches.
func (b *Books) sameSupplier(ctx context.Context, in PartnerInfo) (Partner, bool, error) {
	return b.among(ctx, in, true)
}

func (b *Books) among(ctx context.Context, in PartnerInfo, branches bool) (Partner, bool, error) {
	if strings.TrimSpace(in.Party.Name) == "" && in.CRM == "" {
		return Partner{}, false, fault.Bad("Wie heißt der Kontakt? | Ein Name fehlt noch. | Schreib den Namen der Firma oder des Menschen dazu.", "What is the contact called? | A name is still missing. | Add the name of the company or person.")
	}
	all, err := store.All[Partner](ctx, b.DB, partners+`WHERE gone=0 ORDER BY id`)
	if err != nil {
		return Partner{}, false, err
	}
	x := in.Party
	id := clean(x.VatID)
	for _, p := range all {
		if in.CRM != "" && p.CRM == in.CRM || id != "" && clean(p.Party.VatID) == id {
			return p, false, nil
		}
	}
	// Whom something speaks against is somebody else, whatever the name says.
	all = slices.DeleteFunc(all, func(p Partner) bool {
		return p.Staff != in.Staff || id != "" && p.Party.VatID != "" || !branches && elsewhere(x, p.Party)
	})
	if !branches && x.Street+x.Zip+x.City+x.Email+id == "" {
		if p, err := called(all, x.Name); err != nil || p.ID != 0 {
			return p, false, err
		}
	}
	for _, sure := range []func(Partner) bool{
		func(p Partner) bool { return expense.Same(p.Name, x.Name) && same(p.Party.Email, x.Email) },
		func(p Partner) bool {
			return expense.Plain(p.Name) == expense.Plain(x.Name) && same(p.Party.Zip, x.Zip)
		},
		func(p Partner) bool { return expense.Plain(p.Name) == expense.Plain(x.Name) },
		func(p Partner) bool {
			return expense.Same(p.Name, x.Name) && same(p.Party.Zip, x.Zip) && (branches || same(p.Party.Street, x.Street))
		},
	} {
		if i := slices.IndexFunc(all, sure); i >= 0 {
			return all[i], false, nil
		}
	}
	if branches { // the only one with all the words of the name, two at least, and no other town
		like := slices.DeleteFunc(slices.Clone(all), func(p Partner) bool { return !expense.Within(p.Name, x.Name) || elsewhere(x, p.Party) })
		if len(like) == 1 {
			return like[0], false, nil
		}
	}
	return Partner{Lang: b.speaks(in), Party: sales.Party{Country: "DE"}}, true, nil
}

// speaks is the language somebody new gets their papers in: the one that was named, else that of their country,
// and only for whom neither is known the app's own. An address without a country is one in Germany here, for
// the tax as well.
func (b *Books) speaks(in PartnerInfo) string {
	land := strings.ToUpper(strings.TrimSpace(in.Party.Country))
	if land == "" && in.Party.Zip+in.Party.City != "" {
		land = "DE"
	}
	switch {
	case in.Lang != "":
		return in.Lang
	case land == "":
		return b.Lang()
	case slices.Contains([]string{"DE", "AT", "CH", "LI", "LU"}, land):
		return "de"
	}
	return "en"
}

// same says whether two things are known and the same.
func same(a, b string) bool {
	return a != "" && strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

// elsewhere says whether two addresses are known and not the same.
func elsewhere(a, b sales.Party) bool {
	differ := func(a, b string) bool { return a != "" && b != "" && expense.Plain(a) != expense.Plain(b) }
	return differ(a.Zip, b.Zip) || a.Zip+b.Zip == "" && differ(a.City, b.City)
}

// called finds who is meant by a name alone: the one of that name, or the only one whose name has all its
// words, with the town or the person there. A zero one: nobody.
func called(all []Partner, name string) (Partner, error) {
	for _, is := range []func(Partner) bool{
		func(p Partner) bool { return strings.EqualFold(p.Name, strings.TrimSpace(name)) },
		func(p Partner) bool { return expense.Plain(p.Name) == expense.Plain(name) },
		func(p Partner) bool { return expense.Means(name, p.Name, p.Party.City, p.Party.Contact) },
	} {
		var fit []Partner
		for _, p := range all {
			if is(p) {
				fit = append(fit, p)
			}
		}
		if len(fit) == 1 {
			return fit[0], nil
		}
		if len(fit) > 1 {
			return Partner{}, whichOne(name, fit)
		}
	}
	return Partner{}, nil
}

func whichOne(name string, l []Partner) error {
	var de, en []string
	for _, p := range l[:min(len(l), 4)] {
		x := text(p.Name, p.Name)
		if p.Party.City != "" {
			x = text(p.Name+" in "+p.Party.City, p.Name+" in "+p.Party.City)
		}
		de, en = append(de, x.De), append(en, x.En)
	}
	list := words.T{De: strings.Join(de[:len(de)-1], ", ") + " oder " + de[len(de)-1], En: strings.Join(en[:len(en)-1], ", ") + " or " + en[len(en)-1]}
	return fault.New(409, "which-partner",
		"Wer ist mit „"+name+"“ gemeint? | Es passt mehr als einer: "+list.De+". | Nenn den ganzen Namen, oder wähl den Richtigen aus der Liste.",
		"Who is meant by \""+name+"\"? | More than one fits: "+list.En+". | Give the whole name, or pick the right one from the list.").Then("listPartners")
}
