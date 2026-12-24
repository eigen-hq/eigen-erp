# scan

Reads a PDF: text, files inside it, pictures of its pages. 0.1 s to start with a warm cache, about 55 MB, only while it reads.

- The program starts itself again as `<app> read-pdf`: `app.Main` has to answer `scan.Command` with `scan.Main(os.Stdin, os.Stdout)` before anything else.
- `PDF_CACHE` names the folder of the compiled reader. Fill it when the image is built: `RUN PDF_CACHE=/pdf-cache /app read-pdf </dev/null >/dev/null`, and copy the folder into the image. Without it the first PDF takes 4 seconds and 330 MB.

| Block | Version | License |
|---|---|---|
| github.com/klippa-app/go-pdfium | v1.22.0 | MIT (bundles PDFium, BSD-3-Clause and Apache-2.0) |
| github.com/tetratelabs/wazero | v1.12.0 | Apache-2.0 |
