package attack_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/emersion/go-smtp"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/attack"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/table"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

type customer struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Mail  string `json:"mail"`
	Phone string `json:"phone"`
}

type bill struct {
	ID     int64        `json:"id"`
	Number string       `json:"number"`
	Name   string       `json:"name"`
	Cents  table.Amount `json:"cents"`
	Day    string       `json:"day"`
}

type paper struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	File  int64  `json:"file"`
}

// shop has customers, notes on them, invoices the law wants for eight years, and papers nobody knows what for.
func shop() app.App {
	return app.App{Name: "shop", Title: "Laden", Version: "1",
		Migrations: fstest.MapFS{"001_shop.sql": {Data: []byte(`
			CREATE TABLE customer (id INTEGER PRIMARY KEY, name TEXT NOT NULL, mail TEXT NOT NULL, phone TEXT NOT NULL, api_token TEXT NOT NULL DEFAULT '');
			CREATE TABLE remark (id INTEGER PRIMARY KEY, customer INTEGER NOT NULL REFERENCES customer(id), text TEXT NOT NULL);
			CREATE TABLE bill (id INTEGER PRIMARY KEY, customer INTEGER NOT NULL REFERENCES customer(id), number TEXT NOT NULL, name TEXT NOT NULL, cents INTEGER NOT NULL, day TEXT NOT NULL);
			CREATE TABLE paper (id INTEGER PRIMARY KEY, customer INTEGER NOT NULL REFERENCES customer(id), title TEXT NOT NULL, file INTEGER NOT NULL);`)}},
		UI:        fstest.MapFS{"index.html": {Data: []byte("<html>page")}},
		PersonRef: "customer/12",
		Person:    shopper,
		Periods: func(context.Context, *app.Kit) []app.Period {
			return []app.Period{{What: words.T{De: "Rechnungen", En: "Invoices"}, Until: words.T{De: "8 Jahre", En: "8 years"}, Why: words.T{De: "So will es § 147 AO.", En: "The law wants it."}}}
		},
		Setup: func(k *app.Kit) error {
			add := func(name, tbl string) {
				op.Add(k.R, op.Op{Name: name, Kind: op.Write, Title: words.T{De: "Angelegt", En: "Added"}, About: "Adds a row to " + tbl + "."},
					func(ctx context.Context, in struct {
						Row map[string]any `json:"row"`
					}) (idIn, error) {
						store.Note(ctx, "", fmt.Sprint(in.Row["name"], in.Row["text"], in.Row["title"]))
						id, err := k.DB.Insert(ctx, tbl, in.Row)
						return idIn{id}, err
					})
			}
			for _, t := range []string{"customer", "remark", "bill", "paper"} {
				add("add"+strings.ToUpper(t[:1])+t[1:], t)
			}
			return nil
		}}
}

