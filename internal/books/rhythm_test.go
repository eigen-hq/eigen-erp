package books

import (
	"strings"
	"testing"
)

// At the start of a year the office says how often the VAT is reported now, by what it came to in the year before.
func TestHowOftenVatIsReported(t *testing.T) {
	t.Parallel()
	year := func(t *testing.T, tax, price string) *office {
		o := newOffice(t)
		o.t = t
		o.own(tax)
		o.day(2026, 1, 12)
		o.invoice(cafe, price)
		if o.job(o.watchRhythm); o.rhythm() != "" {
			t.Fatal("the year has only begun, and nothing is known of the one before")
		}
		o.day(2026, 12, 28)
		if o.job(o.watchRhythm); o.rhythm() != "" {
			t.Fatal("the year is not over")
		}
		o.day(2027, 1, 4)
		o.job(o.watchRhythm)
		return o
	}
	every := func(o *office) string {
		return do[CompanyView](o, "getCompany", `{}`).Company.Tax.Every
	}
	t.Run("more than 9,000 euros", func(t *testing.T) {
		t.Parallel()
		o := year(t, `"every":"quarter"`, "50000")
		c := o.card("rhythm")
		if s := noNBSP(c.Why); !strings.Contains(s, "9.500 €") || !strings.Contains(s, "10. Februar 2027") {
			t.Fatal(s)
		}
		do[any](o, "acceptProposal", `{"id":`+num(c.ID)+`}`)
		if o.job(o.watchRhythm); o.rhythm() != "" || every(o) != "month" {
			t.Fatal(o.rhythm(), every(o))
		}
		// The last quarter stays one, and January is a month.
		if v := do[VatView](o, "getVat", `{}`); v.Period != "2026-Q4" {
			t.Error(v.Period)
		}
		o.day(2027, 2, 3)
		if v := do[VatView](o, "getVat", `{}`); v.Period != "2027-01" || v.Until != "2027-02-10" {
			t.Error(v.Period, v.Until)
		}
	})
	t.Run("less", func(t *testing.T) {
		t.Parallel()
		o := year(t, `"later":true`, "10000")
		c := o.card("rhythm")
		if s := noNBSP(c.Why); !strings.Contains(s, "1.900 €") || !strings.Contains(s, "10. Mai 2027") || !strings.Contains(s, "ganz davon befreien") || !strings.Contains(s, "erst 2026 gegründet") {
			t.Fatal(s)
		}
		// Whoever says no is not asked again, and nothing changes.
		do[any](o, "declineProposal", `{"id":`+num(c.ID)+`}`)
		if o.job(o.watchRhythm); o.rhythm() != "" || every(o) != "month" {
			t.Fatal(o.rhythm(), every(o))
		}
	})
	t.Run("nothing to change", func(t *testing.T) {
		t.Parallel()
		if o := year(t, `"every":"quarter"`, "10000"); o.rhythm() != "" {
			t.Error("a quarter is right:", o.rhythm())
		}
		o := year(t, "", "10000")
		if o.rhythm() == "" {
			t.Fatal("one card")
		}
		o.reports("2026-12")
		o.day(2027, 2, 2)
		o.reports("2027-01")
		if o.job(o.watchRhythm); o.rhythm() != "" {
			t.Error("reported already:", o.rhythm())
		}
		o = year(t, "", "10000")
		do[CompanyView](o, "updateCompany", `{"change":{"advisor":{"email":"kanzlei@example.org"}}}`)
		if o.job(o.whoReports); o.rhythm() != "" {
			t.Error("the tax advisor knows:", o.rhythm())
		}
	})
}

func (o *office) rhythm() string {
	o.t.Helper()
	for _, c := range o.cards() {
		if c.Kind == "rhythm" {
			return c.Title
		}
	}
	return ""
}
