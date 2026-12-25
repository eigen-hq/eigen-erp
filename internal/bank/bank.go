// Package bank reads account statements as every German bank gives them out: CAMT.052 and .053
// (XML, also several in a ZIP), MT940 and the banks' own CSV files. It finds the format by itself.
package bank

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

// Entry is one movement on an account.
type Entry struct {
	// ID is the same whenever this movement is read again, whatever the file.
	ID     string       `json:"id"`
	Day    sales.Day    `json:"day"`
	Sum    amount.Cents `json:"sum"`
	Name   string       `json:"name"`
	IBAN   string       `json:"iban,omitempty"`
	Text   string       `json:"text"`
	Ref    string       `json:"ref,omitempty"` // the end-to-end ID of a transfer
	Reason string       `json:"reason,omitempty"`
	other  string       // what was charged in another currency: "USD 20.00"
}

// Statement is what a file holds for one account.
type Statement struct {
	// IBAN of the account, empty when the file does not say.
	IBAN    string  `json:"iban,omitempty"`
	Entries []Entry `json:"entries"`
	// Balance at the end of BalanceDay, when the file says so.
	Balance    amount.Cents `json:"balance,omitempty"`
	BalanceDay sales.Day    `json:"balanceDay,omitzero"`
}

// ErrUnknown says that this is no statement we know.
var ErrUnknown = errors.New("not an account statement")

const maxFile = 64 << 20

// Read reads a file.
func Read(b []byte) ([]Statement, error) {
	out, err := parse(b)
	if err != nil {
		return nil, err
	}
	for i := range out {
		number(&out[i])
	}
	return out, nil
}

// Join reads what a bank sent for one account in several pieces, as the one statement it is.
func Join(iban string, parts ...[]byte) (Statement, error) {
	out := Statement{IBAN: iban}
	for _, b := range parts {
		l, err := parse(b)
		if err != nil {
			return out, err
		}
		for _, s := range l {
			if s.IBAN != "" && s.IBAN != iban {
				return out, ErrUnknown
			}
			out.Entries = append(out.Entries, s.Entries...)
			if !s.BalanceDay.IsZero() && !s.BalanceDay.Before(out.BalanceDay.Time) {
				out.Balance, out.BalanceDay = s.Balance, s.BalanceDay
			}
		}
	}
	number(&out)
	return out, nil
}

func parse(b []byte) (out []Statement, err error) {
	switch {
	case bytes.HasPrefix(b, []byte("PK\x03\x04")):
		out, err = readZIP(b)
	case bytes.Contains(b[:min(len(b), 4000)], []byte("camt.05")):
		out, err = readCAMT(b)
	case regexp.MustCompile(`(?m)^:20:`).Match(b) && regexp.MustCompile(`(?m)^:6[12]F?:`).Match(b):
		out, err = readMT940(text(b))
	default:
		out, err = readCSV(text(b))
	}
	return out, err
}

// number gives each entry its ID. Two entries of a day that look the same are told apart by their
// order, so buying the same coffee twice stays two movements and reading the file twice stays one.
func number(s *Statement) {
	seen := map[string]int{}
	for i := range s.Entries {
		e := &s.Entries[i]
		key := strings.Join([]string{s.IBAN, e.Day.String(), e.Sum.Decimal(), fold(e.Name), fold(e.Text)}, "|")
		seen[key]++
		h := sha256.Sum256([]byte(key + "|" + string(rune('0'+seen[key]))))
		e.ID = hex.EncodeToString(h[:12])
		if e.other != "" { // after the ID, which stays what it was
			e.Text = strings.TrimSpace(e.Text + " " + e.other)
		}
	}
}

