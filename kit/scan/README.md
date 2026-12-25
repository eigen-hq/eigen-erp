# scan

Reads a PDF: text, files inside it, pictures of its pages. 0.1 s to start with a warm cache, only while it reads. About 55 MB for a paper, up to 170 MB for one scanned at 300 dpi.

- `Read` takes all of it for a model. `Sizes` and `Picture` are for looking: how large the pages are, and one page as a JPEG, without reading the others.
- At most two readers run at once, and one alone while the file is over 1 MB: a cell gives an app 384 MB.
- `ErrLocked`: it wants a password. `ErrBroken`: it is none, or damaged. `ErrNoPage`: it has fewer pages.

- The program starts itself again as `<app> read-pdf`: the `main` of the app has to answer `scan.Command` with `scan.Main(os.Stdin, os.Stdout)` before anything else.
- `PDF_CACHE` names the folder of the compiled reader. Fill it when the image is built: `RUN PDF_CACHE=/pdf-cache /app read-pdf </dev/null >/dev/null`, and copy the folder into the image. Without it the first PDF takes 4 seconds and 330 MB.

| Block | Version | License |
|---|---|---|
| github.com/klippa-app/go-pdfium | v1.22.0 | MIT (bundles PDFium, BSD-3-Clause and Apache-2.0) |
| github.com/tetratelabs/wazero | v1.12.0 | Apache-2.0 |
