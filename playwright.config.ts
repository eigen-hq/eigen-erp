import { defineConfig } from "@playwright/test";

// The built program with its example company, one to look at, one for the tests
// that change things and an empty one for the first day. PORT0 moves them, ERP names another program.
const port = Number(process.env.PORT0 ?? 8090);
export default defineConfig({
  testDir: "e2e",
  workers: 3,
  reporter: "list",
  timeout: 30_000,
  // CHROMIUM names a browser that is there already, instead of Playwright's own.
  use: { launchOptions: { executablePath: process.env.CHROMIUM || undefined }, baseURL: `http://localhost:${port}`, locale: "de-DE", timezoneId: "Europe/Berlin", viewport: { width: 1440, height: 900 }, contextOptions: { reducedMotion: "reduce" } },
  projects: [
    { name: "work", testMatch: "work.spec.ts" },
    { name: "look", testMatch: "look.spec.ts", fullyParallel: true, use: { baseURL: `http://localhost:${port + 1}` } },
    { name: "first", testMatch: "first.spec.ts", use: { baseURL: `http://localhost:${port + 2}` } },
  ],
  // `npm run e2e` builds the program first.
  webServer: ["", "", "-empty"].map((flag, i) => ({ command: `${process.env.ERP ?? "node_modules/.cache/erp"} demo ${flag} -port ${port + i}`, url: `http://localhost:${port + i}/healthz`, reuseExistingServer: false, timeout: 90_000 })),
});
