package fints

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

const iban = "DE02120300000000202051"

func newFake() *Fake {
	now := time.Date(2026, 3, 20, 9, 0, 0, 0, time.UTC)
	f := &Fake{Number: "PRODUCT", User: "sommer+1", PIN: "gehe?im'ß:", TAN: "123456", Push: true, Now: func() time.Time { return now },
		Accounts: []Account{
			{IBAN: iban, BIC: "BYLADEM1001", Number: "0000202051", Bank: "12030000", Name: "Geschäftskonto"},
			{IBAN: "DE75512108001245126199", BIC: "SOGEDEFF", Number: "1245126199", Bank: "51210800", Name: "Privat"},
		}, Moves: map[string][]bank.Entry{}}
	for i, e := range []bank.Entry{
		{Sum: 119000, Name: "Bäckerei Yılmaz & Söhne", IBAN: "DE75512108001245126199", Text: "Rechnung RE-2026-0001"},
		{Sum: -4158, Name: "Stadtwerke Köln", Text: "Abschlag März, danke"},
		{Sum: -350, Name: "Kiosk", Text: "Kaffee"},
		{Sum: -350, Name: "Kiosk", Text: "Kaffee"},
		{Sum: 5000, Name: "Käte", Text: "Anzahlung"},
	} {
		e.Day, _ = sales.ParseDay([]string{"2026-03-02", "2026-03-10", "2026-03-11", "2026-03-11", "2026-03-19"}[i])
		f.Moves[iban] = append(f.Moves[iban], e)
	}
	return f
}

type run struct {
	asked []Ask
	yes   func(Ask) (string, error)
	c     *Client
}

func (f *Fake) client(t *testing.T, change func(*Login)) *run {
	t.Helper()
	r := &run{yes: func(Ask) (string, error) { return "123456", nil }}
	l := Login{URL: "https://bank.example/fints", Bank: "12030000", User: f.User, PIN: f.PIN}
	if change != nil {
		change(&l)
	}
	c, err := New(l, Program{"PRODUCT", "1.0"}, &http.Client{Transport: f}, f.Now, func(_ context.Context, a Ask) (string, error) {
		r.asked = append(r.asked, a)
		return r.yes(a)
	})
	if err != nil {
		t.Fatal(err)
	}
	c.wait = func(context.Context, time.Duration) error { return nil }
	r.c = c
	return r
}

func since(day string, only ...string) func(context.Context, []Account) ([]time.Time, error) {
	return func(_ context.Context, l []Account) ([]time.Time, error) {
		out := make([]time.Time, len(l))
		for i, k := range l {
			if len(only) == 0 || slices.Contains(only, k.IBAN) {
				out[i], _ = time.Parse(time.DateOnly, day)
			}
		}
		return out, nil
	}
}

// moves is what came, in one line each.
func moves(t *testing.T, l []File) string {
	t.Helper()
	var out []string
	for _, f := range l {
		st, err := bank.Read(f.Data)
		if err != nil {
			t.Fatalf("%v in %q", err, f.Data)
		}
		for _, s := range st {
			for _, e := range s.Entries {
				out = append(out, e.Day.String()[5:]+" "+e.Sum.Decimal()+" "+e.Name+": "+e.Text)
			}
		}
	}
	return strings.Join(out, "\n")
}

const all = `03-02 1190.00 Bäckerei Y-lmaz & Söhne: Rechnung RE-2026-0001
03-10 -41.58 Stadtwerke Köln: Abschlag März, danke
03-11 -3.50 Kiosk: Kaffee
03-11 -3.50 Kiosk: Kaffee
03-19 50.00 Käte: Anzahlung`

