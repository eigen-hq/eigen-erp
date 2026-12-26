package form

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// A Saturday between the years: "next" and a month without a year lead into the new one.
var today = time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)

func TestDaysAsPeopleSayThem(t *testing.T) {
	for said, want := range map[string]string{
		"am 12. März":                        "2027-03-12",
		"bis 12.3.":                          "2027-03-12",
		"am 12.03.2028 geht es los":          "2028-03-12",
		"12.03.28":                           "2028-03-12",
		"bis 2027-01-15":                     "2027-01-15",
		"on March 12th":                      "2027-03-12",
		"29. Dezember":                       "2026-12-29",
		"bis Ende März":                      "2027-03-21 2027-03-31",
		"Anfang Februar 2028":                "2028-02-01 2028-02-10",
		"im März":                            "2027-03-01 2027-03-31",
		"im Dezember":                        "2026-12-01 2026-12-31",
		"am Freitag":                         "2027-01-01",
		"nächsten Samstag":                   "2027-01-02",
		"letzten Dienstag":                   "2026-12-22",
		"Dienstag nächster Woche":            "2026-12-29",
		"nächste Woche Mittwoch":             "2026-12-30",
		"nächste Woche":                      "2026-12-28 2027-01-01",
		"nächsten Monat":                     "2027-01-01 2027-01-31",
		"Ende des Monats":                    "2026-12-21 2026-12-31",
		"Ende nächster Woche":                "2026-12-31 2027-01-01",
		"Ende des Quartals":                  "2026-12-21 2026-12-31",
		"in zwei Wochen":                     "2027-01-09",
		"in 3 Tagen":                         "2026-12-29",
		"in einem Monat":                     "2027-01-26",
		"in a week":                          "2027-01-02",
		"in sieben Tagen":                    "2027-01-02",
		"KW 3":                               "2027-01-18 2027-01-22",
		"übermorgen, heute noch nicht":       "2026-12-28 | 2026-12-26",
		"heute morgen":                       "2026-12-26 | 2026-12-27",
		"Guten Morgen, Herr Mai":             "",
		"am Morgen":                          "",
		"für 1.200 € oder 0341 12.34.56":     "",
		"am 31.2.":                           "",
		"the day after tomorrow":             "2026-12-28",
		"Friday, and by the end of March":    "2027-01-01 | 2027-03-21 2027-03-31",
		"vom 8. März bis zum 12. März":       "2027-03-08 | 2027-03-12",
		"kaufen Sonnenschirme, Montagehilfe": "",
		"Ende 2027":                          "2027-12-21 2027-12-31",
		"Anfang 2028 und Mitte 2028":         "2028-01-01 2028-01-10 | 2028-06-01 2028-06-30",
		"zum 15.":                            "2027-01-15",
		"am 28. kommt er":                    "2026-12-28",
		"am 2. Termin":                       "",
		"vom 8. bis 12. März":                "2027-03-12",
		"ab sofort":                          "2026-12-26",
	} {
		got := ""
		for _, d := range Days(said, today) {
			if got != "" {
				got += " | "
			}
			if got += d.First; d.Last != d.First {
				got += " " + d.Last
			}
		}
		if got != want {
			t.Errorf("%q: %q, want %q", said, got, want)
		}
	}
}

func TestAmountsAsPeopleSayThem(t *testing.T) {
	for said, want := range map[string]Sum{
		"480 Euro":                   {Cents: 48000, Per: "", Quote: "480 Euro"},
		"für 1.200 € im Monat":       {Cents: 120000, Per: "month", Quote: "1.200 € im Monat"},
		"1,200.50 € a month":         {Cents: 120050, Per: "month", Quote: "1,200.50 € a month"},
		"€ 21,50 einmalig":           {Cents: 2150, Per: "once", Quote: "€ 21,50 einmalig"},
		"monatlich 400 €":            {Cents: 40000, Per: "month", Quote: "monatlich 400 €"},
		"20 Tsd. Euro im Jahr":       {Cents: 2000000, Per: "year", Quote: "20 Tsd. Euro im Jahr"},
		"20k €":                      {Cents: 2000000, Per: "", Quote: "20k €"},
		"3.200 EUR/Jahr":             {Cents: 320000, Per: "year", Quote: "3.200 EUR/Jahr"},
		"15 Euro die Stunde":         {Cents: 1500, Per: "hour", Quote: "15 Euro die Stunde"},
		"14,60 €/h":                  {Cents: 1460, Per: "hour", Quote: "14,60 €/h"},
		"3500 brutto im Monat":       {Cents: 350000, Per: "month", Quote: "3500 brutto im Monat"},
		"200 € alle drei Monate":     {Cents: 20000, Per: "quarter", Quote: "200 € alle drei Monate"},
		"20 kg im Monat":             {},
		"ein Europäer mit 20 Leuten": {},
	} {
		var got Sum
		if l := Euros(said); len(l) > 0 {
			got = l[0]
			got.at = 0
		}
		if got != want {
			t.Errorf("%q: %+v, want %+v", said, got, want)
		}
	}
}

