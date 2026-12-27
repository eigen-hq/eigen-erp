// With KEYS=1 every click of a test goes by Tab, arrows and a press, and fails where that leads nowhere.
import { byKeys } from "@cell/ui/a11y";
import { expect, test as base, type Page } from "@playwright/test";
export { expect, type Page };
export const test = base.extend<{ hands: void }>({
  hands: [
    async ({ browser }, use) => {
      if (process.env.KEYS) await byKeys(browser);
      await use();
    },
    { auto: true },
  ],
});

// day is today at the company, so many days on, as 2026-12-27. The clock of a computer in between two days says another one.
export const day = (n = 0) => new Date(Date.parse(new Date().toLocaleDateString("sv", { timeZone: "Europe/Berlin" })) + n * 864e5).toISOString().slice(0, 10);
