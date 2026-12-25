// Package amount holds money and quantities as whole numbers, so that nothing is ever lost to
// floating point: cents for money, thousandths for quantities, hundredths of a percent for rates.
package amount

import (
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// Cents is an amount of money in cents.
type Cents int64

// Qty is a quantity in thousandths: 1500 is 1.5.
type Qty int64

// Rate is a percentage in hundredths of a percent: 1900 is 19 %.
type Rate int64

// One is the quantity 1.
const One Qty = 1000

// MulDiv is a*b/div, rounded half away from zero as German commercial rounding wants it.
func MulDiv(a, b, div int64) int64 {
	p := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	d := big.NewInt(div)
	neg := p.Sign()*d.Sign() < 0
	p.Abs(p)
	d.Abs(d)
	p.Add(p.Mul(p, big.NewInt(2)), d)
	p.Quo(p, d.Mul(d, big.NewInt(2)))
	if neg {
		p.Neg(p)
	}
	return p.Int64()
}

// Times is the price of a quantity.
func (c Cents) Times(q Qty) Cents { return Cents(MulDiv(int64(c), int64(q), 1000)) }

// Percent is the share of an amount.
func (c Cents) Percent(r Rate) Cents { return Cents(MulDiv(int64(c), int64(r), 10000)) }

// Share is what falls on a part of a whole.
func (c Cents) Share(part, whole Cents) Cents {
	if whole == 0 {
		return 0
	}
	return Cents(MulDiv(int64(c), int64(part), int64(whole)))
}

// Net takes the tax at a rate out of a gross amount.
func (c Cents) Net(r Rate) Cents { return Cents(MulDiv(int64(c), 10000, 10000+int64(r))) }

// Abs is the amount without its sign.
func (c Cents) Abs() Cents {
	if c < 0 {
		return -c
	}
	return c
}

// Decimal writes the amount the way machines read it: 1234.56.
func (c Cents) Decimal() string { return point(int64(c), 2, 2, ".") }

// Comma writes the amount the way DATEV reads it: 1234,56.
func (c Cents) Comma() string { return point(int64(c), 2, 2, ",") }

// Decimal writes a quantity without needless zeros: 1.5.
func (q Qty) Decimal() string { return point(int64(q), 3, 0, ".") }

// Decimal writes a rate without needless zeros: 19 or 7.5.
func (r Rate) Decimal() string { return point(int64(r), 2, 0, ".") }

func point(v int64, digits, keep int, sep string) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	s := strconv.FormatInt(v, 10)
	for len(s) <= digits {
		s = "0" + s
	}
	whole, part := s[:len(s)-digits], s[len(s)-digits:]
	for len(part) > keep && part[len(part)-1] == '0' {
		part = part[:len(part)-1]
	}
	if part == "" {
		return sign + whole
	}
	return sign + whole + sep + part
}

// Text writes the amount for a person, in their language: "1.234,56 €" or "€1,234.56".
func (c Cents) Text(lang, currency string) string {
	if currency == "" {
		currency = "EUR"
	}
	n := Group(c.Abs().Decimal(), lang)
	sign := ""
	if c < 0 {
		sign = "−"
	}
	symbol := map[string]string{"EUR": "€", "USD": "$", "GBP": "£"}[currency]
	if lang == "en" {
		if symbol == "" {
			return sign + currency + "\u00a0" + n
		}
		return sign + symbol + n
	}
	if symbol == "" {
		symbol = currency
	}
	return sign + n + "\u00a0" + symbol
}

// Group sets the thousands apart and uses the decimal sign of the language.
func Group(decimal, lang string) string {
	whole, part, has := strings.Cut(decimal, ".")
	sign := ""
	if strings.HasPrefix(whole, "-") {
		sign, whole = "−", whole[1:]
	}
	thousands, dec := ".", ","
	if lang == "en" {
		thousands, dec = ",", "."
	}
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteString(thousands)
		}
		b.WriteRune(r)
	}
	if has {
		b.WriteString(dec + part)
	}
	return sign + b.String()
}

