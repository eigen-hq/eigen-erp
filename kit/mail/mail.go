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
	"net/url"
	"slices"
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
	"github.com/eigen-hq/eigen-kit/internal/public"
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
	// Inside says that the cell named the servers. Those that a person names have to be on the internet.
	Inside bool `json:"-"`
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
		"In die Postfächer von "+domain+" komme ich mit einem Passwort nicht hinein. | Sie liegen bei Microsoft, und Microsoft lässt andere Programme mit Passwort nicht mehr zu, auch nicht mit einem App-Passwort. | Eure Zelle kann die Postfächer zu sich holen, mit allen Mails: In der Console unter „Bring deine Firma hierher“. Danach verbindest du sie hier mit einem Klick.",
		"A password does not get me into the mailboxes of "+domain+". | They are at Microsoft, and Microsoft no longer lets other programs in with a password, an app password included. | Your cell can bring the mailboxes over, with all their mail: in the console under \"Bring your company here\". After that you connect them here with one click.")
}

// Microsoft is how the servers there end that take a company's mail, and the one Outlook finds its settings at.
var Microsoft = []string{".outlook.com", ".mx.microsoft", ".office.com"}

// Under says whether a server's name ends in one of these.
func Under(host string, ends []string) bool {
	return slices.ContainsFunc(ends, func(end string) bool { return strings.HasSuffix(host, end) })
}

// Hosts are the servers that take a domain's mail, the first choice first. Behind a filter another
// company's name stands there: then where Outlook looks for its settings, which comes last, shows whose
// the mailboxes are.
func Hosts(ctx context.Context, domain string) []string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var out []string
	mx, _ := net.DefaultResolver.LookupMX(ctx, domain)
	for _, m := range mx {
		out = append(out, m.Host)
	}
	if h, err := net.DefaultResolver.LookupCNAME(ctx, "autodiscover."+domain); err == nil {
		out = append(out, h)
	}
	for i, h := range out {
		out[i] = strings.ToLower(strings.TrimSuffix(h, "."))
	}
	return out
}

