// Who is here and what works, asked once at the start.
import { untrack } from "svelte";
import { asFault, call } from "./api.ts";
import { data } from "./data.svelte.ts";
import { wake } from "./later.svelte.ts";
import { iam } from "./live.ts";
import { follow, inZone } from "./words.ts";

export type Me = {
  person: { sub: string; name: string; email: string; username: string; admin: boolean; groups: string[]; /** The language the platform knows for them. */ home?: string };
  app: string;
  title: string;
  version: string;
  company: string;
  zone: string;
  demo: boolean;
  model: boolean;
  /** Why the agent does nothing right now; missing while it works. */
  still?: { error: string; code: string; detail?: string; next?: string; raw?: string };
  speech: boolean;
  tools: boolean;
  /** People see each other's cards here and hand them on. */
  team: boolean;
  more: Record<string, any>;
};
export type Colleague = { sub: string; name: string; email?: string; admin?: boolean };
/** Who is signed in, once getMe answered. */
export const here = $state<{ me?: Me; team?: Colleague[] }>({});
/** Everyone who may open this app, asked when first needed. */
export const team = async () => (here.team ??= (await call<{ people: Colleague[] | null }>("listPeople")).people ?? []);

const KEY = "app.me";
/** Who was here last, for a page that opened without the server: with it someone else may have signed in since. */
function before(): Me | undefined {
  if (!document.querySelector('meta[name="kept"]')) return;
  try {
    return JSON.parse(localStorage.getItem(KEY) ?? "null") ?? undefined;
  } catch {
    return undefined;
  }
}
export const forget = () => localStorage.removeItem(KEY);

/** In the app's root component. more is what the app adds to getMe. */
export const whoAmI = () => {
  const took = (me: Me) => {
    inZone(me.zone);
    here.me = me;
    void wake();
    return me;
  };
  const me = data(() => {
    const asked = call<Me>("getMe").then((m) => {
      iam(m.person.sub);
      if (!here.me) follow(m.person.home);
      try {
        localStorage.setItem(KEY, JSON.stringify(m));
      } catch {
        // A browser that keeps nothing asks each time.
      }
      return took(m);
    });
    const old = untrack(() => here.me) ?? before();
    if (!old) return asked;
    // Who does not get an answer goes on as who they were; a late one still counts.
    const slow = new Promise<Me>((done) => setTimeout(() => done(old), 3000));
    return Promise.race([asked, slow]).then(
      (m) => (m === old && (took(m), void asked.then(me.set, () => {})), m),
      (e) => {
        if (asFault(e).code !== "away") throw e;
        return took(old);
      },
    );
  }, ["kit_setting"]);
  return me;
};
