// Which page is open. Links are plain links; this takes them over, so the
// frame stays and only the page changes.
import { tick } from "svelte";
import { moves } from "./alive.ts";
import { ahead } from "./pages.svelte.ts";
import { pathOf } from "./prose.ts";
import { turn } from "./release.svelte.ts";

let path = $state(location.pathname);
let query = $state.raw(new URLSearchParams(location.search));
let part = $state(location.hash.slice(1));
let went = $state(0);
const kept = new Map<string, number>(); // where one was on a page, for the way back

export const at = {
  get path() {
    return path;
  },
  get query() {
    return query;
  },
  /** What follows the #: the part of a page that shows one at a time. */
  get part() {
    return part;
  },
  /** Grows whenever one goes somewhere, also within a page. */
  get went() {
    return went;
  },
};

let turns = 0;
async function show(url: URL, top: number) {
  const mine = ++turns, coming = ahead(url.pathname);
  if (coming) {
    // The page one leaves stays until the next one is here, unless that takes long.
    await Promise.race([coming, new Promise((done) => setTimeout(done, 400))]);
    if (mine !== turns) return;
  }
  const set = async () => {
    path = url.pathname;
    query = url.searchParams;
    part = url.hash.slice(1);
    await tick();
    const there = top || !part ? null : document.getElementById(part);
    there ? there.scrollIntoView() : scrollTo(0, top);
  };
  if (url.pathname === path || !document.startViewTransition || !moves()) return set();
  const root = document.documentElement;
  root.classList.add("turning");
  const v = document.startViewTransition(set);
  v.ready.catch(() => {});
  const over = () => root.classList.remove("turning");
  v.finished.then(over, over);
}

// What lies over the page has a step of its own in the browser's history, so
// the way back closes it and leaves the page as it is.
let shut: (() => void) | undefined, leaving: Promise<void> | undefined;
/** Something opens over the page. close closes it, however it comes to that; the answer does it from here. */
export function above(close: () => void): () => void {
  history.pushState({ over: true }, "", location.href);
  const mine = (shut = () => (close(), (shut = undefined)));
  return () => {
    if (shut !== mine) return;
    mine();
    leaving = new Promise((done) => addEventListener("popstate", () => ((leaving = undefined), done()), { once: true }));
    history.back();
  };
}

/** An app or an answer leads to a thing here by its ref: /to/company/12. A file is loaded beside the page. */
function led(url: URL): URL {
  if (url.origin !== location.origin || !url.pathname.startsWith("/to/")) return url;
  const ref = decodeURIComponent(url.pathname.slice(4)), to = pathOf(ref.startsWith("table/") ? ref + url.search : ref) ?? "/";
  if (!to.startsWith("/api/")) return new URL(to, url);
  setTimeout(() => location.assign(to)); // the page stays, it comes as a download
  return new URL(location.pathname.startsWith("/to/") ? "/" : location.href, url);
}

export function go(to: string, replace = false): Promise<void> {
  if (leaving) return leaving.then(() => go(to, replace));
  if (!replace) went++;
  // The page one goes to takes the step of what lay over this one.
  if (shut) shut(), (replace = true);
  const url = led(new URL(to, location.href));
  if (turn(url, replace)) return new Promise(() => {}); // the browser loads it as a whole
  kept.set(location.pathname, scrollY);
  history[replace ? "replaceState" : "pushState"](null, "", url);
  return show(url, 0);
}

/** On the page's root element. */
export function links(node: HTMLElement) {
  const click = (e: MouseEvent) => {
    if (e.defaultPrevented || e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    const a = (e.target as Element).closest("a");
    if (!a || a.target || a.hasAttribute("download") || a.origin !== location.origin || /^\/(api|auth)\//.test(a.pathname)) return;
    e.preventDefault();
    void go(a.href);
  };
  // Whoever is about to press gets the page sooner.
  const near = (e: Event) => {
    const a = (e.target as Element).closest?.("a");
    if (a && !a.target && a.origin === location.origin) void ahead(a.pathname);
  };
  const pop = () => {
    shut?.();
    // A step without another page is one that lay over this one.
    if (location.pathname !== path || new URLSearchParams(location.search).toString() !== query.toString()) went++, void show(new URL(location.href), kept.get(location.pathname) ?? 0);
    else if (location.hash.slice(1) !== part) (part = location.hash.slice(1)), void tick().then(() => scrollTo(0, kept.get(location.pathname) ?? 0));
  };
  history.scrollRestoration = "manual";
  node.addEventListener("click", click);
  const soon = ["pointerover", "pointerdown", "focusin"];
  for (const e of soon) node.addEventListener(e, near, { passive: true });
  addEventListener("popstate", pop);
  if (path.startsWith("/to/")) {
    history.replaceState(null, "", led(new URL(location.href)));
    path = location.pathname;
    query = new URLSearchParams(location.search);
  }
  return { destroy: () => (soon.forEach((e) => node.removeEventListener(e, near)), node.removeEventListener("click", click), removeEventListener("popstate", pop)) };
}
