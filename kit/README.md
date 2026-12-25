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

**Everything is logged and undone.** Triggers in the database write down every
change with the operation, the person and the way it came in. Nobody has to
think of it. `undo` takes back any act; an operation that must not be taken
back says why (`Lasting`) or names the one that does it (`Counter`, such as
`cancelInvoice`). The log is only added to. `Forget`
deletes a person's data for good: the entry stays, its content goes.

## Packages

| Package | What it gives |
|---|---|
| `app` | `app.Main(app.App{…})`: settings, server, MCP, sign-in, example mode, `getMe`, `listPeople`, `listLog`, `undo` |
| `op` | the table of operations: `op.Add(k.R, op.Op{…}, func(ctx, in) (out, error))` |
| `desk` | proposals: a prepared operation that waits for a yes (`k.Desk.Propose`) |
| `store` | SQLite with migrations, `All`, `One`, `Insert`, `Update`, `Delete`, `Do` (transaction), log and undo |
| `agent` | the app's agent: talks with a person (`say`), works by itself (`Agent.Work`) |
| `ai` | the cell's models: `Chat`, `ai.Ask[T]` (an answer in a fixed shape), files and pictures, `Hear` |
| `jobs` | work in the background: `jobs.Handle`, `Add`, `Every`, `Daily` |
| `files` | files by their SHA-256, unchanged for good; the pages of a PDF as pictures: `Sizes`, `Page` (kept beside the files, at most 200 MB, gone with `Forget`); `files.Words`: what an Excel, Word or PowerPoint file, contacts or a text say, for a model |
| `table` | lists people have, read and written: Excel, CSV, copied rows, contacts from a phone, see [Lists](#lists) |
| `mail` | any mailbox over IMAP and SMTP: read, send, take apart |
| `cell` | the platform: `Call` (its API), `Use` (other apps' tools), `Search` (the web), `Teach` (Knowledge), `Mail` |
| `site` | web pages: `site.Read` (the internet only), `site.Ours(k.Config.URL, address).Read` (the company's own website, which may run in the same cell); `site.Icon`: the picture a website gives itself; `site.Shared`: a mail provider's domain |
| `auth` | sign-in, sessions, tokens of a person in the background, SCIM |
| `who` | the person and the way in the context: `who.From(ctx)` |
| `fault` | an error a person understands: what happened, why, what helps |
| `live` | news to open pages; the tabs of one browser share a connection |
| `words` | a text in German and English |
| `scan` | text, files and pictures out of a PDF. Every app answers `scan.Command` first in its `main`: the viewer on the page needs it, see [its README](scan/README.md) |
| `web` | the page's half: `@cell/app`, see [its README](web/README.md) |

`app/app_test.go` is a whole small app and the shortest way to see how it fits.

## Addresses beside the operations

All of them need a sign-in, and `App.MayFile` decides about a file each time.

| Address | What it answers |
|---|---|
| `POST /api/files`, `GET /api/files/{id}` | takes a file, gives it |
| `GET /api/files/{id}/pages` | how large each page of a PDF is, in points: `{"pages":[{"width":595,"height":842}]}` |
| `GET /api/files/{id}/pages/{page}?width=` | a page as a JPEG, from 1, at the next larger of `files.Widths` |
| `GET /api/logo/{domain}` | a company's logo, or 204. The first time that is always 204: a job looks for it, and a `changed` of `x_logo` with the ref `logo/<domain>` says when it is there. Kept for 30 days, also that there is none. The example asks nobody |
| `GET /api/live` | news as server-sent events |

## Rules for operations

- A name is a verb and its thing: `findCompanies`, `createInvoice`.
- `About` tells an AI what it does and when to use it. `Title` names it for people.
- Input and output are structs. A list goes into a field. Describe fields with `jsonschema:"…"`.
- Whether this person may do it to this record is checked inside: `who.From(ctx)` has their groups.
- Errors are faults: `fault.New(status, code, "Was | Warum | Was hilft", "What | Why | What helps")`.
- Changes go through `k.DB.Insert`, `Update`, `Delete` or `Exec`. `store.Note(ctx, "company/12", "Müller GmbH")` names what it was about.
- Work that needs time goes into a job. An operation answers at once.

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
table has `id INTEGER PRIMARY KEY`, with `AUTOINCREMENT` where people link to
it, so a number is never given twice. Money is whole cents, times are UTC as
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
