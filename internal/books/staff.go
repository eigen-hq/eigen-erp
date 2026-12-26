package books

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/pay"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/trip"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/site"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// Three kinds of people come here. Who keeps the books sees and does everything: the admins of the cell and
// whom they name. Who looks sees all of the books and changes nothing, such as the tax advisor: whom an admin
// let in from outside, and whom they name. Everybody else
// hands in receipts and trips of their own and sees what comes back to them, nothing more. What the last two may
// use is listed here; whatever is not on the list is for the keepers, so a new operation is closed to them until
// somebody thought about it.

var (
	// ownOps are what people do with receipts of their own. Keepers have takeIn, createTrip and the rest.
	ownOps = []string{"handIn", "listMine", "changeMine", "withdrawMine", "saveMyTrip", "previewMyTrip", "setMyAccount"}
	// staffOps are what the kit has for everybody: who they are, their talks and cards, their own data, and a
	// form that reads a sentence, which only their own trip has (forms.go).
	staffOps = []string{"getMe", "readForm", "say", "listTalks", "getTalk", "stopTalk", "listProposals", "getProposal", "acceptProposal", "declineProposal", "postponeProposal", "listWaiting", "exportMe", "listPeriods", "undo"}
	// lookOps are what there is to see in the books, for who changes nothing there.
	lookOps = []string{"getMe", "say", "listTalks", "getTalk", "stopTalk", "exportMe", "listPeriods", "listWaiting",
		"getToday", "search", "listLog", "getCompany", "listKeepers", "getHowto",
		"listDocuments", "getDocument", "listPartners", "getPartner", "listContracts", "listPrices", "listProjects", "getProject", "getSmallBusiness",
		"listExpenses", "getExpense", "listCategories", "listRunningCosts", "listSpending", "listPayables", "getPayments", "getFile",
		"listEntries", "getEntry", "listMonths", "getMonth", "getYear", "getVat", "exportList"}
)

// byStaff is what stands in ReadBy where somebody typed in their own receipt or trip: a keeper looks at it
// before money goes out for it.
const byStaff = "staff"

// Claimed is the finding about that.
const Claimed = "claimed"

// giverFirst is how long only the one who handed a paper in is asked for what is missing on it. Then
// somebody who keeps the books is, too.
const giverFirst = 3 * 24 * time.Hour

// Keeps says whether the person in ctx keeps the books. The app itself does, visitors never.
func (b *Books) Keeps(ctx context.Context) bool {
	p := who.From(ctx)
	if p.Sub == "" {
		return p.Via != who.Visitor
	}
	if p.Admin {
		return true
	}
	named, err := store.One[bool](ctx, b.DB, `SELECT EXISTS (SELECT 1 FROM setting s, json_each(s.value) x WHERE s.name=? AND x.value=?)`, keepersKey, p.Sub)
	return err == nil && named
}

// Looks says whether the person in ctx sees all of the books and changes nothing: an admin said so, or let them
// in from outside for this app.
func (b *Books) Looks(ctx context.Context) bool {
	p := who.From(ctx)
	if p.Sub == "" || b.Keeps(ctx) {
		return false
	}
	said, err := store.One[string](ctx, b.DB, `SELECT coalesce((SELECT x.value FROM setting s, json_each(s.value) x WHERE s.name=? AND x.key=?),'')`, othersKey, p.Sub)
	if err != nil || said != "" || !p.In(guests) {
		return err == nil && said == "look"
	}
	looks, err := b.fromOutside(ctx, p)
	return err == nil && looks
}

// guests is the group of the people from outside. They open no app of the company but those an admin picked
// for them by name. Somebody from outside has nothing of their own to hand in here: who gets this app is the
// tax advisor or an auditor. So they look at the books from the start, and an admin says what else they may.
var guests = cmp.Or(os.Getenv("GUEST_GROUP"), "cell-guests")

// fromOutside says whether that is what opens the books to somebody no admin said a word about. It does not while
// the admins are asked about them, nor after a no, nor for somebody who worked here: they may still wait for money of
// their own, which says nothing about the books. What they once did is read from the log, so that taking it back
// changes nothing. And it counts from the day they signed in here as such, which is what the admins' list shows.
func (b *Books) fromOutside(ctx context.Context, p who.Person) (bool, error) {
	own, err := json.Marshal(ownOps)
	if err != nil {
		return false, err
	}
	return store.One[bool](ctx, b.DB, `SELECT EXISTS (SELECT 1 FROM kit_person k, json_each(k.groups) g WHERE k.sub=?1 AND k.active=1 AND g.value=?2)
		AND NOT EXISTS (SELECT 1 FROM proposal WHERE kind='access' AND ref=?3 AND state NOT IN ('done','gone'))
		AND NOT EXISTS (SELECT 1 FROM kit_act a, json_each(?4) o WHERE a.by_sub=?1 AND a.op=o.value)
		AND NOT EXISTS (SELECT 1 FROM expense WHERE giver=?1)
		AND NOT EXISTS (SELECT 1 FROM partner WHERE staff=1 AND (sub=?1 OR sub='' AND ?5<>'' AND party->>'$.email'=?5 COLLATE NOCASE))`, p.Sub, guests, accessRef(p.Sub), string(own), p.Email)
}

// Sees says whether the books are open to the person in ctx, to change them or only to look.
func (b *Books) Sees(ctx context.Context) bool { return b.Keeps(ctx) || b.Looks(ctx) }

// Among the settings: who keeps the books, as a list, and what an admin said about anybody else, look or own.
const keepersKey, othersKey = "keepers", "others"

// access is what admins said about who may do what.
func (b *Books) access(ctx context.Context) (keep []string, others map[string]string, err error) {
	keep, others = []string{}, map[string]string{}
	for key, v := range map[string]any{keepersKey: &keep, othersKey: &others} {
		l, err := store.All[string](ctx, b.DB, `SELECT value FROM setting WHERE name=?`, key)
		if err != nil {
			return nil, nil, err
		}
		for _, raw := range l {
			if err := json.Unmarshal([]byte(raw), v); err != nil {
				return nil, nil, err
			}
		}
	}
	return keep, others, nil
}

