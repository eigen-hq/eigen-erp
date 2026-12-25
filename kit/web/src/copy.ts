// What stays readable without a network: the app names the few answers a person
// needs on the way (keep), and this device has a copy of exactly those, with
// the time they are from. Where no answer comes, the copy stands in. They go
// when the person signs out, when somebody else signs in, and after some days.
import { post } from "./api.ts";
import { here } from "./me.svelte.ts";
import { lost, net, showing } from "./net.svelte.ts";

const BOX = "copies", days = 3 * 86_400_000, fresh = 10 * 60_000;
const can = "caches" in globalThis;
const place = (name: string, input: object) => `/copy/${encodeURIComponent(here.me?.person.sub ?? "")}/${name}?${encodeURIComponent(JSON.stringify(input))}`;
const from = (r: Response) => Date.parse(r.headers.get("X-At") ?? "");

export type Wanted = [name: string, input: object, /** The answer, where the page has it already. */ now?: unknown];
let turn = 0;
/** Keeps copies of these answers and of no others. What is some minutes old is asked again. */
export async function keep(wanted: Wanted[]) {
  const mine = ++turn;
  if (!can || net.away) return;
  try {
    const box = await caches.open(BOX), places = new Set(wanted.map(([name, input]) => new URL(place(name, input), location.href).href));
    for (const r of await box.keys()) if (!places.has(r.url)) await box.delete(r);
    for (const [name, input, now] of wanted) {
      const at = place(name, input), old = now === undefined ? await box.match(at) : undefined;
      if (old && Date.now() - from(old) < fresh) continue;
      const v = now ?? (await post(name, input).catch(() => undefined));
      if (mine !== turn || net.away) return;
      if (v !== undefined) await box.put(at, new Response(JSON.stringify(v), { headers: { "Content-Type": "application/json", "X-At": new Date().toISOString() } }));
    }
  } catch {
    // A browser that keeps nothing, or has no room.
  }
}

/** The answer, or the copy of it where none comes. */
export async function orCopy<O>(asked: Promise<O>, name: string, input: object): Promise<O> {
  let w: ReturnType<typeof setTimeout> | undefined, broken: { code?: string } | undefined;
  const slow = new Promise<typeof orCopy>((done) => (w = setTimeout(() => done(orCopy), 5000)));
  const first = await Promise.race([asked, slow]).catch((e) => ((broken = e), orCopy));
  clearTimeout(w);
  if (first !== orCopy) return first as O;
  if (!can || (broken && broken.code !== "away")) return asked;
  const r = await caches.open(BOX).then((box) => box.match(place(name, input))).catch(() => undefined);
  if (!r || Date.now() - from(r) > days) return asked;
  asked.catch(() => {});
  lost();
  showing(r.headers.get("X-At")!);
  return (await r.json()) as O;
}

/** At the start: nobody finds here what somebody else read, or what is old. */
export async function tidy() {
  if (!can || !(await caches.has(BOX))) return;
  const box = await caches.open(BOX), mine = `/copy/${encodeURIComponent(here.me?.person.sub ?? "")}/`;
  for (const r of await box.keys()) if (!new URL(r.url).pathname.startsWith(mine) || Date.now() - from((await box.match(r))!) > days) await box.delete(r);
}
