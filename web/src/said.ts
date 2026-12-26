// One sentence about what somebody paid, such as "8,50 für Parken in Bonn, bar": how much, when and what
// for. A rule and no model: it works in every cell and without a network, and one sees at once what it made
// of it. It takes only what is clear; the rest stays in the words.
export type Heard = { gross?: number; currency?: string; date: string; text: string };

const coins: [RegExp, string][] = [[/chf|franken|francs?/i, "CHF"], [/\$|usd|dollars?/i, "USD"], [/£|gbp|pfund|pounds?/i, "GBP"]];
const coin = String.raw`(?:€|\$|£|(?:euros?|eur|chf|franken|francs?|usd|dollars?|gbp)(?!\p{L}))`;
const sum = String.raw`(?<![\d.,])(?:\d{1,3}(?:[.,]\d{3})+(?:[.,]\d{2})?|\d+(?:[.,]\d{1,2})?)(?![.,]?\d)`;
// A number before one of these is no cents: "3 Euro 30 Minuten Parken".
const units = String.raw`(?:%|°|(?:minuten?|min|minutes?|stunden?|std|h|hours?|tage?|days?|km|kilometer|m|meter|cm|mm|l|liter|litres?|ml|g|gramm|kg|kilo|stück|stk|mal|x|leute|personen|people|seiten|pages|blatt)(?!\p{L}))`;
const months = ["jan(?:uar|uary)?", "feb(?:ruar|ruary)?", "mär(?:z)?|mar(?:ch)?", "apr(?:il)?", "mai|may", "jun[ie]?", "jul[iy]?", "aug(?:ust)?", "sept?(?:ember)?", "o[kc]t(?:ober)?", "nov(?:ember)?", "de[zc](?:ember)?"];
const week = ["sonntag|sunday", "montag|monday", "dienstag|tuesday", "mittwoch|wednesday", "donnerstag|thursday", "freitag|friday", "samstag|sonnabend|saturday"];
const word = (s: string) => String.raw`(?<!\p{L})(?:${s})(?!\p{L})`;
const lead = String.raw`(?:(?<!\p{L})(?:am|vom|on|from|den)\s+)?`;

const at = (day: string) => new Date(day + "T12:00:00Z");
const iso = (d: Date) => d.toISOString().slice(0, 10);
const back = (day: string, n: number) => iso(new Date(at(day).getTime() - n * 864e5));
/** The last time it was this day. Undefined when there is no such day. */
function last(today: string, d: number, m: number, y?: number): string | undefined {
  const of = (year: number) => new Date(Date.UTC(year, m - 1, d, 12));
  let x = of(y ? (y < 100 ? 2000 + y : y) : at(today).getUTCFullYear());
  if (x.getUTCDate() !== d || x.getUTCMonth() !== m - 1) return;
  if (!y && iso(x) > today) x = of(x.getUTCFullYear() - 1);
  return iso(x) > today ? undefined : iso(x); // nobody has paid tomorrow
}
const value = (s: string) => Number(/[.,]\d{1,2}$/.test(s) ? s.slice(0, s.search(/[.,]\d{1,2}$/)).replace(/[.,]/g, "") + "." + s.match(/\d+$/)![0] : s.replace(/[.,]/g, ""));

