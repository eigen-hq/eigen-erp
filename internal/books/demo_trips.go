package books

import (
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/store"
)

var (
	jonasIBAN = iban("37050198", 5551212)
	// byJonas is what he handed in himself and gets back; his is the first contact there is.
	byJonas = store.Set{"giver": DemoPeople[2].Sub, "how": "person", "person": int64(1)}
)

// full is a sum with the whole tax in it, as one kind of cost.
func full(gross amount.Cents, kind string) []expense.Split {
	s := expense.SplitGross(gross, expense.Full)
	s.Category = kind
	return []expense.Split{s}
}

// trips are what people drove and paid for the company: a day out by Jonas, a business meal, and a
// subscription in dollars that leaves the account in euros.
func (d *demo) trips() {
	ago := 11
	for w := d.day(ago).Weekday(); w == time.Saturday || w == time.Sunday; w = d.day(ago).Weekday() {
		ago++
	}
	d.on(ago, func() {
		id := d.by(2, "saveMyTrip", m{"change": m{"where": "Bad Neuenahr", "purpose": "Aufmaß Probierstube, Weingut Sonnenberg", "from": d.day(ago), "leave": "07:15", "back": "16:40", "vehicle": "car", "km": 118}})
		d.do("acceptExpense", m{"id": id})
	})
	// What Jonas paid for the company: once he has it back, and today there is something only he can say.
	d.receipt(40, expense.Doc{Supplier: sales.Party{Name: "Farben Ossendorf"}, Text: "Schleifvlies und Pinsel", Gross: 3260, Splits: full(3260, "goods")}, byJonas, "FARBEN OSSENDORF", "Butzweilerstr. 12, 50829 Köln", "", "Schleifvlies, 5 St  14,80", "Pinselsatz          17,80", "SUMME EUR           32,60", "enth. MwSt 19 %      5,21", "BAR")
	d.move(33, -3260, "Jonas Becker", jonasIBAN, "Auslagen Schleifvlies und Pinsel")
	d.receipt(0, expense.Doc{Supplier: sales.Party{Name: "Café Rosenrot"}, Text: "Kaffee und Kuchen", Gross: 1780, Splits: full(1780, expense.Entertainment)}, byJonas, "CAFÉ ROSENROT", "Alter Markt 6, 50667 Köln", "", "2 Cappuccino         7,80", "2 Apfelkuchen       10,00", "SUMME EUR           17,80", "enth. MwSt 19 %      2,84", "BAR")
	d.on(0, func() {
		d.by(2, "handIn", m{"gross": 4.5, "date": d.day(0), "text": "Parkuhr beim Hotel am Markt"})
	})

	food, drinks := expense.SplitGross(6200, expense.Reduced), expense.SplitGross(2450, expense.Full)
	food.Category, drinks.Category = expense.Entertainment, expense.Entertainment
	d.receipt(17, expense.Doc{Supplier: sales.Party{Name: "Trattoria Da Enzo", Street: "Lindenstraße 60", Zip: "50674", City: "Köln"}, Text: "Mittagessen", Gross: 8650, Splits: []expense.Split{food, drinks},
		Meal: &expense.Meal{Occasion: "Abstimmung Empfangstresen", Guests: "Peter Voss (Hotel am Markt), Mia Sommer", By: "Mia Sommer"}},
		store.Set{"how": "cash"}, "TRATTORIA DA ENZO", "Lindenstr. 60, 50674 Köln", "", "2 Tagesmenü         62,00", "2 Wasser, 2 Espresso 24,50", "SUMME EUR           86,50", "enth. MwSt  7 %      4,06", "enth. MwSt 19 %      3,91", "BAR")

	took := []amount.Cents{2739, 2751, 2744, 2760, 2735}
	for ago, n := 125, 0; ago >= 1; ago-- {
		switch day := d.day(ago); day.Day() {
		case 8:
			number := "CC-" + day.Format("200601")
			d.receipt(ago, expense.Doc{Supplier: sales.Party{Name: "Cutlist Cloud, Inc.", City: "San Francisco", Country: "US"}, Number: number, Text: "Zuschnittplaner, ein Monat", Currency: "USD", Gross: 2900, Splits: []expense.Split{{Category: "software", Tax: expense.Reverse, Net: 2900}}},
				store.Set{"how": "card"}, "CUTLIST CLOUD, INC.", "San Francisco, CA", "", "Invoice "+number, "Pro plan, 1 month", "TOTAL           USD 29.00", "Reverse charge", "Paid by card")
		case 10:
			d.move(ago, -took[n%len(took)], "CUTLIST CLOUD INC", "", "Kartenzahlung San Francisco")
			n++
		}
	}
}
