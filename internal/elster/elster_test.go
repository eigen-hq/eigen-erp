package elster

import (
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-erp/internal/vat"
)

// Every Land writes its tax numbers another way; the website wants them all the same.
func TestNumber(t *testing.T) {
	for _, x := range [][3]string{
		{"BW", "93815/08152", "2893081508152"}, {"BY", "181/815/08155", "9181081508155"}, {"BE", "21/815/08150", "1121081508150"},
		{"BB", "048/815/08155", "3048081508155"}, {"HB", "75 815 08152", "2475081508152"}, {"HH", "02/815/08156", "2202081508156"},
		{"HE", "013 815 08153", "2613081508153"}, {"MV", "079/815/08151", "4079081508151"}, {"NI", "24/815/08151", "2324081508151"},
		{"NW", "133/8150/8159", "5133081508159"}, {"RP", "22/815/08154", "2722081508154"}, {"SL", "010/815/08182", "1010081508182"},
		{"SN", "201/123/12340", "3201012312340"}, {"ST", "101/815/08154", "3101081508154"}, {"SH", "29/815/08158", "2129081508158"},
		{"TH", "151/815/08156", "4151081508156"}, {"BE", "1121081508150", "1121081508150"},
		{"BE", "133/8150/8159", ""}, {"NW", "21/815/08150", ""}, {"SN", "101/815/08154", ""}, {"BE", "5133081508159", ""}, {"BE", "", ""}, {"", "21/815/08150", ""},
	} {
		got, ok := Number(x[1], x[0])
		if ok != (x[2] != "") || ok && got != x[2] {
			t.Errorf("%s %s: %s %v, want %s", x[0], x[1], got, ok, x[2])
		}
	}
	for zip, land := range map[string]string{"10999": "BE", "14195": "BE", "14467": "BB", "80331": "BY", "50667": "NW", "22767": "HH", "22844": "SH", "21073": "HH", "27570": "HB", "76829": "RP", "89073": "BW", "89231": "BY", "99084": "TH", "01067": "SN", "01968": "BB", "1010": "", "": ""} {
		if got := LandOf(zip); got != land {
			t.Errorf("%s lies in %s, not in %s", zip, land, got)
		}
	}
}

func TestFile(t *testing.T) {
	r := Return{From: sales.On(2026, 10, 1), To: sales.On(2026, 12, 31), Number: "1121081508150", Again: true, Due: -1234, Written: time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC),
		By:    sales.Party{Name: "Holz & Söhne „Eiche“ GmbH", Street: "Kottbusser Straße 1", Zip: "10999", City: "Berlin"},
		Lines: []vat.Line{{Box: vat.SoldFull, Base: 290000, Tax: 55100}, {Box: vat.BoughtEU, Base: 5000, Tax: 950, TaxBox: "47"}, {Box: vat.Back, Tax: 17355}, {Box: vat.SoldEUService, Base: -70000}}}
	raw, err := r.File()
	if err != nil {
		t.Fatal(err)
	}
	want := `<?xml version="1.0" encoding="ISO-8859-15"?>
<Anmeldungssteuern xmlns="http://finkonsens.de/elster/elsteranmeldung/ustva/v2026" version="2026">
  <Erstellungsdatum>20270105</Erstellungsdatum>
  <DatenLieferant>
    <Name>Holz &amp; S` + "\xf6" + `hne &#8222;Eiche&#8220; GmbH</Name>
    <Strasse>Kottbusser Stra` + "\xdf" + `e 1</Strasse>
    <PLZ>10999</PLZ>
    <Ort>Berlin</Ort>
  </DatenLieferant>
  <Steuerfall>
    <Umsatzsteuervoranmeldung>
      <Jahr>2026</Jahr>
      <Zeitraum>44</Zeitraum>
      <Steuernummer>1121081508150</Steuernummer>
      <Kz09>74931</Kz09>
      <Kz10>1</Kz10>
      <Kz21>-700</Kz21>
      <Kz46>50</Kz46>
      <Kz47>9.50</Kz47>
      <Kz66>173.55</Kz66>
      <Kz81>2900</Kz81>
      <Kz83>-12.34</Kz83>
    </Umsatzsteuervoranmeldung>
  </Steuerfall>
</Anmeldungssteuern>
`
	if string(raw) != want {
		t.Errorf("%s", raw)
	}
	r.To, r.From = sales.On(2026, 1, 31), sales.On(2026, 1, 1)
	if raw, _ = r.File(); !strings.Contains(string(raw), "<Zeitraum>01<") {
		t.Errorf("%s", raw)
	}
}
