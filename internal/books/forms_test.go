package books

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/ai"
	forms "github.com/eigen-hq/eigen-kit/form"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// What somebody types into a form, and what stands in its fields then. ~ is what was assumed.
func TestASentenceFillsEachForm(t *testing.T) {
	o := newOffice(t)
	for _, n := range []string{"Architekturbüro Weber", "Café Klee", "Küchen Meier", "Müller Bau", "Müller Garten"} {
		do[any](o, "savePartner", fmt.Sprintf(`{"change":{"party":{"name":%q}}}`, n))
	}
	do[any](o, "savePartner", `{"change":{"party":{"name":"Jonas Weber"},"staff":true}}`)
	p := do[ProjectView](o, "saveProject", `{"change":{"name":"Umbau Café","customer":{"name":"Café Klee"},"activities":["Planung","Montage"]}}`).Project
	o.ctx = who.With(t.Context(), who.Person{Sub: "mia", Name: "Mia Sommer", Username: "mia", Admin: true, Lang: "de", Via: who.Page})
	project := fmt.Sprintf("project/%d", p.ID)
	now := time.Now().In(o.Config.Zone)
	on := func(s string) string { return forms.Days(s, now)[0].Last }
	from := func(s string) string { return forms.Days(s, now)[0].First }
	was := func(s string) string { return forms.Past(s, now)[0].First }
	first := now.AddDate(0, 1, 1-now.Day()).Format(time.DateOnly)
	for _, x := range []struct{ form, about, words, want string }{
		{"customer", "", "Café Krume, Marktstraße 5, 53111 Bonn, Frau Klein, info@krume.example", "city=Bonn contact=Frau Klein email=info@krume.example name=Café Krume street=Marktstraße 5 zip=53111"},
		{"customer", "", "Anna Berger, 0171 2345678", "name=Anna Berger phone=0171 2345678"},
		{"customer", "", "Brandt & Partner GmbH in Hamburg, USt-ID DE 123 456 789", "city=Hamburg name=Brandt & Partner GmbH vatId=DE123456789"},
		{"customer", "", "Nordlicht GmbH, Hafenstr. 5, 20457 Hamburg, zahlt in 30 Tagen", "city=Hamburg days=30 name=Nordlicht GmbH street=Hafenstr. 5 zip=20457"},
		// People talk around a name: it is found in what they say, and half a sentence is never one.
		{"customer", "", "Wir haben einen neuen Kunden, die Nordlicht GmbH aus Hamburg, Ansprechpartnerin ist Petra Lund", "city=Hamburg contact=Petra Lund name=Nordlicht GmbH"},
		{"customer", "", "Ab heute arbeiten wir auch für die Bäckerei Sonnenschein in Bonn, da ist Frau Klein zuständig", "city=Bonn contact=Frau Klein name=Bäckerei Sonnenschein"},
		{"customer", "", "Ich hab gestern mit Peter Hansen von der Hansen Logistik GmbH telefoniert, er zahlt immer innerhalb von zwei Wochen", "contact=Peter Hansen days=14 name=Hansen Logistik GmbH"},
		{"customer", "", "Kannst du die Praxis Dr. Winter aufnehmen? Venloer Straße 210, 50823 Köln, Zahlungsziel 10 Tage", "city=Köln days=10 name=Praxis Dr. Winter street=Venloer Straße 210 zip=50823"},
		{"customer", "", "Hallo, hier ist Jan Peters von Peters Bedachungen GmbH & Co. KG. Unsere Adresse: Am Hafen 7, 24103 Kiel", "city=Kiel contact=Jan Peters name=Peters Bedachungen GmbH & Co. KG street=Am Hafen 7 zip=24103"},
		{"customer", "", "Frau Berger möchte bei uns Kundin werden, wohnt in der Lindenstraße 8, 53111 Bonn", "city=Bonn name=Frau Berger street=Lindenstraße 8 zip=53111"},
		{"customer", "", "der neue kunde ist die tischlerei holzwurm gmbh aus berlin", "city=Berlin name=Tischlerei Holzwurm GmbH"},
		{"customer", "", "Autohaus Becker e.K., Siegen, Frau Becker, Skonto 3 % bei 7 Tagen", "city=Siegen contact=Frau Becker name=Autohaus Becker e.K. note=Skonto 3 % bei 7 Tagen"},
		{"customer", "", "Gemeinde Wachtberg, Rathausstraße 34, 53343 Wachtberg", "city=Wachtberg name=Gemeinde Wachtberg street=Rathausstraße 34 zip=53343"},
		{"customer", "", "Please create a customer for Tom Baker from Baker & Co in Dublin, they pay within 30 days", "city=Dublin contact=Tom Baker days=30 name=Baker & Co"},
		{"customer", "", "Wir haben einen neuen Kunden bekommen", ""},
		{"customer", "", "Frau Klein von der Bäckerei Sonnenschein in Bonn", "city=Bonn contact=Frau Klein name=Bäckerei Sonnenschein"},
		{"customer", "", "Mister Olaf Brandt from Dublin", "city=Dublin name=Mister Olaf Brandt"},
		{"customer", "", "Nordlicht GmbH in Hamburg, contact is Mister Olaf Brandt, pays in 30 days", "city=Hamburg contact=Mister Olaf Brandt days=30 name=Nordlicht GmbH"},
		{"customer", "", "New customer Nordlicht from Hamburg, Mister Olaf Brandt, pays in 30 days", "city=Hamburg contact=Mister Olaf Brandt days=30 name=Nordlicht"},
		{"customer", "", "Mister Olaf Brandt from Nordlicht in Hamburg is a new customer", "city=Hamburg contact=Mister Olaf Brandt name=Nordlicht"},
		{"customer", "", "Mister Olaf Brandt, Hamburg", "city=Hamburg name=Mister Olaf Brandt"},
		{"customer", "", "Mr Olaf Brandt from Nordlicht, Hamburg", "city=Hamburg contact=Mr Olaf Brandt name=Nordlicht"},
		{"customer", "", "New customer: Nordlicht, Mr. Olaf Brandt, Hamburg", "city=Hamburg contact=Mr. Olaf Brandt name=Nordlicht"},
		{"project", "", "Webseite für Weber, 40 Stunden zu 95 Euro", "billing=hours minutes=2400 name=Webseite rate=95 who=Architekturbüro Weber"},
		{"project", "", "Webseite für Weber, 40 Stunden für 3.800 Euro", "billing=fixed minutes=2400 name=Webseite price=3800 who=Architekturbüro Weber"},
		{"project", "", "Webseite für Weber, 95 €, geplant 40 Stunden", "billing=hours minutes=2400 name=Webseite rate=95 who=Architekturbüro Weber"},
		{"project", "", "Webseite für Weber, pauschal 95 Euro, 12 Stunden", "billing=fixed minutes=720 name=Webseite price=95 who=Architekturbüro Weber"},
		{"project", "", "webseite für weber, 2 std. x 150 €", "billing=hours minutes=120 name=Webseite rate=150 who=Architekturbüro Weber"},
		{"project", "", "Webseite für Weber, Stundensatz 95, geplant 40 Stunden", "billing=hours minutes=2400 name=Webseite rate=95 who=Architekturbüro Weber"},
		{"project", "", "Küche für Familie Kaya, Festpreis 8.000 €, fertig bis Ende März", "billing=fixed due=" + on("Ende März") + " name=Küche price=8000 who=Familie Kaya"},
		{"project", "", "Neuer Tresen für Weber, 40 Stunden zu 68 € pro Stunde, bis 30. April", "billing=hours due=" + on("30. April") + " minutes=2400 name=Neuer Tresen rate=68 who=Architekturbüro Weber"},
		{"project", "", "Website für uns selbst, Planung, Texte, Bilder", "activities=[Planung Texte Bilder] billing=none name=Website"},
		{"project", "", "Shelves for Weber, by the hour, with a timesheet with names", "billing=hours name=Shelves sheet=names who=Architekturbüro Weber"},
		{"project", project, "jetzt 75 € die Stunde und bis Ende April", "billing=hours due=" + on("Ende April") + " rate=75"},
		{"contract", "", "Wartung für Café Klee, 90 € im Monat ab Januar", "months=1 next=" + from("ab Januar") + " price=90 title=Wartung who=Café Klee"},
		{"contract", "", "Hosting für Weber, jährlich 240 €, im Voraus, bis 31.12.2030", "ahead=true months=12 next~" + first + " price=240 title=Hosting until=2030-12-31 who=Architekturbüro Weber"},
		{"contract", "", "Müller, Gartenpflege halbjährlich 600 € im Nachhinein", "ahead=false months=6 next~" + first + " price=600 title=Gartenpflege who=Müller"},
		{"contract", "", "ab Januar jeden Monat 250 Euro Wartung an Weber", "months=1 next=" + from("ab Januar") + " price=250 title=Wartung who=Architekturbüro Weber"},
		{"contract", "", "Jeden Monat 3 Stunden Wartung für Café Klee zu 85 Euro", "months=1 next~" + first + " price=85 qty=3 title=Wartung unit=hour who=Café Klee"},
		{"contract", "contract/1", "ab Februar 120 €", "next=" + from("ab Februar") + " price=120"},
		{"time", project, "3,5 Stunden gestern Montage, Unterschränke gesetzt", "activity=Montage day=" + was("gestern") + " note=Unterschränke gesetzt took=210"},
		{"time", project, "Jonas am Montag von 8 bis 12 Uhr, Maße genommen, aus Kulanz", "day=" + was("Montag") + " free=true note=Maße genommen person=Jonas Weber took=240"},
		{"time", project, "2 hours, picked up the wood", "note=Picked up the wood took=120"},
		{"trip", "", "Gestern mit dem eigenen Auto zu Weber nach Bonn, 64 km, von 8 bis 17 Uhr", "back=17:00 from=" + was("gestern") + " km=64 leave=08:00 purpose=Weber until=" + was("gestern") + " vehicle=car where=Bonn"},
		{"trip", "", "Mit der Bahn nach München, Messe, 3. März 7 Uhr bis 5. März 18 Uhr", "back=18:00 from=" + was("3. März") + " leave=07:00 purpose=Messe until=" + was("5. März") + " vehicle=other where=München"},
		{"trip", "", "Yesterday to Weber in Bonn, 32 km each way, measuring", "from=" + was("yesterday") + " km=64 purpose=Weber, measuring until=" + was("yesterday") + " where=Bonn"},
		{"trip", "", "Jonas am Montag in Köln, Besprechung für Umbau Café", "from=" + was("Montag") + " name=Jonas Weber project=1 purpose=Besprechung until=" + was("Montag") + " where=Köln"},
	} {
		if got := o.filled(x.form, x.about, x.words); got != x.want {
			t.Errorf("%s: %q\n got %s\nwant %s", x.form, x.words, got, x.want)
		}
	}
	// The town is theirs now, so "Bad Homburg" is not who one talks to there.
	if got := o.filled("customer", "", "Nordlicht GmbH, 20457 Hamburg, zahlt in 30 Tagen", "city", "Kiel"); got != "days=30 name=Nordlicht GmbH zip=20457" {
		t.Error(got)
	}
	if got := o.filled("customer", "", "Nordlicht GmbH in Bad Homburg, Petra Lund", "city", "Kiel"); got != "contact=Petra Lund name=Nordlicht GmbH" {
		t.Error(got)
	}
	// Who only hands in their own papers has the form for a trip, and it tells nothing of what is in the books.
	o.ctx = who.With(t.Context(), who.Person{Sub: "tom", Name: "Tom", Lang: "de", Via: who.Page})
	if got := o.filled("trip", "", "Jonas in Köln, Umbau Café"); got != "purpose=Jonas, Umbau Café where=Köln" {
		t.Error(got)
	}
	o.refused("readForm", `{"form":"project","words":"Küche für Weber"}`, "keepers-only")
}

