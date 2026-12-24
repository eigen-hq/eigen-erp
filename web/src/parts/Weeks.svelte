<script lang="ts">
  // Who worked when: a row for each person, a column for each week. Billed
  // hours lie quiet, the rest is bright.
  import { shortDay, t } from "@cell/app";
  import { hours, plus, type Out, today } from "../lib.ts";
  let { worked }: { worked: Out<"getProject">["worked"] } = $props();
  const monday = (d: string) => plus(d, -((new Date(d + "T12:00:00").getDay() + 6) % 7));
  const weeks = $derived.by(() => {
    const first = worked.reduce((a, w) => (w.day < a ? w.day : a), today()), end = monday(today()), out: string[] = [];
    for (let w = end; out.length < 14 && (w >= monday(first) || out.length < 6); w = plus(w, -7)) out.unshift(w);
    return out;
  });
  const people = $derived(
    [...Map.groupBy(worked, (w) => w.person)]
      .map(([name, ws]) => ({ name, sum: ws.reduce((s, w) => s + w.minutes, 0), by: weeks.map((k) => ws.filter((w) => monday(w.day) === k)).map((l) => ({ all: l.reduce((s, w) => s + w.minutes, 0), billed: l.filter((w) => w.document || !w.billable).reduce((s, w) => s + w.minutes, 0) })) }))
      .sort((a, b) => b.sum - a.sum),
  );
  const top = $derived(Math.max(1, ...people.flatMap((p) => p.by.map((x) => x.all))));
  let at = $state(-1);
</script>

<div class="weeks play" style:--n={weeks.length}>
  {#each people as p (p.name)}
    <b class="cut">{p.name}</b>
    {#each p.by as x, i (i)}
      <span class="cell" class:on={at === i} role="img" aria-label="{p.name}, {t('Woche ab', 'week of')} {shortDay(weeks[i]!)}: {hours(x.all)}" onpointerenter={() => (at = i)} onpointerleave={() => (at = -1)}>
        {#if x.all}<i style:--v={x.all / top}><u style:--b={x.billed / x.all}></u></i>{/if}
        {#if at === i && x.all}<em>{hours(x.all)}</em>{/if}
      </span>
    {/each}
    <span class="sum">{hours(p.sum)}</span>
  {/each}
  <span></span>
  {#each weeks as w, i (w)}<small class:on={at === i}>{i % 2 === (weeks.length - 1) % 2 || at === i ? shortDay(w) : ""}</small>{/each}
  <span></span>
</div>

<style>
  .weeks {
    display: grid;
    grid-template-columns: minmax(72px, 140px) repeat(var(--n), minmax(0, 1fr)) auto;
    align-items: end;
    row-gap: 6px;
  }
  b {
    align-self: center;
    padding-right: 10px;
    font-weight: 500;
  }
  .cell {
    position: relative;
    display: grid;
    align-items: end;
    height: 56px;
    padding: 0 2px;
    border-bottom: 1px solid var(--hl);
  }
  .cell.on {
    background: var(--field);
  }
  i {
    position: relative;
    display: block;
    height: max(4px, calc(var(--v) * 46px));
    border-radius: 4px 4px 0 0;
    background: linear-gradient(var(--vz1), var(--vz3));
    overflow: hidden;
  }
  u {
    position: absolute;
    inset: auto 0 0;
    height: calc(var(--b) * 100%);
    background: color-mix(in oklch, var(--viz) 34%, var(--surface));
  }
  em {
    position: absolute;
    bottom: calc(100% - 14px);
    left: 50%;
    z-index: 1;
    translate: -50% 0;
    padding: 2px 8px;
    border-radius: var(--r-sm);
    background: var(--ink);
    color: var(--bg);
    font-size: var(--t-cap);
    font-style: normal;
    white-space: nowrap;
  }
  .sum {
    align-self: center;
    padding-left: 14px;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    color: var(--t2);
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
    text-align: center;
    white-space: nowrap;
  }
  small.on {
    color: var(--ink);
  }
  @container (max-width: 560px) {
    small {
      font-size: 9px;
    }
    .sum {
      padding-left: 8px;
      font-size: var(--t-sm);
    }
  }
</style>
