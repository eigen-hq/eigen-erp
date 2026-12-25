package desk

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/eigen-hq/eigen-kit/words"
)

// Said is what a person last wrote in a talk, and what they had before them then.
type Said struct {
	Text string
	At   time.Time
	// Ref is the page they were on, such as company/12.
	Ref string
	// Cards came up in the answer they had just read.
	Cards []int64
}

// Whether a person's words are a yes. The rule reads only what they wrote and errs to one side: a yes
// it does not understand costs one more word or a press of the button, a "not yet" taken for one sends
// a mail. It knows German and English; in any other language there is the button.

func anyOf(list string) *regexp.Regexp {
	return regexp.MustCompile(" (?:" + strings.Join(strings.Fields(list), "|") + ") ")
}

var (
	// says is a yes wherever it stands in a short sentence.
	says = regexp.MustCompile(` (?:yes|yeah|yep|yup|agreed|confirm(?:ed)?|approved?|accept(?:ed)?|go ahead|go for it|do (?:it|that|this|so)|ship it|(?:please )?send(?: (?:it|this|them|that))?|` +
		`ja|jo|jep|jup|jawohl|einverstanden|passt|bestätigt?e?|genehmigt?e?|freigegeben|gib frei|leg los|mach(?:e|t|en)? (?:das|es|wir|mal|so|bitte)|machs|` +
		`schicks?|schicke[n]?|abschicken|verschicken|rausschicken|wegschicken|sende[n]?|absenden|versende[n]?|raus(?: damit)?) `)
	// nods is one only where nothing else is said.
	nods = anyOf(`ok okay sure fine good great perfect right exactly cool nice alright all well please thanks thank you very much so that this is it looks
		klar gerne genau gut super prima perfekt top stimmt richtig schön toll wunderbar geht in ordnung alles danke bitte dir sehr sieht aus das ist dann mal`)
	nod = anyOf(`ok okay sure fine good great perfect right exactly alright klar gerne genau gut super prima perfekt top stimmt richtig ordnung wunderbar`)
	// turns says no, waits for something, or takes something back.
	turns = anyOf(`not no never none nobody nothing neither nor cannot without except instead dont doesnt didnt cant wont shouldnt isnt arent
		if when whenever unless once whether until after before later wait or maybe perhaps but only first stop hold cancel forget nevermind rather undo change
		nicht nichts nix nein nö nee nie niemals niemand kein keine keinen keinem keiner weder ohne außer ausser statt anstatt stattdessen
		wenn falls sofern sobald solange ob erst zuerst vorher zuvor nachdem bevor später nachher warte wartet warten oder vielleicht eventuell evtl aber nur allerdings stopp halt vergiss lieber doch abbrechen
		änder ändere ändern anders morgen
		non nein pas jamais sans niet geen nie nunca hayır`)
	// asks wants to know something; kindly is a request that only looks like a question.
	asks   = anyOf(`who whom whose what which why how where is are was were do does did has have should would wer wen wem was welche welcher welches warum wieso wie wo ist sind war hat haben soll sollen sollte sollten`)
	kindly = regexp.MustCompile(` (?:(?:can|could|would|will) you|kannst du|könntest du|würdest du|magst du|bitte|please) `)
	fine   = strings.NewReplacer(" kein problem ", " ", " no problem ", " ", " warum nicht ", " ja ", " why not ", " yes ")
	thumbs = strings.NewReplacer("👍", " ja ", "✅", " ja ", "👌", " ok ")
	ends   = regexp.MustCompile(`[.!?…]+(?:\s+|$)|\n+`)
)

// flat is a text in small letters, its words between single spaces.
func flat(s string) string {
	s = strings.NewReplacer("'", "", "’", "", "`", "", "´", "").Replace(strings.ToLower(s))
	return " " + strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ") + " "
}

// saysYes tells whether what somebody wrote is a clear yes to what they were just shown. firm wants
// more than a nod: for what cannot be undone.
func saysYes(text string, firm bool) bool {
	text = thumbs.Replace(text)
	yes, start := false, 0
	for i, at := range append(ends.FindAllStringIndex(text, -1), []int{len(text), len(text)}) {
		s := text[start:at[0]]
		question := strings.Contains(text[at[0]:at[1]], "?")
		start = at[1]
		// What follows a colon or a quotation mark may be somebody else's words.
		if j := strings.IndexAny(s, `:"„“»«`); j >= 0 {
			s = s[:j]
		}
		p := fine.Replace(flat(s))
		if strings.TrimSpace(p) == "" {
			continue
		}
		if turns.MatchString(p) {
			return false
		}
		n := len(strings.Fields(p))
		if question && (asks.MatchString(p) || !kindly.MatchString(p)) || n > 12 || i > 0 && len(strings.Fields(text)) > 40 {
			continue
		}
		yes = yes || says.MatchString(p) || !firm && nod.MatchString(p) && nodsOnly(p)
	}
	return yes
}

func nodsOnly(p string) bool {
	for _, w := range strings.Fields(p) {
		if !nods.MatchString(" " + w + " ") {
			return false
		}
	}
	return true
}

// names tells whether a text calls a card by a word of its title that no other card's title has.
func names(text, title string, others []string) bool {
	t := flat(text)
	for _, lang := range []string{"de", "en"} { // a title may be there in both (words.T.Both)
		for _, w := range strings.Fields(flat(words.Read(title, lang))) {
			if len([]rune(w)) > 3 && strings.Contains(t, " "+w+" ") && !slices.ContainsFunc(others, func(o string) bool { return strings.Contains(flat(words.Read(o, lang)), " "+w+" ") }) {
				return true
			}
		}
	}
	return false
}

// same compares what an assistant showed its person with what the card says.
func same(a, b string) bool { return flat(a) == flat(b) }
