package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The law lets people have what is kept about them deleted (GDPR, article 17), and wants nothing kept
// longer than it is needed (article 5). Both go through here, down to the disk: the log keeps that
// something was done, when and by whom, and no longer what it said.

// Gone is what is to be forgotten.
type Gone struct {
	// Rows go, by table. Tables that begin with x_ count too.
	Rows map[string][]int64
	// Refs are the things that go with them, such as person/12.
	Refs []string
	// Words say who it was: full names and mail addresses. Talks with the agent, prepared steps, jobs
	// and the log lose what holds one of them or of Refs.
	Words []string
	// Kept are tables that the law wants to stay as they are, with their log, such as invoices.
	Kept []string
	// Talk is the one in which this was asked for. It goes on, so it stays as it is: Went.Rest is for Hush.
	Talk int64
}

// Went is what the kit found beside the app's own tables.
type Went struct {
	Talks int `json:"talks" jsonschema:"questions to the agent that named them, with their answers"`
	Cards int `json:"cards" jsonschema:"prepared steps about them"`
	Jobs  int `json:"jobs" jsonschema:"work that was still waiting"`
	// Rest are the questions of Gone.Talk that hold it, and the last one there, which is still being answered.
	Rest []int64 `json:"-"`
}

// Forget deletes rows for good, and what the kit keeps about these things.
func (d *DB) Forget(ctx context.Context, rows map[string][]int64, refs ...string) error {
	_, err := d.Erase(ctx, Gone{Rows: rows, Refs: refs})
	return err
}

// Erase deletes for good, from the tables, the log, the talks and the disk. Backups the platform made
// before keep it until they go themselves.
func (d *DB) Erase(ctx context.Context, g Gone) (Went, error) {
	var w Went
	err := d.forgetting(ctx, func(ctx context.Context, tx *Tx) error {
		if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys=ON`); err != nil {
			return err
		}
		for t, ids := range g.Rows {
			if _, ok := d.logged[t]; !ok && !strings.HasPrefix(t, "x_") {
				return fmt.Errorf("no table %q to forget from", t)
			}
			for _, id := range ids {
				if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %q WHERE rowid=?`, t), id); err != nil {
					return err
				}
			}
		}
		if err := silence(ctx, tx, g.Rows); err != nil {
			return err
		}
		about, err := cardsOf(ctx, tx, g.Rows)
		if err != nil {
			return err
		}
		w.Cards = about
		for _, r := range g.Refs {
			if _, err := tx.ExecContext(ctx, `UPDATE kit_act SET note='' WHERE ref=? AND note<>''`, r); err != nil {
				return err
			}
		}
		s := spoken(g)
		if s.nothing() {
			return nil
		}
		if w.Talks, w.Rest, err = s.talks(ctx, tx, g); err != nil {
			return err
		}
		named, err := s.cards(ctx, tx)
		if err != nil {
			return err
		}
		w.Cards = about + named
		if w.Jobs, err = s.jobs(ctx, tx); err != nil {
			return err
		}
		return s.log(ctx, tx, g.Kept)
	})
	if err != nil {
		return Went{}, err
	}
	d.After(ctx, func(ctx context.Context) { d.scrub(ctx, beside(d.Path)) })
	return w, nil
}

// Named counts the talks and cards Erase would find by what names somebody, and changes nothing.
func (d *DB) Named(ctx context.Context, g Gone) (w Went, err error) {
	return w, d.Do(ctx, func(ctx context.Context, tx *Tx) error {
		if _, err := tx.ExecContext(ctx, `SAVEPOINT looking`); err != nil {
			return err
		}
		s := spoken(g)
		var talks, cards error
		if w.Talks, _, talks = s.talks(ctx, tx, g); talks == nil {
			_, cards = tx.ExecContext(ctx, `UPDATE kit_now SET forget=1`)
			if cards == nil {
				w.Cards, cards = s.cards(ctx, tx)
			}
		}
		_, back := tx.ExecContext(ctx, `ROLLBACK TO looking; RELEASE looking`)
		return errors.Join(talks, cards, back)
	})
}

