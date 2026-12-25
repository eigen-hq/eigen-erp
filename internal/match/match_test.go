package match

import (
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

func TestFind(t *testing.T) {
	day := sales.On(2026, 12, 22)
	open := []Open{
		{ID: "a", In: true, Number: "2026-0042", Rest: 204208, Early: 200124, EarlyUntil: sales.On(2026, 12, 24), Name: "Bäckerei Müller GmbH", Due: sales.On(2027, 1, 7)},
		{ID: "b", In: true, Number: "2026-0043", Rest: 50000, Name: "Bäckerei Müller GmbH", Due: sales.On(2027, 1, 9)},
		{ID: "c", In: true, Number: "2026-0044", Rest: 50000, Name: "Praxis Dr. Weber", IBANs: []string{"DE89370400440532013000"}, Due: sales.On(2027, 1, 3)},
		{ID: "d", In: true, Number: "2026-0045", Rest: 77700, Name: "Hotel Seeblick", Due: sales.On(2027, 1, 3)},
		{ID: "x", Number: "4711", Rest: 11900, Name: "Papier Schulz GmbH", Ref: "erp-x-1", Due: sales.On(2027, 1, 3)},
		{ID: "y", Number: "88", Rest: 4158, Name: "Telekom Deutschland GmbH", Due: sales.On(2027, 1, 3)},
	}
	for name, c := range map[string]struct {
		sum             amount.Cents
		who, text, iban string
		ref             string
		want            string
		sure            bool
		why             string
	}{
		"by number":                     {204208, "Irgendwer", "Rechnung 2026 0042", "", "", "a", true, "number"},
		"by number, with discount":      {200124, "BAECKEREI MUELLER", "RE2026-0042 abz. Skonto", "", "", "a", true, "number"},
		"two numbers":                   {254208, "Baeckerei Mueller", "2026-0042, 2026-0043", "", "", "ab", true, "number"},
		"part of one":                   {100000, "Baeckerei Mueller", "Anzahlung 2026-0042", "", "", "a", true, "part"},
		"part by someone else":          {100000, "Schmidt", "2026-0042", "", "", "a", false, "part"},
		"no number, same person":        {50000, "Bäckerei Müller", "Danke", "", "", "b", true, "person"},
		"no number, same account":       {50000, "Weber, Hans", "Behandlung", "DE89370400440532013000", "", "c", true, "person"},
		"no number, several":            {254208, "Bäckerei Müller", "Dezember", "", "", "ab", true, "several"},
		"less than they owe, no number": {30000, "Bäckerei Müller", "Rate", "", "", "a", false, "part"},
		"a number in pieces":            {77700, "Seeblick Betriebs GmbH", "RG.2026-00 45 vom 3.", "", "", "d", true, "number"},
		"only the sum, someone else":    {77700, "Schmidt", "Danke", "", "", "d", false, "sum"},
		"the sum fits two":              {50000, "Schmidt", "Danke", "", "", "", false, ""},
		"our transfer":                  {-11900, "Schulz", "x", "", "ERP-X-1", "x", true, "transfer"},
		"a debit":                       {-4158, "Telekom Deutschland GmbH", "Festnetz", "", "", "y", true, "person"},
		"nothing":                       {-999, "Kiosk", "", "", "", "", false, ""},
		"a longer number is not theirs": {1000, "Schmidt", "Kunde 920260042001", "", "", "", false, ""},
	} {
		hit, ok := Find(bank.Entry{Day: day, Sum: c.sum, Name: c.who, Text: c.text, IBAN: c.iban, Ref: c.ref}, open)
		ids := ""
		var sum amount.Cents
		for _, p := range hit.Parts {
			ids += p.ID
			sum += p.Sum
		}
		if ids != c.want || ok != (c.want != "") || hit.Sure != c.sure || hit.Why != c.why {
			t.Errorf("%s: %+v", name, hit)
		}
		if ok && sum != c.sum.Abs() {
			t.Errorf("%s: %d of %d", name, sum, c.sum)
		}
	}
	late := bank.Entry{Day: sales.On(2027, 1, 15), Sum: 200124, Name: "Bäckerei Müller", Text: "2026-0042"}
	if hit, _ := Find(late, open); hit.Why != "part" {
		t.Errorf("a late discount: %+v", hit)
	}
}

func TestOtherCurrency(t *testing.T) {
	dollars := func(id, name, number string, printed amount.Cents, month int, day int) Open {
		return Open{ID: id, Name: name, Number: number, Currency: "USD", Printed: printed, Rest: amount.Course(107040).Euros(printed), Spread: 600, Date: sales.On(2026, 12, 1).Plus((month-12)*30 + day - 1)}
	}
	open := []Open{
		{ID: "x", Number: "4711", Rest: 1869, Name: "Papier Schulz GmbH", Due: sales.On(2027, 1, 3)},
		dollars("a", "Linear Orbit, Inc.", "INV-77", 2000, 11, 3),
		dollars("b", "Linear Orbit, Inc.", "INV-78", 2000, 12, 3),
		dollars("c", "Figma, Inc.", "F-1", 4500, 12, 5),
		dollars("d", "Figma, Inc.", "F-2", 4600, 12, 6),
		{ID: "e", Name: "Atelier Zuber", Currency: "XAF", Printed: 1200000, Date: sales.On(2026, 12, 4)},
	}
	for name, c := range map[string]struct {
		sum       amount.Cents
		who, text string
		want      string
		sure      bool
	}{
		"the card two days later":       {-1901, "LINEAR ORBIT INC", "Kartenzahlung", "b", true},
		"too far from the rate":         {-2301, "LINEAR ORBIT INC", "Kartenzahlung", "", false},
		"the bank names the dollars":    {-2301, "LINEAR ORBIT INC", "20,00 USD Kurs 0,87", "b", true},
		"by number":                     {-1880, "PAYPAL", "INV-78", "b", true},
		"dollars, but someone else":     {-1880, "PAYPAL", "USD 20.00", "b", false},
		"near, but someone else":        {-1880, "Kiosk", "Kaffee", "", false},
		"the exact euros of another":    {-1869, "Schulz", "Papier Schulz", "x", true},
		"two bills nearly the same":     {-4250, "FIGMA", "Abo", "d", false},
		"and the bank says which":       {-4250, "FIGMA", "Abo USD 45,00", "c", true},
		"nobody knows what it comes to": {-1830, "Atelier Zuber", "Karte", "e", false},
	} {
		hit, _ := Find(bank.Entry{Day: sales.On(2026, 12, 6), Sum: c.sum, Name: c.who, Text: c.text}, open)
		id := ""
		if len(hit.Parts) > 0 {
			if id = hit.Parts[0].ID; hit.Parts[0].Sum != c.sum.Abs() {
				t.Errorf("%s: a paper is paid with all that left the account: %+v", name, hit)
			}
		}
		if id != c.want || hit.Sure != c.sure {
			t.Errorf("%s: %+v", name, hit)
		}
	}
}
