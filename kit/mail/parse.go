package mail

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	ics "github.com/arran4/golang-ical"
	"github.com/emersion/go-message"
	_ "github.com/emersion/go-message/charset" // mails come in every charset
	gomail "github.com/emersion/go-message/mail"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/eigen-hq/eigen-kit/ical"
)

// Who is a name and an address.
type Who struct {
	Name    string `json:"name,omitempty"`
	Address string `json:"address"`
}

// Attachment is a file in a mail.
type Attachment struct {
	Name string `json:"name"`
	Mime string `json:"mime"`
	Data []byte `json:"-"`
}

// Invite is a meeting a mail brings.
type Invite struct {
	UID      string    `json:"uid"`
	Method   string    `json:"method"` // REQUEST, CANCEL, REPLY
	Title    string    `json:"title"`
	Place    string    `json:"place,omitempty"`
	About    string    `json:"about,omitempty"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	Organize Who       `json:"organizer"`
	Guests   []Who     `json:"guests"`
}

// Mail is a mail taken apart.
type Mail struct {
	ID         string   `json:"id"`
	InReplyTo  []string `json:"inReplyTo,omitempty"`
	References []string `json:"references,omitempty"`
	From       Who      `json:"from"`
	To         []Who    `json:"to"`
	Cc         []Who    `json:"cc,omitempty"`
	// ReplyTo is where an answer goes, when not to From: to whoever filled in the form a website sends.
	ReplyTo []Who     `json:"replyTo,omitempty"`
	At      time.Time `json:"at"`
	Subject string    `json:"subject"`
	// Text is what the sender wrote this time: without the quote and the signature below.
	Text      string       `json:"text"`
	Signature string       `json:"signature,omitempty"`
	Quote     string       `json:"quote,omitempty"`
	Files     []Attachment `json:"files,omitempty"`
	Invites   []Invite     `json:"invites,omitempty"`
	// Bulk says why no person wrote this to someone; empty: a person did.
	Bulk string `json:"bulk,omitempty"`
	// Returned: this is no letter but a report that a mail of ours did not arrive. Known by the head
	// alone; what it is about comes with the whole mail.
	Returned *Returned `json:"returned,omitempty"`
	// Forged: the server that took it in found that it does not come from the address it names (DMARC). Not
	// every server looks, so false proves nothing.
	Forged bool `json:"forged,omitempty"`
	// Header is every header as it came, by its name in lower case.
	Header map[string][]string `json:"-"`
}

// Thread is the id of the first mail of the conversation, as far as this one knows.
func (m Mail) Thread() string {
	if len(m.References) > 0 {
		return m.References[0]
	}
	if len(m.InReplyTo) > 0 {
		return m.InReplyTo[0]
	}
	return m.ID
}

// What is taken from one mail. Letters stay far below all of it. What does not was made to fill the memory, or
// to keep whoever reads it busy.
const (
	maxPart  = 30 << 20  // bytes of a file
	maxText  = 1 << 20   // bytes of what somebody wrote, and of a calendar
	maxPage  = 10 << 20  // bytes of the same as a page, which may hold pictures
	maxBack  = 256 << 10 // bytes of a report that a mail did not arrive
	maxParts = 500
	maxDeep  = 20  // parts in parts
	maxFiles = 200 // and meetings
	maxWho   = 200 // on To, and as many on Cc
	maxIDs   = 50
	maxLine  = 998 // a line of a mail (RFC 5322)
)

// short is the beginning of a text, up to so many bytes and never half a letter.
func short[T string | []byte](s T, most int) T {
	if len(s) <= most {
		return s
	}
	for most = max(most, 0); most > 0 && !utf8.RuneStart(s[most]); most-- {
	}
	return s[:most]
}

// line is a name or a subject the way it is shown: on one line, and without the signs that turn the direction
// of reading, which make a program look like a PDF.
func line(s string, most int) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			return ' '
		case unicode.IsControl(r), r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069:
			return -1
		}
		return r
	}, short(s, most))
}

func whos(h *gomail.Header, key string) []Who {
	list, err := h.AddressList(key)
	if err != nil || list == nil {
		return []Who{}
	}
	out := []Who{}
	for _, a := range list[:min(len(list), maxWho)] {
		out = append(out, Who{Name: strings.Trim(strings.TrimSpace(line(a.Name, 200)), `'"`), Address: strings.ToLower(strings.TrimSpace(line(a.Address, maxLine)))})
	}
	return out
}

