// Package mail reads and sends mail over IMAP and SMTP, with any provider.
package mail

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"encoding/xml"
	"io"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/eigen-hq/eigen-kit/fault"
)

// Server is one end of a mailbox.
type Server struct {
	Host string `json:"host"`
	Port int    `json:"port"`
	// TLS is "tls" (from the first byte), "starttls" or "none" (inside a cell only).
	TLS string `json:"tls"`
}

func (s Server) addr() string { return net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) }

// Box is a mailbox and how to get in.
type Box struct {
	IMAP Server `json:"imap"`
	SMTP Server `json:"smtp"`
	User string `json:"user"`
	// Password signs in, or Token does (OAuth 2, asked for anew at each connection).
	Password string                                    `json:"-"`
	Token    func(ctx context.Context) (string, error) `json:"-"`
	// Address and Name are the sender's.
	Address string `json:"address"`
	Name    string `json:"name"`
	// Answers is where answers go when a mail does not say so, for an address that takes no mail itself.
	Answers func(ctx context.Context) []Who `json:"-"`
	// Root is the folder a shared mailbox lies under, such as "Shared Folders/contact@example.com".
	Root string `json:"root,omitempty"`
	// Config replaces the TLS settings, for tests.
	Config *tls.Config `json:"-"`
}

func (b *Box) refused(err error) *fault.Fault {
	address := b.Address
	if b.Token != nil { // no password was typed: the cell signs in as the person
		return Gone(address).With(err)
	}
	return fault.New(401, "mailbox-refused",
		"Das Postfach "+address+" lässt mich nicht hinein. | Der Anbieter nimmt Name oder Passwort nicht an. Viele Anbieter, auch Google und Apple, wollen dafür ein eigenes App-Passwort. | Leg beim Anbieter ein App-Passwort an und trag es hier ein.",
		"The mailbox "+address+" does not let me in. | The provider does not take the name or password. Many providers, Google and Apple among them, want an app password for this. | Create an app password with the provider and enter it here.").With(err)
}

// Gone says that a mailbox of the cell is not there any more, or not for whoever asks.
func Gone(address string) *fault.Fault {
	return fault.New(410, "mailbox-gone",
		"Das Postfach "+address+" gibt es nicht mehr. | Es wurde in der Plattform gelöscht, oder der Zugang dazu ist weg. Was von dort schon hier ist, bleibt. | Leg es in der Plattform wieder an, oder trenn es hier.",
		"The mailbox "+address+" is no longer there. | It was deleted in the platform, or the access to it is gone. What came from there stays here. | Create it in the platform again, or disconnect it here.")
}

// noPasswords says that this provider lets no program in with a password. Microsoft switched it off for
// every mailbox in 2022 and brings it back for nobody, app passwords included
// (learn.microsoft.com, Deprecation of Basic authentication in Exchange Online).
func noPasswords(domain string) *fault.Fault {
	return fault.New(409, "mailbox-no-passwords",
		"In die Postfächer von "+domain+" komme ich mit einem Passwort nicht hinein. | Sie liegen bei Microsoft, und Microsoft lässt andere Programme mit Passwort nicht mehr zu, auch nicht mit einem App-Passwort. | Eure Zelle kann die Postfächer zu sich holen, mit allen Mails: In der Console unter „Bring your company over“. Danach verbindest du sie hier mit einem Klick.",
		"A password does not get me into the mailboxes of "+domain+". | They are at Microsoft, and Microsoft no longer lets other programs in with a password, an app password included. | Your cell can bring the mailboxes over, with all their mail: in the console under \"Bring your company over\". After that you connect them here with one click.")
}

func unreachable(host string, err error) *fault.Fault {
	return fault.New(502, "mailbox-away",
		"Ich erreiche das Postfach gerade nicht. | "+host+" antwortet nicht. Es geht nichts verloren. | Ich versuche es alle paar Minuten von selbst wieder.",
		"I cannot reach the mailbox right now. | "+host+" does not answer. Nothing is lost. | I try again by myself every few minutes.").With(err)
}

