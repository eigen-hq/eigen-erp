package fints

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/bank"
)

// Fake is a bank without a network: the example has its account there, and the tests go through what real ones do.
type Fake struct {
	Number, User, PIN string
	Accounts          []Account
	// Moves are the movements of an account, by its IBAN, oldest first.
	Moves map[string][]bank.Entry
	Now   func() time.Time

	Push  bool     // the yes comes in the app, otherwise a TAN is typed
	TAN   string   // the right one
	Polls int      // how often the app was not opened yet
	Media []string // the phones; empty when the bank does not ask
	XML   bool     // CAMT instead of MT940
	Page  int      // how many movements fit on a page; 0 for all
	Old   bool     // knows only the account numbers of before, and wants the currency with it
	Asks  bool     // wants a yes though it was given
	Shy   bool     // says that statements take no yes, and then wants one

	Known bool     // the yes was given
	Heard []string // the orders that came in

	mu    sync.Mutex
	wrong int
	n     int
	open  map[string]*visit
}

type visit struct {
	last  int
	yes   string // what waits for one: a reference
	polls int
	ok    bool
}

type said struct{ message, orders, rest string }

func (s *said) add(code, text string, more ...string) {
	s.orders += "+" + join(append([]string{code, "", text}, more...)...)
}

// RoundTrip answers as the bank.
func (f *Fake) RoundTrip(r *http.Request) (*http.Response, error) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := base64.StdEncoding.EncodeToString([]byte(f.answer(raw)))
	return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Header: http.Header{}, Body: io.NopCloser(strings.NewReader(out)), Request: r}, nil
}

func (f *Fake) answer(raw []byte) string {
	wire, err := base64.StdEncoding.DecodeString(string(raw))
	if err != nil {
		return f.no("0", 1, "9110", "Falsche Segmentzusammenstellung")
	}
	l, err := parse(wire, 0)
	if err != nil || len(l) < 7 || l[0].Kind != "HNHBK" || l[0].part(0, 0) != fmt.Sprintf("%012d", len(wire)) || l[len(l)-1].Kind != "HNHBS" {
		return f.no("0", 1, "9110", "Falsche Segmentzusammenstellung")
	}
	a := answer(l)
	id, n := l[0].part(2, 0), l[0].part(3, 0)
	at, _ := strconv.Atoi(n)
	head, sign := a.of("HNSHK")[0], a.of("HNSHA")[0]
	if head.part(2, 0) != sign.part(0, 0) {
		return f.no(id, at, "9110", "Falsche Segmentzusammenstellung")
	}
	switch {
	case f.wrong >= 3:
		return f.no(id, at, "9930", "Ihr Zugang ist gesperrt. Bitte wenden Sie sich an Ihre Bank.")
	case head.part(10, 2) != f.User || sign.part(2, 0) != f.PIN:
		f.wrong++
		return f.no(id, at, "9942", "PIN ungültig")
	}
	f.wrong = 0
	v := f.open[id]
	if id == "0" {
		f.n++
		id, v = "D"+strconv.Itoa(f.n), &visit{}
		if f.open == nil {
			f.open = map[string]*visit{}
		}
		f.open[id] = v
	} else if v == nil || at != v.last+1 {
		return f.no(id, at, "9800", "Dialog abgebrochen")
	}
	v.last = at
	s := &said{message: "0010::Nachricht entgegengenommen."}
	// Each order, and whether a request for a yes goes with it.
	orders := l[4 : len(l)-2]
	for i, o := range orders {
		f.Heard = append(f.Heard, o.Kind)
		strong := i+1 < len(orders) && orders[i+1].Kind == "HKTAN"
		f.order(v, s, o, strong || o.Kind == "HKTAN", head.part(1, 0), sign.part(2, 1))
		if strings.Contains(s.orders, "+9") {
			s.message = "9050::Die Nachricht enthält Fehler."
			break
		}
	}
	if s.orders == "" {
		s.orders = "+0020::Auftrag ausgeführt."
	}
	return envelope(id, at, "HIRMG:3:2+"+s.message+"'HIRMS:4:2:3"+s.orders+"'"+s.rest)
}

