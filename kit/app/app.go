// Package app puts an app together: its operations behind a page, an agent
// and MCP, in one program that runs in a cell, or alone with example data.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // the image has none

	"github.com/eigen-hq/eigen-kit/agent"
	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/auth"
	"github.com/eigen-hq/eigen-kit/cell"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/jobs"
	"github.com/eigen-hq/eigen-kit/live"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// App is what makes a product out of the kit.
type App struct {
	// Name is the technical name (crm), Title what people read (CRM).
	Name, Title, Version string
	// Migrations is a folder of NNN_name.sql files, UI the built page.
	Migrations, UI fs.FS
	// Setup registers the operations, jobs and clocks.
	Setup func(k *Kit) error
	// Prompt tells the agent what the app is about.
	Prompt func(ctx context.Context, k *Kit) string
	// Guide tells people's own assistants what to begin with here, in a few sentences: many programs show their
	// model only the first 2,000 characters of what an app says about itself, and the kit's part takes half.
	Guide string
	// Money tells those assistants how amounts are written here, such as "amounts are euros". Empty: whole cents.
	Money string
	// Answers is where people reach the company, such as the address on its invoices: mail from the app's own
	// address (Cell.Post) says so, because that address takes none. Without it answers go to whoever sent the
	// mail, if they have an address at the same domain.
	Answers func(ctx context.Context, k *Kit) mail.Who
	// WorksWith are the catalog names of the apps whose tools the agent uses, as in access.appTools of
	// cell.yaml. While one of them is not connected, the agent says so instead of that there is nothing.
	WorksWith []string
	// Features adds what the page has to know at its start to getMe.
	Features func(ctx context.Context, k *Kit) map[string]any
	// Public adds addresses that need no sign-in: Visit, Form, k.Front. Anything else goes in k.Limit.
	Public func(k *Kit, mux *http.ServeMux)
	// House is what visitors see of the company beside its name.
	House func(ctx context.Context, k *Kit) House
	// Calendar is what the person in ctx has in their days here, for their own calendar; nil: there is none to subscribe to.
	Calendar func(ctx context.Context, k *Kit) ([]Entry, error)
	// MayRead answers which of these ids of Knowledge a person may read; nil: all.
	MayRead func(ctx context.Context, p who.Person, ids []string) []string
	// MayFile says whether the person in ctx may open a file; nil: whoever may open the app.
	MayFile func(ctx context.Context, f files.File) error
	// MayUse says whether the person in ctx may use an operation at all, whatever it is about: nil, or why not.
	// It is asked before everything else, and what somebody may not use is in none of the lists their AIs get.
	// For a card that runs no operation it is asked with the card's kind: whoever is refused neither sees nor
	// answers it. So a name it does not know is better refused.
	MayUse func(ctx context.Context, name string) error
	// MayAct says whether the person in ctx may see this act of the log; nil: whoever may open the app.
	MayAct func(ctx context.Context, e store.Entry) bool
	// MayUndo says whether the person in ctx, who sees this act, may take it back: nil, or why not. Whoever
	// may not do what it was may not take it back either (Admin, MayUse); that needs no word here.
	MayUndo func(ctx context.Context, e store.Entry) error
	// Keep says how long the kit keeps talks, cards and what the log says; without it half a year, one and three.
	Keep store.Keep
	// Person is all the app has about one person, by a ref it gave out: exportPerson, exportMe, lookAtForgetting
	// and forgetPerson come from it. It is a fault where the person in ctx may not. It is asked for every card
	// about somebody, so it only looks up what there is; what it says comes from Part.Lines. For who works with
	// the app it is asked with "colleague/<sub>": what there is about them beside what the kit has itself.
	Person func(ctx context.Context, k *Kit, ref string) (Somebody, error)
	// PersonRef tells an AI what such a ref looks like: "person/12, from findPeople".
	PersonRef string
	// Periods says how long the app keeps what it has about people, for listPeriods.
	Periods func(ctx context.Context, k *Kit) []Period
	// Waiting adds what waits for the person in ctx and is no card. It is asked often: quick, and without a model.
	Waiting func(ctx context.Context, k *Kit) ([]Waiting, error)
	// Short says how a card looks away from the app, where people see what waits for them everywhere; nil: they open the app.
	Short func(ctx context.Context, p desk.Proposal) Short
	// Shortcuts are what a long press on the app's icon offers on a phone, at most four.
	Shortcuts []Shortcut
	// Demo fills an empty app with example data; DemoPeople are there then, the first one signed in.
	Demo       func(ctx context.Context, k *Kit) error
	DemoPeople []who.Person
	// DemoModel answers the example's questions where no model is connected.
	DemoModel func(k *Kit) http.RoundTripper
}

