// What a phone shares with the app (worker.js keeps it) and what a shortcut on
// its icon asks for: it lies in the line, ready to send. And whoever just said
// once more that it is them hears that it goes on.
import { tell, wrong } from "./say.svelte.ts";
import { talk } from "./talk.svelte.ts";
import { Fault } from "./api.ts";
import { t } from "./words.ts";

/** Once, when the app is there. */
export async function take() {
  const asked = new URLSearchParams(location.search), given = asked.get("given"), say = asked.get("say"), again = asked.has("signedin");
  if (given === null && say === null && !again) return;
  for (const k of ["given", "say", "signedin"]) asked.delete(k);
  history.replaceState(null, "", location.pathname + (asked.size ? `?${asked}` : "") + location.hash);
  if (again) tell(t("Du bist angemeldet. Mach es jetzt noch einmal, dann geht es.", "You are signed in. Do it once more now, and it goes through."));
  if (say !== null) return talk.begin(undefined, say);
  if (given === null) return;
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
