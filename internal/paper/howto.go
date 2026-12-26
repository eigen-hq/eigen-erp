package paper

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

//go:embed howto.html
var howtoHTML string

var howto = template.Must(template.New("howto").Funcs(template.FuncMap{
	"iban": iban,
	"join": func(l []string) string { return listed(l) },
}).Parse(howtoHTML))

// Howto is how a company handles its papers, as the tax office wants it written down
// (Verfahrensdokumentation, GoBD 10.1). It is German for every company: that is the language the
// tax office reads. What it says about the program is in howto.html, what is special about the
// company comes from its settings.
type Howto struct {
	Version int
	Day     sales.Day
	// App and Release say which program wrote it, URL where it runs.
	App, Release, URL string
	Seller            sales.Seller
	Small             bool   // no VAT (§ 19 UStG)
	Every             string // month, quarter or never
	Later             bool
	Paid              bool // VAT is owed once customers have paid
	Start             string
	Advisor           HowtoAdvisor
	// Readers see the books and change nothing.
	Admins, Keepers, Readers []string
	Model                    bool // a model reads papers
	Mailboxes                []string
	Answers                  string // the address whose mail from customers the app reads
	Accounts                 []HowtoAccount
	Invoice, Quote           string // patterns of numbers
	XRechnung                bool
	Days                     int
	Reminders                []HowtoStep
	Contracts                bool // what goes out without asking
	Remind                   bool
	Ask                      bool
	Months                   bool
	Hours                    []string // other apps hours come from
	History                  []HowtoEdition
}

// HowtoAdvisor is the tax advisor.
type HowtoAdvisor struct {
	Name, Email, Chart string
}

// HowtoAccount is a bank account.
type HowtoAccount struct {
	Name string `json:"name"`
	IBAN string `json:"iban"`
}

// HowtoStep is a reminder.
type HowtoStep struct {
	After, Days int
	Interest    bool
	Fee         amount.Cents
}

// Text is what a step says.
func (s HowtoStep) Text() string {
	t := fmt.Sprintf("%d Tage danach, neue Frist %d Tage", s.After, s.Days)
	if s.Interest {
		t += ", mit Verzugszinsen und der Pauschale von 40 Euro für Firmen"
	}
	if s.Fee > 0 {
		t += ", mit " + s.Fee.Text("de", "EUR") + " Gebühr"
	}
	return t
}

// HowtoEdition is one version and what was new in it.
type HowtoEdition struct {
	Version int
	Day     sales.Day
	Changed []string
}

// HowtoText is the fingerprint of what the document says about the program. When the program works in
// another way, its text is another one, and every company gets a new version.
func HowtoText() string {
	h := sha256.Sum256([]byte(howtoHTML))
	return hex.EncodeToString(h[:6])
}

// PDF writes it down.
func (h Howto) PDF(look Look) ([]byte, error) {
	var html bytes.Buffer
	s := h.Seller
	if err := howto.Execute(&html, struct {
		Howto
		Logo, Color string
		Foot        [][]string
	}{h, look.Logo, cmp.Or(look.Color, "#17181c"), [][]string{
		filled(s.Name, s.Street, strings.TrimSpace(s.Zip+" "+s.City)),
		filled(label("Steuernummer", s.TaxNumber), label("USt-IdNr.", s.VatID), s.Register),
		filled(fmt.Sprintf("Fassung %d vom %s", h.Version, h.Day.Text("de")), "Geschrieben von "+h.App),
	}}); err != nil {
		return nil, err
	}
	return render(html.String(), look, "Verfahrensdokumentation", s.Name, "de", h.Day.Time, nil)
}

func listed(l []string) string {
	if len(l) < 2 {
		return strings.Join(l, "")
	}
	return strings.Join(l[:len(l)-1], ", ") + " und " + l[len(l)-1]
}
