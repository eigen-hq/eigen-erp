package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// colleague is what the kit has about somebody who works with the app. It is theirs: an admin gets it only once
// they have left and cannot fetch it themselves.
func (k *Kit) colleague(ctx context.Context, sub string) (Somebody, error) {
	me := who.From(ctx)
	type account struct {
		Name     string   `json:"name"`
		Username string   `json:"username"`
		Email    string   `json:"email"`
		Groups   []string `json:"groups" db:"groups,json"`
		Admin    bool     `json:"admin"`
		Seen     string   `json:"seen_at"`
		Gone     bool     `json:"gone"`
	}
	a, err := store.One[account](ctx, k.DB, `SELECT name, username, email, groups, admin, seen_at, gone FROM kit_person WHERE sub=?`, sub)
	if sub != "" && sub == me.Sub && errors.Is(err, store.ErrNone) { // the example's people have no account
		a, err = account{Name: me.Name, Username: me.Username, Email: me.Email, Groups: me.Groups, Admin: me.Admin}, nil
	}
	switch {
	case errors.Is(err, store.ErrNone) || err == nil && sub != me.Sub && !me.Admin:
		return Somebody{}, fault.Missing("Diesen Menschen", "This person")
	case err != nil:
		return Somebody{}, err
	case sub != me.Sub && !a.Gone:
		return Somebody{}, fault.New(403, "their-own",
			"Das holt sich "+a.Name+" selbst. | Darin stehen auch Gespräche mit dem Assistenten, die sonst niemand sieht. | In den Einstellungen unter Datenschutz ist es ein Klick.",
			a.Name+" gets this themselves. | It holds talks with the assistant that nobody else sees. | It is one click in the settings, under Privacy.")
	}
	name, when, since := words.T{De: "Name", En: "Name"}, words.T{De: "Wann", En: "When"}, words.T{De: "Seit", En: "Since"}
	s := Somebody{Name: a.Name, Mail: a.Email, Lang: me.Lang, Du: true,
		For:  words.T{De: "Damit du hier arbeiten kannst und man später sieht, wer was getan hat.", En: "So that you can work here, and so that one can see later who did what."},
		From: words.T{De: "Dein Konto kommt aus der Benutzerverwaltung deiner Firma. Alles andere ist entstanden, während du hier gearbeitet hast.", En: "Your account comes from your company's user management. Everything else came about while you worked here."},
		Seen: words.T{De: "Deine Gespräche mit dem Assistenten und deine festen Aufträge siehst nur du. Deinen Namen neben dem, was du getan hast, sehen auch die anderen, die hier arbeiten.", En: "Only you see your talks with the assistant and your standing orders. Your name beside what you did is seen by the others who work here too."},
		Long: words.T{De: "Dein Konto bleibt, solange du hier arbeitest, und einen Monat danach. Wie lange alles andere bleibt, steht in den Einstellungen unter Datenschutz.", En: "Your account stays while you work here and a month after that. How long everything else stays is in the settings, under Privacy."},
		Parts: []Part{{What: words.T{De: "Dein Konto", En: "Your account"},
			Head: []words.T{name, {De: "Benutzername", En: "Username"}, {De: "E-Mail", En: "Mail"}, {De: "Gruppen", En: "Groups"}, {De: "Verwaltet die Zelle", En: "Runs the cell"}, {De: "Zuletzt hier", En: "Last here"}},
			Lines: func(context.Context) ([][]any, error) {
				return [][]any{{a.Name, a.Username, a.Email, strings.Join(a.Groups, ", "), a.Admin, a.Seen}}, nil
			}}},
	}
	// add takes along what a table of the kit has of theirs.
	add := func(what words.T, from, cols string, head []words.T, lines func(ctx context.Context) ([][]any, error)) {
		n, e := store.One[int](ctx, k.DB, `SELECT count(*) FROM `+from, sub)
		if err = errors.Join(err, e); n == 0 {
			return
		}
		if lines == nil {
			lines = func(ctx context.Context) ([][]any, error) {
				_, rows, err := k.rows(ctx, `SELECT `+cols+` FROM `+from+` ORDER BY rowid DESC`, sub)
				return rows, err
			}
		}
		s.Parts = append(s.Parts, Part{What: what, Count: n, Head: head, Lines: lines})
	}
	add(words.T{De: "Wo du angemeldet bist", En: "Where you are signed in"}, `kit_session WHERE sub=?`, `created_at, seen_at`, []words.T{since, {De: "Zuletzt benutzt", En: "Last used"}}, nil)
	add(words.T{De: "Deine Gespräche mit dem Assistenten", En: "Your talks with the assistant"}, `kit_talk WHERE sub=?`, ``, []words.T{when, {De: "Wer", En: "Who"}, {De: "Was", En: "What"}},
		func(ctx context.Context) ([][]any, error) { return k.said(ctx, sub) })
	add(words.T{De: "Deine festen Aufträge", En: "Your standing orders"}, `routine WHERE sub=?`, `title, task, time, at`, []words.T{name, {De: "Auftrag", En: "Order"}, {De: "Uhrzeit", En: "Time"}, since}, nil)
	add(words.T{De: "Dateien, die du hochgeladen hast", En: "Files you uploaded"}, `kit_file WHERE by_sub=? AND copy_of=''`, `name, size, at`, []words.T{name, {De: "Größe in Bytes", En: "Size in bytes"}, when}, nil)
	add(words.T{De: "Geheime Adresse deines Kalenders", En: "Secret address of your calendar"}, `x_calendar WHERE sub=?`, `at`, []words.T{since}, nil)
	add(words.T{De: "Was du hier getan hast", En: "What you did here"}, `kit_act WHERE by_sub=? AND op<>'-'`, ``, []words.T{when, {De: "Was", En: "What"}},
		func(ctx context.Context) ([][]any, error) {
			_, rows, err := k.rows(ctx, `SELECT at, title_de, title_en FROM kit_act WHERE by_sub=? AND op<>'-' ORDER BY id DESC`, sub)
			for i, r := range rows {
				rows[i] = []any{r[0], words.T{De: fmt.Sprint(r[1]), En: fmt.Sprint(r[2])}}
			}
			return rows, err
		})
	if err != nil {
		return s, err
	}
	// What the app has about them beside that, such as their file in an app for staff.
	x, err := k.App.Person(ctx, k, colleague+sub)
	if errors.Is(err, store.ErrNone) || err != nil && fault.Of(err).Status < 500 {
		return s, nil
	}
	s.Parts = append(s.Parts, x.Parts...)
	s.For, s.From, s.Seen, s.Long = also(s.For, x.For), also(s.From, x.From), also(s.Seen, x.Seen), also(s.Long, x.Long)
	return s, err
}

