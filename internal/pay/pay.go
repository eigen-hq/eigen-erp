// Package pay makes payments easy to carry out: the code a banking app scans, and the file a bank
// takes with many transfers at once. Money itself only moves when a person confirms it at their
// bank.
package pay

import (
	"encoding/xml"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
)

var errIBAN = errors.New("not an IBAN")

// IBAN cleans an IBAN and checks its two check digits.
func IBAN(s string) (string, error) {
	s = strings.ToUpper(strings.NewReplacer(" ", "", "\u00a0", "", "-", "").Replace(s))
	if len(s) < 15 || len(s) > 34 || s[:2] == "DE" && len(s) != 22 {
		return s, errIBAN
	}
	var n strings.Builder
	for _, r := range s[4:] + s[:4] {
		switch {
		case r >= '0' && r <= '9':
			n.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			fmt.Fprint(&n, int(r-'A')+10)
		default:
			return s, errIBAN
		}
	}
	v, ok := new(big.Int).SetString(n.String(), 10)
	if !ok || v.Mod(v, big.NewInt(97)).Int64() != 1 {
		return s, errIBAN
	}
	return s, nil
}

// GiroCode is what the QR code of a transfer says (EPC069-12), which every German banking app
// reads.
func GiroCode(name, iban, bic string, sum amount.Cents, text string) (string, error) {
	iban, err := IBAN(iban)
	if err != nil {
		return "", err
	}
	if sum <= 0 || sum > 99999999999 || name == "" {
		return "", errors.New("nothing to pay")
	}
	one := func(s string) string { return strings.Join(strings.Fields(s), " ") } // a line each: a break would start the next field
	return strings.Join([]string{"BCD", "002", "1", "SCT", one(bic), cut(one(name), 70), iban, "EUR" + sum.Decimal(), "", "", cut(one(text), 140)}, "\n"), nil
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

// A Transfer is one payment to someone.
type Transfer struct {
	// ID comes back on the bank statement, so the payment is recognized there.
	ID, Name, IBAN, BIC, Text string
	Sum                       amount.Cents
}

// Order is a file of transfers from one account.
type Order struct {
	ID, Name, IBAN, BIC string
	Made, On            time.Time
	Transfers           []Transfer
}

var notSEPA = regexp.MustCompile(`[^A-Za-z0-9/\-?:().,'+ ]`)

// plain keeps the letters every bank takes.
func plain(s string, n int) string {
	s = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "Ä", "Ae", "Ö", "Oe", "Ü", "Ue", "ß", "ss", "&", "+", "é", "e", "è", "e", "á", "a", "à", "a", "ç", "c", "\n", " ").Replace(s)
	return cut(strings.TrimSpace(notSEPA.ReplaceAllString(s, " ")), n)
}

type acct struct {
	IBAN string `xml:"Id>IBAN"`
}
type agent struct {
	BIC   string `xml:"FinInstnId>BICFI,omitempty"`
	Other string `xml:"FinInstnId>Othr>Id,omitempty"`
}

func bank(bic string) agent {
	if bic == "" {
		return agent{Other: "NOTPROVIDED"}
	}
	return agent{BIC: bic}
}

type creditTransfer struct {
	ID     string `xml:"PmtId>EndToEndId"`
	Amount struct {
		Currency string `xml:"Ccy,attr"`
		Value    string `xml:",chardata"`
	} `xml:"Amt>InstdAmt"`
	Agent *agent `xml:"CdtrAgt,omitempty"`
	Name  string `xml:"Cdtr>Nm"`
	Acct  acct   `xml:"CdtrAcct"`
	Text  string `xml:"RmtInf>Ustrd,omitempty"`
}

type orderXML struct {
	XMLName xml.Name `xml:"urn:iso:std:iso:20022:tech:xsd:pain.001.001.09 Document"`
	Header  struct {
		ID    string `xml:"MsgId"`
		Made  string `xml:"CreDtTm"`
		Count int    `xml:"NbOfTxs"`
		Sum   string `xml:"CtrlSum"`
		Name  string `xml:"InitgPty>Nm"`
	} `xml:"CstmrCdtTrfInitn>GrpHdr"`
	Info struct {
		ID        string           `xml:"PmtInfId"`
		Method    string           `xml:"PmtMtd"`
		Batch     bool             `xml:"BtchBookg"`
		Count     int              `xml:"NbOfTxs"`
		Sum       string           `xml:"CtrlSum"`
		Service   string           `xml:"PmtTpInf>SvcLvl>Cd"`
		On        string           `xml:"ReqdExctnDt>Dt"`
		Name      string           `xml:"Dbtr>Nm"`
		Acct      acct             `xml:"DbtrAcct"`
		Agent     agent            `xml:"DbtrAgt"`
		Charges   string           `xml:"ChrgBr"`
		Transfers []creditTransfer `xml:"CdtTrfTxInf"`
	} `xml:"CstmrCdtTrfInitn>PmtInf"`
}

// SEPA writes the file (pain.001.001.09), to upload at the bank or open in a banking program.
func SEPA(o Order) ([]byte, error) {
	from, err := IBAN(o.IBAN)
	if err != nil {
		return nil, fmt.Errorf("own account: %w", err)
	}
	if len(o.Transfers) == 0 {
		return nil, errors.New("no transfers")
	}
	var x orderXML
	var sum amount.Cents
	for _, t := range o.Transfers {
		to, err := IBAN(t.IBAN)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", t.Name, err)
		}
		if t.Sum <= 0 {
			return nil, fmt.Errorf("%s: nothing to pay", t.Name)
		}
		sum += t.Sum
		c := creditTransfer{ID: plain(t.ID, 35), Name: plain(t.Name, 70), Acct: acct{to}, Text: plain(t.Text, 140)}
		c.Amount.Currency, c.Amount.Value = "EUR", t.Sum.Decimal()
		if t.BIC != "" {
			a := bank(t.BIC)
			c.Agent = &a
		}
		x.Info.Transfers = append(x.Info.Transfers, c)
	}
	h, p := &x.Header, &x.Info
	h.ID, h.Made, h.Count, h.Sum, h.Name = plain(o.ID, 35), o.Made.UTC().Format("2006-01-02T15:04:05Z"), len(o.Transfers), sum.Decimal(), plain(o.Name, 70)
	p.ID, p.Method, p.Batch, p.Count, p.Sum, p.Service = plain(o.ID, 35), "TRF", false, len(o.Transfers), sum.Decimal(), "SEPA"
	p.On, p.Name, p.Acct, p.Agent, p.Charges = o.On.Format(time.DateOnly), plain(o.Name, 70), acct{from}, bank(o.BIC), "SLEV"
	b, err := xml.MarshalIndent(x, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), b...), nil
}
