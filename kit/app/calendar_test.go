package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	ics "github.com/arran4/golang-ical"

	"github.com/eigen-hq/eigen-kit/who"
)

func TestCalendar(t *testing.T) {
	sent := 0
	a := notes(&sent)
	a.DemoPeople = []who.Person{{Sub: "ada", Name: "Ada", Username: "ada", Lang: "de"}, {Sub: "ben", Name: "Ben", Username: "ben", Lang: "en"}}
	var broken error
	place := "Hamburg; Hafen, Tor 3"
	a.Calendar = func(ctx context.Context, k *Kit) ([]Entry, error) {
		p := who.From(ctx)
		return []Entry{
			{UID: "leave/1", Title: "Urlaub", Start: "2026-03-28", End: "2026-03-31"},
			{UID: "due/2", Title: p.Sub + " " + p.Lang, Start: "2026-12-31"},
			{UID: "meeting/3", Title: "Zeile\r\nzwei \x00", Start: "2026-03-30T08:00:00.000Z", End: "2026-03-30T09:30:00Z", Place: place, Ref: "note/3", Note: strings.Repeat("Größe ", 40), Busy: true},
			{UID: "call/4", Title: "kurz", Start: "2026-03-30T08:00:00Z", End: "2026-03-29T08:00:00Z"},
			{UID: "", Title: "nameless", Start: "2026-03-30"},
			{UID: "bad/5", Title: "nowhen", Start: "soon"},
		}, broken
	}
	var records strings.Builder
	t.Setenv("APP_URL", "https://notes.example")
	k, err := New(t.Context(), a, slog.New(slog.NewTextHandler(&records, nil)), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	h := k.Handler()
	call := func(name, in, as string) (out CalendarAddress) {
		t.Helper()
		w := ask(h, "POST", "/api/"+name, in, "Cookie", "__Host-as="+as)
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 {
			t.Fatal(name, w.Code, w.Body)
		}
		return out
	}
	path := func(a CalendarAddress) string { return strings.TrimPrefix(a.Address, "https://notes.example") }

	// Looking makes none; it is there once the person wants it, and stays the same.
	if a := call("getCalendarAddress", `{}`, "ada"); a.There || a.Address != "" || a.Page != "https://notes.example/settings#calendar" {
		t.Fatalf("%+v", a)
	}
	one := call("getCalendarAddress", `{"create":true}`, "ada")
	if !regexp.MustCompile(`^/calendar/[\w-]{43}\.ics$`).MatchString(path(one)) || call("getCalendarAddress", `{"create":true}`, "ada") != one || call("getCalendarAddress", `{}`, "ada") != one {
		t.Fatalf("%+v", one)
	}
	if b := call("getCalendarAddress", `{}`, "ben"); b.There {
		t.Fatal("Ben has Ada's")
	}
	ben := call("getCalendarAddress", `{"create":true}`, "ben")

	w := ask(h, "GET", path(one), "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "text/calendar; charset=utf-8" {
		t.Fatal(w.Code, w.Header())
	}
	raw := w.Body.String()
	for _, want := range []string{
		"DTSTART;VALUE=DATE:20260328\r\nDTEND;VALUE=DATE:20260401\r\n", // the last day counts
		"DTSTART;VALUE=DATE:20261231\r\nDTEND;VALUE=DATE:20270101\r\n",
		"DTSTART:20260330T080000Z\r\nDTEND:20260330T093000Z\r\n",
		"UID:meeting/3@notes.example\r\n", "SUMMARY:ada de\r\n", "SUMMARY:Zeile zwei\r\n",
		`LOCATION:Hamburg\; Hafen\, Tor 3`, "URL:https://notes.example/to/note/3\r\n", "TRANSP:OPAQUE", "TRANSP:TRANSPARENT",
		"REFRESH-INTERVAL;VALUE=DURATION:PT1H\r\n", "X-PUBLISHED-TTL:PT1H\r\n", "X-WR-CALNAME:Notes\r\n",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("no %q in\n%s", want, raw)
		}
	}
	for _, l := range strings.Split(raw, "\r\n") {
		if len(l) > 75 || strings.Contains(l, "\n") {
			t.Errorf("a line of %d: %q", len(l), l)
		}
	}
	c, err := ics.ParseCalendar(strings.NewReader(raw))
	if err != nil || len(c.Events()) != 4 {
		t.Fatalf("%v in %s", err, raw)
	}
	if at, err := c.Events()[0].GetDtStampTime(); err != nil || time.Since(at) > time.Minute {
		t.Error("written when?", at, err)
	}
	if s := ask(h, "GET", path(ben), "").Body.String(); !strings.Contains(s, "SUMMARY:ben en") || strings.Contains(s, "ada") {
		t.Error("Ben's:", s)
	}

	// Nothing new: nothing sent. Something new: another tag.
	tag := w.Header().Get("ETag")
	if w := ask(h, "GET", path(one), "", "If-None-Match", tag); w.Code != 304 {
		t.Error("sent again", w.Code)
	}
	place = "Bremen"
	if w := ask(h, "GET", path(one), "", "If-None-Match", tag); w.Code != 200 {
		t.Error("the change did not arrive", w.Code)
	}

	// Trouble of ours is no reason to throw the calendar away.
	broken = errors.New("no such table")
	if w := ask(h, "GET", path(one), ""); w.Code != 503 || strings.Contains(w.Body.String(), "table") {
		t.Error(w.Code, w.Body)
	}
	broken = nil

	// An AI hears that it is there and where, never the address, also not from a yes it brings back.
	mcp := func(name, in string) string {
		w := ask(h, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+name+`","arguments":`+in+`}}`, "Accept", "application/json, text/event-stream")
		return w.Body.String()
	}
	if s := mcp("getCalendarAddress", `{"create":true}`); !strings.Contains(s, "settings#calendar") || strings.Contains(s, "/calendar/") || strings.Contains(s, ".ics") {
		t.Error("over MCP:", s)
	}
	if s := mcp("renewCalendarAddress", `{}`); !strings.Contains(s, "waits") || ask(h, "GET", path(one), "").Code != 200 {
		t.Error("renewed without a yes:", s)
	}
	ps, err := k.Desk.Open(t.Context(), "ada")
	if err != nil || len(ps) != 1 {
		t.Fatal(ps, err)
	}
	if s := mcp("acceptProposal", `{"id":1,"title":"Make a new calendar address"}`); strings.Contains(s, "/calendar/") || strings.Contains(s, ".ics") || ask(h, "GET", path(one), "").Code != 404 {
		t.Error("the yes told it, or did nothing:", s)
	}

	// The old one stops at once.
	call("renewCalendarAddress", `{}`, "ada")
	two := call("getCalendarAddress", `{}`, "ada")
	if two.Address == one.Address || !two.There {
		t.Fatal("not renewed")
	}
	gone := func(at string) {
		t.Helper()
		if w := ask(h, "GET", at, "", "Accept-Language", "de"); w.Code != 404 || !strings.Contains(w.Body.String(), "gilt nicht mehr") {
			t.Error(at, w.Code, w.Body)
		}
	}
	gone(path(one))
	gone("/calendar/" + strings.Repeat("A", 43) + ".ics")
	gone("/calendar/.ics")
	if w := ask(h, "GET", path(two), ""); w.Code != 200 {
		t.Error("the new one", w.Code)
	}
	if w := ask(h, "GET", "/calendar/2026-03", ""); w.Code != 200 || w.Body.String() != "<html>page" {
		t.Error("the app's own page", w.Code, w.Body)
	}

	// Whoever is locked out has no calendar either.
	k.Auth.Demo = nil
	if _, _, err := k.DB.Exec(t.Context(), `UPDATE kit_person SET active=0 WHERE sub='ben'`); err != nil {
		t.Fatal(err)
	}
	gone(path(ben))
	if w := ask(h, "GET", path(two), ""); w.Code != 200 {
		t.Error("the others", w.Code)
	}
	k.Auth.Demo = a.DemoPeople
	if a := call("dropCalendarAddress", `{}`, "ada"); a.There {
		t.Error("still there")
	}
	gone(path(two))

	// The secret lies nowhere in clear, and no record has it.
	var kept struct{ Hash, Key string }
	if err := k.DB.Reader(t.Context()).QueryRowContext(t.Context(), `SELECT hash, key FROM x_calendar`).Scan(&kept.Hash, &kept.Key); err != nil {
		t.Fatal(err)
	}
	secret := strings.TrimSuffix(strings.TrimPrefix(path(ben), "/calendar/"), ".ics")
	if strings.Contains(kept.Hash+kept.Key, secret) {
		t.Error("in clear")
	}
	log := ask(h, "POST", "/api/listLog", `{}`, "X-Lang", "de").Body.String() + ask(h, "POST", "/api/listProposals", `{"state":"all"}`).Body.String() + records.String()
	for _, a := range []CalendarAddress{one, two, ben} {
		if strings.Contains(log, strings.TrimSuffix(strings.TrimPrefix(path(a), "/calendar/"), ".ics")) {
			t.Error("a secret in the records")
		}
	}
	for _, want := range []string{"angelegt", "die alte gilt nicht mehr", "Kalenderadresse gelöscht"} {
		if !strings.Contains(log, want) {
			t.Errorf("no %q in the log: %s", want, log)
		}
	}

	limited := false
	for range 130 {
		limited = limited || ask(h, "GET", "/calendar/x.ics", "").Code == http.StatusTooManyRequests
	}
	if !limited {
		t.Error("anyone may try for ever")
	}
}

// An app without a calendar offers none.
func TestNoCalendar(t *testing.T) {
	sent := 0
	k, err := New(t.Context(), notes(&sent), slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	if k.R.Get("getCalendarAddress") != nil {
		t.Error("an address to nothing")
	}
}
