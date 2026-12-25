<script lang="ts">
  // How far a small business is to its limits: what came in, what is still open, and the marks above which VAT
  // begins.
  import { t } from "@cell/app";
  import { about, type Small } from "../lib.ts";
  let { small: s }: { small: Small } = $props();
  const all = $derived(s.came + s.open);
  const end = $derived(all > s.limit * 1.15 ? Math.max(s.top * 1.08, all * 1.04) : s.limit * 1.25);
  const at = (v: number) => Math.min(100, (v / end) * 100) + "%";
  const marks = $derived([s.limit, s.top].filter((m) => m < end));
</script>

<div class="limit">
  <p class="now"><b class="t-num">{about(s.came)}</b><span class="t2">{t(`sind ${s.year} bei euch angekommen`, `has reached you in ${s.year}`)}{#if s.open}, {t(`${about(s.open)} noch offen`, `${about(s.open)} still open`)}{/if}</span></p>
  <div class="bar" class:over={s.came > s.limit} aria-hidden="true">
    <i class="open" style:width={at(all)}></i>
    <i style:width={at(s.came)}></i>
    {#each marks as m (m)}<u style:left={at(m)}></u>{/each}
  </div>
  <div class="marks" aria-hidden="true">{#each marks as m (m)}<span class:left={m / end < 0.4} style:left={at(m)}>{about(m)}</span>{/each}</div>
</div>

<style>
  .limit {
    display: grid;
    gap: 10px;
  }
  .now {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 2px 12px;
  }
  .t-num {
    font-size: 1.5rem;
  }
  .bar {
    position: relative;
    height: 12px;
    border-radius: 6px;
    background: var(--field);
  }
  i {
    position: absolute;
    inset: 0 auto 0 0;
    min-width: 4px;
    border-radius: 6px;
    background: linear-gradient(90deg, var(--vz1), var(--vz3));
  }
  .open {
    background: color-mix(in oklch, var(--viz) 28%, transparent);
  }
  u {
    position: absolute;
    top: -4px;
    bottom: -4px;
    width: 2px;
    margin-left: -1px;
    border-radius: 1px;
    background: var(--ink);
  }
  .marks {
    position: relative;
    height: 18px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .marks span {
    position: absolute;
    translate: -100%;
    white-space: nowrap;
  }
  .marks .left {
    translate: -50%;
  }
</style>
