// The page on this device: a worker (kit/app/worker.js) keeps it, so that it
// opens without a network. When the server has a new release, the page changes
// over the next time the person goes to another page of the app. It says so
// only where something of the old one no longer works.
import { talk } from "./talk.svelte.ts";
import { net } from "./net.svelte.ts";

const mine = document.querySelector<HTMLMetaElement>('meta[name="release"]')?.content;
/** ready: the server has a newer page. broken: this one no longer works with it. */
export const release = $state({ ready: false, broken: false });

let worker: ServiceWorkerRegistration | undefined;
/** After the server was away it may be a newer one (data.svelte.ts). */
export const look = () => void worker?.update().catch(() => {});

/** Once, when the app starts. */
export function begin() {
  if (!mine || !("serviceWorker" in navigator)) return; // under `npm run dev` there is none
  navigator.serviceWorker.addEventListener("message", (e: MessageEvent<{ release?: string }>) => (release.ready = !!e.data.release && e.data.release !== mine));
  void navigator.serviceWorker.register("/sw.js", { updateViaCache: "none" }).then((r) => (worker = r), () => {});
  let left = Date.now();
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) return void (left = Date.now());
    if (release.ready && Date.now() - left > 5 * 60_000 && !busy("textarea, input:not([type=checkbox], [type=radio], [type=file]), [role=dialog]")) location.reload();
    else look();
  });
  addEventListener("vite:preloadError", () => !net.away && (release.broken = true));
}
/** The server refused something this page asked for: is it a newer one? */
export function doubt() {
  if (release.ready) release.broken = true;
}

/** Whether the person would lose something they wrote, or are in the middle of. */
const busy = (where: string) => talk.busy || talk.open || talk.files.length > 0 || [...document.querySelectorAll<HTMLInputElement>(where)].some((x) => x.value !== "");

/** Goes there as the new page, if there is one. */
export function turn(url: URL, replace: boolean): boolean {
  if (!release.ready || net.away || url.pathname === location.pathname || busy(".dock textarea")) return false;
  replace ? location.replace(url) : location.assign(url);
  return true;
}

/** For signing out: the device keeps no page any more. */
export async function forgetPage() {
  await worker?.unregister();
  for (const name of await caches.keys()) await caches.delete(name);
}
