package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// TestTalk goes through one answer: the model finds what is rare in the list, learns what it takes, does
// it, and looks again where a sum is nowhere to be found.
func TestTalk(t *testing.T) {
	b := newBench(t)
	type line struct {
		Title string `json:"title"`
	}
	type in struct {
		Year  int    `json:"year"`
		Lines []line `json:"lines,omitempty"`
		Note  string `json:"note,omitempty"`
	}
	ran := 0
	op.Add(b.R, op.Op{Name: "closeYear", Kind: op.Write, Rare: true, Title: words.T{De: "Jahr abgeschlossen", En: "Closed the year"}, About: "Closes a year. Long words about how."},
		func(_ context.Context, in in) (map[string]any, error) {
			ran++
			return map[string]any{"year": in.Year, "gross": 1234.50}, nil
		})
	op.Add(b.R, op.Op{Name: "listYears", Kind: op.Read, Rare: true, Title: words.T{De: "Jahre ansehen", En: "See years"}, About: "Lists the years."},
		func(context.Context, struct {
			Open bool `json:"open,omitempty"`
		}) (map[string]any, error) {
			return map[string]any{"years": 3}, nil
		})
	me := as(t.Context(), "ida")
	talk, err := b.R.DB.Insert(me, "kit_talk", store.Set{"sub": "ida", "title": "x", "ref": "", "at": store.Now(), "last_at": store.Now()})
	b.must(err)
	b.must(b.keep(me, talk, body{Msg: ai.Msg{Role: "user", Text: "Schließ das Jahr ab."}}))
	b.model.say = []any{
		M{"useMore": M{"tool": "listYears"}},
		M{"useMore": M{"tool": "closeYear"}},
		M{"useMore": M{"tool": "closeYear", "input": M{"year": "last"}}},
		M{"useMore": M{"tool": "closeYear", "input": M{"year": 2025}}},
		"Fertig, es waren 1.243,50 €.",
		"Fertig, es waren 1.234,50 €.",
	}
	b.must(b.turn(me, talk, who.From(me), ""))
	turns, err := b.turns(me, talk)
	b.must(err)
	got := turns[1]
	var steps []string
	for _, s := range got.Steps {
		steps = append(steps, s.Op+map[bool]string{true: "", false: "!"}[s.OK])
	}
	if ran != 1 || got.Text != "Fertig, es waren 1.234,50 €." || strings.Join(steps, " ") != "listYears closeYear! closeYear" || got.Steps[2].Title != "Jahr abgeschlossen" {
		t.Fatalf("%d, %+v", ran, got)
	}
	first, last := b.model.got[0], b.model.got[len(b.model.got)-1]
	if strings.Contains(first, `"name":"closeYear"`) || !strings.Contains(first, `closeYear(year, lines?: [{…}], note?): Closes a year.`) || strings.Contains(first, "Long words") {
		t.Errorf("the list: %s", first)
	}
	if !strings.Contains(last, "1.243,50 € is in nothing") || !strings.Contains(b.model.got[2], "this is what it takes") || !strings.Contains(b.model.got[3], `\"takes\"`) {
		t.Errorf("what it was told: %s", last)
	}
}

// TestTheirLanguage: a talk is in the language of who writes, the page's counts only where their words do not tell.
// A task the program gives is in no language of theirs, so there the page's does.
func TestTheirLanguage(t *testing.T) {
	b := newBench(t)
	me := who.With(t.Context(), who.Person{Sub: "ida", Via: who.Page, Lang: "en"})
	talk, err := b.R.DB.Insert(me, "kit_talk", store.Set{"sub": "ida", "title": "x", "ref": "", "at": store.Now(), "last_at": store.Now()})
	b.must(err)
	b.must(b.keep(me, talk, body{Msg: ai.Msg{Role: "user", Text: "Weber"}}))
	b.model.say = []any{"Nichts.", "Nothing."}
	b.must(b.turn(me, talk, who.From(me), ""))
	if got := b.model.got[0]; !strings.Contains(got, "Write in the language they write to you in.") || !strings.Contains(got, "write in English.") || strings.Contains(got, "{{") {
		t.Errorf("a talk: %.900s", got)
	}
	_, err = b.Work(me, "tidy", "Look for what is open.", nil, 1)
	b.must(err)
	if got := b.model.got[1]; !strings.Contains(got, "Write in English.") || strings.Contains(got, "they write to you in") || strings.Contains(got, "{{") {
		t.Errorf("a task: %.900s", got)
	}
}

