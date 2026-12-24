package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// A volume copied while the app runs can hold a database torn in the middle
// of a write. So right before the platform copies it, the app puts a second
// database at rest beside the first (Backup), and Open takes that one when the
// first is damaged.

const atRest = ".copy"

// Backup writes the database in dir as it is now into one file beside it.
// The app goes on meanwhile.
func Backup(ctx context.Context, dir string) error {
	path := filepath.Join(dir, "app.db")
	if _, err := os.Stat(path); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(10000)")
	if err != nil {
		return err
	}
	defer db.Close()
	fresh := path + atRest + ".new"
	if err := os.Remove(fresh); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, fresh); err != nil {
		return err
	}
	f, err := os.OpenFile(fresh, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(fresh, path+atRest)
}

// whole says whether the database holds together.
func whole(ctx context.Context, db *sql.DB) error {
	var s string
	if err := db.QueryRowContext(ctx, `PRAGMA quick_check(1)`).Scan(&s); err != nil {
		return err
	}
	if s != "ok" {
		return errors.New(s)
	}
	return nil
}

// bringBack puts the copy in the place of a damaged database, which stays beside it.
func bringBack(path string) error {
	if _, err := os.Stat(path + atRest); err != nil {
		return err
	}
	aside := path + ".damaged-" + time.Now().UTC().Format("20060102-150405")
	for _, end := range []string{"", "-wal", "-shm"} {
		if err := os.Rename(path+end, aside+end); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	data, err := os.ReadFile(path + atRest)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
