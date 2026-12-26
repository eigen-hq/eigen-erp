// A line of news at the edge: what is not visible where one is, or what can
// be taken back. What one sees happen needs no line.
import { asFault, call, lastAct, type Fault } from "./api.ts";
import { t } from "./words.ts";

/** about: what it is about, by its name, where several things went by. */
export type Line = { id: number; text: string; about?: string; act?: number; fault?: Fault; button?: { label: string; press: () => void } };
let n = 0;
export const news = $state<{ lines: Line[] }>({ lines: [] });

export const hush = (id: number) => (news.lines = news.lines.filter((l) => l.id !== id));
function put(l: Omit<Line, "id">, ms: number) {
  const id = ++n;
  // Plain good news makes room for the next line, what holds a way back or went wrong stays.
  news.lines = [...news.lines.filter((o) => o.fault || o.act || o.button).slice(-2), { ...l, id }];
  if (ms) hold(id, ms);
  return id;
}
const ends = new Map<number, ReturnType<typeof setTimeout>>();
/** A line stays while someone reads or uses it, then goes after ms. */
export function hold(id: number, ms = 0) {
  clearTimeout(ends.get(id));
  ends.delete(id);
  if (ms) ends.set(id, setTimeout(() => (ends.delete(id), hush(id)), ms));
}
/** What was good news goes sooner: something opens over the page. */
export const soon = () => news.lines.forEach((l) => l.fault || l.button || hold(l.id, 2500));
/** Says it, with undo when the change just made can be taken back. */
export const tell = (text: string, o: { undo?: boolean; act?: number; about?: string; button?: Line["button"] } = {}) => {
  const act = o.act ?? (o.undo ? lastAct() || undefined : undefined);
  return put({ text, act, about: o.about, button: o.button }, act ? 10_000 : 8000); // a mail waits ten seconds for its undo
};
export const wrong = (e: unknown) => {
  const fault = asFault(e);
  put({ text: fault.message, fault }, fault.code === "sign-in-again" ? 0 : 14000); // its button is the only way on
};
/** Takes an act back and says so, with what stayed because it is more by now. again: brings back what an undo took. */
export async function undo(act: number, again = false) {
  try {
    const { stays = [], more = 0 } = await call<{ stays?: string[]; more?: number }>("undo", { act });
    const named = stays.slice(0, 2), rest = stays.length + more - named.length;
    const but = [named.join(", "), rest && (named.length ? t(`${rest} weitere`, `${rest} more`) : t(`${rest} Einträge`, `${rest} entries`))].filter(Boolean).join(t(" und ", " and "));
    tell(again ? t("Alles wieder da.", "All here again.") : but ? t(`Zurückgenommen, bis auf ${but}. Dort ist seitdem etwas dazugekommen.`, `Taken back, except for ${but}. Something new has happened there since.`) : t("Zurückgenommen.", "Taken back."));
    return true;
  } catch (e) {
    wrong(e);
    return false;
  }
}

/** Does something once at a time and says what went wrong. For buttons. */
export class Doing {
  now = $state(false);
  fault = $state.raw<Fault>();
  async do<T>(f: () => Promise<T>, quiet = false): Promise<T | undefined> {
    if (this.now) return;
    this.now = true;
    this.fault = undefined;
    try {
      return await f();
    } catch (e) {
      if (quiet) this.fault = asFault(e);
      else wrong(e);
    } finally {
      this.now = false;
    }
  }
}