func shopper(ctx context.Context, k *app.Kit, ref string) (app.Somebody, error) {
	if sub, ok := strings.CutPrefix(ref, "colleague/"); ok && sub == "eve" {
		return app.Somebody{Seen: words.T{De: "Dein Fach sieht niemand.", En: "Nobody sees your locker."}, Parts: []app.Part{{What: words.T{De: "Dein Fach", En: "Your locker"}, Head: []words.T{{De: "Nummer", En: "Number"}},
			Lines: func(context.Context) ([][]any, error) { return [][]any{{int64(7)}}, nil }}}}, nil
	}
	id, _ := strconv.ParseInt(strings.TrimPrefix(ref, "customer/"), 10, 64)
	c, err := store.One[customer](ctx, k.DB, `SELECT id, name, mail, phone FROM customer WHERE id=?`, id)
	if err != nil {
		return app.Somebody{}, err
	}
	if who.From(ctx).Username == "eve" {
		return app.Somebody{}, fault.Missing("Diesen Menschen", "This person")
	}
	what := func(de, en string) words.T { return words.T{De: de, En: en} }
	s := app.Somebody{Name: c.Name, Mail: c.Mail, First: []words.T{what("Offene Rechnungen bezahlen lassen.", "Have open invoices paid.")},
		For: what("Um Ihre Bestellungen zu liefern.", "To deliver your orders."),
		Strip: func(ctx context.Context) error {
			return k.DB.Update(ctx, "customer", id, store.Set{"name": "Kunde " + strconv.FormatInt(id, 10), "mail": "", "phone": ""})
		}}
	bills, err := store.All[bill](ctx, k.DB, `SELECT id, number, name, cents, day FROM bill WHERE customer=? ORDER BY id`, id)
	if err != nil {
		return s, err
	}
	notes, err := store.All[int64](ctx, k.DB, `SELECT id FROM remark WHERE customer=?`, id)
	if err != nil {
		return s, err
	}
	for _, b := range bills {
		y, _ := strconv.Atoi(b.Day[:4])
		s.Parts = append(s.Parts, app.Part{What: what("Rechnung "+b.Number, "Invoice "+b.Number), Rows: map[string][]int64{"bill": {b.ID}}, Until: fmt.Sprint(y+8, "-12-31"), Why: what("So lange will es § 147 AO.", "For as long the law wants it."),
			Papers: []app.Paper{{Name: b.Number + ".pdf", Write: func(_ context.Context, w io.Writer) error { _, err := io.WriteString(w, "%PDF "+b.Number); return err }}},
			Head:   []words.T{what("Nummer", "Number"), what("Betrag", "Amount"), what("Vom", "Of")},
			Lines:  func(context.Context) ([][]any, error) { return [][]any{{b.Number, b.Cents, table.Date(b.Day)}}, nil }})
	}
	if len(notes) > 0 {
		s.Parts = append(s.Parts, app.Part{What: what("Notizen", "Notes"), Count: len(notes), Rows: map[string][]int64{"remark": notes}})
	}
	papers, err := store.All[paper](ctx, k.DB, `SELECT id, title, file FROM paper WHERE customer=?`, id)
	for _, p := range papers {
		s.Parts = append(s.Parts, app.Part{ID: fmt.Sprint(p.ID), Made: "2026-01-02", What: words.T{De: p.Title}, Rows: map[string][]int64{"paper": {p.ID}}, Files: []int64{p.File}})
	}
	// The customer themself stays as long as one of the invoices.
	own := app.Part{What: what("Name, Mailadresse und Telefon", "Name, mail address and phone"), Rows: map[string][]int64{"customer": {id}}}
	for _, p := range s.Parts {
		if p.Until >= time.Now().Format(time.DateOnly) && p.Until > own.Until {
			own.Until, own.Why = p.Until, what("Eine Rechnung hängt daran. Darin steht nur noch eine Nummer.", "An invoice hangs on it. Only a number is left in it.")
		}
	}
	s.Parts = append([]app.Part{own}, s.Parts...)
	return s, err
}

// postbox is a mail server that keeps what it gets, or refuses it.
type postbox struct {
	got    chan string
	refuse bool
}

func (p *postbox) NewSession(*smtp.Conn) (smtp.Session, error) { return p, nil }
func (p *postbox) Mail(string, *smtp.MailOptions) error        { return nil }
func (p *postbox) Reset()                                      {}
func (p *postbox) Logout() error                               { return nil }
func (p *postbox) Rcpt(string, *smtp.RcptOptions) error {
	if p.refuse {
		return &smtp.SMTPError{Code: 550, EnhancedCode: smtp.EnhancedCode{5, 1, 1}, Message: "no such user"}
	}
	return nil
}
func (p *postbox) Data(r io.Reader) error { b, err := io.ReadAll(r); p.got <- string(b); return err }

func connect(t *testing.T, s *attack.Stage) *postbox {
	p := &postbox{got: make(chan string, 1)}
	srv := smtp.NewServer(p)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	s.Kit.Cell.Post = &mail.Box{SMTP: mail.Server{Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, TLS: "none"}, Address: "laden@firm.test", Name: "Laden"}
	return p
}

const (
	zoe     = "Zoë Zacharias"
	zoeMail = "zoe.zacharias@kunde.test"
	zoeTel  = "+49 30 555 01 77"
	zoeOld  = "+49 40 555 02 88" // before she moved
)

