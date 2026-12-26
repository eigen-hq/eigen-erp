package books

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/accounts"
	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/pay"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
)

// Partner is someone we write to or buy from, or a colleague who paid something for the company.
type Partner struct {
	ID       int64       `json:"id"`
	Name     string      `json:"name"`
	Party    sales.Party `json:"party" db:"party,json"`
	Private  bool        `json:"private,omitempty" jsonschema:"a person, not a company"`
	Staff    bool        `json:"staff,omitempty" jsonschema:"a colleague who gets money back"`
	Lang     string      `json:"lang"`
	Customer int         `json:"customer,omitempty" jsonschema:"their number as a customer"`
	Supplier int         `json:"supplier,omitempty" jsonschema:"their number as a supplier"`
	// The numbers the program before knew them by.
	CustomerWas string      `json:"customerWas,omitempty" db:"customer_was" jsonschema:"their number as a customer in the program used before"`
	SupplierWas string      `json:"supplierWas,omitempty" db:"supplier_was" jsonschema:"their number as a supplier in the program used before"`
	Terms       Terms       `json:"terms" db:"terms,json" jsonschema:"what differs from the usual terms"`
	TaxNumber   string      `json:"taxNumber,omitempty" db:"tax_number"`
	IBANs       []string    `json:"ibans" db:"ibans,json" jsonschema:"their accounts, the latest first"`
	Category    Category    `json:"category,omitempty" jsonschema:"what their bills are usually for"`
	Tax         expense.Tax `json:"tax,omitempty"`
	CRM         string      `json:"crm,omitempty" jsonschema:"where the CRM has them, such as company/12"`
	Note        string      `json:"note,omitempty"`
	Sub         string      `json:"-" db:"sub"` // a colleague's sign-in
	Gone        bool        `json:"gone,omitempty"`
	At          string      `json:"at"`
}

// PartnerInfo is what people say about someone.
type PartnerInfo struct {
	Party     sales.Party `json:"party" jsonschema:"name and address as they stand on a letter"`
	Private   bool        `json:"private,omitempty" jsonschema:"a person, not a company"`
	Staff     bool        `json:"staff,omitempty" jsonschema:"a colleague who gets money back"`
	Lang      string      `json:"lang,omitempty" jsonschema:"the language of papers for them: de or en"`
	Terms     Terms       `json:"terms,omitzero" jsonschema:"only what differs from the company's usual terms"`
	TaxNumber string      `json:"taxNumber,omitempty"`
	IBANs     []string    `json:"ibans,omitempty" jsonschema:"their accounts, the one to pay to first; the others are older or used beside it, which is fine"`
	Category  Category    `json:"category,omitempty" jsonschema:"what their bills are usually for"`
	CRM       string      `json:"crm,omitempty" jsonschema:"where the CRM has them, such as company/12"`
	Note      string      `json:"note,omitempty"`
}

func (p Partner) info() PartnerInfo {
	return PartnerInfo{p.Party, p.Private, p.Staff, p.Lang, p.Terms, p.TaxNumber, p.IBANs, p.Category, p.CRM, p.Note}
}

const partners = `SELECT id, name, party, private, staff, lang, customer, supplier, customer_was, supplier_was, terms, tax_number, ibans, category, tax, crm, note, sub, gone, at FROM partner `

func (b *Books) partner(ctx context.Context, id int64) (Partner, error) {
	p, err := store.One[Partner](ctx, b.DB, partners+`WHERE id=?`, id)
	if err != nil {
		return p, fault.Missing("Dieser Kontakt", "This contact").With(err)
	}
	return p, nil
}

// terms are the company's, with what is agreed with this one.
func (c Company) terms(p Partner) Terms {
	t := c.Terms
	if p.Terms.Days != 0 {
		t.Days = p.Terms.Days
	}
	if !p.Terms.Early.IsZero() {
		t.Early = p.Terms.Early
	}
	if p.Terms.Rate != 0 {
		t.Rate = p.Terms.Rate
	}
	if p.Terms.Format != "" {
		t.Format = p.Terms.Format
	}
	return t
}

