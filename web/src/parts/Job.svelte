<script lang="ts">
  // How far a job is billed that is billed in several steps: what came in, what is on its way and what is
  // still to come, as one line that fills.
  import { t } from "@cell/app";
  import { exact, type Doc } from "../lib.ts";
  let { j }: { j: NonNullable<Doc["job"]> } = $props();
  const parts = $derived(
    (
      [
        ["paid", t("Bezahlt", "Paid"), j.paid],
        ["way", t("Unterwegs", "Under way"), j.billed - j.paid],
        ["draft", t("Im Entwurf", "In a draft"), j.drafts ?? 0],
        ["left", t("Noch nicht berechnet", "Not billed yet"), j.whole ? j.whole - j.billed - (j.drafts ?? 0) : 0],
      ] as const
    ).filter((x) => x[2] > 0.004),
  );
  const all = $derived(parts.reduce((s, x) => s + x[2], 0) || 1);
</script>

<div class="job play">
  <p class="ct">{t("Der ganze Auftrag", "The whole job")}{#if j.whole}<b class="end">{exact(j.whole)}</b>{/if}</p>
  <div class="bar" aria-hidden="true">{#each parts as x, i (x[0])}<i class={x[0]} style:--w={x[2] / all} style:--i={i}></i>{/each}</div>
  <ul>{#each parts as x (x[0])}<li><i class={x[0]} aria-hidden="true"></i><span>{x[1]}</span><b>{exact(x[2])}</b></li>{/each}</ul>
</div>

<style>
  .end {
    color: var(--ink);
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
  .bar {
    display: flex;
    gap: 2px;
    height: 14px;
    overflow: hidden;
    border-radius: 7px;
  }
  .bar i {
    flex: var(--w) 1 0;
    min-width: 4px;
    transform-origin: left;
  }
  :root[data-lv] .bar i {
    animation: growx 0.5s var(--ease) backwards;
    animation-delay: calc(var(--i) * 120ms);
  }
  .paid {
    background: linear-gradient(var(--vz1), var(--vz3));
  }
  .way {
    background: light-dark(color-mix(in oklch, var(--vz3) 38%, #fff), color-mix(in oklch, var(--vz3) 46%, #1b2127));
  }
  .draft {
    background: repeating-linear-gradient(120deg, color-mix(in oklch, var(--vz3) 45%, transparent) 0 4px, var(--field) 4px 8px);
  }
  .left {
    background: var(--field);
    box-shadow: inset 0 0 0 1px var(--hl);
  }
  ul {
    display: grid;
    gap: 6px;
    margin-top: 14px;
  }
  li {
    display: grid;
    grid-template-columns: 12px minmax(0, 1fr) auto;
    align-items: center;
    gap: 10px;
    font-size: var(--t-sm);
  }
  li i {
    width: 12px;
    height: 12px;
    border-radius: 4px;
  }
  li span {
    color: var(--t2);
  }
  li b {
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
</style>