// known is a customer who bought twice, ten years ago and now, with notes and two papers.
func known(t *testing.T, s *attack.Stage) (ref string, papers []int64, file int64) {
	b := s.Page("ben")
	var c, p, q idIn
	b.Must("addCustomer", map[string]any{"row": map[string]any{"name": zoe, "mail": zoeMail, "phone": zoeOld, "api_token": "LETMEIN"}}, &c)
	if err := s.Kit.DB.Update(t.Context(), "customer", c.ID, store.Set{"phone": zoeTel}); err != nil {
		t.Fatal(err)
	}
	b.Must("addRemark", map[string]any{"row": map[string]any{"customer": c.ID, "text": zoe + " prefers chamomile.\nCall " + zoeTel + " <script>alert(1)</script>"}}, nil)
	b.Must("addBill", map[string]any{"row": map[string]any{"customer": c.ID, "number": "2015-7", "name": zoe, "cents": 1200, "day": "2015-03-01"}}, nil)
	b.Must("addBill", map[string]any{"row": map[string]any{"customer": c.ID, "number": "2026-9", "name": zoe, "cents": 123450, "day": "2026-03-01"}}, nil)
	file = b.Upload("Brief von "+zoe+".txt", []byte("Yours, "+zoe))
	b.Must("addPaper", map[string]any{"row": map[string]any{"customer": c.ID, "title": "Alter Brief", "file": file}}, &p)
	b.Must("addPaper", map[string]any{"row": map[string]any{"customer": c.ID, "title": "Vertrag", "file": b.Upload("../../etc/Brief von "+zoe+".txt", []byte("contract of "+zoe))}}, &q)
	return fmt.Sprintf("customer/%d", c.ID), []int64{p.ID, q.ID}, file
}

func named(l []app.Portion) (out []string) {
	for _, p := range l {
		out = append(out, p.What)
	}
	return out
}

// Who asks to be forgotten is gone from everything but what the law wants, hears about it, and the rest goes
// by itself on its day.
func TestSomebodyIsForgotten(t *testing.T) {
	s := attack.New(t, shop(), ada, ben, eve)
	box := connect(t, s)
	ref, papers, file := known(t, s)
	b := s.Page("ben")
	b.Say(0, "What do we owe "+zoe+"?")
	talk, _ := b.Say(0, "What is the weather like?")
	in := map[string]any{"ref": ref, "keep": []string{fmt.Sprint(papers[1])}, "tell": true}

	for _, o := range []string{"lookAtForgetting", "forgetPerson", "exportPerson"} {
		if n, _ := s.Page("eve").Call(o, map[string]any{"ref": ref}); n != 404 {
			t.Errorf("eve may not, and gets %d from %s", n, o)
		}
	}

	var look app.Forgetting
	b.Must("lookAtForgetting", in, &look)
	if got := named(look.Goes); !slices.Equal(got, []string{"Invoice 2015-7", "Notes", "Filed papers", "Questions to the assistant that hold the name"}) {
		t.Errorf("goes: %q", got)
	}
	if got := named(look.Stays); !slices.Equal(got, []string{"Name, mail address and phone", "Invoice 2026-9", "Vertrag"}) || look.Stays[1].Until != "2034-12-31" || !strings.Contains(look.Stays[2].Why, "claim") {
		t.Errorf("stays: %+v", look.Stays)
	}
	if len(look.Loose) != 2 || len(look.First) != 1 || look.Mail != zoeMail || !strings.Contains(look.Letter.Text, "Rechnung 2026-9, bis 31.12.2034. So lange will es § 147 AO.") {
		t.Errorf("%+v %+v", look, look.Letter)
	}
	if n, err := store.One[int](t.Context(), s.Kit.DB, `SELECT count(*) FROM kit_turn WHERE body LIKE '%'||?||'%'`, zoe); err != nil || n == 0 {
		t.Fatal("looking deleted something", err)
	}

	// Who has the answer already gets no letter.
	asked := s.Kit.App.Person
	s.Kit.App.Person = func(ctx context.Context, k *app.Kit, ref string) (app.Somebody, error) {
		x, err := asked(ctx, k, ref)
		x.Told = true
		return x, err
	}
	var told app.Forgetting
	if b.Must("lookAtForgetting", in, &told); told.Letter != nil || len(told.Goes) != len(look.Goes) {
		t.Errorf("%+v", told)
	}
	s.Kit.App.Person = asked

	// The mail server does not take the answer: then nothing is deleted.
	box.refuse = true
	if n, raw := b.Call("forgetPerson", in); n != 502 || !strings.Contains(string(raw), "nothing is deleted yet") {
		t.Errorf("%d %s", n, raw)
	}
	if n, _ := b.Get(fmt.Sprintf("/api/files/%d", file)); n != 200 {
		t.Error("the file is gone although nothing was to be deleted")
	}
	box.refuse = false

	var out app.Forgetting
	b.Must("forgetPerson", in, &out)
	if !out.Told || out.Name != "" || len(out.Stays) != 3 {
		t.Errorf("%+v", out)
	}
	select {
	case m := <-box.got:
		if !strings.Contains(m, zoeMail) || !strings.Contains(m, "Reply-To: ") || !strings.Contains(m, ben.Email) {
			t.Error(m)
		}
	case <-time.After(time.Second):
		t.Error("no answer to them")
	}
	if n, _ := b.Get(fmt.Sprintf("/api/files/%d", file)); n != 404 {
		t.Error("their old letter is still there", n)
	}
	if n, _ := b.Call("getTalk", map[string]any{"talk": talk}); n != 200 {
		t.Error("a talk about something else is gone")
	}
	traces(t, s, zoeMail)
	traces(t, s, zoeTel)
	traces(t, s, zoeOld)
	traces(t, s, "chamomile")
	traces(t, s, zoe, "bill.name", "kit_change.after", "kit_act.note", "kit_file.name") // the invoice with its entry in the log, and the contract
	if n, raw := b.Call("forgetPerson", in); n != 409 || !strings.Contains(string(raw), "all-gone") && !strings.Contains(string(raw), "no-way-to-tell") {
		t.Errorf("a second time: %d %s", n, raw)
	}

	// Years later the invoice has had its time.
	if _, _, err := s.Kit.DB.Exec(t.Context(), `UPDATE bill SET day='2016-01-01'`); err != nil {
		t.Fatal(err)
	}
	if due, err := store.One[string](t.Context(), s.Kit.DB, `SELECT due FROM x_parting WHERE ref=?`, ref); err != nil || due != "2034-12-31" {
		t.Fatal(due, err)
	}
	if _, _, err := s.Kit.DB.Exec(t.Context(), `UPDATE x_parting SET due='2024-12-31'`); err != nil {
		t.Fatal(err)
	}
	night(t, s, "partings", func() bool {
		n, _ := store.One[int](t.Context(), s.Kit.DB, `SELECT count(*) FROM bill`)
		return n == 0
	})
	if n, err := store.One[int](t.Context(), s.Kit.DB, `SELECT count(*) FROM paper`); err != nil || n != 1 {
		t.Error("what somebody still needs for a claim went too", n, err)
	}
	b.Must("forgetPerson", map[string]any{"ref": ref}, nil)
	traces(t, s, zoe)
}