// Line of a list of people.
type PartnerLine struct {
	ID    int64        `json:"id"`
	Name  string       `json:"name"`
	City  string       `json:"city,omitempty"`
	Email string       `json:"email,omitempty"`
	Owes  amount.Cents `json:"owes" jsonschema:"what they still have to pay us"`
	Late  amount.Cents `json:"late" jsonschema:"what of it is overdue"`
	Owed  amount.Cents `json:"owed" jsonschema:"what we still have to pay them"`
	// Look is on bills nobody has looked at yet: it is not to be paid before that.
	Look amount.Cents `json:"look" jsonschema:"what is on their bills that a person has to look at before they are to be paid"`
	// The sums are of whole calendar years and with tax, so that they are what the papers beside them add up to.
	Sold        amount.Cents `json:"sold" jsonschema:"what they were billed this calendar year, with VAT, as on the invoices"`
	SoldBefore  amount.Cents `json:"soldBefore" db:"sold_before" jsonschema:"the same for the calendar year before"`
	Net         amount.Cents `json:"net" jsonschema:"sold without VAT"`
	Spent       amount.Cents `json:"spent" jsonschema:"what we spent there this calendar year, with VAT, as on the bills"`
	SpentBefore amount.Cents `json:"spentBefore" db:"spent_before" jsonschema:"the same for the calendar year before"`
	Staff       bool         `json:"staff,omitempty"`
	CRM         string       `json:"crm,omitempty"`
}

// Other is a company we have no paper with yet.
type Other struct {
	Name string `json:"name"`
	City string `json:"city,omitempty"`
}

// PartnerView is one of them with everything open between us.
type PartnerView struct {
	Partner Partner     `json:"partner"`
	Sum     PartnerLine `json:"sum"`
	// Pays is how many days after the due day they usually pay; below zero: before.
	Pays     int            `json:"pays" jsonschema:"days after the due day they usually pay, below zero: before it"`
	Known    bool           `json:"known" jsonschema:"whether they paid often enough to know that"`
	Papers   []DocumentLine `json:"papers" jsonschema:"quotes and invoices, newest first"`
	Bills    []ExpenseLine  `json:"bills" jsonschema:"what we got from them, newest first"`
	Projects []ProjectLine  `json:"projects"`
}

const partnerLines = `SELECT p.id, p.name, coalesce(p.party->>'city','') AS city, coalesce(p.party->>'email','') AS email, p.staff, p.crm,
  coalesce((SELECT sum(gross-paid) FROM document WHERE partner=p.id AND kind<>'quote' AND state='open'),0) AS owes,
  coalesce((SELECT sum(gross-paid) FROM document WHERE partner=p.id AND kind='invoice' AND state='open' AND due<?1),0) AS late,
  coalesce((SELECT sum(gross-paid) FROM expense WHERE (partner=p.id AND how<>'person' OR person=p.id) AND state='ok' AND how IN ('transfer','person')),0) AS owed,
  coalesce((SELECT sum(gross-paid) FROM expense WHERE (partner=p.id AND how<>'person' OR person=p.id) AND state='look'),0) AS look,
  coalesce((SELECT sum(gross) FROM document WHERE partner=p.id AND kind<>'quote' AND state<>'draft' AND day>=?2),0) AS sold,
  coalesce((SELECT sum(gross) FROM document WHERE partner=p.id AND kind<>'quote' AND state<>'draft' AND day<?2 AND day>=date(?2,'-1 year')),0) AS sold_before,
  coalesce((SELECT sum(net) FROM document WHERE partner=p.id AND kind<>'quote' AND state<>'draft' AND day>=?2),0) AS net,
  coalesce((SELECT sum(gross) FROM expense WHERE partner=p.id AND state='ok' AND day>=?2),0) AS spent,
  coalesce((SELECT sum(gross) FROM expense WHERE partner=p.id AND state='ok' AND day<?2 AND day>=date(?2,'-1 year')),0) AS spent_before
  FROM partner p `

