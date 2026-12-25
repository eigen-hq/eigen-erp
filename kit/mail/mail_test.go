package mail

import (
	"bytes"
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/emersion/go-smtp"
)

type post struct{ got chan []byte }

func (p post) NewSession(*smtp.Conn) (smtp.Session, error) { return p, nil }
func (p post) Mail(string, *smtp.MailOptions) error        { return nil }
func (p post) Rcpt(string, *smtp.RcptOptions) error        { return nil }
func (p post) Reset()                                      {}
func (p post) Logout() error                               { return nil }
func (p post) Data(r io.Reader) error                      { b, err := io.ReadAll(r); p.got <- b; return err }

func TestMailbox(t *testing.T) {
	ctx := t.Context()
	mem := imapmemserver.New()
	u := imapmemserver.NewUser("anna@example.com", "pw")
	for _, f := range []string{"INBOX", "Gesendete Elemente"} {
		if err := u.Create(f, nil); err != nil {
			t.Fatal(err)
		}
	}
	mem.AddUser(u)
	is := imapserver.New(&imapserver.Options{NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return mem.NewSession(), nil, nil
	}, InsecureAuth: true, Caps: imap.CapSet{imap.CapIMAP4rev1: {}}})
	il, _ := net.Listen("tcp", "127.0.0.1:0")
	go func() { _ = is.Serve(il) }()
	defer is.Close()
	p := post{make(chan []byte, 1)}
	ss := smtp.NewServer(p)
	ss.Domain, ss.AllowInsecureAuth = "example.com", true
	sl, _ := net.Listen("tcp", "127.0.0.1:0")
	go func() { _ = ss.Serve(sl) }()
	defer ss.Close()
	b := &Box{IMAP: Server{"127.0.0.1", il.Addr().(*net.TCPAddr).Port, "none"}, SMTP: Server{"127.0.0.1", sl.Addr().(*net.TCPAddr).Port, "none"}, User: "anna@example.com", Password: "pw", Address: "anna@example.com", Name: "Anna Berg"}

	put := func(s string) {
		if _, err := u.Append("INBOX", literal{bytes.NewReader([]byte(strings.ReplaceAll(s, "\n", "\r\n"))), int64(len(s) + strings.Count(s, "\n"))}, &imap.AppendOptions{Time: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	put("From: Ben <ben@kunde.de>\nTo: anna@example.com\nSubject: Angebot\nMessage-ID: <1@kunde.de>\n\nHallo Anna,\nschickst du mir das Angebot?\n")
	x, err := b.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	fs, err := x.Folders()
	if err != nil || Role(fs, "sent") != "Gesendete Elemente" || Role(fs, "inbox") != "INBOX" {
		t.Fatalf("folders: %+v %v", fs, err)
	}
	first, at, err := x.Since("INBOX", Place{}, time.Now().AddDate(0, 0, -1))
	if err != nil || len(first) != 1 {
		t.Fatalf("first read: %d %v", len(first), err)
	}
	if again, _, err := x.Since("INBOX", at, time.Time{}); err != nil || len(again) != 0 {
		t.Fatalf("read twice: %d %v", len(again), err)
	}
	put("From: Ben <ben@kunde.de>\nTo: anna@example.com\nSubject: Re: Angebot\nMessage-ID: <2@kunde.de>\n\nEilt!\n")
	next, _, err := x.Since("INBOX", at, time.Time{})
	if err != nil || len(next) != 1 {
		t.Fatalf("what came since: %d %v", len(next), err)
	}
	whole, err := x.Read([]uint32{next[0].UID})
	if err != nil || len(whole) != 1 {
		t.Fatal(err)
	}
	if m, err := Parse(whole[0].Body); err != nil || m.Text != "Eilt!" || m.ID != "2@kunde.de" || m.From.Address != "ben@kunde.de" {
		t.Fatalf("%+v %v", m, err)
	}
	x.Close()

	o := Out{To: []Who{{"Ben Müller", "ben@kunde.de"}}, Subject: "Ihr Angebot für März", Text: "Hallo Ben,\n\nhier ist es.", InReplyTo: "2@kunde.de", References: []string{"1@kunde.de"}, Files: []Attachment{{"Angebot März.pdf", "application/pdf", []byte("%PDF")}}}
	o.ID = NewID(b.Address)
	raw, err := b.Send(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(<-p.got)
	if err != nil || m.Subject != o.Subject || m.Text != o.Text || m.Thread() != "1@kunde.de" || len(m.Files) != 1 || m.Files[0].Name != "Angebot März.pdf" || m.ID != o.ID {
		t.Fatalf("%+v %v", m, err)
	}
	for range 2 { // a second copy is not laid in
		if err := b.File(ctx, raw, o.ID); err != nil {
			t.Fatal(err)
		}
	}
	x, _ = b.Open(ctx)
	defer x.Close()
	if sent, _, err := x.Since("Gesendete Elemente", Place{}, time.Now().AddDate(0, 0, -1)); err != nil || len(sent) != 1 {
		t.Fatalf("sent: %d %v", len(sent), err)
	}
	b.Password = "wrong"
	if _, err := b.Open(ctx); err == nil || !strings.Contains(err.Error(), "mailbox") {
		t.Fatalf("a wrong password: %v", err)
	}
}

type literal struct {
	*bytes.Reader
	n int64
}

func (l literal) Size() int64 { return l.n }

func TestParts(t *testing.T) {
	for _, c := range []struct{ in, own, sig string }{
		{"Passt, bis morgen!\n\nAm 3. März 2026 um 10:12 schrieb Anna Berg <anna@example.com>:\n> Geht 14 Uhr?\n", "Passt, bis morgen!", ""},
		{"Yes, go ahead.\n\nOn Tue, Mar 3, 2026 at 10:12 AM Anna Berg\n<anna@example.com> wrote:\n> Shall we?\n", "Yes, go ahead.", ""},
		{"Gern.\n\nViele Grüße\nBen Müller\nGeschäftsführer\n+49 30 123\n\nVon: Anna\nGesendet: Montag\nAn: Ben\nBetreff: x\n\nalt", "Gern.", "Viele Grüße\nBen Müller\nGeschäftsführer\n+49 30 123"},
		{"Kurz und gut\n-- \nBen", "Kurz und gut", "Ben"},
		{"Danke für das Gespräch, das war gut.\nWir melden uns.", "Danke für das Gespräch, das war gut.\nWir melden uns.", ""},
		{"Hi Ida,\n\ndanke für die Muster!\nWir nehmen 20 Kilo im Monat.\n\nBen", "Hi Ida,\n\ndanke für die Muster!\nWir nehmen 20 Kilo im Monat.\n\nBen", ""},
		{"Danke Ida!\nWir nehmen 20 Kilo.", "Danke Ida!\nWir nehmen 20 Kilo.", ""},
		{"Best price you can do?\nBen", "Best price you can do?\nBen", ""},
		{"Passt.\n\nDanke und Gruß\nBen", "Passt.", "Danke und Gruß\nBen"},
		{"Passt.\nDanke, Ben", "Passt.", "Danke, Ben"},
		{"Works.\n\nThanks\nBen Miller\nCEO", "Works.", "Thanks\nBen Miller\nCEO"},
		{"Passt.\n\nViele Grüße\nBen\n\nPS: Bitte vor Montag.", "Passt.\n\nViele Grüße\nBen\n\nPS: Bitte vor Montag.", ""},
	} {
		own, _ := SplitQuote(c.in)
		own, sig := SplitSignature(own)
		if own != c.own || sig != c.sig {
			t.Errorf("%q\n own %q\n sig %q", c.in, own, sig)
		}
	}
	fwd, err := Parse([]byte("From: a@b.de\r\nTo: c@d.de\r\nSubject: WG: Anfrage\r\n\r\nKannst du das machen?\r\n\r\nVon: Kunde <k@kunde.de>\r\nGesendet: Montag\r\nAn: a@b.de\r\n\r\nWir brauchen 20 Kilo.\r\n"))
	if err != nil || !strings.Contains(fwd.Text, "20 Kilo") || strings.Contains(fwd.Text, "\r") {
		t.Errorf("a forwarded mail lost what it brings: %+v %v", fwd, err)
	}
	html := Plain("<html><head><style>x{}</style></head><body><p>Hallo&nbsp;Anna,</p><p>siehe <b>unten</b>.</p><ul><li>eins</li><li>zwei</li></ul><blockquote>alt</blockquote></body></html>")
	if html != "Hallo Anna,\n\nsiehe unten.\n\n- eins\n- zwei\n> alt" {
		t.Errorf("html: %q", html)
	}
	m, err := Parse([]byte("From: Shop <news@shop.de>\r\nTo: a@b.de\r\nList-Unsubscribe: <https://x>\r\nSubject: =?utf-8?q?Gr=C3=BC=C3=9Fe?=\r\nContent-Type: text/calendar; method=REQUEST\r\n\r\nBEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:e1\r\nDTSTAMP:20260301T080000Z\r\nDTSTART:20260303T090000Z\r\nDTEND:20260303T100000Z\r\nSUMMARY:Kennenlernen\\, kurz\r\nORGANIZER;CN=Ben:mailto:ben@kunde.de\r\nATTENDEE;CN=Anna:mailto:anna@example.com\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"))
	if err != nil || m.Bulk != "a newsletter" || m.Subject != "Grüße" || len(m.Invites) != 1 || m.Invites[0].Title != "Kennenlernen, kurz" || m.Invites[0].Guests[0].Address != "anna@example.com" || m.Invites[0].Method != "REQUEST" {
		t.Errorf("%+v %v", m, err)
	}
}

// Somebody who knows only the names of the servers is enough, and no password goes out in the open.
func TestNamedServers(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel() // nothing is dialed: what does not answer on 465 is taken for 587
	for _, c := range []struct{ in, out, wantIn, wantOut Server }{
		{Server{Host: " imap.firma.example "}, Server{Host: "smtp.firma.example"}, Server{"imap.firma.example", 993, "tls"}, Server{"smtp.firma.example", 587, "starttls"}},
		{Server{Host: "mail.firma.example:143"}, Server{Host: "mail.firma.example:465", TLS: "none"}, Server{"mail.firma.example", 143, "starttls"}, Server{"mail.firma.example", 465, "tls"}},
	} {
		if in, out := Named(ctx, c.in, c.out); in != c.wantIn || out != c.wantOut {
			t.Errorf("%v %v: %v %v", c.in, c.out, in, out)
		}
	}
}

// Outlook and Exchange name their zones like Windows does, or explain one of their own.
func TestAnInvitationFromOutlook(t *testing.T) {
	const own = "BEGIN:VTIMEZONE\r\nTZID:Customized Time Zone\r\nBEGIN:STANDARD\r\nDTSTART:16010101T030000\r\nTZOFFSETFROM:+0200\r\nTZOFFSETTO:+0100\r\nRRULE:FREQ=YEARLY;INTERVAL=1;BYDAY=-1SU;BYMONTH=10\r\nEND:STANDARD\r\nBEGIN:DAYLIGHT\r\nDTSTART:16010101T020000\r\nTZOFFSETFROM:+0100\r\nTZOFFSETTO:+0200\r\nRRULE:FREQ=YEARLY;INTERVAL=1;BYDAY=-1SU;BYMONTH=3\r\nEND:DAYLIGHT\r\nEND:VTIMEZONE\r\n"
	for name, zone := range map[string]string{"W. Europe Standard Time": "", "Customized Time Zone": own} {
		for day, at := range map[string]string{"20260303T100000": "2026-03-03T09:00:00Z", "20260703T100000": "2026-07-03T08:00:00Z"} {
			m, err := Parse([]byte("From: ben@kunde.de\r\nTo: a@b.de\r\nSubject: Termin\r\nContent-Type: text/calendar; method=REQUEST\r\n\r\nBEGIN:VCALENDAR\r\nVERSION:2.0\r\nMETHOD:REQUEST\r\n" + zone + "BEGIN:VEVENT\r\nUID:040000008200E0\r\nDTSTAMP:20260301T080000Z\r\nDTSTART;TZID=" + name + ":" + day + "\r\nDURATION:PT1H\r\nSUMMARY:Termin\r\nORGANIZER;CN=Ben:mailto:ben@kunde.de\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"))
			if err != nil || len(m.Invites) != 1 {
				t.Fatal(name, day, m.Invites, err)
			}
			if got := m.Invites[0].Start.UTC().Format("2006-01-02T15:04:05Z"); got != at {
				t.Errorf("%s: %s is %s, not %s", name, day, got, at)
			}
		}
	}
}
