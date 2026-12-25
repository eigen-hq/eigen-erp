package app

import (
	"cmp"
	"context"
	"fmt"

	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/words"
)

// Period is how long an app keeps something about people, for them to read.
type Period struct{ What, Until, Why words.T }

// Periods is how long everything stays.
type Periods struct {
	Periods []struct {
		What  string `json:"what"`
		Until string `json:"until" jsonschema:"how long it stays"`
		Why   string `json:"why"`
	} `json:"periods"`
}

// periods are the app's own, then what the kit keeps for every app.
func (k *Kit) periods(ctx context.Context) (out Periods) {
	l, keep := k.App.Periods(ctx, k), k.App.Keep
	keep.Talks, keep.Cards, keep.Log = cmp.Or(keep.Talks, 180), cmp.Or(keep.Cards, 365), cmp.Or(keep.Log, 1095)
	l = append(l,
		Period{words.T{De: "Gespräche mit dem Assistenten", En: "Talks with the assistant"}, long(keep.Talks),
			words.T{De: "Gezählt ab dem letzten Wort. Jeder sieht nur die eigenen.", En: "Counted from the last word. Everybody sees only their own."}},
		Period{words.T{De: "Vorbereitete Schritte, über die entschieden ist", En: "Prepared steps that are decided"}, long(keep.Cards),
			words.T{De: "Damit man nachsehen kann, wer wozu Ja gesagt hat.", En: "So that one can look up who said yes to what."}})
	log := Period{words.T{De: "Was im Verlauf über eine Änderung steht", En: "What the history says about a change"}, long(keep.Log),
		words.T{De: "Damit man sie zurücknehmen kann. Danach steht dort nur noch, wer wann etwas geändert hat, und auch der Name geht.", En: "So that it can be taken back. After that it only says that somebody changed something, and when."}}
	if keep.Log < 0 {
		log.Why = words.T{De: "Hier werden Bücher geführt. Was sich darin ändert, muss nachvollziehbar bleiben.", En: "Books are kept here. What changes in them has to stay traceable."}
	}
	l = append(l, log,
		Period{words.T{De: "Konten von Leuten, die gegangen sind", En: "Accounts of people who have left"}, long(30),
			words.T{De: "Falls jemand doch zurückkommt. Der Name neben dem, was sie getan haben, bleibt so lange wie der Verlauf.", En: "In case somebody comes back after all. The name beside what they did stays as long as the history."}},
		Period{words.T{De: "Dateien mit allem über einen Menschen", En: "Files with everything about somebody"}, long(files.Copies),
			words.T{De: "Bis dahin hat sie jeder abgeholt, der danach gefragt hat.", En: "By then everybody who asked for one has fetched it."}})
	for _, p := range l {
		out.Periods = append(out.Periods, struct {
			What  string `json:"what"`
			Until string `json:"until" jsonschema:"how long it stays"`
			Why   string `json:"why"`
		}{p.What.Both(), p.Until.Both(), p.Why.Both()})
	}
	return out
}

// long is a number of days as people say it.
func long(days int) words.T {
	for _, u := range []struct {
		days int
		one  words.T
		many words.T
	}{
		{365, words.T{De: "ein Jahr", En: "a year"}, words.T{De: "Jahre", En: "years"}},
		{30, words.T{De: "ein Monat", En: "a month"}, words.T{De: "Monate", En: "months"}},
		{1, words.T{De: "ein Tag", En: "a day"}, words.T{De: "Tage", En: "days"}},
	} {
		switch n := days / u.days; {
		case days < 0:
			return words.T{De: "für immer", En: "for good"}
		case days == u.days:
			return u.one
		case days%u.days == 0:
			return words.T{De: fmt.Sprint(n, " ", u.many.De), En: fmt.Sprint(n, " ", u.many.En)}
		}
	}
	return words.T{}
}
