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

// What suppliers and customers write to, on the cell's mail server.
const (
	billsAt  = "rechnung@firma.example"
	officeAt = "buero@sommer.example"
)

type lit struct {
	*bytes.Reader
	n int64
}

func (l lit) Size() int64 { return l.n }

// mailServer has the app's own mailbox and two shared ones, as the platform's mail server shows them.
func mailServer(t *testing.T, o *office) func(folder, raw string) {
	t.Helper()
	mem := imapmemserver.New()
	u := imapmemserver.NewUser("erp@firma.example", "pw")
	for _, f := range []string{"INBOX", "Shared Folders/" + billsAt + "/INBOX", "Shared Folders/" + billsAt + "/Sent", "Shared Folders/" + officeAt + "/INBOX"} {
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
	return func(folder, raw string) {
		t.Helper()
		raw = strings.ReplaceAll(raw, "\n", "\r\n")
		if _, err := u.Append(folder, lit{bytes.NewReader([]byte(raw)), int64(len(raw))}, &imap.AppendOptions{Time: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
}

func inboxOf(address string) string { return "Shared Folders/" + address + "/INBOX" }

// withFile is a mail with an e-invoice.
func withFile(from, id, name string, data []byte) string {
	return fmt.Sprintf("From: <%s>\nTo: <%s>\nSubject: Rechnung\nMessage-ID: <%s>\nMIME-Version: 1.0\nContent-Type: multipart/mixed; boundary=b\n\n--b\nContent-Type: text/plain\n\nHallo\n--b\nContent-Type: application/xml; name=%q\nContent-Disposition: attachment; filename=%q\nContent-Transfer-Encoding: base64\n\n%s\n--b--\n",
		from, billsAt, id, name, name, base64.StdEncoding.EncodeToString(data))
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
	put(inboxOf(billsAt), withFile("info@brandt.example", "1@brandt.example", "r.xml", o.xml(bill(nil))))
	l, err := o.Cell.Shared(context.Background())
	if err != nil || len(l) != 2 {
		t.Fatalf("%v %v", l, err)
	}
	o.collectNow()
	if n := one[int](o, `SELECT count(*) FROM expense`); n != 1 {
		t.Errorf("a bill lies in the inbox of %s, the app looked and took %d", billsAt, n)
	}
}

// One mail nobody can read does not stop all that come after it.
func TestOneBadMailDoesNotBlockTheOthers(t *testing.T) {
	t.Parallel()
	o := newOffice(t)
	put := mailServer(t, o)
	put(inboxOf(billsAt), withFile("x@evil.example", "evil@1", "leer.xml", nil))
	put(inboxOf(billsAt), withFile("info@brandt.example", "good@1", "r.xml", o.xml(bill(nil))))
	for range 3 {
		o.collectNow()
	}
	if n := one[int](o, `SELECT count(*) FROM expense`); n == 0 {
		t.Errorf("a stranger's mail with an empty file came first; read three times over, and the supplier's bill after it was never taken")
	}
}
