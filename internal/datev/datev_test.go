package datev

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/accounts"
	"github.com/eigen-hq/eigen-erp/internal/sales"
)

var office = Office{Chart: accounts.SKR04, Advisor: 1001, Client: 456, YearStart: sales.On(2026, 1, 1), Name: "Test", Made: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}

func rows(t *testing.T, b []byte) [][]string {
	t.Helper()
	utf := make([]rune, len(b))
	for i, c := range b {
		utf[i] = rune(c)
	}
	r := csv.NewReader(strings.NewReader(string(utf)))
	r.Comma, r.FieldsPerRecord = ';', -1
	out, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestBookings(t *testing.T) {
	b := Bookings(office, "Dezember 2026", sales.On(2026, 12, 1), sales.On(2026, 12, 31), []Booking{
		{Sum: 204208, Account: 10001, Contra: 4400, Day: sales.On(2026, 12, 4), Paper: "RE 2026_0042", Due: sales.On(2026, 12, 18), Text: `Bäckerei "Müller"; Webseite`, File: GUID("abc")},
		{Sum: -100, Account: 6815, Contra: 70001, Key: "9", Day: sales.On(2026, 12, 5)},
		{Sum: 0},
	})
	got := rows(t, b)
	if len(got) != 4 {
		t.Fatalf("%d rows", len(got))
	}
	if len(got[0]) != 31 || got[0][0] != "EXTF" || got[0][2] != "21" || got[0][12] != "20260101" || got[0][14] != "20261201" {
		t.Errorf("%q", got[0])
	}
	a := got[2]
	if len(a) != 125 || len(got[1]) != 125 {
		t.Fatalf("%d columns, %d headings", len(a), len(got[1]))
	}
	if a[0] != "2042,08" || a[1] != "S" || a[6] != "10001" || a[7] != "4400" || a[9] != "0412" || a[10] != "RE20260042" || a[11] != "181226" || a[13] != `Bäckerei "Müller"; Webseite` || a[19] != `BEDI "`+GUID("abc")+`"` {
		t.Errorf("%q", a)
	}
	if c := got[3]; c[0] != "1,00" || c[1] != "H" || c[8] != "9" {
		t.Errorf("%q", c)
	}
}

func TestContacts(t *testing.T) {
	got := rows(t, Contacts(office, []Contact{{Account: 10001, Party: sales.Party{Name: "Bäckerei Müller GmbH", Street: "Marktplatz 1", Zip: "10115", City: "Berlin", VatID: "DE136695976"}, IBAN: "DE89370400440532013000"}}))
	if len(got) != 3 || len(got[2]) != len(got[1]) || got[2][1] != "Bäckerei Müller GmbH" || got[2][8] != "DE" || got[2][9] != "136695976" || got[2][17] != "10115" {
		t.Errorf("%q", got[2])
	}
}

func TestPapers(t *testing.T) {
	var b bytes.Buffer
	file := func() ([]byte, error) { return []byte("%PDF"), nil }
	if err := Papers(&b, office, "Dezember", []Paper{{GUID("a"), "../Rechnung 1.pdf", file}, {GUID("b"), "Rechnung 1.pdf", file}}); err != nil {
		t.Fatal(err)
	}
	z, _ := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	names := ""
	for _, f := range z.File {
		names += f.Name + "|"
	}
	if names != "Rechnung 1.pdf|Rechnung 1-2.pdf|document.xml|" {
		t.Error(names)
	}
	r, _ := z.File[2].Open()
	x, _ := io.ReadAll(r)
	if !strings.Contains(string(x), `guid="`+GUID("b")+`"`) || !strings.Contains(string(x), `xsi:type="File" name="Rechnung 1-2.pdf"`) {
		t.Error(string(x))
	}
}