func (b *Box) tls(host string) *tls.Config {
	if b.Config != nil {
		c := b.Config.Clone()
		c.ServerName = host
		return c
	}
	return &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
}

func (b *Box) sasl(ctx context.Context, host string, port int) (sasl.Client, error) {
	if b.Token == nil {
		return sasl.NewPlainClient("", b.User, b.Password), nil
	}
	t, err := b.Token(ctx)
	if err != nil {
		return nil, err
	}
	return sasl.NewOAuthBearerClient(&sasl.OAuthBearerOptions{Username: b.User, Token: t, Host: host, Port: port}), nil
}

// Conn is an open mailbox.
type Conn struct {
	c    *imapclient.Client
	box  *Box
	more chan struct{}
}

// Open connects and signs in.
func (b *Box) Open(ctx context.Context) (*Conn, error) {
	x := &Conn{box: b, more: make(chan struct{}, 1)}
	o := &imapclient.Options{TLSConfig: b.tls(b.IMAP.Host), UnilateralDataHandler: &imapclient.UnilateralDataHandler{Mailbox: func(d *imapclient.UnilateralDataMailbox) {
		if d.NumMessages != nil {
			select {
			case x.more <- struct{}{}:
			default:
			}
		}
	}}}
	d := net.Dialer{Timeout: 20 * time.Second}
	var err error
	switch b.IMAP.TLS {
	case "tls":
		var nc net.Conn
		if nc, err = (&tls.Dialer{NetDialer: &d, Config: o.TLSConfig}).DialContext(ctx, "tcp", b.IMAP.addr()); err == nil {
			x.c = imapclient.New(nc, o)
		}
	default:
		var nc net.Conn
		if nc, err = d.DialContext(ctx, "tcp", b.IMAP.addr()); err == nil {
			if b.IMAP.TLS == "starttls" {
				x.c, err = imapclient.NewStartTLS(nc, o)
			} else {
				x.c = imapclient.New(nc, o)
			}
		}
	}
	if err != nil {
		return nil, unreachable(b.IMAP.Host, err)
	}
	stop := context.AfterFunc(ctx, func() { x.c.Close() })
	_ = stop
	if b.Token == nil {
		err = x.c.Login(b.User, b.Password).Wait()
	} else {
		var s sasl.Client
		if s, err = b.sasl(ctx, b.IMAP.Host, b.IMAP.Port); err == nil {
			err = x.c.Authenticate(s)
		}
	}
	if err != nil {
		x.c.Close()
		var f *fault.Fault
		if errors.As(err, &f) {
			return nil, f
		}
		var ie *imap.Error
		var oe *sasl.OAuthBearerError
		if errors.As(err, &ie) || errors.As(err, &oe) {
			return nil, b.refused(err)
		}
		return nil, unreachable(b.IMAP.Host, err)
	}
	return x, nil
}

func (x *Conn) Close() { x.c.Close() }

// Folder is one folder. Role is inbox, sent, drafts, trash, junk, archive, all or "".
type Folder struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

var roles = map[imap.MailboxAttr]string{imap.MailboxAttrSent: "sent", imap.MailboxAttrDrafts: "drafts", imap.MailboxAttrTrash: "trash", imap.MailboxAttrJunk: "junk", imap.MailboxAttrArchive: "archive", imap.MailboxAttrAll: "all"}

// Names of folders servers do not mark, in the languages people have them.
var named = map[string]string{
	"inbox": "inbox", "sent": "sent", "sent items": "sent", "sent messages": "sent", "sent mail": "sent", "gesendet": "sent", "gesendete elemente": "sent", "gesendete objekte": "sent",
	"drafts": "drafts", "entwürfe": "drafts", "trash": "trash", "deleted items": "trash", "deleted messages": "trash", "papierkorb": "trash", "gelöschte elemente": "trash",
	"junk": "junk", "spam": "junk", "junk e-mail": "junk", "junk-e-mail": "junk", "archive": "archive", "archiv": "archive",
}

