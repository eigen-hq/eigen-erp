package app

import (
	"archive/zip"
	"bufio"
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"maps"
	"net/url"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/table"
	"github.com/eigen-hq/eigen-kit/words"
)

// The copy of everything about somebody is a zip: a page they can read without any program, the same once more
// for programs, so that they can take it elsewhere, and their files.

// Copy is everything about somebody in one file.
type Copy struct {
	File  files.File `json:"file"`
	URL   string     `json:"url" jsonschema:"where whoever asked for it downloads it, signed in"`
	Name  string     `json:"name"`
	Parts []Portion  `json:"parts" jsonschema:"what is in it"`
	Until string     `json:"until" jsonschema:"the last day the file is here"`
}

type whose struct {
	Ref string `json:"ref" jsonschema:"who, such as person/12"`
}

// export puts everything about somebody into a file for whoever asks.
func (k *Kit) export(ctx context.Context, in whose) (Copy, error) {
	s, err := k.somebody(ctx, in.Ref)
	if err != nil {
		return Copy{}, err
	}
	store.Note(ctx, in.Ref, s.Name)
	now := time.Now().In(k.Config.Zone)
	out := Copy{Name: s.Name, Until: now.AddDate(0, 0, files.Copies).Format(time.DateOnly)}
	for _, p := range s.Parts {
		out.Parts = append(out.Parts, p.portion())
	}
	c := &copied{k: k, s: s, lang: cmp.Or(s.Lang, k.Lang()), now: now, had: map[string]bool{}}
	name := clean(words.T{De: "Daten von " + s.Name, En: "Data of " + s.Name}.In(c.lang)) + ".zip"
	if out.File, err = k.Files.Write(ctx, name, in.Ref, func(w io.Writer) error { return c.write(ctx, w) }); err != nil {
		return Copy{}, err
	}
	out.URL = fmt.Sprintf("%s/api/files/%d", strings.TrimSuffix(k.Config.URL, "/"), out.File.ID)
	return out, nil
}

// copied writes a copy. The page is short enough to wait in memory while the part for programs is written.
type copied struct {
	k    *Kit
	s    Somebody
	lang string
	now  time.Time
	page bytes.Buffer
	had  map[string]bool // names of files that are taken
}

const most = 1000 // rows of one part on the page; for programs there are all

//go:embed copy.css
var copyLook string

func (c *copied) t(de, en string) string { return words.T{De: de, En: en}.In(c.lang) }

func (c *copied) you(du, sie, en string) string {
	if c.s.Du {
		return c.t(du, en)
	}
	return c.t(sie, en)
}

func (c *copied) write(ctx context.Context, w io.Writer) error {
	z := zip.NewWriter(w)
	entry := func(name string, how uint16) (io.Writer, error) {
		return z.CreateHeader(&zip.FileHeader{Name: name, Method: how, Modified: c.now})
	}
	j, err := entry(c.forPrograms(), zip.Deflate)
	if err != nil {
		return err
	}
	b := bufio.NewWriterSize(j, 32<<10)
	from := c.k.Company(ctx)
	fmt.Fprintf(b, "{\"about\":%s,\"company\":%s,\"app\":%s,\"made\":%s,\"parts\":[", quote(c.s.Name), quote(from), quote(c.k.App.Title), quote(c.now.UTC().Format(time.RFC3339)))
	type attached struct {
		from, to string
		write    func(ctx context.Context, w io.Writer) error // instead of from
	}
	var docs []attached
	for i, p := range c.s.Parts {
		head, rows, err := c.read(ctx, p)
		if err != nil {
			return fmt.Errorf("%s: %w", p.What.En, err)
		}
		var names []string
		for _, id := range p.Files {
			f, err := c.k.Files.Get(ctx, id)
			if err != nil {
				return err
			}
			n := c.t("Dateien", "Files") + "/" + c.unique(f.Name)
			docs, names = append(docs, attached{from: c.k.Files.Path(f.SHA256), to: n}), append(names, n)
		}
		for _, d := range p.Papers {
			n := c.t("Dateien", "Files") + "/" + c.unique(d.Name)
			docs, names = append(docs, attached{to: n, write: d.Write}), append(names, n)
		}
		if i > 0 {
			_ = b.WriteByte(',')
		}
		if err := c.programs(b, p, head, rows, names); err != nil {
			return err
		}
		c.people(i, p, head, rows, names)
	}
	_, _ = b.WriteString("\n]}\n")
	if err := b.Flush(); err != nil { // it keeps the first error of all that was written
		return err
	}
	if j, err = entry(c.t("Zum Lesen", "To read")+".html", zip.Deflate); err != nil {
		return err
	}
	if _, err := io.WriteString(j, c.top(from)+c.page.String()+c.end()); err != nil {
		return err
	}
	for _, d := range docs {
		if j, err = entry(d.to, zip.Store); err != nil { // PDFs and pictures get no smaller
			return err
		}
		if d.write != nil {
			if err := d.write(ctx, j); err != nil {
				return fmt.Errorf("%s: %w", d.to, err)
			}
			continue
		}
		f, err := os.Open(d.from)
		if err != nil {
			return err
		}
		_, err = io.Copy(j, f)
		_ = f.Close()
		if err != nil {
			return err
		}
	}
	return z.Close()
}

