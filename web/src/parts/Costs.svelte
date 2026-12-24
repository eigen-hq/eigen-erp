<script lang="ts">
  // Where the money goes: the months as columns to choose from, the chosen
  // one by kind of cost.
  import { data, month as named, t } from "@cell/app";
  import { about, api, exact, type Month } from "../lib.ts";
  let { months, pick }: { months: Month[]; pick?: (category: string, month: string) => void } = $props();
  const shown = $derived([...months].slice(0, 6).reverse());
  let month = $state("");
  const open = $derived(month || shown.at(-1)?.month || "");
  const m = data(() => (open ? api.getMonth({ month: open }) : Promise.resolve(undefined)), ["expense", "entry", "payment"]);
  const top = $derived(Math.max(1, ...shown.map((x) => x.out)));
  const costs = $derived((m.value?.costs ?? []).filter((c) => c.sum > 0));
  const most = $derived(Math.max(1, ...costs.map((c) => c.sum)));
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
  <ul class="play">
    {#each costs as c, i (c.category)}
      <li style:--w={c.sum / most} style:--i={i}>
        <svelte:element this={pick && c.category !== "wages" ? "button" : "div"} class="c" role={pick && c.category !== "wages" ? "button" : undefined} onclick={() => pick?.(c.category, open)}><span class="cut">{c.name}</span><i></i><b>{exact(c.sum)}</b></svelte:element>
      </li>
    {:else}{#if m.value}<li class="mute">{t("In diesem Monat ging nichts raus.", "Nothing went out that month.")}</li>{/if}{/each}
  </ul>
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
  ul {
    display: grid;
    gap: 2px;
  }
  .c {
    display: grid;
    grid-template-columns: 170px minmax(0, 1fr) 92px;
    align-items: center;
    gap: 14px;
    width: 100%;
    min-height: 32px;
    padding: 0 8px;
    margin: 0 -8px;
    border: 0;
    border-radius: var(--r-sm);
    background: none;
    text-align: left;
    font-size: var(--t-sm);
  }
  button.c:hover {
    background: var(--field);
  }
  .c i {
    width: max(3px, calc(var(--w) * 100%));
    height: 10px;
    border-radius: 2px 4px 4px 2px;
    background: var(--vizg);
    background-size: calc(100% / var(--w)) 100%;
    transform-origin: left;
  }
  :root[data-lv] .c i {
    animation: growx 0.6s var(--ease) backwards;
    animation-delay: calc(var(--i) * 40ms);
  }
  .c b {
    text-align: right;
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
  @container (max-width: 760px) {
    .costs {
      grid-template-columns: minmax(0, 1fr);
    }
    .c {
      grid-template-columns: 120px minmax(0, 1fr) 84px;
      gap: 10px;
    }
  }
</style>