// Folders lists the mailbox's folders with what they are for.
func (x *Conn) Folders() ([]Folder, error) {
	pattern := "*"
	if x.box.Root != "" {
		pattern = x.box.Root + "*"
	}
	list, err := x.c.List("", pattern, nil).Collect()
	if err != nil {
		return nil, err
	}
	out := []Folder{}
	seen := map[string]bool{}
	for _, l := range list {
		f := Folder{Name: l.Mailbox}
		skip := false
		for _, a := range l.Attrs {
			if r := roles[a]; r != "" {
				f.Role = r
			}
			skip = skip || a == imap.MailboxAttrNoSelect || a == imap.MailboxAttrNonExistent
		}
		if skip {
			continue
		}
		if f.Role != "" {
			seen[f.Role] = true
		}
		out = append(out, f)
	}
	if len(out) == 0 && x.box.Root != "" && !strings.HasSuffix(x.box.Root, "/") { // every mailbox has an inbox; a shared one that shows none is not shared any more
		return nil, Gone(x.box.Address)
	}
	for i, f := range out {
		last := f.Name[strings.LastIndexAny(f.Name, "/.")+1:]
		if r := named[strings.ToLower(last)]; f.Role == "" && r != "" && !seen[r] {
			out[i].Role, seen[r] = r, true
		}
	}
	return out, nil
}

// Role finds the folder with this role, "" when there is none.
func Role(fs []Folder, role string) string {
	for _, f := range fs {
		if f.Role == role {
			return f.Name
		}
	}
	return ""
}

// Place is how far a folder is read. Valid changes when the server numbers it anew.
type Place struct {
	Valid uint32 `json:"valid"`
	Next  uint32 `json:"next"`
}

// Raw is a mail as the server has it. Head alone when only headers were asked for.
type Raw struct {
	UID  uint32
	At   time.Time
	Seen bool
	Body []byte
}

// Since fetches the headers of what came to a folder after place, or since
// a day when the folder was never read (or numbered anew), oldest first.
func (x *Conn) Since(folder string, at Place, day time.Time) ([]Raw, Place, error) {
	s, err := x.c.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return nil, at, err
	}
	now := Place{Valid: s.UIDValidity, Next: uint32(s.UIDNext)}
	var uids []imap.UID
	if at.Valid == s.UIDValidity && at.Next > 0 {
		if now.Next != 0 && now.Next <= at.Next {
			return nil, now, nil
		}
		var set imap.UIDSet
		set.AddRange(imap.UID(at.Next), 0)
		r, err := x.c.UIDSearch(&imap.SearchCriteria{UID: []imap.UIDSet{set}}, nil).Wait()
		if err != nil {
			return nil, at, err
		}
		for _, u := range r.AllUIDs() {
			if uint32(u) >= at.Next { // "n:*" names the last mail even below n
				uids = append(uids, u)
			}
		}
	} else {
		r, err := x.c.UIDSearch(&imap.SearchCriteria{Since: day}, nil).Wait()
		if err != nil {
			return nil, at, err
		}
		uids = r.AllUIDs()
	}
	out, err := x.fetch(uids, imap.PartSpecifierHeader)
	for _, r := range out {
		now.Next = max(now.Next, r.UID+1)
	}
	return out, now, err
}

// Read fetches whole mails of the folder Since opened last.
func (x *Conn) Read(uids []uint32) ([]Raw, error) {
	var u []imap.UID
	for _, i := range uids {
		u = append(u, imap.UID(i))
	}
	return x.fetch(u, imap.PartSpecifierNone)
}