// ids are the mails this one names, the first and the last ones where there are very many.
func ids(h *gomail.Header, key string) []string {
	list, _ := h.MsgIDList(key)
	list = slices.DeleteFunc(list, func(id string) bool { return len(id) > maxLine })
	if len(list) > maxIDs {
		list = append(list[:1], list[len(list)-maxIDs+1:]...)
	}
	return list
}

var errEnough = errors.New("more than a letter has")

// Parse takes a mail apart. Headers alone are fine too.
func Parse(raw []byte) (Mail, error) {
	e, err := message.Read(bytes.NewReader(raw))
	if e == nil {
		return Mail{}, err
	}
	h := gomail.Header{Header: e.Header}
	m := Mail{Header: map[string][]string{}}
	for f := h.Fields(); f.Next(); {
		k := strings.ToLower(f.Key())
		m.Header[k] = append(m.Header[k], f.Value())
	}
	m.ID, _ = h.MessageID()
	m.ID = short(m.ID, maxLine)
	m.InReplyTo, m.References = ids(&h, "In-Reply-To"), ids(&h, "References")
	m.Subject, _ = h.Subject()
	m.Subject = line(m.Subject, maxLine)
	m.At, _ = h.Date()
	m.To, m.Cc = whos(&h, "To"), whos(&h, "Cc")
	if to := whos(&h, "Reply-To"); len(to) > 0 {
		m.ReplyTo = to
	}
	if from := whos(&h, "From"); len(from) > 0 {
		m.From = from[0]
	}
	// Each server puts its own finding on top. What stands below, anyone can write.
	if found := m.Header["authentication-results"]; len(found) > 0 {
		m.Forged = forged.MatchString(found[0])
	}
	if m.report() {
		m.Returned = &Returned{IDs: []string{}, To: []string{}}
	}
	var b body
	_ = b.walk(&m, e, 0) // half a mail is still worth reading
	text := strings.ReplaceAll(together(b.plain.String(), Plain(b.page.String())), "\r\n", "\n")
	if m.Returned != nil {
		m.Returned.words(short(text, maxBack))
	}
	if forward.MatchString(m.Subject) {
		m.Text = strings.TrimSpace(text) // what it brings along is new to who reads it
	} else {
		m.Text, m.Quote = SplitQuote(text)
		if b := Between(m.Quote); b != "" && !strings.Contains(m.Text, b) {
			m.Text += "\n\n" + b
		}
	}
	m.Text, m.Signature = SplitSignature(m.Text)
	m.Bulk = m.bulk()
	return m, nil
}

var forged = regexp.MustCompile(`(?i)\bdmarc\s*=\s*fail\b`)

// body is what a mail says, as text and as a page: most say it twice.
type body struct {
	plain, page strings.Builder
	parts       int
}

func (b *body) walk(m *Mail, e *message.Entity, deep int) error {
	if b.parts++; b.parts > maxParts || deep > maxDeep {
		return errEnough
	}
	several := e.MultipartReader()
	if several == nil {
		return b.take(m, e)
	}
	for {
		p, err := several.NextPart()
		if p == nil { // the end; with a part, an error only says that its letters are of a kind nobody knows
			return err
		}
		if err := b.walk(m, p, deep+1); err != nil && err != io.EOF {
			return err
		}
	}
}

