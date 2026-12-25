package paper

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/pay"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// Owed is one invoice a reminder is about.
type Owed struct {
	Number string       `json:"number"`
	Date   sales.Day    `json:"date"`
	Due    sales.Day    `json:"due"`
	Rest   amount.Cents `json:"rest"`
}

// Reminder is a letter about invoices that are not paid.
type Reminder struct {
	// Level is 1 for a friendly word, 2 for a reminder, 3 for the last one.
	Level  int          `json:"level"`
	Lang   string       `json:"lang"`
	Seller sales.Seller `json:"seller"`
	Buyer  sales.Party  `json:"buyer"`
	Date   sales.Day    `json:"date"`
	Until  sales.Day    `json:"until"`
	Owed   []Owed       `json:"owed"`
	// Intro replaces the usual first sentence.
	Intro    string       `json:"intro,omitempty"`
	Interest amount.Cents `json:"interest,omitempty"`
	Lump     amount.Cents `json:"lump,omitempty"`
	Fee      amount.Cents `json:"fee,omitempty"`
}

// Total is everything asked for.
func (r Reminder) Total() amount.Cents {
	t := r.Interest + r.Lump + r.Fee
	for _, o := range r.Owed {
		t += o.Rest
	}
	return t
}

// Name is what the letter is called: a friendly word is no "Mahnung".
func (r Reminder) Name() string { return r.words().Name }

// NameIn is what it is called for someone who reads another language than its reader.
func (r Reminder) NameIn(lang string) string {
	r.Lang = lang
	return r.words().Name
}

// Text is its first sentence, which also opens the mail it goes with.
func (r Reminder) Text() string {
	if r.Intro != "" {
		return r.Intro
	}
	if len(r.Owed) > 1 {
		return r.words().Many
	}
	return r.words().One
}

func (r Reminder) words() reminderWords {
	all := wordsFor(r.Lang).Remind
	return all[min(max(r.Level, 1), len(all))-1]
}

// Read is the reminder as it reads on paper.
func (r Reminder) Read(look Look) Page {
	w := wordsFor(r.Lang)
	money := func(c amount.Cents) string { return c.Text(r.Lang, "EUR") }
	d := sales.Doc{Lang: r.Lang, Seller: r.Seller, Buyer: r.Buyer, Date: r.Date}
	v := view(d, look)
	v.Name, v.Intro, v.Sums, v.Lines, v.Total = r.Name(), r.Text(), nil, nil, Field{w.All, money(r.Total())}
	var numbers []string
	for _, o := range r.Owed {
		v.Owed = append(v.Owed, OwedLine{o.Number, o.Date.Text(r.Lang), o.Due.Text(r.Lang), money(o.Rest)})
		numbers = append(numbers, o.Number)
	}
	for _, f := range []struct {
		label string
		sum   amount.Cents
	}{{fmt.Sprintf(w.Interest, r.Date.Text(r.Lang)), r.Interest}, {w.Lump, r.Lump}, {w.Fee, r.Fee}} {
		if f.sum > 0 {
			v.Sums = append(v.Sums, Field{f.label, money(f.sum)})
		}
	}
	v.Pay = []string{fmt.Sprintf(r.words().End, r.Until.Text(r.Lang))}
	if code, err := pay.GiroCode(r.Seller.Name, r.Seller.IBAN, r.Seller.BIC, r.Total(), strings.Join(numbers, ", ")); err == nil {
		v.Code, v.CodeHint = code, w.Scan
	}
	v.Heads = []string{w.Paper, w.Of, w.WasDue, w.Open}
	return v
}

// Letter writes the reminder as a PDF.
func (r Reminder) Letter(look Look) ([]byte, error) {
	v := r.Read(look)
	var html bytes.Buffer
	if err := letter.Execute(&html, v); err != nil {
		return nil, err
	}
	return render(html.String(), look, v.Name, r.Seller.Name, r.Lang, r.Date.Time, nil)
}
