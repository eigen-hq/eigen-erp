package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// clock is a small app of its own: people press when they come, also in a cellar.
func clock() App {
	return App{Name: "clock", Title: "Clock", Version: "1",
		Migrations: fstest.MapFS{"001_clock.sql": {Data: []byte(`CREATE TABLE come (id INTEGER PRIMARY KEY, sub TEXT NOT NULL, at TEXT NOT NULL);`)}},
		UI: fstest.MapFS{
			"index.html":            {Data: []byte(`<html><head><link rel="stylesheet" href="/assets/index-1.css"></head><body></body></html>`)},
			"assets/index-1.css":    {Data: []byte(`@font-face{src:url(/assets/own-1.woff2)}`)},
			"assets/other-1.css":    {Data: []byte(`@font-face{src:url(/assets/other-1.woff2)}`)},
			"assets/own-1.woff2":    {Data: []byte("font")},
			"assets/other-1.woff2":  {Data: []byte("font")},
			"favicon.svg":           {Data: []byte("<svg/>")},
			"icon-192.png":          {Data: []byte("png")},
			"assets/index-1.js":     {Data: []byte("js")},
			"assets/index-1.js.map": {Data: []byte("{}")},
		},
		Shortcuts:  []Shortcut{{Name: words.T{De: "Kommen", En: "Come"}, URL: "/?come"}},
		DemoPeople: []who.Person{{Sub: "ann", Name: "Ann", Username: "ann"}, {Sub: "ben", Name: "Ben", Username: "ben"}},
		DemoModel:  func(*Kit) http.RoundTripper { return heard{make(chan string, 9)} },
		Features: func(context.Context, *Kit) map[string]any {
			return map[string]any{"later": map[string]string{"come": "Eintreffen"}}
		},
		Setup: func(k *Kit) error {
			type in struct {
				Fail bool `json:"fail,omitempty"`
			}
			come := func(ctx context.Context, in in) (note, error) {
				id, err := k.DB.Insert(ctx, "come", store.Set{"sub": who.From(ctx).Sub, "at": store.Time(op.At(ctx))})
				if in.Fail {
					err = context.DeadlineExceeded
				}
				return note{ID: id}, err
			}
			op.Add(k.R, op.Op{Name: "come", Kind: op.Write, Later: true, Title: words.T{De: "Kommen", En: "Come"}, About: "Notes that someone came."}, come)
			op.Add(k.R, op.Op{Name: "comeNow", Kind: op.Write, Title: words.T{De: "Kommen", En: "Come"}, About: "The same, only with a network."}, come)
			return nil
		}}
}

