package op

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

type task struct {
	Day    Day     `json:"day,omitempty"`
	At     *Time   `json:"at,omitempty" jsonschema:"when it starts"`
	Begins When    `json:"begins,omitempty"`
	For    Mate    `json:"for,omitempty"`
	Of     Whose   `json:"of,omitempty"`
	Boat   int64   `json:"boatId,omitempty"`
	Boats  []int64 `json:"boatIds,omitempty"`
	Text   string  `json:"text,omitempty" also:"q"`
	ID     int64   `json:"id,omitempty" named:"boatId"`
	Parts  []struct {
		Day Day `json:"day"`
	} `json:"parts,omitempty"`
	Change patch `json:"change,omitzero"`
}

// patch keeps what was said about a boat's place, and what was not.
type patch struct{ raw map[string]any }

type berth struct {
	Boat int64 `json:"boat,omitempty" named:"boatId"`
	Day  Day   `json:"day,omitempty"`
}

func (patch) Inner() reflect.Type             { return reflect.TypeFor[berth]() }
func (p patch) IsZero() bool                  { return p.raw == nil }
func (p patch) MarshalJSON() ([]byte, error)  { return json.Marshal(p.raw) }
func (p *patch) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, &p.raw) }

func TestSaid(t *testing.T) {
	r := New(nil)
	r.Zone, _ = time.LoadLocation("Europe/Berlin")
	r.People = func(context.Context) (here, left []who.Person, err error) {
		return []who.Person{{Sub: "1", Name: "Ida Brandt", Email: "ida@example.com"}, {Sub: "2", Name: "Ben Roth"}, {Sub: "3", Name: "Ben Weiß"}}, []who.Person{{Sub: "9", Name: "Mara Linde"}}, nil
	}
	r.Named("boatId", "name", func(_ context.Context, said string) (int64, error) {
		if said == "Albatros" {
			return 7, nil
		}
		return 0, fault.Missing("Dieses Boot", "This boat")
	})
	look, _ := jsonschema.For[berth](nil)
	Shape[patch](r, look)
	Add(r, Op{Name: "plan", About: "Plans.", Title: words.T{En: "Planned"}, Kind: Read}, func(_ context.Context, in task) (task, error) { return in, nil })
	ctx := who.With(t.Context(), who.Person{Sub: "1", Via: who.Page, Lang: "en"})
	for in, want := range map[string]string{
		`{"day":"2026-12-29"}`:                    `{"day":"2026-12-29"}`,
		`{"q":"Alba"}`:                            `{"text":"Alba"}`,
		`{"day":" 29.12.2026 "}`:                  `{"day":"2026-12-29"}`,
		`{"day":"December 29, 2026"}`:             `{"day":"2026-12-29"}`,
		`{"day":"2026-12-28T23:30:00Z"}`:          `{"day":"2026-12-29"}`, // the company's day
		`{"day":""}`:                              `{}`,
		`{"at":"2027-01-05 10:00"}`:               `{"at":"2027-01-05T09:00:00.000Z"}`,
		`{"at":"2027-07-05T10:00"}`:               `{"at":"2027-07-05T08:00:00.000Z"}`, // summer
		`{"at":"5.1.2027 um 15 Uhr"}`:             `{"at":"2027-01-05T14:00:00.000Z"}`,
		`{"at":"January 5, 2027 3 pm"}`:           `{"at":"2027-01-05T14:00:00.000Z"}`,
		`{"at":"2027-01-05T10:00:00+01:00"}`:      `{"at":"2027-01-05T09:00:00.000Z"}`,
		`{"at":null}`:                             `{}`,
		`{"change":{"boat":"Albatros","day":""}}`: `{"change":{"boat":7,"day":""}}`,
		`{"begins":"5.1.2027"}`:                   `{"begins":"2027-01-05"}`,
		`{"begins":"5.1.2027, 10:30"}`:            `{"begins":"2027-01-05T09:30:00.000Z"}`,
		`{"for":"me"}`:                            `{"for":"1"}`,
		`{"for":"ida"}`:                           `{"for":"1"}`,
		`{"for":"Roth"}`:                          `{"for":"2"}`,
		`{"for":"Weiss, Ben"}`:                    `{"for":"3"}`,
		`{"for":"nobody"}`:                        `{}`,
		`{"of":"niemand"}`:                        `{"of":"nobody"}`,
		`{"of":"Mara"}`:                           `{"of":"9"}`,
		`{"boatId":"Albatros"}`:                   `{"boatId":7}`,
		`{"boatId":"12"}`:                         `{"boatId":12}`,
		`{"id":"Albatros","boatIds":[3]}`:         `{"boatIds":[3],"id":7}`,
		`{"boatIds":["Albatros",3]}`:              `{"boatIds":[7,3]}`,
		`{"parts":[{"day":"1.2.2026"}]}`:          `{"parts":[{"day":"2026-02-01"}]}`,
		`{"parts":[],"day":"5 January 2027"}`:     `{"day":"2027-01-05"}`,
	} {
		out, err := r.Run(ctx, "plan", json.RawMessage(in))
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		got, _ := json.Marshal(out)
		var a, b map[string]any
		_, _ = json.Unmarshal(got, &a), json.Unmarshal([]byte(want), &b)
		for k, v := range a {
			if s, ok := v.([]any); ok && len(s) == 0 {
				delete(a, k)
			}
		}
		got, _ = json.Marshal(a)
		wanted, _ := json.Marshal(b)
		if string(got) != string(wanted) {
			t.Errorf("%s is %s, not %s", in, got, wanted)
		}
	}
	for in, says := range map[string]string{
		`{"day":"next week"}`:  "Today is ",
		`{"day":"3/4/2026"}`:   "2026-12-29", // the third of April or the fourth of March
		`{"day":"46112"}`:      "",
		`{"day":"2026-02-30"}`: "",
		`{"at":"2027-01-05"}`:  "10:00",
		`{"at":"tomorrow 10"}`: "",
		`{"for":"Jonas"}`:      "Ida Brandt, Ben Roth, Ben Weiß",
		`{"for":"Ben"}`:        "Ben Roth, Ben Weiß",
		`{"for":"Mara"}`:       "no longer here",
		`{"boatId":"Möwe"}`:    "",
		`{"day":17}`:           "",
	} {
		_, err := r.Run(ctx, "plan", json.RawMessage(in))
		var f *fault.Fault
		if !errors.As(err, &f) || f.Status >= 500 || !strings.Contains(f.Says.En, says) {
			t.Errorf("%s: %v", in, err)
		}
	}
	in := r.Get("plan").In.Properties
	if got := in["boatId"]; len(got.Types) != 2 || got.Description != "its number, name" {
		t.Errorf("a name is not offered: %+v", got)
	}
	if in["day"].Description != "a day, 2026-12-29" || in["at"].Description != "when it starts" {
		t.Error("what works is not said")
	}
}

