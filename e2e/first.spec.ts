import { expect, test } from "@playwright/test";

test("the first day: from nothing to an invoice of one's own", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Hallo Mia. Zeig mir eine alte Rechnung von euch.");
  await page.getByRole("button", { name: "Ich habe keine und trage es selbst ein" }).click();
  for (const [name, value] of [["Name der Firma", "Nord Tischlerei"], ["Straße", "Kai 1"], ["PLZ", "20457"], ["Ort", "Hamburg"], ["Steuernummer", "22/123/45678"], ["IBAN, auf die Kunden zahlen", "DE02120300000000202051"]]) {
    await page.getByLabel(name!, { exact: true }).fill(value!);
    await page.keyboard.press("Tab");
  }
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Fertig, Mia. Ihr könnt loslegen.");
  await page.getByRole("button", { name: "Erste Rechnung schreiben" }).click();
  await expect(page).toHaveURL(/\/income\/\d+$/);
  await expect(page.locator("article, .p").getByText("Nord Tischlerei").first()).toBeVisible();
});
