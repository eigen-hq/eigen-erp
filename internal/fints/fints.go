// Package fints fetches statements from a bank in Germany (FinTS 3.0 with PIN and TAN). It only reads: there is no
// order in here that moves money.
//
// The order of the dialog, and what banks do differently, is taken from go-fints (MIT, see docs/licenses.md), which
// goes by HBCI4Java. What comes back stays as the bank sent it, MT940 or CAMT: package bank reads both.
package fints

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Login is how someone gets to their accounts.
type Login struct {
	URL      string `json:"url"`
	Bank     string `json:"bank"` // the eight digits of the Bankleitzahl
	User     string `json:"user"`
	Customer string `json:"customer,omitempty"` // when the bank has another one than the user
	PIN      string `json:"pin"`
	System   string `json:"system,omitempty"` // what the bank calls this program, from the first time on
	Method   string `json:"method,omitempty"` // how the person says yes, such as 923
	Medium   string `json:"medium,omitempty"` // and with which phone, where the bank wants to know
}

// Program is who asks: the number the banks gave the product (fints.org), and its version.
type Program struct{ Number, Version string }

// Method is a way to say yes to the bank.
type Method struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Push says that the yes comes in the bank's own app, without anything to type in.
	Push    bool `json:"push,omitempty"`
	Medium  bool `json:"medium,omitempty"`
	version int
	polls   int
	first   time.Duration
	next    time.Duration
}

// Ask is what the bank wants from the person.
type Ask struct {
	Text string
	Push bool // to be approved in the app; otherwise a TAN is typed in
	// Picture is the code to hold the phone or the reader over, where the bank sends one.
	Picture []byte
	Mime    string
}

// Account is one the login reaches.
type Account struct {
	IBAN, BIC, Number, Sub, Country, Bank, Currency, Name string

	can []string // the orders it takes; none said means all
}

// Refused is a no of the bank.
type Refused struct {
	Code, Text string
	Codes      []string
}

func (r *Refused) Error() string { return "the bank says " + r.Code + ": " + r.Text }

// Has says whether one of the codes was among what the bank said.
func (r *Refused) Has(codes ...string) bool {
	return slices.ContainsFunc(codes, func(c string) bool { return slices.Contains(r.Codes, c) })
}

var (
	// ErrAsks says that the bank wants a yes of the person, and nobody is there to give it.
	ErrAsks = errors.New("the bank wants a yes of the person")
	// ErrLate says that the yes did not come in time.
	ErrLate = errors.New("the yes for the bank did not come in time")
	// ErrMedium says that the person has to pick one of several phones or cards.
	ErrMedium = errors.New("the bank wants to know which phone")
	// ErrPIN says that a PIN with these signs cannot be right.
	ErrPIN = errors.New("a PIN with signs no bank takes")
	// ErrAddress says that this is no address of a bank.
	ErrAddress = errors.New("not an https address")
)

const (
	oneStep  = "999" // PIN alone
	maxBody  = 16 << 20
	maxPages = 200
)

// Client talks to one bank for one person. It is not for several goroutines at once.
type Client struct {
	Login
	program Program
	http    *http.Client
	now     func() time.Time
	// ask is nil when nobody is there.
	ask  func(context.Context, Ask) (string, error)
	wait func(context.Context, time.Duration) error

	bpd, upd int
	methods  []Method
	needs    map[string]bool // which orders want a yes of their own
	kaz      []int           // versions of the order for MT940
	kazDays  int
	caz      bool // CAMT
	cazDays  int
	formats  []string
	tab      int
	loaded   bool
	fresh    bool // what the bank says about this person is here
}

