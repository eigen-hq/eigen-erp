package mail

import (
	"regexp"
	"strings"
)

// How a mail ends. The signature of whoever sends it stands below every mail, with a closing line of its
// own. A model often writes one too, with the name: then both would stand there. And a mail in English does
// not end with Viele Grüße. So the closing line of the text takes the place of the one in the signature.

const (
	byThanks = `(?:(?:vielen|besten|herzlichen|lieben|many)\s+(?:dank|thanks)|danke|dankeschön|thanks|thank you)`
	byGreets = `(?:(?:mit|with)\s+)?(?:(?:vielen?|besten?|herzlichen?|lieben?|freundlichen?|schönen?|sonnigen?|kind|kindest|best|warm|warmest|many)\s+)*(?:gr(?:ü|ue)(?:ß|ss)en?|gru(?:ß|ss)|regards|wishes)(?:\s+(?:aus|from)\s+\pL[\pL -]{1,30})?`
	byOthers = `herzlichst|yours(?:\s+(?:sincerely|faithfully|truly))?|(?:yours\s+)?sincerely|cheers|best|lg|vg|mfg`
)

var (
	// goodbyes is a closing line at the end of a text: on a line of its own, or behind the last sentence.
	goodbyes = regexp.MustCompile(`(?i)(?:^|[.!?…]\s+)((?:` + byThanks + `(?:\s*,|\s+und|\s+and)?\s+)?(?:` + byGreets + `)|` + byOthers + `)\s*[,!.]?\s*(.*)$`)
	thanked  = regexp.MustCompile(`(?i)(?:^|[.!?…]\s+)` + byThanks + `\s*[,!.]?$`)
	yours    = regexp.MustCompile(`(?i)^(?:ihre?|eure?|deine?|your)\s+`)
	inEN     = regexp.MustCompile(`(?i)\b(?:the|and|you|your|we|our|is|are|of|with|will|this|regards|wishes|sincerely|yours|cheers|thanks)\b`)
	inDE     = regexp.MustCompile(`(?i)\b(?:der|die|das|und|ihr|ihre|euch|wir|ist|sind|mit|zu|sie|ich|nicht|den)\b|gr(?:ü|ue|u)(?:ß|ss)`)
)

// Goodbye takes the closing line off a text, and below it whoever writes. theirs is everything that may
// stand there: the name, the company, the signature. Anything else below, such as a PS, and the text stays.
func Goodbye(text, theirs string) (body, bye string) {
	theirs = strings.ToLower(theirs)
	who := func(l string) bool {
		for part := range strings.SplitSeq(yours.ReplaceAllString(l, ""), ",") {
			if part = strings.ToLower(strings.Trim(part, " \t*_-–.")); part != "" && !strings.Contains(theirs, part) {
				return false
			}
		}
		return true
	}
	ls := strings.Split(strings.TrimSpace(strings.ReplaceAll(text, "\r", "")), "\n")
	n := len(ls)
	for n > 1 && len(ls)-n < 8 && who(ls[n-1]) {
		n--
	}
	// Names are gone from the end; the closing line may itself look like one of them.
	for ; n <= len(ls); n++ {
		last := strings.TrimRight(ls[n-1], " \t")
		if m := goodbyes.FindStringSubmatchIndex(last); m != nil && who(last[m[4]:]) {
			return strings.TrimSpace(strings.Join(ls[:n-1], "\n") + "\n" + last[:m[2]]), last[m[2]:m[3]]
		}
		if n < len(ls) && thanked.MatchString(last) {
			return strings.TrimSpace(strings.Join(ls[:n], "\n")), ""
		}
	}
	return text, ""
}

// Ends splits a signature into the closing line it begins with, if it does, and who writes.
func Ends(signature string) (bye, rest string) {
	first, _, _ := strings.Cut(signature, "\n")
	if _, bye = Goodbye(first, first); bye == "" || !strings.HasPrefix(signature, bye) {
		return "", signature
	}
	return bye, strings.TrimLeft(signature[len(bye):], ",!. \t\n")
}

// Signature is a signature with another closing line.
func Signature(signature, bye string) string {
	if bye == "" {
		return signature
	}
	_, rest := Ends(signature)
	return strings.TrimSpace(bye + "\n" + rest)
}

// Tongue says whether a text is in German or English: "de", "en", or "" when it is not plain to see.
func Tongue(text string) string {
	de, en := len(inDE.FindAllString(text, -1)), len(inEN.FindAllString(text, -1))
	switch {
	case de > 2*en:
		return "de"
	case en > 2*de:
		return "en"
	}
	return ""
}

// ByeFor is the closing line for a mail in another language than the signature speaks, "" when it fits.
func ByeFor(lang, signature string) string {
	bye, _ := Ends(signature)
	if bye == "" || lang == "" || Tongue(bye) == lang {
		return ""
	}
	return map[string]string{"de": "Viele Grüße", "en": "Best regards"}[lang]
}
