<script lang="ts">
  // A project as a glass that fills with hours: below what is billed, above
  // what is not, and the line up to which it was planned. Too much runs over.
  import { t } from "@cell/app";
  import { hours, type Project } from "../lib.ts";
  let { p, h = 132 }: { p: Pick<Project, "worked" | "open" | "minutes" | "billing" | "price" | "billed">; h?: number } = $props();
  const plan = $derived(p.minutes ?? 0);
  // For a fixed price the money says how much of it is billed, otherwise the hours do.
  const billed = $derived(p.billing === "none" ? 0 : p.billing === "fixed" ? Math.min(p.worked, p.worked * ((p.price ?? 0) ? p.billed / p.price! : 0)) : p.worked - p.open);
  const full = $derived(Math.max(plan * 1.12, p.worked * (plan ? 1.04 : 1.35), 60));
  const over = $derived(!!plan && p.worked > plan);
  const says = $derived(plan ? t(`${hours(p.worked)} von ${hours(plan)} geplanten`, `${hours(p.worked)} of ${hours(plan)} planned`) : hours(p.worked));
</script>

<div class="glass play" class:over role="img" aria-label={says} style:--h="{h}px">
  <i class="fill" style:--v={p.worked / full}></i>
  <i class="billed" style:--v={billed / full}></i>
  {#if plan}<i class="plan" style:--v={plan / full}></i>{/if}
</div>

<style>
  .glass {
    position: relative;
    flex: none;
    width: calc(var(--h) * 0.62);
    height: var(--h);
    border: 1.5px solid color-mix(in oklch, var(--ink) 30%, transparent);
    border-top: 0;
    border-radius: 4px 4px calc(var(--h) * 0.14) calc(var(--h) * 0.14);
    overflow: hidden;
    background: linear-gradient(90deg, color-mix(in oklch, var(--ink) 9%, transparent), transparent 22% 80%, color-mix(in oklch, var(--ink) 6%, transparent));
  }
  i {
    position: absolute;
    inset: auto 0 0;
  }
  .fill,
  .billed {
    height: calc(var(--v) * 100%);
    transform-origin: bottom;
  }
  .fill {
    background: linear-gradient(var(--vz1), var(--vz3));
    box-shadow: inset 0 2px 0 #ffffff59;
  }
  .over .fill {
    background: linear-gradient(var(--warn), var(--vz2) 46%, var(--vz3));
  }
  .billed {
    background: light-dark(color-mix(in oklch, var(--vz3) 34%, #fff), color-mix(in oklch, var(--vz3) 38%, #1b2127));
    border-top: 1px solid #ffffff40;
  }
  .plan {
    height: calc(var(--v) * 100%);
    border-top: 2px dashed color-mix(in oklch, var(--ink) 62%, transparent);
  }
  :root[data-lv] .fill,
  :root[data-lv] .billed {
    animation: pour 0.9s var(--ease) backwards;
  }
  :root[data-lv] .billed {
    animation-delay: 0.1s;
  }
  @keyframes pour {
    from {
      transform: scaleY(0);
    }
  }
</style>
