// Package words holds text people read, in the languages the apps speak.
package words

import (
	"bytes"
	"strings"
)

// T is one text in both languages.
type T struct{ De, En string }

// In answers the text in lang ("de" or "en"), else in the other one.
func (t T) In(lang string) string {
	if (lang == "de" && t.De != "") || t.En == "" {
		return t.De
	}
	return t.En
}

// Marks around a text kept in both languages: private characters no text of a person has.
const both, or, end = "\uE000", "\uE001", "\uE002"

// Both is the text to keep where nobody knows yet who will read it, such as the title of a card a rule
// makes. Whoever reads it gets it in their language: every way out of an app goes through Read.
func (t T) Both() string {
	if t.De == t.En || t.De == "" || t.En == "" {
		return t.In("de")
	}
	return both + Read(t.De, "de") + or + Read(t.En, "en") + end
}

// Read puts what was kept with Both into one language. Marks that are no pair stay what they are: text.
func Read(s, lang string) string {
	if !strings.Contains(s, both) {
		return s
	}
	parts := strings.Split(s, both)
	var out strings.Builder
	out.WriteString(parts[0])
	for _, p := range parts[1:] {
		de, rest, ok := strings.Cut(p, or)
		en, after, whole := strings.Cut(rest, end)
		if !ok || !whole {
			out.WriteString(both + p)
			continue
		}
		out.WriteString(T{de, en}.In(lang) + after)
	}
	return out.String()
}

// ReadJSON does the same in every string of a JSON text. A mark somebody sent in is never taken together
// with one in another string, so the text stays JSON.
func ReadJSON(raw []byte, lang string) []byte {
	if !bytes.Contains(raw, []byte(both)) {
		return raw
	}
	out := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); {
		from := i
		if raw[i] != '"' {
			for i < len(raw) && raw[i] != '"' {
				i++
			}
			out = append(out, raw[from:i]...)
			continue
		}
		for i++; i < len(raw) && raw[i] != '"'; i++ {
			if raw[i] == '\\' {
				i++
			}
		}
		i = min(i+1, len(raw))
		out = append(out, Read(string(raw[from:i]), lang)...)
	}
	return out
}

func (t T) Empty() bool { return t.De == "" && t.En == "" }

// Pick finds the first language of an Accept-Language header the apps speak.
func Pick(accept string) string {
	for _, p := range strings.Split(strings.ToLower(accept), ",") {
		switch strings.TrimSpace(p)[:min(2, len(strings.TrimSpace(p)))] {
		case "de":
			return "de"
		case "en":
			return "en"
		}
	}
	return "en"
}
