package books

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	forms "github.com/eigen-hq/eigen-kit/form"
	"github.com/eigen-hq/eigen-kit/store"
)

// The forms people fill in by hand take a sentence and fill themselves (kit/form). What a rule can read it
// reads while somebody types; the model gets what is left. In a form about something that is there already,
// only what is surely meant goes in: a guess would write over what is right. A form that stands filled in
// anyway, such as the one for a payment, has none: a sentence would be more work than the press.

func (b *Books) formOps() {
	b.Fills(
		forms.Form{Name: "customer", About: "A new customer: a company or a single person, with what an invoice needs.", Fields: []forms.Field{
			{Name: "name", About: "the company's name, or the person's where there is no company"},
			{Name: "contact", About: "who one talks to at the company: first and last name. Left out where the customer is a person"},
			{Name: "street", About: "street and number"},
			{Name: "city", About: "their town, without the postcode"},
			{Name: "days", About: "within how many days they pay: the number alone", As: asDays},
			{Name: "note", About: "what else they said that is worth knowing about this customer and that no other field takes, such as a discount, an hourly rate or when to call. Left out where there is nothing", Else: true},
		}, Rules: b.keeping(readCustomer)},
		forms.Form{Name: "project", About: "A piece of work for a customer or for ourselves: for whom, how it is billed, what was planned.", Fields: []forms.Field{
			{Name: "name", About: "what the work is, two to five words, without customer, price and day"},
			{Name: "who", About: "the customer's name"},
			{Name: "about", About: "what is to be done, when they said more than the name. Not what another field has", Else: true},
		}, Rules: b.keeping(b.readProject), Rest: b.wholeName},
		forms.Form{Name: "contract", About: "Something a customer is billed for again and again.", Fields: []forms.Field{
			{Name: "title", About: "what is billed, as it should stand on the invoice, without customer, price and day"},
			{Name: "who", About: "the customer's name"},
		}, Rules: b.keeping(b.readContract), Rest: func(ctx context.Context, r *forms.Reading) error {
			return cmp.Or(restContract(ctx, r), b.wholeName(ctx, r))
		}},
		forms.Form{Name: "time", About: "Time somebody worked on a project.", Fields: []forms.Field{
			{Name: "note", About: "what was done, a few words, without the time, the day and the person"},
		}, Rules: b.keeping(b.readTime)},
		forms.Form{Name: "trip", About: "A drive or a trip somebody made for the company.", Fields: []forms.Field{
			{Name: "where", About: "the town they went to"},
			{Name: "purpose", About: "with whom and what for, a few words: Weber, a meeting"},
		}, Rules: b.readTrip},
	)
}

// keeping closes a form to who does not keep the books: its fields fill in from what stands there.
func (b *Books) keeping(f func(context.Context, *forms.Reading) error) func(context.Context, *forms.Reading) error {
	return func(ctx context.Context, r *forms.Reading) error {
		if !b.Keeps(ctx) {
			return b.keepersOnly(ctx)
		}
		return f(ctx, r)
	}
}

const (
	// A name begins large and goes on with more of the same: "Familie Kaya", "Brandt & Partner GmbH".
	aWord  = `(?:\p{Lu}[\p{L}\d.'’&-]*|\d+\p{Lu}[\p{L}]*)`
	aCalls = aWord + `(?:\s+(?:(?:&|\+|und|and|von|van|de|der|am|an der)\s+)?` + aWord + `)*`
)

