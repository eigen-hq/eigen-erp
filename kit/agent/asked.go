package agent

import (
	"regexp"
	"strings"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/words"
)

// What somebody wrote says two things a rule can read better than a model that has thirty other things to
// mind: which language they are to be answered in, and whether they only asked.

var tongues = map[string]string{"de": "German", "en": "English"}

// namesOne is where they say themselves which language something is to be in. That is for the model to sort out.
var namesOne = regexp.MustCompile(`(?i)deutsch|englisch|german|english|französisch|french|spanisch|spanish|italienisch|italian|niederländisch|dutch|polnisch|polish|türkisch|turkish|übersetz|translat|sprache|language`)

// spoken is the language of what they last wrote. One word, such as a name or "ok", tells less than what they wrote
// before. "" where it is the model's to tell.
func spoken(past []kept) string {
	word := ""
	for i := len(past) - 1; i >= 0; i-- {
		if past[i].Role != "user" {
			continue
		}
		text := past[i].Body.Text
		if namesOne.MatchString(text) {
			return ""
		}
		l, n := words.Asked(text), len(strings.Fields(text))
		if n > 1 && l != "" || n > 3 {
			return l
		}
		if word == "" {
			word = l
		}
	}
	return word
}

// strange is what the model is asked where its answer is in the other language; empty: all is well.
func strange(said, lang string) string {
	if got := words.Tongue(said); lang == "" || got == "" || got == lang {
		return ""
	}
	return "[A rule wrote this, not the person, and they do not see it: they write in " + tongues[lang] + ", and your answer is in " + tongues[words.Tongue(said)] + ". Write your whole answer again in " + tongues[lang] + ". A text meant for somebody else stays in that person's language. Not a word about this.]"
}

var (
	asking = regexp.MustCompile(`(?i)^\W*(?:(?:hi|hallo|hello|hey)\W+)?(?:who|whom|whose|what|which|how|when|where|why|is|are|do|does|did|has|have|wer|wen|wem|was|welche[rsnm]?|wie|wieviele?|wann|wo|warum|wieso|ist|sind|hat|haben|gibt)(?:$|[^\p{L}])`)
	// wanting are words that may ask for more than an answer. Where one stands, the model decides.
	wanting = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:and|then|please|can you|could you|will you|would you|should|send|remind|write|draft|reply|answer|tell|pay|cancel|delete|und|dann|bitte|kannst|könntest|würdest|soll\p{L}*|schick\p{L}*|send\p{L}*|erinner\p{L}*|mahn\p{L}*|schreib\p{L}*|antwort\p{L}*|zahl\p{L}*|überweis\p{L}*|stornier\p{L}*|lösch\p{L}*)(?:$|[^\p{L}])`)
)

// onlyAsks says whether somebody wants to know something and nothing else: "Who owes us money?"
func onlyAsks(text string) bool { return asking.MatchString(text) && !wanting.MatchString(text) }

// unasked is what a model hears that wants to send something where they only asked.
func unasked() error {
	return fault.New(422, "only-asked",
		"Noch nichts vorbereitet. | Es war nur eine Frage, und niemand hat darum gebeten, etwas zu verschicken oder endgültig zu machen. | Beantworte die Frage und biete es in einem Satz an.",
		"Nothing was prepared yet. | They only asked a question, and nobody asked for anything to go out or to be made final. | Answer their question, and offer this in one sentence. Only if what they asked cannot be answered without it, call it again just like this.")
}
