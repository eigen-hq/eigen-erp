// What every page here needs: the operations with their types, and the words
// for money, papers and states.
import { type Asked, at, day, here, money, num, ops, shortDay, t, things, daysTo } from "@cell/app";
import type { IconName } from "@cell/ui/icons";
import type { paths } from "./api";

export const api = ops<paths>();
/** Reads a sentence into one of our forms (internal/books/forms.go); about is what is changed in it, such as project/12. */
export const reads = (form: string, about = "") => (x: Asked) => api.readForm({ form, about, ...x });
type Api = typeof api;
export type Out<K extends keyof Api> = Awaited<ReturnType<Api[K]>>;
export type In<K extends keyof Api> = NonNullable<Parameters<Api[K]>[0]>;

export type Doc = Out<"getDocument">;
export type Sheet = Doc["doc"];
export type Line = Sheet["lines"][number];
export type Row = Out<"listDocuments">["papers"][number];
export type Expense = Out<"getExpense">;
export type Bill = Out<"listExpenses">["expenses"][number];
export type Entry = Out<"listEntries">["entries"][number];
export type Project = Out<"listProjects">["projects"][number];
export type Payable = Out<"listPayables">["payables"][number];
export type Partner = Out<"listPartners">["partners"][number];
export type Price = Out<"listPrices">["prices"][number];
export type Month = Out<"listMonths">["months"][number];
export type Year = Out<"getYear">;
export type Today = Out<"getToday">;
export type Small = Out<"getSmallBusiness">;
export type Company = Out<"getCompany">["company"];
export type Contract = Out<"listContracts">["contracts"][number];
export type Reminder = Out<"getReminder">;
/** What somebody paid for the company themselves, as they see it. */
export type Mine = Out<"listMine">;
export type Own = Mine["receipts"][number];

/** Who may only look gets the same pages, without what changes something. */
export const may = {
  get change() {
    return here.me?.more.keeps === true;
  },
};

