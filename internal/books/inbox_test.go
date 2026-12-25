package books

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/eigen-hq/eigen-kit/who"
)

// The platform's part is played by a small server: one shared mailbox is there, more can be made.
func TestInbox(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	type app struct {
		Name string `json:"name"`
	}
	type box struct {
		Name    string `json:"name"`
		Address string `json:"address"`
		Apps    []app  `json:"apps"`
	}
	boxes := []*box{{Name: "info", Address: "info@sommer.example"}}
	find := func(name string) *box {
		for _, b := range boxes {
			if b.Name == name {
				return b
			}
		}
		return nil
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"t","expires_in":300}`))
	})
	mux.HandleFunc("GET /v0/mailboxes", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"domain": "sommer.example", "host": "mail.sommer.example", "shared": boxes})
	})
	mux.HandleFunc("POST /v0/shared-mailboxes", func(w http.ResponseWriter, r *http.Request) {
		var in box
		_ = json.NewDecoder(r.Body).Decode(&in)
		if find(in.Name) != nil {
			w.WriteHeader(http.StatusConflict)
			return
		}
		boxes = append(boxes, &box{Name: in.Name, Address: in.Name + "@sommer.example"})
		_, _ = w.Write([]byte(`{}`))
	})
	mux.HandleFunc("PUT /v0/shared-mailboxes/{name}/apps/{app}", func(w http.ResponseWriter, r *http.Request) {
		b := find(r.PathValue("name"))
		b.Apps = append(b.Apps, app{r.PathValue("app")})
		_, _ = w.Write([]byte(`{}`))
	})
	mux.HandleFunc("DELETE /v0/shared-mailboxes/{name}/apps/{app}", func(w http.ResponseWriter, r *http.Request) {
		b := find(r.PathValue("name"))
		b.Apps = slices.DeleteFunc(b.Apps, func(a app) bool { return a.Name == r.PathValue("app") })
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	o.Demo = false // the example only pretends
	if in := do[Inbox](o, "getInbox", `{}`); in.Can || len(in.Addresses) != 0 {
		t.Fatalf("without a platform: %+v", in)
	}
	o.Cell.API, o.Cell.TokenURL, o.Cell.ClientID = srv.URL, srv.URL+"/token", "erp"
	o.Cell.Token = func(context.Context, string) (string, error) { return "mine", nil }
	if in := do[Inbox](o, "getInbox", `{}`); !in.Can || in.Domain != "sommer.example" || in.Name != "rechnungen" {
		t.Fatalf("%+v", in)
	}
	// A new address, typed with everything behind it.
	in := do[Inbox](o, "openInbox", `{"name":"Rechnungen@sommer.example"}`)
	if !slices.Equal(in.Addresses, []string{"rechnungen@sommer.example"}) || len(boxes) != 2 {
		t.Fatalf("%+v %+v", in, boxes)
	}
	// One that is there already is taken, not made again.
	if in = do[Inbox](o, "openInbox", `{"name":"info"}`); len(in.Addresses) != 2 || len(boxes) != 2 {
		t.Fatalf("%+v", in)
	}
	if in = do[Inbox](o, "closeInbox", `{"address":"info@sommer.example"}`); !slices.Equal(in.Addresses, []string{"rechnungen@sommer.example"}) {
		t.Fatalf("%+v", in)
	}
	// Whoever is no admin sees the addresses that are read, but sets up none.
	p := who.From(o.ctx)
	p.Admin = false
	o.keeper(p.Sub)
	o.ctx = who.With(o.ctx, p)
	if in = do[Inbox](o, "getInbox", `{}`); in.Can {
		t.Fatalf("%+v", in)
	}
}