func (c *copied) forPrograms() string { return c.t("Für Programme", "For programs") + ".json" }

// locks are columns no copy needs: whoever has the file could come in with them.
var locks = []string{"token", "secret", "hash", "passw", "key"}

// read answers a part as it is to be read, or as the database has it.
func (c *copied) read(ctx context.Context, p Part) (head []string, rows [][]any, err error) {
	if p.Lines != nil {
		for _, h := range p.Head {
			head = append(head, h.In(c.lang))
		}
		rows, err = p.Lines(ctx)
		return head, rows, err
	}
	for _, t := range slices.Sorted(maps.Keys(p.Rows)) {
		ids, err := json.Marshal(p.Rows[t])
		if err != nil {
			return nil, nil, err
		}
		cols, l, err := c.k.rows(ctx, fmt.Sprintf(`SELECT * FROM %q WHERE rowid IN (SELECT value FROM json_each(?))`, t), string(ids))
		if err != nil {
			return nil, nil, err
		}
		// Several tables of one part stand below each other, each value under its name.
		at := make([]int, len(cols))
		for i, n := range cols {
			at[i] = -1
			if !slices.ContainsFunc(locks, func(s string) bool { return strings.Contains(strings.ToLower(n), s) }) {
				if at[i] = slices.Index(head, n); at[i] < 0 {
					head, at[i] = append(head, n), len(head)
				}
			}
		}
		for _, r := range l {
			row := make([]any, len(head))
			for i, v := range r {
				if at[i] >= 0 {
					row[at[i]] = v
				}
			}
			rows = append(rows, row)
		}
	}
	return head, rows, nil
}

func quote(v any) string { b, _ := json.Marshal(v); return string(b) }

// programs writes a part as JSON: each row by the names of its columns, in their order.
func (c *copied) programs(b *bufio.Writer, p Part, head []string, rows [][]any, docs []string) error {
	fmt.Fprintf(b, "\n{\"what\":%s,", quote(p.What.In(c.lang)))
	if p.Until != "" {
		fmt.Fprintf(b, "\"until\":%s,", quote(p.Until))
	}
	if !p.Why.Empty() {
		fmt.Fprintf(b, "\"why\":%s,", quote(p.Why.In(c.lang)))
	}
	if len(docs) > 0 {
		fmt.Fprintf(b, "\"files\":%s,", quote(docs))
	}
	_, _ = b.WriteString("\"rows\":[")
	for i, r := range rows {
		sep := ",\n{"
		if i == 0 {
			sep = "\n{"
		}
		for j, v := range r[:min(len(r), len(head))] {
			raw, err := json.Marshal(c.value(v))
			if err != nil {
				return err
			}
			_, _ = b.WriteString(sep + quote(head[j]) + ":")
			_, _ = b.Write(raw)
			sep = ","
		}
		_, _ = b.WriteString("}")
	}
	_, _ = b.WriteString("]}")
	return nil
}

// value is a cell in the reader's language.
func (c *copied) value(v any) any {
	if t, ok := v.(words.T); ok {
		return t.In(c.lang)
	}
	v = table.Flat(v)
	if s, ok := v.(string); ok {
		return words.Read(s, c.lang)
	}
	return v
}

// text is a cell as people read it.
func (c *copied) text(v any) string {
	switch x := c.value(v).(type) {
	case string:
		if len(x) == len(time.DateOnly) || len(x) == len("2006-01-02T15:04:05Z") || len(x) == len("2006-01-02T15:04:05.000Z") {
			if t := store.Parse(x); !t.IsZero() && len(x) > len(time.DateOnly) {
				return c.moment(t)
			}
			return dayOf(x, c.lang)
		}
		return x
	case bool:
		if x {
			return c.t("ja", "yes")
		}
		return c.t("nein", "no")
	case table.Date:
		return dayOf(string(x), c.lang)
	case table.Amount:
		return c.number(x.String())
	case int64:
		return strconv.FormatInt(x, 10) // it may be the number of an invoice
	case float64:
		return c.number(strconv.FormatFloat(x, 'f', -1, 64))
	case time.Time:
		return c.moment(x)
	}
	return ""
}

func (c *copied) moment(t time.Time) string {
	return t.In(c.k.Config.Zone).Format(c.t("02.01.2006, 15:04", "2 Jan 2006, 15:04"))
}

