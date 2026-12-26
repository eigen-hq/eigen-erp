package agent

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
)

// A model fills a form to its end. Asked back, and given half an answer, it writes the other half as if
// somebody had said it, and then it stands there as a fact. So what it wants to keep is held against what
// it was told and what it read. The first time it is asked to leave out what nobody said. Where it stays
// with it, because it follows from what they said, it is kept, and the person sees that it is assumed.
// A person's own assistant does not show its talk: there only the operation's own words ask for this.

var nobodySaid = func(fields []string) error {
	l := strings.Join(fields, ", ")
	return fault.New(422, "nobody-said",
		"Noch nichts geändert. | Was in "+l+" steht, hat niemand gesagt, und nichts Gelesenes zeigt es. | Lass es weg oder frag in einem Satz danach.",
		"Nothing was changed yet. | Nobody said what you put into "+l+", and nothing you read here shows it. | Leave it out: an empty field is right where nobody said anything. If they need it, ask them in one sentence. Only if it follows from what they said, call it again just like this: it is marked for them as assumed.")
}

// invented are the fields of a call whose content is nowhere in what the model was given, with their
// content as a person reads it.
func invented(o *op.Op, args json.RawMessage, given []ai.Msg) (fields, values []string) {
	if o == nil || o.Kind != op.Write || len(o.Said)+len(o.Retold) == 0 {
		return nil, nil
	}
	var in map[string]any
	if json.Unmarshal(args, &in) != nil {
		return nil, nil
	}
	before, unseen := known(given)
	if unseen {
		return nil, nil
	}
	var b strings.Builder
	for _, m := range before {
		b.WriteString(heard(m) + "\n")
	}
	t := told{text: folded(b.String()), sums: sumsIn(before)}
	t.digits = nodigit.ReplaceAllString(t.text, "")
	odd := func(name string, v any, ok func(string) bool) {
		l, many := v.([]any)
		if !many {
			l = []any{v}
		}
		for _, v := range l {
			s, said := "", true
			switch v := v.(type) {
			case string:
				s, said = strings.TrimSpace(v), ok(v)
			case float64: // whole cents
				s = strings.TrimSuffix(strconv.FormatFloat(v/100, 'f', 2, 64), ".00") + " €"
				said = t.said(s)
			}
			if !said {
				values = append(values, s)
				if !slices.Contains(fields, name) {
					fields = append(fields, name)
				}
			}
		}
	}
	for _, n := range o.Said {
		odd(n, in[n], t.said)
	}
	for _, n := range o.Retold {
		odd(n, in[n], t.retold)
	}
	return fields, values
}

// meant is the operation a call is for, and what goes into it, also where it goes through useMore.
func (a *Agent) meant(c ai.Call) (*op.Op, json.RawMessage) {
	var in struct {
		Tool  string          `json:"tool"`
		Input json.RawMessage `json:"input"`
	}
	if c.Name == useMore && json.Unmarshal(c.Args, &in) == nil {
		return a.R.Get(in.Tool), in.Input
	}
	return a.R.Get(c.Name), c.Args
}

// told is all the model was given: folded, its digits alone, and the sums in it.
type told struct {
	text, digits string
	sums         map[int64]bool
}

var (
	folds     = strings.NewReplacer("ä", "a", "ö", "o", "ü", "u", "ß", "ss", "é", "e", "è", "e", "á", "a", "ç", "c")
	nodigit   = regexp.MustCompile(`[^0-9]+`)
	inWords   = regexp.MustCompile(`[\pL\d]+`)
	figure    = regexp.MustCompile(`^[+0-9 ()/.-]+$`)
	sum       = regexp.MustCompile(`^(?:€|eur) ?([0-9.,’\x27 ]+)$|^([0-9.,’\x27 ]+?) ?(?:€|eur|euro)$`)
	link      = regexp.MustCompile(`^(?:https?://)?(?:www\.)?([^/\s]+\.[^/\s]+)`)
	manyWords = regexp.MustCompile(`tausend|hundert|zwanzig|dreissig|vierzig|funfzig|sechzig|siebzig|achtzig|neunzig|million|\bmio|thousand|hundred|\d ?k\b|\bk ?€`)
)

func folded(s string) string { return folds.Replace(strings.ToLower(s)) }

// said: a name, an address, a number. All of it was named.
func (t told) said(v string) bool {
	v = folded(strings.TrimSpace(v))
	switch {
	case v == "" || strings.Contains(t.text, v):
		return true
	case strings.Contains(v, "@"):
		return false
	case figure.MatchString(v):
		d := nodigit.ReplaceAllString(v, "")
		return strings.Contains(t.digits, d[max(0, len(d)-7):]) // +49 171 and 0171 are one number
	}
	if m := sum.FindStringSubmatch(v); m != nil {
		return manyWords.MatchString(t.text) || found(m[1]+m[2], t.sums) // "sixty thousand" is not counted here
	}
	if m := link.FindStringSubmatch(v); m != nil && !strings.Contains(v, " ") {
		return strings.Contains(t.text, m[1])
	}
	hit, all := t.hits(v)
	return hit == all
}

// retold: something in the model's own words. Enough of it goes back to theirs.
func (t told) retold(v string) bool {
	hit, all := t.hits(folded(v))
	return hit*5 >= all*2
}

// hits counts the words that say something, and those of them that begin like one that was heard.
func (t told) hits(v string) (hit, all int) {
	for _, w := range inWords.FindAllString(v, -1) {
		if len(w) < 4 && !strings.ContainsAny(w, "0123456789") || slices.Contains(little, w) {
			continue
		}
		all++
		if strings.Contains(t.text, w[:min(len(w), 5)]) {
			hit++
		}
	}
	return hit, all
}

// little are the longer words that say nothing by themselves, and the forms of a company.
var little = strings.Fields("aber alle also auch beim dann dass dein deine denn diese dieser doch eine einem einen einer eines etwa fuer haben hatte ihre ihrem ihren ihrer immer kann mehr mich mein meine nach nicht noch oder ohne sein seine sich sind uber unser unsere vom wenn werden will wird wollen wurde zwischen about also from have into more that their them they this wants were what when will with would your gmbh haftungsbeschrankt")
