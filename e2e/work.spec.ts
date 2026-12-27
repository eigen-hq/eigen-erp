import { readFileSync } from "node:fs";
import { day, expect, type Page, test } from "./hands.ts";
import { finds } from "../web/src/find.ts";
import { heard } from "../web/src/said.ts";

// One example company, worked through in order, as a person would.
test.describe.configure({ mode: "serial" });
// In the first days of a month the last one still has gaps: what moved on the account a few days ago is not clear yet.
const date = Number(day().slice(8)), month = day().slice(0, 7), last = day(-date).slice(0, 7), early = date < 5;
const undo = (page: Page) => page.locator("[aria-live=polite]").getByRole("button", { name: "Rückgängig" });
const pile = (page: Page) => page.getByRole("navigation", { name: "Der Stapel" }).getByRole("button", { name: /alle zeigen/ });
/** Whether a card lies on the pile, on top or beneath. */
const lies = async (page: Page, title: RegExp, there: boolean) => {
  await pile(page).click();
  await expect(page.getByRole("menuitem", { name: title })).toHaveCount(there ? 1 : 0);
  await page.keyboard.press("Escape");
};
/** Lays the card on top whose title fits. */
const card = async (page: Page, title: RegExp) => {
  await page.goto("/");
  await pile(page).click();
  await page.getByRole("menuitem", { name: title }).click();
  await expect(page.getByRole("region", { name: "Braucht dein Ja" }).getByRole("heading", { name: title })).toBeVisible();
};