// newYear is the first day of this calendar year.
func (b *Books) newYear() string { return b.Today().Format("2006") + "-01-01" }

// findPartners lists all of a kind that fit, those with something open first.
func (b *Books) findPartners(ctx context.Context, kind, words, sort string) ([]PartnerLine, error) {
	return b.partnerLines(ctx, `gone=0`, kind, words, sort)
}

// findRemoved finds those somebody took off the lists. Who was joined with another is there under that one, and
// who asked to be forgotten is not found again.
func (b *Books) findRemoved(ctx context.Context, kind, words, sort string) ([]PartnerLine, error) {
	return b.partnerLines(ctx, `gone=1 AND merged IS NULL AND NOT EXISTS (SELECT 1 FROM x_parting WHERE ref='partner/'||p.id)`, kind, words, sort)
}

func (b *Books) partnerLines(ctx context.Context, which, kind, words, sort string) ([]PartnerLine, error) {
	today := b.Today()
	worth := map[string]string{"customer": "sold+sold_before", "supplier": "spent+spent_before"}[kind]
	return store.All[PartnerLine](ctx, b.DB, `SELECT * FROM (`+partnerLines+`WHERE `+which+` AND (finds(?3, 0, name, party->>'city', party->>'email', party->>'contact') OR trim(?3) IN (CAST(customer AS TEXT), CAST(supplier AS TEXT), customer_was, supplier_was))
		AND (?4='' OR ?4='staff' AND staff OR ?4='customer' AND (customer IS NOT NULL OR EXISTS (SELECT 1 FROM document WHERE partner=p.id)) OR ?4='supplier' AND (supplier IS NOT NULL OR EXISTS (SELECT 1 FROM expense WHERE partner=p.id))))
		ORDER BY CASE WHEN ?5='size' THEN 0 WHEN late>0 THEN 2 WHEN owes+owed>0 THEN 1 ELSE 0 END DESC, `+cmp.Or(worth, "sold+sold_before+spent+spent_before")+` DESC, name COLLATE NOCASE`, today.String(), b.newYear(), words, kind, sort)
}

// partnersOut is a list of contacts.
type partnersOut struct {
	Partners []PartnerLine `json:"partners"`
	Removed  []PartnerLine `json:"removed,omitempty" jsonschema:"contacts taken off the lists that fit the text; savePartner with back brings one back"`
	Total    int           `json:"total" jsonschema:"how many there are, with those left out here"`
	Late     int           `json:"late" jsonschema:"how many of all of them owe us something overdue"`
	Others   []Other       `json:"others,omitempty" jsonschema:"companies only the CRM knows: write a paper for one by its name, and its address comes along"`
	CRM      string        `json:"crm,omitempty" jsonschema:"whether the CRM was asked. asked; none: no CRM is connected here, or not yet, right after it was installed; away: it did not answer. Only after asked may one say that it does not know somebody"`
}