// Kit is everything the app's code works with.
type Kit struct {
	App    App
	DB     *store.DB
	R      *op.Registry
	Desk   *desk.Desk
	AI     *ai.Client
	Agent  *agent.Agent
	Hub    *live.Hub
	Jobs   *jobs.Runner
	Files  *files.Files
	Auth   *auth.Auth
	Cell   *cell.Cell
	Config Config

	given sync.Map // the yeses that came with a question of ours, and whether they did their work
	Log   *slog.Logger
	Demo  bool

	built  func() (built, error)
	packed sync.Map       // file of the page → packed
	forms  *http.ServeMux // what Form opened, for Web
}

// Config is the app's settings, from the environment.
type Config struct {
	URL, Dir, Port string
	Secret         string
	Company        string
	Zone           *time.Location
	Lang           string
	Knowledge      string
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func number(key string, def int) int {
	n, err := strconv.Atoi(os.Getenv(key))
	if err != nil {
		return def
	}
	return n
}

// Main runs the program: serve (the default), demo, backup, or openapi.
func Main(a App) {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	slog.SetDefault(log)
	tame()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve(ctx, a, log, false, env("DATA_DIR", "data"), env("PORT", "8080"))
	case "demo":
		f := flag.NewFlagSet("demo", flag.ExitOnError)
		dir := f.String("dir", "", "where the example keeps its data; empty: a new folder that goes away")
		port := f.String("port", env("PORT", "8080"), "port")
		empty := f.Bool("empty", false, "without example data, to see the first day")
		_ = f.Parse(os.Args[2:])
		if *empty {
			a.Demo = nil
		}
		if *dir == "" {
			if *dir, err = os.MkdirTemp("", a.Name); err != nil {
				break
			}
			defer func() { _ = os.RemoveAll(*dir) }()
		}
		err = serve(ctx, a, log, true, *dir, *port)
	case "backup":
		// Before the platform copies the volume (backup.hooks): a copy of the database at rest.
		err = store.Backup(ctx, env("DATA_DIR", "data"))
	case "openapi":
		var dir string
		if dir, err = os.MkdirTemp("", a.Name); err != nil {
			break
		}
		defer func() { _ = os.RemoveAll(dir) }()
		var k *Kit
		if k, err = New(ctx, a, log, true, dir); err == nil {
			e := json.NewEncoder(os.Stdout)
			e.SetIndent("", "  ")
			err = e.Encode(k.R.OpenAPI(a.Title, a.Version))
			_ = k.DB.Close()
		}
	case "healthy":
		// For an image without a shell.
		var res *http.Response
		if res, err = http.Get("http://127.0.0.1:" + env("PORT", "8080") + "/healthz"); err == nil && res.StatusCode != 200 {
			err = errors.New(res.Status)
		}
	default:
		err = fmt.Errorf("no command %q: serve, demo, backup or openapi", cmd)
	}
	if err != nil {
		log.Error("stopped", "error", err)
		os.Exit(1)
	}
}