test("the pages search as the server does: any order, any case, with or without accents, and by the sum", async ({ page }) => {
  for (const x of JSON.parse(readFileSync("internal/books/testdata/finds.json", "utf8"))) expect(finds(x.search, x.sum ?? 0, ...x.texts), JSON.stringify(x)).toBe(x.found);
  await page.goto("/account");
  for (const [search, name] of [["388,18 BESCHLAEGE", "Beschläge Nord GmbH"], ["1.450", "Rheinauer Grundstücks GbR"]]) {
    await page.getByRole("searchbox").fill(search!);
    await expect(page.locator("details .mv").filter({ hasNotText: name! })).toHaveCount(0);
    await expect(page.locator("details .mv").first()).toContainText(name!);
  }
  // The line finds everything, whatever list it is on, and opens it.
  const line = page.getByRole("textbox", { name: "Frag, erzähl oder such etwas" });
  await line.fill("Beleg Beschlaege");
  await page.getByRole("option", { name: /Beschläge Nord GmbH/ }).first().click();
  await expect(page).toHaveURL(/\/expenses\/\d+$/);
  await line.fill("Vertrag Holzböden");
  await page.getByRole("option", { name: /Pflege der Holzböden/ }).click();
  await expect(page.getByRole("dialog", { name: "Pflege der Holzböden" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page).toHaveURL(/\/regular$/);
});

test("a bill that asks for money on another account waits, and a yes can be taken back", async ({ page }) => {
  await card(page, /^Neues Konto für Holzhandel Krüger/);
  await expect(page.getByText("So arbeiten auch Betrüger")).toBeVisible();
  await page.getByRole("button", { name: "Konto stimmt" }).click();
  await expect(page.getByRole("heading", { name: /^Neues Konto für Holzhandel Krüger/ })).toHaveCount(0);
  await lies(page, /^Neues Konto für Holzhandel Krüger/, false);
  await undo(page).click();
  await lies(page, /^Neues Konto für Holzhandel Krüger/, true);
});

test("bills get paid: one yes, then a file for the bank or a code for the phone", async ({ page }) => {
  await card(page, /Rechnungen bezahlen/);
  // The pile hears that it is done before the press gets its answer. What comes next is still this one's.
  await page.route("**/api/acceptProposal", async (r) => {
    const answer = await r.fetch();
    await new Promise((done) => setTimeout(done, 500));
    await r.fulfill({ response: answer });
  });
  await page.getByRole("button", { name: "Vorbereiten" }).click();
  await expect(page).toHaveURL(/\/expenses/);
  await expect(page.getByRole("link", { name: "Datei laden" })).toBeVisible();
  await page.getByRole("button", { name: "Codes zeigen" }).click();
  await expect(page.getByRole("img", { name: /^Code für/ })).toBeVisible();
  await page.getByRole("button", { name: "Ist abgeschickt" }).click();
  await expect(page.getByRole("link", { name: "Datei laden" })).toHaveCount(0);
  await undo(page).last().click();
  await expect(page.getByRole("link", { name: "Datei laden" })).toBeVisible();
});

test("a supplier has a new account: what was prepared stops, and one answer says where the money goes", async ({ page }) => {
  const ask = async (op: string, data: object) => (await page.request.post(`/api/${op}`, { data })).json();
  const { payables } = await ask("listPayables", {});
  await ask("changeAccount", { id: payables.find((p: { name: string }) => p.name === "Werkzeug Maier KG").partner, iban: "NL91ABNA0417164300" });
  await page.goto("/expenses");
  await expect(page.getByText("Die Überweisung an Werkzeug Maier KG über 649,00 € gilt nicht mehr.")).toBeVisible();
  await expect(page.getByRole("link", { name: "Datei laden" })).toHaveCount(0);
  await card(page, /^Auf welches Konto soll das Geld für Werkzeug Maier/);
  await expect(page.getByRole("radio", { name: /NL91 ABNA/ })).toBeChecked();
  await expect(page.getByRole("radio", { name: /Auf der Rechnung DE75/ })).toBeVisible();
  await page.getByRole("button", { name: "Dorthin zahlen" }).click();
  await card(page, /^Werkzeug Maier KG bezahlen/);
  await page.getByRole("button", { name: "Vorbereiten" }).click();
  await expect(page).toHaveURL(/\/expenses/);
  await page.getByRole("button", { name: /^Codes? zeigen/ }).first().click();
  await expect(page.getByText("NL91 ABNA 0417 1643 00")).toBeVisible();
});

test("money that nearly fits is matched with one yes", async ({ page }) => {
  await page.goto("/account");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Bei 2 Zahlungen brauche ich dich.");
  await page.getByRole("button", { name: "Ja, stimmt" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Bei einer Zahlung brauche ich dich.");
});

test("an e-invoice without a picture reads like a paper", async ({ page }) => {
  await page.goto("/");
  const xml = `<?xml version="1.0" encoding="UTF-8"?><Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2" xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"><cbc:CustomizationID>urn:cen.eu:en16931:2017</cbc:CustomizationID><cbc:ID>L-77</cbc:ID><cbc:IssueDate>${month}-01</cbc:IssueDate><cbc:DueDate>${day(19)}</cbc:DueDate><cbc:InvoiceTypeCode>380</cbc:InvoiceTypeCode><cbc:DocumentCurrencyCode>EUR</cbc:DocumentCurrencyCode><cac:AccountingSupplierParty><cac:Party><cac:PostalAddress><cbc:StreetName>Am Hafen 2</cbc:StreetName><cbc:CityName>Bremen</cbc:CityName><cbc:PostalZone>28195</cbc:PostalZone><cac:Country><cbc:IdentificationCode>DE</cbc:IdentificationCode></cac:Country></cac:PostalAddress><cac:PartyLegalEntity><cbc:RegistrationName>Lichtwerk Bremen GmbH</cbc:RegistrationName></cac:PartyLegalEntity></cac:Party></cac:AccountingSupplierParty><cac:AccountingCustomerParty><cac:Party><cac:PartyLegalEntity><cbc:RegistrationName>Tischlerei Sommer GmbH</cbc:RegistrationName></cac:PartyLegalEntity></cac:Party></cac:AccountingCustomerParty><cac:PaymentMeans><cbc:PaymentMeansCode>58</cbc:PaymentMeansCode><cac:PayeeFinancialAccount><cbc:ID>DE02120300000000202051</cbc:ID></cac:PayeeFinancialAccount></cac:PaymentMeans><cac:TaxTotal><cbc:TaxAmount currencyID="EUR">19.00</cbc:TaxAmount><cac:TaxSubtotal><cbc:TaxableAmount currencyID="EUR">100.00</cbc:TaxableAmount><cbc:TaxAmount currencyID="EUR">19.00</cbc:TaxAmount><cac:TaxCategory><cbc:ID>S</cbc:ID><cbc:Percent>19</cbc:Percent><cac:TaxScheme><cbc:ID>VAT</cbc:ID></cac:TaxScheme></cac:TaxCategory></cac:TaxSubtotal></cac:TaxTotal><cac:LegalMonetaryTotal><cbc:LineExtensionAmount currencyID="EUR">100.00</cbc:LineExtensionAmount><cbc:TaxExclusiveAmount currencyID="EUR">100.00</cbc:TaxExclusiveAmount><cbc:TaxInclusiveAmount currencyID="EUR">119.00</cbc:TaxInclusiveAmount><cbc:PayableAmount currencyID="EUR">119.00</cbc:PayableAmount></cac:LegalMonetaryTotal><cac:InvoiceLine><cbc:ID>1</cbc:ID><cbc:InvoicedQuantity unitCode="C62">2</cbc:InvoicedQuantity><cbc:LineExtensionAmount currencyID="EUR">100.00</cbc:LineExtensionAmount><cac:Item><cbc:Name>Werkstattlampe</cbc:Name><cac:ClassifiedTaxCategory><cbc:ID>S</cbc:ID><cbc:Percent>19</cbc:Percent><cac:TaxScheme><cbc:ID>VAT</cbc:ID></cac:TaxScheme></cac:ClassifiedTaxCategory></cac:Item><cac:Price><cbc:PriceAmount currencyID="EUR">50.00</cbc:PriceAmount></cac:Price></cac:InvoiceLine></Invoice>`;
  const [files] = await Promise.all([page.waitForEvent("filechooser"), page.getByRole("button", { name: "Beleg abgeben" }).click()]);
  await files.setFiles({ name: "L-77.xml", mimeType: "application/xml", buffer: Buffer.from(xml) });
  await page.getByRole("button", { name: "Ansehen" }).click();
  await expect(page.locator(".told").getByText("Werkstattlampe")).toBeVisible();
  await expect(page.locator(".told").getByText("119,00 €")).toBeVisible();
});

/** An operation that takes its time, as in a train. */
const slow = (page: Page, op: string) =>
  page.route(`**/api/${op}`, async (r) => {
    await new Promise((done) => setTimeout(done, 400));
    await r.continue();
  });

test("a sentence becomes a draft, the draft becomes an invoice", async ({ page }) => {
  await page.goto("/");
  const line = page.locator("textarea").last();
  await line.fill("Schreib Weber eine Rechnung über 12 Stunden");
  await line.press("Enter");
  await expect(page.getByText("Der Entwurf für")).toBeVisible();
  await page.getByRole("paragraph").filter({ hasText: "Der Entwurf für" }).getByRole("link").click();
  await expect(page).toHaveURL(/\/income\/\d+$/);
  await page.getByLabel("Zeile 1: Menge").fill("10");
  await page.keyboard.press("Tab");
  await expect(page.locator("aside").getByText("809,20 €")).toBeVisible();
  const from = page.locator("input[type=date]").first();
  await from.fill(`${month}-01`);
  await page.keyboard.press("Tab");
  await page.getByRole("button", { name: "Ansehen und senden" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Senden" }).click();
  const number = page.getByText(/^Rechnung 20\d\d-\d+$/).first();
  await expect(number).toBeVisible();
  await expect(page.getByLabel("Zeile 1: Menge")).toHaveCount(0);

  // It was wrong, and it is out: the right one takes its place, and both papers go in one mail.
  const old = (await number.innerText()).replace("Rechnung ", "");
  await page.getByRole("button", { name: "Korrigieren" }).click();
  await expect(page.getByText(`Korrektur zu ${old}`)).toBeVisible();
  // Nothing is different yet: it says so, and stands where one changes it.
  await page.getByRole("button", { name: "Korrektur senden" }).click();
  await expect(page.getByRole("alert")).toContainText("noch dasselbe wie vorher");
  await expect(page.getByLabel("Zeile 1: Menge")).toBeFocused();
  await page.getByLabel("Zeile 1: Menge").fill("8");
  await page.keyboard.press("Tab");
  await expect(page.locator("aside").getByText("647,36 €")).toBeVisible();
  await expect(page.locator("aside").getByText("statt 809,20 €")).toBeVisible();
  await page.getByRole("button", { name: "Mail ansehen" }).click();
  await expect(page.getByRole("dialog").getByText(`Storno zu ${old}.pdf`)).toBeVisible();
  await page.getByRole("button", { name: "Noch nicht" }).click();
  // Ten times as much is a slip of the finger more often than a correction.
  await page.getByLabel("Zeile 1: Menge").fill("80");
  await page.getByRole("button", { name: "Korrektur senden" }).click();
  await expect(page.getByRole("alert")).toContainText("Das sind jetzt 6.473,60 € statt 809,20 €.");
  // Changed once more and sent in the same move: what was typed last goes out, however slow the network is.
  await slow(page, "savePartner");
  await page.getByLabel("Zeile 1: Menge").fill("7");
  await page.getByLabel("Straße und Nummer").fill("Neuer Weg 9");
  await page.getByLabel("Bestellnummer des Kunden").fill("B-77");
  await page.keyboard.press("Control+Enter");
  await expect(page.getByText(/^Die Rechnung über 566,44 € ist unterwegs an /)).toBeVisible();
  await expect(page.getByText("Neuer Weg 9")).toBeVisible();
  await expect(page.getByText("B-77")).toBeVisible();
  await expect(page.getByRole("link", { name: /Storniert 809,20 €$/ })).toBeVisible();
});

test("a customer only the CRM knows gets an invoice, sent to someone it knows there", async ({ page }) => {
  // Answers take a moment: nothing that was typed meanwhile may go.
  await page.route("**/api/{getDocument,updateDocument}", (r) => new Promise((ok) => setTimeout(() => ok(r.continue()), 250)));
  await page.goto("/income");
  await page.getByRole("radio", { name: "Offen" }).click();
  const [list] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name: "Als Excel herunterladen" }).click()]);
  expect(list.suggestedFilename()).toMatch(/^Angebote und Rechnungen .*\.xlsx$/);
  await page.getByRole("button", { name: "Rechnung", exact: true }).click();
  await expect(page).toHaveURL(/\/income\/\d+$/);
  await page.getByRole("combobox", { name: "Kunde" }).fill("Hofgut");
  await page.getByRole("option", { name: /Hofgut Birkenau GmbH.*aus dem CRM/ }).click();
  await expect(page.getByLabel("Postleitzahl")).toHaveValue("50259");
  await page.getByLabel("Geleistet von").fill("2026-12-01");
  await page.getByRole("button", { name: "Zeile", exact: true }).click();
  await page.getByLabel("Zeile 1: Leistung").fill("Tresen aus Eiche");
  await page.getByLabel("Zeile 1: Preis").fill("1850");
  await page.keyboard.press("Tab");
  await page.getByRole("button", { name: "Ansehen und senden" }).click();
  await expect(page.getByLabel("An", { exact: true })).toHaveValue("rahn@hofgut-birkenau.example"); // the first one is taken
  await page.getByRole("button", { name: /Paul Birk/ }).click();
  await expect(page.getByLabel("An", { exact: true })).toHaveValue("birk@hofgut-birkenau.example");
  await page.getByRole("button", { name: "Senden", exact: true }).click();
  await expect(page.getByText("Ist unterwegs an birk@hofgut-birkenau.example.")).toBeVisible();
});

test("an invoice written by hand begins as the last one to them did, and only how much is left to say", async ({ page }) => {
  const post = async (op: string, data: object) => (await page.request.post("/api/" + op, { data })).json();
  const old = await post("createDocument", { customer: { name: "Grundstein Immobilien GmbH", street: "Lindenallee 12", zip: "50668", city: "Köln", email: "buero@grundstein.example" }, from: day(-36), lines: [{ title: "Türen einstellen", qty: 6, unit: "hour", price: 78 }] });
  await post("issueDocument", { id: old.id });
  await page.goto("/");
  await page.getByRole("button", { name: "Rechnung schreiben" }).click();
  // Whom it is for comes first, and the customers are there to be picked.
  await expect(page.getByRole("combobox", { name: "Kunde" })).toBeFocused();
  await expect(page.getByRole("option").first()).toBeVisible();
  await page.keyboard.type("Grundst");
  await page.getByRole("option", { name: /Grundstein Immobilien GmbH/ }).click();
  await expect(page.getByLabel("Zeile 1: Menge")).toBeFocused();
  await expect(page.getByLabel("Zeile 1: Leistung")).toHaveValue("Türen einstellen");
  await expect(page.getByLabel("Zeile 1: Preis")).toHaveValue("78,00");
  await expect(page.getByText(/^Leistung und Preis wie auf Rechnung /)).toBeVisible();
  await page.keyboard.type("12");
  await expect(page.getByText("Als Tag der Arbeit steht heute darauf.")).toBeVisible();
  await page.getByRole("button", { name: "Ansehen und senden" }).click();
  await expect(page.getByLabel("Text der Mail")).toHaveValue(/1\.113,84\s€/);
  await page.getByRole("button", { name: "Noch nicht" }).click();
  // One more line: what they had before is offered, and typed in full it brings its price too.
  await page.getByRole("button", { name: "Zeile", exact: true }).click();
  await expect(page.getByRole("option", { name: /Türen einstellen.*78,00\s€/ })).toBeVisible();
  await page.getByLabel("Zeile 2: Leistung").fill("Türen einstellen");
  await page.keyboard.press("Tab");
  await expect(page.getByLabel("Zeile 2: Preis")).toHaveValue("78,00");
});

test("hours on a project become an invoice", async ({ page }) => {
  await page.goto("/projects/3");
  await page.getByRole("button", { name: "Zeit eintragen" }).click();
  await page.getByLabel("Wie lange").fill("2,5");
  await page.getByRole("dialog").getByRole("button", { name: "Eintragen" }).click();
  await page.getByRole("button", { name: "Abrechnen" }).click();
  await page.getByRole("button", { name: "Rechnung schreiben" }).click();
  await expect(page).toHaveURL(/\/income\/\d+$/);
  await expect(page.getByRole("combobox", { name: "Kunde" })).toHaveValue("Hotel am Markt GmbH");
});

test("the month goes to the tax advisor with its files", async ({ page }) => {
  await card(page, / an Frau Kern schicken/);
  await page.getByRole("button", { name: "Übergeben" }).click();
  // The tax advisor has the papers now, so nothing offers to take that back.
  await expect(page.locator("[aria-live=polite]").getByText("Der Monat ist übergeben.")).toBeVisible();
  await expect(undo(page)).toHaveCount(0);
  // The last month has gaps and no card yet? It goes as well, what is missing follows.
  if (early) await expect(await page.request.post("/api/handOverMonth", { data: { month: last } })).toBeOK();
  await page.goto("/months");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Alles ist übergeben.", { timeout: 20_000 });
  // A bill for that month comes in afterwards: the tax advisor does not have it, and the page says so.
  const { id } = await (await page.request.post("/api/createExpense", { data: { supplier: { name: "Holzhandel Spät" }, number: "S-1", date: `${last}-15`, gross: 119, category: "goods", how: "cash" } })).json();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(/^Für \S+ \d{4} kam noch etwas nach\.$/, { timeout: 20_000 });
  await page.getByRole("link", { name: "Ansehen", exact: true }).click();
  await expect(page.getByRole("button", { name: "Nachreichen" })).toBeVisible();
  await expect(await page.request.post("/api/discardExpense", { data: { id } })).toBeOK();
});

test("without a tax advisor the VAT is there to be reported, with a file for ELSTER", async ({ page }) => {
  const firm = (email: string) => page.request.post("/api/updateCompany", { data: { change: { advisor: { email } } } });
  await firm("");
  await page.goto("/months");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(/^Die Umsatzsteuer für \S+ ist zu melden\.$/);
  await page.getByRole("link", { name: /ans Finanzamt/ }).click();
  // The month was handed over a moment ago, so the tax advisor has most likely reported it.
  await page.getByText("Doch selbst melden").click();
  const [file] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name: "Datei laden" }).click()]);
  expect(file.suggestedFilename()).toMatch(/^Umsatzsteuer \S+ \d{4}\.xml$/);
  await page.getByText("Die Zahlen im Einzelnen").click();
  await page.getByRole("button", { name: /^Umsätze zu 19 %/ }).click();
  await expect(page.getByRole("dialog")).toContainText("Hotel am Markt GmbH");
  await page.keyboard.press("Escape");
  // The same on the stack: the yes there says that a person has sent it. With gaps it comes there only shortly before it is due.
  if (early) await expect(await page.request.post("/api/fileVat", { data: { period: last } })).toBeOK();
  else {
    await card(page, /^Umsatzsteuer für .+ melden/);
    await page.getByRole("button", { name: "Ist gemeldet" }).click();
    await expect(undo(page)).toBeVisible();
  }
  await page.goto("/months");
  await expect(page.getByRole("heading", { level: 1 })).not.toHaveText(/Umsatzsteuer/);
  await firm("kern@kanzlei-kern.example");
});

