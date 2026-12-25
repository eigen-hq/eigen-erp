# CLAUDE.md

Instructions for coding agents in this repo. Codex reads the same file as `AGENTS.md`.

Quotes, invoices, expenses, payments and projects for small companies in Germany. An app of its own that runs
in a cell of the [platform](https://github.com/eigen-hq/eigen-platform); the product, its principles
and its guardrails there hold here too. **Read [`docs/concept.md`](docs/concept.md) first**: who this is for, how
it should feel, what the AI decides alone.

## Rules

- **The AI does it, people review the result.** Every action a person has is an operation, and every operation is open to
  the agent and to people's own assistants. A new feature starts from "it does this by itself".
- **Numbers are computed, never written by a model.** Sums, tax, due days, matches, bookings: `internal/`, with tests. What a
  model reads goes through the same checks.
- **An issued invoice never changes.** It is cancelled with a second paper. The log only grows, papers are kept
  by their SHA-256.
- **Words a teacher understands.** No debtor account, no format name, no code on a screen. A message says what
  happened, why, and what to do. German and English, every word in one place per language.
- **Use the platform, rebuild nothing.** Sign-in, mail, models, backups, company knowledge come from the cell; customers from the
  CRM, hours from HR, through their tools, as the person. It also runs without them.
- **Generic.** Nothing for one customer. The product's name is in one file per side.
- **Open source only.** License and version of each block in [`docs/licenses.md`](docs/licenses.md).
- `kit/` is a copy of the shared kit. Never change it here.

## Where things are

`internal/amount` money without rounding surprises · `internal/vat` German VAT · `internal/sales` documents and their totals ·
`internal/einvoice` EN 16931 both ways · `internal/paper` the letters · `internal/expense` papers that come in and what is wrong with them ·
`internal/trip` kilometres and days away · `internal/bring` lists from the program before · `internal/bank` statements · `internal/match` which payment pays what · `internal/dunning` reminders ·
`internal/accounts` SKR03/04 · `internal/datev` the hand-over · `internal/audit` the data for the tax office · `internal/outlook` the account in the next weeks, what comes again and again · `internal/pay` IBAN, GiroCode, SEPA · `internal/books`
the office itself: operations, work in the background, jobs billed in parts (`steps.go`), hours from the app for working time (`hours.go`), what goes along with an invoice and is billed on (`along.go`), confirmations and delivery notes (`letters.go`), the price list (`price.go`), what takes a yes or an admin (`trust.go`), who keeps the books and what everybody else hands in (`staff.go`), who is meant by a name (`meet.go`), what customers see without an account (`link*.go`), the example (`demo*.go`) · `web/src` the pages: `pages`, `cards` (what waits for a yes),
`parts` · `kit/scan` PDFs

## Before you hand over

`make check` and `make e2e` (`KEYS=1 make e2e` goes the same ways without a mouse), then look at what you changed: German and English, light and dark, on a desk and at 390 px, and
standing still with reduced motion. Changed an invoice or its XML: `make validate` runs the official rules.

Language of code, docs and commits: English. Commits: Conventional Commits, small and on one topic.