// A card keeps who and which day was meant: whoever says yes later is somebody else, on another day.
func TestACardKeepsWhatWasMeant(t *testing.T) {
	r := New(nil)
	r.People = func(context.Context) (here, left []who.Person, err error) {
		return []who.Person{{Sub: "1", Name: "Ida Brandt"}}, nil, nil
	}
	Add(r, Op{Name: "send", About: "Sends.", Title: words.T{En: "Sent"}, Kind: Reach}, func(_ context.Context, in task) (task, error) { return in, nil })
	var kept string
	r.Ask = func(_ context.Context, _ *Op, in json.RawMessage, w Wait) (any, error) {
		kept = string(in) + w.Why
		return struct{}{}, nil
	}
	if _, err := r.Run(who.With(t.Context(), who.Person{Sub: "1", Via: who.Chat}), "send", json.RawMessage(`{"for":"me","day":"29.12.2026","why":"now"}`)); err != nil || kept != `{"day":"2026-12-29","for":"1"}now` {
		t.Errorf("the card holds %s, %v", kept, err)
	}
}

type color string

func TestATypeIsSaidBeforeItIsUsed(t *testing.T) {
	r := New(nil)
	type in struct {
		Colors []color `json:"colors"`
	}
	Add(r, Op{Name: "paint", About: "Paints.", Title: words.T{En: "Painted"}, Kind: Read}, func(_ context.Context, in in) (in2 struct{}, err error) { return in2, nil })
	defer func() {
		if p := recover(); p == nil || !strings.Contains(p.(string), "paint") {
			t.Error("a colour named too late was taken in silence:", p)
		}
	}()
	Enum[color](r, "red")
}

// Money is whole cents. Whoever writes it as people do is understood, and hears in words what was understood.
func TestMoney(t *testing.T) {
	r := New(nil)
	type in struct {
		Price *Cents `json:"price,omitempty"`
	}
	Add(r, Op{Name: "price", About: "Prices.", Title: words.T{En: "Priced"}, Kind: Read}, func(_ context.Context, x in) (in, error) { return x, nil })
	ctx := who.With(t.Context(), who.Person{Sub: "1", Via: who.Assistant, Lang: "en"})
	for said, want := range map[string]string{
		`80000`:          `{"price":80000,"amountsRead":["800.00 €"]}`,
		`800`:            `{"price":800,"amountsRead":["8.00 € (the number counts as cents: is that what was meant?)"]}`,
		`"800 €"`:        `{"price":80000,"amountsRead":["800.00 €"]}`,
		`"1.200,50 EUR"`: `{"price":120050,"amountsRead":["1200.50 €"]}`,
		`"3.200 €"`:      `{"price":320000,"amountsRead":["3200.00 €"]}`,
		`"1.250 Euro"`:   `{"price":125000,"amountsRead":["1250.00 €"]}`,
		`"1,250 €"`:      `{"price":125000,"amountsRead":["1250.00 €"]}`,
		`"12.000 €"`:     `{"price":1200000,"amountsRead":["12000.00 €"]}`,
		`"1.250.000 €"`:  `{"price":125000000,"amountsRead":["1250000.00 €"]}`,
		`"17,5 €"`:       `{"price":1750,"amountsRead":["17.50 €"]}`,
		`"3.200"`:        "input",
		`"12.50"`:        `{"price":1250,"amountsRead":["12.50 €"]}`,
		`0`:              `{"price":0}`,
		`"800"`:          "input", `"viel"`: "input", `"800 $"`: "input",
	} {
		_, text, err := r.Tell(ctx, "price", json.RawMessage(`{"price":`+said+`}`))
		if got := string(text); err != nil && want != "input" || err == nil && got != want {
			t.Errorf("%s is %s, %v", said, got, err)
		}
	}
}