func (x *Conn) fetch(uids []imap.UID, what imap.PartSpecifier) ([]Raw, error) {
	var out []Raw
	section := &imap.FetchItemBodySection{Specifier: what, Peek: true}
	step := 200
	if what == imap.PartSpecifierNone {
		step = 20
	}
	for len(uids) > 0 {
		n := min(step, len(uids))
		list, err := x.c.Fetch(imap.UIDSetNum(uids[:n]...), &imap.FetchOptions{UID: true, Flags: true, InternalDate: true, BodySection: []*imap.FetchItemBodySection{section}}).Collect()
		if err != nil {
			return out, err
		}
		for _, m := range list {
			r := Raw{UID: uint32(m.UID), At: m.InternalDate, Body: m.FindBodySection(section)}
			for _, f := range m.Flags {
				r.Seen = r.Seen || f == imap.FlagSeen
			}
			out = append(out, r)
		}
		uids = uids[n:]
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UID < out[j].UID })
	return out, nil
}

// Put lays a sent mail into a folder.
func (x *Conn) Put(folder string, raw []byte) error {
	c := x.c.Append(folder, int64(len(raw)), &imap.AppendOptions{Flags: []imap.Flag{imap.FlagSeen}, Time: time.Now()})
	if _, err := c.Write(raw); err != nil {
		return err
	}
	if err := c.Close(); err != nil {
		return err
	}
	_, err := c.Wait()
	return err
}

// Wait returns when something came to the folder, or after d. Servers without IDLE are only waited for.
func (x *Conn) Wait(ctx context.Context, folder string, d time.Duration) error {
	if _, err := x.c.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		return err
	}
	select { // what the selection itself told is no news
	case <-x.more:
	default:
	}
	t := time.NewTimer(d)
	defer t.Stop()
	if x.c.Caps().Has(imap.CapIdle) {
		idle, err := x.c.Idle()
		if err != nil {
			return err
		}
		defer func() { _ = idle.Close(); _ = idle.Wait() }()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-x.c.Closed():
		return errors.New("the mail server hung up")
	case <-x.more:
	case <-t.C:
	}
	return nil
}

// Send hands a mail to the mailbox's server and lays a copy into the sent folder, if the server does not.
func (b *Box) Send(ctx context.Context, m Out) ([]byte, error) {
	if len(m.ReplyTo) == 0 && b.Answers != nil {
		m.ReplyTo = b.Answers(ctx)
	}
	raw, to, err := m.Build(b)
	if err != nil {
		return nil, err
	}
	d := net.Dialer{Timeout: 20 * time.Second}
	var nc net.Conn
	if b.SMTP.TLS == "tls" {
		nc, err = (&tls.Dialer{NetDialer: &d, Config: b.tls(b.SMTP.Host)}).DialContext(ctx, "tcp", b.SMTP.addr())
	} else {
		nc, err = d.DialContext(ctx, "tcp", b.SMTP.addr())
	}
	if err != nil {
		return nil, unreachable(b.SMTP.Host, err)
	}
	if at, ok := ctx.Deadline(); ok { // a server that falls silent. A page somebody closes stops no mail half way.
		defer time.AfterFunc(time.Until(at), func() { _ = nc.Close() }).Stop()
	}
	var c *smtp.Client
	if b.SMTP.TLS != "starttls" {
		c = smtp.NewClient(nc)
	} else if c, err = smtp.NewClientStartTLS(nc, b.tls(b.SMTP.Host)); err != nil {
		return nil, unreachable(b.SMTP.Host, err)
	}
	defer c.Close()
	if ok, _ := c.Extension("AUTH"); ok && b.User != "" {
		s, err := b.sasl(ctx, b.SMTP.Host, b.SMTP.Port)
		if err != nil {
			return nil, err
		}
		if b.Token == nil && !c.SupportsAuth(sasl.Plain) && c.SupportsAuth(sasl.Login) {
			s = sasl.NewLoginClient(b.User, b.Password)
		}
		if err := c.Auth(s); err != nil {
			return nil, b.refused(err)
		}
	}
	if err := c.SendMail(b.Address, to, bytes.NewReader(raw)); err != nil {
		return nil, b.unsent(err)
	}
	_ = c.Quit()
	return raw, nil
}

