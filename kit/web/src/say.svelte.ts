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
  news.lines = [...news.lines.slice(-2), { ...l, id }];
  if (ms) setTimeout(() => hush(id), ms);
  return id;
}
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
