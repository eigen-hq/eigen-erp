// Every page as people meet it: at a desk and on a phone, in both tones, by keyboard, with a screen
// reader, with larger letters (WCAG 2.2 AA).
import { audit } from "@cell/ui/a11y";
import { expect, test, type Page } from "./hands.ts";

const pages = ["/", "/income", "/income/17", "/income/new", "/regular", "/customers", "/people/5", "/expenses", "/expenses/18", "/running", "/suppliers", "/projects", "/projects/1", "/account", "/months", "/months/before", "/months/2027-advance", "/years/now", "/bring",
  "/settings", "/settings/terms", "/settings/prices", "/settings/reminders", "/settings/customers", "/settings/tax", "/settings/alone", "/settings/people", "/settings/look"];
// Who does not keep the books has their own receipts, and is told so on every other page.
const mine = ["/", "/expenses/meal", "/expenses/typed", "/expenses/trip", "/settings", "/income", "/expenses/2"];
// Who may only look has the same pages as the office, without a pen.
const reads = ["/", "/income", "/income/17", "/income/18", "/regular", "/people/5", "/expenses", "/expenses/18", "/projects/1", "/account", "/months/before", "/years/now", "/settings"];
// A customer's pages have no account, and a policy that refuses even the style the audit adds.
const theirs = ["/p/18", "/p/18?do=yes", "/p/14"];

const ask = async (page: Page, op: string, data: object = {}) => (await page.request.post("/api/" + op, { data })).json();
/** The address as it is today: the example's days move with the calendar, and a customer's link is only in their mail. */
async function where(page: Page, at: string) {
  if (at.startsWith("/p/")) return at.replace(/^[^?]+/, new URL((await ask(page, "getDocument", { id: Number(at.match(/\d+/)) })).link.url).pathname);
  if (at === "/income/new") return "/income/" + (await ask(page, "listDocuments", { state: "draft" })).papers[0].id;
  if (/^\/expenses\/[a-z]/.test(at)) return "/expenses/" + (await ask(page, "listMine")).receipts.find((r: { state: string; noReceipt?: boolean; trip?: object }) => ({ meal: r.state === "ask", typed: r.noReceipt, trip: r.trip })[at.slice(10)]).id;
  if (at === "/months/before") return "/months/" + (await ask(page, "listMonths")).months[1].month;
  return at.replace("now", String(new Date().getFullYear()));
}

for (const phone of [false, true])
  for (const [who, list] of [["office", pages], ["staff", mine], ["advisor", reads], ["customer", theirs]] as const)
    test.describe(phone ? `${who}, phone` : `${who}, desk`, () => {
      test.use({ bypassCSP: who === "customer", ...(phone ? { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true } : {}) });
      for (const at of list)
        test(`${at} holds together`, async ({ page }) => {
          const wrong: string[] = [];
          if (who === "staff" || who === "advisor") await page.request.post(`/auth/as/${who === "staff" ? "jonas" : "kern"}`);
          page.on("pageerror", (e) => wrong.push(e.message));
          page.on("response", (r) => r.status() >= 400 && wrong.push(`${r.status()} ${r.url()}`));
          expect([...(await audit(page, { name: at, path: await where(page, at) }, { phone, lang: "de" })), ...wrong]).toEqual([]);
        });
    });
