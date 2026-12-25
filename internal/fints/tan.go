package fints

import (
	"cmp"
	"context"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// wrongPIN are the bank's words for a PIN that is wrong or locked. After those nothing is tried again by itself: three
// wrong ones lock the person out of their bank.
var wrongPIN = []string{"9340", "9910", "9930", "9931", "9942"}

// WrongPIN says whether the bank did not take the PIN or the user.
func (r *Refused) WrongPIN() bool { return r.Has(wrongPIN...) }

// WrongTAN says whether the TAN was not right.
func (r *Refused) WrongTAN() bool { return r.Has("9941", "9943") }

// Unknown says that the bank does not know the number of the program (yet).
func (r *Refused) Unknown() bool { return r.Has("9078", "9952") }

// learnMethods reads which ways to say yes there are, and which of them this person has.
func (c *Client) learnMethods(a answer) {
	var mine []string
	for _, t := range a.told() {
		if t.Code == "3920" {
			mine = append(mine, t.More...)
		}
	}
	for _, s := range a.of("HITANS") {
		if s.Version < 5 || s.Version > 7 {
			continue
		}
		l := s.all()
		at := func(i int) string {
			if i < len(l) {
				return l[i]
			}
			return ""
		}
		seconds := func(i int) time.Duration {
			n, _ := strconv.Atoi(at(i))
			return time.Duration(max(0, n)) * time.Second
		}
		for i, v := range l {
			if _, err := strconv.Atoi(v); err != nil || len(v) != 3 || at(i+1) != "2" || at(i+5) == "" {
				continue
			}
			m := Method{ID: v, Name: at(i + 5), Medium: at(i+18) == "2", version: s.Version}
			if s.Version == 7 {
				m.Push = strings.HasPrefix(at(i+3), "Decoupled")
				m.polls, _ = strconv.Atoi(at(i + 21))
				m.first, m.next = seconds(i+22), seconds(i+23)
			}
			if old := slices.IndexFunc(c.methods, func(x Method) bool { return x.ID == v }); old < 0 {
				c.methods = append(c.methods, m)
			} else if c.methods[old].version <= m.version {
				c.methods[old] = m
			}
		}
	}
	if len(mine) == 0 {
		return
	}
	for _, id := range mine {
		if id != oneStep && len(id) == 3 && !slices.ContainsFunc(c.methods, func(m Method) bool { return m.ID == id }) {
			c.methods = append(c.methods, Method{ID: id, Name: "TAN " + id, version: 6})
		}
	}
	c.methods = slices.DeleteFunc(c.methods, func(m Method) bool { return !slices.Contains(mine, m.ID) })
	// What needs nothing typed in comes first.
	slices.SortStableFunc(c.methods, func(a, b Method) int {
		push := func(m Method) int {
			if m.Push {
				return 0
			}
			return 1
		}
		return cmp.Or(push(a)-push(b), strings.Compare(b.ID, a.ID))
	})
}

// tan is the order around a yes: 4 asks for one, 2 hands in a TAN, S asks whether it was given in the app.
func (c *Client) tan(process, about, ref string) string {
	v := c.method().version
	if process == "4" {
		o := fmt.Sprintf("HKTAN:{n}:%d+4+%s", v, about)
		if c.Medium != "" {
			o += "+++++++++" + plain(c.Medium)
		}
		return o
	}
	return fmt.Sprintf("HKTAN:{n}:%d+%s++++%s+N", v, process, plain(ref))
}

// yes gets the person's yes when the bank asks for it.
func (c *Client) yes(ctx context.Context, d *dialog, a answer) (answer, error) {
	t, push := a.says("3955")
	if !push {
		var asks bool
		if t, asks = a.says("0030"); !asks {
			return nil, nil
		}
	}
	q := Ask{Text: t.Text, Push: push || c.method().Push}
	ref := ""
	for _, s := range a.of("HITAN") {
		if ref == "" {
			ref, q.Text = s.part(2, 0), cmp.Or(s.part(3, 0), q.Text)
			if b, ok := first(s, 4); ok {
				q.Mime, q.Picture = picture(b)
			}
		}
	}
	q.Text = clean(q.Text)
	if ref == "" || ref == "noref" {
		return nil, errWire
	}
	if c.ask == nil {
		return nil, ErrAsks
	}
	typed, err := c.ask(ctx, q)
	if err != nil {
		return nil, err
	}
	if !q.Push {
		return c.send(ctx, d, typed, c.tan("2", "", ref))
	}
	m, process := c.method(), "S"
	if m.version < 7 {
		process = "2"
	}
	first, next, polls := max(2*time.Second, m.first), max(2*time.Second, m.next), 150
	if m.polls > 0 {
		polls = min(polls, m.polls)
	}
	for i := range polls {
		d2 := next
		if i == 0 {
			d2 = first
		}
		if err := c.wait(ctx, d2); err != nil {
			return nil, err
		}
		got, err := c.send(ctx, d, "", c.tan(process, "", ref))
		if err != nil {
			return nil, err
		}
		if _, open := got.says("3956", "3955"); !open {
			return got, nil
		}
	}
	return nil, ErrLate
}

// picture takes a code to photograph apart: how long its kind is, its kind, how long it is, itself. What is no picture is
// a flicker code, and then the person types what the text says.
func picture(b []byte) (mime string, data []byte) {
	next := func() []byte {
		if len(b) < 2 {
			return nil
		}
		n := int(b[0])<<8 | int(b[1])
		if len(b) < 2+n {
			return nil
		}
		v := b[2 : 2+n]
		b = b[2+n:]
		return v
	}
	mime, data = string(next()), next()
	if mime != "image/png" && mime != "image/jpeg" && mime != "image/gif" || len(data) == 0 {
		return "", nil
	}
	return mime, data
}

var (
	breaks = regexp.MustCompile(`(?i)<br\s*/?>|</p>|</li>`)
	tags   = regexp.MustCompile(`<[^<>]*>`)
	blanks = regexp.MustCompile(`[ \t]*\n\s*`)
)

// clean takes the bank's markup out of what it says.
func clean(s string) string {
	s = tags.ReplaceAllString(breaks.ReplaceAllString(s, "\n"), "")
	return strings.TrimSpace(blanks.ReplaceAllString(html.UnescapeString(s), "\n"))
}
