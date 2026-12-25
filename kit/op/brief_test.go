package op

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

func TestWhatAnAIReads(t *testing.T) {
	r := New(nil)
	r.Zone, _ = time.LoadLocation("Europe/Berlin")
	type boat struct {
		ID    int64          `json:"id"`
		Name  string         `json:"name"`
		At    string         `json:"at"`
		Note  string         `json:"note"`
		Dry   bool           `json:"dry"`
		Tags  []string       `json:"tags"`
		Heads map[string]any `json:"heads"`
		Rows  [][]string     `json:"rows"`
	}
	type boats struct {
		Boats []boat `json:"boats"`
		Lost  []boat `json:"lost"`
		Chart []int  `json:"chart"`
		More  *boat  `json:"more"`
	}
	Add(r, Op{Name: "listBoats", About: "Boats.", Title: words.T{En: "See boats"}, Kind: Read, Brief: Short(func(_ context.Context, b boats) any {
		b.Chart = nil
		return map[string]any{"boats": b.Boats, "lost": b.Lost, "more": b.More}
	})}, func(context.Context, struct{}) (boats, error) {
		return boats{Chart: []int{1, 2}, Boats: []boat{{ID: 1, Name: `Alba, "die" {Schöne}: [1]\`, At: "2026-07-25T09:34:40.252Z", Heads: map[string]any{"from": map[string]any{"address": ""}, "to": []string{}}, Rows: [][]string{{"a", ""}, {}}},
			{ID: 2, Note: "2026-12-25T09:34:40Z was the day", Name: words.T{De: "Boot", En: "Boat"}.Both()}}}, nil
	})
	r.ByName, r.People = true, func(context.Context) (here, left []who.Person, err error) {
		return []who.Person{{Sub: "77aa", Name: "Ida Brandt"}, {Sub: "1", Name: "Ben"}, {Sub: "2", Name: "Ben"}}, []who.Person{{Sub: "9", Name: "Mara"}}, nil
	}
	ctx := who.With(t.Context(), who.Person{Sub: "1", Via: who.Assistant, Lang: "en"})
	_, got, err := r.Tell(ctx, "listBoats", nil)
	want := `{"boats":[{"id":1,"name":"Alba, \"die\" {Schöne}: [1]\\","at":"2026-07-25T11:34:40+02:00","dry":false,"rows":[["a",""],[]]},{"id":2,"name":"Boat","note":"2026-12-25T09:34:40Z was the day","dry":false}],"lost":[],"more":null}`
	if err != nil || string(got) != want {
		t.Errorf("%v\n got %s\nwant %s", err, got, want)
	}
	if x, _ := r.Read(ctx, "", map[string]any{"sub": "77aa", "for": "77aa", "to": []string{"9", "1", "x"}}); string(x) != `{"for":"Ida Brandt","sub":"77aa","to":["Mara","1","x"]}` {
		t.Errorf("names: %s", x)
	}
	for _, s := range []string{`{}`, `[]`, `3`, `"x"`, `null`, `{"a":{"b":{"c":""}},"d":[{"e":null}]}`} {
		x, err := r.Read(ctx, "", json.RawMessage(s))
		if !json.Valid(x) || err != nil {
			t.Errorf("%s: %s %v", s, x, err)
		}
	}
	// A page gets everything.
	if out, err := r.Run(ctx, "listBoats", nil); err != nil || len(out.(boats).Chart) != 2 {
		t.Errorf("%+v %v", out, err)
	}
}