// TestAnswersInTheirLanguage: a rule tells which language they write in, and an answer in the other one is
// written once more before they have it.
func TestAnswersInTheirLanguage(t *testing.T) {
	for _, c := range []struct {
		asks []string // what they wrote, one after the other
		say  []any
		told string
		want string
	}{
		{[]string{"Who owes us money?"}, []any{"Drei Kunden schulden euch Geld.", "Three customers owe you money."}, "Write in English: they do.", "Three customers owe you money."},
		{[]string{"Who owes us money?"}, []any{"Three customers owe you money."}, "Write in English: they do.", "Three customers owe you money."},
		{[]string{"Who owes us money?", "Weber"}, []any{"Weber schuldet euch nichts.", "Weber owes you nothing, they are fine."}, "Write in English: they do.", "Weber owes you nothing, they are fine."},
		{[]string{"Wer schuldet uns Geld?"}, []any{"Three customers owe you money.", "Drei Kunden schulden euch Geld."}, "Write in German: they do.", "Drei Kunden schulden euch Geld."},
		{[]string{"Who owes us money?", "ja"}, []any{"It is done, and they have it."}, "Write in English: they do.", "It is done, and they have it."},
		// They say themselves which language it shall be: the model's to sort out.
		{[]string{"Wie heißt das auf Englisch?"}, []any{"What is it that we have?"}, "Write in the language they write to you in.", "What is it that we have?"},
	} {
		b := newBench(t)
		me := who.With(t.Context(), who.Person{Sub: "ida", Via: who.Page, Lang: "de"})
		talk, err := b.R.DB.Insert(me, "kit_talk", store.Set{"sub": "ida", "title": "x", "ref": "", "at": store.Now(), "last_at": store.Now()})
		b.must(err)
		for i, text := range c.asks {
			if i > 0 {
				b.must(b.keep(me, talk, body{Msg: ai.Msg{Role: "assistant", Text: "…"}}))
			}
			b.must(b.keep(me, talk, body{Msg: ai.Msg{Role: "user", Text: text}}))
		}
		b.model.say = c.say
		b.must(b.turn(me, talk, who.From(me), ""))
		turns, err := b.turns(me, talk)
		b.must(err)
		if got := turns[len(turns)-1].Text; got != c.want || !strings.Contains(b.model.got[0], c.told) || len(b.model.got) != len(c.say) {
			t.Errorf("%q: %q after %d calls", c.asks, got, len(b.model.got))
		}
	}
}

// TestAQuestionGetsNoCard: "Who owes us money?" lays out no reminder nobody asked for, and is not pushed to one.
func TestAQuestionGetsNoCard(t *testing.T) {
	for text, only := range map[string]bool{
		"who owes us money": true, "Who owes us money?": true, "Wer schuldet uns Geld?": true, "Was ist noch offen?": true, "Hallo, wie viel ist offen?": true,
		"Who owes us money? Remind them.": false, "Can you remind Weber?": false, "Kannst du Weber mahnen?": false, "Remind Weber": false, "Was soll ich Weber antworten?": false,
	} {
		b, sent := newBench(t), 0
		op.Add(b.R, op.Op{Name: "remind", Kind: op.Reach, Title: words.T{De: "Erinnert", En: "Reminded"}, About: "Reminds a customer."},
			func(context.Context, struct{}) (map[string]any, error) { sent++; return nil, nil })
		me := as(t.Context(), "ida")
		talk, err := b.R.DB.Insert(me, "kit_talk", store.Set{"sub": "ida", "title": "x", "ref": "", "at": store.Now(), "last_at": store.Now()})
		b.must(err)
		b.must(b.keep(me, talk, body{Msg: ai.Msg{Role: "user", Text: text}}))
		last := "Weber: Shall I / soll ich?"
		if only {
			b.model.say = []any{M{"remind": M{}}, last}
		} else {
			b.model.say = []any{M{"remind": M{}}, "Weber does."}
		}
		b.must(b.turn(me, talk, who.From(me), ""))
		held := strings.Contains(strings.Join(b.model.got, ""), "only-asked")
		if held != only || len(b.model.got) != 2 || only && sent != 0 {
			t.Errorf("%q: held %v, asked %d times, sent %d", text, held, len(b.model.got), sent)
		}
	}
}

