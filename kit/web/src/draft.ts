// What someone wrote and did not send yet stays on this device: a call that
// comes in, another page, or a phone that lets this one go takes no word with
// it. It goes once it is sent, and when they sign out.
import { here } from "./me.svelte.ts";

const PRE = "draft/", old = 40 * 86_400_000; // longer than anything is put off for
const mine = (k: string) => `${PRE}${here.me?.person.sub ?? ""}/${k}`;

export const draft = {
  get<T>(k: string): T | undefined {
    try {
      const x = JSON.parse(localStorage.getItem(mine(k)) ?? "null") as { at: number; v: T } | null;
      return x?.v;
    } catch {
      return undefined;
    }
  },
  /** Nothing, in whatever form, is kept as nothing. */
  set(k: string, v: unknown) {
    try {
      if (v === undefined || v === "" || (typeof v === "object" && !Object.keys(v ?? {}).length)) localStorage.removeItem(mine(k));
      else localStorage.setItem(mine(k), JSON.stringify({ at: Date.now(), v }));
    } catch {
      // A browser that keeps nothing: it is there as long as the page is.
    }
  },
  /** For signing out all of it, at the start what nobody came back to. */
  clear(before = Infinity) {
    for (const k of Object.keys(localStorage)) if (k.startsWith(PRE) && (JSON.parse(localStorage.getItem(k)!) as { at: number }).at < before) localStorage.removeItem(k);
  },
  /** When something is old enough for that. */
  stale: () => Date.now() - old,
};
