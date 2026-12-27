import { defineConfig } from "@playwright/test";

// The built program with its example company, one to look at, one for the tests
// that change things and an empty one for the first day. PORT0 moves them, ERP names another program.
const port = Number(process.env.PORT0 ?? 8090);
const houses = [["work", ""], ["look", ""], ["first", "-empty"]] as const;
// Whoever names projects gets only their programs: each takes seconds to live through its example.
const asked = process.argv.filter((a) => houses.some(([name]) => a === name));
export default defineConfig({
  testDir: "e2e",
  workers: process.env.CI ? 4 : 3,
  reporter: "list",
  timeout: 30_000,
  // CHROMIUM names a browser that is there already, instead of Playwright's own.
  use: { launchOptions: { executablePath: process.env.CHROMIUM || undefined }, baseURL: `http://localhost:${port}`, locale: "de-DE", timezoneId: "Europe/Berlin", viewport: { width: 1440, height: 900 }, contextOptions: { reducedMotion: "reduce" } },
  projects: [
    { name: "work", testMatch: "work.spec.ts" },
    { name: "look", testMatch: "look.spec.ts", fullyParallel: true, use: { baseURL: `http://localhost:${port + 1}` } },
    { name: "first", testMatch: "first.spec.ts", use: { baseURL: `http://localhost:${port + 2}` } },
  ],
  // `npm run e2e` builds the program first, and its PDF reader as the image does: the first paper would wait five seconds for it.
  webServer: houses.map(([name, flag], i) => ({ name, command: `${process.env.ERP ?? "node_modules/.cache/erp"} demo ${flag} -port ${port + i}`, url: `http://localhost:${port + i}/healthz`, reuseExistingServer: false, timeout: 90_000 })).filter((s) => !asked.length || asked.includes(s.name)),
});