func also(a, b words.T) words.T {
	return words.T{De: strings.TrimSpace(a.De + " " + b.De), En: strings.TrimSpace(a.En + " " + b.En)}
}

// said is what somebody and the agent wrote to each other.
func (k *Kit) said(ctx context.Context, sub string) ([][]any, error) {
	_, rows, err := k.rows(ctx, `SELECT u.at, u.role, u.body FROM kit_turn u JOIN kit_talk t ON t.id=u.talk WHERE t.sub=? AND u.role IN ('user','assistant') ORDER BY u.talk DESC, u.id`, sub)
	var out [][]any
	for _, r := range rows {
		var b struct {
			Text  string `json:"text"`
			Files []struct {
				Name string `json:"name"`
			} `json:"files"`
		}
		if e := json.Unmarshal([]byte(fmt.Sprint(r[2])), &b); e != nil {
			return nil, e
		}
		for _, f := range b.Files {
			b.Text = strings.TrimSpace(b.Text + "\n" + f.Name)
		}
		by := words.T{De: "Assistent", En: "Assistant"}
		if r[1] == "user" {
			by = words.T{De: "Du", En: "You"}
		}
		if b.Text != "" { // else it used a tool
			out = append(out, []any{r[0], by, b.Text})
		}
	}
	return out, err
}

// rows reads what a query finds as it is: the names of its columns, and their values.
func (k *Kit) rows(ctx context.Context, q string, args ...any) (cols []string, out [][]any, err error) {
	rows, err := k.DB.Reader(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	if cols, err = rows.Columns(); err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		row, to := make([]any, len(cols)), make([]any, len(cols))
		for i := range row {
			to[i] = &row[i]
		}
		if err := rows.Scan(to...); err != nil {
			return nil, nil, err
		}
		for i, v := range row {
			if b, ok := v.([]byte); ok {
				row[i] = string(b)
			}
		}
		out = append(out, row)
	}
	return cols, out, rows.Err()
}
