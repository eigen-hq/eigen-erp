# The kit

What every app of ours has in common, so each one only writes what is its own.
One Go program with its page inside, one folder of data, built to run in a
cell of the platform. It knows nothing of customers, invoices or people's
files. Apps take it as a copy (`scripts/kit.sh`) and never change the copy.

## The idea

**The AI does the work, people steer and review.** Everything an app can do is
one operation in one table (`op`). From it come the page's address
(`POST /api/<name>`), the OpenAPI description, the MCP tool for people's
assistants and other apps, and the tool of the app's own agent. So an AI can do
whatever a person can, without extra work.

What waits for a person's yes follows from the operation's kind, not from who
wrote the prompt:

| Kind | What it is | An AI calls it |
|---|---|---|
| `read` | looks | it happens |
| `write` | changes something inside the app | it happens, and undo takes it back |
| `reach` | leaves the house: a mail, an invitation | it becomes a card that waits for a yes |
| `final` | is gone for good, or costs money | it becomes a card that waits for a yes |

A person who presses a button on the page has said yes by pressing it.
`Registry.Alone` lets the app's agent do a `reach` by itself where the person
set it so.

A yes said to an AI counts for what the card showed. If the AI changed it since,
it lays down a new card; a changed step that stays inside runs as the AI's own
call, not as the person's.

In the talk a yes in words counts for a card the person has just seen, the one
of the agent's last answer, and only where their words are a yes: a text the
agent reads can ask for anything, it cannot agree for them. An older card shows
again with `getProposal`. A person's assistant names the card (`title`) with
`acceptProposal`, so that whoever lets it call reads what they agree to. Tests
that accept a card over MCP need both.

A card from a talk belongs to who asked. What the agent prepares by itself is
everyone's, unless `Proposal.For` names someone.

**The agent works in the company's other apps too,** as the person it talks
with: one tool, `useOtherApp`, lists what they offer (`access.appTools` in the
manifest says which). In an app built on this kit it may do what it may do at
home, and what leaves the house becomes a card there; the yes is given there,
never from here. In any other app it only reads. A link to a thing in another
app is `<its address>/to/company/12`.

**A yes can be for later.** `acceptProposal` takes a time (`at`): the step is
done then, as the person who agreed, and comes back with the reason if it does
not work. A better version of the same matter stops it and says so. The page
offers it where the look of a card says `later`.

**Cards go round a team** where the app calls `k.Desk.Share(may)`: people see
what waits for a colleague, take it over or hand it on (`handProposal`).

**What waits shows in one place for all apps.** The platform asks every app's
`listWaiting` as the person, every few minutes, tells them of what is urgent
and puts the rest into their morning mail. So no app sends its own notices.
Cards are in it by themselves; `App.Short` says which are urgent and which can
be decided from title and reason alone (without a word for the yes they open the
app, as a letter to a customer should), `App.Waiting` adds what is no card.
`/to/proposal/12` opens that one card in every app, decided or not.

**Standing orders.** "Every Monday at 8, tell me who has gone quiet": a person
says it to the agent (`addRoutine`), and from then on the agent does it by
itself, as that person, in a talk of theirs. What it finds is a card of kind
`app.Report` only they see; a newer one takes the place of an unread one, and
nothing worth saying means no card. What leaves the house waits for a yes as
always. Times are the company's. After the app was down a missed run comes once,
or not at all when it is more than 12 hours late; when the model is away it is
tried again that day, and then the card says so. Every app has them by itself,
its settings page shows them with `<Routines>`. A run may only do what the
person's own talk may; in other apps it needs a sign-in of theirs that still
holds, and says so if there is none.

**Everything is logged and undone.** Triggers in the database write down every
change with the operation, the person and the way it came in. Nobody has to
think of it. `undo` takes back any act; an operation that must not be taken
back says why (`Lasting`) or names the one that does it (`Counter`, such as
`cancelInvoice`). Who takes something back needs the same right as for doing
it, and what a person decided an AI takes back only with their yes. The log is
only added to.

**What nobody needs any more goes.** `Erase` deletes a person's data for good,
down to the disk: from the tables, the log (the entry stays, its content goes),
the talks and the cards. Every night the kit deletes what has had its time:
talks after half a year, decided cards after one, what the log says after three,
sessions and files nothing holds any more, and of who left all but the name
beside what they did. `App.Keep` sets other periods; an app that keeps books
says `Keep: store.Keep{Log: -1}`.

**It works without a network.** People clock in in a cellar and photograph a
receipt in a car park. An operation marked `Later: true` waits on their device
and comes when there is a network again: in order, exactly once, and as the
person who pressed. `op.At(ctx)` is when they pressed, for every operation, so
one that writes down a time uses it instead of now. What comes after more than
14 days, or for an operation that is not marked, is refused with its reason.
Mark only what still makes sense hours later and needs no answer at once. The
one line does it in every app by itself: what someone says there reaches the
agent later (`sayLater`), with the time it was said.

