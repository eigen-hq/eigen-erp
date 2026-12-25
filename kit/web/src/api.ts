// The way to the app's operations. Their types come from the app's own
// description (<app> openapi, then openapi-typescript), so a page that asks
// for something that is not there does not build:
//   export const api = ops<paths>();
//   await api.findCompanies({ q: "Müller" });
import { lang, t } from "./words.ts";

/** What did not work: what happened, why, and what helps. */
export class Fault extends Error {
  code: string;
  detail: string;
  next: string;
  raw: string;
  status: number;
  constructor(f: { error: string; code?: string; detail?: string; next?: string; raw?: string }, status = 0) {
    super(f.error);
    this.code = f.code ?? "";
    this.detail = f.detail ?? "";
    this.next = f.next ?? "";
    this.raw = f.raw ?? "";
    this.status = status;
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

const away = () =>
  new Fault({
    error: t("Ich erreiche den Server gerade nicht.", "I cannot reach the server right now."),
    code: "away",
    detail: t("Vielleicht ist das Internet weg, oder die App startet neu. Es geht nichts verloren.", "Maybe the internet is gone, or the app is restarting. Nothing is lost."),
    next: t("Versuch es gleich noch einmal.", "Try again in a moment."),
  });

async function answer(res: Response) {
  if (res.status === 401) {
    // The session ended: sign in and come back to where one was.
    location.href = "/auth/login?to=" + encodeURIComponent(location.pathname + location.search);
    return new Promise<never>(() => {});
  }
  const type = res.headers.get("Content-Type") ?? "";
  if (!type.includes("json")) throw away();
  const body = await res.json();
  if (!res.ok) throw new Fault(body, res.status);
  return body;
}

/** The act the last change made, for its undo. */
let act = 0;
export const lastAct = () => act;

export async function call<O = unknown>(name: string, input: object = {}): Promise<O> {
  let res: Response;
  try {
    res = await fetch("/api/" + name, { method: "POST", headers: { "Content-Type": "application/json", "X-Lang": lang }, body: JSON.stringify(input) });
  } catch {
    throw away();
  }
  const out = (await answer(res)) as O;
  act = Number(res.headers.get("X-Act") ?? 0);
  return out;
}

/** Reads what lies at an address, such as a file. What does not work is a Fault. */
export async function get(address: string, how: RequestInit = {}): Promise<Response> {
  let res: Response;
  try {
    res = await fetch(address, { ...how, headers: { "X-Lang": lang, ...how.headers } });
  } catch {
    throw away();
  }
  if (!res.ok) await answer(res);
  return res;
}

export type Uploaded = { id: number; name: string; mime: string; size: number };
async function send<O>(to: string, file: Blob, name: string): Promise<O> {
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
export const upload = (file: File) => send<Uploaded>("/api/files", file, file.name);
export const hear = async (sound: Blob) => (await send<{ text: string }>("/api/hear", sound, "said.webm")).text;
export const fileURL = (id: number) => `/api/files/${id}`;

/** Where a read operation that answers a table lies as a file. */
export const tableURL = (name: string, input: object = {}, kind: "xlsx" | "csv" = "xlsx") => `/api/table/${name}.${kind}?in=${encodeURIComponent(JSON.stringify(input))}`;
/** Downloads it. Behind a button and not a link: what did not work is thrown, a link would show it raw. */
export async function download(name: string, input: object = {}, kind: "xlsx" | "csv" = "xlsx") {
  const res = await get(tableURL(name, input, kind));
  const [, wide, plain] = /filename\*=utf-8''([^;]+)|filename="?([^";]+)/i.exec(res.headers.get("Content-Disposition") ?? "") ?? [];
  const a = document.createElement("a");
  a.href = URL.createObjectURL(await res.blob());
  a.download = wide ? decodeURIComponent(wide) : (plain ?? `${name}.${kind}`);
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 60_000);
}

type Body<P> = P extends { post: { requestBody: { content: { "application/json": infer B } } } } ? B : never;
type Answer<P> = P extends { post: { responses: { 200: { content: { "application/json": infer O } } } } } ? O : never;
/** Every operation of an app as a function, from its generated paths. */
export type Ops<P> = { [K in keyof P as K extends `/api/${infer N}` ? N : never]: {} extends Body<P[K]> ? (input?: Body<P[K]>) => Promise<Answer<P[K]>> : (input: Body<P[K]>) => Promise<Answer<P[K]>> };
export function ops<P>(): Ops<P> {
  return new Proxy({}, { get: (_, name) => (typeof name === "string" ? (input?: object) => call(name, input) : undefined) }) as Ops<P>;
}
