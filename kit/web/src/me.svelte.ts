// Who is here and what works, asked once at the start.
import { call } from "./api.ts";
import { data } from "./data.svelte.ts";
import { iam } from "./live.ts";
import { inZone } from "./words.ts";

export type Me = {
  person: { sub: string; name: string; email: string; username: string; admin: boolean; groups: string[] };
  app: string;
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

/** In the app's root component. more is what the app adds to getMe. */
export const whoAmI = () =>
  data(async () => {
    const me = await call<Me>("getMe");
    inZone(me.zone);
    iam(me.person.sub);
    here.me = me;
    return me;
  }, ["kit_setting"]);