// New builds the app without starting its clocks, also for tests.
func New(ctx context.Context, a App, log *slog.Logger, demo bool, dir string) (*Kit, error) {
	c := Config{URL: env("APP_URL", "http://localhost:"+env("PORT", "8080")), Dir: dir, Port: env("PORT", "8080"), Company: env("COMPANY_NAME", ""), Lang: env("COMPANY_LANG", "de"), Knowledge: env("CONTEXT_URL", "")}
	var err error
	if c.Zone, err = time.LoadLocation(env("TZ", "Europe/Berlin")); err != nil {
		return nil, fmt.Errorf("TZ: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if c.Secret, err = secret(dir); err != nil {
		return nil, err
	}
	db, err := store.Open(ctx, dir, store.Part{Name: a.Name, FS: a.Migrations})
	if err != nil {
		return nil, err
	}
	k := &Kit{App: a, DB: db, Config: c, Log: log, Demo: demo, Hub: live.New(), Jobs: jobs.New(db)}
	if k.Files, err = files.New(db, filepath.Join(dir, "files")); err != nil {
		return nil, err
	}
	k.R = op.New(db)
	k.R.Use = a.MayUse
	k.Desk = desk.New(k.R)
	k.Desk.Zone = c.Zone
	k.AI = &ai.Client{URL: env("MODEL_URL", ""), Key: env("MODEL_KEY", ""), Default: env("MODEL_DEFAULT", "default"), Fast: env("MODEL_FAST", env("MODEL_DEFAULT", "default")), Speech: env("SPEECH_MODEL", ""), Slots: make(chan struct{}, number("MODEL_SLOTS", 4))}
	k.AI.Turned = func() { db.Tell("kit_setting") } // the pages ask anew who thinks along
	k.AI.Back = func() {
		go func() { // whoever asked the model may be in the middle of a write
			if err := k.Jobs.Back(context.Background(), "no-model", "model-away", "model-locked", "model-unpaid"); err != nil {
				log.Error("what waited for the model goes on later", "error", err)
			}
		}()
	}
	k.Jobs.Lang = func() string { return k.Lang() }
	k.Jobs.Zone = func() *time.Location { return c.Zone }

	ac := auth.Config{Issuer: env("OIDC_ISSUER", ""), ClientID: env("OIDC_CLIENT_ID", ""), ClientSecret: env("OIDC_CLIENT_SECRET", ""), URL: c.URL, AdminGroup: env("ADMIN_GROUP", "cell-admins"), Gateway: env("MCP_GATEWAY_CLIENT", ""), SCIM: env("SCIM_TOKEN", ""), Lang: k.Lang}
	if demo {
		ac = auth.Config{URL: c.URL, Demo: a.DemoPeople, SCIM: ac.SCIM}
		if len(ac.Demo) == 0 {
			ac.Demo = []who.Person{{Sub: "demo", Name: "Demo", Username: "demo", Email: "demo@example.com", Admin: true}}
		}
		if k.AI.URL == "" && a.DemoModel != nil {
			k.AI.URL, k.AI.HTTP = "http://example.invalid/v1", &http.Client{Transport: a.DemoModel(k)}
		}
	} else if ac.Issuer == "" || ac.ClientID == "" {
		return nil, errors.New("OIDC_ISSUER and OIDC_CLIENT_ID say who signs people in; for a look without a cell run: demo")
	}
	if k.Auth, err = auth.New(db, ac, c.Secret); err != nil {
		return nil, err
	}
	k.R.Zone, k.R.URL = c.Zone, strings.TrimRight(c.URL, "/")
	k.R.People = func(ctx context.Context) (here, left []who.Person, err error) {
		if here, err = k.Auth.People(ctx); err == nil {
			left, err = k.Auth.Left(ctx)
		}
		return here, left, err
	}
	k.Cell = &cell.Cell{
		TokenURL: env("OIDC_TOKEN_URL", strings.TrimSuffix(ac.Issuer, "/")+"/protocol/openid-connect/token"), ClientID: ac.ClientID, ClientSecret: ac.ClientSecret,
		API: env("PLATFORM_API_URL", ""), Audience: env("PLATFORM_API_AUDIENCE", ""), Scope: env("PLATFORM_API_SCOPE", ""),
		Tools: env("APP_TOOLS_URL", ""), ToolsScope: env("APP_TOOLS_SCOPE", ""),
		Knowledge: c.Knowledge, KnowledgeKey: env("CONTEXT_KEY", ""),
		MailDomain: env("MAILBOX_DOMAIN", ""),
		IMAP:       mail.Server{Host: env("MAILBOX_IMAP_HOST", ""), Port: number("MAILBOX_IMAP_PORT", 993), TLS: "tls"},
		SMTP:       mail.Server{Host: env("MAILBOX_SMTP_HOST", ""), Port: number("MAILBOX_SMTP_PORT", 465), TLS: "tls"},
	}
	if !demo {
		k.Cell.Token = k.Auth.Token
	}
	if h := env("SMTP_HOST", ""); h != "" {
		k.Cell.Post = &mail.Box{SMTP: mail.Server{Host: h, Port: number("SMTP_PORT", 2525), TLS: env("SMTP_TLS", "none")}, User: env("SMTP_USER", ""), Password: env("SMTP_PASSWORD", ""), Address: env("MAIL_FROM", env("SMTP_USER", "")), Name: a.Title, Inside: true,
			IMAP: mail.Server{Host: env("SHARED_IMAP_HOST", ""), Port: number("SHARED_IMAP_PORT", 993), TLS: "tls"}}
		k.Cell.Post.Answers = func(ctx context.Context) []mail.Who { return k.answers(ctx) }
	}
	k.Agent = &agent.Agent{R: k.R, AI: k.AI, Hub: k.Hub, Files: k.Files, App: a.Title, Company: func() string { return k.Company(context.Background()) }, Zone: k.Jobs.Zone, Base: ctx, Cell: k.Cell, WorksWith: a.WorksWith,
		Prompt: func(ctx context.Context) string {
			if a.Prompt == nil {
				return ""
			}
			return a.Prompt(ctx, k)
		}}
	k.Agent.File = k.File
	k.Agent.Register(k.Desk)
	k.Desk.Person = k.Auth.Active
	k.operations()
	k.bringing()
	k.waiting()
	k.routines()
	k.logos()
	k.calendar()
	k.sayingLater()
	if a.Setup != nil {
		if err := a.Setup(k); err != nil {
			return nil, err
		}
	}
	k.people()
	k.tellLater()
	k.built = sync.OnceValues(k.build)
	db.OnChange(k.news)
	k.Jobs.Every("wake", time.Minute, k.Desk.Wake)
	k.Jobs.Daily("age", 3, -1, func(ctx context.Context) error { return errors.Join(db.Age(ctx, a.Keep), k.Files.Age(ctx)) })
	return k, nil
}

// news tells the open pages what changed, so that they read it again. Where not everybody sees every act,
// only who did it learns which one it was and what it was about.
func (k *Kit) news(c store.Changed) {
	if k.App.MayAct == nil {
		k.Hub.Send(live.Event{Name: "changed", Data: c})
		return
	}
	if c.By != "" {
		k.Hub.Send(live.Event{Name: "changed", To: c.By, Data: c})
	}
	k.Hub.Send(live.Event{Name: "changed", Not: c.By, Data: store.Changed{Tables: c.Tables}})
}

// secret is what tokens and passwords are locked with: from the cell, or made once beside the data.
func secret(dir string) (string, error) {
	if s := os.Getenv("SECRET_KEY"); s != "" {
		return s, nil
	}
	p := filepath.Join(dir, "secret.key")
	raw, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		raw = []byte(random())
		err = os.WriteFile(p, raw, 0o600)
	}
	return strings.TrimSpace(string(raw)), err
}

