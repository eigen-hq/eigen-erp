// Whether the server can be reached. Every answer says yes and every call
// that gets none says no: what the browser knows of the network is only a hint.
/** from: while the server is away, the time what the page shows is from. */
export const net = $state({ away: false, from: "" });
let heard = false;
/** A copy this device kept is on the page: it is from then (copy.ts). */
export const showing = (at: string) => void (net.from = net.from && net.from < at ? net.from : at);

const back = new Set<() => void>();
/** Called each time the server is there again. */
export const onBack = (f: () => void) => void back.add(f);

let next: ReturnType<typeof setTimeout> | undefined, turn: ReturnType<typeof setTimeout> | undefined;
let last = -Infinity, pause = 0;
export function reached() {
  heard = true;
  if (!net.away) return;
  net.away = false;
  net.from = "";
  clearTimeout(next);
  // Where one call finds no way while the others do, the page is not read again and again.
  const since = Date.now() - last;
  if (since > 60_000) pause = 0;
  turn = setTimeout(() => {
    last = Date.now();
    pause = Math.min(15_000, pause * 2 || 3000);
    back.forEach((f) => f());
  }, Math.max(0, pause - since));
}
export function lost() {
  if (net.away) return;
  net.away = true;
  if (heard) net.from = new Date().toISOString(); // up to now the page was true
  clearTimeout(turn);
  next = setTimeout(look, 5000);
}
async function look() {
  clearTimeout(next);
  const there = await fetch("/healthz", { cache: "no-store", signal: AbortSignal.timeout(5000) }).then((r) => r.ok, () => false);
  if (there) return reached();
  lost();
  clearTimeout(next);
  next = setTimeout(look, document.hidden ? 60_000 : 5000);
}
addEventListener("online", look);
addEventListener("offline", look);
document.addEventListener("visibilitychange", () => net.away && !document.hidden && void look());
