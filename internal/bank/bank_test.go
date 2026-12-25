package bank

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-erp/internal/sales"
)

const camt = `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.08"><BkToCstmrStmt><Stmt>
<Acct><Id><IBAN>DE02120300000000202051</IBAN></Id></Acct>
<Bal><Tp><CdOrPrtry><Cd>OPBD</Cd></CdOrPrtry></Tp><Amt Ccy="EUR">100.00</Amt><CdtDbtInd>CRDT</CdtDbtInd><Dt><Dt>2026-12-01</Dt></Dt></Bal>
<Bal><Tp><CdOrPrtry><Cd>CLBD</Cd></CdOrPrtry></Tp><Amt Ccy="EUR">2100.5</Amt><CdtDbtInd>CRDT</CdtDbtInd><Dt><Dt>2026-12-23</Dt></Dt></Bal>
<Ntry><Amt Ccy="EUR">2042.08</Amt><CdtDbtInd>CRDT</CdtDbtInd><Sts><Cd>BOOK</Cd></Sts><BookgDt><Dt>2026-12-22</Dt></BookgDt><AddtlNtryInf>Gutschrift</AddtlNtryInf>
<NtryDtls><TxDtls><Refs><EndToEndId>NOTPROVIDED</EndToEndId></Refs><RltdPties><Dbtr><Pty><Nm>Baeckerei Mueller GmbH</Nm></Pty></Dbtr><DbtrAcct><Id><IBAN>DE89370400440532013000</IBAN></Id></DbtrAcct></RltdPties>
<RmtInf><Ustrd>Rechnung 2026-0042</Ustrd></RmtInf></TxDtls></NtryDtls></Ntry>
<Ntry><Amt Ccy="EUR">41.58</Amt><CdtDbtInd>DBIT</CdtDbtInd><Sts>BOOK</Sts><BookgDt><Dt>2026-12-23</Dt></BookgDt>
<NtryDtls><TxDtls><RltdPties><Cdtr><Nm>Telekom</Nm></Cdtr></RltdPties><RmtInf><Ustrd>Festnetz</Ustrd><Ustrd>Dezember</Ustrd></RmtInf></TxDtls></NtryDtls></Ntry>
<Ntry><Amt Ccy="EUR">9.00</Amt><CdtDbtInd>DBIT</CdtDbtInd><Sts>PDNG</Sts><BookgDt><Dt>2026-12-24</Dt></BookgDt></Ntry>
</Stmt></BkToCstmrStmt></Document>`

const mt940 = ":20:STARTUMS\r\n:25:DE02120300000000202051\r\n:28C:0\r\n:60F:C261201EUR100,\r\n:61:2612221222CR2042,08NMSCNONREF\r\n:86:166?00GUTSCHR. UEBERW.?20EREF+R-77?21SVWZ+Rechnung 2026-?220042?31DE89370400440532013000?32Baeckerei Muell?33er GmbH\r\n:61:2701021230D41,5NDDTNONREF\r\n:86:105?00LASTSCHRIFT?20SVWZ+Festnetz?32Telekom\r\n:62F:C261223EUR2100,5\r\n-\r\n"

func check(t *testing.T, name string, s Statement) {
	t.Helper()
	if s.IBAN != "DE02120300000000202051" || len(s.Entries) != 2 {
		t.Fatalf("%s: %+v", name, s)
	}
	a, b := s.Entries[0], s.Entries[1]
	if a.Sum != 204208 || a.Day != sales.On(2026, 12, 22) || a.Name != "Baeckerei Mueller GmbH" || a.IBAN != "DE89370400440532013000" || a.Text != "Rechnung 2026-0042" {
		t.Errorf("%s: %+v", name, a)
	}
	if b.Sum >= 0 || b.Name != "Telekom" || b.ID == a.ID || b.ID == "" {
		t.Errorf("%s: %+v", name, b)
	}
}

