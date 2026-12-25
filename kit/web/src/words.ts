// German and English side by side, in the browser's language or the one the
// person chose. Dates, amounts and distances in time read the same everywhere.
export type T = { de: string; en: string };
export type Lang = "de" | "en";

const KEY = "app.lang";
function pick(): Lang {
  try {
    const own = localStorage.getItem(KEY);
    if (own === "de" || own === "en") return own;
  } catch {
    // Nothing stored: the browser's language.
  }
  return (navigator.languages ?? [navigator.language]).map((l) => l.slice(0, 2)).find((l) => l === "de" || l === "en") === "de" ? "de" : "en";
}
export const lang: Lang = pick();

/** Another language is another page: everything is drawn anew. */
export function speak(l: Lang) {
  localStorage.setItem(KEY, l);
  location.reload();
}

/** The text in the person's language. */
export const t = (de: string, en: string): string => (lang === "de" ? de : en);
export const say = (x: T): string => x[lang];

const locale = lang === "de" ? "de-DE" : "en-GB";
/** Set once with the company's zone (getMe), so a day is the company's day. */
let zone: string | undefined;
export const inZone = (z: string) => (zone = z || undefined);

const made = new Map<string, Intl.DateTimeFormat>();
const fmt = (o: Intl.DateTimeFormatOptions) => {
  const k = JSON.stringify(o) + zone;
  let f = made.get(k);
  if (!f) made.set(k, (f = new Intl.DateTimeFormat(locale, { timeZone: zone, ...o })));
  return f;
};

/** A day without a time is the same day everywhere. */
const at = (iso: string) => (iso.length === 10 ? new Date(iso + "T12:00:00Z") : new Date(iso));
const dayKey = (d: Date) => fmt({ year: "numeric", month: "2-digit", day: "2-digit" }).format(d);

/** How many days from today: -1 yesterday, 0 today, 1 tomorrow. */
export function daysTo(iso: string): number {
  const num = (d: Date) => {
    const p = Object.fromEntries(fmt({ year: "numeric", month: "2-digit", day: "2-digit" }).formatToParts(d).map((x) => [x.type, x.value]));
    return Date.UTC(+p.year!, +p.month! - 1, +p.day!) / 864e5;
  };
  return Math.round(num(at(iso)) - num(new Date()));
}

/** What the company's clock shows (2026-01-05T08:00) as a time in UTC. */
export function utc(local: string): string {
  const want = Date.parse(local.slice(0, 16) + ":00Z");
  const p = Object.fromEntries(fmt({ year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hourCycle: "h23" }).formatToParts(new Date(want)).map((x) => [x.type, +x.value]));
  const off = Date.UTC(p.year!, p.month! - 1, p.day!, p.hour!, p.minute!) - want; // how far its clock is ahead
  return new Date(want - off).toISOString().replace(".000Z", "Z");
}
/** So many days from today at this hour, where the company is. */
export function ahead(days: number, hour: number): string {
  const p = Object.fromEntries(fmt({ year: "numeric", month: "2-digit", day: "2-digit" }).formatToParts(new Date()).map((x) => [x.type, +x.value]));
  return utc(new Date(Date.UTC(p.year!, p.month! - 1, p.day! + days, hour)).toISOString());
}

export const time = (iso: string) => fmt({ hour: "2-digit", minute: "2-digit" }).format(at(iso));

/** A day as people say it: heute, gestern, Freitag, 3. März. */
export function day(iso: string): string {
  if (!iso) return "";
  const n = daysTo(iso), d = at(iso);
  if (n === 0) return t("heute", "today");
  if (n === -1) return t("gestern", "yesterday");
  if (n === 1) return t("morgen", "tomorrow");
  if (n > 1 && n < 7) return fmt({ weekday: "long" }).format(d);
  const same = dayKey(d).slice(-4) === dayKey(new Date()).slice(-4);
  return fmt({ day: "numeric", month: "long", ...(same ? {} : { year: "numeric" }) }).format(d);
}
export const shortDay = (iso: string) => (iso ? fmt({ day: "numeric", month: "short" }).format(at(iso)) : "");
export const month = (iso: string) => fmt({ month: "long", year: "numeric" }).format(at(iso));
export const when = (iso: string) => (iso ? `${day(iso)}, ${time(iso)}` : "");

/** How long ago, or how long until: vor 3 Tagen, in 2 Wochen. */
const rel = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
export function ago(iso: string): string {
  if (!iso) return "";
  const s = (at(iso).getTime() - Date.now()) / 1000, a = Math.abs(s);
  if (a < 60) return t("gerade eben", "just now");
  if (a < 3600) return rel.format(Math.round(s / 60), "minute");
  const n = daysTo(iso), days = Math.abs(n);
  if (n === 0 && iso.length > 10) return rel.format(Math.round(s / 3600), "hour");
  if (days < 14) return rel.format(n, "day");
  if (days < 60) return rel.format(Math.round(n / 7), "week");
  if (days < 700) return rel.format(Math.round(n / 30.4), "month");
  return rel.format(Math.round(n / 365), "year");
}

/** Whole cents as money, without cents where there are none. */
export function money(cents: number, currency = "EUR"): string {
  return new Intl.NumberFormat(locale, { style: "currency", currency, minimumFractionDigits: cents % 100 ? 2 : 0, maximumFractionDigits: 2 }).format(cents / 100);
}
/** Money at a glance: 12 T€, 1,2 Mio. €. */
export const about = (cents: number, currency = "EUR") => new Intl.NumberFormat(locale, { style: "currency", currency, notation: "compact", maximumFractionDigits: cents >= 1e8 ? 1 : 0 }).format(cents / 100);
export const num = (n: number) => new Intl.NumberFormat(locale).format(n);

/** Anna, Ben und Chris. */
export const list = (xs: string[]) => new Intl.ListFormat(locale, { type: "conjunction" }).format(xs);

/** The first name, to speak to someone. */
export const first = (name: string) => name.trim().split(/\s+/)[0] ?? "";
export const initials = (name: string) => {
  const p = name.replace(/\b(GmbH|AG|KG|UG|OHG|GbR|e\.?\s?K\.?|e\.?\s?V\.?|Ltd|Inc|Co|&|Dr\.|Prof\.)\b\.?/gi, " ").trim().split(/\s+/).filter(Boolean);
  return ((p[0]?.[0] ?? "") + (p.length > 1 ? p.at(-1)![0] : "")).toUpperCase() || "?";
};
