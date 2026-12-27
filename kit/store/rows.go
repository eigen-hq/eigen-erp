package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strconv"
	"strings"
	"sync"
)

// Rows are read into structs by column name: a field takes the column named
// by its db tag, else by its json tag, else by its own name in lower case. A field tagged db:",json" holds JSON.
// A column without a field is an error, so a typo shows at once.

type field struct {
	path []int
	json bool
}

var shapes sync.Map // reflect.Type -> map[string]field

func shape(t reflect.Type) map[string]field {
	if s, ok := shapes.Load(t); ok {
		return s.(map[string]field)
	}
	s := map[string]field{}
	var walk func(t reflect.Type, at []int)
	walk = func(t reflect.Type, at []int) {
		for i := range t.NumField() {
			f := t.Field(i)
			path := append(append([]int{}, at...), i)
			if f.Anonymous && f.Type.Kind() == reflect.Struct {
				walk(f.Type, path)
				continue
			}
			tag, opt, _ := strings.Cut(f.Tag.Get("db"), ",")
			if tag == "" {
				tag, _, _ = strings.Cut(f.Tag.Get("json"), ",")
			}
			if tag == "-" || !f.IsExported() {
				continue
			}
			if tag == "" {
				tag = strings.ToLower(f.Name)
			}
			s[tag] = field{path: path, json: opt == "json"}
		}
	}
	walk(t, nil)
	shapes.Store(t, s)
	return s
}

func scan[T any](rows *sql.Rows) ([]T, error) {
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []T{}
	t := reflect.TypeFor[T]()
	plain := t.Kind() != reflect.Struct
	var fields []field
	if !plain {
		s := shape(t)
		for _, c := range cols {
			f, ok := s[c]
			if !ok {
				return nil, fmt.Errorf("%s has no field for the column %s", t, c)
			}
			fields = append(fields, f)
		}
	}
	for rows.Next() {
		var v T
		if plain {
			if err := rows.Scan(&v); err != nil {
				return nil, err
			}
			out = append(out, v)
			continue
		}
		rv := reflect.ValueOf(&v).Elem()
		to := make([]any, len(cols))
		var later []func() error
		for i, f := range fields {
			target := rv.FieldByIndex(f.path)
			if f.json {
				text := new(sql.NullString)
				to[i] = text
				later = append(later, func() error {
					if !text.Valid || text.String == "" {
						return nil
					}
					return json.Unmarshal([]byte(text.String), target.Addr().Interface())
				})
				continue
			}
			to[i] = nullable{target}
		}
		if err := rows.Scan(to...); err != nil {
			return nil, err
		}
		for _, l := range later {
			if err := l(); err != nil {
				return nil, err
			}
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// nullable leaves a field at its zero value where the column is NULL.
type nullable struct{ to reflect.Value }

func (n nullable) Scan(src any) error {
	if src == nil {
		n.to.SetZero()
		return nil
	}
	if n.to.Kind() == reflect.Pointer {
		p := reflect.New(n.to.Type().Elem())
		if err := (nullable{p.Elem()}).Scan(src); err != nil {
			return err
		}
		n.to.Set(p)
		return nil
	}
	switch n.to.Kind() {
	case reflect.Bool:
		if i, ok := src.(int64); ok {
			n.to.SetBool(i != 0)
			return nil
		}
	case reflect.String:
		switch s := src.(type) {
		case string:
			n.to.SetString(s)
		case []byte:
			n.to.SetString(string(s))
		default:
			n.to.SetString(fmt.Sprint(s))
		}
		return nil
	case reflect.Int, reflect.Int64, reflect.Int32:
		switch i := src.(type) {
		case int64:
			n.to.SetInt(i)
			return nil
		case float64:
			n.to.SetInt(int64(i))
			return nil
		}
	case reflect.Uint, reflect.Uint64, reflect.Uint32:
		if i, ok := src.(int64); ok && i >= 0 {
			n.to.SetUint(uint64(i))
			return nil
		}
	case reflect.Float64:
		switch f := src.(type) {
		case float64:
			n.to.SetFloat(f)
			return nil
		case int64:
			n.to.SetFloat(float64(f))
			return nil
		}
	}
	return fmt.Errorf("a %T does not fit into %s", src, n.to.Type())
}

// All reads every row of a query into Ts. A query that fails is a mistake in the program, so the log names it,
// also where the caller goes on without an answer.
func All[T any](ctx context.Context, d *DB, q string, args ...any) (all []T, err error) {
	defer func() {
		if err != nil && ctx.Err() == nil {
			slog.Error("query", "error", err, "query", q)
		}
	}()
	rows, err := d.Reader(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return scan[T](rows)
}

// ErrNone: One found nothing.
var ErrNone = errors.New("no such row")

// One reads the first row; ErrNone when there is none.
func One[T any](ctx context.Context, d *DB, q string, args ...any) (T, error) {
	all, err := All[T](ctx, d, q, args...)
	if err != nil || len(all) == 0 {
		var none T
		if err == nil {
			err = ErrNone
		}
		return none, err
	}
	return all[0], nil
}

// Maybe reads the first row, or an empty one when there is none. Only a query that failed is an error.
func Maybe[T any](ctx context.Context, d *DB, q string, args ...any) (T, error) {
	x, err := One[T](ctx, d, q, args...)
	if errors.Is(err, ErrNone) {
		err = nil
	}
	return x, err
}

// Set is the columns of a row to write, by name.
type Set map[string]any

func (s Set) split() (cols []string, args []any, err error) {
	for c := range s {
		cols = append(cols, c)
	}
	// The order does not matter to the database, a stable one helps its statement cache.
	sortStrings(cols)
	for _, c := range cols {
		v := s[c]
		switch rv := reflect.ValueOf(v); rv.Kind() {
		case reflect.Slice, reflect.Map, reflect.Struct:
			b, err := json.Marshal(v)
			if err != nil {
				return nil, nil, err
			}
			v = string(b)
		case reflect.String:
			v = rv.String()
		}
		args = append(args, v)
	}
	return cols, args, nil
}

// Insert adds a row and answers its id.
func (d *DB) Insert(ctx context.Context, table string, s Set) (int64, error) {
	cols, args, err := s.split()
	if err != nil {
		return 0, err
	}
	id, _, err := d.Exec(ctx, fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s)`, table, strings.Join(cols, ","), strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",")), args...)
	return id, err
}

// Update changes the row with this id; ErrNone when there is none.
func (d *DB) Update(ctx context.Context, table string, id int64, s Set) error {
	if len(s) == 0 {
		return nil
	}
	cols, args, err := s.split()
	if err != nil {
		return err
	}
	_, n, err := d.Exec(ctx, fmt.Sprintf(`UPDATE %s SET %s=? WHERE id=?`, table, strings.Join(cols, "=?,")), append(args, id)...)
	if err == nil && n == 0 {
		return ErrNone
	}
	return err
}

// Delete removes the row with this id.
func (d *DB) Delete(ctx context.Context, table string, id int64) error {
	_, _, err := d.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE id=?`, table), id)
	return err
}

// Lost says whether a thing such as company/12 was here and is gone. What stands before the number is its table;
// anything else, such as evening/mara, is no row and never lost.
func (d *DB) Lost(ctx context.Context, ref string) (bool, error) {
	t, n, _ := strings.Cut(ref, "/")
	id, err := strconv.ParseInt(n, 10, 64)
	if err != nil {
		return false, nil
	}
	return One[bool](ctx, d, `SELECT coalesce((SELECT kind='d' FROM kit_change WHERE tbl=? AND rid=? ORDER BY id DESC LIMIT 1), 0)`, t, id)
}