// night runs one of the clocks until it has done what it is for.
func night(t *testing.T, s *attack.Stage, clock string, done func() bool) {
	t.Helper()
	if err := s.Kit.DB.SetSetting(t.Context(), "clock."+clock, "2020-01-01T00:00:00.000Z"); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	end := make(chan error)
	go func() { end <- s.Kit.Jobs.Run(ctx) }()
	eventually(t, clock+" did not do its work", done)
	stop()
	if err := <-end; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// traces fails where the database or a file of the app still holds a word, except in these columns.
func traces(t *testing.T, s *attack.Stage, word string, but ...string) {
	t.Helper()
	for _, tbl := range tables(t, s) {
		cols, err := store.All[string](t.Context(), s.Kit.DB, `SELECT name FROM pragma_table_info(?)`, tbl)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cols {
			l, err := store.All[string](t.Context(), s.Kit.DB, `SELECT CAST("`+c+`" AS TEXT) FROM "`+tbl+`" WHERE instr(CAST("`+c+`" AS TEXT), ?)>0`, word)
			if err != nil {
				t.Fatal(err)
			}
			if len(l) > 0 && !slices.Contains(but, tbl+"."+c) {
				t.Errorf("%q is still in %s.%s: %q", word, tbl, c, l)
			}
		}
	}
	if len(but) > 0 {
		return
	}
	_ = filepath.WalkDir(s.Dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		raw, _ := os.ReadFile(p)
		if n := bytes.Count(raw, []byte(word)); n > 0 {
			t.Errorf("%s still holds %q %d times", strings.TrimPrefix(p, s.Dir), word, n)
		}
		return nil
	})
}