// dayOf writes 2026-03-31 the way people do. What is no day stays as it is.
func dayOf(day, lang string) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return t.Format(words.T{De: "02.01.2006", En: "2 Jan 2006"}.In(lang))
}

// number sets the thousands apart: 1.234,50 or 1,234.50.
func (c *copied) number(s string) string {
	whole, part, _ := strings.Cut(strings.TrimPrefix(s, "-"), ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + c.t(".", ",") + whole[i:]
	}
	if part != "" {
		whole += c.t(",", ".") + part
	}
	if strings.HasPrefix(s, "-") {
		whole = "-" + whole
	}
	return whole
}

// people puts a part onto the page: one row and long texts below each other, everything else as a table.
func (c *copied) people(i int, p Part, head []string, rows [][]any, docs []string) {
	e := html.EscapeString
	w := func(format string, args ...any) { fmt.Fprintf(&c.page, format, args...) }
	w("<section id=\"p%d\"><h2>%s", i, e(p.What.In(c.lang)))
	if n := c.count(p, rows); n != "" {
		w("<small>%s</small>", n)
	}
	w("</h2>")
	switch until := dayOf(p.Until, c.lang); {
	case p.over(c.now.Format(time.DateOnly)): // the night takes it, or already did
	case until != "" && p.Why.Empty():
		w("<p class=\"soft\">%s</p>", e(c.t("Bleibt höchstens bis "+until+".", "Stays until "+until+" at most.")))
	case until != "":
		w("<p class=\"soft\">%s</p>", e(c.t("Bleibt bis "+until+". ", "Stays until "+until+". ")+p.Why.In(c.lang)))
	case !p.Why.Empty():
		w("<p class=\"soft\">%s</p>", e(p.Why.In(c.lang)))
	}
	all := len(rows)
	rows = rows[:min(all, most)]
	cells, right, filled, long := make([][]string, len(rows)), make([]bool, len(head)), make([]bool, len(head)), len(rows) == 1
	for y, r := range rows {
		cells[y] = make([]string, len(head))
		for x, v := range r[:min(len(r), len(head))] {
			cells[y][x] = c.text(v)
			filled[x] = filled[x] || cells[y][x] != ""
			switch c.value(v).(type) {
			case table.Amount, float64:
				right[x] = true
			}
			long = long || isLong(cells[y][x])
		}
	}
	class := func(x int) string {
		if right[x] {
			return " class=\"n\""
		}
		return ""
	}
	switch {
	case long:
		for _, r := range cells {
			w("<dl>")
			for x, s := range r {
				if s == "" {
					continue
				}
				if isLong(s) {
					w("<div class=\"long\">")
				} else {
					w("<div>")
				}
				w("<dt>%s</dt><dd>%s</dd></div>", e(head[x]), e(s))
			}
			w("</dl>")
		}
	case len(cells) > 0:
		w("<div class=\"wide\"><table><thead><tr>")
		for x, h := range head {
			if filled[x] {
				w("<th%s>%s</th>", class(x), e(h))
			}
		}
		w("</tr></thead><tbody>")
		for _, r := range cells {
			w("<tr>")
			for x, s := range r {
				if filled[x] {
					w("<td%s>%s</td>", class(x), e(s))
				}
			}
			w("</tr>")
		}
		w("</tbody></table></div>")
	}
	if all > most {
		w("<p class=\"soft\">%s</p>", e(c.t("Das sind die ersten "+c.number(strconv.Itoa(most))+" von "+c.number(strconv.Itoa(all))+". Alle stehen in der Datei „"+c.forPrograms()+"“.", "These are the first "+c.number(strconv.Itoa(most))+" of "+c.number(strconv.Itoa(all))+". All of them are in the file “"+c.forPrograms()+"”.")))
	}
	if len(docs) > 0 {
		w("<ul>")
		for _, d := range docs {
			w("<li><a href=\"%s\">%s</a></li>", e((&url.URL{Path: d}).EscapedPath()), e(path.Base(d)))
		}
		w("</ul>")
	}
	w("</section>")
}

func isLong(s string) bool { return utf8.RuneCountInString(s) > 120 || strings.Contains(s, "\n") }

func (c *copied) count(p Part, rows [][]any) string {
	if n := cmp.Or(p.Count, len(rows)); p.Count > 0 || n > 1 {
		return c.number(strconv.Itoa(n))
	}
	return ""
}

