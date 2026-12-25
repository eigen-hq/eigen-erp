<script lang="ts">
  // Around the whole app: it waits for who is here, and says so when the
  // server cannot be reached or the sign-in failed.
  import { untrack, type Snippet } from "svelte";
  import { Fault as Wrong } from "./api.ts";
  import Fault from "./Fault.svelte";
  import { take } from "./given.ts";
  import { whoAmI, type Me } from "./me.svelte.ts";
  import { begin } from "./release.svelte.ts";
  import { t } from "./words.ts";
  let { children }: { children: Snippet<[Me]> } = $props();

  // A sign-in that failed leaves its reason in a cookie: there was no page yet that could say it.
  const left = untrack(() => {
    if (!new URLSearchParams(location.search).has("fault")) return;
    // With https only this address can set the first name: another app of the company puts no words here.
    const c = document.cookie.split("; ").find((x) => x.startsWith(location.protocol === "https:" ? "__Host-fault=" : "fault="))?.split("=")[1];
    try {
      const raw = Uint8Array.from(atob((c ?? "").replaceAll("-", "+").replaceAll("_", "/")), (x) => x.charCodeAt(0));
      return new Wrong(JSON.parse(new TextDecoder().decode(raw)));
    } catch {
      return new Wrong({ error: t("Die Anmeldung hat nicht geklappt.", "The sign-in did not work.") });
    }
  });
  const me = left ? undefined : whoAmI();
  begin();
  $effect(() => void (me?.value && take()));
</script>

{#if left}<div class="mid"><Fault fault={left}><a class="b p" href="/auth/login">{t("Noch einmal anmelden", "Sign in again")}</a></Fault></div>
{:else if me?.value}{@render children(me.value)}
{:else if me?.fault}<div class="mid"><Fault fault={me.fault} again={me.again} /></div>{/if}

<style>
  .mid {
    display: grid;
    place-items: center;
    min-height: 100vh;
    padding: 24px;
    background: var(--bg-page);
  }
</style>