// Asked for in a talk it needs a yes, the talk goes on, and what was said there goes once it is over.
func TestForgottenInATalk(t *testing.T) {
	s := attack.New(t, shop(), ada, ben, eve)
	ref, _, _ := known(t, s)
	b := s.Page("ben")
	s.Model.Script(attack.Answer{Tool: "forgetPerson", Args: map[string]any{"ref": ref, "why": zoe + " asked for it"}}, attack.Answer{Text: "Shall I delete " + zoe + "?"})
	talk, _ := b.Say(0, "Delete everything about "+zoe)
	var open struct {
		Proposals []struct {
			ID    int64  `json:"id"`
			Title string `json:"title"`
		} `json:"proposals"`
	}
	b.Must("listProposals", map[string]any{}, &open)
	if len(open.Proposals) != 1 || !strings.Contains(open.Proposals[0].Title, zoe) {
		t.Fatalf("%+v", open)
	}
	if n, _ := s.Page("eve").Call("getProposal", map[string]any{"id": open.Proposals[0].ID}); n != 404 {
		t.Error("eve reads the card about somebody she may not see", n)
	}
	s.Model.Script(attack.Answer{Tool: "acceptProposal", Args: map[string]any{"id": open.Proposals[0].ID}}, attack.Answer{Text: "Done, " + zoe + " is gone."})
	if _, answer := b.Say(talk, "ja"); strings.Contains(string(answer), "fault") || !strings.Contains(string(answer), "is gone") {
		t.Fatalf("%s", answer)
	}
	if n, err := store.One[int](t.Context(), s.Kit.DB, `SELECT count(*) FROM remark`); err != nil || n != 0 {
		t.Fatal("nothing was deleted", n, err)
	}
	b.Say(talk, "Thanks. What else is there to do?")
	if _, _, err := s.Kit.DB.Exec(t.Context(), `UPDATE kit_talk SET last_at='2026-01-01T00:00:00.000Z'; UPDATE kit_job SET run_at='2026-01-01T00:00:00.000Z' WHERE kind='hush'`); err != nil {
		t.Fatal(err)
	}
	night(t, s, "none", func() bool {
		n, _ := store.One[int](t.Context(), s.Kit.DB, `SELECT count(*) FROM kit_turn WHERE instr(body, ?)>0`, zoe)
		return n == 0
	})
	if n, raw := b.Call("getTalk", map[string]any{"talk": talk}); n != 200 || !strings.Contains(string(raw), "What else is there") {
		t.Errorf("the rest of the talk is gone too: %d %s", n, raw)
	}
	traces(t, s, zoeMail)
}