func (b *Books) partnerOps() {
	op.Add(b.R, op.Op{Name: "listPartners", Kind: op.Read, Title: text("Kontakte ansehen", "See contacts"),
		About: "Finds customers, suppliers and colleagues by name, place or mail address, with what is open between us and what was billed or spent this calendar year and the one before. Those with something open come first."},
		func(ctx context.Context, in struct {
			Text  string `json:"text,omitempty" jsonschema:"part of a name, a place or a mail address, or their number"`
			Kind  string `json:"kind,omitempty" jsonschema:"customer, supplier or staff; left out: all"`
			Limit int    `json:"limit,omitempty" jsonschema:"how many, 100 when left out"`
			Sort  string `json:"sort,omitempty" jsonschema:"size: who brought or cost most this calendar year and the one before first; left out: who has something open first"`
			CRM   bool   `json:"crm,omitempty" jsonschema:"also look in the cell's CRM"`
		}) (partnersOut, error) {
			if in.Limit <= 0 {
				in.Limit = 100
			}
			l, err := b.findPartners(ctx, in.Kind, in.Text, in.Sort)
			out := partnersOut{Partners: l[:min(in.Limit, len(l))], Total: len(l)}
			for _, p := range l {
				if p.Late > 0 {
					out.Late++
				}
			}
			if err == nil && strings.TrimSpace(in.Text) != "" {
				out.Removed, err = b.findRemoved(ctx, in.Kind, in.Text, in.Sort)
			}
			if err != nil || !in.CRM {
				return out, err
			}
			known := map[string]bool{}
			for _, p := range l {
				known[p.CRM], known[strings.ToLower(p.Name)] = true, true
			}
			var found []crmCompany
			found, out.CRM = b.inCRM(ctx, in.Text, 8)
			for _, c := range found {
				if !known["company/"+itoa(int(c.ID))] && !known[strings.ToLower(c.Name)] {
					out.Others = append(out.Others, Other{c.Name, c.City})
				}
			}
			return out, nil
		})
	op.Add(b.R, op.Op{Name: "listContacts", Kind: op.Read, Rare: true, Title: text("Ansprechpartner ansehen", "See who to write to"),
		About: "The people the cell's CRM knows at a customer who has no mail address here yet, each with what they do there. For a paper that has nowhere to go: send it to one of them."},
		func(ctx context.Context, in struct {
			Partner int64 `json:"partner"`
		}) (struct {
			Contacts []Contact `json:"contacts"`
		}, error) {
			out := struct {
				Contacts []Contact `json:"contacts"`
			}{Contacts: []Contact{}}
			p, err := b.partner(ctx, in.Partner)
			if err == nil {
				out.Contacts = append(out.Contacts, b.contacts(ctx, p)...)
			}
			return out, err
		})
	op.Add(b.R, op.Op{Name: "getPartner", Kind: op.Read, Title: text("Kontakt ansehen", "See a contact"),
		About: "One customer, supplier or colleague with address, terms, everything open between us, their quotes, invoices, bills and projects, and how punctually they pay. By number, by the CRM's reference, or by name."},
		func(ctx context.Context, in struct {
			ID   int64  `json:"id,omitempty" named:"partner"`
			CRM  string `json:"crm,omitempty" jsonschema:"where the CRM has them, such as company/12"`
			Name string `json:"name,omitempty"`
		}) (PartnerView, error) {
			p, err := b.findPartner(ctx, in.ID, in.CRM, in.Name)
			if err != nil {
				return PartnerView{}, err
			}
			return b.partnerView(ctx, p)
		})
	type saved struct {
		Partner Partner `json:"partner"`
		New     bool    `json:"new"`
	}
	op.Add(b.R, op.Op{Name: "savePartner", Kind: op.Write, Title: text("Kontakt gespeichert", "Saved a contact"), Does: text("Kontakt speichern", "Save a contact"),
		About: "Changes a customer, supplier or colleague, or adds one when no id is given. Only what you name changes. Without an id, someone with the same VAT ID, CRM reference or name is changed instead of added twice; the same name at another address is somebody else. For who has moved, name the id. Another account for somebody we already have one of takes a person's yes: changeAccount. Open bills that name the old one do not follow by themselves. Drafts for them follow; issued papers stay as they are."},
		edit(b, func(ctx context.Context, in struct {
			ID     int64              `json:"id,omitempty"`
			Change Patch[PartnerInfo] `json:"change"`
			Back   bool               `json:"back,omitempty" jsonschema:"brings a removed one back"`
		}) (saved, error) {
			var out saved
			err := b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				var old Partner
				if in.ID != 0 {
					var err error
					if old, err = b.partner(ctx, in.ID); err != nil {
						return err
					}
				} else {
					blank, err := in.Change.On(PartnerInfo{})
					if err != nil {
						return err
					}
					if old, out.New, err = b.sameOrNew(ctx, blank); err != nil {
						return err
					}
				}
				info, err := in.Change.On(old.info())
				if err != nil {
					return err
				}
				if byAI(ctx) && old.ID != 0 && old.moves(info) {
					return needsYes("changeAccount")
				}
				if out.Partner, err = b.savePartner(ctx, old.ID, info); err == nil && byAI(ctx) && old.ID != 0 && old.info().shows(info) {
					err = b.unsure(ctx, old.ID, true)
				}
				store.Note(ctx, ref("partner", out.Partner.ID), out.Partner.Name)
				if err == nil && !slices.Equal(old.IBANs, out.Partner.IBANs) {
					err = b.dueAnew(ctx)
				}
				if err == nil && in.Back && out.Partner.Gone {
					err = b.DB.Update(ctx, "partner", old.ID, store.Set{"gone": false, "merged": nil})
					out.Partner.Gone = false
				}
				return err
			})
			return out, err
		}))

	op.Add(b.R, op.Op{Name: "mergePartners", Kind: op.Reach, Rare: true, Title: text("Kontakte zusammengelegt", "Merged contacts"), Does: text("Kontakte zusammenlegen", "Merge contacts"),
		About: "Two entries are the same company or person: everything of the second goes to the first."},
		b.mergePartners, reads(b, b.readMerge), rehearse(b, b.mergePartners), op.Card(func(ctx context.Context, in merge2) (string, string) {
			keep, err := b.partner(ctx, in.Keep)
			if err != nil {
				return "", ""
			}
			gone, err := b.partner(ctx, in.Gone)
			if err != nil {
				return "", ""
			}
			return text("Ist "+gone.Name+" dasselbe wie "+keep.Name+"?", "Is "+gone.Name+" the same as "+keep.Name+"?").Both(), ref("partner", keep.ID)
		}))
	op.Add(b.R, op.Op{Name: "removePartner", Kind: op.Write, Rare: true, Title: text("Kontakt entfernt", "Removed a contact"), Does: text("Kontakt entfernen", "Remove a contact"),
		About: "Takes a contact out of the lists. Papers about them stay."},
		func(ctx context.Context, in struct {
			ID int64 `json:"id" named:"partner"`
		}) (struct{}, error) {
			p, err := b.partner(ctx, in.ID)
			if err != nil {
				return struct{}{}, err
			}
			store.Note(ctx, ref("partner", p.ID), p.Name)
			return struct{}{}, b.DB.Update(ctx, "partner", p.ID, store.Set{"gone": true, "crm": ""})
		})
}

