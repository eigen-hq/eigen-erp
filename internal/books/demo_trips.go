package books

import (
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/store"
)

// trips are what people drove and paid for the company: a day out by Jonas, a business meal, and a
// subscription in dollars that leaves the account in euros.
func (d *demo) trips() {
	ago := 11
	for w := d.day(ago).Weekday(); w == time.Saturday || w == time.Sunday; w = d.day(ago).Weekday() {
		ago++
	}
	d.on(ago, func() {
		d.do("createTrip", m{"name": "Jonas Becker", "where": "Bad Neuenahr", "purpose": "Aufmaß Probierstube, Weingut Sonnenberg", "from": d.day(ago), "leave": "07:15", "back": "16:40", "vehicle": "car", "km": 118})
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
