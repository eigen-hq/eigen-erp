package books

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// The price list writes itself: what stood on a paper that went out is what the company takes for it.
// Someone can set a price, and from then on that one counts.

// Price is something the company sells and what it takes for it.
type Price struct {
	Title string       `json:"title"`
	Text  string       `json:"text,omitempty" jsonschema:"the description under it"`
	Unit  string       `json:"unit" jsonschema:"as in the lines of a paper"`
	Price amount.Cents `json:"price" jsonschema:"for one, without tax, in euros"`
	Vat   vat.Key      `json:"vat,omitempty" jsonschema:"only when it is not what most sales have"`
	Set   bool         `json:"set,omitempty" jsonschema:"someone set it; otherwise it is what stood on the last paper"`
	Times int          `json:"times,omitempty" jsonschema:"on how many papers it stood in the last three years"`
	Last  string       `json:"last,omitempty" jsonschema:"the day of the last one"`
	For   string       `json:"for,omitempty" jsonschema:"and who got it"`
	// Theirs is for the customer asked about. A price set after that holds for them too.
	Theirs   amount.Cents `json:"theirs,omitempty" jsonschema:"what the customer asked about got it for the last time, when that is another price"`
	TheirsOn string       `json:"theirsOn,omitempty" jsonschema:"when they last got it"`
}

// once is a job of its own that stood on one paper: worth finding again, but no price of the house.
func (p Price) once() bool { return !p.Set && p.Times < 2 }

// PriceInfo is what people say about a price.
type PriceInfo struct {
	Title string       `json:"title"`
	Text  string       `json:"text,omitempty" jsonschema:"the description under it"`
	Unit  string       `json:"unit,omitempty" jsonschema:"piece, hour, day, month, year, flat (a flat rate), km, m, m2, m3, kg, l, kwh or person; piece when left out"`
	Price amount.Cents `json:"price" jsonschema:"for one, without tax, in euros"`
	Vat   vat.Key      `json:"vat,omitempty" jsonschema:"19, 7 or exempt, only when it is not what most sales have"`
}

// priceVats are the taxes that hang on what is sold; the others follow from who buys it.
var priceVats = []vat.Key{vat.Full, vat.Reduced, vat.Exempt}

// Raised is a price before and after.
type Raised struct {
	Title string       `json:"title"`
	Unit  string       `json:"unit"`
	Was   amount.Cents `json:"was"`
	Price amount.Cents `json:"price"`
}

// priceName is what two prices have in common that are the same thing.
func priceName(title, unit string) string {
	return strings.ToLower(strings.Join(strings.Fields(title), " ")) + "\n" + sales.UnitOf(unit).Key
}

