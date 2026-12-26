// The way to the app's operations. Their types come from the app's own
// description (<app> openapi, then openapi-typescript), so a page that asks
// for something that is not there does not build:
//   export const api = ops<paths>();
//   await api.findCompanies({ q: "Müller" });
import { untrack } from "svelte";
import { orCopy } from "./copy.ts";
import { hold, keepFile, keptFile, keptURL, laters, whole } from "./later.svelte.ts";
import { upTo } from "./live.ts";
import { lost, reached } from "./net.svelte.ts";
import { doubt } from "./release.svelte.ts";
import { lang, t } from "./words.ts";

export { whole } from "./later.svelte.ts";

/** What did not work: what happened, why, and what helps. */
export class Fault extends Error {
  code: string;
  detail: string;
  next: string;
  raw: string;
  status: number;
  /** How many seconds ago the person signed in at most for this: they do it once more, then it goes through. 0: that is not why. */
  within: number;
  constructor(f: { error: string; code?: string; detail?: string; next?: string; raw?: string }, status = 0, within = 0) {
    super(f.error);
    this.code = f.code ?? "";
    this.detail = f.detail ?? "";
    this.next = f.next ?? "";
    this.raw = f.raw ?? "";
    this.status = status;
    this.within = within;
  }
}
export const asFault = (e: unknown): Fault =>
  e instanceof Fault
    ? e
    : new Fault({
        error: t("Das hat gerade nicht geklappt.", "That did not work just now."),
        code: "page",
        detail: t("Der Fehler liegt an der Seite, nicht an dir. Deine Daten sind in Ordnung.", "The mistake is in the page, not yours. Your data is fine."),
        next: t("Lade die Seite neu und versuch es noch einmal.", "Reload the page and try again."),
        raw: e instanceof Error ? e.message : String(e),
      });

const away = () => {
  lost();
  return new Fault({
    error: t("Ich erreiche den Server gerade nicht.", "I cannot reach the server right now."),
    code: "away",
    detail: t("Vielleicht ist das Internet weg, oder die App startet neu. Es geht nichts verloren.", "Maybe the internet is gone, or the app is restarting. Nothing is lost."),
    next: t("Versuch es gleich noch einmal.", "Try again in a moment."),
  });
};

/** Where one signs in and comes back to where one was. within: as a Fault has it. */
export const signInURL = (within = 0) =>
  "/auth/login?to=" + encodeURIComponent(location.pathname + location.search) + (within ? `&max_age=${Math.max(within - 300, 1)}` : ""); // a little less than allowed: a sign-in just good enough was just refused

