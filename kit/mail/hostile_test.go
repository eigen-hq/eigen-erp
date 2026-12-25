package mail

import (
	"bytes"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"github.com/eigen-hq/eigen-kit/fault"
)

const lena = "From: Lena <lena@kunde.example>\r\nTo: contact@firm.test\r\nSubject: Frage\r\nMessage-ID: <1@kunde.example>\r\nMIME-Version: 1.0\r\n"

// used is how much memory f took in all, and how long it was at it.
func used(f func()) (mb uint64, took time.Duration) {
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	at := time.Now()
	f()
	took = time.Since(at)
	runtime.ReadMemStats(&b)
	return (b.TotalAlloc - a.TotalAlloc) >> 20, took
}

// Anyone can send a mail. None may cost the app its memory or keep it busy, and what a person wrote is read all the same.
func TestAMailCannotFillTheMemory(t *testing.T) {
	mixed := lena + "Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nWann kommt ihr?\r\n"
	deep := strings.Builder{}
	deep.WriteString(mixed + "--b")
	for i := range 20_000 {
		fmt.Fprintf(&deep, "\r\nContent-Type: multipart/mixed; boundary=x%dy\r\n\r\n--x%dy", i, i)
	}
	names := func(n int, f string) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, f, i)
		}
		return b.String()
	}
	for what, raw := range map[string]string{
		"nothing but lines":               lena + "\r\nWann kommt ihr?\r\n" + strings.Repeat("\n", 25<<20),
		"quotes in quotes":                lena + "Content-Type: text/html\r\n\r\n<p>Wann kommt ihr?</p>" + strings.Repeat("<blockquote>", 20_000),
		"parts in parts":                  deep.String(),
		"a hundred thousand files":        mixed + strings.Repeat("--b\r\nContent-Type: image/png\r\n\r\nx\r\n", 100_000),
		"a hundred thousand texts":        mixed + strings.Repeat("--b\r\n\r\nx\r\n", 100_000),
		"twenty thousand people":          strings.Replace(mixed, "\r\nTo: ", "\r\nCc: "+names(20_000, "a%d@x.example, ")+"b@x.example\r\nTo: ", 1),
		"twenty thousand mails before it": strings.Replace(mixed, "\r\nTo: ", "\r\nReferences: "+names(20_000, "<%d@x.example> ")+"\r\nTo: ", 1),
		"quote heads":                     lena + "\r\nWann kommt ihr?\r\n" + strings.Repeat("am "+strings.Repeat("a ", 90)+"\n", 6_000),
		"meetings":                        mixed + "--b\r\nContent-Type: text/calendar\r\n\r\nBEGIN:VCALENDAR\r\n" + strings.Repeat("BEGIN:VEVENT\r\nUID:1\r\nDTSTART:20260303T090000Z\r\nEND:VEVENT\r\n", 15_000) + "END:VCALENDAR\r\n--b--\r\n",
		"a report about everyone": strings.Replace(lena, "Frage", "Undeliverable", 1) + "Content-Type: multipart/report; report-type=delivery-status; boundary=b\r\n\r\n--b\r\n\r\nWann kommt ihr?\r\n" + names(20_000, "a%d@x.example\r\n") +
			"--b\r\nContent-Type: message/delivery-status\r\n\r\n" + names(20_000, "Final-Recipient: rfc822; a%d@x.example\r\nAction: failed\r\nStatus: 5.1.1\r\n\r\n") + "--b--\r\n",
	} {
		t.Run(what, func(t *testing.T) {
			var m Mail
			var err error
			mb, took := used(func() { m, err = Parse([]byte(raw)) })
			if err != nil || !strings.HasPrefix(m.Text, "Wann kommt ihr?") {
				t.Fatalf("%q %v", short(m.Text, 100), err)
			}
			if mb > 400 || took > 5*time.Second {
				t.Errorf("%d MB in %v", mb, took)
			}
			if len(m.Text) > maxText+10 || len(m.Files) > maxFiles || len(m.Invites) > maxFiles || len(m.Cc) > maxWho || len(m.References) > maxIDs {
				t.Errorf("text %d, files %d, meetings %d, people %d, mails %d", len(m.Text), len(m.Files), len(m.Invites), len(m.Cc), len(m.References))
			}
			if r := m.Returned; r != nil && (len(r.To) == 0 || len(r.To) > maxWho) {
				t.Errorf("to %d", len(r.To))
			}
		})
	}
	if m, err := Parse([]byte(mixed + "--b\r\nContent-Type: application/pdf\r\nContent-Transfer-Encoding: base64\r\n\r\nQUJD")); err != nil || m.Text != "Wann kommt ihr?" || len(m.Files) != 0 {
		t.Errorf("a mail that ends in the middle of a file: %+v %v", m, err)
	}
	m, _ := Parse([]byte(strings.Replace(mixed, "\r\nTo: ", "\r\nReferences: "+names(200, "<%d@x.example> ")+"\r\nTo: ", 1)))
	if r := m.References; m.Thread() != "0@x.example" || r[len(r)-1] != "199@x.example" {
		t.Errorf("the first and the last count: %q", r)
	}
}

