package books

import (
	"bytes"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/paper"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/sales/salestest"
)

func TestPatterns(t *testing.T) {
	day := sales.On(2026, 3, 1)
	for number, want := range map[string]string{
		"2026-0042": "{YYYY}-{0000}", "RE-2026-118": "RE-{YYYY}-{000}", "26/017": "{YY}/{000}", "20260118": "{YYYY}{0000}", "R4711": "R{0000}", "1042": "{0000}", "RE26-7-A": "RE{YY}-{0}-A",
	} {
		if got, _, ok := patternOf(number, day); got != want || !ok || !pattern.MatchString(got) {
			t.Errorf("%s: %s, want %s", number, got, want)
		}
	}
	if _, _, ok := patternOf("ohne", day); ok {
		t.Error("a number without digits")
	}
}

func TestLearnCompany(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	if _, _, err := o.DB.Exec(o.ctx, `DELETE FROM setting`); err != nil {
		t.Fatal(err)
	}
	d := salestest.Plain()
	d.Date, d.Due = o.Today().Plus(-20), o.Today().Plus(-9)
	d.Number = d.Date.String()[:4] + "-0042"
	pdf, _, err := paper.Invoice(d, paper.Look{})
	if err != nil {
		t.Fatal(err)
	}
	f, err := o.Files.Put(o.ctx, "alt.pdf", bytes.NewReader(pdf))
	if err != nil {
		t.Fatal(err)
	}
	v := do[CompanyView](o, "learnCompany", `{"file":`+num(f.ID)+`}`)
	c := v.Company
	if c.Seller.Name != d.Seller.Name || c.Seller.City != d.Seller.City || c.Seller.IBAN == "" || c.Terms.Days != 11 || c.Numbers.Invoice != "{YYYY}-{0000}" || v.Next.Invoice != d.Date.String()[:4]+"-0043" || len(v.Gaps) != 0 {
		t.Fatalf("%+v\n%+v", c, v.Gaps)
	}
}
