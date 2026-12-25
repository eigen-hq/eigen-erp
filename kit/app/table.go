package app

import (
	"encoding/json"
	"mime"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/table"
	"github.com/eigen-hq/eigen-kit/who"
)

// sendTable answers what a read operation says as a file: /api/table/listCompanies.xlsx?in={"q":"Bau"}.
// Whether it is one is known before it runs, so a link from elsewhere starts nothing.
func (k *Kit) sendTable(w http.ResponseWriter, r *http.Request) error {
	ctx, lang := r.Context(), who.From(r.Context()).Lang
	name, kind, _ := strings.Cut(r.PathValue("file"), ".")
	if o := k.R.Get(name); kind != "xlsx" && kind != "csv" || o != nil && (o.Kind != op.Read || !o.Answers(reflect.TypeFor[table.Sheet]())) {
		return fault.New(400, "no-table",
			"Das gibt es nicht als Tabelle. | Als Excel oder CSV lade ich nur herunter, was selbst eine Liste ist. | Öffne die Seite mit der Liste und lade sie dort herunter.",
			"This does not come as a table. | I only download as Excel or CSV what is a list itself. | Open the page with the list and download it there.")
	}
	out, err := k.R.Run(ctx, name, json.RawMessage(r.URL.Query().Get("in")))
	if err != nil {
		return err
	}
	s := out.(table.Sheet)
	title := strings.Join(strings.FieldsFunc(s.Name, func(c rune) bool { return c < ' ' || strings.ContainsRune(`/\:*?"<>|`, c) }), " ")
	if strings.TrimSpace(title) == "" {
		title = name
	}
	h := w.Header()
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": strings.TrimSpace(title) + " " + time.Now().In(k.Config.Zone).Format(time.DateOnly) + "." + kind}))
	h.Set("Cache-Control", "no-store")
	if kind == "csv" {
		h.Set("Content-Type", "text/csv; charset=utf-8")
		err = table.CSV(w, s, lang)
	} else {
		h.Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		err = table.XLSX(w, s)
	}
	if err != nil && fault.Of(err).Status < 500 { // nothing is written yet
		h.Del("Content-Disposition")
		return err
	}
	if err != nil {
		k.Log.Warn("table", "operation", name, "error", err) // it was on its way: whoever loaded it has gone
	}
	return nil
}
