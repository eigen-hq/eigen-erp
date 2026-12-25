package books

import (
	"database/sql/driver"
	"strings"
	"unicode"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-kit/table"
	"modernc.org/sqlite"
)

// One rule for every search, here, in the database and on the pages (web/src/find.ts): each word
// has to stand somewhere in what is shown, however it is written. A sum is found by how it begins.

func init() {
	// finds(search, cents, text, …)
	sqlite.MustRegisterDeterministicScalarFunction("finds", -1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		search, _ := args[0].(string)
		if search == "" {
			return true, nil
		}
		sum, _ := args[1].(int64)
		texts := make([]string, len(args)-2)
		for i, a := range args[2:] {
			texts[i], _ = a.(string)
		}
		return finds(search, amount.Cents(sum), texts...), nil
	})
}

// finds says whether every word of a search is in one of the texts, or begins the sum.
func finds(search string, sum amount.Cents, texts ...string) bool {
	words := searched(search)
	if len(words) == 0 {
		return true
	}
	in := make([]string, 0, 2*len(texts))
	for _, t := range texts {
		for _, w := range searched(t) {
			in = append(in, w, "\n")
		}
		for _, w := range searched(plainKeys.Replace(t)) { // written on a keyboard without ü, it is Muller
			in = append(in, w, "\n")
		}
	}
	all, digits := strings.Join(in, ""), ""
	if sum != 0 {
		digits = table.Fold(sum.Abs().Decimal())
	}
	for _, w := range words {
		if !strings.Contains(all, w) && (digits == "" || !strings.HasPrefix(digits, w)) {
			return false
		}
	}
	return true
}

var plainKeys = strings.NewReplacer("ä", "a", "ö", "o", "ü", "u", "Ä", "A", "Ö", "O", "Ü", "U")

// searched are the words of a text as the search compares them: small, without accents and signs.
func searched(s string) []string {
	words := strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r == ';' })
	out := words[:0]
	for _, w := range words {
		if w = table.Fold(w); w != "" {
			out = append(out, w)
		}
	}
	return out
}
