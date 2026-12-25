package paper

import (
	"bytes"
	_ "embed"
	"html/template"
	"slices"

	"github.com/eigen-hq/eigen-erp/internal/sales"
)

//go:embed slip.html
var slipHTML string

var slip = template.Must(template.New("slip").Parse(slipHTML))

// Slip is a paper we write for ourselves where nobody else gives us one: what someone gets back for a
// trip, or what a business meal was about. It is for the tax advisor and the tax office, so it is
// always in German.
type Slip struct {
	Name   string // what it is: "Reisekosten 12"
	Title  string // in a few words what it was about
	Seller sales.Seller
	// Who it is about, as in the window of a letter.
	Who []string
	// Facts stand beside, short ones. Says is a table of its own for longer ones.
	Facts, Says []Field
	Lines       []SlipLine
	Sums        []Field
	Total       Field
	Notes       []string
	Day         sales.Day
}

// Worked says whether a line tells how its sum came about.
func (s Slip) Worked() bool {
	return slices.ContainsFunc(s.Lines, func(l SlipLine) bool { return l.Sum != "" })
}

// SlipLine is one sum of a slip and how it came about.
type SlipLine struct {
	Title string `json:"title"`
	Text  string `json:"text,omitempty"`
	Sum   string `json:"sum,omitempty" jsonschema:"how it is worked out, such as 64 km × 0.30"`
	Is    string `json:"is"`
}

// PDF writes the slip in the look of the company's letters.
func (s Slip) PDF(look Look) ([]byte, error) {
	v := struct {
		Slip
		Logo string
		Foot [][]string
	}{s, look.Logo, view(sales.Doc{Lang: "de", Seller: s.Seller}, look).Foot}
	var html bytes.Buffer
	if err := slip.Execute(&html, v); err != nil {
		return nil, err
	}
	return render(html.String(), look, s.Name, s.Seller.Name, "de", s.Day.Time, nil)
}