// New makes a client. Nothing goes out yet.
func New(l Login, p Program, web *http.Client, now func() time.Time, ask func(context.Context, Ask) (string, error)) (*Client, error) {
	u, err := url.Parse(l.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return nil, ErrAddress
	}
	if l.Bank == "" || l.User == "" || l.PIN == "" || p.Number == "" {
		return nil, errors.New("bank, user, PIN or product number missing")
	}
	// Written differently it would be a wrong one, and three of those lock the account.
	if strings.ContainsFunc(l.PIN, func(r rune) bool { return r < ' ' || r > 0xff }) {
		return nil, ErrPIN
	}
	l.Customer, l.System = cmp.Or(l.Customer, l.User), cmp.Or(l.System, "0")
	straight := *web // the PIN goes to this address and to no other
	straight.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{Login: l, program: p, http: &straight, now: now, ask: ask, wait: pause, needs: map[string]bool{}}, nil
}

func pause(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

type dialog struct {
	id     string
	n      int
	method string
}

// start asks for what the bank can do and for a name for this program, with the PIN alone.
func (c *Client) start(ctx context.Context) error {
	if c.loaded {
		return nil
	}
	d := &dialog{id: "0", method: oneStep}
	orders := []string{c.who(), c.prepare(0, 0)}
	if c.System == "0" {
		orders = append(orders, "HKSYN:{n}:3+0")
	}
	a, err := c.send(ctx, d, "", orders...)
	if err != nil {
		return err
	}
	d.id = a.dialog()
	for _, s := range a.of("HISYN") {
		c.System = cmp.Or(s.part(0, 0), c.System)
	}
	c.learn(a)
	c.end(ctx, d)
	if c.System == "0" {
		return errWire
	}
	c.loaded = true
	return nil
}

func (c *Client) who() string {
	return "HKIDN:{n}:2+" + join("280", c.Bank) + "+" + plain(c.Customer) + "+" + plain(c.System) + "+1"
}

func (c *Client) prepare(bpd, upd int) string {
	return fmt.Sprintf("HKVVB:{n}:3+%d+%d+0+%s+%s", bpd, upd, plain(c.program.Number), plain(c.program.Version))
}

// Methods are the ways to say yes that this person has at the bank.
func (c *Client) Methods(ctx context.Context) ([]Method, error) {
	if err := c.start(ctx); err != nil {
		return nil, err
	}
	return c.methods, nil
}

func (c *Client) method() Method {
	for _, m := range c.methods {
		if m.ID == c.Method {
			return m
		}
	}
	return Method{ID: cmp.Or(c.Method, oneStep), version: 6}
}

// open starts a dialog as the person, with their yes where the bank wants one.
func (c *Client) open(ctx context.Context) (*dialog, answer, error) {
	if err := c.start(ctx); err != nil {
		return nil, nil, err
	}
	if len(c.methods) > 0 && !slices.ContainsFunc(c.methods, func(m Method) bool { return m.ID == c.Method }) {
		c.Method, c.Medium = c.methods[0].ID, ""
	}
	known := c.Medium
	d, a, err := c.opened(ctx)
	var no *Refused
	if known == "" || !c.method().Medium || !errors.As(err, &no) || no.WrongPIN() || no.Unknown() {
		return d, a, err
	}
	// Perhaps the phone has another name by now, or it is a new one.
	if l, e := c.Media(ctx); e != nil || slices.Contains(l, known) {
		return nil, nil, err
	}
	c.Medium = ""
	return c.opened(ctx)
}

func (c *Client) opened(ctx context.Context) (*dialog, answer, error) {
	m := c.method()
	d := &dialog{id: "0", method: m.ID}
	upd := c.upd
	if !c.fresh {
		upd = 0
	}
	orders := []string{c.who(), c.prepare(c.bpd, upd)}
	if m.ID != oneStep {
		if m.Medium && c.Medium == "" {
			l, err := c.Media(ctx)
			if err != nil {
				return nil, nil, err
			}
			if len(l) != 1 {
				return nil, nil, ErrMedium
			}
			c.Medium = l[0]
		}
		orders = append(orders, c.tan("4", "HKIDN", ""))
	}
	a, err := c.send(ctx, d, "", orders...)
	if err != nil {
		return nil, nil, err
	}
	if d.id = a.dialog(); d.id == "" || d.id == "0" {
		return nil, nil, errWire
	}
	more, err := c.yes(ctx, d, a)
	if err != nil {
		c.end(ctx, d)
		return nil, nil, err
	}
	a = append(a, more...)
	c.learn(a)
	c.fresh = true
	return d, a, nil
}

func (c *Client) end(ctx context.Context, d *dialog) {
	if d.id == "" || d.id == "0" {
		return
	}
	_, _ = c.send(context.WithoutCancel(ctx), d, "", "HKEND:{n}:1+"+plain(d.id))
	d.id = "0"
}

// Media are the phones and cards the person can say yes with.
func (c *Client) Media(ctx context.Context) ([]string, error) {
	if err := c.start(ctx); err != nil {
		return nil, err
	}
	l, err := c.media(ctx, true)
	var no *Refused
	if errors.As(err, &no) && !no.Has(wrongPIN...) { // some banks take it only without
		return c.media(ctx, false)
	}
	return l, err
}

func (c *Client) media(ctx context.Context, strong bool) ([]string, error) {
	m := c.method()
	d := &dialog{id: "0", method: m.ID}
	orders := []string{c.who(), c.prepare(c.bpd, c.upd)}
	if strong && m.ID != oneStep {
		was := c.Medium
		if c.Medium = ""; m.Medium {
			c.Medium = "noref" // its name is what we are asking for
		}
		orders = append(orders, c.tan("4", "HKTAB", ""))
		c.Medium = was
	}
	a, err := c.send(ctx, d, "", orders...)
	if err != nil {
		return nil, err
	}
	if d.id = a.dialog(); d.id == "" || d.id == "0" {
		return nil, errWire
	}
	defer c.end(ctx, d)
	if _, err := c.yes(ctx, d, a); err != nil {
		return nil, err
	}
	version := cmp.Or(c.tab, 5)
	if a, err = c.send(ctx, d, "", fmt.Sprintf("HKTAB:{n}:%d+0+A", version)); err != nil {
		return nil, err
	}
	var out []string
	for _, s := range a.of("HITAB") {
		for i := range s.Fields {
			l := s.parts(i)
			at, before := 13, 10
			if s.Version == 4 {
				at, before = 12, 9
			}
			if len(l) < 10 {
				continue
			}
			name := l[before]
			if len(l) > at && l[at] != "" {
				name = l[at]
			}
			if name != "" && !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
	}
	return out, nil
}

// File is what the bank gave for one account, as it came.
type File struct {
	Account Account
	Data    []byte
	XML     bool
}

// Fetch gets the statements. pick says from which day on for each account, in the order they come; the zero day leaves
// one out. All of it is one dialog, so the person says yes once, and pick may ask them something in between. When only
// some accounts can be read, their files come along with the error.
func (c *Client) Fetch(ctx context.Context, pick func(context.Context, []Account) ([]time.Time, error)) ([]File, error) {
	d, a, err := c.open(ctx)
	if err != nil {
		return nil, err
	}
	defer c.end(ctx, d)
	list := accountsOf(a)
	if !c.needs["HKSPA"] || slices.ContainsFunc(list, func(k Account) bool { return k.IBAN == "" }) || len(list) == 0 {
		more, err := c.order(ctx, d, "HKSPA", "HKSPA:{n}:1")
		if no := (*Refused)(nil); err != nil && !errors.As(err, &no) {
			return nil, err
		}
		list = merge(list, more)
	}
	list = slices.DeleteFunc(list, func(k Account) bool { return !k.may("HKKAZ") && !k.may("HKCAZ") })
	from, err := pick(ctx, list)
	if err != nil {
		return nil, err
	}
	var out []File
	var first error
	for i, k := range list {
		if i >= len(from) || from[i].IsZero() {
			continue
		}
		l, err := c.statements(ctx, d, k, from[i])
		out = append(out, l...)
		if err != nil && first == nil {
			first = err
		}
		if no := (*Refused)(nil); err != nil && !errors.As(err, &no) {
			break
		}
	}
	return out, first
}

func (k Account) may(order string) bool { return len(k.can) == 0 || slices.Contains(k.can, order) }

// full is an account as the newer orders want it, national as the older ones do.
func (k Account) full() string {
	return join(k.IBAN, k.BIC, k.Number, k.Sub, k.Country, k.Bank)
}
func (k Account) national() string { return join(k.Number, k.Sub, k.Country, k.Bank) }

func (c *Client) statements(ctx context.Context, d *dialog, k Account, from time.Time) ([]File, error) {
	if c.caz && k.IBAN != "" && k.may("HKCAZ") {
		l, err := c.pages(ctx, d, k, "HKCAZ", 1, from, c.cazDays)
		if no := (*Refused)(nil); err == nil || !errors.As(err, &no) || len(c.kaz) == 0 {
			return l, err
		}
	}
	// The newest version the bank has first. Some take only the older one, and some want the currency beside the number.
	versions := slices.Clone(c.kaz)
	slices.SortFunc(versions, func(a, b int) int { return b - a })
	var last error = &Refused{Code: "9010", Text: "no statements", Codes: []string{"none"}}
	for _, v := range versions {
		if v == 7 && k.IBAN == "" || v < 7 && k.Number == "" {
			continue
		}
		l, err := c.pages(ctx, d, k, "HKKAZ", v, from, c.kazDays)
		no := (*Refused)(nil)
		if errors.As(err, &no) && no.Has("9160") && v < 7 && k.Currency != "" && k.Sub != k.Currency {
			k := k
			k.Sub = k.Currency
			l, err = c.pages(ctx, d, k, "HKKAZ", v, from, c.kazDays)
		}
		if err == nil || !errors.As(err, &no) || !no.Has("9160") {
			return l, err
		}
		last = err
	}
	return nil, last
}

// pages asks for the statements from a day until today, page by page. days is how far back the bank keeps them.
func (c *Client) pages(ctx context.Context, d *dialog, k Account, order string, version int, from time.Time, days int) (out []File, err error) {
	who := k.full()
	if order == "HKKAZ" && version < 7 {
		who = k.national()
	}
	today := c.now()
	if oldest := today.AddDate(0, 0, -days); days > 0 && from.Before(oldest) {
		from = oldest
	}
	if from.After(today) {
		from = today
	}
	var swift []byte
	on := ""
	for page := 0; ; page++ {
		if page == maxPages {
			return nil, errWire
		}
		span := from.Format("20060102") + "+" + today.Format("20060102") + "++" + plain(on)
		o := fmt.Sprintf("HKKAZ:{n}:%d+%s+N+%s", version, who, span)
		if order == "HKCAZ" {
			o = fmt.Sprintf("HKCAZ:{n}:%d+%s+%s+N+%s", version, who, join(slices.Clone(c.formats)...), span)
		}
		a, err := c.order(ctx, d, order, o)
		if err != nil {
			return nil, err
		}
		for _, s := range a.of("HIKAZ") { // what is booked; what is only on its way comes again
			if b, ok := first(s, 0); ok {
				swift = append(swift, b...)
			}
		}
		for _, s := range a.of("HICAZ") {
			for _, b := range blobs(s, 2) {
				out = append(out, File{k, b, true})
			}
		}
		t, more := a.says("3040")
		if !more || len(t.More) == 0 || t.More[0] == "" || t.More[0] == on {
			break
		}
		on = t.More[0]
	}
	if len(swift) > 0 {
		out = append(out, File{k, swift, false})
	}
	return out, nil
}

func first(s segment, field int) ([]byte, bool) {
	if field >= len(s.Fields) {
		return nil, false
	}
	return blob(s.Fields[field])
}

func blobs(s segment, field int) (out [][]byte) {
	if field >= len(s.Fields) {
		return nil
	}
	for _, p := range split(s.Fields[field], ':') {
		if b, ok := blob(p); ok && len(b) > 0 {
			out = append(out, b)
		}
	}
	return out
}

func accountsOf(a answer) (out []Account) {
	for _, s := range a.of("HIUPD") {
		k := Account{Number: s.part(0, 0), Sub: s.part(0, 1), Country: s.part(0, 2), Bank: s.part(0, 3), IBAN: s.part(1, 0), Currency: s.part(4, 0), Name: s.part(7, 0)}
		for i := range s.Fields {
			if v := s.part(i, 0); len(v) == 5 && strings.HasPrefix(v, "HK") {
				k.can = append(k.can, v)
			}
		}
		if k.Number != "" || k.IBAN != "" {
			out = append(out, k)
		}
	}
	return out
}

// merge adds what the list for SEPA says to the accounts of the person.
func merge(list []Account, a answer) []Account {
	for _, s := range a.of("HISPA") {
		for i := range s.Fields {
			if s.part(i, 0) != "J" {
				continue
			}
			k := Account{IBAN: s.part(i, 1), BIC: s.part(i, 2), Number: s.part(i, 3), Sub: s.part(i, 4), Country: s.part(i, 5), Bank: s.part(i, 6)}
			at := slices.IndexFunc(list, func(x Account) bool {
				return k.IBAN != "" && x.IBAN == k.IBAN || k.Number != "" && x.Number == k.Number && (x.Sub == k.Sub || x.Sub == "" || k.Sub == "")
			})
			if at < 0 {
				list = append(list, k)
				continue
			}
			x := &list[at]
			for to, v := range map[*string]string{&x.IBAN: k.IBAN, &x.BIC: k.BIC, &x.Number: k.Number, &x.Sub: k.Sub, &x.Country: k.Country, &x.Bank: k.Bank} {
				*to = cmp.Or(*to, v)
			}
		}
	}
	for i := range list {
		if x := &list[i]; len(x.IBAN) == 22 && strings.HasPrefix(x.IBAN, "DE") {
			x.Country, x.Bank, x.Number = cmp.Or(x.Country, "280"), cmp.Or(x.Bank, x.IBAN[4:12]), cmp.Or(x.Number, x.IBAN[12:])
		}
	}
	return list
}

// learn keeps what the bank says about itself and the person.
func (c *Client) learn(a answer) {
	number := func(s string) int { n, _ := strconv.Atoi(s); return max(0, n) }
	for _, s := range a.of("HIBPA") {
		c.bpd = number(s.part(0, 0))
	}
	for _, s := range a.of("HIUPA") {
		c.upd = number(s.part(1, 0))
	}
	for _, s := range a.of("HITABS") {
		if s.Version == 4 || s.Version == 5 {
			c.tab = max(c.tab, s.Version)
		}
	}
	for _, s := range a.of("HIPINS") {
		l := s.all()
		for i, v := range l {
			if len(v) == 5 && strings.HasPrefix(v, "HK") && i+1 < len(l) {
				c.needs[v] = l[i+1] == "J"
			}
		}
	}
	days := func(s segment) int {
		l := s.all()
		for i := 2; i < len(l); i++ {
			// The class of security comes first in the newer ones.
			if n := number(l[i]); n > 0 && (i > 2 || n > 4) {
				return n
			}
		}
		return 0
	}
	for _, s := range a.of("HIKAZS") {
		if s.Version >= 5 && s.Version <= 7 && !slices.Contains(c.kaz, s.Version) {
			c.kaz, c.kazDays = append(c.kaz, s.Version), days(s)
		}
	}
	for _, s := range a.of("HICAZS") {
		for _, v := range s.all() {
			// Joined at the colons: that is how a name of a format is written here.
			if strings.Contains(v, "camt.052") && !slices.Contains(c.formats, v) {
				c.formats = append(c.formats, v)
			}
		}
		if s.Version == 1 && len(c.formats) > 0 {
			c.caz, c.cazDays = true, days(s)
		}
	}
	c.learnMethods(a)
}

// order sends one order, with the yes it needs.
func (c *Client) order(ctx context.Context, d *dialog, name, o string) (answer, error) {
	orders := []string{o}
	strong := d.method != oneStep && c.needs[name]
	if strong {
		orders = append(orders, c.tan("4", name, ""))
	}
	a, err := c.send(ctx, d, "", orders...)
	if no := (*Refused)(nil); !strong && d.method != oneStep && errors.As(err, &no) && no.Has("9075", "9370") {
		// It wants a yes though it said it does not. Nothing was carried out, so it is asked once more.
		a, err = c.send(ctx, d, "", o, c.tan("4", name, ""))
	}
	if err != nil {
		return nil, err
	}
	more, err := c.yes(ctx, d, a)
	return append(a, more...), err
}

// send puts orders into the envelope and reads what comes back.
func (c *Client) send(ctx context.Context, d *dialog, tan string, orders ...string) (answer, error) {
	d.n++
	n := d.n
	raw, err := c.post(ctx, c.message(d, n, tan, orders))
	if err != nil {
		return nil, err
	}
	l, err := parse(raw, 0)
	if err != nil {
		return nil, err
	}
	a := answer(l)
	no := &Refused{}
	for _, t := range a.told() {
		if t.Code[0] != '9' {
			continue
		}
		no.Codes = append(no.Codes, t.Code)
		if no.Code == "" || no.Code == "9050" { // that one only says that something else is wrong
			no.Code, no.Text = t.Code, t.Text
		}
	}
	if no.Code != "" {
		if _, asks := a.says("0030", "3955", "3956"); !asks || no.Code != "9050" {
			return nil, no
		}
	}
	return a, nil
}

func (a answer) dialog() string {
	for _, s := range a.of("HNHBK") {
		return s.part(2, 0)
	}
	return ""
}

func (c *Client) message(d *dialog, n int, tan string, orders []string) string {
	now := c.now()
	r, _ := rand.Int(rand.Reader, big.NewInt(9_000_000))
	ref := strconv.FormatInt(r.Int64()+1_000_000, 10)
	profile := 2
	if d.method == oneStep {
		profile = 1
	}
	day, bank := now.Format("20060102:150405"), join("280", c.Bank, c.User)
	in := fmt.Sprintf("HNSHK:2:4+PIN:%d+%s+%s+1+1+1::%s+1+1:%s+1:999:1+6:10:16+%s:S:0:0'", profile, plain(d.method), ref, plain(c.System), day, bank)
	at := 3
	for _, o := range orders {
		in += strings.Replace(o, "{n}", strconv.Itoa(at), 1) + "'"
		at++
	}
	secret := plain(c.PIN) // the only place it is written
	if tan != "" {
		secret += ":" + plain(tan)
	}
	in += fmt.Sprintf("HNSHA:%d:2+%s++%s'", at, ref, secret)
	rest := fmt.Sprintf("+300+%s+%d'HNVSK:998:3+PIN:%d+998+1+1::%s+1:%s+2:2:13:@8@00000000:5:1+%s:V:0:0+0'HNVSD:999:1+%s'HNHBS:%d:1+%d'",
		plain(d.id), n, profile, plain(c.System), day, bank, binary(in), at+1, n)
	const head = "HNHBK:1:3+"
	return head + fmt.Sprintf("%012d", len(head)+12+len(rest)) + rest
}

func (c *Client) post(ctx context.Context, message string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, strings.NewReader(base64.StdEncoding.EncodeToString([]byte(message))))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "text/plain; charset=ISO-8859-1")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("the bank does not answer: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	switch {
	case err != nil:
		return nil, fmt.Errorf("the bank does not answer: %w", err)
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("the bank does not answer: HTTP %d", res.StatusCode)
	case len(body) > maxBody:
		return nil, errWire
	}
	out, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(string(body)), ""))
	if err != nil {
		return nil, errWire
	}
	return out, nil
}