func (b *Books) partnerView(ctx context.Context, p Partner) (PartnerView, error) {
	v := PartnerView{Partner: p}
	today := b.Today()
	var err error
	if v.Sum, err = store.One[PartnerLine](ctx, b.DB, partnerLines+`WHERE p.id=?3`, today.String(), b.newYear(), p.ID); err != nil {
		return v, err
	}
	if v.Papers, err = b.documents(ctx, `d.partner=?`, p.ID); err != nil {
		return v, err
	}
	if v.Bills, err = b.expenses(ctx, `(e.partner=? OR e.person=?) AND e.state<>'gone'`, p.ID, p.ID); err != nil {
		return v, err
	}
	if v.Projects, err = b.projects(ctx, `p.partner=?`, p.ID); err != nil {
		return v, err
	}
	late, err := b.habits(ctx)
	v.Pays, v.Known = late[p.ID]
	return v, err
}

// habits says how many days after the due day each customer usually pays, going by their last ten invoices.
func (b *Books) habits(ctx context.Context) (map[int64]int, error) {
	l, err := store.All[struct {
		Partner int64   `json:"partner"`
		Days    float64 `json:"days"`
	}](ctx, b.DB, `SELECT partner, avg(julianday(last)-julianday(due)) AS days FROM (
		SELECT d.partner, d.due, max(y.day) AS last, row_number() OVER (PARTITION BY d.partner ORDER BY max(y.day) DESC, d.id DESC) AS nth FROM document d JOIN payment y ON y.document=d.id
		WHERE d.kind='invoice' AND d.state='paid' AND d.due<>'' AND d.partner IS NOT NULL GROUP BY d.id) WHERE nth<=10 GROUP BY partner HAVING count(*)>=2`)
	out := map[int64]int{}
	for _, x := range l {
		out[x.Partner] = int(math.Round(x.Days)) // as the year counts it
	}
	return out, err
}

