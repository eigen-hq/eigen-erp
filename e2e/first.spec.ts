import { expect, test } from "./hands.ts";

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
  const customers = async () => {
    await paste("Kundennummer;Firma;Ort;E-Mail", "10021;Hotel Lange GmbH;Köln;post@lange.example", "10022;Café Krume;Bonn;lena@krume.example");
    await expect(h1).toHaveText("Ich habe 2 Kunden gefunden.");
    await page.getByRole("button", { name: "2 Kunden übernehmen" }).click();
    await expect(h1).toHaveText("2 Kunden sind jetzt hier.");
  };
  await customers();
  await page.locator("[aria-live=polite]").getByRole("button", { name: "Rückgängig" }).click();
  await expect(h1).toHaveText("Zurückgenommen, es ist nichts übernommen.");
  await customers();

  await paste("Rechnungsnummer;Auftrag von;Datum;Betrag;Offen", `RE-${year}-0017;Hotel Lange;02.01.${year};4.760,00;2.380,00`, `RE-${year}-0018;Café Krume;03.01.${year};1.190,00;1.190,00`, `RE-${year}-0019;Café Krume;04.01.${year};50,00;0,00`);
  await expect(h1).toHaveText("Eine Spalte erkenne ich nicht.");
  await page.getByRole("button", { name: "Auftrag von" }).click();
  await expect(h1).toHaveText("Ich habe 2 offene Rechnungen gefunden.");
  await expect(h1).toBeFocused();
  const next = page.getByRole("heading", { name: /^Eure nächste Rechnung bekommt die Nummer/ });
  await expect(next).toHaveText(`Eure nächste Rechnung bekommt die Nummer RE-${year}-0020`);
  await page.getByLabel(`RE-${year}-0018 übernehmen`).uncheck();
  await page.getByLabel("Nummer der letzten Rechnung im alten Programm").fill(`RE-${year}-0031`);
  await page.keyboard.press("Tab");
  await expect(next).toHaveText(`Eure nächste Rechnung bekommt die Nummer RE-${year}-0032`);
  await page.getByRole("button", { name: "Eine offene Rechnung übernehmen" }).click();
  await expect(h1).toHaveText("1 offene Rechnung ist jetzt hier.");
  await page.getByRole("link", { name: "Zu den Rechnungen" }).click();
  await page.getByRole("link", { name: /Hotel Lange GmbH/ }).last().click();
  await expect(page.getByText("Diese Rechnung kommt aus eurem früheren Programm.")).toBeVisible();
  await expect(page.getByText("Über 4.760,00 €, davon 2.380,00 € schon vorher bezahlt")).toBeVisible();
  await page.getByRole("button", { name: "Mehr" }).click();
  await page.getByRole("menuitem", { name: "Hier wieder wegnehmen" }).click();
  await expect(page).toHaveURL(/\/income$/);
});

// After the two above: sending an invoice settles how the numbers go on.
test("work of last month nobody was billed for: today says so, and one press lays the invoice out", async ({ page }) => {
  const ask = async (op: string, data: object) => (await page.request.post("/api/" + op, { data })).json();
  const { project } = await ask("saveProject", { change: { name: "Umbau", rate: 78, customer: { name: "Praxis Winter", street: "Markt 2", zip: "50667", city: "Köln", email: "praxis@winter.example" } } });
  const now = new Date(), day = new Date(Date.UTC(now.getFullYear(), now.getMonth(), 0)).toISOString().slice(0, 10);
  await ask("bookTime", { project: project.id, day, minutes: 840 });
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Für 1.092 € Arbeit fehlt noch die Rechnung." })).toBeVisible();
  await page.getByRole("button", { name: "Rechnung vorbereiten" }).click();
  await expect(page.getByRole("heading", { name: "Rechnung an Praxis Winter über 1.299,48 €" })).toBeVisible();
  await page.getByRole("button", { name: "Senden", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Der Tisch ist leer." })).toBeVisible();
});
