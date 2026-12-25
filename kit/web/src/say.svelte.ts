// A line of news at the edge: what is not visible where one is, or what can
// be taken back. What one sees happen needs no line.
import { asFault, call, lastAct, type Fault } from "./api.ts";
import { t } from "./words.ts";

export type Line = { id: number; text: string; act?: number; fault?: Fault; button?: { label: string; press: () => void } };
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
export const tell = (text: string, o: { undo?: boolean; act?: number; button?: Line["button"] } = {}) => put({ text, act: o.act ?? (o.undo ? lastAct() || undefined : undefined), button: o.button }, 8000);
export const wrong = (e: unknown) => {
  const fault = asFault(e);
  put({ text: fault.message, fault }, 14000);
};
export async function undo(act: number) {
  try {
    await call("undo", { act });
    tell(t("Zurückgenommen.", "Taken back."));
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