var (
	forWhom  = regexp.MustCompile(`(?:^|\s)((?:[Ff]ür|[Bb]ei|[Ff]or|[Aa]t)\s+(?:(?:die|den|das|der|dem|the)\s+)?(` + aCalls + `(?:\s+family)?))`)
	toWhom   = regexp.MustCompile(`(?:^|\s)((?:[Ff]ür|[Bb]ei|[Aa]n|[Mm]it|[Vv]on|[Ff]or|[Aa]t|[Tt]o|[Ww]ith)\s+(?:(?:die|den|das|der|dem|the)\s+)?(` + aCalls + `))`)
	aFamily  = regexp.MustCompile(`(?:^|\s)((?:Familie|Firma|Frau|Herrn?)\s+` + aCalls + `)`)
	aStreet  = regexp.MustCompile(`((?:Am|Im|Zum|Zur|(?:An|Auf|In|Unter|Hinter) (?:der|den|dem))\s+\p{Lu}[\p{L}-]+\s+\d{1,4}\s?[a-z]?|\d{1,4},?\s+(?:rue|avenue|boulevard|place|quai|via)\s+(?:\p{L}+\s+){0,3}\p{L}+|\p{Lu}[\p{L}-]{2,}er\s+(?i:str(?:aße|asse|\.)|weg|platz|allee|gasse|ufer|damm|ring|chaussee|markt)\s*\d{1,4}\s?[a-z]?|\d{1,4}[a-z]?\s+(?:\p{Lu}\p{L}+\s+){1,3}(?:Street|St\.|Road|Rd\.?|Lane|Avenue|Ave\.?|Square|Way)|(?:(?:Am|An|Auf|Im|Zur|Zum|Unter|Hinter|Vor|St\.|(?:Alt|Neu|Groß|Klein|Hoh|Lang|Ober|Unter)e[rn]?)\s+(?:(?:der|den|dem)\s+)?(?:\p{Lu}[\p{L}-]+\s+)?)?[\p{L}.'-]*?(?i:str(?:aße|asse|\.)|weg|platz|allee|gasse|ufer|damm|ring|chaussee|hof|markt)\s*\d{1,4}\s?[a-z]?)(?:$|[\s,;])`)
	aTown    = regexp.MustCompile(`(?:D-|A-|CH-)?(\d{4,5})\s+(\p{Lu}[\p{L}.-]+(?:\s+(?:am|an der|im|bei|ob der)\s+\p{Lu}[\p{L}-]+|\s+\p{Lu}[\p{L}-]+)?)`)
	fromTown = regexp.MustCompile(`(?:^|\s)((?:in|aus|from)\s+((?:(?:Bad|Sankt|St\.|New|San|Den)\s+)?\p{Lu}[\p{L}-]+(?:\s+(?:am|an der|im|bei)\s+\p{Lu}[\p{L}-]+)?))`)
	vatSaid  = regexp.MustCompile(`(?:^|[^\p{L}\d])((?:(?i:ust-?id(?:nr\.?)?|umsatzsteuer-?id|vat(?: id)?)[\s:]*)?(DE\s?\d{3}\s?\d{3}\s?\d{3}|ATU\s?\d{8}|(?:BE|DK|ES|FI|FR|IT|LU|NL|PL|SE|CZ)\s?[A-Z0-9]{8,12}))(?:$|[^\p{L}\d])`)

	// What hangs on a piece once the sum and the day are out of it: "Wartung für", "ab".
	hangs = regexp.MustCompile(`(?i)^(?:(?:aufschlag|markup|on top|und|and|für|for|ein|eine|einen|a|an|the|(?:neue[rs]?\s+|new\s+)?(?:projekt|project|vertrag|contract):?|es geht um|it is about|insgesamt|zusammen|in total|netto|ohne steuer|net|zu|à|je|at|bis|am|im|ab|jeweils|mit|with|der|die|das|den|zahlt|bekommt|kriegt|möchte|will|braucht|soll(?:en)?|wird|werden|ist|sind|wir|ich|er|sie|es|jetzt|auch|immer|bitte|rechnen|nehmen|kalkulieren|machen?|macht|so|kostet|kosten|dauert|dauern|max\.?|maximal|we|they|should|please|make|costs|takes|pays|gets|wants|needs|is|are)(?:\s+|$))+|(?:(?:^|\s+)(?:und|and|für|for|zu|um|à|je|von|bis|am|im|ab|seit|by|at|until|on|of|zum|circa|ca\.?|etwa|rund|about|mit|with|insgesamt|zusammen|in total|netto|net|from|starting|jeweils|aufschlag|markup|on top|an|to|(?:be)?zahlen|(?:ab|be)rechnen|in rechnung(?: (?:ge)?stell\p{L}*)?|pay|be billed|billed|invoiced|kostet|dauert))+$`)

	byHour    = regexp.MustCompile(`(?i)(?:^|\s)(?:(?:pro|je|per|an|die|the|a)\s+(?:std\.?|stunde|hour)|/\s*(?:stunde|std\.?|hour|h)|nach (?:stunden|aufwand)|by the hour|stundensatz(?: von)?|hourly(?: rate)?(?: of)?)|/\s*(?:stunde|std\.?|hour|h)\b`)
	flatly    = regexp.MustCompile(`(?i)(?:zum |als |at a )?(?:festpreis|pauschal\p{L}*|fixed price|flat rate)(?: (?:von|of))?`)
	unpaid    = regexp.MustCompile(`(?i)(?:wird )?(?:nicht (?:abgerechnet|berechnet)|gar nicht berechnet|not billed)|für uns(?: selbst)?|for ourselves|(?:^|\s)intern(?:es|al)?(?:$|[\s,.])`)
	rated     = regexp.MustCompile(`(?i)(?:stundensatz|stundenlohn|hourly rate)(?:\s+(?:von|ist|of|is))?[:\s]+(\d{1,3}(?:[.,]\d{1,2})?)(?:$|[\s,;]|\.(?:\s|$))`)
	priceEach = regexp.MustCompile(`(?i)^[\s.]*(?:zu|à|a|x|×|\*|mal|at|@|times)\s*(?:je|jeweils|each)?\s*$|^[\s.]*(?:für\s+)?(?:je|jeweils)\s*$`)
	oneOf     = regexp.MustCompile(`(?i)(?:^|\s)(?:zu|à|je|at|jeweils)\s*(?:je|jeweils|each)?\s*$`)
	planned   = regexp.MustCompile(`(?i)(?:(?:geplant(?: sind)?|planned|rund|etwa|about|ca\.?)\s+)?(\d{1,4}(?:[.,]\d)?)\s*(?:stunden|std\.?|hours?|h)(?:\s+(?:geplant|planned))?(?:$|[\s,;.])`)
	kinds     = regexp.MustCompile(`(?:(?i:arbeiten|tätigkeiten|work|mit|with)[:\s]+)(\p{Lu}\p{L}+(?:\s*(?:,|und|and)\s*\p{Lu}\p{L}+)+)`)
	joined    = regexp.MustCompile(`\s*(?:,|\bund\b|\band\b)\s*`)
	sheeted   = regexp.MustCompile(`(?i)(?:mit |with (?:an? )?)?(?:stundennachweis|stundenzettel|timesheet)(\s+(?:mit|with)\s+(?:namen|names))?`)
	passed    = regexp.MustCompile(`(?i)(?:einkäufe|material|auslagen|purchases|expenses)\s+(?:werden |wird |are )?(?:weiter\p{L}*|extra|billed on|passed on)`)
	onTop     = regexp.MustCompile(`(?i)aufschlag|markup|on top`)

	halfYear    = regexp.MustCompile(`(?i)halbjährlich|alle (?:sechs|6) monate|(?:jedes |pro |je )?halbe[sn]? jahr|every six months|every half year|twice a year`)
	threeMonths = regexp.MustCompile(`(?i)alle (?:drei|3) monate|every (?:three|3) months`)
	upFront     = regexp.MustCompile(`(?i)im voraus|vorab|in advance|up front`)
	arrears     = regexp.MustCompile(`(?i)im nachhinein|nachträglich|rückwirkend|am ende|in arrears|afterwards`)
	begins      = regexp.MustCompile(`(?i)(?:^|[\s,;])((?:(?:das |zum )?(?:erste mal|ersten mal)|beginnt|startet|los geht es|starting|starts|beginning)?\s*(?:ab(?: dem)?|seit|von|from|am|on|zum|im|in)?\s*)$`)
	ends        = regexp.MustCompile(`(?i)(?:^|[\s,;])((?:(?:läuft|geht|gilt|befristet|runs|ends|endet|fertig|done|soll fertig sein)\s+)?(?:bis(?: zum)?|until|till|by|am|on)?\s*)$`)
	yearEnd     = regexp.MustCompile(`(?i)(?:läuft |runs )?(?:bis |until |till )(?:zum |the )?(?:ende|end of|jahresende)\s+(20\d\d)`)
	untils      = regexp.MustCompile(`(?i)bis|until|till|by|endet|ends|fertig|done`)

	forFree = regexp.MustCompile(`(?i)(?:auf |aus )?kulanz|kostenlos|gratis|umsonst|nicht (?:be|ab|ver)rechnen|unberechnet|free of charge|for free|as a favou?r|not billed|do not bill`)

	drove     = regexp.MustCompile(`(?i)(\d{1,4}(?:[.,]\d)?)\s*(?:km|kilometern?|kilometres?|kilometers?)(?:$|[^\p{L}])`)
	leftAt    = regexp.MustCompile(`(?i)(?:los|ab|weg|gestartet|left|start(?:ed)?)\s+(?:um|gegen|at)\s+([01]?\d|2[0-3])(?::([0-5]\d))?(?:\s*uhr)?`)
	backAt    = regexp.MustCompile(`(?i)(?:zurück|wieder da|daheim|zu hause|back|home)\s+(?:um|gegen|at)\s+([01]?\d|2[0-3])(?::([0-5]\d))?(?:\s*uhr)?`)
	bareTime  = regexp.MustCompile(`^\s*(\d{1,2})(?:[.,](\d{1,2})|:([0-5]\d))?\s*$`)
	thereBack = regexp.MustCompile(`(?i)km\s+(?:hin|there)\s+(?:und|and)\s+\d+`)
	oneWay    = regexp.MustCompile(`(?i)einfache?(?: strecke| fahrt)?|(?:je|pro) (?:strecke|weg|fahrt)|one way|each way`)
	ownCar    = regexp.MustCompile(`(?i)(?:mit |by |in |with )?(?:dem |meinem |unserem |my |the )?(?:eigene[nmrs]*\s+|privat\p{L}*\s+|own\s+)?(?:auto|wagen|pkw|car)(?:$|[^\p{L}])`)
	ownBike   = regexp.MustCompile(`(?i)(?:mit |by |on )?(?:dem |meinem |my |the )?(?:eigene[nmrs]*\s+|own\s+)?(?:motorrad|motorroller|roller|motorcycle|motorbike|scooter)`)
	noOwn     = regexp.MustCompile(`(?i)(?:mit |by |im |in )?(?:der |dem |einem |the |a )?(?:bahn|zug|ice|flugzeug|flieger|bus|taxi|firmenwagen|mietwagen|dienstwagen|train|plane|cab|company car|rental car|hire car)(?:$|[^\p{L}])`)
	wentTo    = regexp.MustCompile(`(?:^|\s)((nach|in|to|bis|aus)\s+(\p{Lu}[\p{L}-]+(?:\s+(?:am|an der|im)\s+\p{Lu}[\p{L}-]+|\s+\p{Lu}[\p{L}-]+)?))`)
	visited   = regexp.MustCompile(`(?:^|\s)((?:zu|zum|zur|bei|beim|with|at|see|visit(?:ed)?|besucht)\s+(?:(?:der|dem|den|the)\s+)?(` + aCalls + `))`)
	tripTalk  = regexp.MustCompile(`(?i)^(?:(?:ich|wir|i|we|war(?:en)?|was|were|bin|sind|am|gefahren|fahrt|drive|drove|went|dienstreise|reise|trip|there and back|hin und zurück|hin und her|insgesamt|in total|zusammen|und|and|für|for|wegen|mit|to|zu|zurück|back|los|um|at|von|bis|ab|am|on|ein|eine|einen|einem|der|die|das|den|dem|a|an|the)(?:[\s,.]+|$))+|(?:[\s,.]+(?:gefahren|drove|driven|zurück|back|and back|hin und zurück|there and back|und|and|los|um|on|am|at|von|bis|mit|für|for|wegen))+$`)
)