// File lays a copy of a sent mail into the mailbox's sent folder, unless it is there by itself.
func (b *Box) File(ctx context.Context, raw []byte, id string) error {
	if b.IMAP.Host == "" {
		return nil
	}
	x, err := b.Open(ctx)
	if err != nil {
		return err
	}
	defer x.Close()
	fs, err := x.Folders()
	if err != nil {
		return err
	}
	sent := Role(fs, "sent")
	if sent == "" {
		return nil
	}
	if _, err := x.c.Select(sent, &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		return err
	}
	r, err := x.c.UIDSearch(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: id}}}, nil).Wait()
	if err == nil && len(r.AllUIDs()) > 0 {
		return nil
	}
	return x.Put(sent, raw)
}

// Find works out a mailbox's servers from its address: the domain's own
// records (RFC 6186), its autoconfig, then the usual names, each tried.
func Find(ctx context.Context, address string) (in, out Server, err error) {
	at := strings.LastIndex(address, "@")
	if at < 1 {
		return in, out, fault.Bad("Das ist keine Mailadresse. | | Schreib sie ganz, zum Beispiel anna@firma.de.", "This is not a mail address. | | Write it in full, such as anna@company.com.")
	}
	domain := strings.ToLower(address[at+1:])
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	srv := func(service string) (string, int) {
		_, rs, err := net.DefaultResolver.LookupSRV(ctx, service, "tcp", domain)
		if err != nil || len(rs) == 0 || rs[0].Target == "." {
			return "", 0
		}
		return strings.TrimSuffix(rs[0].Target, "."), int(rs[0].Port)
	}
	if h, p := srv("imaps"); h != "" {
		in = Server{h, p, "tls"}
	}
	if h, p := srv("submissions"); h != "" {
		out = Server{h, p, "tls"}
	} else if h, p := srv("submission"); h != "" {
		out = Server{h, p, "starttls"}
	}
	if in.Host != "" && out.Host != "" {
		return in, out, nil
	}
	if a, b, ok := autoconfig(ctx, "https://autoconfig."+domain+"/mail/config-v1.1.xml?emailaddress="+address); ok {
		if strings.HasSuffix(strings.ToLower(a.Host), ".office365.com") {
			return in, out, noPasswords(domain)
		}
		return a, b, nil
	}
	hosts := []string{domain, "mail." + domain, "imap." + domain}
	if mx, err := net.DefaultResolver.LookupMX(ctx, domain); err == nil && len(mx) > 0 {
		h := strings.ToLower(strings.TrimSuffix(mx[0].Host, "."))
		// The big hosts take mail for a domain under one name and hand it out under another.
		for suffix, own := range map[string]string{".google.com": "gmail.com", ".googlemail.com": "gmail.com", ".outlook.com": "", ".icloud.com": "mail.me.com"} {
			if strings.HasSuffix(h, suffix) {
				if own == "mail.me.com" {
					return Server{"imap.mail.me.com", 993, "tls"}, Server{"smtp.mail.me.com", 587, "starttls"}, nil
				}
				if own == "" {
					return in, out, noPasswords(domain)
				}
				return Server{"imap." + own, 993, "tls"}, Server{"smtp." + own, 465, "tls"}, nil
			}
		}
		if p := strings.SplitN(h, ".", 2); len(p) == 2 {
			hosts = append(hosts, h, "imap."+p[1], "mail."+p[1])
			if a, b, ok := autoconfig(ctx, "https://autoconfig."+p[1]+"/mail/config-v1.1.xml?emailaddress="+address); ok {
				return a, b, nil
			}
		}
	}
	try := func(names []string, port int) string {
		for _, h := range names {
			d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 3 * time.Second}, Config: &tls.Config{ServerName: h}}
			if c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(h, strconv.Itoa(port))); err == nil {
				c.Close()
				return h
			}
		}
		return ""
	}
	if in.Host == "" {
		if h := try(hosts, 993); h != "" {
			in = Server{h, 993, "tls"}
		}
	}
	if in.Host != "" && out.Host == "" {
		if h := try([]string{in.Host, strings.Replace(in.Host, "imap.", "smtp.", 1), "smtp." + domain}, 465); h != "" {
			out = Server{h, 465, "tls"}
		} else {
			out = Server{strings.Replace(in.Host, "imap.", "smtp.", 1), 587, "starttls"}
		}
	}
	if in.Host == "" {
		return in, out, fault.New(404, "mailbox-unknown",
			"Ich finde den Mailserver von "+domain+" nicht von selbst. | Der Anbieter nennt ihn nirgends. | Sag mir die Adressen für IMAP und SMTP, sie stehen in der Hilfe des Anbieters.",
			"I cannot find the mail server of "+domain+" by myself. | The provider does not name it anywhere. | Tell me the addresses for IMAP and SMTP; the provider's help has them.")
	}
	return in, out, nil
}

