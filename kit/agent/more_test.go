package agent

import (
	"context"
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

// TestProof: what a rule can tell about the numbers in an answer.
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