func TestLater(t *testing.T) {
	t.Setenv("SPEECH_MODEL", "")
	k, err := New(t.Context(), clock(), slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	s := httptest.NewServer(k.Handler())
	defer s.Close()
	call := func(name, body string, head ...string) (int, string, http.Header) {
		t.Helper()
		r, _ := http.NewRequest("POST", s.URL+"/api/"+name, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		for i := 0; i < len(head); i += 2 {
			r.Header.Set(head[i], head[i+1])
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(raw), res.Header
	}
	times := func() []string {
		all, err := store.All[string](t.Context(), k.DB, `SELECT at FROM come ORDER BY id`)
		if err != nil {
			t.Fatal(err)
		}
		return all
	}
	const key = "0123456789abcdef"
	stamp := func(ago time.Duration) string { return store.Time(time.Now().Add(-ago)) }

	// Pressed two hours ago, sent twice: it counts once, with the time it was pressed.
	at := stamp(2 * time.Hour)
	if st, body, h := call("come", `{}`, "Idempotency-Key", key, "X-At", at, "X-Now", stamp(0), "X-For", "ann"); st != 200 || h.Get("X-Act") == "" {
		t.Fatal(st, body)
	}
	if st, body, _ := call("come", `{}`, "Idempotency-Key", key, "X-At", at, "X-For", "ann"); st != 204 || body != "" {
		t.Fatal("sent again", st, body)
	}
	if got := times(); !slices.Equal(got, []string{at}) {
		t.Fatal(got, "instead of", at)
	}
	// What did not work leaves nothing behind, so it may be tried again.
	if st, _, _ := call("come", `{"fail":true}`, "Idempotency-Key", "fedcba9876543210", "X-At", at); st != 500 || len(times()) != 1 {
		t.Fatal("half of it stayed", st, times())
	}
	if st, _, _ := call("come", `{}`, "Idempotency-Key", "fedcba9876543210", "X-At", at); st != 200 || len(times()) != 2 {
		t.Fatal("the second try", st, times())
	}
	// Without a key it is a call like any other, and the time is now.
	if st, _, _ := call("come", `{}`); st != 200 || time.Since(store.Parse(times()[2])) > time.Minute {
		t.Fatal("an ordinary call", st, times())
	}

	for _, x := range []struct {
		name, op, code string
		head           []string
	}{
		{"not marked", "comeNow", "not-later", []string{"Idempotency-Key", key, "X-At", at}},
		{"only a time", "comeNow", "not-later", []string{"X-At", at}},
		{"too old", "come", "too-old", []string{"Idempotency-Key", key + "1", "X-At", stamp(15 * 24 * time.Hour)}},
		{"in the future", "come", "not-yet", []string{"Idempotency-Key", key + "2", "X-At", stamp(-time.Hour)}},
		{"no time", "come", "input", []string{"Idempotency-Key", key + "3", "X-At", "yesterday"}},
		{"no key", "come", "input", []string{"X-At", at}},
		{"someone else's", "come", "someone-else", []string{"Idempotency-Key", key + "4", "X-At", at, "X-For", "ben"}},
	} {
		var f struct{ Code, Error string }
		_, body, _ := call(x.op, `{}`, x.head...)
		_ = json.Unmarshal([]byte(body), &f)
		if f.Code != x.code || f.Error == "" {
			t.Errorf("%s: %s", x.name, body)
		}
	}
	if len(times()) != 3 {
		t.Fatal("something refused was done", times())
	}

	// The page learns which operations may wait, by their names for people: the app's, or the title.
	var me struct {
		More struct{ Later map[string]string }
	}
	_, body, _ := call("getMe", `{}`, "X-Lang", "de")
	if err := json.Unmarshal([]byte(body), &me); err != nil || me.More.Later["come"] != "Eintreffen" || me.More.Later[sayLater] != "Dem Agenten schreiben" || len(me.More.Later) != 2 {
		t.Fatal(body)
	}
}

func TestMoment(t *testing.T) {
	now := time.Date(2026, 3, 2, 8, 0, 0, 0, time.UTC)
	for _, x := range []struct{ pressed, device, want string }{
		{"", "", "2026-03-02T08:00:00.000Z"},
		{"2026-03-02T06:58:12.345Z", "2026-03-02T08:00:01Z", "2026-03-02T06:58:12.345Z"},
		{"2026-03-02T08:58:00+01:00", "", "2026-03-02T07:58:00.000Z"},
		// A clock ten minutes ahead was ten minutes ahead when they pressed.
		{"2026-03-02T07:10:00Z", "2026-03-02T08:10:00Z", "2026-03-02T07:00:00.000Z"},
		// A moment ahead of ours is now.
		{"2026-03-02T08:00:20Z", "2026-03-02T08:00:20Z", "2026-03-02T08:00:00.000Z"},
	} {
		if at, err := moment(x.pressed, x.device, now); err != nil || store.Time(at) != x.want {
			t.Errorf("%q by a clock at %q: %v %v", x.pressed, x.device, at, err)
		}
	}
}

// What was said to the agent without a network reaches it later, with the time it was said, and once.
func TestSayLater(t *testing.T) {
	asked := make(chan string, 9)
	a := clock()
	a.DemoModel = func(*Kit) http.RoundTripper { return listens{heard{asked}} }
	k, err := New(t.Context(), a, slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	k.AI.Speech = "speech"
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() { _ = k.Jobs.Run(ctx); close(ended) }()
	defer func() { stop(); <-ended; _ = k.DB.Close() }()
	ann := who.With(t.Context(), who.Person{Sub: "ann", Name: "Ann", Via: who.Page, Lang: "de"})
	say := func(ago time.Duration, in map[string]any) {
		t.Helper()
		if _, err := op.Call[struct{}](op.Pressed(ann, time.Now().Add(-ago)), k.R, sayLater, in); err != nil {
			t.Fatal(err)
		}
	}
	// What they had changed on the card before them goes along.
	card := map[string]any{"text": "Short."}
	knows := func(q string) bool {
		return strings.Contains(q, "They are looking at proposal/1 ") && strings.Contains(q, `{\"text\":\"Short.\"}`)
	}
	say(3*time.Hour, map[string]any{"text": "Gerade mit Jan telefoniert.", "ref": "proposal/1", "changed": card})
	select {
	case q := <-asked:
		if !strings.Contains(q, "Gerade mit Jan telefoniert.") || !strings.Contains(q, "Gesagt am ") || !knows(q) {
			t.Fatal(q)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the agent never heard of it")
	}
	// It went through after all, before the network was gone.
	if _, err := op.Call[any](ann, k.R, "say", map[string]any{"text": "Bis Freitag.", "ref": "proposal/1", "changed": card}); err != nil {
		t.Fatal(err)
	}
	if q := <-asked; !knows(q) {
		t.Fatal(q)
	}
	say(0, map[string]any{"text": "Bis Freitag.", "tried": true})
	time.Sleep(100 * time.Millisecond)
	if err := k.Jobs.Idle(t.Context()); err != nil {
		t.Fatal(err)
	}
	n, err := store.One[int](t.Context(), k.DB, `SELECT count(*) FROM kit_turn WHERE role='user'`)
	if err != nil || n != 2 {
		t.Fatal(n, "said instead of 2", err)
	}
	// A recording is written down here; other files stay files.
	var files []int64
	for _, name := range []string{"Aufnahme.webm", "Termin Astra.m4a", "Hauptversammlung.mp3", "Beleg.txt"} {
		f, err := k.Files.Put(ann, name, strings.NewReader("from the phone"))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f.ID)
	}
	say(time.Hour, map[string]any{"text": "", "files": files})
	select {
	case q := <-asked:
		if !strings.Contains(q, "Das Dach ist fertig.") || strings.Contains(q, "Aufnahme.webm") || !strings.Contains(q, "Aufnahme „Termin Astra.m4a“, aufgeschrieben: Das Dach ist fertig.") || !strings.Contains(q, "(Hauptversammlung.mp3: Diese Aufnahme kann ich nicht aufschreiben.") || !strings.Contains(q, "Beleg.txt") {
			t.Fatal(q)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the agent never heard the recording")
	}
}

// listens is heard, with a speech model beside it.
type listens struct{ heard }

func (l listens) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.HasSuffix(r.URL.Path, "/audio/transcriptions") {
		if b, _ := io.ReadAll(r.Body); strings.Contains(string(b), "Hauptversammlung.mp3") {
			return &http.Response{StatusCode: 413, Body: io.NopCloser(strings.NewReader("too long")), Request: r}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"text":"Das Dach ist fertig."}`)), Request: r}, nil
	}
	return l.heard.RoundTrip(r)
}

// Until what somebody said without a network is in a talk, the list says that it is on its way: the newest talk is another.
func TestSaidLaterIsComing(t *testing.T) {
	a := clock()
	a.DemoModel = func(*Kit) http.RoundTripper { return listens{heard{make(chan string, 9)}} }
	k, err := New(t.Context(), a, slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	ann := who.With(t.Context(), who.Person{Sub: "ann", Name: "Ann", Via: who.Page, Lang: "de"})
	ben := who.With(t.Context(), who.Person{Sub: "ben", Name: "Ben", Via: who.Page, Lang: "de"})
	if _, err := op.Call[struct{}](op.Pressed(ann, time.Now()), k.R, sayLater, map[string]any{"text": "Gerade mit Jan telefoniert."}); err != nil {
		t.Fatal(err)
	}
	type list struct {
		Talks  []struct{} `json:"talks"`
		Coming bool       `json:"coming"`
	}
	look := func(ctx context.Context) (l list) {
		t.Helper()
		out, err := k.R.Run(ctx, "listTalks", nil)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(out)
		_ = json.Unmarshal(raw, &l)
		return l
	}
	if l := look(ann); !l.Coming || len(l.Talks) != 0 {
		t.Errorf("before it is there: %+v", l)
	}
	if look(ben).Coming {
		t.Error("a colleague hears of it")
	}
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() { _ = k.Jobs.Run(ctx); close(ended) }()
	defer func() { stop(); <-ended }()
	for end := time.Now().Add(5 * time.Second); look(ann).Coming; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("it never came")
		}
	}
	if l := look(ann); len(l.Talks) != 1 {
		t.Errorf("once it is there: %+v", l)
	}
}