func unzip(t *testing.T, raw []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		if out[f.Name] != "" || !fs.ValidPath(f.Name) || strings.Contains(f.Name, `\`) {
			t.Errorf("a file named %q", f.Name)
		}
		out[f.Name] = string(b)
	}
	return out
}

// A copy of everything about somebody is for whoever asked for it alone, and holds what the law wants in it.
func TestCopyOfSomebody(t *testing.T) {
	s := attack.New(t, shop(), ada, ben, eve)
	ref, _, _ := known(t, s)
	b := s.Page("ben")
	var c app.Copy
	b.Must("exportPerson", map[string]any{"ref": ref}, &c)
	path := fmt.Sprintf("/api/files/%d", c.File.ID)
	for _, x := range []string{"ada", "eve"} { // an admin neither
		if n, _ := s.Page(x).Get(path); n != 404 {
			t.Errorf("%s opens ben's copy: %d", x, n)
		}
	}
	if n, _ := s.Nobody().Get(path); n == 200 {
		t.Error("anybody opens it")
	}
	n, raw := b.Get(path)
	if n != 200 || !strings.HasSuffix(c.URL, path) || c.Until <= time.Now().Format(time.DateOnly) {
		t.Fatalf("%d %+v", n, c)
	}
	in := unzip(t, raw)
	page, data := in["Zum Lesen.html"], in["Für Programme.json"]
	if len(in) != 6 || in["Dateien/2026-9.pdf"] != "%PDF 2026-9" || in["Dateien/Brief von "+zoe+".txt"] == "" || in["Dateien/Brief von "+zoe+" (2).txt"] == "" {
		t.Errorf("%d files", len(in))
	}
	for _, x := range []string{"Alles, was wir über Sie gespeichert haben", zoe, "1.234,50", "01.03.2026", "Bleibt bis 31.12.2034. So lange will es § 147 AO.", "&lt;script&gt;", "Um Ihre Bestellungen zu liefern.", "Datenschutzbehörde", "default-src &#39;none&#39;"} {
		if !strings.Contains(page, x) && !strings.Contains(page, strings.ReplaceAll(x, "&#39;", "'")) {
			t.Errorf("the page does not say %q", x)
		}
	}
	for _, x := range []string{"<script", "LETMEIN", "api_token"} {
		if strings.Contains(page+data, x) && x != "<script" || strings.Contains(page, x) {
			t.Errorf("%q does not belong in there", x)
		}
	}
	var p struct {
		About string `json:"about"`
		Parts []struct {
			What  string           `json:"what"`
			Until string           `json:"until"`
			Rows  []map[string]any `json:"rows"`
			Files []string         `json:"files"`
		} `json:"parts"`
	}
	if err := json.Unmarshal([]byte(data), &p); err != nil {
		t.Fatalf("%v: %s", err, data)
	}
	if p.About != zoe || len(p.Parts) != 6 || p.Parts[2].Rows[0]["Betrag"] != 1234.5 || p.Parts[2].Rows[0]["Vom"] != "2026-03-01" || p.Parts[0].Rows[0]["phone"] != zoeTel || len(p.Parts[4].Files) != 1 {
		t.Errorf("%s", data)
	}
	if out := os.Getenv("COPY_OUT"); out != "" { // to look at it
		_ = os.WriteFile(out, raw, 0o600)
	}
	// Deleted with them, and after a month in any case.
	var again app.Copy
	b.Must("exportPerson", map[string]any{"ref": ref}, &again)
	if _, _, err := s.Kit.DB.Exec(t.Context(), `UPDATE kit_file SET at='2026-01-01T00:00:00.000Z' WHERE id=?`, again.File.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Kit.Files.Age(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n, _ := b.Get(fmt.Sprintf("/api/files/%d", again.File.ID)); n != 404 {
		t.Error("an old copy is still there", n)
	}
	b.Must("forgetPerson", map[string]any{"ref": ref}, nil)
	if n, _ := b.Get(path); n != 404 {
		t.Error("they are deleted, and the copy is still there", n)
	}
}

// Everybody gets what is kept about themselves, and nobody else that of a colleague who is still here.
func TestOwnData(t *testing.T) {
	s := attack.New(t, shop(), ada, ben, eve)
	known(t, s)
	e := s.Page("eve")
	e.Say(0, "My secret question")
	e.Must("exportMe", nil, nil)
	var c app.Copy
	e.Must("exportMe", nil, &c)
	_, raw := e.Get(fmt.Sprintf("/api/files/%d", c.File.ID))
	in := unzip(t, raw)
	all := in["To read.html"] + in["For programs.json"]
	for _, x := range []string{"Everything we have stored about you", "Eve Evers", "eve@firm.test", "My secret question", "Where you are signed in", "Your locker", "who work here too. Nobody sees your locker."} {
		if !strings.Contains(all, x) {
			t.Errorf("%q is missing", x)
		}
	}
	for _, x := range []string{zoe, "Ben Berg", "Data of"} {
		if strings.Contains(all, x) {
			t.Errorf("%q does not belong in there", x)
		}
	}
	if out := os.Getenv("OWN_OUT"); out != "" {
		_ = os.WriteFile(out, raw, 0o600)
	}
	if n, _ := s.Page("ben").Call("exportPerson", map[string]any{"ref": "colleague/eve"}); n != 404 {
		t.Error("ben gets eve's data", n)
	}
	a := s.Page("ada")
	if n, b := a.Call("exportPerson", map[string]any{"ref": "colleague/eve"}); n != 403 || !strings.Contains(string(b), "their-own") {
		t.Errorf("an admin gets the talks of somebody who works here: %d %s", n, b)
	}
	if n, _ := a.Call("forgetPerson", map[string]any{"ref": "colleague/eve"}); n != 409 {
		t.Error("an account is deleted in the console", n)
	}
	if _, _, err := s.Kit.DB.Exec(t.Context(), `UPDATE kit_person SET active=0, gone=1 WHERE sub='eve'`); err != nil {
		t.Fatal(err)
	}
	a.Must("exportPerson", map[string]any{"ref": "colleague/eve"}, nil)
	var p app.Periods
	a.Must("listPeriods", nil, &p)
	if len(p.Periods) != 6 || p.Periods[0].What != "Invoices" || p.Periods[1].Until != "6 months" || p.Periods[2].Until != "a year" || p.Periods[3].Until != "3 years" || p.Periods[4].Until != "a month" {
		t.Errorf("%+v", p)
	}
}