func TestCAMT(t *testing.T) {
	got, err := Read([]byte(camt))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "camt", got[0])
	if got[0].Balance != 210050 || got[0].BalanceDay != sales.On(2026, 12, 23) {
		t.Errorf("balance %+v", got[0])
	}
	// What was charged in another currency goes into the text, and it stays the same movement.
	abroad, err := Read([]byte(strings.Replace(camt, "<TxDtls><RltdPties><Cdtr><Nm>Telekom", `<TxDtls><AmtDtls><InstdAmt><Amt Ccy="USD">45.00</Amt></InstdAmt></AmtDtls><RltdPties><Cdtr><Nm>Telekom`, 1)))
	if e, old := abroad[0].Entries[1], got[0].Entries[1]; err != nil || e.ID != old.ID || e.Text != old.Text+" USD 45.00" {
		t.Errorf("%v: %+v", err, e)
	}
	var z bytes.Buffer
	w := zip.NewWriter(&z)
	f, _ := w.Create("a.xml")
	f.Write([]byte(camt))
	w.Close()
	zipped, err := Read(z.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if zipped[0].Entries[0].ID != got[0].Entries[0].ID {
		t.Error("the same movement has two IDs")
	}
}

func TestMT940(t *testing.T) {
	got, err := Read([]byte(mt940))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "mt940", got[0])
	if e := got[0].Entries[0]; e.Ref != "R-77" {
		t.Errorf("ref %q", e.Ref)
	}
	if e := got[0].Entries[1]; e.Day != sales.On(2026, 12, 30) || e.Sum != -4150 {
		t.Errorf("booked in the old year: %+v", e)
	}
	if got[0].Balance != 210050 {
		t.Errorf("balance %d", got[0].Balance)
	}
}

func TestCSV(t *testing.T) {
	for name, s := range map[string]string{
		"sparkasse": "\"Auftragskonto\";\"Buchungstag\";\"Valutadatum\";\"Buchungstext\";\"Verwendungszweck\";\"Beguenstigter/Zahlungspflichtiger\";\"Kontonummer/IBAN\";\"Betrag\";\"Waehrung\";\"Info\"\n" +
			"\"DE02120300000000202051\";\"22.12.26\";\"22.12.26\";\"GUTSCHRIFT\";\"Rechnung 2026-0042\";\"Baeckerei Mueller GmbH\";\"DE89370400440532013000\";\"2.042,08\";\"EUR\";\"Umsatz gebucht\"\n" +
			"\"DE02120300000000202051\";\"23.12.26\";\"23.12.26\";\"LASTSCHRIFT\";\"Festnetz\";\"Telekom\";\"\";\"-41,58\";\"EUR\";\"Umsatz gebucht\"\n",
		"dkb": "\"Girokonto\";\"DE02120300000000202051\"\n\"\"\n\"Buchungsdatum\";\"Wertstellung\";\"Status\";\"Zahlungspflichtige*r\";\"Zahlungsempfänger*in\";\"Verwendungszweck\";\"Umsatztyp\";\"IBAN\";\"Betrag (€)\";\"Kundenreferenz\"\n" +
			"\"22.12.26\";\"22.12.26\";\"Gebucht\";\"Baeckerei Mueller GmbH\";\"Studio Nord\";\"Rechnung 2026-0042\";\"Eingang\";\"DE89370400440532013000\";\"2.042,08\";\"\"\n" +
			"\"23.12.26\";\"23.12.26\";\"Gebucht\";\"Studio Nord\";\"Telekom\";\"Festnetz\";\"Ausgang\";\"\";\"-41,58\";\"\"\n" +
			"\"24.12.26\";\"\";\"Vorgemerkt\";\"\";\"Shell\";\"\";\"Ausgang\";\"\";\"-60\";\"\"\n",
	} {
		got, err := Read([]byte(s))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		check(t, name, got[0])
	}
	if _, err := Read([]byte("Dear all,\nthis is a letter, not a table; really.\n")); err == nil {
		t.Error("a letter was read as a statement")
	}
}

func TestTwinsStayTwo(t *testing.T) {
	got, err := Read([]byte("Datum;Name;Verwendungszweck;Betrag\n01.12.2026;Bäcker;Kaffee;-3,20\n01.12.2026;Bäcker;Kaffee;-3,20\n"))
	if err != nil || len(got[0].Entries) != 2 || got[0].Entries[0].ID == got[0].Entries[1].ID {
		t.Errorf("%v %+v", err, got)
	}
}