// Most mails come as text and as a page. Whoever reads the one hears what the other says.
func TestNothingIsSaidOnTheOtherPageOnly(t *testing.T) {
	both := func(plain, page string) string {
		return lena + "Content-Type: multipart/alternative; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + plain + "\r\n--b\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" + page + "\r\n--b--\r\n"
	}
	for _, c := range []struct{ what, plain, page, text, quote string }{
		{"both the same", "Hallo Anna,\n\nder *Preis* passt: https://shop.example/a?b=1\n\nLena", "<p>Hallo Anna,</p><p>der <b>Preis</b> passt: <a href='https://shop.example/a?b=1'>https://shop.example/a?b=1</a></p><p>Lena</p>", "Hallo Anna,\n\nder *Preis* passt: https://shop.example/a?b=1\n\nLena", ""},
		{"a link only the text spells out", "Hier steht alles <https://shop.example/x>.", "<p>Hier <a href='https://shop.example/x'>steht alles</a>.</p>", "Hier steht alles <https://shop.example/x>.", ""},
		{"the page says more", "Bitte in HTML ansehen. Ab wann ist der Versand kostenlos?", "<p>Ab wann ist der Versand kostenlos? Und: Ich k&uuml;ndige.</p>", "Bitte in HTML ansehen. Ab wann ist der Versand kostenlos?\n\nAb wann ist der Versand kostenlos? Und: Ich kündige.", ""},
		{"the page alone", "", "<p>Ich k&uuml;ndige.</p>", "Ich kündige.", ""},
		{"a quote stays one", "Ja.\n\nAm 3. März 2026 um 10:12 schrieb Anna <anna@firm.test>:\n> Geht 14 Uhr?", "<p>Ja, gern.</p><div>Am 3. März 2026 um 10:12 schrieb Anna &lt;anna@firm.test&gt;:</div><blockquote>Geht 14 Uhr?</blockquote>", "Ja, gern.", "Am 3. März 2026 um 10:12 schrieb Anna <anna@firm.test>:\n\n> Geht 14 Uhr?"},
	} {
		m, err := Parse([]byte(both(c.plain, c.page)))
		if err != nil || m.Text != c.text || m.Quote != c.quote {
			t.Errorf("%s:\n text  %q\n quote %q\n %v", c.what, m.Text, m.Quote, err)
		}
	}
}

func TestWhatItShowsIsWhatItIs(t *testing.T) {
	m, err := Parse([]byte("From: =?utf-8?q?Anna=0A_Berg=E2=80=AE?= <anna@firm.test>\r\nTo: b@x.example\r\nSubject: =?utf-8?q?Rechnung=0D=0ABcc:_x@y.example?=\r\n" +
		"Authentication-Results: mx.firm.test; spf=pass; dkim=none;\r\n dmarc=fail (p=none) header.from=firm.test\r\nAuthentication-Results: mx.firm.test; dmarc=pass\r\n" +
		"MIME-Version: 1.0\r\nContent-Type: application/octet-stream\r\nContent-Disposition: attachment; filename*=utf-8''Rechnung%E2%80%AEfdp.exe\r\n\r\nx"))
	if err != nil || m.From.Name != "Anna  Berg" || strings.ContainsAny(m.Subject, "\r\n") || len(m.Files) != 1 || m.Files[0].Name != "Rechnungfdp.exe" || !m.Forged {
		t.Errorf("%+v %v", m, err)
	}
	for _, ours := range []string{"", "Authentication-Results: mx.firm.test; dmarc=pass header.from=kunde.example\r\nAuthentication-Results: x; dmarc=fail\r\n"} {
		if m, _ := Parse([]byte(ours + lena + "\r\nHallo")); m.Forged {
			t.Errorf("not forged: %q", ours)
		}
	}
}

