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

test("coming over from another program: who owes what comes from a list", async ({ page }) => {
  const year = new Date().getFullYear(), h1 = page.getByRole("heading", { level: 1 });
  const paste = async (...rows: string[]) => {
    await page.getByLabel("Oder Zeilen aus einer Tabelle kopieren und hier einfügen").fill(rows.join("\n"));
    await page.getByRole("button", { name: "Diese Zeilen lesen" }).click();
  };
  await page.goto("/bring");
  await paste("Kundennummer;Firma;Ort;E-Mail", "10021;Hotel Lange GmbH;Köln;post@lange.example", "10022;Café Krume;Bonn;lena@krume.example");
  await expect(h1).toHaveText("Ich habe 2 Kunden gefunden.");
  await page.getByRole("button", { name: "2 Kunden übernehmen" }).click();
  await expect(h1).toHaveText("2 Kunden sind jetzt hier.");

  await paste("Rechnungsnummer;Kunde;Datum;Betrag;Offen", `RE-${year}-0017;Hotel Lange;02.01.${year};4.760,00;2.380,00`, `RE-${year}-0018;Café Krume;03.01.${year};1.190,00;1.190,00`, `RE-${year}-0019;Café Krume;04.01.${year};50,00;0,00`);
  await expect(h1).toHaveText("Ich habe 2 offene Rechnungen gefunden.");
  await expect(page.getByText(`Eure nächste Rechnung bekommt dann die Nummer RE-${year}-0020.`)).toBeVisible();
  await page.getByLabel(`RE-${year}-0018 übernehmen`).uncheck();
  await page.getByRole("button", { name: "1 offene Rechnung übernehmen" }).click();
  await expect(h1).toHaveText("1 offene Rechnung ist jetzt hier.");
  await page.getByRole("link", { name: "Zu den Rechnungen" }).click();
  await page.getByRole("link", { name: /Hotel Lange GmbH/ }).last().click();
  await expect(page.getByText("Diese Rechnung kommt aus eurem früheren Programm.")).toBeVisible();
  await expect(page.getByText("Über 4.760,00 €, davon 2.380,00 € schon vorher bezahlt")).toBeVisible();
  await page.getByRole("button", { name: "Mehr" }).click();
  await page.getByRole("menuitem", { name: "Hier wieder wegnehmen" }).click();
  await expect(page).toHaveURL(/\/income$/);
});