func (b *body) take(m *Mail, e *message.Entity) error {
	kind, params, _ := e.Header.ContentType()
	how, _, _ := e.Header.ContentDisposition()
	name, attached := params["name"], how != "inline" && (how == "attachment" || !strings.HasPrefix(kind, "text/"))
	if attached {
		name, _ = (&gomail.AttachmentHeader{Header: e.Header}).Filename()
	}
	data, broken := io.ReadAll(io.LimitReader(e.Body, maxPart))
	if broken != nil && (attached || kind != "text/plain" && kind != "text/html") { // half a text says something, half a file nothing
		return broken
	}
	meetings := func(method string) {
		if len(data) <= maxText {
			m.Invites = append(m.Invites, Calendar(data, method)...)
			m.Invites = m.Invites[:min(len(m.Invites), maxFiles)]
		}
	}
	switch {
	case m.Returned != nil && kind == "message/delivery-status":
		m.Returned.status(short(data, maxBack))
	case m.Returned != nil && (kind == "message/rfc822" || kind == "text/rfc822-headers"):
		m.Returned.about(short(data, maxBack))
	case kind == "text/calendar":
		meetings(params["method"])
	case !attached && (kind == "text/plain" || kind == ""):
		b.plain.Write(short(data, maxText-b.plain.Len()))
		b.plain.WriteString("\n")
	case !attached && kind == "text/html":
		b.page.Write(short(data, maxPage-b.page.Len()))
	default:
		if name == "" {
			ext, _ := mime.ExtensionsByType(kind)
			name = "attachment"
			if len(ext) > 0 {
				name += ext[0]
			}
		}
		if strings.HasSuffix(strings.ToLower(name), ".ics") && len(m.Invites) == 0 {
			meetings("")
			return nil
		}
		if len(m.Files) == maxFiles {
			return errEnough
		}
		m.Files = append(m.Files, Attachment{Name: line(name, 200), Mime: kind, Data: data})
	}
	return broken
}

// together is what a mail says that came as text and as a page. Mostly both say the same, and the text is
// enough. Some programs write "please see the page" into the text, and somebody who hides something writes it
// where only one of the two is read. So where the page says more it counts, after what only the text says.
func together(plain, page string) string {
	switch {
	case strings.TrimSpace(plain) == "":
		return page
	case len(more(page, plain)) == 0:
		return plain
	}
	return strings.TrimSpace(strings.Join(append(more(plain, page), "", page), "\n"))
}

var link = regexp.MustCompile(`(https?:|mailto:|cid:|tel:)[^\s<>")\]]+`)

// more are the lines of a text with a word that the other one does not have. Links do not count: a text names
// them, a page leads to them.
func more(text, than string) (out []string) {
	words := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(link.ReplaceAllString(s, " ")), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	}
	has := map[string]bool{}
	for _, w := range words(than) {
		has[w] = true
	}
	for l := range strings.SplitSeq(text, "\n") {
		if slices.ContainsFunc(words(l), func(w string) bool { return !has[w] }) {
			out = append(out, strings.TrimSpace(l))
		}
	}
	return out
}

var machine = regexp.MustCompile(`(?i)^(no-?reply|do-?not-?reply|noreply.*|mailer-daemon|postmaster|bounces?|notifications?|newsletter|news|updates?|alerts?|mailer|automated|system)([-+._].*)?@|@(bounces?|mailer|mailing|news|newsletter|notifications?)\.`)

func (m Mail) bulk() string {
	has := func(k string) string { return strings.ToLower(strings.TrimSpace(strings.Join(m.Header[k], " "))) }
	switch {
	case has("list-id") != "":
		return "a mailing list"
	case has("list-unsubscribe") != "":
		return "a newsletter"
	case has("auto-submitted") != "" && has("auto-submitted") != "no":
		return "sent by a machine"
	case has("precedence") == "bulk" || has("precedence") == "list" || has("precedence") == "junk":
		return "sent in bulk"
	case has("x-auto-response-suppress") != "" && machine.MatchString(m.From.Address):
		return "sent by a machine"
	case machine.MatchString(m.From.Address):
		return "from an address nobody reads"
	}
	return ""
}

var forward = regexp.MustCompile(`(?i)^\s*(wg|fw|fwd|weitergeleitet|tr)\s*:`)

var quoteHeads = []*regexp.Regexp{
	regexp.MustCompile(`(?im)^[ \t>]*(am|on|le|el|il|op|den|dne)\b[^\n]{4,200}(\n[^\n]{0,160})?\b(schrieb|wrote|a écrit|escribió|ha scritto|schreef|skrev|napsal)\b[^\n]*:\s*$`),
	regexp.MustCompile(`(?im)^[ \t]*-{2,}\s*(ursprüngliche nachricht|original message|original-nachricht|weitergeleitete nachricht|forwarded message|message d'origine)\s*-{2,}[ \t]*$`),
	regexp.MustCompile(`(?im)^[ \t]*(begin forwarded message|anfang der weitergeleiteten nachricht):[ \t]*$`),
	regexp.MustCompile(`(?im)^[ \t]*\*?(von|from|de)\s*:\*?[^\n]+\n[ \t]*\*?(gesendet|sent|date|datum|envoyé|an|to)\s*:\*?[^\n]+\n`),
	regexp.MustCompile(`(?m)^_{20,}[ \t]*$`),
}

