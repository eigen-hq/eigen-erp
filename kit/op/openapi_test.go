package op

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/words"
)

type harbour struct {
	Name string `json:"name" jsonschema:"as its people call it"`
}

type since struct {
	Since time.Time `json:"since"`
}

type mooring struct {
	harbour
	*since
	At     harbour            `json:"at" jsonschema:"where it lies"`
	Before *harbour           `json:"before"`
	All    []harbour          `json:"all"`
	Best   map[string]harbour `json:"best"`
	Loose  []struct {
		harbour
		Next *harbour `json:"next,omitempty"`
	} `json:"loose"`
}

type moorings struct {
	Moorings []mooring `json:"moorings"`
	Busiest  *mooring  `json:"busiest,omitempty"`
}

// The document names a type once and refers to it; with the references followed it says of every answer
// what the operation says, no more and no less.
func TestDocumentNamesTypesOnce(t *testing.T) {
	r := New(nil)
	Add(r, Op{Name: "listMoorings", Title: words.T{En: "List", De: "Auflisten"}, Kind: Read, About: "All of them."}, func(context.Context, struct{}) (moorings, error) { return moorings{}, nil })
	Add(r, Op{Name: "getMooring", Title: words.T{En: "Get", De: "Holen"}, Kind: Read, About: "One of them."}, func(context.Context, harbour) (mooring, error) { return mooring{}, nil })
	raw, err := json.Marshal(r.OpenAPI("Boats", "1"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]struct {
			Post struct {
				Responses map[string]struct {
					Content map[string]struct{ Schema any }
				}
			}
		}
		Components struct{ Schemas map[string]any }
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var follow func(any) any
	follow = func(v any) any {
		switch v := v.(type) {
		case []any:
			for i := range v {
				v[i] = follow(v[i])
			}
		case map[string]any:
			out := map[string]any{}
			if ref, ok := v["$ref"].(string); ok {
				s, ok := doc.Components.Schemas[strings.TrimPrefix(ref, schemasAt)].(map[string]any)
				if !ok {
					t.Fatalf("%s leads nowhere", ref)
				}
				for k, x := range s {
					out[k] = follow(x)
				}
			}
			for k, x := range v {
				if k != "$ref" {
					out[k] = follow(x)
				}
			}
			return out
		}
		return v
	}
	for _, o := range r.All() {
		raw, err := json.Marshal(o.Out)
		if err != nil {
			t.Fatal(err)
		}
		var want any
		if err := json.Unmarshal(raw, &want); err != nil {
			t.Fatal(err)
		}
		got := follow(doc.Paths["/api/"+o.Name].Post.Responses["200"].Content["application/json"].Schema)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %v\nwant %v", o.Name, got, want)
		}
	}
	if n := strings.Count(string(raw), "where it lies"); n != 1 {
		t.Errorf("a mooring is described %d times", n)
	}
}