// Company is the company's name, as the cell or a person here gave it.
func (k *Kit) Company(ctx context.Context) string {
	return k.DB.Setting(ctx, "company", k.Config.Company)
}

// Lang is the language the app works in when nobody is there.
func (k *Kit) Lang() string { return k.DB.Setting(context.Background(), "lang", k.Config.Lang) }

func serve(ctx context.Context, a App, log *slog.Logger, demo bool, dir, port string) error {
	if os.Getenv("PORT") == "" {
		_ = os.Setenv("PORT", port)
	}
	k, err := New(ctx, a, log, demo, dir)
	if err != nil {
		return err
	}
	defer func() { _ = k.DB.Close() }()
	if demo && a.Demo != nil && k.DB.Setting(ctx, "demo", "") == "" {
		if err := a.Demo(who.With(ctx, who.App(who.Rule, k.Lang())), k); err != nil {
			return err
		}
		if err := k.DB.SetSetting(ctx, "demo", "1"); err != nil {
			return err
		}
	}
	s := &http.Server{Addr: ":" + port, Handler: k.Web(), ReadHeaderTimeout: 15 * time.Second, IdleTimeout: 2 * time.Minute}
	s.RegisterOnShutdown(k.Hub.Close)
	done, worked := make(chan error, 2), make(chan struct{})
	work, stop := context.WithCancel(ctx)
	defer stop()
	go func() { done <- s.ListenAndServe() }()
	go func() { defer close(worked); done <- k.Jobs.Run(work) }()
	log.Info("ready", "url", k.Config.URL, "demo", demo)
	select {
	case <-ctx.Done():
	case err = <-done:
		if errors.Is(err, context.Canceled) {
			err = nil
		}
	}
	end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
	defer cancel()
	stop()
	_ = s.Shutdown(end)
	select { // a mail on its way is noted as gone before the database closes
	case <-worked:
	case <-end.Done():
	}
	return err
}

// tame keeps the program small: garbage goes at half the usual size, which costs nothing one can measure,
// and well before the container is full. The reader of PDFs beside it needs room too (scan).
// GOGC and GOMEMLIMIT win.
func tame() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(50)
	}
	raw, _ := os.ReadFile("/sys/fs/cgroup/memory.max")
	if n, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64); err == nil && os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(n / 3 * 2)
	}
}

// answers is where an answer to a mail from the app's own address goes.
func (k *Kit) answers(ctx context.Context) []mail.Who {
	own := k.Cell.Post.Address
	if k.App.Answers != nil {
		if w := k.App.Answers(ctx, k); w.Address != "" && !strings.EqualFold(w.Address, own) {
			return []mail.Who{w}
		}
	}
	// Somebody's address outside the company is theirs alone, and stays inside.
	p := who.From(ctx)
	_, theirs, ok := strings.Cut(p.Email, "@")
	if _, ours, _ := strings.Cut(own, "@"); !ok || !strings.EqualFold(theirs, ours) || strings.EqualFold(p.Email, own) {
		return nil
	}
	return []mail.Who{{Name: p.Name, Address: p.Email}}
}
