package books

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/expense"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

func (b *Books) learnOps() {
	type oldPaper struct {
		File int64 `json:"file" jsonschema:"the uploaded invoice"`
	}
	op.Add(b.R, op.Op{Name: "learnCompany", Kind: op.Write, Rare: true, Title: text("Eine alte Rechnung gelesen", "Read an old invoice"), Does: text("Eine alte Rechnung lesen", "Read an old invoice"),
		About: "Reads an invoice the company itself wrote before and takes from it what was still missing: name, address, tax numbers, bank account, days to pay, and how its invoices are numbered, so the next one carries on. What is already known stays. The account and the numbers only when an admin asks."},
		func(ctx context.Context, in oldPaper) (CompanyView, error) {
			f, raw, err := b.Files.Read(ctx, in.File)
			if err != nil {
				return CompanyView{}, err
			}
			r, err := b.understand(ctx, f, raw)
			if no := (illegible{}); errors.As(err, &no) {
				return CompanyView{}, fault.New(409, "unread", "Aus dieser Datei werde ich nicht schlau. | "+no.why.De+" | Nimm eine andere Rechnung, oder trag die Angaben selbst ein.", "I cannot make sense of this file. | "+no.why.En+" | Take another invoice, or enter the details yourself.").Then("updateCompany")
			} else if err != nil {
				return CompanyView{}, err
			}
			if r.doc.Supplier.Name == "" {
				return CompanyView{}, fault.New(409, "unread", "Auf diesem Papier finde ich keinen Absender. | Vielleicht ist es keine Rechnung. | Nimm eine, die ihr selbst geschrieben habt.", "I find no sender on this paper. | It may not be an invoice. | Take one you wrote yourselves.").Then("updateCompany")
			}
			c, err := b.company(ctx)
			if err != nil {
				return CompanyView{}, err
			}
			store.Note(ctx, "company", r.doc.Supplier.Name)
			if err := b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error { return b.learnFrom(ctx, c, r.doc) }); err != nil {
				return CompanyView{}, err
			}
			return b.companyView(ctx)
		}, op.May(func(ctx context.Context, in oldPaper) error { return b.mayTake(ctx, in.File) }))
}

// learnFrom fills the gaps in what is known about the company.
func (b *Books) learnFrom(ctx context.Context, c Company, d expense.Doc) error {
	s, x, old := &c.Seller, d.Supplier, c.Seller
	for to, from := range map[*string]string{
		&s.Name: x.Name, &s.Contact: x.Contact, &s.Street: x.Street, &s.Zip: x.Zip, &s.City: x.City, &s.Country: x.Country,
		&s.VatID: x.VatID, &s.Email: x.Email, &s.Phone: x.Phone, &s.TaxNumber: d.TaxNumber, &s.IBAN: d.IBAN, &s.BIC: d.BIC,
	} {
		*to = cmp.Or(*to, strings.TrimSpace(from))
	}
	if s.Contact == s.Name {
		s.Contact = ""
	}
	if !d.Due.IsZero() && !d.Date.IsZero() {
		if n := d.Date.Until(d.Due); n > 0 && n <= 90 {
			c.Terms.Days = n
		}
	}
	if !who.From(ctx).Admin { // the account and the numbers are an admin's to say
		s.IBAN, s.BIC = old.IBAN, old.BIC
	}
	issued, err := b.written(ctx)
	if err != nil {
		return err
	}
	if p, n, ok := patternOf(d.Number, d.Date); ok && issued == 0 && who.From(ctx).Admin {
		c.Numbers.Invoice = p
		name, _ := counterOf(p, "invoice", b.Today())
		// Last year's invoice says how they count, not where this year stands.
		if !strings.Contains(p, "{YY") || d.Date.Year() == b.Today().Year() {
			if _, _, err := b.DB.Exec(ctx, `INSERT INTO counter (name, last) VALUES (?,?) ON CONFLICT(name) DO UPDATE SET last=max(last, excluded.last)`, name, n); err != nil {
				return err
			}
		}
	}
	if c.check() != nil { // a misread number is better left out than wrong
		s.IBAN, s.VatID = old.IBAN, old.VatID
	}
	for name, v := range map[string]any{"seller": c.Seller, "terms": c.Terms, "numbers": c.Numbers} {
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if _, _, err := b.DB.Exec(ctx, `INSERT INTO setting (name, value) VALUES (?,?) ON CONFLICT(name) DO UPDATE SET value=excluded.value`, name, string(raw)); err != nil {
			return err
		}
	}
	return nil
}

var lastDigits = regexp.MustCompile(`^(.*?)(\d+)(\D*)$`)

// patternOf turns a number someone used into the pattern behind it: RE-2026-0118 is RE-{YYYY}-{0000}.
func patternOf(number string, day sales.Day) (pattern string, count int, ok bool) {
	m := lastDigits.FindStringSubmatch(strings.TrimSpace(number))
	if m == nil || strings.ContainsAny(number, "{}") {
		return "", 0, false
	}
	head, digits, tail := m[1], m[2], m[3]
	year := ""
	if !day.IsZero() {
		year = day.String()[:4]
	}
	// 20260118 counts within the year without a mark between the two.
	if year != "" && !strings.Contains(head, year) && strings.HasPrefix(digits, year) && len(digits) > 5 {
		head, digits = head+year, digits[4:]
	}
	count, err := strconv.Atoi(digits)
	if err != nil || len(digits) > 9 || count == 0 {
		return "", 0, false
	}
	if year != "" {
		if strings.Contains(head, year) {
			head = strings.Replace(head, year, "{YYYY}", 1)
		} else if i := strings.Index(head, year[2:]); i >= 0 && (i == 0 || head[i-1] < '0' || head[i-1] > '9') && (i+2 == len(head) || head[i+2] < '0' || head[i+2] > '9') {
			head = head[:i] + "{YY}" + head[i+2:]
		}
	}
	return head + "{" + strings.Repeat("0", len(digits)) + "}" + tail, count, true
}