// Hush deletes questions to the agent with their answers, once their talk is over: what was said while
// somebody was being forgotten names them once more.
func (d *DB) Hush(ctx context.Context, questions []int64) error {
	return d.Do(ctx, func(ctx context.Context, tx *Tx) error {
		for _, q := range questions {
			talk, err := One[int64](ctx, d, `SELECT talk FROM kit_turn WHERE id=?`, q)
			if errors.Is(err, ErrNone) {
				continue // gone since
			}
			if err != nil {
				return err
			}
			next, err := One[int64](ctx, d, `SELECT coalesce(min(id), ?) FROM kit_turn WHERE talk=? AND role='user' AND id>?`, int64(math.MaxInt64), talk, q)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM kit_turn WHERE talk=? AND id>=? AND id<?`, talk, q, next); err != nil {
				return err
			}
			if err := entitle(ctx, tx, talk); err != nil {
				return err
			}
		}
		d.After(ctx, func(ctx context.Context) { d.scrub(ctx, beside(d.Path)) })
		return nil
	})
}

// Touched are the rows the act under way has changed so far, by table.
func (d *DB) Touched(ctx context.Context) (map[string][]int64, error) {
	type row struct {
		Tbl string `json:"tbl"`
		Rid int64  `json:"rid"`
	}
	l, err := All[row](ctx, d, `SELECT DISTINCT tbl, rid FROM kit_change WHERE act=(SELECT act FROM kit_now)`)
	out := map[string][]int64{}
	for _, r := range l {
		out[r.Tbl] = append(out[r.Tbl], r.Rid)
	}
	return out, err
}

// Silence takes what the log says about rows out of it for good. The rows stay as they are.
func (d *DB) Silence(ctx context.Context, rows map[string][]int64) error {
	if err := d.forgetting(ctx, func(ctx context.Context, tx *Tx) error { return silence(ctx, tx, rows) }); err != nil {
		return err
	}
	d.After(ctx, func(ctx context.Context) { d.scrub(ctx, beside(d.Path)) })
	return nil
}

// forgetting is the one time the log is written over.
func (d *DB) forgetting(ctx context.Context, f func(ctx context.Context, tx *Tx) error) error {
	return d.Do(ctx, func(ctx context.Context, tx *Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE kit_now SET forget=1`); err != nil {
			return err
		}
		if err := f(ctx, tx); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE kit_now SET forget=0`)
		return err
	})
}

// cardsOf deletes the prepared steps about these rows, also those that are decided: they say what was in them.
func cardsOf(ctx context.Context, tx *Tx, rows map[string][]int64) (int, error) {
	var cards []int64
	for t, ids := range rows {
		for _, id := range ids {
			had, err := tx.QueryContext(ctx, `DELETE FROM proposal WHERE ref=? RETURNING id`, fmt.Sprintf("%s/%d", t, id))
			if err != nil {
				return 0, err
			}
			gone, err := scan[int64](had)
			if err != nil {
				return 0, err
			}
			cards = append(cards, gone...)
		}
	}
	return len(cards), silence(ctx, tx, map[string][]int64{"proposal": cards})
}

func silence(ctx context.Context, tx *Tx, rows map[string][]int64) error {
	for t, ids := range rows {
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx, `UPDATE kit_act SET note='' WHERE note<>'' AND id IN (SELECT act FROM kit_change WHERE tbl=? AND rid=?)`, t, id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE kit_change SET before=NULL, after=NULL WHERE tbl=? AND rid=?`, t, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// said is what names somebody or a thing, in small letters.
type said struct {
	words []string
	// refs by what stands before their number: moment/ and 12. There may be thousands.
	refs map[string]map[string]bool
}

func (s said) nothing() bool { return len(s.words) == 0 && len(s.refs) == 0 }

// spoken leaves out words that are too short to mean one person alone.
func spoken(g Gone) said {
	s := said{refs: map[string]map[string]bool{}}
	for _, r := range g.Refs {
		if i := strings.LastIndexByte(r, '/') + 1; i > 1 && i < len(r) && strings.IndexFunc(r[i:], ends) < 0 {
			kind, id := strings.ToLower(r[:i]), strings.ToLower(r[i:])
			if s.refs[kind] == nil {
				s.refs[kind] = map[string]bool{}
			}
			s.refs[kind][id] = true
		} else {
			g.Words = append(slices.Clone(g.Words), r)
		}
	}
	for _, w := range g.Words {
		if w = strings.TrimSpace(plain(w)); utf8.RuneCountInString(w) > 3 && !slices.Contains(s.words, w) {
			s.words = append(s.words, w)
		}
	}
	return s
}

// plain is a text or JSON as one reads it: small letters, no escapes, one space between words.
func plain(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == '\\' { // also what is JSON inside JSON
			for i < len(s) && s[i] == '\\' {
				i++
			}
			if i == len(s) {
				break
			}
			r, n = utf8.DecodeRuneInString(s[i:])
			switch r {
			case 'n', 'r', 't', 'b', 'f':
				r = ' '
			case 'u':
				if i+5 <= len(s) {
					if x, err := strconv.ParseUint(s[i+1:i+5], 16, 32); err == nil {
						r, n = rune(x), 5
					}
				}
			}
		}
		i += n
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// in says whether one of them stands in a text, as a whole word.
func (s said) in(texts ...string) bool {
	for _, t := range texts {
		if t = plain(t); t == "" {
			continue
		}
		for kind, ids := range s.refs {
			for at := range all(t, kind) {
				id := t[at+len(kind):]
				if end := strings.IndexFunc(id, ends); end >= 0 {
					id = id[:end]
				}
				if ids[id] && !inside(t[:at], true, false) {
					return true
				}
			}
		}
		for _, w := range s.words {
			address := strings.Contains(w, "@")
			for at := range all(t, w) {
				if !inside(t[:at], true, address) && !inside(t[at+len(w):], false, address) {
					return true
				}
			}
		}
	}
	return false
}

// all are the places in a text where a word begins.
func all(t, w string) iter.Seq[int] {
	return func(yield func(int) bool) {
		for at := 0; ; at++ {
			i := strings.Index(t[at:], w)
			if i < 0 || !yield(at+i) {
				return
			}
			at += i
		}
	}
}

func letter(r rune) bool { return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r)) }

// ends says that what comes after the slash of a ref is over.
func ends(r rune) bool { return !letter(r) && r != '-' && r != '_' }

// inside says whether a word goes on in the text beside it.
func inside(beside string, before, address bool) bool {
	next := func() rune {
		var r rune
		var n int
		if before {
			r, n = utf8.DecodeLastRuneInString(beside)
			beside = beside[:len(beside)-n]
		} else {
			r, n = utf8.DecodeRuneInString(beside)
			beside = beside[n:]
		}
		return r
	}
	r := next()
	// x.anna@firm.de is not anna@firm.de, and a full stop may end a sentence.
	return letter(r) || address && strings.ContainsRune(".-_+", r) && letter(next())
}

// talks deletes the talks about these things, and of all others each question that named one of the
// words together with its answer. In the talk that goes on it only says which these are, and which is the last.
func (s said) talks(ctx context.Context, tx *Tx, g Gone) (n int, rest []int64, err error) {
	rows, err := tx.QueryContext(ctx, `SELECT u.id, u.talk, u.role, u.body, t.ref FROM kit_turn u JOIN kit_talk t ON t.id=u.talk ORDER BY u.talk, u.id`)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	var gone, talks, part []int64
	var talk, last int64
	hit := false
	end := func() {
		if len(part) > 0 && talk == g.Talk {
			if last = part[0]; hit {
				rest, n = append(rest, last), n+1
			}
		} else if hit {
			gone, n = append(gone, part...), n+1
			if !slices.Contains(talks, talk) {
				talks = append(talks, talk)
			}
		}
		part, hit = nil, false
	}
	for rows.Next() {
		var id, in int64
		var role, body, ref string
		if err := rows.Scan(&id, &in, &role, &body, &ref); err != nil {
			return 0, nil, err
		}
		if in != talk || role == "user" {
			end()
			talk = in
		}
		part = append(part, id)
		hit = hit || slices.Contains(g.Refs, ref) || s.in(body)
	}
	if err := rows.Err(); err != nil {
		return 0, nil, err
	}
	end()
	if last != 0 && !slices.Contains(rest, last) {
		rest = append(rest, last)
	}
	for _, id := range gone {
		if _, err := tx.ExecContext(ctx, `DELETE FROM kit_turn WHERE id=?`, id); err != nil {
			return 0, nil, err
		}
	}
	for _, id := range talks {
		if err := entitle(ctx, tx, id); err != nil {
			return 0, nil, err
		}
	}
	return n, rest, nil
}

// entitle names a talk after what is left of it; one with nothing left goes.
func entitle(ctx context.Context, tx *Tx, talk int64) error {
	var raw string
	err := tx.QueryRowContext(ctx, `SELECT coalesce((SELECT body FROM kit_turn WHERE talk=? AND role='user' ORDER BY id LIMIT 1), '')`, talk).Scan(&raw)
	if err != nil {
		return err
	}
	if raw == "" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM kit_turn WHERE talk=?`, talk); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM kit_talk WHERE id=?`, talk)
		return err
	}
	var b struct {
		Text  string `json:"text"`
		Files []struct {
			Name string `json:"name"`
		} `json:"files"`
	}
	_ = json.Unmarshal([]byte(raw), &b)
	if b.Text == "" && len(b.Files) > 0 {
		b.Text = b.Files[0].Name
	}
	_, err = tx.ExecContext(ctx, `UPDATE kit_talk SET title=? WHERE id=?`, Short(b.Text), talk)
	return err
}