// MayUse closes everything but their own receipts to who does not keep the books.
func (b *Books) MayUse(ctx context.Context, name string) error {
	switch keeps := b.Keeps(ctx); {
	case keeps && slices.Contains(ownOps, name):
		return fault.New(403, "keeps-books", "Das ist für alle, die nicht die Bücher führen. | Du führst sie und siehst alles. | Gib Belege und Reisen auf der Seite Ausgaben ab.",
			"This is for those who do not keep the books. | You do, and see everything. | Hand in receipts and trips on the page Expenses.").Then("takeIn")
	case keeps:
		return nil
	case b.Looks(ctx):
		if slices.Contains(lookOps, name) {
			return nil
		}
		de, en := b.askKeeper(ctx)
		return fault.New(403, "looks-only", "Ändern geht hier nicht. | Du darfst in den Büchern alles ansehen, und nur das. | Frag "+de+".",
			"Nothing can be changed here. | You may look at everything in the books, and only that. | Ask "+en+".")
	case slices.Contains(ownOps, name), slices.Contains(staffOps, name):
		return nil
	}
	return b.keepersOnly(ctx)
}

// askKeeper names those who keep the books, for a sentence that ends with whom to ask.
func (b *Books) askKeeper(ctx context.Context) (de, en string) {
	de, en = "jemanden, der die Bücher führt", "someone who keeps the books"
	if l, err := b.keepers(ctx); err == nil {
		var names []string
		for _, p := range l {
			if p.Keeps && p.Name != "" {
				names = append(names, p.Name)
			}
		}
		if len(names) > 0 {
			de, en = strings.Join(names[:min(len(names), 3)], " oder "), strings.Join(names[:min(len(names), 3)], " or ")
		}
	}
	return de, en
}

func (b *Books) keepersOnly(ctx context.Context) error {
	de, en := b.askKeeper(ctx)
	return fault.New(403, "keepers-only",
		"Das sehen nur die, die hier die Bücher führen. | Du kannst eigene Belege und Reisen abgeben und siehst, was du zurückbekommst. | Frag "+de+".",
		"Only those who keep the books here see this. | You can hand in receipts and trips of your own and see what comes back to you. | Ask "+en+".")
}

// Keeper is somebody who may open the app, and what they may do with the books.
type Keeper struct {
	Sub   string `json:"id"`
	Name  string `json:"name"`
	Mail  string `json:"mail,omitempty"`
	Admin bool   `json:"admin,omitempty" jsonschema:"runs the cell and so always keeps the books"`
	Keeps bool   `json:"keeps" jsonschema:"sees and does everything here"`
	Looks bool   `json:"looks" jsonschema:"sees everything here and changes nothing. Neither of the two: only receipts and trips of their own"`
	Guest bool   `json:"guest,omitempty" jsonschema:"from outside; they look at the books until an admin says something else"`
}

func (b *Books) keepers(ctx context.Context) ([]Keeper, error) {
	keep, others, err := b.access(ctx)
	if err != nil {
		return nil, err
	}
	l, err := b.Auth.People(ctx)
	out := []Keeper{}
	for _, p := range l {
		k := Keeper{Sub: p.Sub, Name: p.Name, Mail: p.Email, Admin: p.Admin, Keeps: p.Admin || slices.Contains(keep, p.Sub), Guest: p.In(guests)}
		if k.Looks = !k.Keeps && others[p.Sub] == "look"; !k.Keeps && k.Guest && others[p.Sub] == "" {
			if k.Looks, err = b.fromOutside(ctx, p); err != nil {
				return nil, err
			}
		}
		out = append(out, k)
	}
	return out, err
}

type accessIn struct {
	Person string `json:"person" jsonschema:"by id, name or mail address, from listKeepers"`
	May    string `json:"may" jsonschema:"change: they keep the books, see and do everything here; look: they see everything and change nothing, right for a tax advisor; own: only receipts and trips of their own"`
}

// whoIs finds the person somebody named among those who can open the app, by id, mail address or name.
func (b *Books) whoIs(ctx context.Context, said string) (Keeper, error) {
	all, err := b.keepers(ctx)
	if err != nil {
		return Keeper{}, err
	}
	said = strings.TrimSpace(said)
	fit := slices.DeleteFunc(all, func(k Keeper) bool {
		return k.Sub != said && (k.Mail == "" || !strings.EqualFold(k.Mail, said)) && !strings.EqualFold(k.Name, said)
	})
	if len(fit) != 1 {
		return Keeper{}, fault.New(404, "no-such-person", "Wer ist mit „"+said+"“ gemeint? | Unter denen, die diese App öffnen können, finde ich dazu niemanden, oder mehrere. | Wähl den Menschen aus der Liste. Wer fehlt, wird erst auf der Plattform eingeladen.",
			"Who is meant by \""+said+"\"? | Among those who can open this app I find nobody of that name, or several. | Pick the person from the list. Whoever is missing is invited on the platform first.").Then("listKeepers")
	}
	return fit[0], nil
}

// mays is what somebody may do here, in words.
var mays = map[string]words.T{
	"change": text("darf alles sehen und ändern", "may see and change everything"),
	"look":   text("darf alles ansehen und nichts ändern", "may look at everything and change nothing"),
	"own":    text("sieht nur eigene Belege und Reisen", "sees only receipts and trips of their own"),
}