type merge2 struct {
	Keep int64 `json:"keep" named:"partner" jsonschema:"who stays: money goes to their account, papers to their address"`
	Gone int64 `json:"gone" named:"partner"`
}

func (b *Books) mergePartners(ctx context.Context, in merge2) (Partner, error) {
	keep, err := b.partner(ctx, in.Keep)
	if err != nil {
		return keep, err
	}
	gone, err := b.partner(ctx, in.Gone)
	if err != nil || keep.ID == gone.ID {
		return keep, err
	}
	if keep.Sub != "" && gone.Sub != "" && keep.Sub != gone.Sub {
		return keep, fault.New(409, "two-people", "Das sind zwei Menschen. | Beide melden sich hier selbst an und geben ihre Belege ab. | Lass die Einträge getrennt.", "These are two people. | Both sign in here themselves and hand in their receipts. | Leave the entries apart.")
	}
	if byAI(ctx) && len(keep.IBANs) > 0 {
		gone.IBANs = nil // a bill that names one of them asks first
	}
	store.Note(ctx, ref("partner", keep.ID), keep.Name)
	err = b.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
		for _, t := range []string{"document", "expense", "project", "contract"} {
			if _, err := tx.ExecContext(ctx, `UPDATE `+t+` SET partner=? WHERE partner=?`, keep.ID, gone.ID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE expense SET person=? WHERE person=?`, keep.ID, gone.ID); err != nil {
			return err
		}
		if err := b.DB.Update(ctx, "partner", gone.ID, store.Set{"gone": true, "merged": keep.ID, "crm": "", "sub": "", "customer": nil, "supplier": nil}); err != nil {
			return err
		}
		s := store.Set{"ibans": union(keep.IBANs, gone.IBANs), "customer_was": cmp.Or(keep.CustomerWas, gone.CustomerWas), "supplier_was": cmp.Or(keep.SupplierWas, gone.SupplierWas)}
		if keep.CRM == "" {
			s["crm"] = gone.CRM
		}
		if gone.Sub != "" { // whoever signs in as the second is the first from now on
			s["sub"] = gone.Sub
		}
		if keep.Customer == 0 && gone.Customer != 0 {
			s["customer"] = gone.Customer
		}
		if keep.Supplier == 0 && gone.Supplier != 0 {
			s["supplier"] = gone.Supplier
		}
		if err := b.DB.Update(ctx, "partner", keep.ID, s); err != nil {
			return err
		}
		return b.dueAnew(ctx)
	})
	if err != nil {
		return keep, err
	}
	return b.partner(ctx, keep.ID)
}

func (b *Books) findPartner(ctx context.Context, id int64, crm, name string) (Partner, error) {
	if id != 0 {
		return b.partner(ctx, id)
	}
	if crm != "" {
		if p, err := store.One[Partner](ctx, b.DB, partners+`WHERE crm=? AND gone=0`, crm); err == nil {
			return p, nil
		}
	}
	if name != "" {
		all, err := store.All[Partner](ctx, b.DB, partners+`WHERE gone=0`)
		if err != nil {
			return Partner{}, err
		}
		if p, err := called(all, name); err != nil || p.ID != 0 {
			return p, err
		}
		// Somebody of a shorter name may be meant or not: whoever asks says so, and nobody gets what is another's.
		if i := slices.IndexFunc(all, func(p Partner) bool { return expense.Same(p.Name, name) }); i >= 0 {
			n := all[i].Name
			return Partner{}, fault.New(404, "no-partner",
				"„"+name+"“ kenne ich hier noch nicht. | Ähnlich heißt nur "+n+". | Nenn den Namen so, wie er hier steht, oder leg den neuen Kontakt an.",
				"I do not know \""+name+"\" here yet. | Only "+n+" has a name like it. | Use the name as it stands here, or add the new contact.").Then("listPartners")
		}
	}
	return Partner{}, fault.New(404, "no-partner", "Den Kontakt kenne ich hier noch nicht. | Es gibt keinen Eintrag, der dazu passt. | Leg ihn an, der Name genügt für den Anfang.", "I do not know this contact here yet. | There is no entry that fits. | Add them, a name is enough to begin with.").Then("savePartner")
}

func clean(id string) string { s, _ := vat.Shape(id); return s }

// accountsOf are the accounts of others with the same name.
func (b *Books) accountsOf(ctx context.Context, p Partner) ([]string, error) {
	all, err := store.All[Partner](ctx, b.DB, partners+`WHERE id<>? AND ibans<>'[]'`, p.ID)
	var out []string
	for _, o := range all {
		if expense.Same(o.Name, p.Name) {
			out = union(out, o.IBANs)
		}
	}
	return out, err
}

func (b *Books) savePartner(ctx context.Context, id int64, in PartnerInfo) (Partner, error) {
	in.Party.Name = strings.TrimSpace(in.Party.Name)
	if in.Party.Name == "" {
		return Partner{}, fault.Bad("Wie heißt der Kontakt? | Ein Name fehlt noch. | Schreib den Namen der Firma oder des Menschen dazu.", "What is the contact called? | A name is still missing. | Add the name of the company or person.")
	}
	if in.Party.VatID != "" {
		id, ok := vat.Shape(in.Party.VatID)
		if !ok {
			return Partner{}, badVatID()
		}
		in.Party.VatID = id
	}
	for i, x := range in.IBANs {
		clean, err := pay.IBAN(x)
		if err != nil {
			return Partner{}, badIBAN(err)
		}
		in.IBANs[i] = clean
	}
	if in.Category != "" && !accounts.Known(string(in.Category)) {
		in.Category = ""
	}
	if in.Lang != "en" {
		in.Lang = "de"
	}
	in.Party.Number = "" // the number is the row's own
	if in.IBANs == nil {
		in.IBANs = []string{}
	}
	s := store.Set{"name": in.Party.Name, "party": in.Party, "private": in.Private, "staff": in.Staff, "lang": in.Lang, "terms": in.Terms, "tax_number": in.TaxNumber, "ibans": in.IBANs, "category": string(in.Category), "crm": in.CRM, "note": in.Note}
	if id == 0 {
		s["at"] = b.stamp()
		var err error
		if id, err = b.DB.Insert(ctx, "partner", s); err != nil {
			return Partner{}, err
		}
	} else if err := b.DB.Update(ctx, "partner", id, s); err != nil {
		return Partner{}, err
	}
	return b.partner(ctx, id)
}

// accountNumber gives a partner its number in the tax advisor's books, the first time it needs one.
func (b *Books) accountNumber(ctx context.Context, p Partner, customer bool) (int, error) {
	have, col, first, last := p.Supplier, "supplier", accounts.FirstSupplier, accounts.LastSupplier
	if customer {
		have, col, first, last = p.Customer, "customer", accounts.FirstCustomer, accounts.LastCustomer
	}
	if have != 0 {
		return have, nil
	}
	// The next one, or where somebody brought the last number there is along, the first that is free.
	n, err := store.One[int](ctx, b.DB, `SELECT coalesce(min(CASE WHEN last>=?2 THEN free ELSE last+1 END), ?1) FROM (SELECT x.`+col+`+1 AS free, max(x.`+col+`) OVER () AS last FROM partner x
		WHERE x.`+col+` IS NOT NULL AND NOT EXISTS (SELECT 1 FROM partner y WHERE y.`+col+`=x.`+col+`+1) ORDER BY 1 LIMIT 1)`, first, last)
	if err != nil {
		return 0, err
	}
	return n, b.DB.Update(ctx, "partner", p.ID, store.Set{col: n})
}

func union(a, b []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, x := range append(append([]string{}, a...), b...) {
		if x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}