// TestTalkKnowsItsCards: a person says yes on the card itself, and what is said next is not that it still waits.
func TestTalkKnowsItsCards(t *testing.T) {
	b := newBench(t)
	me := as(t.Context(), "ida")
	talk, err := b.R.DB.Insert(me, "kit_talk", store.Set{"sub": "ida", "title": "x", "ref": "", "at": store.Now(), "last_at": store.Now()})
	b.must(err)
	card := func(state string) int64 {
		id, err := b.R.DB.Insert(me, "proposal", store.Set{"kind": "x", "title": "{}", "state": state, "at": store.Now()})
		b.must(err)
		return id
	}
	done, open := card("done"), card("open")
	b.must(b.keep(me, talk, body{Msg: ai.Msg{Role: "user", Text: "Schreib allen."}}))
	b.must(b.keep(me, talk, body{Msg: ai.Msg{Role: "assistant", Text: "Die Mail wartet auf dein Ja."}, Cards: []int64{done, open, 999}}))
	b.must(b.keep(me, talk, body{Msg: ai.Msg{Role: "user", Text: "Ist sie raus?"}}))
	b.model.say = []any{"Ja."}
	b.must(b.turn(me, talk, who.From(me), ""))
	want := fmt.Sprintf("card %d: they said yes, it is done; card %d: waits for their yes; card 999: deleted.", done, open)
	if got := b.model.got[0]; !strings.Contains(got, want) {
		t.Errorf("what it was told: %s", got[max(0, len(got)-600):])
	}
	turns, err := b.turns(me, talk)
	b.must(err)
	if turns[2].Text != "Ist sie raus?" {
		t.Errorf("the person reads what was meant for the model: %q", turns[2].Text)
	}
}

// TestInvented: what nobody said is not kept as if somebody had. Asked once more, it is left out, or kept and marked.
func TestInvented(t *testing.T) {
	b := newBench(t)
	type in struct {
		Name   string   `json:"name,omitempty"`
		Phone  string   `json:"phone,omitempty"`
		Mails  []string `json:"mails,omitempty"`
		Site   string   `json:"site,omitempty"`
		Amount op.Cents `json:"amount,omitempty"`
		Text   string   `json:"text,omitempty"`
	}
	var kept []in
	about := op.Op{Name: "keepTalk", Kind: op.Write, Title: words.T{De: "Festgehalten", En: "Noted"}, About: "Keeps it.", Said: []string{"name", "phone", "mails", "site", "amount"}, Retold: []string{"text"}}
	op.Add(b.R, about, func(_ context.Context, in in) (in2 M, err error) { kept = append(kept, in); return M{"ok": true}, nil })
	given := []ai.Msg{
		{Role: "system", Text: "Muster & Söhne, 0999 1112223"},
		{Role: "user", Text: "Herr Kettler vom Fahrradladen rief an, 0171 234 56 78, dieter@kettler.example, siehe www.kettler.example. Er will seine Werkstatt größer machen, höchstens 60.000 €."},
		{Role: "assistant", Text: "Meinst du Dieter Kettler?"},
		{Role: "tool", Text: `{"company":"Müller Bau GmbH","amount":118850}`},
		{Role: "user", Text: "Ja."},
		{Role: "assistant", Text: "Ich trage Familie Sommer ein."},
	}
	for _, x := range []struct {
		args M
		odd  string
	}{
		{M{"name": "Dieter Kettler", "phone": "+49 171 2345678", "mails": []string{"Dieter@Kettler.example"}, "site": "https://kettler.example/", "amount": 6000000}, ""},
		{M{"name": "Mueller Bau", "amount": "1.188,50 €"}, "name"}, // written another way: a second look, and it stays
		{M{"name": "Müller Bau GmbH", "amount": "1.188,50 €"}, ""},
		{M{"name": "Familie Sommer", "amount": 750000}, "name amount"},
		{M{"phone": "0221 9876543", "mails": []string{"dieter@kettler.example", "info@kettler.example"}}, "phone mails"},
		{M{"phone": "0999 1112223"}, "phone"},
		{M{"text": "Herr Kettler möchte die Werkstatt vergrößern. Budget bis 60.000 €."}, ""},
		{M{"text": "Der Kunde war begeistert und bestellt nächste Woche drei Fenster samt Montage."}, "text"},
		{M{"name": "", "text": "Ja"}, ""},
	} {
		raw, _ := json.Marshal(x.args)
		if fields, _ := invented(b.R.Get("keepTalk"), raw, given); strings.Join(fields, " ") != x.odd {
			t.Errorf("%s: %v", raw, fields)
		}
	}

	me := as(t.Context(), "ida")
	talk, err := b.R.DB.Insert(me, "kit_talk", store.Set{"sub": "ida", "title": "x", "ref": "", "at": store.Now(), "last_at": store.Now()})
	b.must(err)
	b.must(b.keep(me, talk, body{Msg: ai.Msg{Role: "user", Text: "Halt fest: Kettler will die Werkstatt vergrößern."}}))
	b.model.say = []any{
		M{"keepTalk": M{"name": "Kettler", "amount": 5000000}},
		M{"keepTalk": M{"name": "Kettler"}},
		M{"keepTalk": M{"name": "Kettler", "phone": "0221 9876543"}},
		M{"keepTalk": M{"name": "Kettler", "phone": "0221 9876543"}},
		"Fertig.",
	}
	b.must(b.turn(me, talk, who.From(me), ""))
	turns, err := b.turns(me, talk)
	b.must(err)
	if s := turns[1].Steps; len(kept) != 2 || kept[0].Amount != 0 || len(s) != 2 || len(s[0].Assumed) != 0 || strings.Join(s[1].Assumed, "") != "0221 9876543" {
		t.Errorf("%+v %+v", kept, s)
	}
	if !strings.Contains(b.model.got[1], "Nobody said what you put into amount") {
		t.Error("it was not told why")
	}
}

