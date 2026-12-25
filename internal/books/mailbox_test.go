package books

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/who"
)

const billsAt = "rechnung@firma.example"

type lit struct {
	*bytes.Reader
	n int64
}

func (l lit) Size() int64 { return l.n }

// mailServer has the app's own mailbox and a shared one, as the platform's mail server shows them.
func mailServer(t *testing.T, o *office) func(folder, from, id, name string, data []byte) {
	t.Helper()
	mem := imapmemserver.New()
	u := imapmemserver.NewUser("erp@firma.example", "pw")
	for _, f := range []string{"INBOX", "Shared Folders/" + billsAt + "/INBOX", "Shared Folders/" + billsAt + "/Sent"} {
		if err := u.Create(f, nil); err != nil {
			t.Fatal(err)
		}
	}
	mem.AddUser(u)
	is := imapserver.New(&imapserver.Options{NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return mem.NewSession(), nil, nil
	}, InsecureAuth: true, Caps: imap.CapSet{imap.CapIMAP4rev1: {}}})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = is.Serve(l) }()
	t.Cleanup(func() { _ = is.Close() })
	o.Cell.Post = &mail.Box{IMAP: mail.Server{Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, TLS: "none"}, User: "erp@firma.example", Password: "pw", Address: "erp@firma.example"}
	o.Now = time.Now
	return func(folder, from, id, name string, data []byte) {
		t.Helper()
		m := fmt.Sprintf("From: <%s>\nTo: <%s>\nSubject: Rechnung\nMessage-ID: <%s>\nMIME-Version: 1.0\nContent-Type: multipart/mixed; boundary=b\n\n--b\nContent-Type: text/plain\n\nHallo\n--b\nContent-Type: application/xml; name=%q\nContent-Disposition: attachment; filename=%q\nContent-Transfer-Encoding: base64\n\n%s\n--b--\n",
			from, billsAt, id, name, name, base64.StdEncoding.EncodeToString(data))
		m = strings.ReplaceAll(m, "\n", "\r\n")
		if _, err := u.Append(folder, lit{bytes.NewReader([]byte(m)), int64(len(m))}, &imap.AppendOptions{Time: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
}

func (o *office) collectNow() {
	o.t.Helper()
	if err := o.collect(who.With(o.ctx, who.App(who.Rule, "de"))); err != nil {
		o.t.Fatal(err)
	}
}

// What a supplier sends to the address for bills is read.
func TestBillsAddressIsRead(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	put := mailServer(t, o)
	put("Shared Folders/"+billsAt+"/INBOX", "info@brandt.example", "1@brandt.example", "r.xml", o.xml(bill(nil)))
	l, err := o.Cell.Shared(context.Background())
	if err != nil || len(l) != 1 {
		t.Fatalf("%v %v", l, err)
	}
	o.collectNow()
	if n := one[int](o, `SELECT count(*) FROM expense`); n != 1 {
		t.Errorf("a bill lies in the inbox of %s, the app looked and took %d", l[0], n)
	}
}

// One mail nobody can read does not stop all that come after it.
func TestOneBadMailDoesNotBlockTheOthers(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	put := mailServer(t, o)
	for _, f := range []string{"INBOX", "Shared Folders/" + billsAt + "/INBOX"} {
		put(f, "x@evil.example", "evil@"+f[:2], "leer.xml", nil)
		put(f, "info@brandt.example", "good@"+f[:2], "r.xml", o.xml(bill(nil)))
	}
	for range 3 {
		o.collectNow()
	}
	if n := one[int](o, `SELECT count(*) FROM expense`); n == 0 {
		t.Errorf("a stranger's mail with an empty file came first; read three times over, and the supplier's bill after it was never taken")
	}
}