test("the year opens to what is behind it, and packs everything for the tax office", async ({ page }) => {
  await page.goto("/months");
  await page.locator(`main a[href="/years/${last.slice(0, 4)}"]`).first().click(); // in January the new one has next to nothing
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(/^\d{4} /);
  await page.getByRole("button", { name: /^Miete/ }).click();
  await expect(page.getByRole("dialog")).toContainText("Rheinauer Grundstücks GbR");
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: /^\d{4} zusammenstellen$/ }).click();
  const load = page.getByRole("link", { name: /^Herunterladen/ });
  await expect(load).toBeVisible({ timeout: 20_000 });
  const [file] = await Promise.all([page.waitForEvent("download"), load.click()]);
  expect(file.suggestedFilename()).toMatch(/^Finanzamt \d{4} .+\.zip$/);
  expect(await file.failure()).toBeNull();
});

test("a customer and a sum are an invoice, and one yes sends it", async ({ page }) => {
  await page.goto("/");
  const line = page.locator("textarea").last();
  await line.fill("Schreib Klee eine Rechnung über 480 Euro und schick sie");
  await line.press("Enter");
  // Nothing is asked back: what was assumed is on the card, and can be put right there.
  const c = page.getByRole("article", { name: /Klee/ }).filter({ hasText: "Das habe ich angenommen." });
  await expect(c).toHaveAccessibleName(/571,20/);
  await expect(c.getByLabel("Gemacht am")).toHaveValue(/^20\d\d-\d\d-\d\d$/);
  await c.getByRole("radio", { name: "ist drin" }).click();
  await expect(c.getByText("Zu zahlen sind 480,00 €.")).toBeVisible();
  await card(page, /^Rechnung an Buchhandlung Klee/); // whoever comes back later finds the choice as they left it, and the way back
  await expect(c.getByRole("radio", { name: "ist drin" })).toBeChecked();
  await c.getByRole("radio", { name: "kommt dazu" }).click();
  await expect(c.getByText("Zu zahlen sind 571,20 €.")).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  const box = (await c.locator(".assumed").boundingBox())!, pic = (await c.locator(".pic").boundingBox())!;
  expect(box.x + box.width).toBeLessThan(390);
  expect(box.y).toBeLessThan(pic.y); // before the paper, or it goes out unseen
  await page.setViewportSize({ width: 1280, height: 800 });
  // Two changes and the yes in one move: all of it goes out.
  await slow(page, "updateDocument");
  await c.getByLabel("Wofür").fill("Lesesessel aufgearbeitet");
  await c.getByRole("radio", { name: "ist drin" }).click();
  await c.getByRole("button", { name: "Senden", exact: true }).click();
  await expect(c).toBeHidden(); // it is out, and there is nothing left to change
  await page.goto("/income");
  await page.locator(".row", { hasText: "480,00" }).getByRole("link", { name: /Klee/ }).first().click();
  await expect(page.getByText("Lesesessel aufgearbeitet").first()).toBeVisible();
  await expect(page.getByText(/^Rechnung 20\d\d-\d+$/).first()).toBeVisible();
});

