// Which page is open. Links are plain links; this takes them over, so the
// frame stays and only the page changes.
import { tick } from "svelte";
import { moves } from "./alive.ts";
import { pathOf } from "./prose.ts";

let path = $state(location.pathname);
let query = $state.raw(new URLSearchParams(location.search));
const kept = new Map<string, number>(); // where one was on a page, for the way back

export const at = {
  get path() {
    return path;
  },
  get query() {
    return query;
  },
};

async function show(url: URL, top: number) {
  const set = async () => {
    path = url.pathname;
    query = url.searchParams;
    await tick();
    scrollTo(0, top);
  };
  if (url.pathname === path || !document.startViewTransition || !moves()) return set();
  const root = document.documentElement;
  root.classList.add("turning");
  const v = document.startViewTransition(set);
  v.ready.catch(() => {});
  const over = () => root.classList.remove("turning");
  v.finished.then(over, over);
}

export function go(to: string, replace = false) {
  const url = new URL(to, location.href);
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
  const pop = () => void show(new URL(location.href), kept.get(location.pathname) ?? 0);
  history.scrollRestoration = "manual";
  node.addEventListener("click", click);
  addEventListener("popstate", pop);
  // Another app leads to a thing here by its ref: /to/company/12.
  if (path.startsWith("/to/")) {
    history.replaceState(null, "", pathOf(decodeURIComponent(path.slice(4))) ?? "/");
    path = location.pathname;
    query = new URLSearchParams(location.search);
  }
  return { destroy: () => (node.removeEventListener("click", click), removeEventListener("popstate", pop)) };
}