var errAmount = errors.New("not an amount")

// Parse reads an amount in either notation: "1.234,56", "1,234.56", "1234.5", "-12", "12,00 €".
func Parse(s string) (Cents, error) {
	v, err := parse(s, 2)
	return Cents(v), err
}

// ParseQty reads a quantity in either notation.
func ParseQty(s string) (Qty, error) {
	v, err := parse(s, 3)
	return Qty(v), err
}

func parse(s string, digits int) (int64, error) {
	s = strings.NewReplacer("€", "", "EUR", "", "\u00a0", "", " ", "", "−", "-", "'", "").Replace(s)
	neg := false
	for _, sign := range []string{"-", "+"} {
		if strings.HasPrefix(s, sign) || strings.HasSuffix(s, sign) {
			neg = neg || sign == "-"
			s = strings.TrimSuffix(strings.TrimPrefix(s, sign), sign)
		}
	}
	if s == "" {
		return 0, errAmount
	}
	// The last sign is the decimal one, unless it can only be a thousands separator.
	dot, comma := strings.LastIndex(s, "."), strings.LastIndex(s, ",")
	at := max(dot, comma)
	if at >= 0 {
		sep := s[at : at+1]
		alone := dot < 0 || comma < 0
		if alone && (strings.Count(s, sep) > 1 || sep == "." && len(s)-at-1 == 3 && digits == 2) {
			at = -1
		}
	}
	whole, part := s, ""
	if at >= 0 {
		whole, part = s[:at], s[at+1:]
	}
	whole = strings.NewReplacer(".", "", ",", "").Replace(whole)
	if whole == "" {
		whole = "0"
	}
	round := false
	if len(part) > digits {
		round = part[digits] >= '5'
		if strings.Trim(part, "0123456789") != "" {
			return 0, errAmount
		}
		part = part[:digits]
	}
	for len(part) < digits {
		part += "0"
	}
	v, err := strconv.ParseInt(whole+part, 10, 64)
	if err != nil || v < 0 {
		return 0, errAmount
	}
	if round {
		v++
	}
	if neg {
		v = -v
	}
	return v, nil
}

// In JSON money, quantities and rates are plain decimal numbers, 1200.5 for 1.200,50 €: people's
// assistants and other apps get what a person would write, and nobody has to know our units.

// MarshalJSON writes 1200.50.
func (c Cents) MarshalJSON() ([]byte, error) { return []byte(c.Decimal()), nil }

// UnmarshalJSON reads it, exactly and never through a float.
func (c *Cents) UnmarshalJSON(b []byte) error {
	v, err := number(b, 2)
	*c = Cents(v)
	return err
}

// MarshalJSON writes 1.5.
func (q Qty) MarshalJSON() ([]byte, error) { return []byte(q.Decimal()), nil }

// UnmarshalJSON reads it.
func (q *Qty) UnmarshalJSON(b []byte) error {
	v, err := number(b, 3)
	*q = Qty(v)
	return err
}

// MarshalJSON writes 19 or 7.5.
func (r Rate) MarshalJSON() ([]byte, error) { return []byte(r.Decimal()), nil }

// UnmarshalJSON reads it.
func (r *Rate) UnmarshalJSON(b []byte) error {
	v, err := number(b, 2)
	*r = Rate(v)
	return err
}

// number reads a JSON number with so many places behind the point, rounding what is finer.
func number(b []byte, places int) (int64, error) {
	s := strings.Trim(string(b), `"`)
	if s == "null" || s == "" {
		return 0, nil
	}
	if strings.ContainsAny(s, "eE") {
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, err
		}
		s = strconv.FormatFloat(f, 'f', places+1, 64)
	}
	digits, minus := strings.CutPrefix(s, "-")
	whole, rest, _ := strings.Cut(digits, ".")
	up := len(rest) > places && rest[places] >= '5'
	rest = (rest + "00000")[:places]
	v, err := strconv.ParseInt(whole+rest, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is no number", s)
	}
	if up {
		v++
	}
	if minus {
		v = -v
	}
	return v, nil
}
