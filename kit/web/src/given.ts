// What a phone shares with the app (worker.js keeps it) and what a shortcut on
// its icon asks for: it lies in the line, ready to send.
import { wrong } from "./say.svelte.ts";
import { talk } from "./talk.svelte.ts";
import { Fault } from "./api.ts";
import { t } from "./words.ts";

/** Once, when the app is there. */
export async function take() {
  const asked = new URLSearchParams(location.search), given = asked.get("given"), say = asked.get("say");
  if (given === null && say === null) return;
  asked.delete("given"), asked.delete("say");
  history.replaceState(null, "", location.pathname + (asked.size ? `?${asked}` : "") + location.hash);
  if (say !== null) return talk.begin(undefined, say);
  const box = "caches" in window ? await caches.open("given") : undefined;
  const all = (await box?.keys()) ?? [], files: File[] = [];
  let words = "";
  for (const r of all) {
    const x = (await box!.match(r))!, name = x.headers.get("X-Name");
    if (name === null) words = await x.text();
    else files.push(new File([await x.blob()], decodeURIComponent(name) || t("Datei", "File"), { type: x.headers.get("Content-Type") ?? "" }));
  }
  if ("caches" in window) await caches.delete("given");
  if (!all.length) return wrong(new Fault({ error: t("Das ist nicht angekommen.", "That did not arrive."), next: t("Teil es bitte noch einmal.", "Please share it once more.") }));
  talk.begin(undefined, words);
  await talk.take(files);
}
