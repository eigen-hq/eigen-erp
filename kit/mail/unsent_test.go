package mail

import (
	"io"
	"strings"
	"testing"

	"github.com/emersion/go-smtp"
)

func TestAMailToManySaysHowToStopIt(t *testing.T) {
	m := Out{To: []Who{{Address: "ben@kunde.example"}}, Subject: "Neue Preise", Text: "Hallo", Unsubscribe: []string{"https://crm.example/stop/abc", "mailto:ida@morgenrot.example?subject=Abmelden"}}
	raw, _, err := m.Build(&Box{Address: "ida@morgenrot.example"})
	if s := strings.ReplaceAll(string(raw), "\r\n ", " "); err != nil || !strings.Contains(s, "List-Unsubscribe: <https://crm.example/stop/abc>, <mailto:ida@morgenrot.example?subject=Abmelden>") || !strings.Contains(s, "List-Unsubscribe-Post: List-Unsubscribe=One-Click") {
		t.Fatal(err, string(raw))
	}
}

func TestWhyAMailDidNotLeave(t *testing.T) {
	b := &Box{Address: "ida@morgenrot.example"}
	for _, x := range []struct {
		err  error
		code string
	}{
		{&smtp.SMTPError{Code: 501, EnhancedCode: smtp.EnhancedCode{5, 5, 4}, Message: "You are not allowed to send from this address."}, "mailbox-not-allowed"},
		{&smtp.SMTPError{Code: 553, EnhancedCode: smtp.EnhancedCode{5, 7, 1}, Message: "<x@y>: Sender address rejected: not owned by user ida"}, "mailbox-not-allowed"},
		{&smtp.SMTPError{Code: 550, EnhancedCode: smtp.EnhancedCode{5, 7, 60}, Message: "SMTP; Client does not have permissions to send as this sender"}, "mailbox-not-allowed"},
		{&smtp.SMTPError{Code: 554, EnhancedCode: smtp.EnhancedCode{5, 7, 1}, Message: "<ben@kunde.example>: Relay access denied"}, "mailbox-not-allowed"},
		{&smtp.SMTPError{Code: 550, EnhancedCode: smtp.EnhancedCode{5, 1, 1}, Message: "No such user here"}, "mail-refused"},
		{&smtp.SMTPError{Code: 552, EnhancedCode: smtp.EnhancedCode{5, 3, 4}, Message: "Message size exceeds fixed limit"}, "mail-too-big"},
		{&smtp.SMTPError{Code: 451, EnhancedCode: smtp.EnhancedCode{4, 7, 1}, Message: "Greylisted, please try again later"}, "mailbox-away"},
		{io.ErrUnexpectedEOF, "mailbox-away"},
	} {
		if f := b.unsent(x.err); f.Code != x.code {
			t.Errorf("%v: %s, want %s", x.err, f.Code, x.code)
		}
	}
}
