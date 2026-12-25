# Building blocks and their licenses

Only free and open source software that may run for paying customers inside an AGPL program. Checked for
the pinned version. Update the row with every new or bumped block.

| Block | Version | License | What for |
|---|---|---|---|
| [speedata/einvoice](https://github.com/speedata/einvoice) | 0.1.3 | BSD-3-Clause | Read, write and check EN 16931 invoices |
| [boxesandglue](https://github.com/boxesandglue/boxesandglue) | 0.2.117 | BSD-3-Clause | Typeset the PDF (PDF/A-3b, PDF/UA-1) |
| [htmlbag](https://github.com/boxesandglue/htmlbag) | 0.0.118 | BSD-3-Clause | HTML and CSS onto its pages |
| [go-pdfium](https://github.com/klippa-app/go-pdfium) | 1.22.0 | MIT; PDFium itself BSD-3-Clause and Apache-2.0 | Read PDFs that come in |
| [wazero](https://github.com/tetratelabs/wazero) | 1.12.0 | Apache-2.0 | The sandbox PDFium runs in |
| [shopspring/decimal](https://github.com/shopspring/decimal) | 1.6.0 | MIT | Decimals of the e-invoice library |
| [speedata/barcode](https://github.com/speedata/barcode) | 1.1.1 | MIT | The code for the banking app on a customer's page |
| [go-fints](https://github.com/BergerAPI/go-fints) | 503f38cc3a8e | MIT (`internal/fints/LICENSE`) | How to talk to a bank; `internal/fints` is written after it, for reading only |
| [x/image](https://golang.org/x/image) | 0.49.0 | BSD-3-Clause | Shrink photos of bills |
| [Figtree](https://github.com/erikdkennedy/figtree) | variable | OFL-1.1 (`internal/paper/font/OFL.txt`) | The typeface of the letters |

What the kit brings along:

| Block | Version | License | What for |
|---|---|---|---|
| [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) | 1.64.0 | BSD-3-Clause; SQLite itself is public domain | The database |
| [go-oidc](https://github.com/coreos/go-oidc), [x/oauth2](https://golang.org/x/oauth2) | 3.22.0, 0.38.0 | Apache-2.0, BSD-3-Clause | Sign-in |
| [x/text](https://golang.org/x/text) | 0.45.0 | BSD-3-Clause | The letters of lists from other programs and of the file for ELSTER |
| [xlsxreader](https://github.com/thedatashed/xlsxreader) | 1.2.8 | MIT | Read Excel files |
| [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk), [jsonschema-go](https://github.com/google/jsonschema-go) | 1.9.1, 0.4.4 | MIT | The tools for assistants |
| [go-imap](https://github.com/emersion/go-imap), go-smtp, go-message, go-sasl | 2.0.0-beta.10, 0.26.0, 0.18.2, 2024-10-20 | MIT | Mail |
| [golang-ical](https://github.com/arran4/golang-ical) | 0.4.0 | Apache-2.0 | Invitations in mails |
| [rrule-go](https://github.com/teambition/rrule-go) | 1.8.2 | MIT | Events that come again |
| [Svelte](https://github.com/sveltejs/svelte) | 5.59.1 | MIT | The page |
| [eigen-ui](https://github.com/eigen-hq/eigen-ui) | 0.3.1 | Apache-2.0; its typefaces OFL-1.1, its brand icons CC0-1.0 | Look and building blocks |

Only for building and testing, not in the image: Vite and its Svelte plugin (MIT), svelte-check (MIT), TypeScript
(Apache-2.0), openapi-typescript (MIT), Lightning CSS (MPL-2.0), Playwright (Apache-2.0), axe-core (MPL-2.0), Mustang 2.27.0
(Apache-2.0).

The program is linked from about fifty Go modules. All of them are MIT, BSD, Apache-2.0 or CC0; the image
carries each license in `/notices`.

`internal/audit/gdpdu.dtd` is written by us. The original of the "Beschreibungsstandard für die Datenträgerüberlassung"
is under copyright and may not be passed on without the publisher's permission, so it is not in this repo.

The column names in `internal/datev/*.txt` are those of DATEV's published EXTF format.

No block calls home. Nothing leaves the cell but what a person sends. Where somebody connects their bank account, the
program asks that bank for its movements once a day.
