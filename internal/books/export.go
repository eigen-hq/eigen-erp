package books

import (
	"archive/zip"
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/audit"
	"github.com/eigen-hq/eigen-erp/internal/bank"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/jobs"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// Export is everything of some years in one file: for a tax audit, or to leave with.
type Export struct {
	ID    int64  `json:"id"`
	First int    `json:"first" jsonschema:"the first year in it"`
	Last  int    `json:"last" jsonschema:"the last year in it"`
	Names bool   `json:"names" jsonschema:"hours stand with the names of those who worked"`
	State string `json:"state" jsonschema:"waiting, running, ready or failed"`
	Done  int    `json:"done" jsonschema:"papers packed so far"`
	Total int    `json:"total" jsonschema:"papers to pack"`
	Size  int64  `json:"size,omitempty" jsonschema:"bytes"`
	Lost  int    `json:"lost,omitempty" jsonschema:"papers whose file is not there or not as it was; the readme names them"`
	Why   string `json:"why,omitempty" jsonschema:"what went wrong: full (no room on the disk), or broken"`
	By    string `json:"by,omitempty" db:"by_name"`
	At    string `json:"at"`
	Ready string `json:"readyAt,omitempty" db:"ready_at"`
	Until string `json:"until,omitempty" jsonschema:"when the file is deleted by itself"`
	URL   string `json:"url,omitempty" db:"-" jsonschema:"where an admin who is signed in downloads it"`
}

// ExportView is the export there is, if any, and what one can ask for.
type ExportView struct {
	Export *Export `json:"export,omitempty" jsonschema:"missing: none was made, or it is deleted again"`
	Years  []int   `json:"years" jsonschema:"the years there is something of, newest first"`
	May    bool    `json:"may" jsonschema:"this person may make and download one; only admins do"`
}

const (
	exportCols = `SELECT id, first, last, names, state, done, total, size, lost, why, by_name, at, ready_at, until FROM x_export `
	// exportDays is how long the file stays: it is as large as all papers in it, and holds everything.
	exportDays = 3
	// spare is what has to stay free on the disk.
	spare = 200 << 20
)

type exportIn struct {
	First int  `json:"first,omitempty" jsonschema:"the first year; left out: the last whole year, or this one when there is none"`
	Last  int  `json:"last,omitempty" jsonschema:"the last year; left out: only the first"`
	Names bool `json:"names,omitempty" jsonschema:"hours with the names of those who worked and their notes. An audit rarely needs them, so leave it out unless the person says so"`
}

func (b *Books) exportOps() {
	jobs.Handle(b.Jobs, "export", 1, 1, func(ctx context.Context, in documentID) error { return b.pack(ctx, in.ID) })
	b.Jobs.Every("exports", time.Hour, b.sweep)

	op.Add(b.R, op.Op{Name: "getExport", Kind: op.Read, Rare: true, Title: text("Daten fürs Finanzamt ansehen", "See the data for the tax office"),
		About: "The file with everything for the tax office: whether one is there, how far it is, and where to download it."},
		func(ctx context.Context, _ app.None) (ExportView, error) { return b.exportView(ctx) })
	op.Add(b.R, op.Op{Name: "startExport", Kind: op.Write, Rare: true, Admin: true, Counter: "deleteExport", Title: text("Daten fürs Finanzamt zusammengestellt", "Put the data for the tax office together"), Does: text("Daten fürs Finanzamt zusammenstellen", "Put the data for the tax office together"),
		About: "Packs everything of one or more years into one ZIP that can be read without this app: tables of invoices, quotes, bills, payments, bank movements, contacts, contracts, projects, hours, reminders and the log, an index.xml for the auditor's program, and every paper as the file it is. For a tax audit, or when a company wants all its data. It takes seconds to minutes: getExport says when it is ready. Nothing leaves by itself: an admin downloads it and hands it on. An older one is replaced."},
		func(ctx context.Context, in exportIn) (ExportView, error) {
			if err := b.startExport(ctx, in); err != nil {
				return ExportView{}, err
			}
			return b.exportView(ctx)
		})
	op.Add(b.R, op.Op{Name: "deleteExport", Kind: op.Write, Rare: true, Admin: true, Counter: "startExport", Title: text("Daten fürs Finanzamt gelöscht", "Deleted the file for the tax office"), Does: text("Daten fürs Finanzamt löschen", "Delete the file for the tax office"),
		About: "Deletes the file that startExport made, or stops it while it is being made. Only the copy goes, nothing in the app. It also happens by itself after three days."},
		func(ctx context.Context, _ app.None) (ExportView, error) {
			l, err := store.All[Export](ctx, b.DB, exportCols)
			if err != nil {
				return ExportView{}, err
			}
			for _, e := range l {
				store.Note(ctx, "", yearsText(e.First, e.Last))
			}
			if err := b.dropExports(ctx, ``); err != nil {
				return ExportView{}, err
			}
			return b.exportView(ctx)
		})
}

func yearsText(first, last int) string {
	if first == last {
		return itoa(first)
	}
	return itoa(first) + "-" + itoa(last)
}

func (b *Books) exportView(ctx context.Context) (ExportView, error) {
	v := ExportView{Years: []int{}, May: who.From(ctx).Admin}
	first, err := b.firstDay(ctx)
	if err != nil {
		return v, err
	}
	for y := b.Today().Year(); !first.IsZero() && y >= first.Year(); y-- {
		v.Years = append(v.Years, y)
	}
	l, err := store.All[Export](ctx, b.DB, exportCols+`ORDER BY id DESC LIMIT 1`)
	if err != nil || len(l) == 0 {
		return v, err
	}
	if v.Export = &l[0]; l[0].State == "ready" && v.May {
		v.Export.URL = b.Config.URL + "/api/export/" + num(l[0].ID)
	}
	return v, nil
}

func (b *Books) startExport(ctx context.Context, in exportIn) error {
	v, err := b.exportView(ctx)
	if err != nil {
		return err
	}
	if len(v.Years) == 0 {
		return fault.New(409, "nothing-yet", "Hier gibt es noch nichts zu übergeben. | Es ist noch keine Rechnung, kein Beleg und kein Kontoauszug da. | Sobald etwas da ist, geht es.", "There is nothing to hand over yet. | No invoice, no bill and no bank statement is here. | As soon as something is, this works.")
	}
	if in.First == 0 {
		in.First = v.Years[min(1, len(v.Years)-1)]
	}
	if in.Last == 0 {
		in.Last = in.First
	}
	if oldest := v.Years[len(v.Years)-1]; in.Last < in.First || in.Last < oldest || in.First > v.Years[0] {
		return fault.Bad(fmt.Sprintf("Aus diesen Jahren ist hier nichts. | Es gibt Unterlagen von %d bis %d. | Wähle Jahre daraus.", oldest, v.Years[0]), fmt.Sprintf("There is nothing here from those years. | There are papers from %d to %d. | Choose years from these.", oldest, v.Years[0]))
	}
	if e := v.Export; e != nil && (e.State == "waiting" || e.State == "running") && e.First == in.First && e.Last == in.Last && e.Names == in.Names {
		return nil // it is on its way
	}
	store.Note(ctx, "", yearsText(in.First, in.Last))
	if err := b.dropExports(ctx, ``); err != nil {
		return err
	}
	err = b.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) error {
		id, err := b.DB.Insert(ctx, "x_export", store.Set{"first": in.First, "last": in.Last, "names": in.Names, "by_name": who.From(ctx).Name, "at": b.stamp()})
		if err != nil {
			return err
		}
		return b.Jobs.Add(ctx, "export", "", documentID{id}, b.Now())
	})
	b.DB.Tell("x_export")
	return err
}

