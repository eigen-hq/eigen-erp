package form

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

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

func TestPiecesAreCutWherePeopleCut(t *testing.T) {
	r := &Reading{In: In{Words: "Dr. Karim Haddad, seit 3. März da. Mag Tee\nTel. abends"}}
	if got := strings.Join(r.Pieces(), "|"); got != "Dr. Karim Haddad|seit 3. März da|Mag Tee|Tel. abends" {
		t.Error(got)
	}
}