// prices is the whole list. With a customer it also knows what they got things for.
func (b *Books) prices(ctx context.Context, partner int64) ([]Price, error) {
	c, err := b.company(ctx)
	if err != nil {
		return nil, err
	}
	type line struct {
		ID      int64      `json:"id"`
		Partner int64      `json:"partner"`
		Name    string     `json:"name"`
		Day     string     `json:"day"`
		At      string     `json:"at"`
		Line    sales.Line `json:"line" db:"line,json"`
	}
	// Hours of a project and what was bought for it have their prices elsewhere; a part of a job has none.
	lines, err := store.All[line](ctx, b.DB, `SELECT d.id, d.partner, coalesce(p.name,'') AS name, d.day, d.issued_at AS at, l.value AS line
		FROM document d JOIN json_each(d.doc,'$.lines') l LEFT JOIN partner p ON p.id=d.partner
		WHERE d.kind<>'cancellation' AND d.brought=0 AND d.issued_at<>'' AND d.state<>'cancelled' AND d.step<>'part' AND d.day>=? AND NOT EXISTS (SELECT 1 FROM worked w WHERE w.document=d.id)
		ORDER BY d.day DESC, d.id DESC, l.key`, b.Today().Plus(-3*365).String())
	if err != nil {
		return nil, err
	}
	set, err := store.All[struct {
		PriceInfo
		Off bool   `json:"off"`
		At  string `json:"at"`
	}](ctx, b.DB, `SELECT title, text, unit, price, vat, off, at FROM price`)
	if err != nil {
		return nil, err
	}
	by, off, since := map[string]*Price{}, map[string]bool{}, map[string]string{}
	for _, s := range set {
		if n := priceName(s.Title, s.Unit); s.Off {
			off[n] = true
		} else {
			by[n] = &Price{Title: s.Title, Text: s.Text, Unit: s.Unit, Price: s.Price, Vat: s.Vat, Set: true}
			since[n] = s.At
		}
	}
	counted := map[string]int64{}
	for _, x := range lines {
		l := x.Line
		n := priceName(l.Title, l.Unit)
		if l.Title == "" || l.Price <= 0 || l.Bill != 0 || off[n] {
			continue
		}
		p := by[n]
		if p == nil {
			p = &Price{Title: l.Title, Text: l.Text, Unit: sales.UnitOf(l.Unit).Key, Price: l.Price}
			if slices.Contains(priceVats, l.Vat) && l.Vat != cmp.Or(c.Tax.Usual, vat.Full) {
				p.Vat = l.Vat
			}
			by[n] = p
		}
		if p.Last == "" {
			p.Last, p.For = x.Day, x.Name
		}
		if counted[n] != x.ID { // twice on one paper is still one paper
			counted[n] = x.ID
			p.Times++
		}
		if partner != 0 && x.Partner == partner && p.TheirsOn == "" && x.At > since[n] {
			p.TheirsOn = x.Day
			if l.Price != p.Price {
				p.Theirs = l.Price
			}
		}
	}
	// Where the rule has another tax for this sale, such as none to a company abroad, it holds for things that have
	// a tax of their own too.
	_, to, err := b.sides(ctx, partner)
	if err != nil {
		return nil, err
	}
	then := b.forSale(c, sales.Doc{Kind: sales.Invoice})
	out := make([]Price, 0, len(by))
	for _, p := range by {
		if p.Vat != "" && b.auto(then, to, sales.Line{Unit: p.Unit}) != cmp.Or(c.Tax.Usual, vat.Full) {
			p.Vat = ""
		}
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b Price) int {
		return cmp.Or(cmp.Compare(b.Times, a.Times), cmp.Compare(b.Last, a.Last), cmp.Compare(a.Title, b.Title), cmp.Compare(a.Unit, b.Unit))
	})
	return out, nil
}

// has says whether every word of a search is in it.
func (p Price) has(text string) bool {
	return finds(text, p.Price, p.Title, p.Text)
}

// priced gives lines without a price the one the company takes, and what else is known of it.
func (b *Books) priced(ctx context.Context, in Draft, lines []sales.Line) error {
	if !slices.ContainsFunc(lines, func(l sales.Line) bool { return l.Price == 0 && l.Title != "" }) {
		return nil
	}
	partner := in.Partner
	if partner == 0 && in.Customer.Name != "" {
		p, _, err := b.sameOrNew(ctx, PartnerInfo{Party: in.Customer})
		if err != nil {
			return err
		}
		partner = p.ID
	}
	list, err := b.prices(ctx, partner)
	if err != nil {
		return err
	}
	for i := range lines {
		l := &lines[i]
		if l.Price != 0 || l.Title == "" {
			continue
		}
		for _, p := range list {
			if priceName(p.Title, p.Unit) != priceName(l.Title, cmp.Or(l.Unit, p.Unit)) {
				continue
			}
			l.Unit, l.Price, l.Text = p.Unit, cmp.Or(p.Theirs, p.Price), cmp.Or(l.Text, p.Text)
			if l.Vat == "" {
				l.Vat = p.Vat
			}
			break
		}
	}
	return nil
}

// units brings how lines are counted into our words for it: h, Std. and hours are the same.
func units(lines []sales.Line) error {
	for i := range lines {
		u, err := unit(lines[i].Unit)
		if err != nil {
			return err
		}
		lines[i].Unit = u
	}
	return nil
}