// Same says whether two movements are one that two kinds of files tell differently: they cut names and texts at other
// places, write umlauts in two letters, or leave the account out. What only one of them says speaks against nothing.
func (e Entry) Same(o Entry) bool {
	if e.Day != o.Day || e.Sum != o.Sum || e.IBAN != "" && o.IBAN != "" && e.IBAN != o.IBAN {
		return false
	}
	name, text := plain(e.Name), plain(e.Text)
	name2, text2 := plain(o.Name), plain(o.Text)
	return (strings.HasPrefix(name, name2) || strings.HasPrefix(name2, name)) && (strings.Contains(text, text2) || strings.Contains(text2, text)) &&
		(name != "" && name2 != "" || text != "" && text2 != "")
}

var umlauts = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss")

// plain is a text in nothing but small letters and digits, as the oldest of the formats has them.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, umlauts.Replace(strings.ToLower(s)))
}

func fold(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), ""))
}

// text brings the old encodings of the banks to UTF-8.
func text(b []byte) string {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if utf8.Valid(b) {
		return string(b)
	}
	var s strings.Builder
	for _, c := range b {
		if c == 0x80 {
			s.WriteRune('€')
			continue
		}
		s.WriteRune(rune(c))
	}
	return s.String()
}

func readZIP(b []byte) ([]Statement, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, ErrUnknown
	}
	var out []Statement
	var left int64 = maxFile
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		in, err := io.ReadAll(io.LimitReader(r, left+1))
		r.Close()
		if err != nil {
			return nil, err
		}
		if left -= int64(len(in)); left < 0 {
			return nil, errors.New("the archive is too big")
		}
		if s, err := readCAMT(in); err == nil {
			out = append(out, s...)
		}
	}
	if len(out) == 0 {
		return nil, ErrUnknown
	}
	return out, nil
}

type camtParty struct {
	Name  string `xml:"Nm"`
	Name2 string `xml:"Pty>Nm"`
}

func (p camtParty) name() string {
	if p.Name2 != "" {
		return p.Name2
	}
	return p.Name
}

type camtAmount struct {
	Value    string `xml:",chardata"`
	Currency string `xml:"Ccy,attr"`
}

type camtDate struct {
	Day  string `xml:"Dt"`
	Time string `xml:"DtTm"`
}

func (d camtDate) day() sales.Day {
	s := d.Day
	if s == "" && len(d.Time) >= 10 {
		s = d.Time[:10]
	}
	v, _ := sales.ParseDay(s)
	return v
}

type camtDetail struct {
	Amount camtAmount `xml:"Amt"`
	Other  camtAmount `xml:"AmtDtls>InstdAmt>Amt"`
	Side   string     `xml:"CdtDbtInd"`
	Ref    string     `xml:"Refs>EndToEndId"`
	Payer  camtParty  `xml:"RltdPties>Dbtr"`
	Payee  camtParty  `xml:"RltdPties>Cdtr"`
	From   string     `xml:"RltdPties>DbtrAcct>Id>IBAN"`
	To     string     `xml:"RltdPties>CdtrAcct>Id>IBAN"`
	Text   []string   `xml:"RmtInf>Ustrd"`
	Struct []string   `xml:"RmtInf>Strd>CdtrRefInf>Ref"`
}

// camtStatus is plain text in older versions and a code in newer ones.
type camtStatus struct {
	Text string `xml:",chardata"`
	Code string `xml:"Cd"`
}

type camtEntry struct {
	Amount  camtAmount   `xml:"Amt"`
	Side    string       `xml:"CdtDbtInd"`
	Status  camtStatus   `xml:"Sts"`
	Booked  camtDate     `xml:"BookgDt"`
	Value   camtDate     `xml:"ValDt"`
	Info    string       `xml:"AddtlNtryInf"`
	Details []camtDetail `xml:"NtryDtls>TxDtls"`
}

type camtAccount struct {
	IBAN     string `xml:"Acct>Id>IBAN"`
	Balances []struct {
		Kind   string     `xml:"Tp>CdOrPrtry>Cd"`
		Amount camtAmount `xml:"Amt"`
		Side   string     `xml:"CdtDbtInd"`
		Date   camtDate   `xml:"Dt"`
	} `xml:"Bal"`
	Entries []camtEntry `xml:"Ntry"`
}

