// A form that fills itself: somebody says in one sentence what it is about, and the fields below get what
// was meant (kit/form). A rule reads while they type, a model once they stop. What they put into a field
// with their own hands stays, whatever is read after it.
//   let f = $state({ name: "", role: "" });
//   const said = new Said(f, (x) => api.readForm({ form: "person", ...x }));
//   <Say {said} hint="…" /> … <span>Name<Mark {said} of="name" /></span>
//   <form novalidate onsubmit={(e) => (e.preventDefault(), save(e.currentTarget))}> … if (!(await said.ready(form))) return;
import { tick } from "svelte";
import { net } from "./net.svelte.ts";

export type Value = { value?: unknown; quote?: string; why?: string };
/** What a sentence gave. An operation of the app's own that reads one answers the same. */
export type Got = { fields: Record<string, Value>; /** A model could read more of it. */ more?: boolean; /** None was there to. */ alone?: boolean };
export type Asked = { words: string; /** A model reads along. */ deep: boolean; /** What they put in themselves. */ has: Record<string, unknown> };

const same = (a: unknown, b: unknown) => a === b || JSON.stringify(a) === JSON.stringify(b);

export class Said<F extends Record<string, any>> {
  words = $state("");
  /** A model is at it. */
  reading = $state(false);
  alone = $state(false);
  #got = $state.raw<Record<string, Value>>({});
  #f: F;
  #read: (x: Asked) => Promise<Got>;
  #show: Partial<Record<keyof F, (v: any) => unknown>>;
  #start: F; // as the form was opened
  #put: F; // what stands there by us: anything else is theirs
  #fresh: boolean;
  #n = 0;
  #told: string | undefined; // the words that are read to the end
  #soon: ReturnType<typeof setTimeout> | undefined;
  #now: Promise<void> = Promise.resolve();

  /** show turns a value into what the field takes, such as cents into 1.200. fresh: it is something new, so what is assumed without a word stands there from the start; in what is there already nothing assumed takes the place of what stands. */
  constructor(f: F, read: (x: Asked) => Promise<Got>, { show = {}, fresh = true }: { show?: Partial<Record<keyof F, (v: any) => unknown>>; fresh?: boolean } = {}) {
    [this.#f, this.#read, this.#show, this.#fresh] = [f, read, show, fresh];
    this.#start = $state.snapshot(f) as F;
    this.#put = { ...this.#start };
    if (fresh) this.#now = this.#look(false);
  }

  #own = (k: string) => !same(this.#f[k], this.#put[k]);

  async #look(deep: boolean) {
    const mine = ++this.#n, words = this.words;
    this.reading = deep;
    try {
      const has = Object.fromEntries(Object.keys(this.#start).filter(this.#own).map((k) => [k, $state.snapshot(this.#f[k])]));
      const got = await this.#read({ words, deep, has });
      if (mine !== this.#n) return;
      for (const k of Object.keys(this.#start) as (keyof F & string)[]) {
        if (this.#own(k)) continue;
        const v = this.#fresh || got.fields[k]?.quote || !this.#start[k] ? got.fields[k] : undefined;
        this.#f[k] = this.#put[k] = (v ? (this.#show[k]?.(v.value) ?? v.value) : this.#start[k]) as F[typeof k];
      }
      [this.#got, this.alone] = [got.fields, !!got.alone];
      if (deep || !got.more) this.#told = words;
      else this.#soon = setTimeout(() => (this.#now = this.#look(true)), 700);
    } catch {
      if (mine === this.#n) [this.alone, this.#told] = [true, net.away ? undefined : words]; // the form is there to be filled in by hand
    } finally {
      if (mine === this.#n) this.reading = false;
    }
  }

  say(words: string) {
    this.words = words;
    clearTimeout(this.#soon);
    this.#n++; // an answer to other words comes too late
    this.reading = false;
    this.#soon = setTimeout(() => (this.#now = this.#look(false)), 220);
  }

  /** Everything they said has been read. Before the form is saved, and when they press Enter. */
  async done() {
    if (this.#told !== undefined && this.#told === this.words) return;
    clearTimeout(this.#soon);
    if (this.words.trim() || this.#told === undefined) this.#now = this.#look(true);
    await this.#now;
  }

  /** Before saving: all is read, and nothing it needs is missing. The browser says what does; the form carries novalidate, so that it does not say so too early. */
  async ready(form: HTMLFormElement) {
    await this.done();
    await tick();
    return form.reportValidity();
  }

  /** Why something stands in a field that nobody said; "" once they changed it. */
  why = (k: keyof F & string) => (this.#own(k) || (!this.#fresh && this.#start[k]) ? "" : (this.#got[k]?.why ?? ""));
  /** The reason, where only one thing was assumed: there is room to say it. */
  reason = $derived.by(() => {
    const l = Object.keys(this.#start).map(this.why).filter(Boolean);
    return l.length === 1 ? l[0] : "";
  });
  /** How many fields have something from their words. */
  read = $derived(Object.values(this.#got).filter((v) => v.quote).length);
  assumed = $derived.by(() => Object.keys(this.#start).filter((k) => this.#got[k]?.why && this.why(k)).length);
}