func (b *Books) exportFile(id int64) string {
	return filepath.Join(b.Config.Dir, "export", num(id)+".zip")
}

// dropExports deletes exports with their files. A job that is still packing one notices and stops.
func (b *Books) dropExports(ctx context.Context, where string, args ...any) error {
	ids, err := store.All[int64](ctx, b.DB, `SELECT id FROM x_export `+where, args...)
	if err != nil || len(ids) == 0 {
		return err
	}
	if _, _, err := b.DB.Exec(ctx, `DELETE FROM x_export WHERE id IN (`+marks(len(ids))+`)`, anys(ids)...); err != nil {
		return err
	}
	b.DB.Tell("x_export")
	for _, id := range ids {
		for _, f := range []string{b.exportFile(id), b.exportFile(id) + ".part"} {
			if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

// sweep deletes what is old, and files nothing knows of any more.
func (b *Books) sweep(ctx context.Context) error {
	if err := b.dropExports(ctx, `WHERE until<>'' AND until<=?`, b.stamp()); err != nil {
		return err
	}
	list, err := os.ReadDir(filepath.Join(b.Config.Dir, "export"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	known, err := store.All[int64](ctx, b.DB, `SELECT id FROM x_export`)
	if err != nil {
		return err
	}
next:
	for _, f := range list {
		for _, id := range known {
			if strings.HasPrefix(f.Name(), num(id)+".") {
				continue next
			}
		}
		if err := os.Remove(filepath.Join(b.Config.Dir, "export", f.Name())); err != nil {
			return err
		}
	}
	return nil
}

// Download sends the file to an admin who is signed in. It can be as large as all papers of the
// company, so it is a file of its own and no answer of an operation.
func (b *Books) Download(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/export/{id}", func(w http.ResponseWriter, r *http.Request) {
		p, err := b.Auth.Person(r)
		if err == nil {
			err = b.sendExport(w, r.WithContext(who.With(r.Context(), p)))
		}
		if err != nil {
			b.Fail(w, r, err)
		}
	})
}

func (b *Books) sendExport(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if !who.From(ctx).Admin {
		return fault.New(403, "admins-only", "Diese Datei lädt nur jemand aus der Verwaltung herunter. | Sie enthält alles, was die Firma gebucht hat. | Frag jemanden, der die App verwaltet.", "Only an admin downloads this file. | It holds everything the company booked. | Ask someone who runs this app.")
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	e, err := store.One[Export](ctx, b.DB, exportCols+`WHERE id=? AND state='ready'`, id)
	if err != nil {
		return exportGone(err)
	}
	f, err := os.Open(b.exportFile(id))
	if err != nil {
		return exportGone(err)
	}
	defer f.Close()
	if r.Header.Get("Range") == "" { // the log says who took everything along, once for each time
		ctx = store.Begin(ctx, &store.Act{Op: "downloadExport", Title: text("Daten fürs Finanzamt heruntergeladen", "Downloaded the data for the tax office"), Lasting: "Die Datei ist heruntergeladen."})
		store.Note(ctx, "", yearsText(e.First, e.Last))
		if err := b.DB.Do(ctx, func(context.Context, *store.Tx) error { return nil }); err != nil {
			return err
		}
	}
	c, err := b.company(ctx)
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "Finanzamt " + yearsText(e.First, e.Last) + " " + fileWord(c.Seller.Name) + ".zip"}))
	h.Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, "", store.Parse(e.Ready), f)
	return nil
}

