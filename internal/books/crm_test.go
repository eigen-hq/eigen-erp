package books

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The CRM, played by a small server behind the cell's gateway.
func TestCustomersFromTheCRM(t *testing.T) {
	type company struct {
		ID          int64  `json:"id"`
		Name        string `json:"name"`
		Street      string `json:"street,omitempty"`
		Zip         string `json:"zip,omitempty"`
		City        string `json:"city,omitempty"`
		Country     string `json:"country,omitempty"`
		VAT         string `json:"vat,omitempty"`
		BillingMail string `json:"billingMail,omitempty"`
		Standing    string `json:"standing,omitempty"`
	}
	type find struct {
		Q     string `json:"q,omitempty"`
		Limit int    `json:"limit,omitempty"`
	}
	type found struct {
		Companies []company `json:"companies"`
		Total     int       `json:"total"`
	}
	all := []company{
		{ID: 12, Name: "Architekturbüro Weber GmbH", Street: "Lindenallee 4", Zip: "50968", City: "Köln", Country: "DE", VAT: "DE214578930", BillingMail: "rechnung@weber.example", Standing: "wartet auf das Angebot"},
		{ID: 13, Name: "Bäckerei Nord", Street: "Hafen 1", Zip: "20457", City: "Hamburg", Country: "DE"},
		{ID: 14, Name: "Bäckerei Nord Filiale Altona", Street: "Markt 2", Zip: "22765", City: "Hamburg", Country: "DE"},
	}
	asked := 0
	s := mcp.NewServer(&mcp.Implementation{Name: "gateway", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "crm_findCompanies"}, func(_ context.Context, _ *mcp.CallToolRequest, in find) (*mcp.CallToolResult, found, error) {
		asked++
		out := found{Companies: []company{}}
		for _, c := range all {
			if strings.Contains(strings.ToLower(c.Name), strings.ToLower(in.Q)) {
				out.Companies = append(out.Companies, c)
			}
		}
		return nil, out, nil
	})
	o := newOffice(t)
	o.others(s)

	// Typing a name shows who the CRM knows.
	l := do[struct {
		Partners []PartnerLine `json:"partners"`
		Others   []Other       `json:"others"`
	}](o, "listPartners", `{"text":"web","crm":true}`)
	if len(l.Partners) != 0 || len(l.Others) != 1 || l.Others[0].City != "Köln" {
		t.Fatalf("%+v", l)
	}
	// Said the way people say it, the invoice has the whole address.
	draft := func(name string) DocumentView {
		return do[DocumentView](o, "createDocument", `{"customer":{"name":"`+name+`"},"from":"2026-03-02","lines":[{"title":"Regal","qty":1,"unit":"piece","price":500}]}`)
	}
	d := draft("Architekturbüro Weber")
	if x := d.Document.Doc.Buyer; x.Street != "Lindenallee 4" || x.Email != "rechnung@weber.example" || x.VatID != "DE214578930" || len(d.Gaps) != 0 {
		t.Fatalf("%+v %+v", x, d.Gaps)
	}
	p := do[PartnerView](o, "getPartner", `{"crm":"company/12"}`)
	if p.Partner.ID != d.Document.Partner {
		t.Fatalf("%+v", p.Partner)
	}
	// Whom we know well is not looked up again.
	before := asked
	if again := draft("Architekturbüro Weber"); again.Document.Partner != p.Partner.ID || asked != before {
		t.Fatalf("asked %d times more, %+v", asked-before, again.Document)
	}
	// Two that could be meant: a gap to fill, no guess.
	if x := draft("Nord"); x.Document.Doc.Buyer.Street != "" || len(x.Gaps) == 0 {
		t.Fatalf("%+v", x.Document.Doc.Buyer)
	}
	if x := draft("Bäckerei Nord"); x.Document.Doc.Buyer.Street != "Hafen 1" {
		t.Fatalf("%+v", x.Document.Doc.Buyer)
	}
}
