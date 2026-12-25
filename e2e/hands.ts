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