func mailbox(t *testing.T, o *tls.Config) (*imapmemserver.User, *Box) {
	t.Helper()
	mem, u := imapmemserver.New(), imapmemserver.NewUser("anna@example.com", "pw")
	if err := u.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	mem.AddUser(u)
	s := imapserver.New(&imapserver.Options{NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return mem.NewSession(), nil, nil
	}, InsecureAuth: true, Caps: imap.CapSet{imap.CapIMAP4rev1: {}}})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	b := &Box{IMAP: Server{"127.0.0.1", l.Addr().(*net.TCPAddr).Port, "none"}, User: "anna@example.com", Password: "pw", Address: "anna@example.com"}
	if o != nil {
		l, b.IMAP.TLS = tls.NewListener(l, o), "tls"
	}
	go func() { _ = s.Serve(l) }()
	t.Cleanup(func() { s.Close() })
	return u, b
}

// A mailbox full of large mails is read a few at a time, and none is lost.
func TestAMailboxCannotFillTheMemory(t *testing.T) {
	u, b := mailbox(t, nil)
	put := func(raw []byte) {
		if _, err := u.Append("INBOX", literal{bytes.NewReader(raw), int64(len(raw))}, &imap.AppendOptions{Time: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 6 {
		put([]byte(fmt.Sprintf("Subject: %d\r\nX-Fill: %s\r\n\r\nHallo", i, strings.Repeat("a", 300<<10))))
	}
	for i := range 5 {
		put(append([]byte(fmt.Sprintf("Subject: Foto %d\r\n\r\nHallo\r\n", i)), bytes.Repeat([]byte("QUJD\r\n"), 2<<20)...)) // 12 MB
	}
	put(append([]byte("Subject: zu viel\r\n\r\nHallo\r\n"), bytes.Repeat([]byte("QUJD\r\n"), 7<<20)...)) // 42 MB
	x, err := b.Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	heads, at, err := x.Since("INBOX", Place{}, time.Now().AddDate(0, 0, -1))
	if err != nil || len(heads) != 12 || at.Next != heads[11].UID+1 {
		t.Fatal(len(heads), at, err)
	}
	var uids []uint32
	for i, h := range heads {
		uids = append(uids, h.UID)
		if m, err := Parse(h.Body); err != nil || m.Subject == "" || len(h.Body) > maxHead+2 || h.Cut || h.Size < 300<<10 {
			t.Errorf("head %d: %d bytes of %d, %q %v", i, len(h.Body), h.Size, m.Subject, err)
		}
	}
	var peak uint64
	var got []uint32
	for h := range slices.Values([]func(Raw) error{func(r Raw) error {
		runtime.GC()
		var s runtime.MemStats
		runtime.ReadMemStats(&s)
		peak = max(peak, s.HeapAlloc>>20)
		if got = append(got, r.UID); r.Cut != (r.UID == uids[11]) || r.Cut && len(r.Body) != beginning {
			t.Errorf("mail %d: %d bytes, cut %v", r.UID, len(r.Body), r.Cut)
		}
		return nil
	}}) {
		if err := x.Each(uids, h); err != nil || !slices.Equal(got, uids) {
			t.Error(got, err)
		}
	}
	t.Logf("at most %d MB in memory, %d of them the mailbox itself", peak, 6*300/1024+5*12+42)
	all, err := x.Read(uids)
	size := 0
	for _, r := range all {
		size += len(r.Body)
	}
	if err != nil || len(all) != 12 || size > maxRead+12*beginning || !all[11].Cut || all[6].Cut {
		t.Errorf("%d mails with %d MB: %v", len(all), size>>20, err)
	}
	stop := errors.New("enough")
	if err := x.Each(uids, func(Raw) error { return stop }); err != stop {
		t.Error("an error of whoever reads comes back as it is:", err)
	}
}

// Whoever connects a mailbox names a server. It is on the internet, and no password goes to it in the open.
func TestAServerSomebodyNamesIsOutside(t *testing.T) {
	_, b := mailbox(t, &tls.Config{Certificates: []tls.Certificate{{}}})
	inside := func(err error) bool {
		f := (*fault.Fault)(nil)
		return errors.As(err, &f) && f.Code == "mailbox-inside"
	}
	if _, err := b.Open(t.Context()); !inside(err) {
		t.Error("read inside:", err)
	}
	b.SMTP = b.IMAP
	if _, err := b.Send(t.Context(), Out{To: []Who{{Address: "a@x.example"}}, Text: "Hallo"}); !inside(err) {
		t.Error("sent inside:", err)
	}
	b.IMAP.TLS, b.SMTP.TLS = "none", ""
	if err := b.Check(t.Context()); !inside(err) || b.IMAP.TLS != "tls" || b.SMTP.TLS != "tls" {
		t.Error("without encryption:", b.IMAP, b.SMTP, err)
	}
	b.Inside = true
	if _, err := b.Open(t.Context()); err == nil || inside(err) {
		t.Error("the cell's own server is inside:", err)
	}
}