// firstLarge is a text the way it stands in a field.
func firstLarge(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

// trimmed takes off what only led to what is read already.
func trimmed(s string) string {
	return strings.Trim(hangs.ReplaceAllString(strings.TrimSpace(s), ""), " .,:-–")
}

// rest is what nothing was read from, piece by piece.
func rest(r *forms.Reading) []string {
	var l []string
	for _, p := range r.Texts() {
		if p = trimmed(p); p != "" && strings.ContainsFunc(p, unicode.IsLetter) {
			l = append(l, p)
		}
	}
	return l
}

// is reads a yes or no from words that say it.
func is(r *forms.Reading, field string, re *regexp.Regexp, value any) bool {
	q := strings.TrimSpace(re.FindString(r.Words))
	r.Said(field, value, q)
	return q != ""
}

// led is a quote with the words before it that belong to it: "fertig bis Ende März".
func led(s string, at int, quote string, re *regexp.Regexp) string {
	if g := re.FindStringSubmatchIndex(s[:at]); g != nil {
		return s[g[2]:at] + quote
	}
	return quote
}

// whom reads the customer: one we know by any part of their name, else whoever stands behind "for".
func (b *Books) whom(ctx context.Context, r *forms.Reading) error {
	if r.Knows("who") {
		return nil
	}
	all, err := store.All[Partner](ctx, b.DB, partners+`WHERE gone=0 AND staff=0 ORDER BY id`)
	if err != nil {
		return err
	}
	left := r.Left()
	name, quote, sure := mentioned(all, cased(left))
	if i := strings.Index(cased(left), quote); quote != "" { // typed all small: the words as they stand there
		quote = left[i : i+len(quote)]
	}
	switch {
	case sure:
		r.Said("who", name, quote)
	case r.About != "": // it has a customer already
	case quote != "":
		r.Guess("who", name, quote)
	default:
		if g := forWhom.FindStringSubmatch(r.Left()); g != nil {
			r.Guess("who", g[2], g[1])
		} else if g := aFamily.FindStringSubmatch(r.Left()); g != nil {
			r.Guess("who", g[1], g[1])
		}
	}
	return nil
}

// wholeName puts the whole name of a customer in the place of what they were called in the sentence: a model that
// reads along knows only the words. Where two could be meant it stays, and whoever saves is asked.
func (b *Books) wholeName(ctx context.Context, r *forms.Reading) error {
	said, _ := r.Get("who").(string)
	if said == "" || r.Has["who"] != nil {
		return nil
	}
	all, err := store.All[Partner](ctx, b.DB, partners+`WHERE gone=0 AND staff=0 ORDER BY id`)
	if err != nil {
		return err
	}
	if p, err := called(all, said); err == nil && p.ID != 0 {
		r.Means("who", p.Name)
	}
	return nil
}

var aToken = regexp.MustCompile(`[\p{L}\d&+][\p{L}\d.'’&+-]*`)

// mentioned finds who a sentence names among those we know, with the words that do. A name that could be two
// stays as it was said: whoever saves is asked. It is sure when it is all of their name or stands behind "for".
// A single word is believed where a piece of the sentence begins or ends with it, spelled as in the name:
// "Küche" is no "Küchen Meier".
func mentioned(all []Partner, s string) (name, quote string, sure bool) {
	at, best := aToken.FindAllStringIndex(s, -1), 0
	low := strings.ToLower(s)
	near := slices.DeleteFunc(slices.Clone(all), func(p Partner) bool { // most names share no word with it
		return !slices.ContainsFunc(aToken.FindAllString(strings.ToLower(p.Name), -1), func(w string) bool {
			w = strings.Trim(w, ".-")
			return len([]rune(w)) > 2 && strings.Contains(low, string([]rune(w)[:min(5, len([]rune(w)))]))
		})
	})
	if len(near) == 0 {
		return "", "", false
	}
	const cut = ",;|.:\n"
	for i := range at {
		for n := 1; n <= 5 && i+n <= len(at); n++ {
			said := strings.TrimRight(s[at[i][0]:at[i+n-1][1]], ".")
			if strings.ContainsAny(said, ",;|\n") {
				break
			}
			if first := []rune(said)[0]; !unicode.IsUpper(first) && !unicode.IsDigit(first) || len([]rune(said)) < 3 {
				break
			}
			lead := toWhom.FindStringSubmatchIndex(s[max(0, at[i][0]-20):at[i][1]])
			led := lead != nil && lead[5] == len(s[max(0, at[i][0]-20):at[i][1]])
			fit := slices.DeleteFunc(slices.Clone(near), func(p Partner) bool { return !expense.Means(said, p.Name, p.Party.City) })
			if len(fit) == 0 {
				continue
			}
			whole := expense.Plain(fit[0].Name) == expense.Plain(said)
			worth := 2 * n
			switch {
			case whole:
				worth += 5
			case led:
				worth += 3
			case n == 1 && (!slices.Contains(aToken.FindAllString(fit[0].Name, -1), said) ||
				i > 0 && !strings.ContainsAny(s[at[i-1][1]:at[i][0]], cut) && i+1 < len(at) && !strings.ContainsAny(s[at[i][1]:at[i+1][0]], cut)):
				continue
			}
			if worth <= best {
				continue
			}
			best, name, quote, sure = worth, fit[0].Name, said, whole || led || n > 1
			if len(fit) > 1 && !whole {
				name = said
			}
			if led {
				from := max(0, at[i][0]-20) + lead[2]
				quote = s[from:at[i][0]] + said
			}
		}
	}
	return name, quote, sure
}

func (b *Books) readProject(ctx context.Context, r *forms.Reading) error {
	fresh := r.About == ""
	for _, d := range forms.Days(r.Words, r.Today) {
		if q := led(r.Words, d.Where(), d.Quote, ends); untils.MatchString(q) || !begins.MatchString(r.Words[:d.Where()]) {
			r.Said("due", d.Last, q)
		}
	}
	hourly := byHour.FindString(r.Words)
	hours, until, byWhat := 0.0, 0, ""
	if g := planned.FindStringSubmatchIndex(r.Words); g != nil {
		hours, _ = strconv.ParseFloat(strings.Replace(r.Words[g[2]:g[3]], ",", ".", 1), 64)
		until = len(strings.TrimRight(r.Words[:g[1]], " ,;."))
	}
	for _, s := range forms.Euros(r.Words) {
		each := "" // "40 Stunden zu 95 €": the words between belong to the sum
		if hours > 0 && s.Where() > until && priceEach.MatchString(r.Words[until:s.Where()]) {
			each = strings.TrimSpace(r.Words[until : s.Where()+len(s.Quote)])
		}
		rate := byHour.FindStringIndex(r.Words[s.Where():])
		lead := byHour.FindStringIndex(r.Words[:s.Where()])
		switch {
		case rate != nil && rate[0] <= len(s.Quote)+2:
			r.Said("rate", amount.Cents(s.Cents), r.Words[s.Where():s.Where()+rate[1]])
		case lead != nil && s.Where()-lead[1] <= 2:
			r.Said("rate", amount.Cents(s.Cents), r.Words[lead[0]:s.Where()+len(s.Quote)])
		case flatly.MatchString(r.Words):
			r.Said("price", amount.Cents(s.Cents), s.Quote)
		case each != "" && s.Cents <= 50000, float64(s.Cents) < 1000*hours: // and nobody works 40 hours for 95 €
			byWhat = cmp.Or(each, s.Quote)
			r.Said("rate", amount.Cents(s.Cents), byWhat)
		default:
			r.Said("price", amount.Cents(s.Cents), s.Quote)
		}
	}
	if g := rated.FindStringSubmatch(r.Words); g != nil { // "Stundensatz 95"
		if l := forms.Euros(g[1] + " €"); len(l) > 0 {
			byWhat = strings.TrimRight(g[0], " ,;.")
			r.Said("rate", amount.Cents(l[0].Cents), byWhat)
		}
	}
	switch {
	case is(r, "billing", unpaid, "none"), is(r, "billing", flatly, "fixed"):
	case r.Get("rate") != nil:
		r.Said("billing", "hours", cmp.Or(hourly, byWhat, strings.TrimSpace(r.Words)))
	case is(r, "billing", byHour, "hours"):
	case r.Get("price") != nil && fresh:
		r.Guess("billing", "fixed", forms.Euros(r.Words)[0].Quote)
	}
	if g := planned.FindStringSubmatch(r.Words); g != nil {
		if n, err := strconv.ParseFloat(strings.Replace(g[1], ",", ".", 1), 64); err == nil {
			r.Said("minutes", int(n*60+0.5), strings.Trim(g[0], " ,;."))
		}
	}
	if g := kinds.FindStringSubmatch(r.Words); g != nil {
		r.Said("activities", joined.Split(g[1], -1), g[0])
	}
	if g := sheeted.FindStringSubmatch(r.Words); g != nil {
		r.Said("sheet", map[bool]string{true: "names", false: "days"}[g[1] != ""], g[0])
	}
	is(r, "passOn", passed, true)
	for _, p := range forms.Percents(r.Words) {
		if onTop.MatchString(r.Words) {
			r.Said("markup", amount.Rate(p.Value*100), p.Quote)
			r.Said("passOn", true, onTop.FindString(r.Words))
		}
	}
	if err := b.whom(ctx, r); err != nil || !fresh {
		return err
	}
	l := rest(r)
	if len(l) == 0 {
		return nil
	}
	if name, about, ok := strings.Cut(l[0], ": "); ok {
		l = append([]string{trimmed(name), about}, l[1:]...)
	}
	r.Guess("name", firstLarge(l[0]), l[0])
	if l = l[1:]; len(l) > 1 && !slices.ContainsFunc(l, func(s string) bool { return len(strings.Fields(s)) > 1 }) {
		r.Guess("activities", l, l[0])
	} else if len(l) > 0 {
		r.Guess("about", firstLarge(strings.Join(l, ", ")), l[0])
	}
	return nil
}

func (b *Books) readContract(ctx context.Context, r *forms.Reading) error {
	fresh := r.About == ""
	if q := halfYear.FindString(r.Words); q != "" {
		r.Said("months", 6, q)
	} else if q := threeMonths.FindString(r.Words); q != "" {
		r.Said("months", 3, q)
	} else if per, q := forms.Often(r.Words); per != "" && per != "once" {
		if per == "hour" { // that is the price, and how often stands elsewhere
			per, q = forms.Often(strings.Replace(r.Words, q, strings.Repeat(" ", len(q)), 1))
		}
		if n := map[string]int{"month": 1, "quarter": 3, "year": 12}[per]; n > 0 {
			r.Said("months", n, q)
		}
	}
	for _, s := range forms.Euros(r.Words) {
		// "90 € im Monat" is one quote for the sum, and how often it is read already.
		q := s.Quote
		if s.Per == "hour" {
			r.Said("unit", "hour", q)
		} else if s.Per != "" && r.Get("months") != nil {
			q = strings.TrimSpace(strings.Replace(q, func() string { _, o := forms.Often(q); return o }(), "", 1))
		}
		r.Said("price", amount.Cents(s.Cents), q)
	}
	if g := planned.FindStringSubmatch(r.Words); g != nil && len(forms.Euros(r.Words)) > 0 { // "3 Stunden Wartung zu 85 €"
		s := forms.Euros(r.Words)[0]
		n, err := strconv.ParseFloat(strings.Replace(g[1], ",", ".", 1), 64)
		if err == nil && s.Cents <= 50000 && (s.Per == "hour" || oneOf.MatchString(r.Words[:s.Where()])) {
			r.Said("qty", n, strings.Trim(g[0], " ,;."))
			r.Said("unit", "hour", strings.Trim(g[0], " ,;."))
		}
	}
	for _, d := range forms.Days(r.Words, r.Today) {
		if q := led(r.Words, d.Where(), d.Quote, ends); untils.MatchString(strings.TrimSuffix(q, d.Quote)) {
			r.Said("until", d.Last, q)
		} else {
			r.Said("next", d.First, led(r.Words, d.Where(), d.Quote, begins))
		}
	}
	if g := yearEnd.FindStringSubmatch(r.Words); g != nil {
		r.Said("until", g[1]+"-12-31", g[0])
	}
	if !is(r, "ahead", upFront, true) {
		is(r, "ahead", arrears, false)
	}
	if err := b.whom(ctx, r); err != nil || !fresh {
		return err
	}
	if l := rest(r); len(l) > 0 {
		r.Guess("title", firstLarge(l[0]), l[0])
	}
	return nil
}

// restContract says how often and from when it is billed where nobody did: a wrong one costs a customer's trust.
func restContract(_ context.Context, r *forms.Reading) error {
	if r.About == "" {
		r.Assume("months", 1, text("monatlich", "monthly"))
		r.Assume("next", r.Today.AddDate(0, 1, 1-r.Today.Day()).Format(time.DateOnly), text("der nächste Monatserste", "the first of next month"))
	}
	return nil
}

func (b *Books) readTime(ctx context.Context, r *forms.Reading) error {
	id, _ := strconv.ParseInt(strings.TrimPrefix(r.About, "project/"), 10, 64)
	p, err := b.project(ctx, id)
	if err != nil {
		return err
	}
	sum := 0
	for _, l := range forms.Lengths(r.Words) {
		if sum += l.Minutes; sum > 0 {
			r.Said("took", l.Minutes, l.Quote)
		}
	}
	for _, h := range hoursIn(r) {
		if n := minutesOf(h.To) - minutesOf(h.From); h.To != "" && n > 0 {
			r.Said("took", n, h.Quote)
		}
	}
	if g := bareTime.FindStringSubmatch(r.Words); g != nil { // the form asks how long first
		h, _ := strconv.ParseFloat(g[1]+"."+cmp.Or(g[2], "0"), 64)
		m, _ := strconv.Atoi(g[3])
		r.Guess("took", int(h*60+0.5)+m, strings.TrimSpace(g[0]))
	}
	for _, d := range forms.Past(r.Words, r.Today) {
		r.Said("day", d.First, d.Quote)
	}
	is(r, "free", forFree, true)
	low := strings.ToLower(r.Words)
	for _, a := range p.Activities {
		if i := strings.Index(low, strings.ToLower(a)); i >= 0 && a != "" && len(low) == len(r.Words) {
			r.Said("activity", a, r.Words[i:i+len(a)])
		}
	}
	people, err := store.All[string](ctx, b.DB, `SELECT person FROM (SELECT DISTINCT person, project=? AS here FROM worked WHERE person<>'' UNION SELECT name, 0 FROM partner WHERE staff=1 AND gone=0) GROUP BY person ORDER BY max(here) DESC, person`, p.ID)
	if err != nil {
		return err
	}
	for _, w := range aToken.FindAllString(r.Left(), -1) {
		for _, n := range people {
			if unicode.IsUpper([]rune(w)[0]) && slices.Contains(strings.Fields(n), w) {
				r.Said("person", n, w)
			}
		}
	}
	if l := rest(r); len(l) > 0 {
		r.Guess("note", firstLarge(strings.Join(l, ", ")), l[0])
	}
	return nil
}

// hoursIn are the times of the day, without the numbers of the days: "7 Uhr bis 5. März" ends at no five.
func hoursIn(r *forms.Reading) []forms.Hours {
	s := r.Words
	for _, d := range forms.Days(s, r.Today) {
		s = s[:d.Where()] + strings.Repeat("_", len(d.Quote)) + s[d.Where()+len(d.Quote):]
	}
	return forms.Times(s)
}

func minutesOf(clock string) int {
	h, m, _ := strings.Cut(clock, ":")
	a, _ := strconv.Atoi(h)
	c, _ := strconv.Atoi(m)
	return a*60 + c
}

// readTrip is for everybody: those who do not keep the books say their own trips with it, so it only looks up
// what is in the books for who may see them.
func (b *Books) readTrip(ctx context.Context, r *forms.Reading) error {
	if l := forms.Past(r.Words, r.Today); len(l) > 0 {
		first, last := l[0], l[len(l)-1]
		from := first.First
		if from > last.Last { // "Monday to Wednesday", said on a Tuesday
			if day, err := time.Parse(time.DateOnly, last.Last); err == nil {
				for _, d := range forms.Past(first.Quote, day) {
					from = d.First
				}
			}
		}
		r.Said("from", from, first.Quote)
		r.Said("until", last.Last, last.Quote)
	}
	for field, re := range map[string]*regexp.Regexp{"leave": leftAt, "back": backAt} {
		if g := re.FindStringSubmatch(r.Words); g != nil {
			r.Said(field, fmt.Sprintf("%02s:%02s", g[1], cmp.Or(g[2], "00")), g[0])
		}
	}
	var at []forms.Hours
	for _, h := range hoursIn(r) {
		if at = append(at, h); h.To != "" {
			at[len(at)-1].To = ""
			at = append(at, forms.Hours{From: h.To, Quote: h.Quote})
		}
	}
	if len(at) > 0 && !r.Knows("leave") && !r.Knows("back") {
		r.Said("leave", at[0].From, at[0].Quote)
		if last := at[len(at)-1]; len(at) > 1 {
			r.Said("back", last.From, last.Quote)
		}
	}
	km, kq := 0.0, ""
	for _, g := range drove.FindAllStringSubmatch(r.Words, -1) {
		if n, err := strconv.ParseFloat(strings.Replace(g[1], ",", ".", 1), 64); err == nil && (km == 0 || thereBack.MatchString(r.Words)) {
			km, kq = km+n, cmp.Or(kq, strings.TrimRight(g[0], " ,;.)"))
		}
	}
	if oneWay.MatchString(r.Words) {
		km *= 2
	}
	r.Said("km", km, kq)
	if q := strings.TrimRight(noOwn.FindString(r.Words), " ,;."); q != "" {
		r.Said("vehicle", "other", q)
	} else if q := ownBike.FindString(r.Words); q != "" {
		r.Said("vehicle", "motorcycle", q)
	} else if q := strings.TrimRight(ownCar.FindString(r.Words), " ,;."); q != "" {
		r.Said("vehicle", "car", q)
	}
	if b.Keeps(ctx) {
		if err := b.tripFor(ctx, r); err != nil {
			return err
		}
	}
	whom, wq := "", ""
	if g := visited.FindStringSubmatch(r.Left()); g != nil {
		whom, wq = g[2], g[1]
	}
	to := wentTo.FindAllStringSubmatch(r.Left(), -1)
	for i, g := range to {
		switch {
		case g[2] == "aus" || g[2] == "bis":
		case g[2] == "to" && whom == "" && i+1 < len(to) && to[i+1][2] == "in": // to Weber in Bonn
			whom, wq = g[3], g[1]
		default:
			r.Guess("where", g[3], g[1])
		}
	}
	left := r.Left()
	if wq != "" {
		left = strings.Replace(left, wq, " | ", 1)
	}
	parts := []string{}
	if whom != "" {
		parts = append(parts, whom)
	}
	quote := wq
	for _, p := range regexp.MustCompile(`[,;|\n]+|[.!?](?:\s+|$)`).Split(left, -1) {
		if p = strings.Trim(tripTalk.ReplaceAllString(strings.TrimSpace(p), ""), " .,:-–()"); p == "" || oneWay.MatchString(p) || drove.MatchString(p) || !strings.ContainsFunc(p, unicode.IsLetter) {
			continue
		}
		parts, quote = append(parts, p), cmp.Or(quote, p)
	}
	if !r.Knows("where") && len(parts) > 0 && whom == "" && len(strings.Fields(parts[0])) == 1 && unicode.IsUpper([]rune(parts[0])[0]) { // "Bonn, Weber, 64 km"
		r.Guess("where", parts[0], parts[0])
		if parts = parts[1:]; len(parts) > 0 {
			quote = parts[0]
		}
	}
	if len(parts) > 0 {
		r.Guess("purpose", firstLarge(strings.Join(parts, ", ")), quote)
	}
	return nil
}

// tripFor reads who it was and which project it was for, from what the books know.
func (b *Books) tripFor(ctx context.Context, r *forms.Reading) error {
	l, err := store.All[Project](ctx, b.DB, projectCols+`WHERE state='open' ORDER BY id DESC`)
	if err != nil {
		return err
	}
	low := strings.ToLower(r.Words)
	for _, p := range l {
		if i := strings.Index(low, strings.ToLower(p.Name)); i >= 0 && p.Name != "" && len(low) == len(r.Words) {
			r.Said("project", p.ID, r.Words[i:i+len(p.Name)])
		}
	}
	staff, err := store.All[string](ctx, b.DB, `SELECT name FROM partner WHERE staff=1 AND gone=0`)
	if err != nil {
		return err
	}
	if first := aToken.FindString(r.Words); first != "" { // "Jonas was in Bonn": who it was stands first
		for _, n := range staff {
			if slices.Contains(strings.Fields(n), first) {
				r.Said("name", n, first)
			}
		}
	}
	return nil
}