async function answer(res: Response) {
  if (res.status === 401) {
    const f = (await res.json().catch(() => ({}))) as { error?: string; code?: string };
    if (f.error && f.code && f.code !== "sign-in") {
      reached();
      throw new Fault({ ...f, error: f.error }, 401, Number(/max_age="?(\d+)/.exec(res.headers.get("WWW-Authenticate") ?? "")?.[1] ?? 0));
    }
    // The session ended.
    location.href = signInURL();
    return new Promise<never>(() => {});
  }
  if (res.status === 204) return reached();
  const type = res.headers.get("Content-Type") ?? "";
  if (!type.includes("json")) throw away();
  const body = await res.json().catch(() => {
    throw away(); // the network went while it came
  });
  reached();
  if (!res.ok) {
    if (body.code === "no-such-operation" || body.code === "input") doubt();
    throw new Fault(body, res.status);
  }
  return body;
}

/** The act the last change made, for its undo. */
let act = 0;
export const lastAct = () => act;

/** One that may wait for a network (op.Later) answers undefined when it does. */
export async function call<O = unknown>(name: string, input: object = {}): Promise<O> {
  return untrack(() => name in laters()) ? ((await hold(name, input)) as O) : orCopy(post<O>(name, await whole(input)), name, input);
}
/** Asks the server itself. ms is how long to wait for its answer. */
export async function post<O = unknown>(name: string, input: object, headers: Record<string, string> = {}, ms = 0): Promise<O> {
  let res: Response;
  const body = JSON.stringify(input);
  try {
    // Who presses "Send" and closes the page at once has sent it. The browser takes no more than 64 KB along.
    const keepalive = body.length < 16_000 && !/^(get|find|list|look)/.test(name);
    res = await fetch("/api/" + name, { method: "POST", headers: { "Content-Type": "application/json", "X-Lang": lang, ...headers }, body, keepalive, signal: ms ? AbortSignal.timeout(ms) : null });
  } catch {
    throw away();
  }
  const out = (await answer(res)) as O;
  upTo(Number(res.headers.get("X-Said") ?? 0));
  act = Number(res.headers.get("X-Act") ?? 0);
  return out;
}

/** Reads what lies at an address, such as a file. What does not work is a Fault. */
export async function get(address: string, how: RequestInit = {}): Promise<Response> {
  let res: Response;
  try {
    res = await fetch(address, { ...how, headers: { "X-Lang": lang, ...how.headers } });
  } catch (e) {
    if (how.signal?.aborted) throw e; // whoever asked wants it no more, the network is fine
    throw away();
  }
  if (!res.ok) await answer(res);
  return res;
}

export type Uploaded = { id: number; name: string; mime: string; size: number };
export async function send<O>(to: string, file: Blob, name: string): Promise<O> {
  const f = new FormData();
  f.set("file", file, name);
  let res: Response;
  try {
    res = await fetch(to, { method: "POST", headers: { "X-Lang": lang }, body: f });
  } catch {
    throw away();
  }
  return (await answer(res)) as O;
}
/** Without a network the file waits on this device, where something of the app may wait too. */
export const upload = (file: File) =>
  send<Uploaded>("/api/files", file, file.name).catch(async (e: unknown) => {
    const kept = asFault(e).code === "away" ? await keepFile(file) : undefined;
    if (!kept) throw e;
    return kept;
  });
export const hear = async (sound: Blob) => (await send<{ text: string }>("/api/hear", sound, "said.webm")).text;
export const fileURL = (id: number) => (id < 0 ? keptURL(id) : `/api/files/${id}`);

const nameIn = (res: Response) => {
  const [, wide, plain] = /filename\*=utf-8''([^;]+)|filename="?([^";]+)/i.exec(res.headers.get("Content-Disposition") ?? "") ?? [];
  return wide ? decodeURIComponent(wide) : plain;
};
/** What a file is called, of which one knows only the number. */
export async function fileOf(id: number): Promise<Uploaded> {
  const kept = keptFile(id);
  if (kept) return kept;
  const res = await get(fileURL(id), { method: "HEAD" });
  return { id, name: nameIn(res) ?? "", mime: res.headers.get("Content-Type") ?? "", size: Number(res.headers.get("Content-Length") ?? 0) };
}

/** Where a read operation that answers a table lies as a file. */
export const tableURL = (name: string, input: object = {}, kind: "xlsx" | "csv" = "xlsx") => `/api/table/${name}.${kind}?in=${encodeURIComponent(JSON.stringify(input))}`;
/** Downloads it. Behind a button and not a link: what did not work is thrown, a link would show it raw. */
export async function download(name: string, input: object = {}, kind: "xlsx" | "csv" = "xlsx") {
  const res = await get(tableURL(name, input, kind));
  const a = document.createElement("a");
  a.href = URL.createObjectURL(await res.blob());
  a.download = nameIn(res) ?? `${name}.${kind}`;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 60_000);
}

type Body<P> = P extends { post: { requestBody: { content: { "application/json": infer B } } } } ? B : never;
type Answer<P> = P extends { post: { responses: { 200: { content: { "application/json": infer O } } } } } ? O : never;
/** One that may wait takes the moment it was done; it answers undefined while it does. */
type Waits<P> = P extends { post: { parameters: { header?: infer H } } } ? ([NonNullable<H>] extends [never] ? never : undefined) : never;
/** Every operation of an app as a function, from its generated paths. */
export type Ops<P> = { [K in keyof P as K extends `/api/${infer N}` ? N : never]: {} extends Body<P[K]> ? (input?: Body<P[K]>) => Promise<Answer<P[K]> | Waits<P[K]>> : (input: Body<P[K]>) => Promise<Answer<P[K]> | Waits<P[K]>> };
export function ops<P>(): Ops<P> {
  return new Proxy({}, { get: (_, name) => (typeof name === "string" ? (input?: object) => call(name, input) : undefined) }) as Ops<P>;
}
