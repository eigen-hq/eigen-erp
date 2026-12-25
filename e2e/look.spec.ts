import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

// In parts, so that each stays far from the time a test has, also on a slow machine.
const parts = [
  ["/", "/income", "/income/17", "/income/new", "/p/18", "/p/18?do=yes", "/p/14", "/regular", "/customers"],
  ["/people/5", "/expenses", "/expenses/18", "/suppliers", "/projects", "/projects/1", "/account", "/months", "/months/2026-11"],
  ["/years/2026", "/settings", "/settings/terms", "/settings/prices", "/settings/reminders", "/settings/customers", "/settings/tax", "/settings/alone", "/settings/look"],
];

for (const tone of ["dark", "light"] as const)
  for (const width of [1440, 390]) for (const pages of parts)
    test(`every page from ${pages[0]} on holds together, ${tone}, ${width} px`, async ({ browser, baseURL }) => {
      const context = await browser.newContext({ baseURL, viewport: { width, height: 844 }, colorScheme: tone, locale: tone === "dark" ? "de-DE" : "en-GB", reducedMotion: "reduce" });
      const page = await context.newPage();
      const wrong: string[] = [];
      page.on("pageerror", (e) => wrong.push(e.message));
      page.on("response", (r) => r.status() >= 400 && wrong.push(`${r.status()} ${r.url()}`));
      await page.addInitScript((mode) => localStorage.setItem("cell.look", JSON.stringify({ knobs: null, mode })), tone);
      const month = await (await page.request.post("/api/listMonths", { data: {} })).json();
      const drafts = await (await page.request.post("/api/listDocuments", { data: { state: "draft" } })).json();
      // A customer's page of a paper is behind the link that only its mail has.
      const link = async (at: string) => new URL((await (await page.request.post("/api/getDocument", { data: { id: Number(at.match(/\d+/)) } })).json()).link.url).pathname;
      for (const at of pages) {
        const path = at.startsWith("/p/") ? at.replace(/^[^?]+/, await link(at)) : at.replace("2026-11", month.months[1].month).replace("/years/2026", "/years/" + month.months[0].month.slice(0, 4)).replace("new", String(drafts.papers[0].id));
        await page.goto(path);
        await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
        await expect(page.locator("main .wait")).toHaveCount(0);
        expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), `${path} is wider than the screen`).toBeLessThanOrEqual(0);
        const found = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
        for (const v of found.violations) wrong.push(`${path} ${v.id}: ${v.nodes.map((n) => `${n.target} ${n.any[0]?.message ?? ""}`).slice(0, 3).join(" | ")}`);
      }
      expect(wrong).toEqual([]);
      await context.close();
    });
