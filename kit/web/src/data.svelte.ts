// What a page shows stays true by itself: the server says which tables
// changed, and whoever shows something of them reads it again.
import { asFault, type Fault } from "./api.ts";
import { open, reach, type Hear } from "./live.ts";
import { onBack } from "./net.svelte.ts";
import { look } from "./release.svelte.ts";

type Changed = { act?: number; tables: string[]; ref?: string };
export type TalkEvent = { talk: number; kind: "text" | "again" | "step" | "fault" | "done"; text?: string; steps?: { op: string; title: string; ok: boolean }[]; cards?: number[]; fault?: { error: string; code: string; detail?: string; next?: string; raw?: string } };

const changed = new Set<(c: Changed) => void>();
const talked = new Set<(e: TalkEvent) => void>();
const back = new Set<() => void>();
const hear: Hear = {
  news: (name, data) => (name === "changed" ? changed.forEach((f) => f(data as Changed)) : talked.forEach((f) => f(data as TalkEvent))),
  back: () => (look(), back.forEach((f) => f())),
};
onBack(() => (hear.back(), reach()));

/** Hears the agent's talk while a component is there; again is for after a gap. */
export function onTalk(f: (e: TalkEvent) => void, again?: () => void) {
  $effect(() => {
    open(hear);
    talked.add(f);
    if (again) back.add(again);
    return () => (talked.delete(f), void (again && back.delete(again)));
  });
}
/** Hears any change to these tables while a component is there, also after a gap. ref is what it was about, as far as this person may know. */
export function onChange(tables: string[], f: (ref?: string) => void) {
  $effect(() => {
    open(hear);
    const c = (x: Changed) => x.tables.some((t) => tables.includes(t)) && f(x.ref);
    const b = () => f();
    changed.add(c);
    back.add(b);
    return () => (changed.delete(c), void back.delete(b));
  });
}

export type Data<T> = { readonly value: T | undefined; readonly fault: Fault | undefined; again(): Promise<void>; set(v: T): void };

/**
 * Reads something and keeps it true: again when what read depends on changes,
 * and when one of these tables changes. What is shown stays until the new is there.
 */
export function data<T>(read: () => Promise<T>, tables: string[] = []): Data<T> {
  let value = $state.raw<T>(), fault = $state.raw<Fault>(), n = 0;
  const run = async (p: Promise<T>) => {
    const mine = ++n;
    try {
      const v = await p;
      if (mine === n) (value = v), (fault = undefined);
    } catch (e) {
      if (mine === n) fault = asFault(e);
    }
  };
  const again = () => run(read());
  $effect(() => {
    void run(read());
  });
  let due: ReturnType<typeof setTimeout> | undefined;
  onChange(tables, () => {
    clearTimeout(due);
    due = setTimeout(again, 60); // a burst of changes is one look
  });
  return {
    get value() {
      return value;
    },
    get fault() {
      return fault;
    },
    again,
    set: (v) => (n++, (value = v)),
  };
}
