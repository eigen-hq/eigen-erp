// Who is here and what works, asked once at the start.
import { call } from "./api.ts";
import { data } from "./data.svelte.ts";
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
  more: Record<string, any>;
};
/** In the app's root component. more is what the app adds to getMe. */
export const whoAmI = () =>
  data(async () => {
    const me = await call<Me>("getMe");
    inZone(me.zone);
    return me;
  }, ["kit_setting"]);