func (b *Books) setAccess(ctx context.Context, in accessIn) (keepersOut, error) {
	k, err := b.whoIs(ctx, in.Person)
	if err != nil {
		return keepersOut{}, err
	}
	says, ok := mays[in.May]
	switch {
	case !ok:
		return keepersOut{}, fault.Bad("Was darf "+k.Name+"? | Es gibt drei Möglichkeiten: alles ändern (change), alles ansehen (look) oder nur eigene Belege (own). | Nenn eine davon.", "What may "+k.Name+" do? | There are three ways: change everything (change), look at everything (look), or only their own receipts (own). | Name one of them.")
	case k.Admin && in.May != "change":
		return keepersOut{}, fault.New(409, "runs-the-cell", k.Name+" sieht immer alles. | Wer eure Plattform verwaltet, darf auch hier alles. | Soll das anders sein, nimm die Verwaltung auf der Plattform weg.", k.Name+" always sees everything. | Whoever runs your platform may do everything here too. | If that should change, take the admin role away on the platform.")
	case k.Admin:
		l, err := b.keepers(ctx)
		return keepersOut{l}, err
	}
	store.Note(ctx, "company", text(k.Name+" "+says.De, k.Name+" "+says.En).Both())
	if err := b.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
		keep, others, err := b.access(ctx)
		if err != nil {
			return err
		}
		keep = slices.DeleteFunc(keep, func(s string) bool { return s == k.Sub })
		if delete(others, k.Sub); in.May == "change" {
			keep = append(keep, k.Sub)
		} else {
			others[k.Sub] = in.May
		}
		for key, v := range map[string]any{keepersKey: keep, othersKey: others} {
			raw, err := json.Marshal(v)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO setting (name, value) VALUES (?1,?2) ON CONFLICT(name) DO UPDATE SET value=excluded.value WHERE value<>excluded.value`, key, string(raw)); err != nil {
				return err
			}
		}
		return b.drop(ctx, accessRef(k.Sub)) // what was asked about them is answered
	}); err != nil {
		return keepersOut{}, err
	}
	l, err := b.keepers(ctx)
	return keepersOut{l}, err
}

func accessRef(sub string) string { return "access/" + sub }

// advisorCame asks whether somebody from the tax advisor's office may look at the books, when they were let in
// as if they worked here: here they would find a page for their own receipts.
func (b *Books) advisorCame(ctx context.Context) error {
	c, err := b.company(ctx)
	if err != nil || c.Advisor.Email == "" {
		return err
	}
	l, err := b.keepers(ctx)
	if err != nil {
		return err
	}
	_, others, err := b.access(ctx)
	if err != nil {
		return err
	}
	// Whether they are from outside, and so may look already, is known once they signed in.
	came, err := store.All[string](ctx, b.DB, `SELECT sub FROM kit_person WHERE active=1 AND seen_at<>''`)
	if err != nil {
		return err
	}
	at := func(mail string) string {
		_, d, _ := strings.Cut(strings.ToLower(mail), "@")
		return d
	}
	ours := []string{at(c.Seller.Email)} // and where the admins have theirs: the letterhead may name a provider's
	for _, k := range l {
		if k.Admin {
			ours = append(ours, at(k.Mail))
		}
	}
	office := at(c.Advisor.Email)
	if slices.Contains(ours, office) || site.Shared(office) {
		office = ""
	}
	for _, k := range l {
		theirs := office != "" && at(k.Mail) == office
		if k.Keeps || k.Looks || others[k.Sub] != "" || !slices.Contains(came, k.Sub) || !theirs && !strings.EqualFold(k.Mail, c.Advisor.Email) {
			continue
		}
		if err := b.propose(ctx, desk.Proposal{Op: "setAccess", Kind: "access", Ref: accessRef(k.Sub), Rank: 60}, accessIn{Person: k.Sub, May: "look"},
			text("Darf "+k.Name+" die Bücher ansehen?", "May "+k.Name+" look at the books?"),
			text("Die Adresse "+k.Mail+" gehört zu eurer Steuerberatung. Mit deinem Ja sind dort alle Rechnungen, Belege, das Konto und die Monate zu sehen. Ändern lässt sich nichts.", "The address "+k.Mail+" belongs to your tax advisor. With your yes all invoices, bills, the account and the months can be seen there. Nothing can be changed."),
			text(k.Name+" findet hier nur eine leere Seite für eigene Belege.", k.Name+" only finds an empty page for receipts of their own here.")); err != nil {
			return err
		}
	}
	return nil
}

type keepersOut struct {
	People []Keeper `json:"people"`
}

// MayAct shows who does not keep the books only what they did themselves, with their own receipts.
func (b *Books) MayAct(ctx context.Context, e store.Entry) bool {
	return b.Sees(ctx) || e.BySub == who.From(ctx).Sub && slices.Contains(ownOps, e.Op)
}

// mayStaffOpen says whether a file is theirs: they brought it, or it belongs to a receipt or trip of theirs.
func (b *Books) mayStaffOpen(ctx context.Context, f files.File) error {
	me, err := b.self(ctx, false)
	if err != nil {
		return err
	}
	sub := who.From(ctx).Sub
	if f.By != "" && f.By == sub {
		return nil
	}
	own, err := store.One[bool](ctx, b.DB, `SELECT EXISTS (SELECT 1 FROM expense WHERE (giver=?2 OR ?3<>0 AND person=?3) AND (file=?1 OR EXISTS (SELECT 1 FROM json_each(pages) f WHERE f.value=?1)))`, f.ID, sub, me.ID)
	if err == nil && !own {
		err = b.keepersOnly(ctx)
	}
	return err
}

// self is the contact of the person in ctx, who gets their money back as it. Without add a zero one where there
// is none yet. A name proves nothing: whoever has only the name of a contact gets one of their own, and a
// keeper is asked whether the two are the same.
func (b *Books) self(ctx context.Context, add bool) (Partner, error) {
	me := who.From(ctx)
	if me.Sub == "" {
		return Partner{}, nil
	}
	l, err := store.All[Partner](ctx, b.DB, partners+`WHERE staff=1 AND gone=0 AND (sub=?1 OR sub='' AND ?2<>'' AND party->>'$.email'=?2 COLLATE NOCASE) ORDER BY sub='', id LIMIT 1`, me.Sub, me.Email)
	if err != nil {
		return Partner{}, err
	}
	if len(l) > 0 {
		if add {
			err = b.DB.Update(ctx, "partner", l[0].ID, store.Set{"sub": me.Sub})
		}
		return l[0], err
	}
	if !add {
		return Partner{}, nil
	}
	name := strings.TrimSpace(me.Name)
	if name == "" {
		name = me.Username
	}
	p, err := b.savePartner(ctx, 0, PartnerInfo{Party: sales.Party{Name: name, Email: me.Email, Country: "DE"}, Private: true, Staff: true, Lang: me.Lang})
	if err != nil {
		return p, err
	}
	if err := b.DB.Update(ctx, "partner", p.ID, store.Set{"sub": me.Sub}); err != nil {
		return p, err
	}
	twins, err := store.All[Partner](ctx, b.DB, partners+`WHERE staff=1 AND gone=0 AND sub='' AND id<>?`, p.ID)
	if err != nil {
		return p, err
	}
	twins = slices.DeleteFunc(twins, func(x Partner) bool { return !expense.Same(x.Name, name) })
	if len(twins) == 1 {
		err = b.propose(ctx, desk.Proposal{Op: "mergePartners", Kind: "same", Ref: ref("partner", twins[0].ID), Rank: 40}, merge2{Keep: twins[0].ID, Gone: p.ID},
			text("Ist das dieselbe Person: "+name+"?", "Is this the same person: "+name+"?"),
			text(name+" gibt jetzt selbst Belege ab. Einen Kontakt mit diesem Namen gibt es schon, zu keiner Anmeldung.", name+" now hands in receipts themselves. There is a contact of that name already that belongs to no sign-in."),
			text("Es bleiben zwei Einträge, und wer Belege abgibt, sieht nur die eigenen.", "They stay two entries, and whoever hands in receipts sees only their own."))
	}
	return p, err
}

// nameOf is a colleague by their sign-in.
func (b *Books) nameOf(ctx context.Context, sub string) string {
	name, err := store.One[string](ctx, b.DB, `SELECT coalesce(nullif((SELECT name FROM kit_person WHERE sub=?1),''), (SELECT name FROM partner WHERE sub=?1 LIMIT 1), '')`, sub)
	if err != nil || name == "" {
		return text("Jemand", "Someone").In(b.Lang())
	}
	return name
}

// Said is what somebody says about a receipt of their own.
type Said struct {
	Gross    amount.Cents `json:"gross,omitempty" jsonschema:"the whole sum on it, with tax"`
	Currency string       `json:"currency,omitempty" jsonschema:"three letters, when it is not in euros"`
	Date     sales.Day    `json:"date,omitzero"`
	Shop     string       `json:"shop,omitempty" jsonschema:"where it is from"`
	Text     string       `json:"text,omitempty" jsonschema:"in a few words what it was for"`
	Paid     string       `json:"paid,omitempty" jsonschema:"who paid: me (left out: they paid it themselves and get it back), company (with the company's card or cash) or nobody (a bill the company still has to pay)"`
	Note     string       `json:"note,omitempty"`
	Occasion string       `json:"occasion,omitempty" jsonschema:"only for a business meal: what it was about. Never make it up: ask"`
	Guests   string       `json:"guests,omitempty" jsonschema:"only for a business meal: the names of all who took part, with their companies"`
}

var paidHows = map[string]string{"": "person", "me": "person", "company": "card", "nobody": "transfer"}

// Own is a receipt or trip as the one who handed it in sees it.
type Own struct {
	ID int64 `json:"id"`
	Said
	State string       `json:"state" jsonschema:"reading, ask (they have to say something: asks), check (a keeper looks at it), open (comes back to them, not transferred yet), sent (on its way), back (they have it), done (nothing comes back, all is well), refused"`
	Says  string       `json:"says" jsonschema:"the same in words"`
	Euros amount.Cents `json:"euros,omitempty" jsonschema:"what it comes to in euros, when it is in another currency"`
	// Asks are what only they can say.
	Asks  []string `json:"asks,omitempty" jsonschema:"what is missing: gross, date, occasion, guests"`
	Free  bool     `json:"free,omitempty" jsonschema:"it can still be changed or withdrawn"`
	Pages []int64  `json:"pages" jsonschema:"pictures of its pages, by file"`
	File  int64    `json:"file,omitempty"`
	Trip  *OwnTrip `json:"trip,omitempty"`
	// NoReceipt: there was none, so what they say is all there is.
	NoReceipt bool   `json:"noReceipt,omitempty" jsonschema:"there was no receipt; the app wrote a paper of its own"`
	At        string `json:"at"`
}

// OwnTrip is a trip of theirs, with what comes back for it line by line.
type OwnTrip struct {
	MyTrip
	Lines []paper.SlipLine `json:"lines"`
	Total amount.Cents     `json:"total"`
}

// MyTrip is what somebody says about a trip of their own.
type MyTrip struct {
	trip.Trip
	Note string `json:"note,omitempty"`
}

// Mine is all of somebody's own.
type Mine struct {
	Back     amount.Cents `json:"back" jsonschema:"what still comes back to them"`
	Checking amount.Cents `json:"checking,omitempty" jsonschema:"what a keeper has to look at first, on top"`
	IBAN     string       `json:"iban,omitempty" jsonschema:"the account it goes to; empty: they have to say it first (setMyAccount)"`
	Receipts []Own        `json:"receipts" jsonschema:"the latest first"`
	Keepers  []string     `json:"keepers" jsonschema:"who keeps the books here, to ask"`
}

type mineID struct {
	ID int64 `json:"id" jsonschema:"from listMine"`
}

func (b *Books) staffOps() {
	shapePatch[Said](b)
	shapePatch[MyTrip](b)
	op.Add(b.R, op.Op{Name: "listKeepers", Kind: op.Read, Rare: true, Title: text("Wer was sieht", "Who sees what"),
		About: "Who can open this app and what they may do: keep the books (see and change everything), look at everything without changing it, or hand in receipts and trips of their own and see only those."},
		func(ctx context.Context, _ struct{}) (keepersOut, error) {
			l, err := b.keepers(ctx)
			if err == nil && !b.Keeps(ctx) { // whom to ask, and not who else there is
				who := []Keeper{}
				for _, k := range l {
					if k.Keeps {
						who = append(who, Keeper{Name: k.Name, Keeps: true})
					}
				}
				l = who
			}
			return keepersOut{l}, err
		})
	op.Add(b.R, op.Op{Name: "setAccess", Kind: op.Reach, Rare: true, Admin: true, Title: text("Festgelegt, wer was sieht", "Set who sees what"), Does: text("Festlegen, wer was sieht", "Set who sees what"),
		About: "Says what one person may do here: change (keep the books: everything, the company's money and everyone's trips included), look (see all of that and change nothing, right for a tax advisor or an auditor) or own (only their own receipts and trips). They have to be able to open the app already (listKeepers); the platform invites people. Only when the person asks for exactly that."},
		b.setAccess, rehearse(b, b.setAccess), op.Card(func(ctx context.Context, in accessIn) (string, string) {
			k, err := b.whoIs(ctx, in.Person)
			says, ok := mays[in.May]
			if err != nil || !ok {
				return "", ""
			}
			name := k.Name
			if k.Mail != "" { // two people may have one name
				name += " (" + k.Mail + ")"
			}
			return text(name+" "+says.De, name+" "+says.En).Both(), accessRef(k.Sub)
		}))

	op.Add(b.R, op.Op{Name: "listMine", Kind: op.Read, Title: text("Eigene Belege ansehen", "See own receipts"),
		About: "The person's own receipts and trips: how each one stands, what still comes back to them and on which account."},
		func(ctx context.Context, _ struct{}) (Mine, error) { return b.mine(ctx) })
	type handIn struct {
		Files []int64 `json:"files,omitempty" jsonschema:"uploaded photos or PDFs, each a receipt of its own: then nothing else is needed, what is on them gets read"`
		Said
	}
	type handed struct {
		Receipts []Own `json:"receipts"`
		Known    int   `json:"known,omitempty" jsonschema:"how many of the files were here already"`
	}
	op.Add(b.R, op.Op{Name: "handIn", Kind: op.Write, Later: true, Title: text("Beleg abgegeben", "Handed in a receipt"), Does: text("Beleg abgeben", "Hand in a receipt"),
		About: "Hands in receipts of the person: photos or PDFs, which get read and checked in a few seconds, or without a file the sum, the day and what it was for, when there was no receipt. They get the money back unless paid says otherwise. Kilometres in their own car and days on the road: saveMyTrip."},
		func(ctx context.Context, in handIn) (handed, error) {
			var out handed
			how, ok := paidHows[in.Paid]
			if !ok {
				return out, whoPaid()
			}
			if len(in.Files) == 0 {
				x, err := b.handTyped(ctx, in.Said)
				if err == nil {
					out.Receipts = []Own{x}
				}
				return out, err
			}
			if f, err := b.Files.Get(ctx, in.Files[0]); err == nil {
				store.Note(ctx, "", f.Name) // the log is about the receipt, also when it brings someone new
			}
			me, err := b.self(ctx, true)
			if err != nil {
				return out, err
			}
			more := store.Set{"giver": who.From(ctx).Sub, "how": how, "note": strings.TrimSpace(in.Note)}
			if how == "person" {
				more["person"] = me.ID
			}
			for _, id := range in.Files {
				if _, raw, err := b.Files.Read(ctx, id); err != nil {
					return out, err
				} else if _, err := bank.Read(raw); err == nil {
					return out, fault.New(403, "keepers-only", "Das ist ein Kontoauszug. | Den nehmen nur die, die hier die Bücher führen. | Gib hier ab, was du selbst bezahlt hast.",
						"This is a bank statement. | Only those who keep the books take those. | Hand in here what you paid yourself.")
				}
				t, err := b.takeIn(ctx, id, "staff", "", more)
				if err != nil {
					return out, err
				}
				if t.Kind == "twin" {
					out.Known++
					continue
				}
				x, err := b.own(ctx, t.Expense)
				if err != nil {
					return out, err
				}
				out.Receipts = append(out.Receipts, x)
			}
			return out, nil
		}, op.May(func(ctx context.Context, in handIn) error { return b.mayTake(ctx, in.Files...) }))
	op.Add(b.R, op.Op{Name: "changeMine", Kind: op.Write, Title: text("Eigenen Beleg berichtigt", "Corrected an own receipt"), Does: text("Eigenen Beleg berichtigen", "Correct an own receipt"),
		About: "Corrects a receipt of the person or adds what is missing (asks). Only what you name changes. A changed sum or day goes to a keeper first, and is possible only as long as it is free; what it was for can be added until the tax advisor has it."},
		edit(b, func(ctx context.Context, in struct {
			mineID
			Change Patch[Said] `json:"change"`
		}) (Own, error) {
			e, err := b.ownExpense(ctx, in.ID)
			if err == nil && (e.Handed != "" || e.State == gone || in.Change.beyond("text", "note", "occasion", "guests")) {
				e, err = b.ownFree(ctx, in.ID)
			}
			if err != nil {
				return Own{}, err
			}
			if e.Doc.Trip != nil {
				return Own{}, fault.New(409, "is-trip", "Das ist eine Reise. | Der Betrag ergibt sich aus Tagen und Kilometern. | Ändere die Reise selbst.", "This is a trip. | Its sum follows from days and kilometres. | Change the trip itself.").Then("saveMyTrip")
			}
			s, err := in.Change.On(e.said())
			if err != nil {
				return Own{}, fault.Bad("Das passt hier nicht hinein. | Eine der Angaben hat nicht die richtige Form. | Sieh sie noch einmal durch.", "That does not fit in here. | One of the entries does not have the right form. | Look them over once more.").With(err)
			}
			me, err := b.self(ctx, true)
			if err != nil {
				return Own{}, err
			}
			if err := b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error { return b.sayOwn(ctx, me, e, s) }); err != nil {
				return Own{}, err
			}
			return b.own(ctx, e.ID)
		}))
	op.Add(b.R, op.Op{Name: "withdrawMine", Kind: op.Write, Title: text("Eigenen Beleg zurückgezogen", "Withdrew an own receipt"), Does: text("Eigenen Beleg zurückziehen", "Withdraw an own receipt"),
		About: "Takes back a receipt or trip the person handed in by mistake, as long as it is free."},
		func(ctx context.Context, in mineID) (struct{}, error) {
			e, err := b.ownFree(ctx, in.ID)
			if err != nil {
				return struct{}{}, err
			}
			store.Note(ctx, ref("expense", e.ID), b.billName(ctx, e))
			return struct{}{}, b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				if err := b.DB.Update(ctx, "expense", e.ID, store.Set{"state": gone, "giver": ""}); err != nil {
					return err
				}
				return b.drop(ctx, ref("expense", e.ID))
			})
		})
	op.Add(b.R, op.Op{Name: "saveMyTrip", Kind: op.Write, Title: text("Eigene Reise eingetragen", "Entered an own trip"), Does: text("Eigene Reise eintragen", "Enter an own trip"),
		About: "The person was on the road for the company, such as \"Tuesday with my own car to Weber in Bonn, 64 km there and back\". It works out what they get back for kilometres in their own vehicle and for meals by the German tax rules. For a trip of one day ask for the hours: over eight there is money for meals. With an id it changes a trip that is entered, only what you name. Tickets, hotel and parking are handed in with handIn."},
		edit(b, func(ctx context.Context, in struct {
			ID     int64         `json:"id,omitempty" jsonschema:"to change one, from listMine"`
			Change Patch[MyTrip] `json:"change"`
		}) (Own, error) {
			var e Expense
			var err error
			old := MyTrip{}
			if in.ID != 0 {
				if e, err = b.ownFree(ctx, in.ID); err != nil {
					return Own{}, err
				}
				if e.Doc.Trip == nil {
					return Own{}, fault.New(409, "no-trip", "Das ist keine Reise. | Es ist ein Beleg. | Ändere den Beleg selbst.", "This is no trip. | It is a receipt. | Change the receipt itself.").Then("changeMine")
				}
				old = MyTrip{*e.Doc.Trip, e.Note}
			}
			t, err := in.Change.On(old)
			if err != nil {
				return Own{}, fault.Bad("Das passt hier nicht hinein. | Eine der Angaben hat nicht die richtige Form. | Sieh sie noch einmal durch.", "That does not fit in here. | One of the entries does not have the right form. | Look them over once more.").With(err)
			}
			err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				me, err := b.self(ctx, true)
				if err != nil {
					return err
				}
				v, err := b.saveTrip(ctx, e, TripInfo{Trip: t.Trip, Person: me.ID, Project: e.Project, Note: t.Note})
				e.ID = v.ID
				return err
			})
			if err != nil {
				return Own{}, err
			}
			return b.own(ctx, e.ID)
		}))
	op.Add(b.R, op.Op{Name: "previewMyTrip", Kind: op.Read, Rare: true, Title: text("Eigene Reise ausgerechnet", "Worked out an own trip"),
		About: "Works out what the person would get back for a trip, line by line, without entering it."},
		func(ctx context.Context, in struct {
			MyTrip
			ID int64 `json:"id,omitempty" jsonschema:"when it is about one that is entered already"`
		}) (OwnTrip, error) {
			t := in.Clean()
			if t.From.IsZero() || t.From.Until(t.Until) < 0 || t.From.Until(t.Until) > longest {
				return OwnTrip{MyTrip: MyTrip{t, in.Note}, Lines: []paper.SlipLine{}}, nil // still being typed
			}
			me, err := b.self(ctx, false)
			if err != nil {
				return OwnTrip{}, err
			}
			paid, err := b.paidDays(ctx, me.ID, in.ID)
			if err != nil {
				return OwnTrip{}, err
			}
			return b.ownTrip(t, t.Count(paid), in.Note, b.lang(ctx)), nil
		})
	type account struct {
		IBAN string `json:"iban"`
	}
	op.Add(b.R, op.Op{Name: "setMyAccount", Kind: op.Reach, Title: text("Eigenes Konto angegeben", "Gave their own account"), Does: text("Eigenes Konto angeben", "Give your own account"),
		About: "Sets the bank account the person gets their money back on. Only when they themselves say the number."},
		edit(b, func(ctx context.Context, in account) (account, error) {
			iban, err := pay.IBAN(in.IBAN)
			if err != nil {
				return account{}, badIBAN(err)
			}
			return account{iban}, b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				me, err := b.self(ctx, true)
				if err != nil {
					return err
				}
				store.Note(ctx, ref("partner", me.ID), me.Name)
				if err := b.DB.Update(ctx, "partner", me.ID, store.Set{"ibans": union([]string{iban}, me.IBANs)}); err != nil {
					return err
				}
				return b.dueAnew(ctx)
			})
		}), op.Card(func(_ context.Context, in account) (string, string) {
			iban, err := pay.IBAN(in.IBAN)
			if err != nil {
				return "", ""
			}
			return text("Soll dein Geld auf dieses Konto? "+spaced(iban), "Should your money go to this account? "+spaced(iban)).Both(), ""
		}))
}

func whoPaid() error {
	return fault.Bad("Wer hat das bezahlt? | Davon hängt ab, ob du Geld zurückbekommst. | Wähl aus: du selbst, die Firma, oder noch niemand.", "Who paid this? | Whether you get money back depends on it. | Pick one: you yourself, the company, or nobody yet.")
}

// handTyped enters a receipt there is no file for.
func (b *Books) handTyped(ctx context.Context, s Said) (Own, error) {
	switch {
	case s.Gross <= 0:
		return Own{}, fault.Bad("Wie viel hast du bezahlt? | Der Betrag fehlt noch. | Trag ihn ein, oder gib ein Foto vom Beleg ab.", "How much did you pay? | The sum is still missing. | Enter it, or hand in a photo of the receipt.")
	case s.Date.IsZero():
		return Own{}, fault.Bad("Wann war das? | Der Tag fehlt noch. | Trag ihn ein.", "When was that? | The day is still missing. | Enter it.")
	case strings.TrimSpace(s.Text) == "":
		return Own{}, fault.Bad("Wofür war das? | Ohne Beleg muss dabeistehen, wofür das Geld war. | Schreib es in ein paar Worten dazu.", "What was it for? | Without a receipt it has to say what the money was for. | Add it in a few words.")
	}
	id := int64(0)
	err := b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		me, err := b.self(ctx, true)
		if err != nil {
			return err
		}
		if id, err = b.DB.Insert(ctx, "expense", store.Set{"state": fine, "doc": "{}", "source": "staff", "read_by": byStaff, "giver": who.From(ctx).Sub, "how": "person", "person": me.ID, "at": b.stamp()}); err != nil {
			return err
		}
		e, err := b.expense(ctx, id)
		if err != nil {
			return err
		}
		e.Doc.NoReceipt = true
		return b.sayOwn(ctx, me, e, s)
	})
	if err != nil {
		return Own{}, err
	}
	return b.own(ctx, id)
}

// ownSlip writes the paper for what somebody paid without getting one: what it was, when, how much, for
// whom, and that there was no receipt. The tax office takes it for the cost, not for the tax in it.
func (b *Books) ownSlip(ctx context.Context, e *Expense) error {
	c, err := b.company(ctx)
	if err != nil {
		return err
	}
	d := e.Doc.Printed()
	payer, by := "", who.From(ctx).Name
	if e.Person != 0 {
		p, err := b.partner(ctx, e.Person)
		if err != nil {
			return err
		}
		payer = p.Name
	}
	total := paper.Field{Label: "Bezahlt", Value: d.Gross.Text("de", coin(d.Currency))}
	if payer != "" {
		total.Label = "Ausgelegt"
	}
	s := paper.Slip{Name: "Eigenbeleg " + itoa(int(e.ID)), Seller: c.Seller, Who: filled(payer), Day: b.Today(), Total: total,
		Facts: []paper.Field{{Label: "Tag", Value: d.Date.Text("de")}}, Lines: []paper.SlipLine{{Title: d.Text, Text: d.Supplier.Name, Is: total.Value}},
		Notes: []string{"Für diese Ausgabe gab es keinen Beleg. Die Umsatzsteuer darin wird nicht als Vorsteuer abgezogen."}}
	if by != "" {
		s.Notes = append(s.Notes, "Eingetragen von "+by+" am "+b.Today().Text("de")+".")
	}
	raw, err := s.PDF(b.look(ctx, c))
	if err != nil {
		return err
	}
	if err := b.slipFile(ctx, e, s.Name, raw); err != nil {
		return err
	}
	return b.DB.Update(ctx, "expense", e.ID, store.Set{"file": e.File, "sha": e.SHA})
}

// said is what stands on a receipt, in the words of the one who handed it in.
func (e Expense) said() Said {
	d := e.Doc.Printed()
	s := Said{Gross: d.Gross, Date: d.Date, Shop: d.Supplier.Name, Text: d.Text, Note: e.Note, Paid: "company"}
	switch e.How {
	case "person":
		s.Paid = "me"
	case "transfer":
		s.Paid = "nobody"
	}
	if d.Abroad() {
		s.Currency = d.Currency
	}
	if d.Meal != nil {
		s.Occasion, s.Guests = d.Meal.Occasion, d.Meal.Guests
	}
	return s
}

// sayOwn takes over what somebody says about a receipt of theirs. What else stands on it stays.
func (b *Books) sayOwn(ctx context.Context, me Partner, e Expense, s Said) error {
	how, ok := paidHows[s.Paid]
	if !ok {
		return whoPaid()
	}
	if err := badCoin(s.Currency); err != nil {
		return err
	}
	in := e.info()
	if s.Gross.Abs() != in.Gross || coin(s.Currency) != coin(in.Currency) {
		if len(in.Splits) > 0 {
			in.Category, in.Tax = Category(in.Splits[0].Category), in.Splits[0].Tax
		}
		in.Splits, in.Euros, in.Rate = nil, 0, 0
	}
	if s.Shop = strings.TrimSpace(s.Shop); s.Shop != in.Supplier.Name {
		in.Supplier = sales.Party{Name: s.Shop}
	}
	in.Gross, in.Currency, in.Date, in.Text, in.Note, in.Occasion, in.Guests = s.Gross.Abs(), s.Currency, s.Date, strings.TrimSpace(s.Text), strings.TrimSpace(s.Note), s.Occasion, s.Guests
	if in.How == how {
		return b.said(ctx, e, in) // paid by card or in cash: the company knows which
	}
	if in.How, in.Person = how, 0; how == "person" {
		in.Person = me.ID
	}
	return b.said(ctx, e, in)
}

// ownFree is a receipt of the person in ctx that nobody has dealt with yet.
func (b *Books) ownFree(ctx context.Context, id int64) (Expense, error) {
	e, err := b.ownExpense(ctx, id)
	if err != nil {
		return e, err
	}
	free, err := b.untouched(ctx, e)
	if err == nil && !free {
		err = fault.New(409, "dealt-with", "Das lässt sich nicht mehr ändern. | Der Beleg ist schon geprüft, oder das Geld ist unterwegs. | Sag denen Bescheid, die die Bücher führen, sie ändern es für dich.",
			"This can no longer be changed. | The receipt was checked already, or the money is on its way. | Tell those who keep the books, they change it for you.")
	}
	return e, err
}

func (b *Books) ownExpense(ctx context.Context, id int64) (Expense, error) {
	me, err := b.self(ctx, false)
	if err != nil {
		return Expense{}, err
	}
	l, err := store.All[Expense](ctx, b.DB, expenseCols+`WHERE id=?1 AND `+ownWhere, id, who.From(ctx).Sub, me.ID)
	if err == nil && len(l) == 0 {
		return Expense{}, fault.Missing("Diesen Beleg", "This receipt")
	}
	if err != nil {
		return Expense{}, err
	}
	return l[0], nil
}

// ownWhere are what somebody handed in, and what others entered for them; ?2 is their sign-in, ?3 their contact.
const ownWhere = `(giver=?2 OR ?3<>0 AND person=?3 AND state<>'gone')`

// untouched says whether nothing has happened with it yet: nobody said that it is right, no money moved, nothing
// was handed over.
func (b *Books) untouched(ctx context.Context, e Expense) (bool, error) {
	if e.Handed != "" || e.Paid != 0 || e.State == gone || e.Giver != who.From(ctx).Sub || slices.ContainsFunc(e.Findings, func(f Finding) bool { return f.Fine }) {
		return false, nil
	}
	busy, err := store.One[bool](ctx, b.DB, `SELECT EXISTS (SELECT 1 FROM transfer WHERE expense=?1 AND state IN ('ready','sent')) OR EXISTS (SELECT 1 FROM expense WHERE id=?1 AND billed IS NOT NULL)`, e.ID)
	return !busy, err
}

func (b *Books) own(ctx context.Context, id int64) (Own, error) {
	e, err := b.ownExpense(ctx, id)
	if err != nil {
		return Own{}, err
	}
	l, err := b.payables(ctx, id)
	if err != nil {
		return Own{}, err
	}
	return b.ownView(ctx, e, l)
}

// ownView says how a receipt stands, without what a keeper noticed about it: that may be about others.
func (b *Books) ownView(ctx context.Context, e Expense, due []Payable) (Own, error) {
	lang := b.lang(ctx)
	o := Own{ID: e.ID, Said: e.said(), Pages: e.Pages, File: e.File, NoReceipt: e.Doc.NoReceipt, At: e.At}
	if o.Pages == nil {
		o.Pages = []int64{}
	}
	if e.Doc.Abroad() {
		o.Euros = e.Gross
	}
	var err error
	if o.Free, err = b.untouched(ctx, e); err != nil {
		return o, err
	}
	if e.Doc.Trip != nil {
		t := b.ownTrip(*e.Doc.Trip, *e.Doc.Money, e.Note, lang)
		o.Trip, o.Shop = &t, "" // on a trip that is themselves
	}
	var says words.T
	asks := e.asksOwner()
	switch {
	case e.State == gone:
		o.State, says = "refused", text("Den nehmen wir nicht in die Bücher. Frag nach, wenn du das anders siehst.", "This one does not go into the books. Ask if you see that differently.")
	case e.State == reading, e.waits(""):
		o.State, says = "reading", text("Ich lese ihn gerade.", "I am reading it.")
		if e.waits("") {
			says = text("Ich lese ihn, sobald das KI-Modell wieder antwortet.", "I read it as soon as the AI model answers again.")
		}
	case e.State == look && o.Free && len(asks) > 0:
		o.State, o.Asks, says = "ask", asks, text("Hier fehlt noch etwas, das nur du weißt.", "Something is missing here that only you know.")
		if e.ReadBy == "" {
			says = text("Das konnte ich nicht lesen. Trag kurz ein, was darauf steht.", "I could not read this. Please enter what it says.")
		}
	case e.State == look:
		o.State, says = "check", text("Das sieht sich noch jemand an, der die Bücher führt.", "Someone who keeps the books looks at this first.")
	case len(asks) > 0 && e.Giver == who.From(ctx).Sub && e.Handed == "": // the money does not wait for it
		o.State, o.Asks, says = "ask", asks, text("Wer war bei dem Essen dabei, und worum ging es? Ohne das erkennt das Finanzamt es nicht an.", "Who was at the meal, and what was it about? Without that the tax office does not accept it.")
	case e.How != "person":
		o.State, says = "done", text("Ist in den Büchern.", "It is in the books.")
	case e.Paid >= e.Gross:
		o.State, says = "back", text("Hast du zurückbekommen.", "You got it back.")
		day, err := store.One[string](ctx, b.DB, `SELECT coalesce(max(day),'') FROM payment WHERE expense=?`, e.ID)
		if err != nil {
			return o, err
		}
		if d, err := sales.ParseDay(day); err == nil && !d.IsZero() {
			says = text("Hast du am "+d.Text("de")+" zurückbekommen.", "You got it back on "+d.Text("en")+".")
		}
	default:
		o.State, says = "open", text("Bekommst du mit der nächsten Überweisung zurück.", "Comes back to you with the next transfer.")
		if i := slices.IndexFunc(due, func(p Payable) bool { return p.Ref == ref("expense", e.ID) }); i >= 0 {
			if due[i].Ready != "" {
				o.State, says = "sent", text("Die Überweisung ist vorbereitet.", "The transfer is prepared.")
			} else if due[i].IBAN == "" {
				says = text("Sag mir dein Konto, dann kommt das Geld.", "Tell me your account, then the money comes.")
			}
		}
	}
	o.Says = says.In(lang)
	return o, nil
}

// askGiver says whether the one who handed a paper in is asked about it before anybody else, and notes since when.
func (b *Books) askGiver(ctx context.Context, e Expense) (bool, error) {
	asked := ""
	if e.State == look && e.Giver != "" && !e.waits("") && len(e.asksOwner()) > 0 && store.Parse(e.At).After(b.Now().Add(-giverFirst)) {
		asked = cmp.Or(e.Asked, b.stamp())
	}
	if asked == e.Asked {
		return asked != "", nil
	}
	return asked != "", b.DB.Update(ctx, "expense", e.ID, store.Set{"asked": asked})
}

// askInstead turns to those who keep the books with what a colleague was asked for and did not say.
func (b *Books) askInstead(ctx context.Context) error {
	l, err := b.someExpenses(ctx, `asked<>'' AND state='look'`)
	if err != nil {
		return err
	}
	for _, e := range l {
		if e.ReadBy != "" {
			err = b.askAbout(ctx, e)
		} else {
			err = b.askUnread(ctx, e)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (b *Books) askUnread(ctx context.Context, e Expense) error {
	if asked, err := b.askGiver(ctx, e); err != nil || asked {
		return err
	}
	why := text("Ich konnte Betrag oder Datum nicht erkennen.", "I could not make out the sum or the date.")
	if len(e.Findings) > 0 && e.Findings[0].Seen != "" {
		why = words.T{De: words.Read(e.Findings[0].Seen, "de"), En: words.Read(e.Findings[0].Seen, "en")}
	}
	return b.askWhatItSays(ctx, e, why)
}

// asksOwner is what only the one who handed it in can say about a paper that waits.
func (e Expense) asksOwner() []string {
	var out []string
	add := func(l ...string) {
		for _, x := range l {
			if !slices.Contains(out, x) {
				out = append(out, x)
			}
		}
	}
	if e.ReadBy == "" || e.Doc.Gross == 0 && e.Doc.Foreign == nil {
		add("gross")
	}
	if e.Doc.Date.IsZero() {
		add("date")
	}
	for _, f := range e.Findings {
		switch {
		case f.Fine || f.Code != expense.NoOccasion:
		case f.Seen == "occasion" || f.Seen == "guests":
			add(f.Seen)
		default:
			add("occasion", "guests")
		}
	}
	return out
}

func (b *Books) ownTrip(t trip.Trip, s trip.Sums, note, lang string) OwnTrip {
	v := b.tripView(TripInfo{Trip: t}, s, lang)
	return OwnTrip{MyTrip: MyTrip{t, note}, Lines: v.Lines, Total: v.Total}
}

func (b *Books) mine(ctx context.Context) (Mine, error) {
	out := Mine{Receipts: []Own{}, Keepers: []string{}}
	me, err := b.self(ctx, false)
	if err != nil {
		return out, err
	}
	if len(me.IBANs) > 0 {
		out.IBAN = me.IBANs[0]
	}
	l, err := store.All[Expense](ctx, b.DB, expenseCols+`WHERE id>?1 AND `+ownWhere+` ORDER BY at DESC, id DESC LIMIT 200`, 0, who.From(ctx).Sub, me.ID)
	if err != nil {
		return out, err
	}
	due, err := b.payables(ctx, 0)
	if err != nil {
		return out, err
	}
	for _, e := range l {
		x, err := b.ownView(ctx, e, due)
		if err != nil {
			return out, err
		}
		switch {
		case e.How != "person":
		case e.State == fine:
			out.Back += e.Gross - e.Paid
		case e.State == look:
			out.Checking += e.Gross - e.Paid
		}
		out.Receipts = append(out.Receipts, x)
	}
	who, err := b.keepers(ctx)
	for _, k := range who {
		if k.Keeps && k.Name != "" {
			out.Keepers = append(out.Keepers, k.Name)
		}
	}
	return out, err
}

// ownWaiting is what waits for who does not keep the books: what only they know about a receipt, and where
// their money should go.
func (b *Books) ownWaiting(ctx context.Context) ([]app.Waiting, error) {
	m, err := b.mine(ctx)
	if err != nil {
		return nil, err
	}
	var out []app.Waiting
	lang := b.lang(ctx)
	for _, x := range m.Receipts {
		if x.State == "ask" {
			name := x.Shop
			if name == "" {
				name = text("vom ", "of ").In(lang) + store.Parse(x.At).In(b.Config.Zone).Format("02.01.")
			}
			out = append(out, app.Waiting{Ref: ref("expense", x.ID), Title: text("Bei deinem Beleg fehlt noch etwas: "+name, "Something is missing on your receipt: "+name).In(lang), Why: x.Says, At: x.At})
		}
	}
	if m.Back > 0 && m.IBAN == "" {
		out = append(out, app.Waiting{Ref: "mine/account", Title: text("Wohin sollen "+m.Back.Text("de", "EUR")+"?", "Where should "+m.Back.Text("en", "EUR")+" go?").In(lang),
			Why: text("Du bekommst Geld zurück, und ich kenne dein Konto noch nicht.", "Money comes back to you, and I do not know your account yet.").In(lang), At: m.Receipts[0].At})
	}
	return out, nil
}

// LookPrompt tells the agent who it is for somebody who may look at the books and change nothing.
const LookPrompt = `You help somebody who may look at everything in the books of this company and change nothing, such as its tax advisor: invoices, bills, the account, the months.

- Answer what they want to know from the operations you have: getMonth and getYear for a month or a year, getVat for the VAT, listDocuments and listExpenses for papers, listEntries for the account, search for anything by a few words. Link the paper you speak of.
- Sums come from the operations, never from your head.
- Anything that would change something: say kindly that only those who keep the books do that, and name them (listKeepers).`

// StaffPrompt tells the agent who it is for somebody who does not keep the books.
const StaffPrompt = `You help the people at this company with what they paid for it: they hand in receipts and trips and get their money back. The one you talk to does not keep the books. You see only their own receipts and trips, and that is right so.

How you work:
- A photo or PDF they give you is a receipt: hand it in at once (handIn) and say in one sentence that you did. What is on it gets read by itself. They paid it themselves unless they say otherwise.
- No receipt, such as a parking meter: the sum, the day and what it was for are enough.
- They drove for the company in their own car, or were away for more than eight hours: saveMyTrip works out what comes back. For one day ask for the hours once.
- listMine says how each one stands and what comes back. Something is missing (asks): ask them for exactly that, then changeMine. Never make up a sum, a day, an occasion or guests.
- Sums come from the operations, never from your head.
- The account their money goes to is set only with a number they give you themselves (setMyAccount).
- Anything about customers, invoices, other people's receipts or the company's money: say kindly that those who keep the books do that, and name them (keepers of listMine).`
