// What a person does without a network waits on their device and goes out by
// itself, in order and once. The app marks which operations may (op.Later);
// getMe names them. Each input is written down before it is sent, so nothing
// is lost when the network goes in the middle, or the app is closed.
import { asFault, Fault, post, send as give, type Uploaded } from "./api.ts";
import { tidy } from "./copy.ts";
import { draft } from "./draft.ts";
import { all, drop, put } from "./kept.ts";
import { here } from "./me.svelte.ts";
import { net, onBack } from "./net.svelte.ts";
import { hush, tell } from "./say.svelte.ts";
import { talk } from "./talk.svelte.ts";
import { t } from "./words.ts";

/** An input the server does not have yet. card: the prepared step it settles. wrong: it was refused, and why. */
export type Input = { id: number; key: string; sub: string; op: string; input: Record<string, unknown>; at: string; card?: number; wrong?: { error: string; code: string; detail: string; next: string; raw: string } };
/** A file that was taken without a network. real: its number, once the server has it. */
type Kept = { id: number; sub: string; at: string; file?: File; real?: number };

/** Which operations may wait, with their names for people. */
export const laters = (): Record<string, string> => here.me?.more?.later ?? {};
const me = () => here.me?.person.sub ?? "";

class Later {
  /** This person's inputs on this device, oldest first. */
  inputs = $state.raw<Input[]>([]);
  /** Those of them that were refused. */
  get refused() {
    return this.inputs.filter((x) => x.wrong);
  }
  /** Cards whose yes just arrived: the page may not have heard yet. */
  arrived = $state.raw<number[]>([]);
  /** Whether this prepared step has its yes, though the page or even the server does not know yet: it is off the desk. */
  settled(card: number) {
    return this.arrived.includes(card) || this.inputs.some((x) => x.card === card && !x.wrong);
  }
  async drop(x: Input) {
    await drop("inputs", x.id);
    await read();
  }
  /** Puts back what was dropped, or tries again what was refused. */
  async again({ wrong: _, ...x }: Input) {
    await put("inputs", x);
    await send();
  }
}
export const later = new Later();

let files = new Map<number, Kept>();
/** The other tabs show the same. */
const wire = "BroadcastChannel" in self ? new BroadcastChannel("later") : undefined;
if (wire) wire.onmessage = () => void read(false);
async function read(changed = true) {
  const mine = <T extends { sub: string }>(xs: T[]) => xs.filter((x) => x.sub === me());
  later.inputs = mine(await all<Input>("inputs"));
  files = new Map(mine(await all<Kept>("files")).map((f) => [f.id, f]));
  if (changed) wire?.postMessage("");
}

/** Once it is known who is here: what waited from before goes out. */
export async function wake() {
  await read(false).catch(() => {}); // a browser that keeps nothing
  draft.clear(draft.stale());
  void tidy().catch(() => {});
  for (const f of files.values()) if (Date.parse(f.at) < Date.now() - 15 * 86_400_000) void drop("files", f.id);
  if (later.inputs.length) await send();
}
onBack(() => void send());

const hex = (n: number) => [...crypto.getRandomValues(new Uint8Array(n))].map((b) => b.toString(16).padStart(2, "0")).join("");
/** Whoever waits for an answer right now, by the input's number. */
const asked = new Map<number, (r: { out?: unknown; wrong?: Fault }) => void>();

let card = 0;
/** What f asks for is the yes to this card. */
export function forCard<T>(id: number, f: () => T): T {
  card = id;
  try {
    return f();
  } finally {
    card = 0;
  }
}

let told = 0;
/** Does an operation that may wait. Undefined: it waits, and the person was told. */
export async function hold(op: string, input: object): Promise<unknown> {
  const x = { key: hex(16), sub: me(), op, input: JSON.parse(JSON.stringify(input)), at: new Date().toISOString(), ...(card ? { card } : {}) };
  let id = 0;
  try {
    id = await put("inputs", x);
    await read();
  } catch {
    return post(op, input); // a browser that keeps nothing
  }
  const r = await new Promise<{ out?: unknown; wrong?: Fault } | undefined>((done) => {
    asked.set(id, done);
    void send().then(() => done(undefined));
    // A network that is there and carries nothing: nobody looks at a button for that long.
    setTimeout(() => done(undefined), net.away ? 0 : 3000);
  });
  asked.delete(id);
  if (r?.wrong) throw r.wrong;
  if (r) return r.out;
  if (!later.inputs.some((i) => i.id === id)) return undefined; // another tab sent it
  hush(told);
  told = tell(t("Gemerkt. Geht raus, sobald du Netz hast.", "Kept. It goes out as soon as you have a connection."));
  return undefined;
}