func (f *Fake) order(v *visit, s *said, o segment, strong bool, method, tan string) {
	mine := "962"
	if f.Push {
		mine = "923"
	}
	switch o.Kind {
	case "HKVVB":
		if o.part(3, 0) != f.Number {
			s.add("9078", "Das Kundenprodukt ist nicht registriert.")
			return
		}
		if o.part(0, 0) == "0" {
			s.rest += f.about(mine)
		}
		s.add("3920", "Zugelassene Zwei-Schritt-Verfahren für den Benutzer.", mine)
		if method != oneStep && !strong {
			s.add("9075", "Starke Kundenauthentifizierung notwendig.")
		}
	case "HKSYN":
		s.rest += "HISYN:7:4:5+SYSTEM?+1'"
	case "HKTAN":
		f.tan(v, s, o, method, mine, tan)
	case "HKSPA":
		if !v.ok {
			s.add("9010", "Nicht angemeldet.")
			return
		}
		s.rest += "HISPA:5:1:3"
		for _, k := range f.Accounts {
			s.rest += "+" + join("J", k.IBAN, k.BIC, k.Number, k.Sub, "280", k.Bank)
		}
		s.rest += "'"
	case "HKTAB":
		s.rest += "HITAB:5:5:3+0"
		for _, m := range f.Media {
			s.rest += "+" + join("A", "1", "", "", "", "", "", "", "", "", "", "", "", m, "", "")
		}
		s.rest += "'"
	case "HKKAZ", "HKCAZ":
		if !v.ok {
			s.add("9010", "Nicht angemeldet.")
			return
		}
		if f.Shy && !strong {
			s.add("9075", "Starke Kundenauthentifizierung notwendig.")
			return
		}
		f.statements(s, o)
	}
}

func (f *Fake) tan(v *visit, s *said, o segment, method, mine, tan string) {
	if method != mine {
		s.add("9110", "Verfahren nicht zugelassen.")
		return
	}
	version := 6
	if f.Push {
		version = 7
	}
	hitan := func(ref string) {
		s.rest += fmt.Sprintf("HITAN:9:%d:5+%s++%s+%s'", version, o.part(0, 0), plain(ref), plain("Bitte bestätige den <b>Zugriff auf deine Konten</b>.<br>Es wird nichts überwiesen."))
	}
	switch o.part(0, 0) {
	case "4":
		if about := o.part(1, 0); about != "HKIDN" && about != "HKTAB" {
			if !f.Shy {
				s.add("3076", "Keine starke Authentifizierung erforderlich.")
				hitan("noref")
			}
			return
		}
		if len(f.Media) > 0 && !slices.Contains(f.Media, o.part(10, 0)) && o.part(10, 0) != "noref" {
			s.add("9010", "Das TAN-Medium ist nicht bekannt.")
			return
		}
		if f.Known && !f.Asks || o.part(1, 0) == "HKTAB" {
			s.add("3076", "Keine starke Authentifizierung erforderlich.")
			hitan("noref")
			f.enter(v, s)
			return
		}
		f.n++
		v.yes, v.polls = "ref:"+strconv.Itoa(f.n), f.Polls
		if f.Push {
			s.add("3955", "Bitte Auftrag in Ihrer App freigeben.")
		} else {
			s.add("0030", "Auftrag empfangen - Sicherheitsfreigabe erforderlich")
		}
		hitan(v.yes)
	case "2", "S":
		switch {
		case v.yes == "" || o.part(4, 0) != v.yes || (o.part(0, 0) == "S") != f.Push:
			s.add("9110", "Auftragsreferenz unbekannt.")
		case f.Push && v.polls != 0:
			v.polls--
			s.add("3956", "Freigabe noch nicht erteilt.")
			hitan(v.yes)
		case !f.Push && tan != f.TAN:
			s.add("9941", "TAN ungültig")
			v.yes = ""
		default:
			f.Known, v.yes = true, ""
			f.enter(v, s)
		}
	}
}

func (f *Fake) enter(v *visit, s *said) {
	v.ok = true
	s.rest += "HIUPA:10:4:4+" + plain(f.User) + "+3+0'"
	for _, k := range f.Accounts {
		iban, sub := k.IBAN, k.Sub
		if f.Old {
			iban, sub = "", ""
		}
		s.rest += "HIUPD:11:6:4+" + join(k.Number, sub, "280", k.Bank) + "+" + plain(iban) + "+" + plain(f.User) + "+1+EUR+Tischlerei Sommer GmbH++" + plain(k.Name) + "++HKSPA:1+HKKAZ:1+HKCAZ:1'"
	}
}

