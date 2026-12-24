// Package words holds text people read, in the languages the apps speak.
package words

import "strings"

// T is one text in both languages.
type T struct{ De, En string }

// In answers the text in lang ("de" or "en"), else in the other one.
func (t T) In(lang string) string {
	if (lang == "de" && t.De != "") || t.En == "" {
		return t.De
	}
	return t.En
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