func readCAMT(b []byte) ([]Statement, error) {
	var doc struct {
		Statements []camtAccount `xml:"BkToCstmrStmt>Stmt"`
		Reports    []camtAccount `xml:"BkToCstmrAcctRpt>Rpt"`
	}
	if err := xml.Unmarshal(b, &doc); err != nil {
		return nil, ErrUnknown
	}
	all := append(doc.Statements, doc.Reports...)
	if len(all) == 0 {
		return nil, ErrUnknown
	}
	var out []Statement
	for _, a := range all {
		s := Statement{IBAN: a.IBAN}
		for _, bal := range a.Balances {
			if bal.Kind == "CLBD" || bal.Kind == "CLAV" && s.BalanceDay.IsZero() {
				s.Balance, s.BalanceDay = signed(bal.Amount.Value, bal.Side), bal.Date.day()
			}
		}
		for _, n := range a.Entries {
			if strings.TrimSpace(n.Status.Text)+n.Status.Code == "PDNG" {
				continue // not booked yet, it comes again
			}
			day := n.Booked.day()
			if day.IsZero() {
				day = n.Value.day()
			}
			if len(n.Details) == 0 {
				s.Entries = append(s.Entries, Entry{Day: day, Sum: signed(n.Amount.Value, n.Side), Text: n.Info})
				continue
			}
			for _, d := range n.Details {
				side, value := d.Side, d.Amount.Value
				if side == "" {
					side = n.Side
				}
				if value == "" || len(n.Details) == 1 {
					value = n.Amount.Value
				}
				e := Entry{Day: day, Sum: signed(value, side), Ref: d.Ref, Reason: n.Info}
				e.Text = strings.TrimSpace(strings.Join(append(d.Text, d.Struct...), " "))
				if c := d.Other.Currency; c != "" && c != n.Amount.Currency {
					e.other = c + " " + strings.TrimSpace(d.Other.Value)
				}
				if e.Ref == "NOTPROVIDED" {
					e.Ref = ""
				}
				if side == "CRDT" {
					e.Name, e.IBAN = d.Payer.name(), d.From
				} else {
					e.Name, e.IBAN = d.Payee.name(), d.To
				}
				if e.Text == "" {
					e.Text = n.Info
				}
				s.Entries = append(s.Entries, e)
			}
		}
		out = append(out, s)
	}
	return out, nil
}

func signed(value, side string) amount.Cents {
	value = strings.TrimSpace(value)
	if !strings.Contains(value, ".") {
		value += ".00"
	}
	whole, part, _ := strings.Cut(value, ".")
	c, _ := amount.Parse(whole + "," + (part + "00")[:2])
	if side == "DBIT" {
		return -c
	}
	return c
}

var (
	field61 = regexp.MustCompile(`^(\d{6})(\d{4})?(R?[CD])[A-Z]?(\d+,\d{0,2})`)
	field60 = regexp.MustCompile(`^([CD])(\d{6})[A-Z]{3}(\d+,\d{0,2})`)
	sub86   = regexp.MustCompile(`\?(\d\d)`)
	ibanIn  = regexp.MustCompile(`[A-Z]{2}\d{2}[A-Z0-9]{11,30}`)
)