// about is what the bank says about itself.
func (f *Fake) about(mine string) string {
	version, medium := 6, "0"
	if len(f.Media) > 0 {
		medium = "2"
	}
	out := "HIBPA:5:3:4+78+280:" + f.Accounts[0].Bank + "+Musterbank+1+1+300'"
	if f.Old {
		out += "HIKAZS:6:5:4+1+1+90:J:N'"
	} else {
		out += "HIKAZS:6:6:4+1+1+1+365:J:N'HIKAZS:7:7:4+1+1+1+365:J:N'"
	}
	if f.XML {
		out += "HICAZS:8:1:4+1+1+1+365:N:N:" + plain("urn:iso:std:iso:20022:tech:xsd:camt.052.001.08") + "'"
	}
	out += "HIPINS:12:1:4+1+1+1+5:20:6:Anmeldename::HKTAN:N:HKSPA:N:HKTAB:N:HKKAZ:" + map[bool]string{true: "N", false: "J"}[f.Shy] + ":HKCAZ:J'"
	one := func(id, zka, name string, more ...string) string {
		return ":" + join(append([]string{id, "2", "ID" + id, zka, "", name, "6", "1", "Freigabe", "2048", "J", "1", "N", "0", "0", "N", "N", "00", medium, "N", "1"}, more...)...)
	}
	list := "N:N:0"
	if f.Push {
		version = 7
		list += one("923", "Decoupled", "BestätigungsApp", "60", "2", "2", "J", "N")
	} else {
		list += one("962", "HHD", "chipTAN")
	}
	return out + fmt.Sprintf("HITABS:13:5:4+1+1+1'HITANS:14:%d:4+1+1+1+%s'", version, list)
}

func (f *Fake) statements(s *said, o segment) {
	from, to, on := o.part(2, 0), o.part(3, 0), o.part(5, 0)
	k := Account{}
	number, iban := o.part(0, 0), ""
	if o.Kind == "HKCAZ" || o.Version == 7 {
		number, iban = o.part(0, 2), o.part(0, 0)
	}
	if o.Kind == "HKCAZ" {
		from, to, on = o.part(3, 0), o.part(4, 0), o.part(6, 0)
	}
	for _, x := range f.Accounts {
		if x.Number == number && (iban == "" || x.IBAN == iban) {
			k = x
		}
	}
	if k.IBAN == "" || f.Old && o.part(0, 1) != "EUR" {
		s.add("9160", "Nicht belegt.")
		return
	}
	var l []bank.Entry
	var before, after int64
	for _, e := range f.Moves[k.IBAN] {
		switch day := strings.ReplaceAll(e.Day.String(), "-", ""); {
		case day < from:
			before += int64(e.Sum)
		case day <= to && day <= f.Now().Format("20060102"):
			l = append(l, e)
		}
	}
	start, _ := strconv.Atoi(on)
	for _, e := range l[:start] {
		before += int64(e.Sum)
	}
	l = l[start:]
	if f.Page > 0 && len(l) > f.Page {
		l = l[:f.Page]
		s.add("3040", "Es liegen weitere Informationen vor.", strconv.Itoa(start+f.Page))
	}
	after = before
	for _, e := range l {
		after += int64(e.Sum)
	}
	if len(l) == 0 {
		s.add("3010", "Es liegen keine Umsätze vor.")
		return
	}
	s.add("0020", "Auftrag ausgeführt.")
	last := l[len(l)-1].Day.String()
	if o.Kind == "HKCAZ" {
		s.rest += "HICAZ:5:1:3+" + k.full() + "+" + plain("urn:iso:std:iso:20022:tech:xsd:camt.052.001.08") + "+" + binary(camt(k.IBAN, last, after, l)) + "'"
		return
	}
	s.rest += "HIKAZ:5:" + strconv.Itoa(o.Version) + ":3+" + binary(swift(k, l[0].Day.String(), last, before, after, l)) + "'"
}

func (f *Fake) no(dialog string, n int, code, text string) string {
	return envelope(dialog, n, "HIRMG:3:2+9050::Die Nachricht enthält Fehler.'HIRMS:4:2:3+"+join(code, "", text)+"'")
}

