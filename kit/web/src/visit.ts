// What a page for visitors stands on, people without an account (kit/app/visit.go): the look in their
// system's tone, the company, and the way to the app. Nothing of the signed-in frame comes along, and
// nothing is kept in their browser unless they choose a language.
import "@cell/ui/base.css";
import { derive } from "@cell/ui/derive";
import { clean } from "@cell/ui/knobs";
import "@fontsource-variable/plus-jakarta-sans";
import { Fault } from "./api.ts";
import "./app.css";
import { lang, say, t, type T } from "./words.ts";

/** The company as the server wrote it into the page; fault and kept after a form of another website that did not get through (app.Form). */
export type House = { company: string; title: T; logo: boolean; website: string; privacy: string; imprint: string; fault?: ConstructorParameters<typeof Fault>[0]; kept?: Record<string, string> };
export const house: House = { company: "", title: { de: "", en: "" }, logo: false, website: "", privacy: "", imprint: "", ...JSON.parse(document.getElementById("house")?.textContent || "{}") };

/** The page stands in a frame on another website. */
export const framed = window.parent !== window;

const dark = matchMedia("(prefers-color-scheme: dark)"), root = document.documentElement;
function paint() {
  const look = derive(clean(null), dark.matches);
  for (const [k, v] of Object.entries(look.vars)) root.style.setProperty(k, String(v));
  for (const [k, v] of Object.entries(look.flags)) root.dataset[k] = String(v);
  root.toggleAttribute("data-lv", look.flags.live !== "0");
  root.style.colorScheme = dark.matches ? "dark" : "light";
}
dark.addEventListener("change", paint);
paint();
root.lang = lang;
document.title = [say(house.title), house.company].filter(Boolean).join(" | ");

const broken = (raw: string) =>
  new Fault({
    error: t("Das hat gerade nicht geklappt.", "That did not work just now."),
    code: "page",
    detail: t("Der Fehler liegt bei uns.", "The mistake is ours."),
    next: t("Bitte die Seite neu laden und noch einmal versuchen.", "Please reload the page and try again."),
    raw,
  });
/** Anything that went wrong, in words for a visitor. */
export const asFault = (e: unknown): Fault => (e instanceof Fault ? e : broken(e instanceof Error ? e.message : String(e)));

/** Calls an address the app opened with app.Visit: with input it sends it, without it only looks. What does not work is a Fault. */
export async function visit<O = unknown>(address: string, input?: object): Promise<O> {
  let res: Response, out;
  try {
    res = await fetch(address, { headers: { "X-Lang": lang, ...(input && { "Content-Type": "application/json" }) }, ...(input && { method: "POST", body: JSON.stringify(input) }) });
    out = await res.json();
  } catch {
    throw new Fault({
      error: t("Die Verbindung ist gerade weg.", "The connection is gone right now."),
      code: "away",
      detail: t("Was hier steht, bleibt stehen.", "What is written here stays."),
      next: t("Bitte gleich noch einmal versuchen.", "Please try again in a moment."),
    });
  }
  if (!res.ok) throw new Fault(out, res.status);
  return out as O;
}
