package mail

import (
	"slices"
	"strings"
	"testing"
)

func TestReturned(t *testing.T) {
	say := "<ben@kunde.example>"
	report := func(status string) string {
		return strings.ReplaceAll(`From: "Mail Delivery Subsystem" <mailer-daemon@cell.example>
To: ida@morgenrot.example
Subject: Failed to deliver message
Auto-Submitted: auto-generated
MIME-Version: 1.0
Content-Type: multipart/report; report-type="delivery-status"; boundary="b1"

--b1
Content-Type: text/plain; charset="utf-8"

Your message could not be delivered to the following recipients:
`+say+`

--b1
Content-Type: message/delivery-status

Reporting-MTA: dns;mail.cell.example
Arrival-Date: Thu, 24 Dec 2026 18:00:00 +0000

`+status+`

--b1
Content-Type: message/rfc822

From: Ida <ida@morgenrot.example>
To: ben@kunde.example
Message-ID: <77@morgenrot.example>
Subject: Kaffee

Hallo
--b1--
`, "\n", "\r\n")
	}
	for _, c := range []struct {
		status, why string
		to          []string
	}{
		{"Final-Recipient: rfc822;ben@kunde.example\nAction: failed\nStatus: 5.1.1\nDiagnostic-Code: smtp;550 5.1.1 no", "gone", []string{"ben@kunde.example"}},
		{"Final-Recipient: rfc822;Ben@kunde.example\nAction: failed\nStatus: 5.0.0\nDiagnostic-Code: smtp;550 User unknown", "gone", []string{"ben@kunde.example"}},
		{"Final-Recipient: rfc822;ben@kunde.example\nAction: failed\nStatus: 5.2.2", "full", []string{"ben@kunde.example"}},
		{"Final-Recipient: rfc822;ben@kunde.example\nAction: failed\nStatus: 5.7.1\nDiagnostic-Code: smtp;554 rejected", "refused", []string{"ben@kunde.example"}},
		{"Final-Recipient: rfc822;ben@kunde.example\nAction: delayed\nStatus: 4.4.1", "", []string{}},
	} {
		m, err := Parse([]byte(report(c.status)))
		if err != nil || m.Returned == nil {
			t.Fatalf("%s: %+v %v", c.status, m, err)
		}
		if r := m.Returned; r.Why != c.why || !slices.Equal(r.To, c.to) || !slices.Equal(r.IDs, []string{"77@morgenrot.example"}) || len(m.Files) != 0 {
			t.Errorf("%s: %+v", c.status, r)
		}
	}
	// Only the words for people say why.
	for line, why := range map[string]string{
		"<ben@kunde.example> (failed to lookup 'kunde.example': no MX record found.)":           "gone",
		"<ben@kunde.example> (failed to lookup 'kunde.example': timed out)":                     "refused",
		"<ben@kunde.example> (host 'mx.kunde.example' rejected the message: we do not like it)": "refused",
	} {
		say = line
		m, err := Parse([]byte(report("Final-Recipient: rfc822;ben@kunde.example\nAction: failed\nStatus: 5.0.0")))
		if err != nil || m.Returned.Why != why || !strings.Contains(m.Returned.Raw, "kunde.example") {
			t.Errorf("%s: %+v %v", line, m.Returned, err)
		}
	}
	whole := report("")
	headers, _, _ := strings.Cut(whole, "\r\n\r\n")
	if m, err := Parse([]byte(headers + "\r\n\r\n")); err != nil || m.Returned == nil {
		t.Errorf("not known by its head: %+v %v", m, err)
	}
}

func TestBetween(t *testing.T) {
	for quote, want := range map[string]string{
		"Am 3.12. schrieb Radwerk <a@b.example>:\n> Hallo Mia,\n> Welche Größe hat der Rahmen?\n\n56 cm\n\n> Und wann passt es?\n\nFreitag,\nam liebsten früh.\n\n> Viele Grüße": "> Welche Größe hat der Rahmen?\n56 cm\n\n> Und wann passt es?\nFreitag,\nam liebsten früh.",
		"Am 3.12. schrieb Radwerk <a@b.example>:\n> Eine lange Zeile, die das Programm\numbricht\n> und weiter geht es.":                                                         "",
		"On 3 Dec, Shop wrote:\n> Hello\n>\n> Regards\n\nSent from my phone\nSome Company Ltd":                                                                                   "",
		"Von: Radwerk\nGesendet: Montag\nAn: Mia\n\nHallo Mia,\n\nwelche Größe hat der Rahmen?":                                                                                  "",
		"> > ältere Frage\n>\n> On 1 Dec, Mia wrote:\n\nAm 2.12. schrieb Mia:\n\n> noch eine\n\nJa, gern.":                                                                       "> noch eine\nJa, gern.",
	} {
		if got := Between(quote); got != want {
			t.Errorf("%q:\n got %q\nwant %q", quote, got, want)
		}
	}
	m, err := Parse([]byte("From: Mia <mia@kunde.example>\r\nTo: a@b.example\r\nSubject: Re: Rahmen\r\n\r\nHallo, Antworten unten.\r\n\r\nAm 3.12. schrieb Radwerk <a@b.example>:\r\n> Welche Größe?\r\n\r\n56 cm\r\n\r\nViele Grüße\r\nMia Kern\r\n"))
	if err != nil || m.Text != "Hallo, Antworten unten.\n\n> Welche Größe?\n56 cm" || m.Signature != "Viele Grüße\nMia Kern" {
		t.Errorf("text %q signature %q %v", m.Text, m.Signature, err)
	}
}