func unit(said string) (string, error) {
	if strings.TrimSpace(said) == "" {
		return "", nil
	}
	u, ok := sales.FindUnit(said)
	if ok {
		return u.Key, nil
	}
	var de, en []string
	for _, u := range sales.Units {
		de, en = append(de, u.One["de"]), append(en, u.One["en"])
	}
	return "", fault.New(400, "unknown-unit",
		"In „"+said+"“ kann ich nicht zählen. | Eine E-Rechnung kennt nur feste Einheiten: "+strings.Join(de, ", ")+". | Nimm eine davon. Passt keine, nimm Stück und schreib „"+said+"“ in den Text der Zeile.",
		"I cannot count in \""+said+"\". | An e-invoice knows fixed units only: "+strings.Join(en, ", ")+". | Take one of them. If none fits, take piece and write \""+said+"\" into the text of the line.")
}

func (b *Books) setPrice(ctx context.Context, p PriceInfo, off bool) error {
	p.Title, p.Text = strings.TrimSpace(p.Title), strings.TrimSpace(p.Text)
	var err error
	if p.Unit, err = unit(p.Unit); err != nil {
		return err
	}
	if p.Unit = sales.UnitOf(p.Unit).Key; !slices.Contains(priceVats, p.Vat) {
		p.Vat = ""
	}
	if p.Title == "" || p.Price <= 0 && !off {
		return fault.Bad("Was kostet was? | Zu einem Preis gehören ein Name und ein Betrag über null. | Ergänze, was fehlt.", "What costs how much? | A price needs a name and a sum above zero. | Add what is missing.")
	}
	name := priceName(p.Title, p.Unit)
	id, err := store.One[int64](ctx, b.DB, `SELECT coalesce(max(id),0) FROM price WHERE name=?`, name)
	if err != nil {
		return err
	}
	s := store.Set{"name": name, "title": p.Title, "text": p.Text, "unit": p.Unit, "price": p.Price, "vat": p.Vat, "off": off, "at": b.stamp()}
	if id == 0 {
		_, err = b.DB.Insert(ctx, "price", s)
		return err
	}
	return b.DB.Update(ctx, "price", id, s)
}

// someOf names the first few of many things.
func someOf(names []string) words.T {
	if len(names) <= 4 {
		l := strings.Join(names, ", ")
		return text(l, l)
	}
	l, more := strings.Join(names[:3], ", "), itoa(len(names)-3)
	return text(l+" und "+more+" weitere", l+" and "+more+" more")
}