// Named fills in what somebody left out who only knows the names of the servers, or wrote one with its
// port. A password never crosses the internet in the open: what is not encrypted from the first byte
// changes over before anyone signs in.
func Named(ctx context.Context, in, out Server) (Server, Server) {
	for _, s := range []*Server{&in, &out} {
		s.Host = strings.TrimSpace(s.Host)
		if h, p, err := net.SplitHostPort(s.Host); err == nil {
			s.Host = h
			s.Port, _ = strconv.Atoi(p)
		}
	}
	in.Port = cmp.Or(in.Port, 993)
	if out.Port == 0 {
		out.Port = 587
		d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: &tls.Config{ServerName: out.Host}}
		if c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(out.Host, "465")); err == nil {
			c.Close()
			out.Port = 465
		}
	}
	in.TLS, out.TLS = "tls", "tls"
	if in.Port == 143 {
		in.TLS = "starttls"
	}
	if out.Port == 587 || out.Port == 25 {
		out.TLS = "starttls"
	}
	return in, out
}

func autoconfig(ctx context.Context, url string) (in, out Server, ok bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return
	}
	res, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return
	}
	type server struct {
		Type   string `xml:"type,attr"`
		Host   string `xml:"hostname"`
		Port   int    `xml:"port"`
		Socket string `xml:"socketType"`
	}
	var c struct {
		In  []server `xml:"emailProvider>incomingServer"`
		Out []server `xml:"emailProvider>outgoingServer"`
	}
	if xml.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&c) != nil {
		return
	}
	pick := func(list []server, kind string) Server {
		for _, want := range []string{"SSL", "STARTTLS"} {
			for _, s := range list {
				if s.Type == kind && strings.EqualFold(s.Socket, want) && !strings.Contains(s.Host, "%") {
					return Server{s.Host, s.Port, map[string]string{"SSL": "tls", "STARTTLS": "starttls"}[want]}
				}
			}
		}
		return Server{}
	}
	in, out = pick(c.In, "imap"), pick(c.Out, "smtp")
	return in, out, in.Host != "" && out.Host != ""
}

// Check signs in to both ends, to tell at once whether a mailbox works.
func (b *Box) Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	x, err := b.Open(ctx)
	if err != nil {
		return err
	}
	x.Close()
	if b.SMTP.Host == "" {
		return nil
	}
	c, err := net.DialTimeout("tcp", b.SMTP.addr(), 15*time.Second)
	if err != nil {
		return unreachable(b.SMTP.Host, fmt.Errorf("sending: %w", err))
	}
	return c.Close()
}