func envelope(dialog string, n int, in string) string {
	return fmt.Sprintf("HNHBK:1:3+000000000000+300+%s+%d'HNVSK:998:3+PIN:2+998+1+2::0'HNVSD:999:1+%s'HNHBS:5:1+%d'", plain(dialog), n, binary(in), n)
}

func side(sum int64) (string, int64) {
	if sum < 0 {
		return "D", -sum
	}
	return "C", sum
}

func swift(k Account, first, last string, before, after int64, l []bank.Entry) string {
	var b bytes.Buffer
	day := func(s string) string { return strings.ReplaceAll(s, "-", "")[2:] }
	money := func(n int64) string { return fmt.Sprintf("%d,%02d", n/100, n%100) }
	s, n := side(before)
	fmt.Fprintf(&b, "\r\n:20:STARTUMSE\r\n:25:%s/%s\r\n:28C:00000/001\r\n:60F:%s%sEUR%s\r\n", k.Bank, k.Number, s, day(first), money(n))
	for _, e := range l {
		s, n := side(int64(e.Sum))
		d := day(e.Day.String())
		fmt.Fprintf(&b, ":61:%s%s%s%sN166NONREF\r\n:86:166?00%s", d, d[2:], s, money(n), latin(e.Reason))
		text := latin("SVWZ+" + e.Text)
		for i := 0; len(text) > 0 && i < 10; i++ {
			c := min(27, len(text))
			fmt.Fprintf(&b, "\r\n?%d%s", 20+i, text[:c])
			text = text[c:]
		}
		if e.IBAN != "" {
			fmt.Fprintf(&b, "\r\n?31%s", e.IBAN)
		}
		fmt.Fprintf(&b, "\r\n?32%s\r\n", latin(e.Name))
	}
	s, n = side(after)
	fmt.Fprintf(&b, ":62F:%s%sEUR%s\r\n-", s, day(last), money(n))
	return b.String()
}

// latin is a text in the letters of the wire.
func latin(s string) string {
	var out []byte
	for _, r := range s {
		if r > 0xff {
			r = '-'
		}
		out = append(out, byte(r))
	}
	return string(out)
}

func camt(iban, last string, after int64, l []bank.Entry) string {
	var b strings.Builder
	esc := func(s string) string { return strings.NewReplacer("&", "&amp;", "<", "&lt;").Replace(s) }
	ind := map[string]string{"C": "CRDT", "D": "DBIT"}
	s, n := side(after)
	fmt.Fprintf(&b, `<?xml version="1.0" encoding="UTF-8"?><Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.052.001.08"><BkToCstmrAcctRpt><Rpt><Acct><Id><IBAN>%s</IBAN></Id></Acct><Bal><Tp><CdOrPrtry><Cd>CLBD</Cd></CdOrPrtry></Tp><Amt Ccy="EUR">%d.%02d</Amt><CdtDbtInd>%s</CdtDbtInd><Dt><Dt>%s</Dt></Dt></Bal>`, iban, n/100, n%100, ind[s], last)
	for _, e := range l {
		s, n := side(int64(e.Sum))
		who, acct := "Dbtr", "DbtrAcct"
		if s == "D" {
			who, acct = "Cdtr", "CdtrAcct"
		}
		fmt.Fprintf(&b, `<Ntry><Amt Ccy="EUR">%d.%02d</Amt><CdtDbtInd>%s</CdtDbtInd><Sts><Cd>BOOK</Cd></Sts><BookgDt><Dt>%s</Dt></BookgDt><NtryDtls><TxDtls><RltdPties><%s><Pty><Nm>%s</Nm></Pty></%s>`, n/100, n%100, ind[s], e.Day, who, esc(e.Name), who)
		if e.IBAN != "" {
			fmt.Fprintf(&b, `<%s><Id><IBAN>%s</IBAN></Id></%s>`, acct, e.IBAN, acct)
		}
		fmt.Fprintf(&b, `</RltdPties><RmtInf><Ustrd>%s</Ustrd></RmtInf></TxDtls></NtryDtls><AddtlNtryInf>%s</AddtlNtryInf></Ntry>`, esc(e.Text), esc(e.Reason))
	}
	b.WriteString(`</Rpt></BkToCstmrAcctRpt></Document>`)
	return b.String()
}