// SplitQuote parts what was written from what it answers. A mail that is all quote stays whole.
func SplitQuote(text string) (own, quote string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	cut := len(text)
	for _, q := range quoteHeads {
		if at := q.FindStringIndex(text); at != nil && at[0] < cut {
			cut = at[0]
		}
	}
	// A block of quoted lines that ends the mail, without a head.
	lines := strings.SplitAfter(text[:cut], "\n")
	i := len(lines)
	for i > 0 && (strings.TrimSpace(lines[i-1]) == "" || strings.HasPrefix(strings.TrimSpace(lines[i-1]), ">")) {
		i--
	}
	if head := strings.Join(lines[:i], ""); strings.Contains(strings.Join(lines[i:], ""), ">") {
		cut = len(head)
	}
	if strings.TrimSpace(text[:cut]) == "" {
		return strings.TrimSpace(text), ""
	}
	return strings.TrimSpace(text[:cut]), strings.TrimSpace(text[cut:])
}

var (
	closing = regexp.MustCompile(`(?i)^(mit (freundlichen|besten|herzlichen|lieben|vielen) grüßen|(viele|beste|liebe|herzliche|schöne|freundliche|sonnige) grüße|(best|kind|warm|many) regards|regards|best wishes|(yours )?sincerely|lg|vg|mfg|bg|gruß|grüße|ciao|tschüss)\b.{0,30}$`)
	// Thanks may end a mail, and as well begin what matters. They end it only alone or with a name.
	thanks = regexp.MustCompile(`^(?i:best|cheers|(many )?thanks( a lot| again)?|thank you( very much)?|danke( dir| euch| ihnen| schön| vorab)?|(vielen|besten|herzlichen|lieben) dank( vorab)?|merci)([, ]+(?i:und|and) .{0,30}|[, ]+\p{Lu}[\p{L}.-]*( \p{Lu}[\p{L}.-]*)?)?$`)
	aName  = regexp.MustCompile(`^\p{Lu}[\p{L}.-]*([ -]\p{L}[\p{L}.-]*){0,3}$`)
	after  = regexp.MustCompile(`(?im)^\s*p\.?\s?s\.?\s*[:.]?\s+\S`)
)

// SplitSignature parts a mail's words from the signature that ends it. In doubt it cuts nothing.
func SplitSignature(text string) (own, signature string) {
	lines := strings.Split(text, "\n")
	cut := func(end, from int) (string, string) {
		own, sig := strings.TrimSpace(strings.Join(lines[:end], "\n")), strings.TrimSpace(strings.Join(lines[from:], "\n"))
		if own == "" || after.MatchString(sig) { // what somebody adds below their name still counts
			return strings.TrimSpace(text), ""
		}
		return own, sig
	}
	for i, l := range lines {
		if t := strings.TrimRight(l, " \t"); (t == "--" || t == "__") && i > 0 && len(lines)-i < 40 {
			return cut(i, i+1)
		}
	}
	for i := len(lines) - 1; i > 0 && len(lines)-i < 15; i-- {
		l := strings.Trim(strings.TrimSpace(lines[i]), ",.! ")
		if closing.MatchString(l) {
			return cut(i, i)
		}
		if thanks.MatchString(l) {
			next := ""
			for _, n := range lines[i+1:] {
				if next = strings.TrimSpace(n); next != "" {
					break
				}
			}
			if next == "" || aName.MatchString(next) {
				return cut(i, i)
			}
		}
	}
	return strings.TrimSpace(text), ""
}

var blank = regexp.MustCompile(`[ \t]*\n[ \t]*\n[ \t\n]*`)
var spaces = regexp.MustCompile(`[ \t\r\f\x{00a0}]+`)