export function heard(said: string, today: string): Heard {
  let s = ` ${said.normalize("NFC")} `, date = "", gross: number | undefined, currency: string | undefined;
  /** Takes the first place that fits and makes sense out of the sentence. */
  const take = (re: string, use: (m: RegExpExecArray) => boolean) => {
    const m = new RegExp(re, "iu").exec(s);
    if (m && use(m)) s = s.slice(0, m.index) + " " + s.slice(m.index + m[0].length);
  };
  const on = (d: string | undefined) => (!date && d ? ((date = d), true) : false);
  const part = String.raw`(?:\s+(?:morgen|früh|vormittag|mittag|nachmittag|abend|nacht)(?!\p{L}))?`;
  take(String.raw`${lead}(\d{4})-(\d{2})-(\d{2})`, (m) => on(last(today, +m[3]!, +m[2]!, +m[1]!)));
  take(String.raw`${lead}(?<![\d.,])(\d{1,2})\.\s?(\d{1,2})\.(?:(?:\s?(\d{4})|(\d{2}))(?![\d.,]|\s*${coin}))?`, (m) => on(last(today, +m[1]!, +m[2]!, +(m[3] ?? m[4] ?? 0) || undefined)));
  take(String.raw`(?<!\p{L})(?:am|vom)\s+(\d{1,2})\.(\d{1,2})(?![\d.,])`, (m) => on(last(today, +m[1]!, +m[2]!)));
  months.forEach((name, i) => {
    take(String.raw`${lead}(?<![\d.,])(\d{1,2})(?:\.|st|nd|rd|th)?\s*(?:${name})(?!\p{L})\.?(?:\s+(\d{4}))?`, (m) => on(last(today, +m[1]!, i + 1, m[2] ? +m[2] : undefined)));
    take(String.raw`${lead}(?<!\p{L})(?:${name})\.?\s+(\d{1,2})(?:st|nd|rd|th)?(?![\d.,])(?:,?\s+(\d{4}))?`, (m) => on(last(today, +m[1]!, i + 1, m[2] ? +m[2] : undefined)));
  });
  take(word("vorgestern|the day before yesterday") + part, () => on(back(today, 2)));
  take(word("gestern|yesterday") + part, () => on(back(today, 1)));
  take(word("heute|today|this morning|this afternoon|this evening") + part, () => on(today));
  week.forEach((name, i) => take(String.raw`(?:(?<!\p{L})(am|on|letzten|letzte|vorigen|last)\s+)?` + word(name) + part, (m) => on(back(today, (at(today).getUTCDay() - i + 7) % 7 || (/^(let|vor|las)/i.test(m[1] ?? "") ? 7 : 0)))));

  const pay = (n: string, c = "", cents = "") => gross === undefined && ((gross = value(n) + (cents ? +cents / 100 : 0)), (currency = coins.find(([re]) => re.test(c))?.[1]), true);
  take(String.raw`(${sum})\s*(${coin})(?:\s*(\d{2})(?![\d.,]|\s*${units}))?`, (m) => pay(m[1]!, m[2], /[.,]\d{1,2}$/.test(m[1]!) ? "" : m[3]));
  take(String.raw`(${coin})\s*(${sum})`, (m) => pay(m[2]!, m[1]));
  take(String.raw`(${sum})\s*(pfund|pounds?)(?!\p{L})(?!.*\d[.,]\d{2})`, (m) => pay(m[1]!, m[2])); // three pounds of coffee have a price behind them
  take(String.raw`(?<![\d.,])(\d{1,3}(?:\.\d{3})*,\d{2}|\d{1,3}(?:,\d{3})*\.\d{2}|\d+[.,]\d{2})(?![.,]?\d)`, (m) => pay(m[1]!));
  // A bare number is the sum only where nothing else could be meant.
  take(String.raw`^\s*(\d+)(?=\s*(?:,(?!\d)|für|fürs|for|$))`, (m) => pay(m[1]!));
  take(String.raw`(?<![\d.,])(\d+(?:[.,]\d)?)[\s.]*$`, (m) => pay(m[1]!));

  // What is left says what for.
  s = s.replace(new RegExp(word("für die firma|für uns|for the company|ohne beleg|without a receipt|no receipt"), "giu"), " ");
  for (let was = ""; was !== s; ) {
    was = s;
    s = s
      .replace(/\s+/g, " ")
      .replace(/ (?=[,.;])/g, "")
      .replace(/^[\s,;:.!–-]+|[\s,;:.!–-]+$/g, "")
      .replace(/^(?:ich hab(?:e)?|hab(?:e)?|i(?:'ve| have)?|bezahlt|gezahlt|ausgegeben|paid|spent|(?:in )?(?:bar|cash)(?=[, ]+(?:für|for|bezahlt|paid)))(?!\p{L})/iu, "")
      .replace(/^(?:fürs?|for|on)(?: (?:den|die|das|einen|eine|ein|the|an?))?(?!\p{L})/iu, "")
      .replace(/(?<!\p{L})(?:bezahlt|gezahlt|ausgegeben|ausgelegt|verauslagt|paid|spent|(?:in )?cash|in bar|(?<!(?:der|die|einer|the|an?|zur) )bar|(?:mit|per) (?:der )?(?:ec-?)?karte|by card|für|for|am|on|und|and)$/iu, "");
  }
  return { gross: gross || undefined, currency, date: date || today, text: s && s[0]!.toLocaleUpperCase() + s.slice(1) };
}
