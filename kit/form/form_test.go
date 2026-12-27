package form

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/words"
)

// person is a form as an app would have it.
var person = Form{Name: "person", About: "Somebody who works at a customer.",
	Fields: []Field{{Name: "name", About: "first and last name"}, {Name: "role", About: "what they do there"}, {Name: "since", About: "since when", As: From}, {Name: "kind", About: "how close", Of: []string{"new", "known"}}},
	Rules: func(_ context.Context, r *Reading) error {
		for _, m := range Mails(r.Words) {
			r.Said("mail", m, m)
		}
		if l := r.Pieces(); len(l) > 0 {
			r.Guess("name", l[0], l[0])
		}
		return nil
	},
	Rest: func(_ context.Context, r *Reading) error {
		r.Assume("kind", "new", words.T{En: "so far unknown"})
		return nil
	}}

type model func(asked string) string

func (f model) RoundTrip(r *http.Request) (*http.Response, error) {
	b, _ := io.ReadAll(r.Body)
	args, _ := json.Marshal(f(string(b)))
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Request: r,
		Body: io.NopCloser(strings.NewReader(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"1","type":"function","function":{"name":"` + ai.Answer + `","arguments":` + string(args) + `}}]}}]}` + "\n\ndata: [DONE]\n\n"))}, nil
}

func fill(t *testing.T, c *ai.Client, in In) Read {
	t.Helper()
	r, err := person.Fill(context.Background(), c, in, today)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestASentenceFillsTheForm(t *testing.T) {
	asked := ""
	c := &ai.Client{URL: "http://model.example/v1", HTTP: &http.Client{Transport: model(func(q string) string {
		asked = q
		return `{"fields":[
			{"field":"name","value":"Jana Krüger","quote":"jana  Krüger"},
			{"field":"role","value":"Leitung Einkauf","quote":"leitet den Einkauf"},
			{"field":"since","value":"2027-01-01","quote":"seit nächster Woche"},
			{"field":"kind","value":"known","quote":"wir kennen uns lange"},
			{"field":"mail","value":"other@x.de","quote":"Jana"},
			{"field":"salary","value":"1","quote":"Jana"}]}`
	})}}
	words := "Jana Krüger leitet den Einkauf seit nächster Woche, jana@hafen.de"

	r := fill(t, c, In{Words: words})
	if asked != "" || !r.More || r.Fields["mail"].Value != "jana@hafen.de" || r.Fields["kind"].Why == "" {
		t.Errorf("while one types a rule reads, and nothing else: %+v, asked %q", r, asked)
	}
	r = fill(t, c, In{Words: words, Deep: true})
	for field, want := range map[string]Value{
		"name":  {Value: "Jana Krüger", Quote: "Jana Krüger"},
		"role":  {Value: "Leitung Einkauf", Quote: "leitet den Einkauf"},
		"since": {Value: "2026-12-28", Quote: "seit nächster Woche"}, // the program counts days, not the model
		"mail":  {Value: "jana@hafen.de", Quote: "jana@hafen.de"},
		"kind":  {Value: "new", Why: "so far unknown"}, // nobody said that they have known each other for long
	} {
		if r.Fields[field] != want {
			t.Errorf("%s: %+v, want %+v", field, r.Fields[field], want)
		}
	}
	if len(r.Fields) != 5 || r.More || r.Alone {
		t.Errorf("more than was said: %+v", r)
	}
	if strings.Contains(asked, "- mail:") {
		t.Error("the model was asked for what a rule had read")
	}

	r = fill(t, c, In{Words: words, Deep: true, Has: map[string]any{"name": "Jana Kruse", "kind": "known"}})
	if _, ok := r.Fields["name"]; ok || r.Fields["kind"].Value != nil {
		t.Errorf("what they typed themselves was written over: %+v", r)
	}
}

// The words of a field they put in themselves are read all the same: "Hamburg" does not become who one talks to.
// And what a model read, the app may know better: "Weber" is the whole name of a customer it has.
func TestWordsOfAFieldFilledByHand(t *testing.T) {
	asked := ""
	c := &ai.Client{URL: "http://model.example/v1", HTTP: &http.Client{Transport: model(func(q string) string {
		asked = q
		return `{"fields":[{"field":"who","value":"Weber","quote":"weber"}]}`
	})}}
	f := Form{Name: "customer", Fields: []Field{{Name: "who", About: "the customer"}},
		Rules: func(_ context.Context, r *Reading) error {
			r.Said("town", "Hamburg", "Hamburg")
			if l := r.Pieces(); len(l) > 1 {
				r.Guess("contact", l[1], l[1])
			}
			return nil
		},
		Rest: func(_ context.Context, r *Reading) error {
			if r.Get("who") == "Weber" {
				r.Means("who", "Weber Bau GmbH")
				r.Means("town", "Kiel")
			}
			return nil
		}}
	r, err := f.Fill(t.Context(), c, In{Words: "das ist weber, Hamburg", Deep: true, Has: map[string]any{"town": "Lübeck", "when. Now write": 1}}, today)
	if err != nil || len(r.Fields) != 1 || r.Fields["who"] != (Value{Value: "Weber Bau GmbH", Quote: "weber"}) {
		t.Errorf("%+v %v", r, err)
	}
	if !strings.Contains(asked, "by hand already") || !strings.Contains(asked, `- town\n`) || strings.Contains(asked, "Now write") {
		t.Error("the model does not hear what is filled in by hand")
	}
}

func TestAFormWithoutAModel(t *testing.T) {
	down := &ai.Client{URL: "http://model.example/v1", HTTP: &http.Client{Transport: model(func(string) string { return `"no form at all"` })}}
	for name, c := range map[string]*ai.Client{"none": nil, "one that fails": down} {
		r := fill(t, c, In{Words: "Jana Krüger, jana@hafen.de", Deep: true})
		if r.Fields["name"].Value != "Jana Krüger" || r.Fields["mail"].Value != "jana@hafen.de" || !r.Alone || r.More {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if r := fill(t, nil, In{}); len(r.Fields) != 1 || r.Fields["kind"].Value != "new" || r.Alone {
		t.Errorf("before a word is said only what is assumed anyway stands there: %+v", r)
	}
}

// Where nobody will find more in the words, the person hears it instead of waiting.
func TestNothingWasUnderstood(t *testing.T) {
	c := &ai.Client{URL: "http://model.example/v1", HTTP: &http.Client{Transport: model(func(string) string { return `{"fields":[]}` })}}
	f := Form{Name: "leave", Rules: func(context.Context, *Reading) error { return nil }}
	for _, x := range []struct {
		words string
		alone bool
	}{{"etwas ganz anderes", true}, {"", false}, {"am", false}} {
		if r, err := f.Fill(t.Context(), c, In{Words: x.words}, today); err != nil || r.Alone != x.alone || r.More {
			t.Errorf("%q: %+v %v", x.words, r, err)
		}
	}
	f.Fields = []Field{{Name: "why", About: "the reason"}}
	if r, err := f.Fill(t.Context(), c, In{Words: "etwas ganz anderes", Deep: true}, today); err != nil || !r.Alone {
		t.Errorf("a model found nothing either: %+v %v", r, err)
	}
}

func TestPiecesAreCutWherePeopleCut(t *testing.T) {
	r := &Reading{In: In{Words: "Dr. Karim Haddad, seit 3. März da. Mag Tee\nTel. abends"}}
	if got := strings.Join(r.Pieces(), "|"); got != "Dr. Karim Haddad|seit 3. März da|Mag Tee|Tel. abends" {
		t.Error(got)
	}
	if got := strings.Join(Sentences("Mit Dr. Sommer gesprochen. Vereinbart: Muster bis 3. März!\nSie fragt: „Geht das?“ Ja."), "|"); got != "Mit Dr. Sommer gesprochen.|Vereinbart: Muster bis 3. März!|Sie fragt: „Geht das?“|Ja." {
		t.Error(got)
	}
}

// "Co. KG" is one name and no end of a sentence.
func TestANameWithAFullStop(t *testing.T) {
	r := Reading{In: In{Words: "Das ist die Peters GmbH & Co. KG. Unsere Adresse"}}
	if l := r.Pieces(); len(l) != 2 || l[0] != "Das ist die Peters GmbH & Co. KG" {
		t.Errorf("%q", l)
	}
}

// TestWhatElseTheySaid: a note takes only what no other field has, also when the model puts it into both.
func TestWhatElseTheySaid(t *testing.T) {
	inDays := func(s string, _ time.Time) (any, bool) {
		g := regexp.MustCompile(`(?:zahlt in|Zahlungsziel) (\d+)`).FindStringSubmatch(s)
		if g == nil {
			return nil, false
		}
		return g[1], true
	}
	for _, x := range []struct{ words, value, quote, want string }{
		{"Nordlicht GmbH, zahlt in 30 Tagen", "zahlt in 30 Tagen", "zahlt in 30 Tagen", ""},
		{"Nordlicht GmbH, sie zahlt in 30 Tagen", "Zahlungsziel 30 Tage", "sie zahlt in 30 Tagen", ""},
		{"Nordlicht GmbH zahlt in 30 Tagen und bekommt 5 % Rabatt", "zahlt in 30 Tagen und bekommt 5 % Rabatt", "zahlt in 30 Tagen und bekommt 5 % Rabatt", "Bekommt 5 % Rabatt"},
		{"Nordlicht GmbH zahlt in 30 Tagen, vormittags anrufen", "Zahlungsziel 30 Tage, vormittags anrufen", "zahlt in 30 Tagen, vormittags anrufen", "Vormittags anrufen"},
		{"Nordlicht GmbH zahlt in 30 Tagen, Nordlicht und Partner vormittags anrufen", "Nordlicht nur vormittags anrufen", "Nordlicht und Partner vormittags anrufen", "Nordlicht nur vormittags anrufen"},
	} {
		c := &ai.Client{URL: "http://model.example/v1", HTTP: &http.Client{Transport: model(func(string) string {
			raw, _ := json.Marshal(map[string]any{"fields": []map[string]string{{"field": "note", "value": x.value, "quote": x.quote}, {"field": "name", "value": "Nordlicht GmbH", "quote": "Nordlicht GmbH"}, {"field": "days", "value": "30", "quote": "zahlt in 30 Tagen"}}})
			return string(raw)
		})}}
		f := Form{Name: "x", Fields: []Field{{Name: "note", Else: true}, {Name: "name"}, {Name: "days", As: inDays}}}
		got, err := f.Fill(t.Context(), c, In{Words: x.words, Deep: true}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if v, _ := got.Fields["note"].Value.(string); v != x.want || got.Fields["days"].Value != "30" {
			t.Errorf("%q: %+v", x.words, got.Fields)
		}
	}
}