/** The API speaks in euros, the kit's money() in cents. */
export const cents = (n: number) => Math.round(n * 100);
export const eur = (n: number) => money(cents(n));
/** Always with cents, for columns and papers. */
const two = new Intl.NumberFormat(t("de-DE", "en-GB"), { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const euros = (n: string) => (t("de", "en") === "de" ? n + " €" : n.replace(/^-?/, "$&€"));
/** An account number in groups of four, as it stands on a card. */
export const iban = (s: string) => s.replace(/\s/g, "").replace(/(.{4})(?=.)/g, "$1 ");
export const exact = (n: number) => euros(two.format(n));
/** A sum in the currency of its paper: "20,00 $". */
export const inCoin = (n: number, currency = "EUR") => {
  try {
    return new Intl.NumberFormat(t("de-DE", "en-GB"), { style: "currency", currency, currencyDisplay: "narrowSymbol" }).format(n);
  } catch {
    return `${two.format(n)} ${currency}`; // three letters nobody knows
  }
};
/** The currencies to pick from, those that come up most first. */
export const coins = ["EUR", "USD", "CHF", "GBP", "PLN", "CZK", "DKK", "SEK", "NOK", "HUF", "RON", "TRY", "CAD", "AUD", "JPY", "CNY", "INR"];
/** The countries to pick from by name, our own first. */
const named = new Intl.DisplayNames(t("de-DE", "en-GB"), { type: "region" });
export const countries: [string, string][] = [
  ["DE", named.of("DE")!],
  ..."AT BE BG CH CY CZ DK EE ES FI FR GB GR HR HU IE IS IT LI LT LU LV MT NL NO PL PT RO RS SE SI SK TR UA AE AU BR CA CN EG HK ID IL IN JP KR MA MX SG TH TN US VN ZA"
    .split(" ")
    .map((c): [string, string] => [c, named.of(c)!])
    .sort((a, b) => a[1].localeCompare(b[1])),
];
/** Whole euros, where a glance is enough. */
const whole = new Intl.NumberFormat(t("de-DE", "en-GB"), { maximumFractionDigits: 0 });
export const about = (n: number) => euros(whole.format(Math.round(n)));
export const signed = (n: number) => (n > 0 ? "+" : "") + exact(n);

export const hours = (min: number) => `${num(Math.round(min / 6) / 10)} ${t("Std.", "h")}`;
/** "7:30", "7,5" or "7.5" as minutes. */
export function minutes(s: string): number {
  const x = s.trim();
  const clock = /^(\d{1,3}):([0-5]\d)$/.exec(x);
  if (clock) return +clock[1]! * 60 + +clock[2]!;
  const n = Number(x.replace(",", "."));
  return Number.isFinite(n) && n > 0 ? Math.round(n * 60) : 0;
}

const local = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
export const today = () => local(new Date());
export const plus = (day: string, n: number) => {
  const d = new Date(day + "T12:00:00");
  d.setDate(d.getDate() + n);
  return local(d);
};
/** 24.12.2026 or 24/12/2026, as papers write it. */
export const onPaper = (day: string | undefined, lang: string) => (day ? new Date(day + "T12:00:00").toLocaleDateString(lang === "de" ? "de-DE" : "en-GB", { day: "2-digit", month: "2-digit", year: "numeric" }) : "");

export const plural = (n: number, de: [string, string], en: [string, string]) => `${num(n)} ${n === 1 ? t(de[0], en[0]) : t(de[1], en[1])}`;

const kinds: Record<string, string> = { invoice: t("Rechnung", "Invoice"), part: t("Abschlagsrechnung", "Progress invoice"), final: t("Schlussrechnung", "Final invoice"), quote: t("Angebot", "Quote"), cancellation: t("Storno", "Cancellation") };
/** What sort of paper it is: "Schlussrechnung". */
export const kindOf = (d: { kind: string; step?: string }) => kinds[(d.kind === "invoice" && d.step) || d.kind]!;
/** Keeps a number in one piece where a line ends: for rows, not for what people copy. */
export const unbroken = (s: string) => s.replace(/(?<=\w)-(?=\d)/g, "-\u2060");
/** What a paper is called: "Rechnung 2026-053". */
export const called = (d: { kind: string; step?: string; number?: string }) => (d.number ? `${kindOf(d)} ${d.number}` : d.kind === "quote" ? t("Entwurf für ein Angebot", "Draft of a quote") : t(`Entwurf für eine ${kindOf(d)}`, `Draft of ${d.step === "part" || d.step === "final" ? "a" : "an"} ${kindOf(d).toLowerCase()}`));

export type Tone = "ok" | "warn" | "bad" | "" | "mute";
/** How a paper stands, in words and with the tone its dot gets. */
export function stands(d: Pick<Row, "kind" | "state" | "due" | "late" | "paidOn" | "paid" | "gross" | "reminded" | "back">): { text: string; tone: Tone } {
  if (d.back && (d.state === "sent" || d.state === "open")) return { text: t("Kam nicht an", "Did not arrive"), tone: "warn" };
  if (d.kind === "cancellation" && d.state !== "draft") {
    if (d.state === "open" && d.paid > d.gross) return { text: t("Geld geht noch zurück", "Money still goes back"), tone: "" };
    return d.paidOn ? { text: t(`Geld zurück am ${shortDay(d.paidOn)}`, `Money back ${shortDay(d.paidOn)}`), tone: "ok" } : { text: t("Verschickt", "Sent"), tone: "mute" };
  }
  switch (d.state) {
    case "draft":
      return { text: t("Entwurf", "Draft"), tone: "mute" };
    case "sent":
      return d.due && daysTo(d.due) < 0 ? { text: t("Abgelaufen", "Expired"), tone: "warn" } : { text: t("Wartet auf Antwort", "Waiting for an answer"), tone: "" };
    case "accepted":
      return { text: t("Angenommen", "Accepted"), tone: "ok" };
    case "declined":
      return { text: t("Abgelehnt", "Declined"), tone: "mute" };
    case "paid":
      return { text: d.paidOn ? t(`Bezahlt am ${shortDay(d.paidOn)}`, `Paid ${shortDay(d.paidOn)}`) : t("Bezahlt", "Paid"), tone: "ok" };
    case "cancelled":
      return { text: t("Storniert", "Cancelled"), tone: "mute" };
    case "merged":
      return { text: t("In der Schlussrechnung enthalten", "Part of the final invoice"), tone: "mute" };
    case "lost":
      return { text: t("Aufgegeben", "Given up"), tone: "mute" };
  }
  if (d.late) return { text: d.reminded ? t(`${days(d.late)} überfällig, ${d.reminded}× erinnert`, `${days(d.late)} overdue, reminded ${d.reminded}×`) : t(`${days(d.late)} überfällig`, `${days(d.late)} overdue`), tone: "warn" };
  if (d.paid > 0) return { text: t(`Noch ${eur(d.gross - d.paid)} offen`, `${eur(d.gross - d.paid)} still open`), tone: "" };
  return { text: d.due ? t(`Fällig ${shortDay(d.due)}`, `Due ${shortDay(d.due)}`) : t("Unterwegs", "Under way"), tone: "" };
}
/** 34 MB, as a download says it. */
export const size = (n: number) => (n > 1e9 ? `${num(Math.round(n / 1e8) / 10)} GB` : n > 1e6 ? `${num(Math.round(n / 1e5) / 10)} MB` : `${Math.max(1, Math.round(n / 1000))} kB`);
const months = new Intl.DateTimeFormat(t("de-DE", "en-GB"), { month: "long" });
/** The name of a month alone: Januar. */
export const monthOf = (d: Date) => months.format(d);
/** A day inside a sentence: "am 3. März", but "heute" and "gestern" without the "am". */
export const onDay = (iso: string) => (Math.abs(daysTo(iso)) < 2 ? day(iso) : t(`am ${day(iso)}`, `on ${day(iso)}`));
/** The same where a sentence begins. */
export const OnDay = (iso: string) => onDay(iso).replace(/^./, (c) => c.toUpperCase());
/** A day with its year, however near it is: for what is settled for good. */
export const fullDay = (iso: string) => new Date(iso + "T12:00:00").toLocaleDateString(t("de-DE", "en-GB"), { day: "numeric", month: "long", year: "numeric" }).replace(" ", "\u00a0");
export const days = (n: number) => plural(n, ["Tag", "Tage"], ["day", "days"]);

/** Units as they stand on a paper. The keys are the ones the law's code list knows. */

/** Where something is shown. */
/** The month a stretch ends with: 2026-12 of 2026-Q4. */
export const lastMonth = (period: string) => period.replace(/Q(\d)$/, (_, q) => String(+q * 3).padStart(2, "0"));

/** How one greets at this hour. */
export function greeting() {
  const hour = new Date().getHours();
  return hour < 5 ? t("Noch wach", "Still up") : hour < 11 ? t("Guten Morgen", "Good morning") : hour < 18 ? t("Hallo", "Hello") : t("Guten Abend", "Good evening");
}
/** Names to ask, two at most: Aylin or Mia. */
export const either = (names: string[]) => names.slice(0, 2).join(t(" oder ", " or "));
/** What a receipt or trip of somebody's own is called. */
export const titleOf = (r: Own) => (r.trip ? t(`Reise nach ${r.trip.where}`, `Trip to ${r.trip.where}`) : r.shop || r.text || t("Neuer Beleg", "New receipt"));
/** How it stands, in the few words of a list. */
export function standOf(r: Own): { text: string; tone: Tone } {
  switch (r.state) {
    case "reading":
      return { text: t("Ich lese ihn gerade", "I am reading it"), tone: "mute" };
    case "ask":
      return { text: t("Hier fehlt noch etwas", "Something is missing"), tone: "warn" };
    case "check":
      return { text: t("Wird noch angesehen", "Somebody looks at it first"), tone: "mute" };
    case "sent":
      return { text: t("Überweisung ist vorbereitet", "The transfer is prepared"), tone: "" };
    case "back":
      return { text: t("Zurückbekommen", "You got it back"), tone: "ok" };
    case "done":
      return { text: t("In den Büchern", "In the books"), tone: "ok" };
    case "refused":
      return { text: t("Nicht übernommen", "Not taken"), tone: "mute" };
  }
  return { text: t("Bekommst du zurück", "Comes back to you"), tone: "" };
}

export const pageOf = (ref: string): string | undefined => {
  const [kind, id] = ref.split("/");
  switch (kind) {
    case "document":
      return "/income/" + id;
    case "expense":
      return "/expenses/" + id;
    case "partner":
      return "/people/" + id;
    case "project":
      return "/projects/" + id;
    case "entry":
      return "/account?entry=" + id;
    case "month":
      return "/months/" + id;
    case "vat":
      return "/months/" + lastMonth(id!);
    case "year":
      return "/years/" + id;
    case "contract":
      return "/regular?contract=" + id;
    case "payments":
      return "/expenses";
    case "transfers":
      return "/expenses?pay";
    case "account":
      return "/account";
    case "start":
      return "/?hello";
    case "howto":
      return "/settings/tax";
    case "list":
      return { customers: "/customers", suppliers: "/suppliers", prices: "/settings/prices", invoices: "/income" }[id!];
    case "mine":
      return "/";
    case "company":
      return id ? undefined : "/settings"; // company/12 is one of the CRM's, and nobody here
    case "alone":
      return "/settings";
  }
};
things(pageOf);

export const iconOf: Record<string, IconName> = { vat: "calendar", document: "files", expense: "clip", partner: "user", project: "todo", entry: "card", month: "calendar", year: "calendar", contract: "turn", payments: "out", transfers: "out", account: "card", alone: "ai", small: "calendar", rhythm: "calendar" };

/** The number at the end of the open page: /income/12. */
export const idOf = (base: string) => (at.path.startsWith(base + "/") ? Number(at.path.slice(base.length + 1)) || 0 : 0);

/** A unit as it stands with a price: 68 € per hour. */
export const one = (k: string) => {
  const u = units.find((x) => x[0] === k) ?? units[0]!;
  const [de, en] = { piece: ["Stück", "piece"], hour: ["Stunde", "hour"], day: ["Tag", "day"], month: ["Monat", "month"], year: ["Jahr", "year"], l: ["Liter", "litre"], person: ["Person", "person"] }[k] ?? [u[1], u[2]];
  return t(de!, en!);
};

/** What a line can say about VAT. */
export const vats: [string, string][] = [
  ["19", "19 %"],
  ["7", "7 %"],
  ["0", "0 %"],
  ["reverse", t("Kunde zahlt die Steuer (Bau)", "Customer pays the tax")],
  ["eu-service", t("Leistung an Firma in der EU", "Service to an EU company")],
  ["eu-goods", t("Ware an Firma in der EU", "Goods to an EU company")],
  ["export", t("Ware nach außerhalb der EU", "Goods outside the EU")],
  ["abroad", t("Leistung nach außerhalb der EU", "Service outside the EU")],
  ["exempt", t("Steuerfrei", "Exempt")],
  ["small", t("Kleinunternehmer", "Small business")],
];
/** Units people can choose, as they stand on a German and an English paper. */
export const units: [string, string, string][] = [
  ["piece", "Stück", "pieces"],
  ["hour", "Stunden", "hours"],
  ["day", "Tage", "days"],
  ["month", "Monate", "months"],
  ["year", "Jahre", "years"],
  ["flat", "pauschal", "flat rate"],
  ["km", "km", "km"],
  ["m", "m", "m"],
  ["m2", "m²", "m²"],
  ["m3", "m³", "m³"],
  ["kg", "kg", "kg"],
  ["l", "Liter", "litres"],
  ["kwh", "kWh", "kWh"],
  ["person", "Personen", "people"],
];
