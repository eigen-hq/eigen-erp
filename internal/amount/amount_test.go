package amount

import "testing"

func TestRoundsHalfAwayFromZero(t *testing.T) {
	for _, c := range []struct{ a, b, d, want int64 }{
		{5, 1, 10, 1}, {-5, 1, 10, -1}, {4, 1, 10, 0}, {10999, 1900, 10000, 2090}, {-10999, 1900, 10000, -2090},
	} {
		if got := MulDiv(c.a, c.b, c.d); got != c.want {
			t.Errorf("%d*%d/%d = %d, want %d", c.a, c.b, c.d, got, c.want)
		}
	}
	if got := Cents(9500).Times(1250); got != 11875 {
		t.Errorf("95 times 1.25 = %d", got)
	}
	if got := Cents(11900).Net(1900); got != 10000 {
		t.Errorf("net of 119 = %d", got)
	}
}

func TestParse(t *testing.T) {
	for in, want := range map[string]Cents{
		"1.234,56": 123456, "1,234.56": 123456, "1234.5": 123450, "-12": -1200, "12,00 €": 1200, "1.234": 123400,
		"0,05": 5, "12,00-": -1200, "1.234.567,89": 123456789, "+7.99": 799, ",5": 50, "19.999": 1999900, "2,345": 235,
	} {
		got, err := Parse(in)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %d, %v, want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "abc", "12,3x", "€"} {
		if got, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) = %d, want an error", in, got)
		}
	}
	if q, err := ParseQty("1.234"); err != nil || q != 1234 {
		t.Errorf("ParseQty = %d, %v", q, err)
	}
}

func TestText(t *testing.T) {
	if got := Cents(123456789).Text("de", ""); got != "1.234.567,89\u00a0€" {
		t.Error(got)
	}
	if got := Cents(-5).Text("en", "EUR"); got != "−€0.05" {
		t.Error(got)
	}
	if got := Qty(1500).Decimal() + " " + Qty(2000).Decimal() + " " + Rate(1900).Decimal() + " " + Rate(550).Decimal(); got != "1.5 2 19 5.5" {
		t.Error(got)
	}
}