// Short is a text as a title: its first words.
func Short(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 80 {
		return strings.TrimSpace(string(r[:78])) + "…"
	}
	return s
}

func (s said) cards(ctx context.Context, tx *Tx) (int, error) {
	ids, err := s.find(ctx, tx, nil, `SELECT id, ref||char(10)||title||char(10)||why||char(10)||without||char(10)||input||char(10)||answer||char(10)||result FROM proposal`)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `DELETE FROM proposal WHERE id=?`, id); err != nil {
			return 0, err
		}
	}
	return len(ids), silence(ctx, tx, map[string][]int64{"proposal": ids})
}

func (s said) jobs(ctx context.Context, tx *Tx) (int, error) {
	ids, err := s.find(ctx, tx, nil, `SELECT id, key||char(10)||payload||char(10)||error FROM kit_job`)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `DELETE FROM kit_job WHERE id=?`, id); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}

func (s said) log(ctx context.Context, tx *Tx, kept []string) error {
	ids, err := s.find(ctx, tx, kept, `SELECT id, tbl, coalesce(before,'')||char(10)||coalesce(after,'') FROM kit_change WHERE before IS NOT NULL OR after IS NOT NULL`)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE kit_change SET before=NULL, after=NULL WHERE id=?`, id); err != nil {
			return err
		}
	}
	// An act that changed what has to stay keeps its name too: "sent invoice 2026-12".
	names, err := json.Marshal(append([]string{}, kept...))
	if err != nil {
		return err
	}
	if ids, err = s.find(ctx, tx, kept, `SELECT id, coalesce((SELECT tbl FROM kit_change WHERE act=kit_act.id AND tbl IN (SELECT value FROM json_each(?)) LIMIT 1),''), note FROM kit_act WHERE note<>''`, string(names)); err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE kit_act SET note='' WHERE id=?`, id); err != nil {
			return err
		}
	}
	return nil
}

