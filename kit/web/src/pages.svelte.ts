// The pages of an app by their address. One nobody has opened yet is not loaded: the first opening
// brings the frame and the page one is on. The next one comes while the finger is still on its link.
import type { Component } from "svelte";
import { net } from "./net.svelte.ts";

type Page = Component<any>;
type Lazy = { load: () => Promise<{ default: Page }> };
/** A page that is loaded when somebody goes there: lazy(() => import("./pages/Deals.svelte")). */
export const lazy = (load: Lazy["load"]): Lazy => ({ load });

let ways: { at: string; way: RegExp; load?: Lazy["load"] }[] = [];
const here = $state<Record<string, Page>>({}), lost = $state<Record<string, boolean>>({});
const coming = new Map<string, Promise<void>>();

/** Which page stands where. ":id" is a number the page gets as its id, "*" at the end is everything that begins so. */
export function pages(list: Record<string, Page | Lazy>) {
  ways = Object.entries(list).map(([at, p]) => {
    if (!("load" in p)) here[at] = p;
    return { at, way: new RegExp(`^${at.replace(/[.+]/g, "\\$&").replace(":id", "(\\d+)").replace(/\*$/, ".*")}$`), load: "load" in p ? p.load : undefined };
  });
  void ahead(location.pathname);
}

/** The page at this address, undefined where there is none. */
export function pageAt(path: string) {
  for (const w of ways) {
    const m = w.way.exec(path);
    if (m) return { page: here[w.at], id: m[1] ? Number(m[1]) : undefined, lost: !!lost[w.at] };
  }
}

/** Loads the page of this address. Nothing to wait for: undefined. */
export function ahead(path: string): Promise<void> | undefined {
  const w = ways.find((w) => w.way.test(path));
  if (!w?.load || here[w.at]) return;
  let c = coming.get(w.at);
  if (!c) {
    const load = w.load;
    c = load().then(
      (m) => ((here[w.at] = m.default), (lost[w.at] = false)),
      () => ((lost[w.at] = true), undefined),
    ).then(() => void coming.delete(w.at));
    coming.set(w.at, c);
  }
  return c;
}

// The server has a newer release and no longer the file of the old one: the page opens anew, at the same
// address. Once only, so that a server that lost the file does not turn it in circles.
const KEY = "app.anew";
/** Opens the page anew if that can help. false: it did already. */
export function anew(): boolean {
  if (net.away || sessionStorage.getItem(KEY) === location.pathname) return false;
  sessionStorage.setItem(KEY, location.pathname);
  location.reload();
  return true;
}
/** The page is here: the next one may try again. */
export const arrivedAt = () => sessionStorage.removeItem(KEY);