test("a paper nobody can read right now is typed in on its card", async ({ page }) => {
  await page.goto("/expenses");
  const photo = await page.screenshot({ clip: { x: 0, y: 0, width: 300, height: 400 } });
  await page.locator('input[type="file"]').first().setInputFiles({ name: "quittung-taxi.png", mimeType: "image/png", buffer: photo });
  await expect(page.getByText("Der Beleg ist da")).toBeVisible();
  await card(page, /noch nicht lesen: quittung-taxi/);
  const c = page.getByRole("article", { name: /quittung-taxi/ });
  await expect(c.getByText("lese ich ihn von selbst")).toBeVisible();
  // Without the sum it says what is missing, and what was typed stays.
  await c.getByLabel("Von wem").fill("Taxi Krause");
  await c.getByRole("button", { name: "Eintragen" }).click();
  await expect(c.getByText("Wie hoch ist der Betrag?")).toBeVisible();
  await c.getByLabel("Betrag", { exact: true }).fill("23,50");
  await c.getByLabel("Vom", { exact: true }).fill("2026-12-20");
  await c.getByRole("radio", { name: "7 %" }).click();
  await c.getByRole("radio", { name: "Bar" }).click();
  await c.getByRole("button", { name: "Eintragen" }).click();
  await expect(c).toBeHidden();
  await page.goto("/expenses");
  const row = page.locator("a.row", { hasText: "Taxi Krause" });
  await expect(row).toContainText("23,50");
  await expect(row).toContainText("Bezahlt");
  // Another app leads here by what it is, not by our address for it.
  const own = (await row.getAttribute("href"))!;
  await page.goto(`/to/expense/${own.split("/").pop()}`);
  await expect(page).toHaveURL(new RegExp(`${own}$`));
  // It was for two things: the first keeps what is left of the sum.
  const parts = page.getByRole("group", { name: "Aufgeteilt" });
  await page.getByRole("button", { name: "Auf mehrere Teile aufteilen" }).click();
  await parts.getByLabel("Steuer in Teil 2").selectOption({ label: "ohne" });
  await parts.getByLabel("Betrag von Teil 2").fill("23,50");
  await page.keyboard.press("Tab");
  await expect(parts.getByRole("alert")).toHaveText("So viel ist nicht übrig. Unter 23,50 € passt es.");
  await parts.getByLabel("Betrag von Teil 2").fill("3,50");
  await page.keyboard.press("Tab");
  await expect(parts).toContainText("20,00 €");
  await parts.getByRole("button", { name: "Teil 2 entfernen" }).click();
  await expect(parts).toHaveCount(0);
  await expect(page.getByLabel("Steuer darin")).toHaveValue("7");
});

