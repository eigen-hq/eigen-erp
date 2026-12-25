// Draws the app's icons for home screens from its web/public/favicon.svg:
//   npm run icons        after the mark changed; the pictures are committed
// It uses the browser the tests run in. CHROMIUM names one that is there.
import { readFileSync, writeFileSync } from "node:fs";
import { chromium } from "@playwright/test";

const at = process.argv[2] ?? "web/public";
const svg = "data:image/svg+xml;base64," + readFileSync(`${at}/favicon.svg`).toString("base64");
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM || undefined });
const page = await browser.newPage();
/** full: to the edges, in the color of the mark's own ground, for phones that cut a shape of their own. */
const draw = (size, scale, full) =>
  page.evaluate(
    async ({ svg, size, scale, full }) => {
      const mark = new Image();
      mark.src = svg;
      await mark.decode();
      const c = Object.assign(document.createElement("canvas"), { width: size, height: size }), p = c.getContext("2d");
      if (full) {
        p.drawImage(mark, 0, 0, size, size);
        const [r, g, b] = p.getImageData(size / 2, size / 32, 1, 1).data;
        p.fillStyle = `rgb(${r} ${g} ${b})`;
        p.fillRect(0, 0, size, size);
      }
      const s = size * scale;
      p.drawImage(mark, (size - s) / 2, (size - s) / 2, s, s);
      return c.toDataURL("image/png").split(",")[1];
    },
    { svg, size, scale, full },
  );
for (const [name, ...how] of [["icon-192", 192, 1, false], ["icon-512", 512, 1, false], ["icon-mask", 512, 0.74, true], ["icon-apple", 180, 0.9, true]]) writeFileSync(`${at}/${name}.png`, Buffer.from(await draw(...how), "base64"));
await browser.close();