func readMT940(s string) ([]Statement, error) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var out []Statement
	var cur *Statement
	var tag, body string
	flush := func() {
		body = strings.TrimSuffix(strings.TrimSpace(body), "\n-")
		switch {
		case tag == "20":
			out = append(out, Statement{})
			cur = &out[len(out)-1]
		case cur == nil:
		case tag == "25":
			cur.IBAN = ibanIn.FindString(body)
		case tag == "62F":
			if m := field60.FindStringSubmatch(body); m != nil {
				cur.Balance, _ = amount.Parse(two(m[3]))
				if m[1] == "D" {
					cur.Balance = -cur.Balance
				}
				cur.BalanceDay = short(m[2])
			}
		case tag == "61":
			if m := field61.FindStringSubmatch(strings.ReplaceAll(body, "\n", " ")); m != nil {
				e := Entry{Day: short(m[1])}
				if m[2] != "" { // the day it was booked, in the year of its value date
					if t, err := time.Parse("060102", m[1][:2]+m[2]); err == nil {
						e.Day = sales.DayOf(t)
						if d := short(m[1]).Until(e.Day); d > 180 {
							e.Day = sales.DayOf(t.AddDate(-1, 0, 0))
						} else if d < -180 {
							e.Day = sales.DayOf(t.AddDate(1, 0, 0))
						}
					}
				}
				e.Sum, _ = amount.Parse(two(m[4]))
				if m[3] == "D" || m[3] == "RC" {
					e.Sum = -e.Sum
				}
				cur.Entries = append(cur.Entries, e)
			}
		case tag == "86" && len(cur.Entries) > 0:
			describe(&cur.Entries[len(cur.Entries)-1], strings.ReplaceAll(body, "\n", ""))
		}
		tag, body = "", ""
	}
	start := regexp.MustCompile(`^:(\d\d[A-Z]?):`)
	for _, line := range strings.Split(s, "\n") {
		if m := start.FindStringSubmatch(line); m != nil {
			flush()
			tag, line = m[1], line[len(m[0]):]
		}
		body += line + "\n"
	}
	flush()
	if len(out) == 0 {
		return nil, ErrUnknown
	}
	return out, nil
}

// two gives an amount like "12," its cents.
func two(s string) string {
	whole, part, _ := strings.Cut(s, ",")
	return whole + "," + (part + "00")[:2]
}

func short(s string) sales.Day {
	t, err := time.Parse("060102", s)
	if err != nil {
		return sales.Day{}
	}
	return sales.DayOf(t)
}

func describe(e *Entry, s string) {
	at := sub86.FindAllStringSubmatchIndex(s, -1)
	if at == nil {
		e.Text = strings.TrimSpace(s)
		return
	}
	var words strings.Builder
	for i, m := range at {
		end := len(s)
		if i+1 < len(at) {
			end = at[i+1][0]
		}
		no, v := s[m[2]:m[3]], s[m[1]:end]
		switch {
		case no == "00":
			e.Reason = v
		case no >= "20" && no <= "29" || no >= "60" && no <= "63":
			words.WriteString(v)
		case no == "31":
			e.IBAN = v
		case no == "32" || no == "33":
			e.Name += v
		}
	}
	e.Text = strings.TrimSpace(words.String())
	if i := strings.Index(e.Text, "SVWZ+"); i >= 0 {
		if r := strings.Index(e.Text, "EREF+"); r >= 0 && r < i {
			e.Ref = strings.TrimSpace(cutTag(e.Text[r+5:]))
		}
		e.Text = strings.TrimSpace(cutTag(e.Text[i+5:]))
	}
	if e.Ref == "NOTPROVIDED" {
		e.Ref = ""
	}
}

var nextTag = regexp.MustCompile(`(EREF|KREF|MREF|CRED|DEBT|SVWZ|ABWA|ABWE|IBAN|BIC)\+`)

func cutTag(s string) string {
	if m := nextTag.FindStringIndex(s); m != nil {
		return s[:m[0]]
	}
	return s
}

// What the banks call their columns.
var columns = map[string][]string{
	"day":     {"buchungstag", "buchungsdatum", "buchung", "datum", "date", "completed date", "booking date", "wertstellung", "valuta"},
	"sum":     {"betrag", "betrag (eur)", "betrag (€)", "betrag in eur", "amount", "amount (eur)", "umsatz", "umsatz in eur"},
	"out":     {"soll", "lastschrift", "ausgang"},
	"in":      {"haben", "gutschrift", "eingang"},
	"name":    {"beguenstigter/zahlungspflichtiger", "begünstigter/zahlungspflichtiger", "name zahlungsbeteiligter", "zahlungsempfänger*in", "auftraggeber / begünstigter", "auftraggeber/empfänger", "empfänger", "partner name", "payee", "name", "gegenpartei", "description"},
	"payer":   {"zahlungspflichtige*r", "zahlungspflichtiger"},
	"text":    {"verwendungszweck", "payment reference", "reference", "buchungstext", "zweck", "beschreibung"},
	"iban":    {"kontonummer/iban", "iban zahlungsbeteiligter", "iban", "gegenkonto iban", "partner iban", "kontonummer"},
	"account": {"auftragskonto", "iban auftragskonto", "konto"},
	"ref":     {"kundenreferenz (end-to-end)", "end-to-end-referenz", "kundenreferenz"},
	"state":   {"status", "umsatzstatus", "state"},
}

