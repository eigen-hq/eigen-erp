// Signing out, on this device and in the cell.
import { Fault } from "./api.ts";
import { clear, later, send } from "./later.svelte.ts";
import { draft } from "./draft.ts";
import { forget } from "./me.svelte.ts";
import { forgetPage } from "./release.svelte.ts";
import { wrong } from "./say.svelte.ts";
import { talk } from "./talk.svelte.ts";
import { t } from "./words.ts";

/** Set while the person is asked about what still waits (Away.svelte). */
export const leaving = $state<{ answer?: (go: boolean) => void }>({});

/** Signs out. What still waits here goes out first; what cannot, the person is asked about. */
export async function signOut() {
  await send();
  if (later.inputs.length) {
    const go = await new Promise<boolean>((done) => (leaving.answer = done));
    leaving.answer = undefined;
    if (!go) return;
  }
  let to = "/";
  try {
    to = ((await (await fetch("/auth/logout", { method: "POST", signal: AbortSignal.timeout(15_000) })).json()) as { to: string }).to;
  } catch {
    return wrong(new Fault({ error: t("Abmelden geht erst mit Netz.", "Signing out needs a connection."), code: "away", detail: t("Bis dahin bleibst du auf diesem Gerät angemeldet.", "Until then you stay signed in on this device."), next: t("Versuch es noch einmal, sobald du Netz hast.", "Try again as soon as you have one.") }));
  }
  talk.fresh();
  draft.clear();
  forget();
  void navigator.clearAppBadge?.();
  await clear().catch(() => {}); // a browser that keeps nothing
  await forgetPage().catch(() => {});
  location.href = to;
}