// find answers the ids of rows whose last column holds one of the words. Of three columns the middle
// one is the table, and the rows of those named in but are left alone.
func (s said) find(ctx context.Context, tx *Tx, but []string, q string, args ...any) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []int64
	for rows.Next() {
		var id int64
		var tbl, text string
		to := []any{&id, &tbl, &text}
		if len(cols) == 2 {
			to = []any{&id, &text}
		}
		if err := rows.Scan(to...); err != nil {
			return nil, err
		}
		if !slices.Contains(but, tbl) && s.in(text) {
			out = append(out, id)
		}
	}
	return out, rows.Err()
}

// Keep says for how many days the kit keeps what nobody needs any more: 0 is the default, less than 0
// for good.
type Keep struct {
	// Talks with the agent, counted from the last word: 180.
	Talks int
	// Cards that are decided: 365.
	Cards int
	// Log is how long the log knows what a change said, which undo needs; that it was made, when and by
	// whom stays. 1095, three years. For good where the law asks for it, as in an app that keeps books.
	Log int
}

// session is as long as its cookie; failed how long a job that was given up stays to be looked at, and
// a damaged database to be saved from; left how long somebody who left can come back to what was theirs.
const session, failed, left = 30, 30, 30

// Age deletes what has had its time: talks, cards and what the log says, as Keep has it, and of who left
// all but the name that stands beside what they did, which goes with the log. The kit calls it at night.
func (d *DB) Age(ctx context.Context, k Keep) error {
	before := func(days, or int) string {
		if days == 0 {
			days = or
		}
		if days < 0 {
			return ""
		}
		return Time(time.Now().AddDate(0, 0, -days))
	}
	const some = 500 // at once, so that nobody waits for it
	const away = `(SELECT sub FROM kit_person WHERE gone=1 AND gone_at<?1)`
	for {
		n := int64(0)
		run := func(tx *Tx, q string, args ...any) error {
			r, err := tx.ExecContext(ctx, q, args...)
			if err != nil {
				return err
			}
			x, _ := r.RowsAffected()
			n += x
			return nil
		}
		err := d.forgetting(ctx, func(ctx context.Context, tx *Tx) error {
			talks, log, month := before(k.Talks, 180), before(k.Log, 1095), before(left, 0)
			err := errors.Join(
				run(tx, `DELETE FROM kit_turn WHERE talk IN (SELECT id FROM kit_talk WHERE sub IN `+away+` LIMIT ?2)`, month, some),
				run(tx, `DELETE FROM kit_talk WHERE sub IN `+away+` AND NOT EXISTS (SELECT 1 FROM kit_turn WHERE talk=kit_talk.id)`, month),
				run(tx, `DELETE FROM x_calendar WHERE sub IN `+away, month),
				run(tx, `DELETE FROM x_later WHERE sub IN `+away, month),
				run(tx, `UPDATE kit_person SET username='', email='', groups='[]', admin=0, lang='', home='', seen_at='' WHERE sub IN `+away+` AND (username<>'' OR email<>'' OR groups<>'[]' OR admin<>0 OR lang<>'' OR home<>'' OR seen_at<>'')`, month),
				run(tx, `UPDATE kit_act SET by_name='' WHERE id IN (SELECT id FROM kit_act WHERE by_name<>'' AND by_sub IN `+away+` LIMIT ?2)`, log, some),
				run(tx, `UPDATE kit_person SET name='' WHERE sub IN `+away+` AND name<>''`, log),
				run(tx, `DELETE FROM kit_turn WHERE talk IN (SELECT id FROM kit_talk WHERE last_at<? LIMIT ?)`, talks, some),
				run(tx, `DELETE FROM kit_talk WHERE last_at<? AND NOT EXISTS (SELECT 1 FROM kit_turn WHERE talk=kit_talk.id)`, talks),
				run(tx, `DELETE FROM kit_session WHERE seen_at<?`, before(session, 0)),
				run(tx, `DELETE FROM kit_job WHERE state='failed' AND at<?`, before(failed, 0)),
				run(tx, `UPDATE kit_change SET before=NULL, after=NULL WHERE id IN (SELECT c.id FROM kit_change c JOIN kit_act a ON a.id=c.act WHERE a.at<? AND (c.before IS NOT NULL OR c.after IS NOT NULL) LIMIT ?)`, log, some),
				run(tx, `UPDATE kit_act SET note='' WHERE id IN (SELECT id FROM kit_act WHERE at<? AND note<>'' LIMIT ?)`, log, some),
			)
			if err != nil {
				return err
			}
			gone := map[string][]int64{}
			for t, q := range map[string][]any{
				"proposal": {`SELECT id FROM proposal WHERE state IN ('done','no','gone') AND at<?1 AND decided_at<?1 LIMIT ?2`, before(k.Cards, 365), some},
				"routine":  {`SELECT id FROM routine WHERE sub IN ` + away + ` LIMIT ?2`, month, some},
			} {
				rows, err := tx.QueryContext(ctx, q[0].(string), q[1:]...)
				if err != nil {
					return err
				}
				if gone[t], err = scan[int64](rows); err != nil {
					return err
				}
				for _, id := range gone[t] {
					if err := run(tx, `DELETE FROM `+t+` WHERE id=?`, id); err != nil {
						return err
					}
				}
			}
			if err := run(tx, `DELETE FROM x_routine WHERE id NOT IN (SELECT id FROM routine)`); err != nil {
				return err
			}
			return silence(ctx, tx, gone)
		})
		if err != nil {
			return err
		}
		if n == 0 {
			break
		}
	}
	var old []string
	damaged, _ := filepath.Glob(d.Path + ".damaged-*")
	for _, f := range damaged {
		if i, err := os.Stat(f); err == nil && Time(i.ModTime()) < before(failed, 0) {
			old = append(old, f)
		}
	}
	d.scrub(ctx, old)
	return nil
}

