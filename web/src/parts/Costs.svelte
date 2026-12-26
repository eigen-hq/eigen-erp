<script lang="ts">
  // Where the money goes: the months as columns to choose from, the chosen
  // one by kind of cost.
  import { data, month as named, t } from "@cell/app";
  import { about, api, exact, type Month } from "../lib.ts";
  import Bars from "./Bars.svelte";
  let { months, pick }: { months: Month[]; pick?: (category: string, month: string) => void } = $props();
  const shown = $derived([...months].slice(0, 6).reverse());
  let month = $state("");
  const open = $derived(month || shown.at(-1)?.month || "");
  const m = data(() => (open ? api.getMonth({ month: open }) : Promise.resolve(undefined)), ["expense", "entry", "payment"]);
  const top = $derived(Math.max(1, ...shown.map((x) => x.out)));
  const costs = $derived((m.value?.costs ?? []).filter((c) => c.sum > 0));
  const short = (x: string) => new Date(x + "-15T12:00:00").toLocaleDateString(t("de-DE", "en-GB"), { month: "short" });
</script>

<div class="costs">
  <div class="months" role="radiogroup" aria-label={t("Monat", "Month")}>
    {#each shown as x (x.month)}
      <button role="radio" aria-checked={x.month === open} aria-label="{named(x.month + '-15')}: {exact(x.out)}" onclick={() => (month = x.month)}>
        <span class="v">{about(x.out)}</span><i style:--h={x.out / top}></i><span class="n">{short(x.month)}</span>
      </button>
    {/each}
  </div>
  <p class="mute small">{t(`${named(open + "-15")}, ohne Umsatzsteuer, mit Miete und Löhnen vom Konto`, `${named(open + "-15")}, without VAT, with rent and wages from the account`)}</p>
  {#if costs.length || !m.value}<Bars {costs} pick={pick && ((c) => pick(c, open))} />{:else}<p class="mute">{t("In diesem Monat ging nichts raus.", "Nothing went out that month.")}</p>{/if}
</div>

<style>
  .costs {
    display: grid;
    grid-template-columns: minmax(0, 2fr) minmax(0, 3fr);
    gap: 32px;
    align-items: end;
  }
  .months {
    display: grid;
    grid-auto-flow: column;
    grid-auto-columns: minmax(0, 1fr);
    gap: 2px;
    height: 200px;
  }
  .months button {
    display: grid;
    grid-template-rows: 1fr auto auto;
    align-items: end;
    justify-items: center;
    gap: 6px;
    padding: 6px 2px;
    border: 0;
    border-radius: var(--r-sm);
    background: none;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .months button {
    grid-template-rows: auto 1fr auto;
  }
  .months i {
    align-self: end;
    width: min(100%, 26px);
    height: max(3px, calc(var(--h) * 100%));
    border-radius: 4px 4px 0 0;
    background: color-mix(in oklch, var(--viz) 26%, transparent);
    transition: background var(--d1) var(--ease);
  }
  .v {
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    opacity: 0;
  }
  .months button:hover i {
    background: color-mix(in oklch, var(--viz) 50%, transparent);
  }
  .months button:hover .v,
  .months [aria-checked="true"] .v {
    opacity: 1;
  }
  .months [aria-checked="true"] {
    color: var(--ink);
  }
  .months [aria-checked="true"] i {
    background: linear-gradient(var(--vz1), var(--vz3));
  }
  @container (max-width: 47.5rem) {
    .costs {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
