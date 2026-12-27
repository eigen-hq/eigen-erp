package books

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	forms "github.com/eigen-hq/eigen-kit/form"
)

// A new customer out of a sentence. People do not write lists: "We have a new customer now, that's Nordlicht GmbH
// from Hamburg". So the name is looked for in what they say, and where none is found the field stays empty: half a
// sentence in it would stand on an invoice.

// set makes a list of words one can ask.
func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var (
	// legal are the forms of a company, as they are written.
	legal = map[string]string{"gmbh": "GmbH", "mbh": "mbH", "ug": "UG", "ag": "AG", "kg": "KG", "kgaa": "KGaA", "ohg": "OHG", "gbr": "GbR", "se": "SE", "eg": "eG", "e.k": "e.K.", "ek": "e.K.", "e.v": "e.V.", "ev": "e.V.",
		"ltd": "Ltd", "limited": "Limited", "llc": "LLC", "llp": "LLP", "inc": "Inc", "plc": "plc", "sarl": "SARL", "sas": "SAS", "srl": "Srl", "bv": "BV", "b.v": "B.V."}
	// within stand inside a name, between two words of it: "Haus am See", "Miller & Sons".
	inside = set("& + und and of the für der die das dem den des am an im zum zur de la le du del di")
	// talk is what people say around a name. A word of it begins no name and ends none.
	talk = set(`ich wir du ihr er sie es man uns euch ihn ihm ihnen mir mich dir i we you he she it they us them
		hab habe haben hat hatte ist sind war waren wird werden wurde möchte möchten will wollen soll sollen muss kann kannst könnt könntest darf bitte mal eben noch auch jetzt nun schon neu ab heute gestern morgen seit ganz
		leg lege anlegen anleg anzulegen angelegt trag trage eintragen erfass erfasse erfassen nimm aufnehmen aufzunehmen hinzufügen füge speichern speicher mach mache
		arbeiten arbeitet bestellt bestellen kauft kaufen beauftragt sitzt sitzen wohnt wohnen heißt heissen heißen heisst nennt nennen namens zahlt zahlen zahlbar bekommt braucht telefoniert gesprochen getroffen kommt kommen gehen geht schick schicke
		für bei beim von vom mit aus in im an am auf zu zum zur über unter nach um bis wegen der die das den dem des ein eine einen einem einer eines dieser diese unser unsere unseren unserem mein meine und oder dass da dort hier wo wie was wer
		kunde kunden kundin kundinnen neukunde neukunden neukundin interessent interessentin firma unternehmen betrieb auftraggeber auftraggeberin auftrag angebot rechnung rechnungen projekt termin montag dienstag mittwoch donnerstag freitag samstag sonntag
		name adresse anschrift straße ort telefon telefonnummer tel mobil handy nummer mail e-mail email fax web website webseite zahlung zahlungsziel zahlungsfrist zahlbar tag tage tagen woche wochen monat skonto rabatt stundensatz netto brutto euro
		ansprechpartner ansprechpartnerin ansprechperson kontakt kontaktperson chef chefin inhaber inhaberin geschäftsführer geschäftsführerin leiter leiterin zuständig verantwortlich gruß grüße
		have has had is are was were be want wants would like should please add create enter save make set up now today yesterday also just called named calls working work works orders ordered buys pays pay spoke talked met
		for at from with by in on to of the a an this that our my your new and or there here who which their his her its customer customers client clients company business firm order quote invoice invoices project address phone number street town city
		payment terms day days week weeks month discount net contact person owner manager boss director regards hallo hi hello guten freundlichen beste besten besten viele grüßen meister anfrage`)
	// fresh words are talk in a sentence and part of a name when written large: "Neue Bühne".
	freshly = set("neu neue neuer neues neuen new")

	// kindOf is a word that says what a company does, so what stands around it is its name.
	kindOf = regexp.MustCompile(`(?i)(?:büro|praxis|kanzlei|handlung|handel|bäckerei|metzgerei|fleischerei|konditorei|tischlerei|schreinerei|schlosserei|zimmerei|gärtnerei|brauerei|druckerei|werkstatt|werkstätten|studio|studios|atelier|agentur|bibliothek|bücherei|schule|kita|kindergarten|verein|verband|stiftung|institut|universität|hochschule|klinik|apotheke|werke|werft|verlag|museum|theater|galerie|gemeinde|verwaltung|bau|technik|logistik|transporte|reisen|immobilien|elektro|sanitär|office|shop|store|bakery|school|agency|gallery|consulting|solutions|services|systems|partners?)$|^(?:café|cafe|hotel|gasthaus|gasthof|pension|restaurant|bistro|bar|weingut|hof|gut|haus|autohaus|stadt|familie|family|eheleute|blumen|foto|garten|holz|küchen|moden|salon|friseur|physio|bio)$`)
	aHead  = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:heißt|heisst|namens|firma|unternehmen|betrieb|called|named|company|(?:name|kundin|kunde|customer|client)(?:\s+(?:ist|is|heißt))?)(?:\s+(?:die|der|das|the))?[:\s]+$`)
	aRole  = regexp.MustCompile(`(?i)((?:ansprechpartner(?:in)?|ansprechperson|kontakt(?:person)?|contact(?: person)?|inhaber(?:in)?|geschäftsführer(?:in)?|chef(?:in)?|leiter(?:in)?|owner|manager|boss|director)(?:\s+(?:dort|da|there))?(?:\s+(?:ist|is|heißt))?[:\s]+)$`)
	aTitle = regexp.MustCompile(`^(?i:Herrn?|Frau|Mr\.?|Mister|Mrs\.?|Missus|Misses|Ms\.?|Miss|Mx\.?|Sir|Madam|Dr\.?|Prof\.?|Doctor|Professor)$`)
	// atFirm is somebody with a title and where they work: "Mister Olaf Brandt from Nordlicht in Hamburg".
	atFirm = regexp.MustCompile(`(?:^|[^\p{L}])(?i:Herrn?|Frau|Mr\.?|Mister|Mrs\.?|Ms\.?|Miss|Dr\.?)(?:\s+\p{Lu}[\p{L}.'’-]*){1,3}\s+(?i:from|of|at|with|von|bei)\s+(?:(?i:der|dem|the)\s+)?(` + aWord + `(?:\s+(?:(?:&|\+|und|and)\s+)?` + aWord + `)*)`)

	// bigTown are the towns one names without saying "in": "Nordlicht GmbH, Hamburg".
	bigTown = set("Aachen Augsburg Basel Berlin Bern Bielefeld Bochum Bonn Braunschweig Bremen Bremerhaven Chemnitz Cottbus Darmstadt Dortmund Dresden Duisburg Düsseldorf Erfurt Erlangen Essen Flensburg Frankfurt Freiburg Gelsenkirchen Göttingen Graz Hagen Hamburg Hamm Hannover Heidelberg Heilbronn Hildesheim Ingolstadt Innsbruck Jena Karlsruhe Kassel Kiel Koblenz Köln Krefeld Leipzig Leverkusen Linz Lübeck Ludwigshafen Magdeburg Mainz Mannheim Mönchengladbach München Münster Neuss Nürnberg Oldenburg Osnabrück Paderborn Pforzheim Potsdam Regensburg Rostock Saarbrücken Salzburg Schwerin Siegen Solingen Stuttgart Trier Ulm Wien Wiesbaden Wolfsburg Wuppertal Würzburg Zürich")

	countDays = map[string]int{"einer": 1, "einem": 1, "a": 1, "one": 1, "zwei": 2, "two": 2, "drei": 3, "three": 3, "vier": 4, "four": 4}
	toPay     = regexp.MustCompile(`(?i)(?:(?:er|sie|die|they|he|she|immer|always)\s+)*(?:(?:zahl(?:t|en|bar|ung|ungsziel|ungsfrist)|begleich(?:t|en)|pays?|payment(?: terms?)?)(?:\s+(?:immer|always|innerhalb|within|von|of|in|nach|after|ist|sind|is|are|binnen|bis))*[:\s]+)(\d{1,3}|\p{L}+)\s+(tage?n?|wochen?|monate?n?|days?|weeks?|months?)(?:\s+(?:netto|net))?|(?:^|[^\p{L}\d])(\d{1,3})\s+(tage?n?|days?)\s+(?:netto|net|zahlungsziel|zahlungsfrist|ziel)|(?:net|netto)\s+(\d{1,3})(?:\s+(?:tagen?|days?))?`)
	anExtra   = regexp.MustCompile(`(?i)skonto|rabatt|discount|nachlass`)
)

// daysToPay reads how long somebody takes to pay: "zahlt in 30 Tagen", "within two weeks", "net 30".
func daysToPay(s string) (days int, quote string) {
	g := toPay.FindStringSubmatch(s)
	if g == nil {
		return 0, ""
	}
	said, unit := g[1]+g[3]+g[5], strings.ToLower(g[2]+g[4])
	n, err := strconv.Atoi(said)
	if err != nil {
		n = countDays[strings.ToLower(said)]
	}
	switch {
	case strings.HasPrefix(unit, "w"):
		n *= 7
	case strings.HasPrefix(unit, "m"):
		n *= 30
	}
	if n < 1 || n > 365 {
		return 0, ""
	}
	return n, strings.Trim(g[0], " ,;.")
}

// cased writes the names in a text large that was typed all small, as people do on a phone, and leaves any other as it is.
func cased(s string) string {
	if strings.ContainsFunc(s, unicode.IsUpper) {
		return s
	}
	return aToken.ReplaceAllStringFunc(s, func(w string) string {
		if form := legal[strings.TrimRight(w, ".")]; form != "" {
			return form
		}
		if talk[w] || inside[w] || !unicode.IsLetter([]rune(w)[0]) {
			return w
		}
		if large := firstLarge(w); len(large) == len(w) { // where something stands stays the same
			return large
		}
		return w
	})
}

// A calling is a name somebody may go by in a sentence: "Nordlicht GmbH", "Frau Klein".
type calling struct {
	name string
	at   int  // the byte it begins at
	firm bool // a company or a household
	well int  // how surely it is a name
}

// callings are the names in a piece of a sentence: words written large, side by side, with none that belong to the talk.
func callings(p string) []calling {
	type word struct {
		at, to      int
		text, plain string
	}
	var l []word
	talks := false
	for _, x := range aToken.FindAllStringIndex(p, -1) {
		w := word{x[0], x[1], p[x[0]:x[1]], strings.ToLower(strings.TrimRight(p[x[0]:x[1]], "."))}
		talks = talks || talk[w.plain]
		l = append(l, w)
	}
	name := func(i int) bool {
		if i < 0 || i >= len(l) {
			return false
		}
		w, first := l[i], []rune(l[i].text)[0]
		return legal[w.plain] != "" && i > 0 || !unicode.IsLower(first) && !inside[w.text] && (!talk[w.plain] || freshly[w.plain])
	}
	next := func(i int) bool { return i > 0 && i < len(l) && strings.TrimSpace(p[l[i-1].to:l[i].at]) == "" }
	var out []calling
	for i := 0; i < len(l); i++ {
		if !name(i) {
			continue
		}
		j := i + 1
		for next(j) {
			switch {
			case name(j):
				j++
				continue
			case inside[l[j].text] && next(j+1) && name(j+1):
				j += 2
				continue
			case inside[l[j].text] && next(j+1) && inside[l[j+1].text] && next(j+2) && name(j+2):
				j += 3
				continue
			}
			break
		}
		for k := j - 1; k > i; k-- { // "Nordlicht GmbH Hamburg": the form of a company ends its name
			if legal[l[k].plain] != "" {
				j = k + 1
				break
			}
		}
		end := l[j-1]
		c := calling{name: strings.TrimRight(p[l[i].at:end.to], "."), at: l[i].at, well: 1}
		if strings.HasSuffix(legal[end.plain], ".") {
			c.name += "."
		}
		words, title := l[i:j], false
		for _, w := range words {
			title = title || aTitle.MatchString(w.text)
			switch {
			case legal[w.plain] != "" && len(words) > 1:
				c.firm, c.well = true, 6
			case kindOf.MatchString(w.plain) && !c.firm:
				c.firm, c.well = true, 5
			}
		}
		switch {
		case c.firm && len(words) == 1 && talks: // "das Büro"
			c.well = 1
		case c.firm:
		case strings.ContainsAny(c.name, "&+0123456789"):
			c.firm, c.well = true, 4
		case !talks && i == 0 && j == len(l), aHead.MatchString(p[:c.at]):
			c.well = 4
		case title, len(words) > 1:
			c.well = 3
		}
		out = append(out, c)
		i = j - 1
	}
	if len(out) == 0 && !talks && len(l) > 0 && len(l) < 5 { // a name of small words, all by itself
		out = append(out, calling{name: strings.TrimSpace(p[l[0].at:l[len(l)-1].to]), at: l[0].at, well: 2})
	}
	return out
}

func readCustomer(_ context.Context, r *forms.Reading) error {
	r.Words = cased(r.Words)
	if l := forms.Mails(r.Words); len(l) > 0 {
		r.Said("email", l[0], l[0])
	}
	for _, p := range forms.Phones(r.Words, r.Today) {
		r.Said("phone", p.Number, p.Number)
	}
	if g := vatSaid.FindStringSubmatch(r.Words); g != nil {
		r.Said("vatId", strings.ReplaceAll(g[2], " ", ""), g[1])
	}
	if n, q := daysToPay(r.Words); n > 0 {
		r.Said("days", n, q)
	}
	if g := aStreet.FindStringSubmatch(r.Words); g != nil {
		r.Said("street", strings.TrimSpace(g[1]), strings.TrimSpace(g[1]))
	}
	firm := ""
	if g := atFirm.FindStringSubmatchIndex(r.Words); g != nil {
		// "from Nordlicht" may be a town as well. Where another one is named, it is where they work.
		after := r.Words[g[1]:]
		if x := r.Words[g[2]:g[3]]; !bigTown[x] && (fromTown.MatchString(after) || aTown.MatchString(r.Words) || slices.ContainsFunc(callings(after), func(c calling) bool { return bigTown[c.name] })) {
			firm = x
		}
	}
	if g := aTown.FindStringSubmatchIndex(r.Words); g != nil {
		city := r.Words[g[4]:g[5]]
		if first, more, ok := strings.Cut(city, " "); ok && talk[strings.ToLower(more)] { // "20457 Hamburg Tel. …"
			city = first
		}
		q := r.Words[g[2] : g[4]+len(city)] // both at once: "Gemeinde Wachtberg" keeps its name in 53343 Wachtberg
		r.Said("city", city, q)
		r.Said("zip", r.Words[g[2]:g[3]], q)
	} else {
		left := r.Left()
		for _, g := range fromTown.FindAllStringSubmatchIndex(left, -1) {
			if firm != "" && strings.HasPrefix(left[g[4]:], firm) {
				continue
			}
			if !slices.ContainsFunc(callings(left[g[4]:]), func(c calling) bool { return c.at == 0 && c.firm }) { // "from Baker & Co"
				r.Guess("city", left[g[4]:g[5]], left[g[2]:g[3]])
			}
		}
	}
	pieces := r.Pieces()
	for _, p := range pieces { // what else is about money is not lost
		if anExtra.MatchString(p) {
			r.Guess("note", firstLarge(p), p)
		}
	}
	pieces = slices.DeleteFunc(pieces, anExtra.MatchString)

	// The best name is the customer's. The first one, where two are as good.
	var is calling
	for _, p := range pieces {
		for _, c := range callings(p) {
			if c.well > max(is.well, 1) && (c.firm || !aRole.MatchString(p[:c.at])) {
				is = c
			}
		}
	}
	if firm != "" && !is.firm {
		is = calling{name: firm, firm: true, well: 4}
	}
	if is.well == 0 {
		// Nobody but who one talks to was named: "contact is Petra Lund" is that and no name of a customer.
		for _, p := range pieces {
			for _, c := range callings(p) {
				if g := aRole.FindStringSubmatch(p[:c.at]); g != nil {
					r.Guess("contact", c.name, g[1]+c.name)
				}
			}
		}
		return nil
	}
	r.Guess("name", is.name, is.name)
	for _, p := range pieces {
		for _, c := range callings(p) {
			role, words := aRole.FindStringSubmatch(p[:c.at]), strings.Fields(c.name)
			switch {
			case bigTown[c.name] && !r.Knows("city"):
				r.Guess("city", c.name, c.name)
			case c.firm || c.name == is.name || r.Knows("contact") || bigTown[c.name]:
			case role != nil:
				r.Guess("contact", c.name, role[1]+c.name)
			case is.firm && len(words) > 1, aTitle.MatchString(words[0]):
				r.Guess("contact", c.name, c.name)
			}
		}
	}
	return nil
}

// asDays takes what a model found about paying, in the words that were said.
func asDays(said string, _ time.Time) (any, bool) {
	if n, _ := daysToPay(said); n > 0 {
		return n, true
	}
	n, err := strconv.Atoi(strings.TrimSpace(said))
	return n, err == nil && n > 0 && n < 366
}
