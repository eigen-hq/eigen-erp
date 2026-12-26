package books

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The CRM, played by a small server behind the cell's gateway.
func TestCustomersFromTheCRM(t *testing.T) {
	t.Parallel()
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
	type person struct {
		Name  string   `json:"name"`
		Role  string   `json:"role,omitempty"`
		Mails []string `json:"mails,omitempty"`
		Left  string   `json:"left,omitempty"`
	}
	type whole struct {
		Company company  `json:"company"`
		People  []person `json:"people"`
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
	mcp.AddTool(s, &mcp.Tool{Name: "crm_getCompany"}, func(_ context.Context, _ *mcp.CallToolRequest, in struct {
		ID int64 `json:"id"`
	}) (*mcp.CallToolResult, whole, error) {
		people := []person{{Name: "Nora Nord", Role: "Inhaberin", Mails: []string{"nora@nord.example"}}, {Name: "Ohne Adresse"}}
		if in.ID == 14 {
			people = append([]person{{Name: "Tom Alt", Mails: []string{"alt@nord.example"}}, {Name: "Früher Da", Mails: []string{"da@nord.example"}, Left: "2025-12-31"}}, people...)
		}
		return nil, whole{all[in.ID-12], people}, nil
	})
	o := newOffice(t)
	o.others(s)

	// Typing a name shows who the CRM knows.
	l := do[struct {
		Partners []PartnerLine `json:"partners"`
		Others   []Other       `json:"others"`
		CRM      string        `json:"crm"`
	}](o, "listPartners", `{"text":"web","crm":true}`)
	if l.CRM != crmAsked || len(l.Partners) != 0 || len(l.Others) != 1 || l.Others[0].City != "Köln" {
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
	x := draft("Bäckerei Nord")
	if x.Document.Doc.Buyer.Street != "Hafen 1" {
		t.Fatalf("%+v", x.Document.Doc.Buyer)
	}
	// No address for invoices there: the people it knows are offered.
	w := do[struct {
		Contacts []Contact `json:"contacts"`
	}](o, "listContacts", `{"partner":`+num(x.Document.Partner)+`}`)
	if len(w.Contacts) != 1 || w.Contacts[0] != (Contact{"Nora Nord", "Inhaberin", "nora@nord.example"}) {
		t.Fatalf("%+v", w)
	}
	// An AI that names no address asks with hers, for a person to see before their yes.
	ai := who.As(o.ctx, who.Assistant)
	out, err := o.R.Run(ai, "sendDocument", json.RawMessage(`{"id":`+num(x.Document.ID)+`}`))
	card, ok := out.(desk.Waiting)
	if err != nil || !ok || one[string](o, `SELECT coalesce(input->>'$.to','') FROM proposal WHERE id=?`, card.Proposal) != "nora@nord.example" || !strings.Contains(one[string](o, `SELECT title FROM proposal WHERE id=?`, card.Proposal), "nora@nord.example") {
		t.Fatalf("%+v %v", out, err)
	}
	// Whoever left there is asked no more, and a name with more to it is somebody else.
	// The CRM knows the country too, so the paper is German also where the app speaks English.
	o.Config.Lang = "en"
	altona := draft("Bäckerei Nord Filiale Altona")
	if altona.Document.Partner == x.Document.Partner || altona.Document.Doc.Buyer.Zip != "22765" || altona.Doc.Lang != "de" {
		t.Fatalf("%+v", altona.Document.Doc.Buyer)
	}
	w = do[struct {
		Contacts []Contact `json:"contacts"`
	}](o, "listContacts", `{"partner":`+num(altona.Document.Partner)+`}`)
	if len(w.Contacts) != 2 || w.Contacts[0].Name != "Tom Alt" {
		t.Fatalf("%+v", w)
	}
	if v := do[DocumentView](o, "sendDocument", `{"id":`+num(x.Document.ID)+`,"to":"nora@nord.example"}`); v.Document.SentTo != "nora@nord.example" {
		t.Fatalf("%+v", v.Document)
	}
}

// Before a CRM is there, or while the gateway is away, the office works as if it had never heard of
// one, and does not ask at every letter somebody types.
func TestOtherAppsAway(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	look := func(q string) (how string) {
		t.Helper()
		l := do[struct {
			Others []Other `json:"others"`
			CRM    string  `json:"crm"`
		}](o, "listPartners", `{"text":"`+q+`","crm":true}`)
		if len(l.Others) != 0 {
			t.Fatalf("%+v", l)
		}
		return l.CRM
	}
	o.others(mcp.NewServer(&mcp.Implementation{Name: "gateway", Version: "1"}, nil))
	if how := look("web"); how != crmNone { // "not connected" is not "not known there"
		t.Fatalf("%q", how)
	}
	o = newOffice(t)
	o.others(mcp.NewServer(&mcp.Implementation{Name: "gateway", Version: "1"}, nil))
	asked := 0
	away := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(away.Close)
	o.Cell.TokenURL = away.URL
	for _, q := range []string{"w", "we", "web"} {
		if how := look(q); len(q) > 1 && how != crmAway {
			t.Fatalf("%q", how)
		}
	}
	first := asked
	d := do[DocumentView](o, "createDocument", `{"customer":{"name":"Weber"},"lines":[{"title":"Regal","qty":1,"unit":"piece","price":500}]}`)
	if first == 0 || first > 3 || asked != first || len(d.Gaps) == 0 {
		t.Fatalf("asked %d, then %d; %+v", first, asked, d.Gaps)
	}
}