test("one sentence says what was paid, when and what for", () => {
  for (const [said, gross, date, text, currency] of JSON.parse(readFileSync("e2e/said.json", "utf8"))) expect(heard(said, "2026-12-26"), said).toEqual({ gross: gross ?? undefined, currency, date, text });
});

test("who does not keep the books hands in what they paid, and the money comes back with one yes", async ({ page, browser }) => {
  const own = await browser.newContext({ locale: "de-DE", timezoneId: "Europe/Berlin", viewport: { width: 390, height: 844 }, hasTouch: true, reducedMotion: "reduce" });
  await own.request.post(new URL("/auth/as/jonas", test.info().project.use.baseURL).href);
  const his = await own.newPage(), main = his.getByRole("main");
  await his.goto(new URL("/", test.info().project.use.baseURL).href);
  const money = /^Du bekommst [\d,]+\s€ zurück\.$/, h1 = main.getByRole("heading", { level: 1 });
  await expect(h1).toHaveText(money);
  const before = await h1.textContent();

  // What only he knows is asked of him, not of the office.
  const meal = main.locator("section", { has: his.getByRole("heading", { name: "Café Rosenrot" }) });
  await meal.getByLabel("Worum ging es bei dem Essen?").fill("Neue Theke");
  await expect(meal.getByRole("button", { name: "Fertig" })).toBeDisabled();
  await meal.getByLabel(/^Wer war dabei/).fill("Anna Lindgren (Café Lindgren), Jonas Becker");
  await meal.getByRole("button", { name: "Fertig" }).click();
  await expect(meal).toHaveCount(0);

  await main.getByRole("button", { name: "Ich habe keinen Beleg" }).click();
  const sheet = his.getByRole("dialog", { name: "Ohne Beleg" });
  await sheet.getByRole("textbox").fill("Waschsalon für die Arbeitskleidung");
  await expect(sheet.getByText("Wie viel war es?")).toBeVisible();
  await expect(sheet.getByRole("button", { name: "Eintragen" })).toBeDisabled();
  await sheet.getByRole("textbox").fill("7,50 für Waschsalon für die Arbeitskleidung, bar");
  // What I made of it can be put right, field by field.
  await sheet.getByRole("button", { name: "Ändern" }).click();
  await expect(sheet.getByLabel("Betrag", { exact: true })).toHaveValue("7,50");
  await expect(sheet.getByLabel("Wofür")).toHaveValue("Waschsalon für die Arbeitskleidung");
  await sheet.getByRole("button", { name: /^7,50 € eintragen/ }).click();
  const row = main.locator("a.row", { hasText: "Waschsalon" });
  await expect(row).toContainText("Wird noch angesehen");

  await main.getByRole("button", { name: "Fahrt oder Reise" }).click();
  const trip = his.getByRole("dialog", { name: "Fahrt oder Reise" });
  await trip.getByRole("textbox", { name: "Sag es in einem Satz" }).fill("Mit dem eigenen Auto zu Weber nach Bonn, Besprechung, 64 km");
  await expect(trip.getByLabel("Bei wem, wofür")).toHaveValue("Weber, Besprechung");
  await trip.getByRole("button", { name: /19,20/ }).click();
  await expect(main.locator("a.row", { hasText: "Reise nach Bonn" })).toContainText("19,20");
  await expect(h1).toHaveText(before!); // nothing more before somebody looked at it

  await card(page, /^Jonas Becker möchte 7,50 € zurück: Waschsalon/);
  await expect(page.getByRole("region", { name: "Braucht dein Ja" }).getByText("Dafür gab es keinen Beleg")).toBeVisible();
  await page.getByRole("button", { name: "Stimmt so" }).click();
  await expect(row).toContainText("Bekommst du zurück"); // his page hears of it by itself
  await expect(h1).toHaveText(money);
  await expect(h1).not.toHaveText(before!);

  // The rest of the books is not his to see, and he is told whom to ask.
  await his.goto(new URL("/income", test.info().project.use.baseURL).href);
  await expect(main.getByRole("heading", { name: "Das sehen nur die, die hier die Bücher führen." })).toBeVisible();
  expect((await own.request.post(new URL("/api/listDocuments", test.info().project.use.baseURL).href, { data: {} })).status()).toBe(403);
  await own.close();
});

