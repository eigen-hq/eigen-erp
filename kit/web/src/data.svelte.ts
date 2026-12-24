// What a page shows stays true by itself: the server says which tables
// changed, and whoever shows something of them reads it again.
import { asFault, type Fault } from "./api.ts";

type Changed = { act: number; tables: string[]; ref?: string };
export type TalkEvent = { talk: number; kind: "text" | "step" | "fault" | "done"; text?: string; steps?: { op: string; title: string; ok: boolean }[]; cards?: number[]; fault?: { error: string; code: string; detail?: string; next?: string; raw?: string } };

const changed = new Set<(c: Changed) => void>();
const talked = new Set<(e: TalkEvent) => void>();
const back = new Set<() => void>();
let source: EventSource | undefined;

function open() {
  if (source) return;
  source = new EventSource("/api/live");
  let first = true;
  source.addEventListener("hello", () => {
    // Back after a gap: whatever changed meanwhile was not heard.
    if (!first) back.forEach((f) => f());
    first = false;
  });
  source.addEventListener("changed", (e) => {
    const c = JSON.parse((e as MessageEvent<string>).data) as Changed;
    changed.forEach((f) => f(c));
  });
  source.addEventListener("talk", (e) => {
    const c = JSON.parse((e as MessageEvent<string>).data) as TalkEvent;
    talked.forEach((f) => f(c));
  });
}
addEventListener("pagehide", () => (source?.close(), (source = undefined)));
addEventListener("pageshow", (e) => e.persisted && (open(), back.forEach((f) => f())));

/** Hears the agent's talk while a component is there. */
export function onTalk(f: (e: TalkEvent) => void) {
  $effect(() => {
    open();
    talked.add(f);
    return () => void talked.delete(f);
  });
}
/** Hears any change to these tables while a component is there; also after a gap. */
export function onChange(tables: string[], f: () => void) {
  $effect(() => {
    open();
    const c = (x: Changed) => x.tables.some((t) => tables.includes(t)) && f();
    changed.add(c);
    back.add(f);
    return () => (changed.delete(c), void back.delete(f));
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
