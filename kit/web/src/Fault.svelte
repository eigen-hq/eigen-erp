<script lang="ts">
  // What did not work, as the console says it: the agent's face, what
  // happened, why, and one way out as the button. Raw text one click deeper.
  import Mascot from "@cell/ui/Mascot.svelte";
  import type { Mood } from "@cell/ui/mascot";
  import type { Snippet } from "svelte";
  import { signInURL, type Fault } from "./api.ts";
  import { t } from "./words.ts";

  let { fault, again, small = false, children }: { fault: Pick<Fault, "message" | "code" | "detail" | "next" | "raw"> & { within?: number }; again?: () => void; small?: boolean; children?: Snippet } = $props();
  // What is gone does not come back by asking once more: the way on is the app's.
  const once = $derived(fault.code === "gone" || fault.code === "sign-in-again" ? undefined : again);
  const mood = $derived<Mood>(fault.code === "away" || fault.code === "no-model" ? "sleep" : fault.code === "input" ? "think" : "worry");
</script>

<div class="f" class:small role="alert">
  <Mascot {mood} size={small ? 28 : 44} />
  <div>
    <p class="what">{fault.message}</p>
    {#if fault.detail}<p class="why">{fault.detail}</p>{/if}
    {#if fault.next}<p class="why">{fault.next}</p>{/if}
    {#if once || children || fault.code === "sign-in-again"}
      <div class="acts">
        {#if fault.code === "sign-in-again"}<a class="b p" href={signInURL(fault.within || 3600)}>{t("Noch einmal anmelden", "Sign in again")}</a>{/if}
        {#if once}<button class="b p" onclick={once}>{t("Noch einmal", "Try again")}</button>{/if}
        {@render children?.()}
      </div>
    {/if}
    {#if fault.raw}<details><summary>{t("Einzelheiten", "Details")}</summary><code>{fault.raw}</code></details>{/if}
  </div>
</div>

<style>
  .f {
    display: flex;
    gap: var(--s4);
    align-items: flex-start;
    max-width: 640px;
  }
  .f > div {
    min-width: 0;
    display: grid;
    gap: 6px;
  }
  .what {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    line-height: 1.25;
    text-wrap: balance;
  }
  .small .what {
    font-size: var(--t-body);
    letter-spacing: 0;
    line-height: 1.45;
  }
  .why {
    color: var(--t2);
    line-height: 1.5;
    text-wrap: pretty;
  }
  .small {
    gap: 12px;
  }
  .small .why {
    font-size: var(--t-sm);
  }
  .acts {
    margin-top: 8px;
  }
  details {
    margin-top: 4px;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  summary {
    cursor: pointer;
    width: fit-content;
  }
  code {
    display: block;
    margin-top: 6px;
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--field);
    font: 0.75rem/1.5 var(--font-mono);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