// top is the page's beginning: whose it is, what is in it.
func (c *copied) top(from string) string {
	e := html.EscapeString
	var b strings.Builder
	title := c.you("Alles, was wir über dich gespeichert haben", "Alles, was wir über Sie gespeichert haben", "Everything we have stored about you")
	by := c.k.App.Title
	if from != "" {
		by = from + ", " + by
	}
	// Nothing in it may ever load something from outside, whatever somebody wrote into it.
	fmt.Fprintf(&b, "<!doctype html>\n<html lang=\"%s\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\"><meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; style-src 'unsafe-inline'\"><title>%s</title><style>%s</style></head><body><main><h1>%s</h1><p><strong>%s</strong></p><p class=\"soft\">%s</p>",
		c.lang, e(title+": "+c.s.Name), copyLook, e(title), e(c.s.Name), e(c.t("Zusammengestellt am "+c.moment(c.now)+" Uhr von "+by+".", "Put together on "+c.moment(c.now)+" by "+by+".")))
	b.WriteString("<nav>")
	for i, p := range c.s.Parts {
		n := ""
		if p.Count > 0 {
			n = c.number(strconv.Itoa(p.Count))
		}
		fmt.Fprintf(&b, "<a href=\"#p%d\"><span>%s</span><span>%s</span></a>", i, e(p.What.In(c.lang)), n)
	}
	b.WriteString("</nav>")
	return b.String()
}

// end says what the law wants said beside the data itself (GDPR, article 15 (1)).
func (c *copied) end() string {
	e := html.EscapeString
	var b strings.Builder
	fmt.Fprintf(&b, "<section><h2>%s</h2>", e(c.t("Gut zu wissen", "Good to know")))
	if c.s.Long.Empty() {
		c.s.Long = words.T{De: "Wo oben kein Tag steht, so lange, wie es gebraucht wird.", En: "Where no day is given above, for as long as it is needed."}
	}
	b.WriteString("<dl>")
	for _, x := range []struct{ what, says words.T }{
		{words.T{De: "Wofür wir es brauchen", En: "What we need it for"}, c.s.For},
		{words.T{De: "Woher wir es haben", En: "Where we have it from"}, c.s.From},
		{words.T{De: "Wer es sieht", En: "Who sees it"}, c.s.Seen},
		{words.T{De: "Wie lange es bleibt", En: "How long it stays"}, c.s.Long},
	} {
		if !x.says.Empty() {
			fmt.Fprintf(&b, "<div class=\"long\"><dt>%s</dt><dd>%s</dd></div>", e(x.what.In(c.lang)), e(x.says.In(c.lang)))
		}
	}
	fmt.Fprintf(&b, "</dl><p>%s</p><p>%s</p><p>%s</p></section></main></body></html>\n",
		e(c.you("Stimmt etwas nicht? Schreib uns, dann berichtigen wir es. Du kannst auch verlangen, dass wir deine Daten löschen oder nur noch aufheben, und widersprechen, wenn wir sie für etwas nutzen, das du nicht willst.",
			"Stimmt etwas nicht? Schreiben Sie uns, dann berichtigen wir es. Sie können auch verlangen, dass wir Ihre Daten löschen oder nur noch aufheben, und widersprechen, wenn wir sie für etwas nutzen, das Sie nicht wollen.",
			"Is something wrong? Write to us and we put it right. You can also ask us to delete your data or to only keep it, and object to us using it for something you do not want.")),
		e(c.you("Geht dir etwas gegen den Strich, kannst du dich auch bei einer Datenschutzbehörde beschweren, zum Beispiel bei der an deinem Wohnort.",
			"Sind Sie mit etwas nicht einverstanden, können Sie sich auch bei einer Datenschutzbehörde beschweren, zum Beispiel bei der an Ihrem Wohnort.",
			"If you do not agree with something, you can also complain to a data protection authority, such as the one where you live.")),
		e(c.t("In der Datei „"+c.forPrograms()+"“ steht alles noch einmal so, dass andere Programme es lesen. So lassen sich die Daten mitnehmen.",
			"The file “"+c.forPrograms()+"” holds all of it once more in a form other programs read, to take the data elsewhere.")))
	return b.String()
}

// clean makes a name of a file out of what somebody wrote.
func clean(s string) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r < ' ' || r == ' ' || strings.ContainsRune(`/\:*?"<>|`, r) }), " ")
	if r := []rune(s); len(r) > 100 {
		s = string(r[:100])
	}
	return strings.Trim(s, ". ")
}

// unique is a file's name, and another one where it is taken.
func (c *copied) unique(name string) string {
	ext := path.Ext(name)
	base := cmp.Or(clean(strings.TrimSuffix(name, ext)), c.t("Datei", "File"))
	ext = strings.TrimSuffix("."+clean(strings.TrimPrefix(ext, ".")), ".")
	for i := 1; ; i++ {
		n := base + ext
		if i > 1 {
			n = fmt.Sprintf("%s (%d)%s", base, i, ext)
		}
		if l := strings.ToLower(n); !c.had[l] {
			c.had[l] = true
			return n
		}
	}
}