// A model that reads along knows a customer by what they were called. The form has their whole name, and nobody is
// there twice afterwards; who could be two is asked about.
func TestACalledCustomerIsTheOneWeKnow(t *testing.T) {
	o := newOffice(t)
	weber := do[PartnerView](o, "savePartner", `{"change":{"party":{"name":"Weber Probe Bau GmbH","city":"Köln","country":"DE"}}}`).Partner.ID
	o.model(t, `{"fields":[{"field":"who","value":"Weber","quote":"weber"},{"field":"title","value":"Wartung","quote":"Wartung"},{"field":"name","value":"Wartung","quote":"wartung"}]}`)
	keeper := o.ctx
	page := who.With(t.Context(), who.Person{Sub: "mia", Name: "Mia Sommer", Username: "mia", Admin: true, Lang: "de", Via: who.Page})
	for _, form := range []string{"contract", "project"} {
		o.ctx = page
		if got := o.filled(form, "", "Die Wartung macht jetzt weber, 250 € im Monat"); !strings.HasSuffix(got, "who=Weber Probe Bau GmbH") {
			t.Errorf("%s: %s", form, got)
		}
	}
	o.ctx = keeper
	// Also where only the short name arrives, it is them.
	for _, name := range []string{"Weber", "Weber Probe Bau GmbH"} {
		do[any](o, "saveContract", fmt.Sprintf(`{"change":{"name":"Wartung","customer":{"name":%q},"months":1,"next":"2026-04-01","lines":[{"title":"Wartung","qty":1,"unit":"flat","price":250}]}}`, name))
	}
	if n, ours := one[int](o, `SELECT count(*) FROM partner`), one[int](o, `SELECT count(*) FROM contract WHERE partner=?`, weber); n != 1 || ours != 2 {
		t.Errorf("%d customers, %d contracts with the one we know", n, ours)
	}
	do[any](o, "savePartner", `{"change":{"party":{"name":"Architekturbüro Weber","city":"Bonn","country":"DE"}}}`)
	o.ctx = page
	if got := o.filled("contract", "", "Die Wartung macht jetzt weber, 250 € im Monat"); !strings.HasSuffix(got, "who=Weber") {
		t.Error(got)
	}
	o.ctx = keeper
	o.refused("saveContract", `{"change":{"name":"Wartung","customer":{"name":"Weber"},"months":1,"next":"2026-04-01","lines":[{"title":"Wartung","qty":1,"unit":"flat","price":250}]}}`, "which-partner")
}