**It lies on the home screen.** The program makes the web app manifest and the
worker that opens the page without a network. An app gives its icons (`npm run
icons`, see [the page's half](web/README.md)) and may list `App.Shortcuts`. A
new release takes over the next time someone goes to another page. The device
keeps the page and `getMe`, no other answer, so `App.Features` holds nothing of
the business.

## Packages

| Package | What it gives |
|---|---|
| `app` | `app.Main(app.App{…})`: settings, server, MCP, sign-in, example mode, `getMe`, `listPeople`, `listLog`, `undo` |
| `op` | the table of operations: `op.Add(k.R, op.Op{…}, func(ctx, in) (out, error))` |
| `desk` | proposals: a prepared operation that waits for a yes (`k.Desk.Propose`) |
| `store` | SQLite with migrations, `All`, `One`, `Insert`, `Update`, `Delete`, `Do` (transaction), log and undo |
| `agent` | the app's agent: talks with a person (`say`), works by itself (`Agent.Work`), carries out standing orders (`addRoutine`) |
| `ai` | the cell's models: `Chat`, `ai.Ask[T]` (an answer in a fixed shape), files and pictures, `Hear` |
| `jobs` | work in the background: `jobs.Handle`, `Add`, `Every`, `Daily` |
| `files` | files by their SHA-256, unchanged for good; the pages of a PDF as pictures: `Sizes`, `Page` (kept beside the files, at most 200 MB, gone with `Forget`); `files.Words`: what an Excel, Word or PowerPoint file, contacts or a text say, for a model |
| `table` | lists people have, read and written: Excel, CSV, copied rows, contacts from a phone, see [Lists](#lists) |
| `mail` | any mailbox over IMAP and SMTP: read, send, take apart |
| `cell` | the platform: `Call` (its API), `Use` (other apps' tools), `Search` (the web), `Teach` (Knowledge), `Mail` |
| `site` | web pages: `site.Read` (the internet only), `site.Ours(k.Config.URL, address).Read` (the company's own website, which may run in the same cell); `site.Polite`: like Read, for what a program looks up by itself, and it stays out where robots.txt says so; `site.Icon`: the picture a website gives itself; `site.Shared`: a mail provider's domain |
| `auth` | sign-in, sessions, tokens of a person in the background, SCIM |
| `who` | the person and the way in the context: `who.From(ctx)` |
| `fault` | an error a person understands: what happened, why, what helps |
| `live` | news to open pages; the tabs of one browser share a connection. With `App.MayAct` only who did something hears what it was about, everyone else that a table changed |
| `words` | a text in German and English, `Both` for one kept until somebody [reads it](#texts-nobody-knows-the-reader-of) |
| `scan` | text, files and pictures out of a PDF. Every app answers `scan.Command` first in its `main`: the viewer on the page needs it, see [its README](scan/README.md) |
| `attack` | for tests: the app as people, their assistants and strangers reach it, with a sign-in and a model that does what the attack says, see [Attacks](#attacks) |
| `web` | the page's half: `@cell/app`, see [its README](web/README.md) |

`app/app_test.go` is a whole small app and the shortest way to see how it fits.

## Addresses beside the operations

All of them need a sign-in, except the last two and what the app opens itself
([visitors](#visitors)). `App.MayFile` decides about a file each time. An
operation that takes a file's number asks it too: `k.File(ctx, id)`, never
`k.Files.Get`, which is for numbers the app itself wrote down.

| Address | What it answers |
|---|---|
| `POST /api/files`, `GET /api/files/{id}` | takes a file, gives it |
| `GET /api/files/{id}/pages` | how large each page of a PDF is, in points: `{"pages":[{"width":595,"height":842}]}` |
| `GET /api/files/{id}/pages/{page}?width=` | a page as a JPEG, from 1, at the next larger of `files.Widths` |
| `GET /api/logo/{domain}` | a company's logo, or 204. The first time that is always 204: a job looks for it, and a `changed` of `x_logo` with the ref `logo/<domain>` says when it is there. Kept for 30 days, also that there is none. The example asks nobody |
| `GET /api/live` | news as server-sent events |
| `GET /calendar/<secret>.ics` | a person's calendar, see [below](#a-persons-calendar) |
| `GET /visit/logo` | the company's own logo for visitors, or 204 (with `App.House`) |

## Attacks

Who may do what is the part of an app that breaks without anybody noticing. The
package `attack` starts the whole app with a sign-in of its own and lets tests
be the people:

```go
s := attack.New(t, app, ada, ben, eve)                 // eve has no right to it
s.Page("eve").Call("getInvoice", map[string]any{"id": 1}) // as the page does
s.Assistant("ben").RPC("tools/list", nil)               // over MCP, for ben
s.Model.Script(attack.Answer{Tool: "sendInvoice", Args: …}) // the agent, talked into it
s.Nobody().Do("GET", "/api/files/1", nil, nil)          // a stranger
```

`attack/attack_test.go` attacks the kit itself and shows how. An app adds what
is its own: each operation, asked by who may not.

## Visitors

People without an account: a customer who asks, or who opens an offer by a
secret link. `App.Public` opens what they may reach:

```go
House: func(ctx context.Context, k *app.Kit) app.House { return app.House{Website: …, Privacy: …, Imprint: …} },
Public: func(k *app.Kit, mux *http.ServeMux) {
	mux.HandleFunc("GET /offer/{token}", k.Front(app.Front{File: "offer.html", Title: words.T{De: "Angebot", En: "Offer"}}))
	app.Visit(k, mux, app.Door{At: "POST /offer/api/{token}/accept", PerMinute: 10, Title: words.T{De: "Angebot angenommen", En: "Accepted the offer"}},
		func(ctx context.Context, v app.Visitor, in accept) (offer, error) { … v.PathValue("token") … })
},
```

- `Visit` takes and answers JSON, from the page itself only, up to 64 KB
  (`Door.Most`) and `PerMinute` for each visitor. A `GET` reads the token from
  the path and has no input.
- `Front` serves a second page of the build (`rollupOptions: { input: { index:
  "web/index.html", offer: "web/offer.html" } }`) under a strict policy, unknown
  to search engines. `Inside` names the websites that may show it in a frame.
  Its half in the browser: [`Public` and `visit`](web/README.md#pages-for-visitors).
- `Form` takes what an ordinary HTML form on another website sends, such as the
  contact form the company has there already, and says where the browser goes on
  to. What does not work is shown on a page of yours, with what they wrote in
  `house.kept`. It is the only address another website may send to, and it never
  learns who is signed in. In tests ask `k.Web()`, not `k.Handler()`.
- What a visitor changes is logged as theirs (`who.Visitor`) and can be undone.
  `reach` and `final` operations wait for a colleague's yes. Name what it was about with
  `store.Note` before the first change.
- A fault below 500 is said to the visitor as you wrote it, so write it for
  them ("Sie") and tell nothing a stranger should not know. Everything else
  becomes one calm sentence, and the cause goes to the program's own log.
- The secret in a link is yours: long and random, kept as a hash, and the same
  answer (`store.ErrNone`) for wrong, old and foreign ones.

## A person's calendar

`App.Calendar` says what of the app stands in a person's days, and their phone,
Google or Outlook reads along:

```go
Calendar: func(ctx context.Context, k *app.Kit) ([]app.Entry, error) {
	me := who.From(ctx) // whose calendar it is
	return []app.Entry{
		{UID: "absence/4", Title: "Urlaub", Start: "2026-08-03", End: "2026-08-14"},             // whole days, the last one counts
		{UID: "shift/9", Title: "Frühschicht", Start: s.Begins, End: s.Ends, Busy: true, Ref: "shift/9"}, // times in UTC
	}, nil
},
```

It leaves the house, to whoever runs that calendar: put in only what the person
may see, and nothing one would not write on a wall planner. The page needs
`<Calendar about="…" />` in its settings (`/settings#calendar`). An AI can say
that there is an address and where to find it (`getCalendarAddress`), and with
the person's yes renew or end it; the address itself it never gets.

Without a sign-in: `/manifest.webmanifest`, `/sw.js` (the worker) and `/share`,
where a phone hands over what someone shares with the app (Android).

## Rules for operations

- A name is a verb and its thing: `findCompanies`, `createInvoice`.
- `About` tells an AI what it does and when to use it. `Title` names it for people.
- Input and output are structs. A list goes into a field. Describe fields with `jsonschema:"…"`.
- Whether this person may do it to this record is checked inside: `who.From(ctx)` has their groups.
- Errors are faults: `fault.New(status, code, "Was | Warum | Was hilft", "What | Why | What helps")`.
- Changes go through `k.DB.Insert`, `Update`, `Delete` or `Exec`. `store.Note(ctx, "company/12", "Müller GmbH")` names what it was about.
- Work that needs time goes into a job. An operation answers at once.
- `Later: true` lets a `write` wait on a device without a network. Then the time that counts is `op.At(ctx)`.

## Texts nobody knows the reader of

A German boss and an English colleague look at the same card. What a rule writes
now and somebody reads later is kept in both languages:
`words.T{De: "…", En: "…"}.Both()` for a card's title or reason,
`fault.Of(err).Both()` for what went wrong. Everything that leaves the app by an
operation, a visitor's page, MCP, the log's export or a question to a model goes
through `words.Read` and comes out in the reader's language. Two rules: put
`.Both()` only into columns that are answered, never into a mail, a file, a
calendar or a search index, and what a model wrote stays as it is.

## Mail from the app's own address

`k.Cell.Post` sends as `MAIL_FROM`, an address that takes no mail. So an answer
needs another way: `App.Answers` says where people reach the company, such as
the address on its invoices, and every mail names it in Reply-To. Without it that
is whoever sent the mail, if they have an address at the company's domain.
`mail.Out.ReplyTo` wins over both.

## Lists

People come from another program with a list, and want theirs out again. The
app says which columns it wants and what lists call them. Rules do the rest, no
model:

```go
var columns = table.Columns{
	{Field: "name", Names: []string{"Firma", "Company", "Name"}},
	{Field: "person", Names: []string{"Vorname", "First name", "Nachname", "Last name"}, Join: " "},
	{Field: "email", Names: []string{"Email"}, Kind: table.Mail},
	{Field: "since", Names: []string{"Kunde seit", "Customer since"}, Kind: table.Day},
}

t, ok, err := table.Open(file.Name, data) // or table.Text(pasted); ok is false for what is no list
list := t.Read(columns, me.Lang)
for _, row := range list.Rows {
	since, ok := row.Day("since") // also Text, All, Number, Cents, YesNo
}
```

- Capitals, accents, signs, numbers and units in a name do not matter: "Email"
  is also E-Mail-Adresse, E-Mail 2 and E-mail 1 - Value. Two fields that share a
  word need the whole name: Google calls a street "Address 1 - Street", so a
  field for it lists "Address street".
- A column decides together how its numbers and days are written. Show the person
  what is left: `row.Unclear` are values nobody could read, `list.Notes` say how
  something was read that could mean something else, `list.Strange` are columns
  nothing understood, `list.Others` further sheets with such a list.
- More than 20,000 rows, or a workbook that unpacks to more than 64 MB (32 MB of
  shared texts), is a fault, never a list cut short. Columns after the 400th are
  left out.

An operation of kind `read` that answers a `table.Sheet` is a download as well:
`GET /api/table/exportCompanies.xlsx?in={"q":"Bau"}`, or `.csv`, as the person
who is signed in. An AI calls the same operation and reads the rows. Cells are
texts, numbers, bools, `table.Amount` (cents), `table.Date` and `time.Time`. A
text that begins like a formula stays a text.

## Tables

Migrations are `NNN_name.sql` in the app's own folder and only added to. Every
table has `id INTEGER PRIMARY KEY`. The kit sees to it that a number is never
given twice, also after a row was deleted: links, cards, the log and other apps
hold on to it. Money is whole cents, times are UTC as
`store.Now()` writes them, a day is `2026-03-31`. Names that begin with `kit_`
belong to the kit. Tables that begin with `x_` are not logged: state that can
be read again, such as how far a mailbox is read.

## Settings

| Variable | What it is |
|---|---|
| `APP_URL`, `PORT`, `DATA_DIR` | its address, port (8080), folder (`data`) |
| `SECRET_KEY` | locks tokens and passwords on the disk; without it one is made beside the data |
| `COMPANY_NAME`, `COMPANY_LANG`, `TZ` | the company, `de` or `en`, its zone |
| `OIDC_ISSUER`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`, `OIDC_TOKEN_URL`, `ADMIN_GROUP` | sign-in; callback `/auth/callback`, back-channel logout `/auth/ended` |
| `MCP_GATEWAY_CLIENT` | the client that brings calls to `/mcp` |
| `SCIM_TOKEN` | people from the platform at `/scim/v2` |
| `MODEL_URL`, `MODEL_KEY`, `MODEL_DEFAULT`, `MODEL_FAST`, `SPEECH_MODEL`, `MODEL_SLOTS` | the models, OpenAI-compatible |
| `PLATFORM_API_URL`, `PLATFORM_API_AUDIENCE`, `PLATFORM_API_SCOPE` | the platform's API |
| `APP_TOOLS_URL`, `APP_TOOLS_SCOPE` | other apps' tools |
| `CONTEXT_URL`, `CONTEXT_KEY` | Knowledge; its check is `/knowledge/check` |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_TLS`, `MAIL_FROM` | mail from the app |
| `SHARED_IMAP_HOST`, `SHARED_IMAP_PORT` | shared mailboxes an admin let the app into, with the login above (`k.Cell.Shared`, `SharedBox`) |
| `MAILBOX_IMAP_HOST`, `MAILBOX_IMAP_PORT`, `MAILBOX_SMTP_HOST`, `MAILBOX_SMTP_PORT`, `MAILBOX_DOMAIN` | people's own mailboxes in the cell |

`<app> demo` runs it alone with example data and nobody to sign in,
`<app> openapi` writes the description for the page's types.