let under: Promise<void> = Promise.resolve();
/** Sends what waits, one after the other, in one tab at a time. */
export const send = () => (under = under.then(async () => void (await ("locks" in navigator ? navigator.locks.request("later", pass) : pass()))).catch(() => {}));

async function pass() {
  const sent: Input[] = [];
  for (;;) {
    await read();
    const x = later.inputs.find((i) => !i.wrong);
    if (!x) break;
    try {
      const input = await whole(x.input);
      if (input !== x.input) await put("inputs", { ...x, input });
      const out = await post(x.op, input, { "Idempotency-Key": x.key, "X-At": x.at, "X-Now": new Date().toISOString(), "X-For": x.sub }, 10_000);
      if (x.card) (later.arrived = [...later.arrived, x.card]), setTimeout(() => (later.arrived = later.arrived.filter((c) => c !== x.card)), 2500);
      await drop("inputs", x.id);
      const done = asked.get(x.id);
      done ? done({ out }) : sent.push(x);
    } catch (e) {
      const wrong = asFault(e);
      if (wrong.code === "away" || wrong.status > 500 || wrong.code === "someone-else") break;
      const done = asked.get(x.id);
      if (done) await drop("inputs", x.id), done({ wrong });
      else await put("inputs", { ...x, wrong: { error: wrong.message, code: wrong.code, detail: wrong.detail, next: wrong.next, raw: wrong.raw } });
    }
  }
  await read();
  if (!sent.length) return;
  hush(told);
  if (sent.some((x) => x.op === "sayLater")) talk.arrived();
  else tell(sent.length === 1 ? t("Deine Eingabe ist angekommen.", "Your input arrived.") : t(`${sent.length} Eingaben sind angekommen.`, `${sent.length} inputs arrived.`));
}

/** Takes a file without a network, where the app has something that may wait: a number below zero stands for it. */
export async function keepFile(file: File): Promise<Uploaded | undefined> {
  if (!Object.keys(laters()).length) return;
  const id = -crypto.getRandomValues(new Uint32Array(1))[0]! - 1;
  try {
    await put("files", { id, sub: me(), at: new Date().toISOString(), file } satisfies Kept);
    await read();
  } catch {
    return;
  }
  return { id, name: file.name, mime: file.type, size: file.size };
}
const urls = new Map<number, string>();
/** Where a file lies that only this device has. */
export function keptURL(id: number): string {
  const f = files.get(id);
  if (f?.real) return `/api/files/${f.real}`;
  if (!urls.has(id) && f?.file) urls.set(id, URL.createObjectURL(f.file));
  return urls.get(id) ?? "";
}
/** What such a file is, while only this device has it. */
export function keptFile(id: number): Uploaded | undefined {
  const f = files.get(id)?.file;
  return f && { id, name: f.name, mime: f.type, size: f.size };
}
/** An input with the files it speaks of at the server, and their real numbers in it. */
export async function whole<T>(v: T): Promise<T> {
  if (!files.size) return v;
  if (typeof v === "number") {
    const f = files.get(v);
    if (!f) return v;
    if (!f.real) {
      f.real = (await give<Uploaded>("/api/files", f.file!, f.file!.name)).id;
      await put("files", { id: f.id, sub: f.sub, at: f.at, real: f.real } satisfies Kept);
    }
    return f.real as T;
  }
  if (!v || typeof v !== "object") return v;
  const old = Object.entries(v), now = await Promise.all(old.map(([, x]) => whole(x)));
  if (now.every((x, i) => x === old[i]![1])) return v;
  return (Array.isArray(v) ? now : Object.fromEntries(old.map(([k], i) => [k, now[i]]))) as T;
}

/** For signing out: nothing of this person stays here. */
export async function clear() {
  for (const x of later.inputs) await drop("inputs", x.id);
  for (const f of files.values()) await drop("files", f.id);
  await read();
}