func unreachable(host string, err error) *fault.Fault {
	if errors.Is(err, public.ErrInside) {
		return fault.New(400, "mailbox-inside",
			"Zu "+host+" komme ich nicht. | Der Name führt in ein internes Netz, und von hier erreiche ich nur Mailserver im Internet. | Trag die Adresse ein, unter der er von außen zu erreichen ist.",
			"I cannot get to "+host+". | The name leads into an internal network, and from here I only reach mail servers on the internet. | Enter the address it has from outside.")
	}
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

// dialer connects to one of the mailbox's servers. "none" is for a server inside the cell, see Check.
func (b *Box) dialer(s Server, wait time.Duration) *net.Dialer {
	if b.Inside || b.Config != nil || s.TLS == "none" {
		return &net.Dialer{Timeout: wait}
	}
	return public.Dialer(wait, nil)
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
	d := b.dialer(b.IMAP, 20*time.Second)
	var err error
	switch b.IMAP.TLS {
	case "tls":
		var nc net.Conn
		if nc, err = (&tls.Dialer{NetDialer: d, Config: o.TLSConfig}).DialContext(ctx, "tcp", b.IMAP.addr()); err == nil {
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
	// Size of the whole mail, as the server says.
	Size int64
	// Cut says that more came than an app can hold: Body is its beginning, mostly without the files.
	Cut bool
}

// What is in memory at once. A mailbox is full of what strangers send, and an app has a few hundred megabytes.
const (
	maxHead   = 64 << 10 // of one mail's head
	maxHeads  = 32 << 20 // of the heads of one look
	maxMail   = 40 << 20 // of one mail; the big providers take 25 to 35
	maxRead   = 48 << 20 // of the mails of one Read
	maxBatch  = 16 << 20 // of the mails asked for in one go
	beginning = 1 << 20  // of a mail that is too large
)

// Since fetches the headers of what came to a folder after place, or since a day when the folder was never read
// (or numbered anew), oldest first. Where that is very much, it is the first part, and place leads to the rest.
func (x *Conn) Since(folder string, at Place, day time.Time) ([]Raw, Place, error) {
	s, err := x.c.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return nil, at, err
	}
	now := Place{Valid: s.UIDValidity, Next: uint32(s.UIDNext)}
	want := &imap.SearchCriteria{Since: day}
	known := at.Valid == s.UIDValidity && at.Next > 0
	if known {
		if now.Next != 0 && now.Next <= at.Next {
			return nil, now, nil
		}
		var set imap.UIDSet
		set.AddRange(imap.UID(at.Next), 0)
		want = &imap.SearchCriteria{UID: []imap.UIDSet{set}}
	}
	uids, err := x.search(want)
	if err != nil {
		return nil, at, err
	}
	if known { // "n:*" names the last mail even below n
		uids = slices.DeleteFunc(uids, func(u imap.UID) bool { return uint32(u) < at.Next })
	}
	var out []Raw
	for size := 0; len(uids) > 0 && size < maxHeads; {
		n := min(200, len(uids))
		list, err := x.fetch(uids[:n], &imap.FetchItemBodySection{Specifier: imap.PartSpecifierHeader, Peek: true}, maxHead)
		if err != nil {
			return out, at, err
		}
		for i, r := range list {
			if r.Cut { // a head that ends in the middle would be none
				list[i].Body, list[i].Cut = append(r.Body[:bytes.LastIndexByte(r.Body, '\n')+1], "\r\n"...), false
			}
			size += len(r.Body)
			now.Next = max(now.Next, r.UID+1)
		}
		out, uids = append(out, list...), uids[n:]
	}
	if len(uids) > 0 {
		now.Next = uint32(uids[0])
	}
	return out, now, nil
}

// search asks which mails there are, lowest number first.
func (x *Conn) search(want *imap.SearchCriteria) ([]imap.UID, error) {
	r, err := x.c.UIDSearch(want, nil).Wait()
	if err != nil {
		return nil, err
	}
	set, _ := r.All.(imap.UIDSet)
	n := uint64(0)
	for _, g := range set { // two numbers can stand for four billion mails that are not there
		if n += uint64(g.Stop) - uint64(g.Start) + 1; g.Start == 0 || g.Stop < g.Start || n > 5_000_000 {
			return nil, errors.New("the mail server names mails that no mailbox holds")
		}
	}
	uids := r.AllUIDs()
	slices.Sort(uids)
	return uids, nil
}

// Read fetches whole mails of the folder Since opened last. All of them are in memory then, so where together
// they are too large, the later ones come cut. For many mails there is Each.
func (x *Conn) Read(uids []uint32) ([]Raw, error) {
	var out []Raw
	room := int64(maxRead)
	err := x.each(uids, func() int64 { return min(room, maxMail) }, func(r Raw) error {
		out, room = append(out, r), room-int64(len(r.Body))
		return nil
	})
	slices.SortFunc(out, func(a, b Raw) int { return cmp.Compare(a.UID, b.UID) })
	return out, err
}

// Each fetches whole mails of the folder Since opened last and hands them on one by one, so that only a few
// are in memory at once. An error of do ends it and comes back as it is.
func (x *Conn) Each(uids []uint32, do func(Raw) error) error {
	return x.each(uids, func() int64 { return maxMail }, do)
}

// each hands on mails up to a size, and only the beginning of larger ones.
func (x *Conn) each(uids []uint32, most func() int64, do func(Raw) error) error {
	whole := &imap.FetchItemBodySection{Peek: true}
	for some := range slices.Chunk(uids, 500) {
		var ask []imap.UID
		for _, u := range some {
			ask = append(ask, imap.UID(u))
		}
		sizes, err := x.fetch(ask, nil, 0)
		if err != nil {
			return err
		}
		for len(sizes) > 0 {
			section, n, sum := whole, 0, int64(0)
			most := most()
			for n < min(20, len(sizes)) && sizes[n].Size <= most && (n == 0 || sum+sizes[n].Size <= min(most, maxBatch)) {
				sum += sizes[n].Size
				n++
			}
			if n == 0 {
				section, n, most = &imap.FetchItemBodySection{Peek: true, Partial: &imap.SectionPartial{Size: beginning}}, 1, beginning
			}
			ask = ask[:0]
			for _, r := range sizes[:n] {
				ask = append(ask, imap.UID(r.UID))
			}
			got, err := x.fetch(ask, section, most)
			if err != nil {
				return err
			}
			for _, r := range got {
				r.Cut = r.Cut || section != whole
				if err := do(r); err != nil {
					return err
				}
			}
			sizes = sizes[n:]
		}
	}
	return nil
}

// fetch gets one section of some mails, up to so many bytes of each, whatever the server says and sends.
// Without a section it only says how large they are.
func (x *Conn) fetch(uids []imap.UID, section *imap.FetchItemBodySection, most int64) (out []Raw, err error) {
	if len(uids) == 0 {
		return nil, nil
	}
	o := &imap.FetchOptions{UID: true, Flags: true, InternalDate: true, RFC822Size: true}
	if section != nil {
		o.BodySection = []*imap.FetchItemBodySection{section}
	}
	c := x.c.Fetch(imap.UIDSetNum(uids...), o)
	for m := c.Next(); m != nil && len(out) < 2*len(uids); m = c.Next() {
		var r Raw
		for d := m.Next(); d != nil; d = m.Next() {
			switch d := d.(type) {
			case imapclient.FetchItemDataUID:
				r.UID = uint32(d.UID)
			case imapclient.FetchItemDataInternalDate:
				r.At = d.Time
			case imapclient.FetchItemDataRFC822Size:
				r.Size = d.Size
			case imapclient.FetchItemDataFlags:
				r.Seen = slices.Contains(d.Flags, imap.FlagSeen)
			case imapclient.FetchItemDataBodySection:
				if d.Literal == nil || r.Body != nil {
					continue
				}
				var b bytes.Buffer
				b.Grow(int(min(max(d.Literal.Size(), 0), most)) + bytes.MinRead)
				if _, e := b.ReadFrom(io.LimitReader(d.Literal, most)); e != nil {
					err = cmp.Or(err, e)
				}
				r.Body, r.Cut = b.Bytes(), d.Literal.Size() > most
			}
		}
		out = append(out, r)
	}
	if e := c.Close(); e != nil {
		err = e
	}
	slices.SortFunc(out, func(a, b Raw) int { return cmp.Compare(a.UID, b.UID) })
	return out, err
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
	d := b.dialer(b.SMTP, 20*time.Second)
	var nc net.Conn
	if b.SMTP.TLS == "tls" {
		nc, err = (&tls.Dialer{NetDialer: d, Config: b.tls(b.SMTP.Host)}).DialContext(ctx, "tcp", b.SMTP.addr())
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
	if there, err := x.search(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: id}}}); err == nil && len(there) > 0 {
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
	if a, b, ok := autoconfig(ctx, "https://autoconfig."+domain+"/mail/config-v1.1.xml?emailaddress="+url.QueryEscape(address)); ok {
		if strings.HasSuffix(strings.ToLower(a.Host), ".office365.com") {
			return in, out, noPasswords(domain)
		}
		return a, b, nil
	}
	hosts := []string{domain, "mail." + domain, "imap." + domain}
	takes := Hosts(ctx, domain)
	// The big hosts take mail for a domain under one name and hand it out under another.
	switch at := func(ends ...string) bool {
		return slices.ContainsFunc(takes, func(h string) bool { return Under(h, ends) })
	}; {
	case at(".google.com", ".googlemail.com"):
		return Server{"imap.gmail.com", 993, "tls"}, Server{"smtp.gmail.com", 465, "tls"}, nil
	case at(".icloud.com"):
		return Server{"imap.mail.me.com", 993, "tls"}, Server{"smtp.mail.me.com", 587, "starttls"}, nil
	case at(Microsoft...):
		return in, out, noPasswords(domain)
	}
	if len(takes) > 0 {
		h := takes[0]
		if p := strings.SplitN(h, ".", 2); len(p) == 2 {
			hosts = append(hosts, h, "imap."+p[1], "mail."+p[1])
			if a, b, ok := autoconfig(ctx, "https://autoconfig."+p[1]+"/mail/config-v1.1.xml?emailaddress="+url.QueryEscape(address)); ok {
				return a, b, nil
			}
		}
	}
	try := func(names []string, port int) string {
		for _, h := range names {
			d := tls.Dialer{NetDialer: public.Dialer(3*time.Second, nil), Config: &tls.Config{ServerName: h}}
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
		d := tls.Dialer{NetDialer: public.Dialer(5*time.Second, nil), Config: &tls.Config{ServerName: out.Host}}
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

// web asks what a domain says about its mail, over the internet and encrypted all the way: a password goes where that says.
var web = &http.Client{
	Timeout:   5 * time.Second,
	Transport: &http.Transport{DialContext: public.Dialer(5*time.Second, nil).DialContext, DisableKeepAlives: true},
	CheckRedirect: func(q *http.Request, via []*http.Request) error {
		if len(via) > 3 || q.URL.Scheme != "https" {
			return errors.New("not over there")
		}
		return nil
	},
}

func autoconfig(ctx context.Context, address string) (in, out Server, ok bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return
	}
	res, err := web.Do(req)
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

// Check signs in to both ends, to tell at once whether a mailbox works. Where somebody named a server and
// not how it is encrypted, or that it is not, its port says how: see Named.
func (b *Box) Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	open := func(s Server) bool { return s.Host != "" && s.TLS != "tls" && s.TLS != "starttls" }
	if !b.Inside && b.Config == nil && (open(b.IMAP) || open(b.SMTP)) {
		b.IMAP, b.SMTP = Named(ctx, b.IMAP, b.SMTP)
	}
	x, err := b.Open(ctx)
	if err != nil {
		return err
	}
	x.Close()
	if b.SMTP.Host == "" {
		return nil
	}
	c, err := b.dialer(b.SMTP, 15*time.Second).DialContext(ctx, "tcp", b.SMTP.addr())
	if err != nil {
		return unreachable(b.SMTP.Host, fmt.Errorf("sending: %w", err))
	}
	return c.Close()
}
