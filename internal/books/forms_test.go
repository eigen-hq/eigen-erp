package books

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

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
		{"project", "", "Küche für Familie Kaya, Festpreis 8.000 €, fertig bis Ende März", "billing=fixed due=" + on("Ende März") + " name=Küche price=8000 who=Familie Kaya"},
		{"project", "", "Neuer Tresen für Weber, 40 Stunden zu 68 € pro Stunde, bis 30. April", "billing=hours due=" + on("30. April") + " minutes=2400 name=Neuer Tresen rate=68 who=Architekturbüro Weber"},
		{"project", "", "Website für uns selbst, Planung, Texte, Bilder", "activities=[Planung Texte Bilder] billing=none name=Website"},
		{"project", "", "Shelves for Weber, by the hour, with a timesheet with names", "billing=hours name=Shelves sheet=names who=Architekturbüro Weber"},
		{"project", project, "jetzt 75 € die Stunde und bis Ende April", "billing=hours due=" + on("Ende April") + " rate=75"},
		{"contract", "", "Wartung für Café Klee, 90 € im Monat ab Januar", "months=1 next=" + from("ab Januar") + " price=90 title=Wartung who=Café Klee"},
		{"contract", "", "Hosting für Weber, jährlich 240 €, im Voraus, bis 31.12.2030", "ahead=true months=12 next~" + first + " price=240 title=Hosting until=2030-12-31 who=Architekturbüro Weber"},
		{"contract", "", "Müller, Gartenpflege halbjährlich 600 € im Nachhinein", "ahead=false months=6 next~" + first + " price=600 title=Gartenpflege who=Müller"},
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
	// Who only hands in their own papers has the form for a trip, and it tells nothing of what is in the books.
	o.ctx = who.With(t.Context(), who.Person{Sub: "tom", Name: "Tom", Lang: "de", Via: who.Page})
	if got := o.filled("trip", "", "Jonas in Köln, Umbau Café"); got != "purpose=Jonas, Umbau Café where=Köln" {
		t.Error(got)
	}
	o.refused("readForm", `{"form":"project","words":"Küche für Weber"}`, "keepers-only")
}

// filled is what a form gets from a sentence, field by field.
func (o *office) filled(name, about, said string) string {
	o.t.Helper()
	in, _ := json.Marshal(forms.In{Form: name, About: about, Words: said, Deep: true})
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