// TestBanks goes through what banks do differently: how they ask for the yes, how they send, what they leave out.
func TestBanks(t *testing.T) {
	for name, set := range map[string]func(*Fake){
		"in the app":         func(f *Fake) { f.Polls = 3 },
		"typed in":           func(f *Fake) { f.Push = false },
		"one phone":          func(f *Fake) { f.Media = []string{"Handy: Mia"} },
		"in pages":           func(f *Fake) { f.Page = 2 },
		"CAMT":               func(f *Fake) { f.XML = true },
		"CAMT in pages":      func(f *Fake) { f.XML, f.Page = true, 2 },
		"old numbers":        func(f *Fake) { f.Old = true },
		"yes for statements": func(f *Fake) { f.Shy = true },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake()
			set(f)
			r := f.client(t, nil)
			l, err := r.c.Fetch(t.Context(), since("2026-03-01"))
			if err != nil {
				t.Fatal(err)
			}
			want := all
			if f.XML {
				want = strings.ReplaceAll(all, "Y-lmaz", "Yılmaz")
			}
			if got := moves(t, l); got != want {
				t.Errorf("got\n%s", got)
			}
			if len(r.asked) != 1 || r.asked[0].Push != f.Push || r.asked[0].Text != "Bitte bestätige den Zugriff auf deine Konten.\nEs wird nichts überwiesen." {
				t.Errorf("asked %+v", r.asked)
			}
			if f.Heard[len(f.Heard)-1] != "HKEND" {
				t.Errorf("did not say goodbye: %v", f.Heard)
			}
			// The next morning nobody is there, and the bank knows this program.
			c, err := New(r.c.Login, Program{"PRODUCT", "1.0"}, &http.Client{Transport: f}, f.Now, nil)
			if err != nil || c.System != "SYSTEM+1" {
				t.Fatal(c.System, err)
			}
			f.Heard = nil
			if l, err = c.Fetch(t.Context(), since("2026-03-12", iban)); err != nil || moves(t, l) != "03-19 50.00 Käte: Anzahlung" {
				t.Errorf("the next day: %v %s", err, moves(t, l))
			}
			if slices.Contains(f.Heard, "HKSYN") {
				t.Error("asked for a name again")
			}
			f.Asks = true
			if _, err = c.Fetch(t.Context(), since("2026-03-12")); !errors.Is(err, ErrAsks) {
				t.Errorf("nobody there: %v", err)
			}
		})
	}
}

func TestRefused(t *testing.T) {
	fetch := func(f *Fake, change func(*Login)) error {
		_, err := f.client(t, change).c.Fetch(t.Context(), since("2026-03-01"))
		if err != nil && strings.Contains(err.Error(), "ge") && strings.Contains(err.Error(), "heim") {
			t.Errorf("the PIN is in what it says: %v", err)
		}
		return err
	}
	var no *Refused
	f := newFake()
	if err := fetch(f, func(l *Login) { l.PIN = "falsch" }); !errors.As(err, &no) || !no.WrongPIN() || f.wrong != 1 {
		t.Errorf("wrong PIN: %v, tried %d times", err, f.wrong)
	}
	f = newFake()
	f.Number = "ANOTHER"
	if err := fetch(f, nil); !errors.As(err, &no) || !no.Unknown() || no.WrongPIN() {
		t.Errorf("unknown program: %v", err)
	}
	f = newFake()
	f.Push, f.TAN = false, "999999"
	if err := fetch(f, nil); !errors.As(err, &no) || !no.WrongTAN() {
		t.Errorf("wrong TAN: %v", err)
	}
	f = newFake()
	f.Polls = 1000
	if err := fetch(f, nil); !errors.Is(err, ErrLate) {
		t.Errorf("never approved: %v", err)
	}
	f = newFake()
	f.Media = []string{"Handy: Mia", "Tablet"}
	if err := fetch(f, nil); !errors.Is(err, ErrMedium) {
		t.Errorf("two phones: %v", err)
	}
	if err := fetch(f, func(l *Login) { l.Method, l.Medium = "923", "Tablet" }); err != nil {
		t.Errorf("the one picked: %v", err)
	}
	f.Media, f.Known = []string{"Handy neu"}, false
	r := f.client(t, func(l *Login) { l.Method, l.Medium = "923", "Tablet" })
	if _, err := r.c.Fetch(t.Context(), since("2026-03-01")); err != nil || r.c.Medium != "Handy neu" {
		t.Errorf("another phone since: %v %q", err, r.c.Medium)
	}
	stop := errors.New("changed my mind")
	r = newFake().client(t, nil)
	r.yes = func(Ask) (string, error) { return "", stop }
	if _, err := r.c.Fetch(t.Context(), since("2026-03-01")); !errors.Is(err, stop) {
		t.Errorf("stopped: %v", err)
	}
	for l, want := range map[Login]error{
		{URL: "http://bank.example", Bank: "1", User: "u", PIN: "p"}:           ErrAddress,
		{URL: "https://u:p@bank.example", Bank: "1", User: "u", PIN: "p"}:      ErrAddress,
		{URL: "https://bank.example", Bank: "1", User: "u", PIN: "p\u20ac"}:    ErrPIN,
		{URL: "https://bank.example", Bank: "1", User: "u", PIN: "p\n1234567"}: ErrPIN,
	} {
		if _, err := New(l, Program{"P", "1"}, http.DefaultClient, time.Now, nil); !errors.Is(err, want) {
			t.Errorf("%+v: %v", l, err)
		}
	}
}