test("who sees the books is named on one page, first to look and then to change", async ({ page }) => {
  await page.goto("/settings/people");
  const row = page.getByRole("main").locator(".row, li", { hasText: "Jonas Becker" });
  await expect(row).toHaveCount(0);
  await page.getByLabel("Jemanden dazunehmen").selectOption({ label: "Jonas Becker" });
  await expect(row.getByRole("radio", { name: "Nur ansehen" })).toBeChecked();
  await row.getByRole("radio", { name: "Auch ändern" }).click();
  await expect(row.getByRole("radio", { name: "Auch ändern" })).toBeChecked();
  await row.getByRole("button", { name: "Jonas Becker herausnehmen" }).click();
  await expect(row).toHaveCount(0);
});

test("the tax advisor sees the books and finds nothing there to change them with", async ({ browser }) => {
  const own = await browser.newContext(), hers = await own.newPage(), base = test.info().project.use.baseURL!;
  await own.request.post(new URL("/auth/as/kern", base).href);
  const main = hers.getByRole("main");
  await hers.goto(base);
  await expect(main.getByRole("heading", { level: 1 })).toHaveText(/Steuerberatung|übergeben|kam noch etwas nach/); // on the 1st what was paid yesterday
  await expect(hers.getByRole("navigation").getByRole("link", { name: "Heute" })).toHaveCount(0);
  const { months } = await (await own.request.post(new URL("/api/listMonths", base).href, { data: {} })).json();
  await main.locator(`a[href="/months/${months.find((m: { state: string }) => m.state === "handed").month}"]`).first().click();
  await expect(main.getByText("Was übergeben wurde")).toBeVisible();
  // Everything one can press there only shows more: no field, no switch, nothing that writes, sends or deletes.
  for (const at of ["/months", "/income/17", "/income/18", "/income/20", "/expenses/2", "/people/5", "/regular", "/projects", "/running"]) {
    await hers.goto(new URL(at, base).href);
    await expect(main.locator("h1, h2").first()).toBeVisible();
    await expect(main.locator(".wait")).toHaveCount(0);
    expect(await main.locator("button:visible, input:visible, textarea:visible, select:visible, [contenteditable]:visible").evaluateAll((l) => l.map((x) => x.getAttribute("aria-label") ?? x.textContent)), at).toEqual(at === "/expenses/2" ? [expect.stringContaining("groß ansehen")] : []);
  }
  expect((await own.request.post(new URL("/api/createDocument", base).href, { data: { kind: "invoice", lines: [] } })).status()).toBe(403);
  await own.close();
});

