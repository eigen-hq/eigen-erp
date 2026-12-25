package paper

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
)

//go:embed delivery.html
var deliveryHTML string

var deliveryPage = template.Must(template.New("delivery").Parse(deliveryHTML))

// Order confirms in writing what a customer said yes to.
type Order struct {
	Doc sales.Doc // the quote, with the lines they took
	Day sales.Day
}

// Name is what the letter is called, with the quote it belongs to.
func (o Order) Name() string {
	w := wordsFor(o.Doc.Lang)
	return fmt.Sprintf(w.OrderFor, w.name(sales.Quote, "")+" "+o.Doc.Number)
}

// Read is the letter as it reads.
func (o Order) Read(look Look) Page {
	d, w := o.Doc, wordsFor(o.Doc.Lang)
	d.Date, d.Due, d.Intro = o.Day, sales.Day{}, w.OrderIntro
	v := view(d, look)
	v.Name = o.Name()
	// What they did not take is not part of the order; the others keep the number they had on the quote.
	lines := v.Lines[:0]
	for _, p := range v.Lines {
		if !p.Optional {
			lines = append(lines, p)
		}
	}
	v.Lines = lines
	return v
}

// PDF writes it.
func (o Order) PDF(look Look) ([]byte, error) {
	var html bytes.Buffer
	v := o.Read(look)
	if err := letter.Execute(&html, v); err != nil {
		return nil, err
	}
	return render(html.String(), look, v.Name, o.Doc.Seller.Name, o.Doc.Lang, o.Day.Time, nil)
}

// Delivery is what is handed over, without prices, to be signed.
type Delivery struct {
	Doc   sales.Doc // the quote or invoice it belongs to
	Day   sales.Day
	Lines []Delivered
}

// Delivered is a line of it, by its number on the paper, and how much of it comes.
type Delivered struct {
	No  int        `json:"no" jsonschema:"the line's number on the paper, from 1"`
	Qty amount.Qty `json:"qty,omitempty" jsonschema:"how much of it is delivered; all of it when left out"`
}

// Name is what the note is called.
func (x Delivery) Name() string {
	w := wordsFor(x.Doc.Lang)
	if x.Doc.Number == "" {
		return w.Delivery
	}
	return fmt.Sprintf(w.DeliveryFor, w.name(x.Doc.Kind, x.Doc.Step)+" "+x.Doc.Number)
}

// PDF writes it.
func (x Delivery) PDF(look Look) ([]byte, error) {
	d, w := x.Doc, wordsFor(x.Doc.Lang)
	d.Date, d.Due, d.From, d.To = x.Day, sales.Day{}, sales.Day{}, sales.Day{}
	v := view(d, look)
	v.Name, v.Intro, v.Lines = x.Name(), w.DeliveryIntro, nil
	for _, l := range x.Lines {
		if l.No < 1 || l.No > len(d.Lines) {
			return nil, fmt.Errorf("no line %d", l.No)
		}
		at := d.Lines[l.No-1]
		qty, u := at.Qty, sales.UnitOf(at.Unit)
		if l.Qty != 0 {
			qty = l.Qty
		}
		p := Position{No: fmt.Sprint(l.No), Title: at.Title, Text: at.Text, Qty: amount.Group(qty.Decimal(), d.Lang), Unit: vat.Text(u.Many, d.Lang)}
		if qty == amount.One {
			p.Unit = vat.Text(u.One, d.Lang)
		}
		if u.Key == "flat" { // "flat rate" speaks of the price
			p.Unit = ""
		}
		v.Lines = append(v.Lines, p)
	}
	var html bytes.Buffer
	if err := deliveryPage.Execute(&html, v); err != nil {
		return nil, err
	}
	return render(html.String(), look, v.Name, d.Seller.Name, d.Lang, x.Day.Time, nil)
}
