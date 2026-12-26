package books

import (
	"context"
	"io/fs"
	"net/http"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/words"
)

// App is the whole program: the office, and what the kit asks it. started gets the office as it begins, for tests.
func App(title, version string, ui fs.FS, started ...func(*Books)) app.App {
	var b *Books
	return app.App{
		Name: "erp", Title: title, Version: version, Migrations: Migrations(), UI: ui,
		Money: "amounts are euros, such as 1234.50,",
		Setup: func(k *app.Kit) error {
			b = New(k)
			for _, f := range started {
				f(b)
			}
			return nil
		},
		Prompt: func(ctx context.Context, _ *app.Kit) string {
			switch {
			case b.Keeps(ctx):
				return Prompt
			case b.Looks(ctx):
				return LookPrompt
			}
			return StaffPrompt
		},
		Guide:     Guide,
		Features:  func(ctx context.Context, _ *app.Kit) map[string]any { return b.Features(ctx) },
		Public:    func(_ *app.Kit, mux *http.ServeMux) { b.Public(mux); b.Download(mux); b.Sheet(mux) },
		Demo:      func(ctx context.Context, _ *app.Kit) error { return b.Play(ctx) },
		MayUse:    func(ctx context.Context, name string) error { return b.MayUse(ctx, name) },
		MayAct:    func(ctx context.Context, e store.Entry) bool { return b.MayAct(ctx, e) },
		MayFile:   func(ctx context.Context, f files.File) error { return b.MayFile(ctx, f) },
		MayUndo:   func(ctx context.Context, e store.Entry) error { return b.MayUndo(ctx, e) },
		Short:     func(ctx context.Context, p desk.Proposal) app.Short { return b.Short(ctx, p) },
		Waiting:   func(ctx context.Context, _ *app.Kit) ([]app.Waiting, error) { return b.Waiting(ctx) },
		Answers:   func(ctx context.Context, _ *app.Kit) mail.Who { return b.Answers(ctx) },
		Calendar:  func(ctx context.Context, _ *app.Kit) ([]app.Entry, error) { return b.Calendar(ctx) },
		Person:    func(ctx context.Context, _ *app.Kit, ref string) (app.Somebody, error) { return b.Person(ctx, ref) },
		PersonRef: PersonRef,
		Periods:   func(context.Context, *app.Kit) []app.Period { return Periods() },
		Keep:      store.Keep{Log: -1}, // what the books say about a change stays with them
		WorksWith: []string{"crm", "hr"},
		Shortcuts: []app.Shortcut{
			{Name: words.T{De: "Sagen, was ansteht", En: "Say what is up"}, URL: "/?say"},
			{Name: words.T{De: "Beleg abgeben", En: "Hand in a bill"}, URL: "/expenses"},
			{Name: words.T{De: "Wer noch zahlt", En: "Who still pays"}, URL: "/income"},
		},
		DemoPeople: DemoPeople, DemoModel: DemoModel,
	}
}
