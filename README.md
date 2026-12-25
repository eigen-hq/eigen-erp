# Eigen ERP

The office work of a small company, done. It writes quotes and invoices, reads the bills that come in,
matches the bank account, reminds customers who pay late and hands each finished month to the tax
advisor. You look over what it prepared, change a word and say yes.

![Today: how the money stands, and what needs a yes](docs/today.webp)

The name is a working title. In the code it is only `erp`.

## What it does

- **Writes invoices from a sentence.** "Bill Weber for 12 hours of assembly" becomes a draft with the
  right address, tax and due day. It goes out as a PDF that is an e-invoice at the same time (ZUGFeRD), or as an
  XRechnung for public customers.
- **Reads what comes in.** A photo, a PDF, an e-invoice, a whole pile, or an address such as
  invoices@ that suppliers write to. It checks sums and tax, finds twins, and stops a bill that suddenly
  asks for money on another account.
- **Knows who paid.** It reads the bank's statement, matches each payment and says for the odd one what
  it thinks and why. What is due gets paid with one yes: a file for the bank or a code for its app.
- **Looks ahead.** What the account will hold over the next weeks, from what is open, what repeats and how late
  each customer usually pays. It finds what goes out again and again and says what became dearer.
- **Knows the customers.** Type a name: whom the CRM knows comes with address and VAT ID.
- **Bills the work.** Hours come from the app people book them in, per project, and turn into the
  invoice at the end of the month.
- **Takes over what you have.** Customers, prices and invoices that are not paid yet, from the list your old
  program gives out or from a table of your own.
- **Closes the month.** It says what is missing, asks for that, and sends the tax advisor bookings for
  DATEV with every paper. Without a tax advisor it works out the VAT return and writes the file for ELSTER.

Numbers are computed by rules with tests, never written by the model. An invoice that went out
never changes; it is cancelled with a second paper. What stays in the house can be taken back; what goes out waits for a yes.

What a person can do on a page, their own assistant can do over MCP, and an app over HTTP
(`POST /api/<operation>`, described at `/api/openapi.json`): there is one list of operations behind all three.

It is made for companies in Germany: German tax, German formats, pages in German and English. It
does not do stock or production, payroll, or the tax return for the year.

## Try it

```
docker run --rm -p 8080:8080 ghcr.io/eigen-hq/eigen-erp demo
```

Then open http://localhost:8080: a made-up joinery with a few months behind it. It answers by simple
rules and sends nothing. `demo -empty` shows the first day instead. With a model of your own it really
thinks:

```
docker run --rm -p 8080:8080 -e MODEL_URL=https://…/v1 -e MODEL_KEY=… -e MODEL_DEFAULT=… \
  ghcr.io/eigen-hq/eigen-erp demo
```

## Run it

It is made for a cell of [eigen-platform](https://github.com/eigen-hq/eigen-platform), which brings
sign-in, people, the model, mail, backups and updates; [`cell.yaml`](cell.yaml) says how. Nothing of
that is built in here a second time. Anywhere else it needs an OpenID Connect provider and a model with an
OpenAI-compatible address; the variables are the ones in `cell.yaml`.

One program with the page inside, one SQLite file and the papers in `/data`.

## Work on it

```
make setup     # once
make demo      # http://localhost:8080, the made-up joinery
make dev       # the same, the page rebuilt as you type: http://localhost:5230
make check     # everything but the browser
make e2e       # the ways people take, in a browser
make validate  # the official rules on every kind of invoice we write
```

| Folder | What is in it |
|---|---|
| `internal/books` | The office: operations, what it does by itself, the example |
| `internal/…` | One rule each, without a database: tax, documents, e-invoices, letters, bank files, matching, reminders, DATEV |
| `web` | Its pages, in Svelte 5 with the building blocks of [eigen-ui](https://github.com/eigen-hq/eigen-ui) |
| `kit` | What every app of this kind needs: sign-in, operations, history with undo, jobs, mail, the model, the frame of the page. A copy from [eigen-crm](https://github.com/eigen-hq/eigen-crm); it changes only there |

[`docs/concept.md`](docs/concept.md) says who it is for and why it works the way it does.

To release, raise `version` in `package.json` and `cell.yaml` and merge to `main`: the workflow puts
out the image for amd64 and arm64.

## License

[AGPL-3.0](LICENSE). The licenses of everything inside the image are in its `/notices`, and
[`docs/licenses.md`](docs/licenses.md) lists them.
