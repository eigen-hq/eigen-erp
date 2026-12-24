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
| [Figtree](https://github.com/erikdkennedy/figtree) | variable | OFL-1.1 (`internal/paper/font/OFL.txt`) | The typeface of the letters |

The column names in `internal/datev/*.txt` are those of DATEV's published EXTF format.

No block calls home. Nothing leaves the cell but what a person sends.