func readCSV(s string) ([]Statement, error) {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines) && i < 30; i++ { // some banks put a letterhead above the table
		for _, sep := range []rune{';', ',', '\t'} {
			r := csv.NewReader(strings.NewReader(strings.Join(lines[i:], "\n")))
			r.Comma, r.FieldsPerRecord, r.LazyQuotes = sep, -1, true
			head, err := r.Read()
			if err != nil || len(head) < 3 {
				continue
			}
			at := find(head)
			if _, ok := at["day"]; !ok {
				continue
			}
			_, sum := at["sum"]
			_, in := at["in"]
			_, out := at["out"]
			if !sum && !(in && out) {
				continue
			}
			rows, err := r.ReadAll()
			if err != nil {
				continue
			}
			return rowsOf(rows, at, strings.Join(lines[:i], " "))
		}
	}
	return nil, ErrUnknown
}

func find(head []string) map[string]int {
	at := map[string]int{}
	for what, names := range columns {
	names:
		for _, n := range names {
			for i, h := range head {
				if strings.ToLower(strings.TrimSpace(strings.Trim(h, `"`))) == n {
					at[what] = i
					break names
				}
			}
		}
	}
	return at
}

func rowsOf(rows [][]string, at map[string]int, above string) ([]Statement, error) {
	by := map[string]*Statement{}
	var order []string
	for _, row := range rows {
		get := func(what string) string {
			if i, ok := at[what]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		if st := strings.ToLower(get("state")); strings.Contains(st, "vorgemerkt") || strings.Contains(st, "pending") {
			continue
		}
		day, ok := anyDay(get("day"))
		if !ok {
			continue
		}
		sum, err := amount.Parse(get("sum"))
		if err != nil {
			in, errIn := amount.Parse(get("in"))
			out, errOut := amount.Parse(get("out"))
			if errIn != nil && errOut != nil {
				continue
			}
			sum = in.Abs() - out.Abs()
		}
		e := Entry{Day: day, Sum: sum, Name: get("name"), IBAN: strings.ReplaceAll(get("iban"), " ", ""), Text: get("text"), Ref: get("ref")}
		if p := get("payer"); p != "" && sum > 0 {
			e.Name = p
		}
		account := ibanIn.FindString(strings.ReplaceAll(get("account"), " ", ""))
		if account == "" {
			account = ibanIn.FindString(strings.ReplaceAll(above, " ", ""))
		}
		if account != "" && len(account) > 22 && account[:2] == "DE" {
			account = account[:22]
		}
		if by[account] == nil {
			by[account] = &Statement{IBAN: account}
			order = append(order, account)
		}
		by[account].Entries = append(by[account].Entries, e)
	}
	var out []Statement
	for _, a := range order {
		out = append(out, *by[a])
	}
	if len(out) == 0 {
		return nil, ErrUnknown
	}
	return out, nil
}

func anyDay(s string) (sales.Day, bool) {
	if len(s) > 10 && (s[10] == ' ' || s[10] == 'T') {
		s = s[:10]
	}
	for _, f := range []string{"02.01.2006", "02.01.06", time.DateOnly, "02/01/2006", "02-01-2006"} {
		if t, err := time.Parse(f, s); err == nil {
			return sales.DayOf(t), true
		}
	}
	return sales.Day{}, false
}