// model lets a model give the same answer to every form.
func (o *office) model(t *testing.T, answer string) {
	args, _ := json.Marshal(answer)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c1\",\"function\":{\"name\":%q,\"arguments\":%s}}]}}]}\n\ndata: [DONE]\n\n", ai.Answer, args)
	}))
	t.Cleanup(srv.Close)
	o.AI = &ai.Client{URL: srv.URL, Key: "k", Default: "big", Fast: "small"}
}

// filled is what a form gets from a sentence, field by field. own are fields the person filled in, and with what.
func (o *office) filled(name, about, said string, own ...string) string {
	o.t.Helper()
	has := map[string]any{}
	for i := 0; i < len(own); i += 2 {
		has[own[i]] = own[i+1]
	}
	in, _ := json.Marshal(forms.In{Form: name, About: about, Words: said, Has: has, Deep: true})
	r := do[forms.Read](o, "readForm", string(in))
	var l []string
	for _, k := range slices.Sorted(maps.Keys(r.Fields)) {
		v, sign := r.Fields[k], "="
		if v.Quote == "" {
			sign = "~"
			if words.Read(v.Why, "de") == "" {
				o.t.Errorf("%q: %s is assumed and does not say why", said, k)
			}
		}
		l = append(l, fmt.Sprintf("%s%s%v", k, sign, v.Value))
	}
	return strings.Join(l, " ")
}
