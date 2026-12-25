package books

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/eigen-hq/eigen-kit/auth"
	"github.com/eigen-hq/eigen-kit/cell"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// others connects the office to the tools of other apps, as the cell's gateway does.
func (o *office) others(s *mcp.Server) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"t","expires_in":300}`))
	})
	mux.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, nil))
	srv := httptest.NewServer(mux)
	o.t.Cleanup(srv.Close)
	o.Cell.Tools, o.Cell.TokenURL, o.Cell.ClientID = srv.URL+"/mcp", srv.URL+"/token", "erp"
	o.Cell.Token = func(context.Context, string) (string, error) { return "mine", nil }
}

// The app for working time, played by a small server behind the cell's gateway. Its tools take and
// give what Eigen HR's do; anything it does not know is refused, as there.
func TestHoursFromElsewhere(t *testing.T) {
	t.Parallel()
	type activity struct {
		ID   string `json:"id,omitempty"`
		Name string `json:"name"`
	}
	type project struct {
		Source     string     `json:"source,omitempty"`
		External   string     `json:"externalId,omitempty"`
		Number     string     `json:"number,omitempty"`
		Name       string     `json:"name"`
		Customer   string     `json:"customer,omitempty"`
		Billable   *bool      `json:"billable,omitempty"`
		Open       *bool      `json:"open,omitempty"`
		Activities []activity `json:"activities,omitempty"`
		Managers   []string   `json:"managers,omitempty"`
		URL        string     `json:"url,omitempty"`
	}
	type ask struct {
		Source   string `json:"source,omitempty"`
		External string `json:"externalId,omitempty"`
		From     string `json:"from,omitempty"`
		To       string `json:"to,omitempty"`
		State    string `json:"state,omitempty"`
	}
	type person struct {
		Username string `json:"username"`
		Name     string `json:"name"`
	}
	type entry struct {
		ID       string `json:"id"`
		Person   person `json:"person"`
		Date     string `json:"date"`
		Minutes  int    `json:"minutes"`
		Activity string `json:"activity,omitempty"`
		Note     string `json:"note,omitempty"`
		Billable bool   `json:"billable"`
		State    string `json:"state"`
	}
	type entries struct {
		Entries []entry `json:"entries"`
		Minutes int     `json:"minutes"`
	}
	type invoice struct {
		Number string `json:"number"`
		URL    string `json:"url,omitempty"`
	}
	type mark struct {
		IDs     []string `json:"ids"`
		Invoice invoice  `json:"invoice"`
		Release bool     `json:"release,omitempty"`
	}
	type none struct{}
	var mu sync.Mutex // the app is asked in the background, too
	var kept []project
	var marks []mark
	var later []entry
	s := mcp.NewServer(&mcp.Implementation{Name: "gateway", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "hr_keepProject"}, func(_ context.Context, _ *mcp.CallToolRequest, in project) (*mcp.CallToolResult, none, error) {
		mu.Lock()
		defer mu.Unlock()
		kept = append(kept, in)
		return nil, none{}, nil
	})
	mcp.AddTool(s, &mcp.Tool{Name: "hr_listProjectTime"}, func(_ context.Context, _ *mcp.CallToolRequest, in ask) (*mcp.CallToolResult, entries, error) {
		mu.Lock()
		defer mu.Unlock()
		if !slices.ContainsFunc(kept, func(p project) bool { return p.Source == in.Source && p.External == in.External }) {
			return nil, entries{}, errors.New("no such project")
		}
		jonas := person{"jonas", "Jonas Becker"}
		return nil, entries{Minutes: 570, Entries: append(later, []entry{
			{ID: "t7f3", Person: jonas, Date: "2026-02-26", Minutes: 480, Activity: "Montage", Note: "Regale", Billable: true, State: "approved"},
			{ID: "t7f4", Person: jonas, Date: "2026-02-27", Minutes: 90, Activity: "Montage", Billable: true, State: "open"},
		}...)}, nil
	})
	mcp.AddTool(s, &mcp.Tool{Name: "hr_markTimeBilled"}, func(_ context.Context, _ *mcp.CallToolRequest, in mark) (*mcp.CallToolResult, none, error) {
		marks = append(marks, in)
		return nil, none{}, nil
	})
	o := newOffice(t)
	id := do[ProjectView](o, "saveProject", `{"change":{"name":"Umbau Café","customer":`+cafe+`,"rate":80,"activities":["Montage"]}}`).Project.ID

	// The app comes later than the project: the first look tells it, the next one brings the hours.
	o.others(s)
	if v := do[ProjectView](o, "getProject", `{"id":`+num(id)+`}`); v.Elsewhere != "hr" { // before the first hour, too
		t.Fatalf("time is booked in %q", v.Elsewhere)
	}
	o.soon("the project is told", func() bool { mu.Lock(); defer mu.Unlock(); return len(kept) == 1 })
	if len(kept) != 1 || kept[0].Name != "Umbau Café" || len(kept[0].Activities) != 1 || kept[0].Activities[0].ID != "Montage" || !slices.Equal(kept[0].Managers, []string{"mia"}) {
		t.Fatalf("%+v", kept)
	}
	// tell runs what waits in the background to be passed on.
	tell := func() {
		raw, err := store.One[string](o.ctx, o.DB, `SELECT payload FROM kit_job WHERE kind='mark' AND state='waiting'`)
		if err != nil {
			t.Fatal(err)
		}
		var in markJob
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			t.Fatal(err)
		}
		o.job(func(ctx context.Context) error { return o.markBilled(ctx, in) })
		if _, _, err := o.DB.Exec(o.ctx, `DELETE FROM kit_job WHERE kind='mark'`); err != nil {
			t.Fatal(err)
		}
	}
	// Later somebody looks, and they are there without a press. An AI looks once and gets them with its answer.
	look := func() { o.looksMu.Lock(); clear(o.looks); o.looksMu.Unlock() }
	look()
	do[ProjectView](o, "getProject", `{"id":`+num(id)+`}`)
	o.soon("the hours are here", func() bool { return do[ProjectView](o, "getProject", `{"id":`+num(id)+`}`).Sum.Worked == 570 })
	acts := func() int { return one[int](o, `SELECT count(*) FROM kit_act WHERE op='fetchTime'`) }
	was := acts()
	look()
	v, err := o.R.Run(who.As(o.ctx, who.Assistant), "getProject", json.RawMessage(`{"id":`+num(id)+`}`))
	if err != nil || v.(ProjectView).Sum.Open != 480 || acts() != was {
		t.Fatalf("%v %+v, %d entries in the log for nothing new", err, v, acts()-was)
	}
	// In the morning nobody has to look: whoever leads the project is asked for.
	mu.Lock()
	later = []entry{{ID: "t7f5", Person: person{"lea", "Lea Vogt"}, Date: "2026-03-01", Minutes: 30, Billable: false, State: "approved"}}
	mu.Unlock()
	if _, _, err := o.DB.Exec(o.ctx, `INSERT INTO kit_person (sub, username, name, active) VALUES ('mia','mia','Mia Sommer',1) ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	o.job(o.fetchHours)
	if n := one[int](o, `SELECT sum(minutes) FROM worked`); n != 600 || acts() != was+1 {
		t.Fatalf("%d minutes, %d entries in the log", n, acts()-was)
	}
	d := do[DocumentView](o, "billProject", `{"project":`+num(id)+`}`)
	if d.Hours != 8000 {
		t.Fatalf("%s hours", d.Hours.Decimal())
	}
	if d.Document.Net != 64000 { // eight confirmed hours; the open ones wait
		t.Fatalf("%+v", d.Document)
	}
	d = do[DocumentView](o, "sendDocument", `{"id":`+num(d.Document.ID)+`}`)
	tell()
	if len(marks) != 1 || !slices.Equal(marks[0].IDs, []string{"t7f3"}) || marks[0].Invoice.Number != d.Document.Number || !strings.HasSuffix(marks[0].Invoice.URL, "/income/"+num(d.Document.ID)) || marks[0].Release {
		t.Fatalf("%+v", marks)
	}
	if _, err := o.R.Run(o.ctx, "billProject", json.RawMessage(`{"project":`+num(id)+`}`)); err == nil || !strings.Contains(err.Error(), "about 1.5 h, and only confirmed ones") {
		t.Fatal(err)
	}
	do[Cancelled](o, "cancelInvoice", `{"id":`+num(d.Document.ID)+`}`)
	tell()
	if len(marks) != 2 || !marks[1].Release {
		t.Fatalf("%+v", marks)
	}

	// Lea only ever comes with an assistant of their own, so no session of theirs is open here. What the
	// token of the call opens stays open for what happens a moment later.
	o.Cell.Token = func(context.Context, string) (string, error) { return "", auth.ErrAway }
	id = do[ProjectView](o, "saveProject", `{"change":{"name":"Theke","customer":`+cafe+`,"rate":80}}`).Project.ID
	lea := who.With(o.ctx, who.Person{Sub: "lea", Username: "lea", Admin: true, Lang: "en", Via: who.Assistant})
	bill := json.RawMessage(`{"project":` + num(id) + `}`)
	if _, err := o.R.Run(lea, "billProject", bill); fault.Of(err).Code != "hours-away" {
		t.Fatal(err)
	}
	mu.Lock()
	kept = append(kept, project{Source: "erp", External: num(id)})
	mu.Unlock()
	lea = cell.WithBearer(lea, "leas")
	v, err = o.R.Run(lea, "getProject", json.RawMessage(`{"id":`+num(id)+`}`))
	if err != nil || v.(ProjectView).Sum.Open != 480 {
		t.Fatalf("%v %+v", err, v)
	}
	v, err = o.R.Run(lea, "billProject", bill)
	if err != nil {
		t.Fatal(err)
	}
	o.Cell = &cell.Cell{Tools: o.Cell.Tools, TokenURL: o.Cell.TokenURL, ClientID: o.Cell.ClientID, Token: o.Cell.Token} // an hour later
	clear(o.tools)
	if _, err := o.R.Run(op.Granted(lea), "issueDocument", json.RawMessage(`{"id":`+num(v.(DocumentView).Document.ID)+`}`)); err != nil {
		t.Fatal(err)
	}
	tell()
	if len(marks) != 3 || marks[2].Release {
		t.Fatalf("%+v", marks)
	}
}
