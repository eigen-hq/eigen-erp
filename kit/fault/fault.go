// Package fault is how the apps say that something did not work: what
// happened, why, and what helps, in words a person reads. Technical text
// goes into Raw, one click deeper.
package fault

import (
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/words"
)

type Fault struct {
	Status int
	// Code names the case for programs, such as "mailbox-refused".
	Code string
	// Says is "What happened | Why | What helps" in both languages.
	Says words.T
	// Op is the operation that takes the recommended step, if there is one.
	Op  string
	Raw error
	// Wait is after what time it is worth another try, where only time or somebody else helps. A job
	// comes back then by itself and does not count it as a failure.
	Wait time.Duration
	// Within is how long ago the person signed in at most for what they asked (max_age of RFC 9470). The page has
	// them sign in once more, then the same goes through.
	Within time.Duration
}

// New makes a fault from its two texts, each "What | Why | What helps".
func New(status int, code, de, en string) *Fault {
	return &Fault{Status: status, Code: code, Says: words.T{De: de, En: en}}
}

func (f *Fault) Error() string {
	if f.Raw != nil {
		return f.Says.En + ": " + f.Raw.Error()
	}
	return f.Says.En
}
func (f *Fault) Unwrap() error { return f.Raw }

// With keeps the technical cause for Details and logs.
func (f *Fault) With(err error) *Fault { g := *f; g.Raw = err; return &g }

// After says when it is worth another try.
func (f *Fault) After(d time.Duration) *Fault { g := *f; g.Wait = d; return &g }

// Then names the operation that takes the recommended step.
func (f *Fault) Then(op string) *Fault { g := *f; g.Op = op; return &g }

// Said is a fault as the API answers it.
type Said struct {
	Error  string `json:"error"`
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
	Next   string `json:"next,omitempty"`
	Op     string `json:"operation,omitempty"`
	Raw    string `json:"raw,omitempty"`
}

// Tell is Say for somebody who is not to see our insides: what nobody foresaw is for the log and for admins.
func (f *Fault) Tell(lang string, admin bool) Said {
	s := f.Say(lang)
	if f.Code == ours && !admin {
		s.Raw = ""
	}
	return s
}

func (f *Fault) Say(lang string) Said {
	p := strings.SplitN(f.Says.In(lang), "|", 3)
	for len(p) < 3 {
		p = append(p, "")
	}
	s := Said{Error: strings.TrimSpace(p[0]), Code: f.Code, Detail: strings.TrimSpace(p[1]), Next: strings.TrimSpace(p[2]), Op: f.Op}
	if f.Raw != nil {
		s.Raw = f.Raw.Error()
	}
	return s
}

// Both says it for whoever reads it later, each in their language (words.T.Both).
func (f *Fault) Both() Said {
	de, en := f.Say("de"), f.Say("en")
	return Said{Error: words.T{De: de.Error, En: en.Error}.Both(), Code: de.Code, Detail: words.T{De: de.Detail, En: en.Detail}.Both(), Next: words.T{De: de.Next, En: en.Next}.Both(), Op: de.Op, Raw: de.Raw}
}

const ours = "ours"

// Safely runs f. A mistake in it that would end the program comes back as an error, and the log says where it is.
func Safely(f func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			slog.Error("a mistake in the program", "panic", p, "where", string(debug.Stack()))
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	return f()
}

// Of turns any error into a fault. One nobody wrote words for is ours.
func Of(err error) *Fault {
	var f *Fault
	if errors.As(err, &f) {
		return f
	}
	return New(500, ours,
		"Das hat nicht geklappt. | Der Fehler liegt bei uns, nicht bei dir. Es ist nichts verloren. | Versuch es gleich noch einmal.",
		"That did not work. | The mistake is ours, not yours. Nothing is lost. | Try again in a moment.").With(err)
}

// Missing: there is no such thing here, or not for this person. Whether there ever was one is not known.
func Missing(de, en string) *Fault {
	return New(404, "gone",
		fmt.Sprintf("%s gibt es hier nicht. | Die Nummer oder der Link passt zu nichts, was hier steht. | Such nach dem Namen.", de),
		fmt.Sprintf("%s is not here. | The number or the link fits nothing there is. | Search for it by name.", en))
}

// Bad: the input cannot be used; the caller learns which part.
func Bad(de, en string) *Fault { return New(400, "input", de, en) }