test("a customer answers a mail, and what I do not know keeps the answer here", async ({ page }) => {
  await card(page, /^Café Lindgren schreibt zu Angebot/);
  const answer = page.getByLabel("Deine Antwort");
  await expect(page.getByText("Ginge die Theke auch in Nussbaum")).toBeVisible();
  await page.locator(".ready").getByRole("button", { name: "Senden", exact: true }).click();
  await expect(page.getByText("In der Antwort ist noch eine Lücke.")).toBeVisible();
  await answer.fill((await answer.inputValue()).replace(/\[\?.*\?\]/, "um 900 Euro"));
  await page.locator(".ready").getByRole("button", { name: "Senden", exact: true }).click();
  await expect(page.getByRole("heading", { name: /^Café Lindgren schreibt/ })).toHaveCount(0);
  await lies(page, /^Café Lindgren schreibt/, false);
  await page.goto("/income/18");
  await page.locator("aside summary").filter({ hasText: "Antwort" }).click();
  await expect(page.locator("aside").getByText("ändert sich dadurch um 900 Euro")).toBeVisible();
});

test("a yes on the phone is confirmed, and what is handed over goes with a delivery note", async ({ page }) => {
  await page.goto("/income/19");
  await page.getByRole("button", { name: "Hat zugesagt" }).click();
  await expect(page.locator("aside .card.now")).toContainText("Angenommen");
  const more = async (what: string) => {
    await page.locator("aside").getByRole("button", { name: "Mehr" }).click();
    await page.getByRole("menuitem", { name: what }).click();
  };
  await more("Auftrag bestätigen");
  await page.getByRole("dialog").getByRole("button", { name: "Senden" }).click();
  await expect(page.locator("aside summary").filter({ hasText: "Auftragsbestätigung" })).toBeVisible();
  await more("Lieferschein");
  await expect(page.getByRole("dialog")).toContainText("Lesetreppe");
});