func exportGone(err error) error {
	return fault.New(404, "export-gone", "Diese Datei gibt es nicht mehr. | Ich lösche sie nach drei Tagen von selbst, an euren Daten ändert das nichts. | Stell sie neu zusammen, das dauert nicht lange.", "This file is no longer there. | I delete it after three days by myself, which changes nothing in your data. | Put it together again, it does not take long.").Then("startExport").With(err)
}

// fileWord makes a name fit for a file.
func fileWord(s string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("/", " ", "\\", " ", ":", " ", `"`, " ").Replace(s)), " ")
}

// packed is a paper on its way into the file.
type packed struct {
	path, sha string
	size      int64
}

// pack is an export while it is made.
type pack struct {
	from, to string
	names    bool
	company  Company
	db       *sql.Tx
	papers   []packed
	bytes    int64
	at       map[string]string // what lies where
	persons  map[string]int
	lost     []string
	told     []string // a line on each table, for the readme
	sums     []string // what one can check the tables by
}

var errDropped = errors.New("the export is not wanted any more")

// pack makes the file. What goes wrong is said on the page; trying again is up to a person.
func (b *Books) pack(ctx context.Context, id int64) error {
	e, err := store.One[Export](ctx, b.DB, exportCols+`WHERE id=?`, id)
	if errors.Is(err, store.ErrNone) {
		return nil
	}
	if err != nil {
		return err
	}
	set := func(s store.Set) error {
		err := b.DB.Update(ctx, "x_export", id, s)
		b.DB.Tell("x_export")
		return err
	}
	if err := set(store.Set{"state": "running", "done": 0}); err != nil {
		return err
	}
	size, lost, err := b.packInto(ctx, e, b.exportFile(id)+".part", func(done, total int) error {
		if n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM x_export WHERE id=?`, id); err != nil || n == 0 {
			return cmp.Or(err, errDropped)
		}
		return set(store.Set{"done": done, "total": total})
	})
	if err != nil {
		_ = os.Remove(b.exportFile(id) + ".part")
		if errors.Is(err, errDropped) {
			return nil
		}
		if ctx.Err() != nil { // the app stops: it starts over
			return err
		}
		slog.Error("export", "error", err)
		why := "broken"
		if errors.Is(err, errFull) || errors.Is(err, syscall.ENOSPC) {
			why = "full"
		}
		return set(store.Set{"state": "failed", "why": why})
	}
	if err := os.Rename(b.exportFile(id)+".part", b.exportFile(id)); err != nil {
		return err
	}
	if n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM x_export WHERE id=?`, id); err != nil || n == 0 {
		_ = os.Remove(b.exportFile(id))
		return err
	}
	return set(store.Set{"state": "ready", "size": size, "lost": lost, "ready_at": b.stamp(), "until": store.Time(b.Now().AddDate(0, 0, exportDays))})
}

var errFull = errors.New("not enough room on the disk")

// packInto writes the ZIP: the tables from one moment of the database, then the papers one after the
// other, straight from the disk. It never holds more than one row and a piece of one paper.
func (b *Books) packInto(ctx context.Context, e Export, to string, tell func(done, total int) error) (size int64, lost int, err error) {
	c, err := b.company(ctx)
	if err != nil {
		return 0, 0, err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return 0, 0, err
	}
	f, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	x := &pack{names: e.Names, company: c, at: map[string]string{}, persons: map[string]int{}}
	x.from, _ = yearSpan(e.First)
	_, x.to = yearSpan(e.Last)
	z := zip.NewWriter(f)
	entry := func(name string, how uint16) (io.Writer, error) {
		return z.CreateHeader(&zip.FileHeader{Name: name, Method: how, Modified: b.Now()})
	}

	set, err := b.packTables(ctx, x, entry)
	if err != nil {
		return 0, 0, err
	}
	howto, err := store.All[struct {
		Version int    `json:"version"`
		Name    string `json:"name"`
		Size    int64  `json:"size"`
		SHA     string `json:"sha"`
	}](ctx, b.DB, `SELECT h.version, f.name, f.size, f.sha256 AS sha FROM howto h JOIN kit_file f ON f.id=h.file ORDER BY h.version`)
	if err != nil {
		return 0, 0, err
	}
	for _, h := range howto {
		x.paper("verfahrensdokumentation", fmt.Sprintf("Verfahrensdokumentation Fassung %d", h.Version), h.Name, h.Size, h.SHA)
	}
	w, err := entry("index.xml", zip.Deflate)
	if err != nil {
		return 0, 0, err
	}
	if err := set.Index(w); err != nil {
		return 0, 0, err
	}
	if w, err = entry(audit.DTDFile, zip.Deflate); err != nil {
		return 0, 0, err
	}
	if _, err := w.Write(audit.DTD); err != nil {
		return 0, 0, err
	}

	if free, err := room(filepath.Dir(to)); err == nil && free < x.bytes+spare {
		return 0, 0, fmt.Errorf("%w: %d bytes free, %d needed", errFull, free, x.bytes+spare)
	}
	last := time.Time{}
	for i, p := range x.papers {
		if err := ctx.Err(); err != nil {
			return 0, 0, err
		}
		if time.Since(last) > 700*time.Millisecond {
			if err := tell(i, len(x.papers)); err != nil {
				return 0, 0, err
			}
			last = time.Now()
		}
		if err := b.packPaper(x, p, entry); err != nil {
			return 0, 0, err
		}
	}
	if err := tell(len(x.papers), len(x.papers)); err != nil {
		return 0, 0, err
	}
	if w, err = entry("LIESMICH.txt", zip.Deflate); err != nil {
		return 0, 0, err
	}
	if _, err := io.WriteString(w, x.readme(b, e)); err != nil {
		return 0, 0, err
	}
	if err := errors.Join(z.Close(), f.Sync()); err != nil {
		return 0, 0, err
	}
	st, err := f.Stat()
	if err != nil {
		return 0, 0, err
	}
	return st.Size(), len(x.lost), nil
}

func room(dir string) (int64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(dir, &s); err != nil {
		return 0, err
	}
	return int64(s.Bavail) * int64(s.Bsize), nil //nolint:gosec,unconvert // the types differ by system
}

// packPaper copies one paper and holds it against its checksum on the way.
func (b *Books) packPaper(x *pack, p packed, entry func(string, uint16) (io.Writer, error)) error {
	f, err := os.Open(b.Files.Path(p.sha))
	if errors.Is(err, os.ErrNotExist) {
		x.lost = append(x.lost, p.path)
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	how := zip.Store // PDFs and photos are packed already
	switch filepath.Ext(p.path) {
	case ".xml", ".csv", ".txt":
		how = zip.Deflate
	}
	w, err := entry(p.path, how)
	if err != nil {
		return err
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(w, h), f); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != p.sha {
		x.lost = append(x.lost, p.path)
	}
	return nil
}

// packTables writes every table out of one moment: what is booked meanwhile does not tear them apart.
func (b *Books) packTables(ctx context.Context, x *pack, entry func(string, uint16) (io.Writer, error)) (audit.Set, error) {
	c := x.company
	set := audit.Set{Company: c.Seller.Name, Place: strings.TrimSpace(c.Seller.Zip + " " + c.Seller.City), Name: "Unterlagen " + x.from[:4], Comment: fmt.Sprintf("Unterlagen vom %s bis %s, erstellt am %s mit %s", german(x.from), german(x.to), b.Today().Text("de"), b.App.Title)}
	if x.from[:4] != x.to[:4] {
		set.Name += " bis " + x.to[:4]
	}
	pool, ok := b.DB.Reader(ctx).(*sql.DB)
	if !ok {
		return set, errors.New("an export runs in no transaction")
	}
	tx, err := pool.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return set, err
	}
	defer tx.Rollback() //nolint:errcheck // it only reads
	x.db = tx
	for _, s := range x.sheets() {
		set.Tables = append(set.Tables, s.Table)
		w, err := entry(s.File, zip.Deflate)
		if err != nil {
			return set, err
		}
		rows := s.Start(w)
		if s.sql == "" {
			err = rows.Add(b.firm(c)...)
		} else {
			err = x.fill(ctx, s, rows)
		}
		if err := errors.Join(err, rows.End()); err != nil {
			return set, fmt.Errorf("%s: %w", s.Name, err)
		}
		x.told = append(x.told, fmt.Sprintf("%-24s %6d  %s", s.File, rows.Count, s.About))
	}
	return set, x.check(ctx)
}

func (b *Books) firm(c Company) []any {
	small, vat, every := "nein", "nach vereinbarten Entgelten (Soll)", map[string]string{"month": "monatlich", "quarter": "vierteljährlich", "never": "nur im Jahr"}[c.Tax.Every]
	if c.Tax.Paid {
		vat = "nach vereinnahmten Entgelten (Ist)"
	}
	if c.Tax.Small {
		small, vat, every = "ja", "keine, Paragraf 19 UStG", ""
	}
	if c.Tax.Until != "" {
		small = "bis " + c.Tax.Until
	}
	s := c.Seller
	return []any{int64(1), s.Name, s.Street, s.Zip, s.City, s.Country, s.TaxNumber, s.VatID, s.IBAN, s.Register, small, vat, every, "SKR" + string(c.Advisor.Chart), c.Advisor.Name}
}

func (x *pack) fill(ctx context.Context, s sheet, to *audit.Rows) error {
	var args []any
	for i, day := range []string{x.from, x.to} { // as many as the statement names
		if strings.Contains(s.sql, "?"+itoa(i+1)) {
			args = append(args, day)
		}
	}
	rows, err := x.db.QueryContext(ctx, s.sql, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	for rows.Next() {
		v, at := make([]any, len(cols)), make([]any, len(cols))
		for i := range v {
			at[i] = &v[i]
		}
		if err := rows.Scan(at...); err != nil {
			return err
		}
		if s.row == nil {
			err = to.Add(v...)
		} else {
			err = s.row(v, to.Add)
		}
		if err != nil {
			return err
		}
	}
	return rows.Err()
}

func german(day string) string { return day[8:] + "." + day[5:7] + "." + day[:4] }

// check adds up what lies in the time asked for, to hold the tables against, and the app itself.
func (x *pack) check(ctx context.Context) error {
	for _, c := range []struct{ of, sql string }{
		{"Rechnungen und Stornos", `SELECT count(*), coalesce(sum(net),0), coalesce(sum(gross),0) FROM document WHERE kind<>'quote' AND issued_at<>'' AND brought=0 AND day` + within},
		{"Geprüfte Belege", `SELECT (SELECT count(*) FROM expense WHERE state='ok' AND day` + within + `), ` + splitSum("net") + `, ` + splitSum("net") + `+` + splitSum("vat") + ` FROM expense e, json_each(e.doc,'$.splits') s WHERE e.state='ok' AND e.day` + within},
	} {
		var n int
		var net, gross amount.Cents
		if err := x.db.QueryRowContext(ctx, c.sql, x.from, x.to).Scan(&n, &net, &gross); err != nil {
			return err
		}
		x.sums = append(x.sums, fmt.Sprintf("%-24s %6d  netto %s, brutto %s", c.of, n, euro(net), euro(gross)))
	}
	var n int
	var in, out amount.Cents
	if err := x.db.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(CASE WHEN sum>0 THEN sum END),0), coalesce(sum(CASE WHEN sum<0 THEN sum END),0) FROM entry WHERE day`+within, x.from, x.to).Scan(&n, &in, &out); err != nil {
		return err
	}
	x.sums = append(x.sums, fmt.Sprintf("%-24s %6d  Eingänge %s, Ausgänge %s", "Kontobewegungen", n, euro(in), euro(out)))
	return nil
}

// keepStatement remembers which file the bank's movements came from, once for each file.
func (b *Books) keepStatement(ctx context.Context, f files.File, list []bank.Statement) error {
	first, last := "", ""
	for _, st := range list {
		for _, e := range st.Entries {
			d := e.Day.String()
			if first == "" || d < first {
				first = d
			}
			last = max(last, d)
		}
	}
	if first == "" {
		return nil
	}
	if n, err := store.One[int](ctx, b.DB, `SELECT count(*) FROM statement s JOIN kit_file f ON f.id=s.file WHERE f.sha256=?`, f.SHA256); err != nil || n > 0 {
		return err
	}
	_, err := b.DB.Insert(ctx, "statement", store.Set{"file": f.ID, "first": first, "last": last, "at": b.stamp()})
	return err
}

// euro is an amount for a plain text file.
func euro(c amount.Cents) string { return strings.ReplaceAll(c.Text("de", "EUR"), "\u00a0", " ") }

func num(n int64) string { return strconv.FormatInt(n, 10) }

// readme says what lies here, for someone who sees it for the first time.
func (x *pack) readme(b *Books, e Export) string {
	c := x.company.Seller
	var t strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&t, strings.ReplaceAll(format, "\n", "\r\n")+"\r\n", a...) }
	title := fmt.Sprintf("Unterlagen von %s", c.Name)
	p("%s\n%s\n", title, strings.Repeat("=", len([]rune(title))))
	p("Zeitraum:   %s bis %s", german(x.from), german(x.to))
	p("Erstellt:   %s mit %s %s", b.Today().Text("de"), b.App.Title, b.App.Version)
	if c.TaxNumber != "" {
		p("Steuernr.:  %s", c.TaxNumber)
	}
	p(`

Was hier liegt
--------------
Alles, was die Firma in diesem Zeitraum berechnet, bekommen, bezahlt und gebucht hat. Es lässt
sich ohne das Programm lesen, aus dem es kommt.

  LIESMICH.txt      dieser Text
  *.csv             Tabellen. Sie öffnen sich in Excel, LibreOffice und jedem Texteditor.
  index.xml         beschreibt die Tabellen für Prüfprogramme wie IDEA, nach dem
                    "Beschreibungsstandard für die Datenträgerüberlassung"
  belege/           jedes Papier als die Datei, die es ist. Die Spalte "Datei" in den Tabellen
                    sagt, welches Papier zu welcher Zeile gehört.


Für die Prüfung durch das Finanzamt
-----------------------------------
Das ist die Überlassung der Daten nach Paragraf 147 Absatz 6 der Abgabenordnung (Zugriff "Z3").
Im Prüfprogramm wird die Datei index.xml eingelesen, dann sind alle Tabellen mit ihren
Verknüpfungen da.

Die Datei %s beschreibt nur die Elemente, die in der index.xml vorkommen. Sie ist
für dieses Paket geschrieben. Verlangt das Prüfprogramm das Original, gibt es der Herausgeber des
Standards (Audicon, heute CaseWare Germany) kostenlos ab. Es kommt unter demselben Namen an
dieselbe Stelle.

Die laufende Buchführung und die Steuererklärungen macht die Steuerberatung. Ihre Daten sind
nicht in diesem Paket.
`, audit.DTDFile)
	p("\nDie Tabellen\n------------\nZahlen stehen mit Komma, Tage als TT.MM.JJJJ, Zeiten in UTC.\n\n%-24s %6s  %s", "Datei", "Zeilen", "Inhalt")
	for _, l := range x.told {
		t.WriteString(l + "\r\n")
	}
	p("\n\nZum Nachrechnen\n---------------\nAlles mit einem Datum in diesem Zeitraum:\n")
	for _, l := range x.sums {
		t.WriteString(l + "\r\n")
	}
	p(`

Was nicht dabei ist, und warum
------------------------------
- Entwürfe, die nie verschickt wurden. Sie haben keine Nummer und gelten nicht.
- Verworfene Belege. Sie stehen ohne Inhalt in eingangsbelege.csv, damit keine Nummer fehlt.
- Was zu einem Kontakt an E-Mail-Adressen, Telefonnummern und Notizen gespeichert ist. Für die
  Steuer ist es ohne Bedeutung.
- Rechnungen und Belege anderer Jahre. Nur was in diesem Zeitraum bezahlt, erinnert oder storniert
  wurde, ist mit dabei, damit jede Zahlung ihr Papier hat. Die Spalte "Datum" trennt sie.`)
	if x.names {
		p(`- Bei den Stunden stehen die Namen der Menschen, die gearbeitet haben, und ihre Notizen. Das wurde
  beim Erstellen so gewählt.`)
	} else {
		p(`- Bei den Stunden steht "Person 1" statt eines Namens, und die Notizen fehlen. Für jede Person ist
  es immer dieselbe Zahl. Braucht die Prüfung die Namen, lässt sich das Paket mit ihnen erstellen.`)
	}
	p(`- Im Protokoll steht, wer etwas gebucht oder geändert hat, mit Namen. Das muss nachvollziehbar sein.
- Auf dem Konto stehen auch Löhne, mit dem Namen, den die Bank nennt.`)
	if len(x.lost) > 0 {
		p("\n\nDiese Dateien fehlen oder sind nicht mehr, wie sie waren\n--------------------------------------------------------")
		for _, l := range x.lost {
			p("- %s", l)
		}
	} else {
		p("\nJede Datei wurde beim Einpacken gegen ihre Prüfsumme (SHA-256) gehalten. Alle sind unverändert.")
	}
	if x.from[:4] == itoa(b.Today().Year()) || e.Last >= b.Today().Year() {
		p("\nDas Jahr %d läuft noch. Es kann noch etwas dazukommen.", b.Today().Year())
	}
	return t.String()
}
