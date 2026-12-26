package agent

import (
	"encoding/json"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-kit/ai"
)

// Numbers in an answer are copied by a model, digit by digit, and now and then one is wrong. A person who
// takes an account number or a sum from there cannot see that, so a rule compares them with what the model
// had read.

var (
	account = regexp.MustCompile(`\b[A-Z]{2}[0-9]{2}(?:[ \x{00a0}\x{202f}]?[A-Z0-9]){11,30}\b`)
	// money is a sum with its sign before or after it.
	money  = regexp.MustCompile(`(?:€|EUR|Euro)[ \x{00a0}\x{202f}]?(` + number + `)|(` + number + `)[ \x{00a0}\x{202f}]?(?:€|EUR\b|Euro\b)`)
	digits = regexp.MustCompile(number)
	exact  = regexp.MustCompile(`[.,][0-9]{1,2}$`)
	// field is a whole number in a tool's answer. Our tools say sums in cents: 118800 is 1,188 €.
	field = regexp.MustCompile(`[:\[,]\s*-?([0-9]{2,15})\b`)
)

const number = `[0-9]{1,3}(?:[.,'’ \x{00a0}\x{202f}][0-9]{3})+(?:[.,][0-9]{1,2})?|[0-9]+(?:[.,][0-9]{1,2})?`

// proof reads an answer against everything the model was given. A mistyped account number it puts right.
// doubt is what the model is asked where a sum or an account is nowhere to be found; empty: all is well.
func proof(said string, given []ai.Msg) (right, doubt string) {
	if said == "" {
		return said, ""
	}
	before, unseen := known(given)
	accounts, sums := map[string]bool{}, map[int64]bool(nil)
	var odd []string
	right = account.ReplaceAllStringFunc(said, func(s string) string {
		if len(accounts) == 0 {
			for _, m := range before {
				for _, n := range account.FindAllString(heard(m), -1) {
					accounts[bare(n)] = true
				}
			}
		}
		n, meant := bare(s), []string{}
		if accounts[n] {
			return s
		}
		for k := range accounts {
			if !sound(n) && sound(k) && near(k, n) {
				meant = append(meant, k)
			}
		}
		if len(meant) != 1 {
			odd = append(odd, s)
			return s
		}
		i := 0
		return strings.Map(func(r rune) rune { // the way it was written, in groups or not
			if r == ' ' || r == '\u00a0' || r == '\u202f' {
				return r
			}
			i++
			return rune(meant[0][i-1])
		}, s)
	})
	for _, x := range money.FindAllStringSubmatchIndex(right, -1) {
		if sums == nil {
			sums = sumsIn(before)
		}
		n := ""
		for i := 2; i < len(x); i += 2 {
			if x[i] >= 0 {
				n = right[x[i]:x[i+1]]
			}
		}
		if !found(n, sums) {
			odd = append(odd, strings.TrimSpace(right[x[0]:x[1]]))
		}
	}
	if len(odd) == 0 || unseen { // a picture or a PDF it read itself: nobody here knows what stands there
		return right, ""
	}
	return right, "[A rule wrote this, not the person, and they do not see it: " + strings.Join(slices.Compact(odd), ", ") + " is in nothing you were told or read here. If you copied it, look again at what the tool answered. If you added something up, let a tool do it or say what it is made of. Then write your whole answer again, without a word about this.]"
}

// known is what the model was given: the person's words, what it read, and what it had said before they
// answered. The first message tells it who it is, and what it said since they spoke proves nothing.
// unseen: a picture or a PDF it read itself is among it, and nobody here knows what stands there.
func known(given []ai.Msg) (before []ai.Msg, unseen bool) {
	asked := len(given) - 1
	for asked > 0 && given[asked].Role != "user" {
		asked--
	}
	for i, m := range given {
		if m.Role != "system" && (m.Role != "assistant" || i < asked) {
			before = append(before, m)
			unseen = unseen || slices.ContainsFunc(m.Files, func(f ai.File) bool { return !strings.HasPrefix(f.Mime, "text/") })
		}
	}
	return before, unseen
}

// sumsIn are the numbers in there, in cents, each with whether it was written as money is.
func sumsIn(before []ai.Msg) map[int64]bool {
	sums := map[int64]bool{}
	for _, m := range before {
		for _, n := range digits.FindAllString(heard(m), -1) {
			c := cents(n)
			sums[c] = sums[c] || exact.MatchString(n)
		}
		if m.Role != "tool" {
			continue
		}
		for _, n := range field.FindAllStringSubmatch(heard(m), -1) {
			c, _ := strconv.ParseInt(n[1], 10, 64)
			sums[c] = sums[c] || c >= 1000 // what is smaller is as likely a number of something
		}
	}
	return sums
}

// heard is a message as the model had it.
func heard(m ai.Msg) string {
	s := m.Text
	for _, f := range m.Files {
		if strings.HasPrefix(f.Mime, "text/") || json.Valid(f.Data) {
			s += "\n" + string(f.Data)
		}
	}
	return s
}

func bare(s string) string {
	return strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "").Replace(s)
}

// sound says whether the check digits of an account number are right (ISO 13616).
func sound(n string) bool {
	if len(n) < 15 {
		return false
	}
	var b strings.Builder
	for _, r := range n[4:] + n[:4] {
		if r >= 'A' {
			b.WriteString(strconv.Itoa(int(r-'A') + 10))
		} else {
			b.WriteRune(r)
		}
	}
	x, ok := new(big.Int).SetString(b.String(), 10)
	return ok && new(big.Int).Mod(x, big.NewInt(97)).Int64() == 1
}

// near says whether two of the same length differ in three places at most.
func near(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	n := 0
	for i := range len(a) {
		if a[i] != b[i] {
			n++
		}
	}
	return n <= 3
}

// cents reads a sum in any country's way: what has one or two digits behind its last mark are the cents.
func cents(s string) int64 {
	whole, part := s, exact.FindString(s)
	if part != "" {
		whole, part = s[:len(s)-len(part)], part[1:]
	}
	var b strings.Builder
	for _, r := range whole {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	n, err := strconv.ParseInt(b.String()+(part + "00")[:2], 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// found says whether a sum was heard, is a heard one made round, or is made of two that were. sums tells
// of each number whether it was written with its cents, as money is: a day or a count adds to nothing.
func found(s string, sums map[int64]bool) bool {
	c := cents(s)
	if _, ok := sums[c]; ok || c == 0 {
		return true
	}
	unit := int64(1)
	for !exact.MatchString(s) && c%(unit*10) == 0 {
		unit *= 10
	}
	for h, whole := range sums {
		if d := h - c; d > -unit && d < unit || whole && (sums[c-h] || sums[c+h]) {
			return true
		}
	}
	return false
}
