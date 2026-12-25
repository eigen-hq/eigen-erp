package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
)

// A number is given once. SQLite takes the highest there is plus one, so the one after a row that was
// deleted got its number, and with it what the log, a card, a link in a mail and other apps still say
// about the one before: somebody's yes went to a stranger's card.
var numbered = regexp.MustCompile(`(?i)\bINTEGER\s+PRIMARY\s+KEY(\s*[,)])`)

// once has the tables count on instead, those that are there already too: SQLite reads AUTOINCREMENT from the
// text of a table, and what is on the disk is the same with and without it. The migrations need not say it.
func (d *DB) once(ctx context.Context) (err error) {
	// The kit's own that others point to. Its log only grows, and nobody keeps the number of a job.
	names := append(slices.Collect(maps.Keys(d.logged)), "kit_file", "kit_talk", "kit_turn")
	texts := map[string]string{}
	for _, t := range names {
		rows, err := d.write.QueryContext(ctx, `SELECT sql FROM sqlite_schema WHERE type='table' AND name=?`, t)
		if err != nil {
			return err
		}
		is, err := scan[string](rows)
		if err != nil {
			return err
		}
		for _, text := range is {
			if on := numbered.ReplaceAllString(text, `INTEGER PRIMARY KEY AUTOINCREMENT$1`); on != text {
				texts[t] = on
			}
		}
	}
	if len(texts) == 0 {
		return nil
	}
	tx, err := d.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback())
		}
		// Not part of the transaction: the text of a table can be written by nobody after this.
		_, off := d.write.ExecContext(ctx, `PRAGMA writable_schema=RESET`)
		err = errors.Join(err, off)
	}()
	var version int
	if err := tx.QueryRowContext(ctx, `PRAGMA schema_version`).Scan(&version); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `PRAGMA writable_schema=ON`); err != nil {
		return err
	}
	for t, text := range texts {
		if _, err := tx.ExecContext(ctx, `UPDATE sqlite_schema SET sql=? WHERE type='table' AND name=?`, text, t); err != nil {
			return err
		}
		// The log knows the highest that ever was.
		if _, err := tx.ExecContext(ctx, `INSERT INTO sqlite_sequence (name, seq) SELECT ?, max(rid) FROM kit_change WHERE tbl=? HAVING max(rid) IS NOT NULL`, t, t); err != nil {
			return err
		}
	}
	// Read again, and all of it, before it counts.
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA schema_version=%d; PRAGMA writable_schema=RESET`, version+1)); err != nil {
		return err
	}
	for t := range texts {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`SELECT 1 FROM %q LIMIT 1`, t)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