// In a goal or a price everybody knows that money is meant: the unit may be missing.
func TestFiguresStandAlone(t *testing.T) {
	s := "bis Ende März 2027 wollen wir 60.000, davon Ben 20k und Lea 15.000 €"
	var got []int64
	for _, x := range Figures(s, today) {
		got = append(got, x.Cents)
		if !strings.HasPrefix(s[x.Where():], x.Quote) {
			t.Errorf("%q does not stand at %d", x.Quote, x.Where())
		}
	}
	if !slices.Equal(got, []int64{6000000, 2000000, 1500000}) {
		t.Errorf("%v", got)
	}
	if per, q := Often("20 Kilo im Monat, 400 €"); per != "month" || q != "im Monat" {
		t.Errorf("%q %q", per, q)
	}
}

func TestHowToReachThem(t *testing.T) {
	s := "Jana Krüger, jana.krueger@hafen-buero.de, 0170 1234567 oder 030/123 45-67, www.hafen-buero.de, seit 01.03.2027, Bestellung 4711"
	if m := Mails(s); len(m) != 1 || m[0] != "jana.krueger@hafen-buero.de" {
		t.Errorf("mails: %q", m)
	}
	p := Phones(s, today)
	if len(p) != 2 || p[0] != (Phone{"0170 1234567", true}) || p[1] != (Phone{"030/123 45-67", false}) {
		t.Errorf("phones: %+v", p)
	}
	if w := Sites(s); len(w) != 1 || w[0] != "www.hafen-buero.de" {
		t.Errorf("sites: %q", w)
	}
	if p := Phones("+49 (0) 151 23456789", today); len(p) != 1 || !p[0].Mobile {
		t.Errorf("abroad: %+v", p)
	}
}

func TestWhatWas(t *testing.T) {
	for said, want := range map[string]string{
		"am Montag war ich krank": "2026-12-21 2026-12-21",
		"gestern drei Stunden":    "2026-12-25 2026-12-25",
		"seit 3. März":            "2026-03-03 2026-03-03",
		"am 24.12. frei":          "2026-12-24 2026-12-24",
		"nächsten Montag":         "2026-12-28 2026-12-28",
		"am 15. war ich krank":    "2026-12-15 2026-12-15",
		"am 28. war ich krank":    "2026-11-28 2026-11-28",
		"im März":                 "2026-03-01 2026-03-31",
		"letzte Woche":            "2026-12-14 2026-12-18",
		"am 3. März 2027":         "2027-03-03 2027-03-03",
	} {
		got := ""
		if l := Past(said, today); len(l) > 0 {
			got = l[0].First + " " + l[0].Last
		}
		if got != want {
			t.Errorf("%q: %q, want %q", said, got, want)
		}
	}
}

func TestTimesLengthsAndShares(t *testing.T) {
	for said, want := range map[string]string{
		"Montag 8 bis 16:30 Uhr":            "08:00-16:30",
		"von 8 bis 16 Uhr, Pause um 12 Uhr": "08:00-16:00 12:00-",
		"from 9 to 5 pm":                    "09:00-17:00",
		"2 to 5 pm":                         "14:00-17:00",
		"9 am to 5 pm":                      "09:00-17:00",
		"20 bis 30 Kilo":                    "",
		"Donnerstag um 10 bei ihnen":        "10:00-",
		"Thursday at 2, tasting":            "02:00-",
		"um 10 Kilo mehr":                   "",
		"um halb 3":                         "02:30-",
		"von 8 bis halb 5":                  "08:00-16:30",
		"zwischen 12 und 14 Uhr":            "12:00-14:00",
		"von 8 bis 17, dann heim":           "08:00-17:00",
		"von 8 bis 5 Uhr":                   "08:00-17:00",
		"22 bis 6 Uhr":                      "22:00-06:00",
		"von 20 bis 30 Euro":                "",
	} {
		var l []string
		for _, h := range Times(said) {
			l = append(l, h.From+"-"+h.To)
		}
		if got := strings.Join(l, " "); got != want {
			t.Errorf("%q: %q, want %q", said, got, want)
		}
	}
	for said, want := range map[string]int{"3,5 Stunden": 210, "45 Minuten Pause": 45, "1 Stunde 30 Minuten": 90, "eine halbe Stunde": 30, "anderthalb Stunden": 90, "8h": 480, "zwei Stunden": 120, "an hour": 60, "zweieinhalb Stunden": 150, "eine Viertelstunde": 15, "fünf Stunden am Montag": 300} {
		if l := Lengths(said); len(l) != 1 || l[0].Minutes != want {
			t.Errorf("%q: %+v, want %d", said, l, want)
		}
	}
	if l := Percents("ab März 2,5 % mehr, oder 5 Prozent"); len(l) != 2 || l[0].Value != 2.5 || l[1].Value != 5 {
		t.Errorf("%+v", l)
	}
}
