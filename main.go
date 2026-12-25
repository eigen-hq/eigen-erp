// The program: the office of a small company, with its page inside.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"os"

	"github.com/eigen-hq/eigen-erp/internal/books"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/scan"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

//go:embed all:dist
var dist embed.FS

// brand.json holds the product's name, for the program and its page. The technical name stays erp.
//
//go:embed brand.json
var brand []byte

var version = "0.1.0"

func main() {
	if len(os.Args) > 1 && os.Args[1] == scan.Command { // reads one PDF in a process of its own
		if err := scan.Main(os.Stdin, os.Stdout); err != nil {
			slog.Error("read", "error", err)
			os.Exit(1)
		}
		return
	}
	ui, _ := fs.Sub(dist, "dist")
	var about struct{ Name string }
	if err := json.Unmarshal(brand, &about); err != nil {
		panic(err)
	}
	var b *books.Books
	app.Main(app.App{
		Name: "erp", Title: about.Name, Version: version, Migrations: books.Migrations(), UI: ui,
		Setup:     func(k *app.Kit) error { b = books.New(k); return nil },
		Prompt:    func(context.Context, *app.Kit) string { return books.Prompt },
		Guide:     books.Guide,
		Features:  func(ctx context.Context, _ *app.Kit) map[string]any { return b.Features(ctx) },
		Public:    func(_ *app.Kit, mux *http.ServeMux) { b.Public(mux); b.Download(mux); b.Sheet(mux) },
		Demo:      func(ctx context.Context, _ *app.Kit) error { return b.Play(ctx) },
		MayFile:   func(ctx context.Context, f files.File) error { return b.MayFile(ctx, f) },
		MayUndo:   func(ctx context.Context, e store.Entry) error { return b.MayUndo(ctx, e) },
		Short:     func(ctx context.Context, p desk.Proposal) app.Short { return b.Short(ctx, p) },
		Waiting:   func(ctx context.Context, _ *app.Kit) ([]app.Waiting, error) { return b.Waiting(ctx) },
		Answers:   func(ctx context.Context, _ *app.Kit) mail.Who { return b.Answers(ctx) },
		Calendar:  func(ctx context.Context, _ *app.Kit) ([]app.Entry, error) { return b.Calendar(ctx) },
		Person:    func(ctx context.Context, _ *app.Kit, ref string) (app.Somebody, error) { return b.Person(ctx, ref) },
		PersonRef: books.PersonRef,
		Periods:   func(context.Context, *app.Kit) []app.Period { return books.Periods() },
		Keep:      store.Keep{Log: -1}, // what the books say about a change stays with them
		WorksWith: []string{"crm", "hr"},
		Shortcuts: []app.Shortcut{
			{Name: words.T{De: "Sagen, was ansteht", En: "Say what is up"}, URL: "/?say"},
			{Name: words.T{De: "Beleg abgeben", En: "Hand in a bill"}, URL: "/expenses"},
			{Name: words.T{De: "Wer noch zahlt", En: "Who still pays"}, URL: "/income"},
		},
		DemoPeople: books.DemoPeople, DemoModel: books.DemoModel,
	})
}
