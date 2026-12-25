package mail

import (
	"bufio"
	"bytes"
	"io"
	"mime"
	"regexp"
	"slices"
	"strings"

	"github.com/emersion/go-message/textproto"
)

// Returned is what a mail server reports about a mail of ours it could not deliver (RFC 3464).
type Returned struct {
	// IDs are the message ids of the mail it is about.
	IDs []string `json:"ids"`
	// To are the addresses it did not reach. None: it is only late, and the server goes on trying.
	To []string `json:"to"`
	// Why is gone (there is no such address), full (the mailbox is full) or refused.
	Why string `json:"why"`
	// Raw is what the other server said, for whoever looks closer.
	Raw string `json:"raw,omitempty"`
}

// report says whether a mail is such a report, by its head alone.
func (m Mail) report() bool {
	kind, p, _ := mime.ParseMediaType(strings.Join(m.Header["content-type"], ""))
	return kind == "multipart/report" && strings.EqualFold(p["report-type"], "delivery-status")
}

// head reads headers as far as they go: what comes back may be cut anywhere.
func head(raw []byte) textproto.Header {
	h, _ := textproto.ReadHeader(bufio.NewReader(io.MultiReader(bytes.NewReader(raw), strings.NewReader("\r\n\r\n"))))
	return h
}

var (
	paragraph = regexp.MustCompile(`\r?\n[ \t]*\r?\n`)
	// 5.1.x says the address is wrong, 5.1.7 and 5.1.8 speak of the sender's.
	noAddress = regexp.MustCompile(`^5\.(1\.(0|1|2|3|6|10)|4\.4)$`)
	noSuch    = regexp.MustCompile(`(?i)(user|recipient|mailbox|address|account)[^.;]{0,40}(unknown|not found|does(n't| not) exist|no longer|disabled|rejected: undeliverable)|(no such|unknown) (user|recipient|mailbox|address|domain)|empfänger unbekannt`)
)

// status reads the part that says what became of each address.
func (r *Returned) status(raw []byte) {
	for _, part := range paragraph.Split(string(raw), -1) {
		h := head([]byte(strings.TrimSpace(part)))
		if !strings.EqualFold(strings.TrimSpace(h.Get("Action")), "failed") {
			continue
		}
		_, to, _ := strings.Cut(first(h.Get("Original-Recipient"), h.Get("Final-Recipient")), ";")
		if to = strings.ToLower(strings.Trim(strings.TrimSpace(to), "<>")); to != "" && !slices.Contains(r.To, to) && len(r.To) < maxWho {
			r.To = append(r.To, to)
		}
		code, _, _ := strings.Cut(strings.TrimSpace(h.Get("Status")), " ")
		_, said, _ := strings.Cut(h.Get("Diagnostic-Code"), ";")
		why := "refused"
		switch {
		case noAddress.MatchString(code), noSuch.MatchString(said):
			why = "gone"
		case code == "5.2.2" || code == "4.2.2":
			why = "full"
		}
		if r.Why == "" || why == "gone" {
			r.Why, r.Raw = why, strings.TrimSpace(code+" "+strings.TrimSpace(said))
		}
	}
}

// A domain without a mail server is the commonest slip of all.
var noHost = regexp.MustCompile(`(?i)\bno mx\b|nxdomain|(domain|host)( name)? (was )?(not found|unknown|does(n't| not) exist)|(no such|unknown) (domain|host)`)

// words reads the reason from the part for people. Some servers, Stalwart among them, put a bare 5.0.0
// into the part for machines and say only here that there is no such domain.
func (r *Returned) words(text string) {
	if r.Why != "refused" {
		return
	}
	for _, l := range strings.Split(text, "\n") {
		for _, to := range r.To {
			if !strings.Contains(strings.ToLower(l), to) {
				continue
			}
			if !strings.Contains(r.Raw, " ") {
				r.Raw = strings.TrimSpace(r.Raw + " " + strings.TrimSpace(l))
			}
			if noHost.MatchString(l) || noSuch.MatchString(l) {
				r.Why, r.Raw = "gone", strings.TrimSpace(l)
				return
			}
		}
	}
}

// about reads which mail came back.
func (r *Returned) about(raw []byte) {
	h := head(raw)
	if id := strings.Trim(strings.TrimSpace(h.Get("Message-Id")), "<>"); id != "" && !slices.Contains(r.IDs, id) {
		r.IDs = append(r.IDs, id)
	}
}

func first(list ...string) string {
	for _, s := range list {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

var (
	quoteHead = regexp.MustCompile(`(?i)\b(schrieb|wrote|a écrit|escribió|ha scritto|schreef|skrev)\b.*:\s*$`)
	addedBy   = regexp.MustCompile(`(?i)^(--$|_{5,}|(von meinem|sent from|gesendet (mit|von)|get outlook|envoyé de)\b|(virenfrei|virus-free)\b)`)
)

// Between is what somebody wrote between the lines they quote, each answer below the last line it
// answers ("> Which size?", "56 cm"). Only a paragraph of its own counts, since long quoted lines often
// break without their mark. A quote without marks (Outlook) says nothing about who wrote what, so
// nothing is taken from it.
func Between(quote string) string {
	var out, run []string
	asked := ""
	marked, apart := false, false
	end := func() {
		if len(run) == 0 {
			return
		}
		answer := strings.Join(run, "\n")
		if own, _ := SplitSignature("x\n" + answer); asked != "" && own != "x" {
			answer = "> " + asked + "\n" + answer
		}
		out, run, asked = append(out, answer), nil, ""
	}
	for _, l := range strings.Split(quote, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, ">"):
			end()
			said := strings.Trim(t, "> ")
			if marked, apart = true, said == ""; said != "" {
				asked = said
			}
		case t == "":
			end()
			apart = true
		case marked && addedBy.MatchString(t):
			end()
			return strings.Join(out, "\n\n") // what a program adds, and nothing of theirs after it
		case marked && (apart || len(run) > 0) && !quoteHead.MatchString(t):
			run = append(run, t)
		}
	}
	end()
	return strings.Join(out, "\n\n")
}