test("a customer accepts a quote on their own page, and the office knows at once", async ({ page, browser }) => {
  await page.goto("/income/18");
  const link = (await page.getByRole("link", { name: /^Seite des Kunden/ }).getAttribute("href"))!;
  // Someone else on a phone, who has nothing but the link.
  const phone = await browser.newContext({ viewport: { width: 390, height: 844 }, locale: "de-DE" });
  const guest = await phone.newPage();
  await guest.goto(link);
  await guest.getByLabel("Das möchte ich auch").check();
  await expect(guest.locator(".bar")).toContainText("10.248,28 €");
  await guest.locator(".bar").getByRole("button", { name: "Angebot annehmen" }).click();
  await guest.getByLabel("Ihr Vor- und Nachname").fill("Anna Lindgren");
  await guest.getByRole("button", { name: "Angebot annehmen" }).click();
  await expect(guest.getByRole("heading", { level: 1 })).toHaveText("Angenommen. Vielen Dank.");
  expect(await phone.cookies()).toEqual([]);
  // The page that was open all along says so without being loaded again.
  await expect(page.getByText(/^Vom Kunden angenommen.*durch Anna Lindgren, mit Beleuchtung unter der Platte$/)).toBeVisible();
  await card(page, /^Café Lindgren nimmt an/);
  // 30 per cent were agreed to come with the order. The rest follows with the final invoice, less what came in.
  await page.getByRole("link", { name: "Entwurf der Rechnung" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Abschlagsrechnung");
  await page.getByRole("button", { name: "Ansehen und senden" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Senden" }).click();
  await page.getByRole("button", { name: "Schon bezahlt" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Ja, ist da" }).click();
  await page.locator("aside").getByRole("link", { name: /^Angebot A-/ }).click();
  await page.getByRole("button", { name: "Schlussrechnung schreiben" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Schlussrechnung");
  await expect(page.locator("aside .card.now")).toContainText("7.173,80 €");
  await expect(page.locator("aside .job")).toContainText("10.248,28 €");
  await phone.close();
});

test("a sentence fills each form, what one put in oneself stays, and nothing moves", async ({ page }) => {
  const sheet = page.getByRole("dialog"), tell = sheet.getByRole("textbox", { name: "Sag es in einem Satz" });
  const tops = () => sheet.locator(".field").evaluateAll((l) => l.map((e) => Math.round(e.getBoundingClientRect().top)));
  for (const [at, press, said, fields] of [
    ["/customers", "Kunde", "Café Krume, Marktstraße 5, 53111 Bonn, Frau Klein, info@krume.example", { "Name der Firma oder der Person": "Café Krume", Ansprechpartner: "Frau Klein", "E-Mail": "info@krume.example", "Straße und Nummer": "Marktstraße 5", Postleitzahl: "53111", Ort: "Bonn" }],
    ["/projects", "Projekt", "Neue Theke für Lindgren, Festpreis 8.000 €", { Name: "Neue Theke", Kunde: "Café Lindgren", "Festpreis ohne Steuer": "8.000,00" }],
    ["/projects/3", "Zeit eintragen", "3,5 Stunden, Unterschränke gesetzt", { "Wie lange": "3,5", Notiz: "Unterschränke gesetzt" }],
    ["/expenses", "Fahrt oder Reise", "Gestern mit dem eigenen Auto zu Weber nach Bonn, 64 km", { Wohin: "Bonn", "Bei wem, wofür": "Weber", "Kilometer, hin und zurück": "64" }],
    ["/regular", "Regelmäßige Rechnung", "Wartung für Lindgren, 90 € im Monat", { Kunde: "Café Lindgren", Leistung: "Wartung", Preis: "90,00" }],
  ] as const) {
    await page.goto(at);
    await page.getByRole("button", { name: press, exact: true }).first().click();
    await expect(tell).toBeFocused();
    const before = await tops();
    await tell.fill(said);
    for (const [name, value] of Object.entries(fields)) await expect(sheet.getByLabel(name, { exact: true })).toHaveValue(value);
    expect(await tops(), at).toEqual(before);
  }
  // One word more, and the price typed by hand stays. How often was said, from when was not: that is marked.
  await sheet.getByLabel("Preis").fill("95");
  await tell.fill("Wartung für Lindgren, 90 € im Vierteljahr");
  await expect(sheet.getByRole("radio", { name: "jedes Vierteljahr" })).toBeChecked();
  await expect(sheet.getByLabel("Preis")).toHaveValue("95,00");
  await expect(sheet.getByText("Eins habe ich angenommen: der nächste Monatserste.")).toBeVisible();
  await sheet.getByRole("button", { name: "Anlegen" }).click();
  await expect(page.getByRole("button", { name: /Wartung.*Café Lindgren.*95,00/ })).toBeVisible();
  // Nothing said and nothing filled in: it asks for the first thing it needs.
  await page.getByRole("button", { name: "Regelmäßige Rechnung" }).click();
  await sheet.getByRole("button", { name: "Anlegen" }).click();
  await expect(sheet.getByRole("combobox", { name: "Kunde" })).toBeFocused();
});

test("the next step stands in the row, and says what it does before it is done", async ({ page }) => {
  await page.goto("/income");
  await page.getByRole("button", { name: /^Ist bezahlt: / }).first().click();
  const sheet = page.getByRole("dialog", { name: "Ist das Geld da?" });
  await expect(sheet.getByText(/^Rechnung .+ gilt dann als bezahlt, und ich erinnere nicht mehr daran\./)).toBeVisible();
  const at = (await sheet.locator("form").boundingBox())!.height;
  await sheet.getByLabel("Betrag").fill("1");
  await expect(sheet.getByText(/: Danach sind noch .+ offen\./)).toBeVisible();
  expect((await sheet.locator("form").boundingBox())!.height).toBe(at); // other words, the same place
  await page.keyboard.press("Escape");
  await page.goto("/projects");
  await page.getByRole("button", { name: "Zeit eintragen" }).first().click();
  await expect(page.getByRole("dialog", { name: "Zeit eintragen" })).toBeVisible();
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Abrechnen" }).first().click();
  await expect(page.getByRole("dialog", { name: "Abrechnen" })).toBeVisible();
});