// scrub takes what was deleted off the disk: the write-ahead log and the search still hold it, and so
// do the copies beside the database. What does not work now, the next night does.
func (d *DB) scrub(ctx context.Context, copies []string) {
	rows, err := d.write.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND sql LIKE 'CREATE VIRTUAL TABLE%' AND lower(sql) LIKE '%using fts5%'`)
	if err == nil {
		var search []string
		if search, err = scan[string](rows); err == nil {
			for _, t := range search {
				_, e := d.write.ExecContext(ctx, fmt.Sprintf(`INSERT INTO %[1]q(%[1]q) VALUES('optimize')`, t))
				err = errors.Join(err, e)
			}
		}
	}
	if err != nil {
		slog.Warn("cleaning the search", "error", err)
	}
	for range 5 {
		var busy, log, done int
		if err = d.write.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &log, &done); err == nil && busy == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond) // somebody reads
	}
	if err != nil {
		slog.Warn("emptying the write-ahead log", "error", err)
	}
	had := false
	for _, f := range copies {
		err := os.Remove(f)
		had = had || err == nil && f == d.Path+atRest
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("a copy still holds what was deleted", "file", f, "error", err)
		}
	}
	if !had {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.copy != nil {
		d.copy.Stop()
	}
	d.copy = time.AfterFunc(10*time.Second, func() { // once for many
		if err := Backup(context.Background(), filepath.Dir(d.Path)); err != nil {
			slog.Warn("the copy at rest", "error", err)
		}
	})
}

// beside are the copies of the database that lie next to it.
func beside(path string) []string {
	out, _ := filepath.Glob(path + ".damaged-*")
	return append(out, path+atRest, path+atRest+".new")
}