// Plain is an HTML mail or page as plain text.
func Plain(source string) string {
	z := html.NewTokenizer(strings.NewReader(source))
	var out strings.Builder
	skip := 0
	quote := 0
	line := func() {
		out.WriteString("\n")
		out.WriteString(strings.Repeat("> ", min(quote, 9))) // nobody reads deeper, and each line would carry all of it
	}
	for {
		if out.Len() > maxText {
			return strings.TrimSpace(blank.ReplaceAllString(short(out.String(), maxText), "\n\n"))
		}
		switch z.Next() {
		case html.ErrorToken:
			return strings.TrimSpace(blank.ReplaceAllString(out.String(), "\n\n"))
		case html.TextToken:
			if skip == 0 {
				out.WriteString(spaces.ReplaceAllString(strings.ReplaceAll(string(z.Text()), "\n", " "), " "))
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := z.TagName()
			switch atom.Lookup(name) {
			case atom.Style, atom.Script, atom.Head, atom.Title, atom.Noscript, atom.Template:
				skip++
			case atom.Br, atom.Tr, atom.Div, atom.Li, atom.Section, atom.Article, atom.Dt, atom.Dd:
				line()
				if atom.Lookup(name) == atom.Li {
					out.WriteString("- ")
				}
			case atom.P, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Table, atom.Ul, atom.Ol, atom.Hr:
				line()
				line()
			case atom.Td, atom.Th:
				out.WriteString(" ")
			case atom.Blockquote:
				quote++
				line()
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			switch atom.Lookup(name) {
			case atom.Style, atom.Script, atom.Head, atom.Title, atom.Noscript, atom.Template:
				skip = max(0, skip-1)
			case atom.P, atom.Div, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
				line()
			case atom.Blockquote:
				quote = max(0, quote-1)
				line()
			}
		}
	}
}

// methodIn finds what a calendar file asks for. Its part of a mail has to say the same, or a calendar takes
// a cancellation for an invitation.
var methodIn = regexp.MustCompile(`(?m)^METHOD:([A-Z-]+)`)

// Calendar reads the meetings of an iCalendar file.
func Calendar(data []byte, method string) []Invite {
	c, err := ics.ParseCalendar(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	if method == "" {
		for _, p := range c.CalendarProperties {
			if strings.EqualFold(p.IANAToken, "METHOD") {
				method = p.Value
			}
		}
	}
	var out []Invite
	zones := ical.Zones(c, nil)
	for _, e := range c.Events() {
		if len(out) == maxFiles {
			break
		}
		i := Invite{UID: e.Id(), Method: strings.ToUpper(method)}
		text := func(p ics.ComponentProperty) string {
			if x := e.GetProperty(p); x != nil {
				return strings.TrimSpace(ics.FromText(x.Value))
			}
			return ""
		}
		i.Title, i.Place, i.About = text(ics.ComponentPropertySummary), text(ics.ComponentPropertyLocation), text(ics.ComponentPropertyDescription)
		if i.Start, err = e.GetStartAtWithOptions(zones...); err != nil {
			if i.Start, err = e.GetAllDayStartAtWithOptions(zones...); err != nil {
				continue
			}
		}
		if i.End, err = e.GetEndAtWithOptions(zones...); err != nil {
			i.End = i.Start.Add(time.Hour)
		}
		if x := e.GetProperty(ics.ComponentPropertyOrganizer); x != nil {
			i.Organize = Who{Address: address(x.Value)}
			if n := x.ICalParameters["CN"]; len(n) > 0 {
				i.Organize.Name = strings.Trim(n[0], `"`)
			}
		}
		i.Guests = []Who{}
		all := e.Attendees()
		for _, a := range all[:min(len(all), maxWho)] {
			w := Who{Address: address(a.Email())}
			if n := a.ICalParameters["CN"]; len(n) > 0 {
				w.Name = strings.Trim(n[0], `"`)
			}
			i.Guests = append(i.Guests, w)
		}
		if x := e.GetProperty(ics.ComponentPropertyStatus); x != nil && strings.EqualFold(x.Value, "CANCELLED") {
			i.Method = "CANCEL"
		}
		out = append(out, i)
	}
	return out
}

func address(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.TrimPrefix(s, "mailto:")
}

// Out is a mail to send.
type Out struct {
	ID         string // made when empty; without the angle brackets
	To, Cc     []Who
	Bcc        []Who
	ReplyTo    []Who // where answers go, when not to the sender
	Subject    string
	Text       string
	InReplyTo  string
	References []string
	Files      []Attachment
	// Unsubscribe says where one stops mails that go to many: links and addresses, https://… or mailto:….
	// Behind a link a POST with List-Unsubscribe=One-Click has to be enough.
	Unsubscribe []string
	// Auto marks a mail no person looked at, so no machine answers it.
	Auto bool
	// Calendar is an iCalendar file: an invitation, a change or a cancellation, by its METHOD.
	Calendar []byte
}

// NewID makes a Message-ID under the sender's domain.
func NewID(from string) string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b) + "@" + from[strings.LastIndex(from, "@")+1:]
}

// Build writes the mail out, and says who gets it.
func (m *Out) Build(b *Box) (raw []byte, to []string, err error) {
	if m.ID == "" {
		m.ID = NewID(b.Address)
	}
	var h gomail.Header
	h.SetDate(time.Now())
	h.SetSubject(m.Subject)
	list := func(ws []Who) (out []*gomail.Address) {
		for _, w := range ws {
			out = append(out, &gomail.Address{Name: w.Name, Address: w.Address})
			to = append(to, w.Address)
		}
		return out
	}
	h.SetAddressList("From", []*gomail.Address{{Name: b.Name, Address: b.Address}})
	h.SetAddressList("To", list(m.To))
	if len(m.Cc) > 0 {
		h.SetAddressList("Cc", list(m.Cc))
	}
	if len(m.ReplyTo) > 0 {
		var out []*gomail.Address
		for _, w := range m.ReplyTo {
			out = append(out, &gomail.Address{Name: w.Name, Address: w.Address})
		}
		h.SetAddressList("Reply-To", out)
	}
	list(m.Bcc)
	h.SetMessageID(m.ID)
	if m.InReplyTo != "" {
		h.SetMsgIDList("In-Reply-To", []string{m.InReplyTo})
		h.SetMsgIDList("References", append(append([]string{}, m.References...), m.InReplyTo))
	}
	if m.Auto {
		h.Set("Auto-Submitted", "auto-generated")
	}
	if len(m.Unsubscribe) > 0 { // RFC 2369 and RFC 8058
		h.Set("List-Unsubscribe", "<"+strings.Join(m.Unsubscribe, ">, <")+">")
		if slices.ContainsFunc(m.Unsubscribe, func(u string) bool { return strings.HasPrefix(u, "https://") }) {
			h.Set("List-Unsubscribe-Post", "List-Unsubscribe=One-Click")
		}
	}
	var buf bytes.Buffer
	text := map[string]string{"charset": "utf-8"}
	if len(m.Files) == 0 && m.Calendar == nil {
		h.SetContentType("text/plain", text)
		w, err := gomail.CreateSingleInlineWriter(&buf, h)
		if err != nil {
			return nil, nil, err
		}
		if _, err := io.WriteString(w, m.Text); err != nil {
			return nil, nil, err
		}
		err = w.Close()
		return buf.Bytes(), to, err
	}
	w, err := gomail.CreateWriter(&buf, h)
	if err != nil {
		return nil, nil, err
	}
	in, err := w.CreateInline()
	if err != nil {
		return nil, nil, err
	}
	part := func(kind string, params map[string]string, data []byte) error {
		var ph gomail.InlineHeader
		ph.SetContentType(kind, params)
		p, err := in.CreatePart(ph)
		if err != nil {
			return err
		}
		if _, err := p.Write(data); err != nil {
			return err
		}
		return p.Close()
	}
	if err := part("text/plain", text, []byte(m.Text)); err != nil {
		return nil, nil, err
	}
	if m.Calendar != nil {
		method := "REQUEST"
		if x := methodIn.FindSubmatch(m.Calendar); x != nil {
			method = string(x[1])
		}
		if err := part("text/calendar", map[string]string{"charset": "utf-8", "method": method}, m.Calendar); err != nil {
			return nil, nil, err
		}
	}
	if err := in.Close(); err != nil {
		return nil, nil, err
	}
	for _, f := range m.Files {
		var ah gomail.AttachmentHeader
		ah.SetContentType(f.Mime, nil)
		ah.SetFilename(f.Name)
		p, err := w.CreateAttachment(ah)
		if err != nil {
			return nil, nil, err
		}
		if _, err := p.Write(f.Data); err != nil {
			return nil, nil, err
		}
		if err := p.Close(); err != nil {
			return nil, nil, err
		}
	}
	err = w.Close() // before the bytes are taken: it writes the last line
	return buf.Bytes(), to, err
}