func (b *Books) priceOps() {
	type list struct {
		Prices []Price `json:"prices" jsonschema:"the most used first"`
	}
	op.Add(b.R, op.Op{Name: "listPrices", Kind: op.Read, Title: text("Preise ansehen", "See prices"),
		About: "What the company sells and what it takes for it. The list writes itself from the quotes and invoices that went out; a price someone set counts more. Look here before you write a line, and never make a price up. Name the customer to see what they got something for the last time."},
		func(ctx context.Context, in struct {
			Text    string `json:"text,omitempty" jsonschema:"words in the name or the description"`
			Partner int64  `json:"partner,omitempty" jsonschema:"the customer, by number"`
		}) (list, error) {
			l, err := b.prices(ctx, in.Partner)
			if err != nil {
				return list{}, err
			}
			l = slices.DeleteFunc(l, func(p Price) bool { return !p.has(in.Text) })
			return list{l[:min(len(l), 500)]}, nil
		})
	op.Add(b.R, op.Op{Name: "savePrices", Kind: op.Write, Rare: true, Title: text("Preise geändert", "Changed prices"), Does: text("Preise ändern", "Change prices"),
		About: "Sets what the company takes for something from now on: one price or a whole price list at once. The same name and unit replaces the price there is. Papers that are out and contracts stay as they are."},
		edit(b, func(ctx context.Context, in struct {
			Prices []PriceInfo `json:"prices"`
		}) (list, error) {
			names := make([]string, len(in.Prices))
			for i, p := range in.Prices {
				names[i] = strings.TrimSpace(p.Title)
			}
			store.Note(ctx, "", someOf(names).Both())
			err := b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				for _, p := range in.Prices {
					if err := b.setPrice(ctx, p, false); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				return list{}, err
			}
			l, err := b.prices(ctx, 0)
			return list{l}, err
		}))
	op.Add(b.R, op.Op{Name: "dropPrice", Kind: op.Write, Rare: true, Title: text("Von der Preisliste genommen", "Took off the price list"), Does: text("Von der Preisliste nehmen", "Take off the price list"),
		About: "Takes something off the price list, so it is not suggested any more. Setting its price brings it back."},
		edit(b, func(ctx context.Context, in struct {
			Title string `json:"title"`
			Unit  string `json:"unit"`
		}) (list, error) {
			store.Note(ctx, "", strings.TrimSpace(in.Title))
			if err := b.setPrice(ctx, PriceInfo{Title: in.Title, Unit: in.Unit}, true); err != nil {
				return list{}, err
			}
			l, err := b.prices(ctx, 0)
			return list{l}, err
		}))
	type raised struct {
		Prices []Raised `json:"prices" jsonschema:"each before and after"`
		Once   int      `json:"once,omitempty" jsonschema:"how many prices stay as they were because they stood on one paper only: say so"`
	}
	op.Add(b.R, op.Op{Name: "raisePrices", Kind: op.Write, Rare: true, Title: text("Preise angepasst", "Adjusted the prices"), Does: text("Preise anpassen", "Adjust the prices"),
		About: "Raises or lowers all prices of the list by so many per cent, or only those with certain words. What stood on one paper only stays as it was unless once is set, and so do papers that are out and contracts. The price of an hour is with the company's terms (updateCompany). Use look first to see what would come out."},
		edit(b, func(ctx context.Context, in struct {
			Percent amount.Rate  `json:"percent" jsonschema:"3 is three per cent more, -5 five per cent less"`
			To      amount.Cents `json:"to,omitempty" jsonschema:"round to full steps of this, such as 0.5, 1 or 5 euros; left out: to the cent"`
			Text    string       `json:"text,omitempty" jsonschema:"only those with these words"`
			Once    bool         `json:"once,omitempty" jsonschema:"also those that stood on one paper only; from then on they are prices of the house"`
			Look    bool         `json:"look,omitempty" jsonschema:"only show what would come out, change nothing"`
		}) (raised, error) {
			if in.Percent == 0 || in.Percent <= -10000 || in.Percent > 100000 {
				return raised{}, fault.Bad("Um wie viel sollen sich die Preise ändern? | Mit dieser Zahl geht es nicht. | Nenn zum Beispiel 3 für drei Prozent mehr.", "By how much should the prices change? | It does not work with this number. | Say 3, for example, for three per cent more.")
			}
			l, err := b.prices(ctx, 0)
			if err != nil {
				return raised{}, err
			}
			out := raised{Prices: []Raised{}}
			if !in.Look {
				sign := ""
				if in.Percent > 0 {
					sign = "+"
				}
				by := func(lang, percent string) string {
					return strings.TrimSpace(sign + amount.Group(in.Percent.Decimal(), lang) + percent + " " + in.Text)
				}
				store.Note(ctx, "", text(by("de", " %"), by("en", "%")).Both())
			}
			err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
				for _, p := range l {
					if !p.has(in.Text) {
						continue
					}
					if p.once() && !in.Once {
						out.Once++
						continue
					}
					now := p.Price + p.Price.Percent(in.Percent)
					if in.To > 1 {
						if r := amount.Cents(amount.MulDiv(int64(now), 1, int64(in.To))) * in.To; r > 0 {
							now = r
						}
					}
					if now = max(now, 1); now == p.Price {
						continue
					}
					out.Prices = append(out.Prices, Raised{p.Title, p.Unit, p.Price, now})
					if in.Look {
						continue
					}
					if err := b.setPrice(ctx, PriceInfo{Title: p.Title, Text: p.Text, Unit: p.Unit, Price: now, Vat: p.Vat}, false); err != nil {
						return err
					}
				}
				return nil
			})
			return out, err
		}))
}
