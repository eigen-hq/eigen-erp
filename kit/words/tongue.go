package words

import (
	"regexp"
	"strings"
)

// Which of the two languages somebody writes in, told by the small words no sentence does without. It is
// for what people write to an app: a few words, a name, a number. Where they do not tell, it says so.

var (
	german  = few(`der die das den dem des ein eine einen einem einer und oder aber nicht kein keine keinen ist sind war waren wird werden wurde kann kannst können könntest du dir dich dein deine sie ihnen ihr ihre wir uns unser unsere unseren ich mir mich mein meine es er ihm ihn auf für mit von vom bei beim zu zum zur aus nach über wenn dass ob wie wo wann wer wen wem was warum wieso welche welcher welches welchen noch auch nur schon sehr gern bitte danke heute morgen gestern dann doch mal habe hast hat haben hatte gibt geht möchte würde soll sollen sollst muss viel viele alle alles jetzt hier diese dieser dieses diesen seit bis offen offene offenen schreib schick mach zeig erstelle lege leg ja nein nichts euch euer eure eurer eurem euren schuldet schulden bezahlt zahlt geld kunde kunden kundin rechnung rechnungen angebot angebote termin termine mahnung zahlung monat woche jahr`)
	english = few(`the and or but not no is are were be been being would could can you your yours we us our my me it its he she they them their this that these those of for with from by at to on as if when where who whom whose what which why how there here have has had do does did done doing let please thanks thank yes just only which out about today tomorrow yesterday much many any some should shall may need want than more all open owe owes write send show make give tell get nothing money customer customers invoice invoices quote quotes bill bills remind reminder payment paid meeting month week year`)
	// noun are the German ones among them that are written large anywhere.
	noun = few(`geld kunde kunden kundin rechnung rechnungen angebot angebote termin termine mahnung zahlung monat woche jahr`)
	// elsewhere are words that show a third language, which is the model's to answer in.
	elsewhere = few(`le les une est sont pour avec dans nous vous quel quelle quelles combien où qui que el los las una por para con cuánto cuanto qué quién está están il lo gli della sono quanto chi che per non het een niet zijn wij ons hoeveel voor met aan ook nog wat wie heeft hebben um uma não são quem você jest są nie czy ile dla kto bir ve için ne kaç mi`)

	aLetterWord = regexp.MustCompile(`\p{L}+`)
	// passed on are quotes, links and addresses: they are in the language of whoever wrote them.
	passedOn = regexp.MustCompile(`„[^“”\n]*[“”]|“[^”\n]*”|"[^"\n]*"|«[^»\n]*»|»[^«\n]*«|\[[^\]\n]*\]\([^)\n]*\)|https?://\S+|\S+@\S+|(?m:^\s*>.*$)`)
	sentence = regexp.MustCompile(`[^.!?:;\n]+`)
)

func few(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

func shows(s string) (de, en int) {
	third := 0
	for _, x := range aLetterWord.FindAllStringIndex(s, -1) {
		w := s[x[0]:x[1]]
		low := strings.ToLower(w)
		before := strings.TrimSpace(s[:x[0]])
		// Large in the middle of a sentence is a name, "The Coffee Company", or a German noun.
		if w != low && low != "i" && before != "" && !strings.ContainsAny(before[len(before)-1:], ".!?:;") && !noun[low] {
			continue
		}
		if low == "was" && before != "" && en > 0 { // "What was the sum?"
			continue
		}
		switch {
		case german[low], strings.ContainsAny(low, "äß"):
			de++
		case english[low]:
			en++
		}
		if elsewhere[low] {
			third++
		}
	}
	if third > 1 && third >= max(de, en) {
		return 0, 0
	}
	return de, en
}

func plain(de, en int) string {
	switch {
	case de > 3*en:
		return "de"
	case en > 3*de:
		return "en"
	}
	return ""
}

// Tongue is the language a text is in as a whole, "de" or "en", and "" where it does not plainly show. What
// it quotes does not count.
func Tongue(text string) string {
	de, en := shows(passedOn.ReplaceAllString(text, " "))
	if de+en < 2 {
		return ""
	}
	return plain(de, en)
}

// Asked is the language somebody asks in. A text they pass on stands before or after their own words, so the
// first and the last sentence that show a language must show the same one.
func Asked(text string) string {
	first, last := "", ""
	for _, s := range sentence.FindAllString(passedOn.ReplaceAllString(text, " "), -1) {
		if l := plain(shows(s)); l != "" {
			if first == "" {
				first = l
			}
			last = l
		}
	}
	if first != last {
		return ""
	}
	return first
}