type answers func(*http.Request) (*http.Response, error)

func (f answers) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestWeb: the PIN goes to one address, and what comes back may be anything.
func TestWeb(t *testing.T) {
	for name, a := range map[string]struct {
		status int
		body   string
	}{
		"elsewhere": {307, ""}, "broken": {500, "x"}, "a page": {200, "<html>Wartung</html>"},
		"half":     {200, base64.StdEncoding.EncodeToString([]byte("HNHBK:1:3+000000000120+300+D1+1'HNVSD:999:1+@99999@HIRMG'"))},
		"no head":  {200, base64.StdEncoding.EncodeToString([]byte("'+'::'@@'?"))},
		"no reply": {200, ""},
	} {
		n := 0
		f := newFake()
		c, err := New(Login{URL: "https://bank.example", Bank: "1", User: "u", PIN: "gehe1m"}, Program{"P", "1"}, &http.Client{Transport: answers(func(r *http.Request) (*http.Response, error) {
			n++
			return &http.Response{StatusCode: a.status, Header: http.Header{"Location": {"https://other.example"}}, Body: io.NopCloser(strings.NewReader(a.body)), Request: r}, nil
		})}, f.Now, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Fetch(t.Context(), since("2026-03-01")); err == nil || strings.Contains(err.Error(), "gehe1m") || n > 2 {
			t.Errorf("%s: %v after %d", name, err, n)
		}
	}
	for ip, want := range map[string]bool{"127.0.0.1": false, "10.43.0.1": false, "169.254.169.254": false, "::1": false, "fd00::1": false, "2002:7f00:1::": false, "100.64.0.1": false, "8.8.8.8": true, "2001:4860:4860::8888": true} {
		if outside(netip.MustParseAddr(ip)) != want {
			t.Errorf("%s: %v", ip, !want)
		}
	}
	mime, b := picture([]byte("\x00\x09image/png\x00\x03abc"))
	if mime != "image/png" || string(b) != "abc" {
		t.Error(mime, b)
	}
	if mime, b = picture([]byte("\x00\xffimage")); mime != "" || b != nil {
		t.Error("half a picture")
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte("HNHBK:1:3+000000000120+300+D1+1'HNVSD:999:1+@4@A:1:'HNHBS:2:1+1'"))
	f.Fuzz(func(_ *testing.T, b []byte) {
		l, _ := parse(b, 0)
		a := answer(l)
		a.told()
		a.dialog()
		merge(accountsOf(a), a)
		(&Client{needs: map[string]bool{}}).learn(a)
	})
}