// TestProof: what a rule can tell about the numbers in an answer.
func TestProof(t *testing.T) {
	const good = "NL91 ABNA 0417 1643 00"
	given := []ai.Msg{
		{Role: "system", Text: "It is 9,999.00 € o'clock."},
		{Role: "user", Text: "Bereite S-77 vor, höchstens 250 €"},
		{Role: "tool", Text: `{"iban":"NL91ABNA0417164300","other":"DE02120300000000202051","sum":1190.00,"net":1000.00,"days":14,"says":"Offen sind 8.734,21 €.","amount":118850,"items":[250000]}`},
	}
	for _, x := range []struct{ said, right, odd string }{
		{"Auf " + good + ".", "", ""},
		{"Auf NL91 ABNA 0417 1646 00.", "Auf " + good + ".", ""},
		{"Auf NL91ABNA0417164600.", "Auf NL91ABNA0417164300.", ""},
		{"Auf NL20 INGB 0001 2345 67.", "", "NL20 INGB"},
		{"1.190,00 € und 190 €, netto 1.000 €.", "", ""},
		{"€1,190.00 of about €8,700, at most €250", "", ""},
		{"Zusammen 9.924,21 €.", "", ""}, // two that were read
		{"Zusammen 11.924,21 €.", "", "11.924,21 €"},
		{"Es sind 1.109,00 €, nicht 1.190,00 €.", "", "1.109,00 €"},
		{"1.188,50 € und 2.500 €, zusammen 3.688,50 €.", "", ""}, // a tool says sums in cents
		{"In 14 Tagen, am 3. März 2026, 25 %.", "", ""},
		{"9.999 €", "", "9.999 €"}, // only where it is told who it is
	} {
		if x.right == "" {
			x.right = x.said
		}
		right, doubt := proof(x.said, given)
		if right != x.right || (doubt == "") != (x.odd == "") || !strings.Contains(doubt, x.odd) {
			t.Errorf("%s: %s, %s", x.said, right, doubt)
		}
	}
	// What stands in a picture nobody here has read.
	given = append(given, ai.Msg{Role: "user", Files: []ai.File{{Mime: "image/png", Data: []byte("x")}}})
	if _, doubt := proof("Da stehen 77,70 €.", given); doubt != "" {
		t.Error(doubt)
	}
}
