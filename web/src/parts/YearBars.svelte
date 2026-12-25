<script lang="ts">
  // A year month by month: what came in beside what went out, and what was
  // left over underneath. Every month opens.
  import { month as named, t } from "@cell/app";
  import { about, exact, type Year } from "../lib.ts";
  let { year }: { year: Year } = $props();

  const slots = $derived(Array.from({ length: 12 }, (_, i) => `${year.year}-${String(i + 1).padStart(2, "0")}`).map((name) => ({ name, m: year.months.find((x) => x.month === name) })));
  const most = $derived(Math.max(1, ...year.months.flatMap((m) => [m.in, m.out])));
  // Two or three quiet lines at round sums.
  const step = $derived.by(() => {
    const p = 10 ** Math.floor(Math.log10(most));
    return [0.2, 0.5, 1, 2, 5].map((f) => f * p).find((s) => most / s <= 4) ?? p;
  });
  const top = $derived(Math.max(most, step) * 1.04);
  const lines = $derived(Array.from({ length: Math.floor(top / step) }, (_, i) => (i + 1) * step));
  const h = (n: number) => Math.max(0, n) / top;
  const short = (x: string, style: "short" | "narrow") => new Date(x + "-15T12:00:00").toLocaleDateString(t("de-DE", "en-GB"), { month: style });
  const minus = (n: number) => (n > 0 ? "+" : "") + about(n);
  const compared = $derived(year.months.some((m) => m.before != null));
  const last = $derived(year.running ? year.months.at(-1)?.month : "");
</script>

<div class="plot play">
  <div class="lines" aria-hidden="true">{#each lines as l (l)}<i style:--y={l / top}><span>{about(l)}</span></i>{/each}</div>
  <div class="months">
    {#each slots as { name, m }, i (name)}
      {#if m}
        <a href="/months/{name}" class:right={i > 7}>
          <span class="vh">{t(`${named(name + "-15")}: ${exact(m.in)} eingenommen, ${exact(m.out)} ausgegeben, ${exact(m.in - m.out)} übrig`, `${named(name + "-15")}: ${exact(m.in)} earned, ${exact(m.out)} spent, ${exact(m.in - m.out)} left`)}</span>
          <span class="pair" style:--i={i}><i class="i" class:none={m.in <= 0} style:--h={h(m.in)}></i><i class:none={m.out <= 0} style:--h={h(m.out)}></i></span>
          <span class="n" aria-hidden="true"><span class="w">{short(name, "short")}</span><span class="s">{short(name, "narrow")}</span></span>
          <span class="left" aria-hidden="true">{m.in || m.out ? minus(m.in - m.out) : ""}</span>
          <span class="tip" aria-hidden="true">
            <b>{named(name + "-15")}{#if name === last}<small>{t("bis heute", "until today")}</small>{/if}</b>
            <span><em class="i"></em>{t("Eingenommen", "Earned")}<b>{exact(m.in)}</b></span>
            <span><em></em>{t("Ausgegeben", "Spent")}<b>{exact(m.out)}</b></span>
            <span class="sum">{t("Übrig", "Left over")}<b>{exact(m.in - m.out)}</b></span>
            {#if m.before != null}<span>{t("Ein Jahr davor", "A year earlier")}<b>{exact(m.before)}</b></span>{/if}
          </span>
        </a>
      {:else}<span class="off" aria-hidden="true"><span class="pair"></span><span class="n"><span class="w">{short(name, "short")}</span><span class="s">{short(name, "narrow")}</span></span><span class="left"></span></span>{/if}
    {/each}
  </div>
</div>

<p class="each mute small">{t(`Von Linie zu Linie sind es ${about(step)}.`, `From line to line it is ${about(step)}.`)}</p>
<details>
  <summary>{t("Als Tabelle", "As a table")}</summary>
  <div class="tab">
    <table>
      <thead><tr><th scope="col">{t("Monat", "Month")}</th><th scope="col">{t("Eingenommen", "Earned")}</th><th scope="col">{t("Ausgegeben", "Spent")}</th><th scope="col">{t("Übrig", "Left over")}</th>{#if compared}<th scope="col">{t("Ein Jahr davor", "A year earlier")}</th>{/if}</tr></thead>
      <tbody>
        {#each year.months as m (m.month)}<tr><th scope="row"><a class="lk" href="/months/{m.month}">{named(m.month + "-15").replace(/ \d{4}$/, "")}</a></th><td>{exact(m.in)}</td><td>{exact(m.out)}</td><td>{exact(m.in - m.out)}</td>{#if compared}<td>{m.before == null ? "" : exact(m.before)}</td>{/if}</tr>{/each}
      </tbody>
      <tfoot><tr><th scope="row">{t("Zusammen", "Together")}</th><td>{exact(year.in)}</td><td>{exact(year.out)}</td><td>{exact(year.left)}</td>{#if compared}<td>{year.before ? exact(year.before.left) : ""}</td>{/if}</tr></tfoot>
    </table>
  </div>
</details>

<style>
  .plot {
    --plot: 220px;
    --foot: 48px;
    position: relative;
  }
  .lines {
    position: absolute;
    inset: 0 0 var(--foot);
    border-bottom: 1px solid var(--hl3);
  }
  .lines i {
    position: absolute;
    right: 0;
    bottom: calc(var(--y) * 100%);
    left: 0;
    border-top: 1px solid var(--hl);
    font-style: normal;
  }
  .lines span {
    position: absolute;
    top: 3px;
    left: 0;
    color: var(--mute);
    font-size: 0.6875rem;
    font-variant-numeric: tabular-nums;
  }
  .months {
    display: grid;
    grid-template-columns: repeat(12, minmax(0, 1fr));
    padding-left: 60px;
  }
  .months > * {
    position: relative;
    display: grid;
    grid-template-rows: var(--plot) auto auto;
    justify-items: center;
    height: calc(var(--plot) + var(--foot));
    border-radius: var(--r-sm);
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .months a:hover {
    background: var(--tint-ink);
  }
  .pair {
    display: flex;
    align-items: end;
    justify-content: center;
    gap: 2px;
    width: min(100% - 6px, 44px);
    height: 100%;
  }
  .pair i {
    flex: 1;
    height: max(2px, calc(var(--h) * 100%));
    border-radius: 4px 4px 0 0;
    background: color-mix(in oklch, var(--viz) 46%, transparent);
    transform-origin: bottom;
  }
  .pair i.i {
    background: linear-gradient(var(--vz1), var(--vz3));
  }
  .pair i.none {
    visibility: hidden;
  }
  :root[data-lv] .pair i {
    animation: up 0.6s var(--ease) backwards;
    animation-delay: calc(var(--i) * 30ms);
  }
  @keyframes up {
    from {
      transform: scaleY(0);
    }
  }
  .n {
    padding-top: 8px;
    color: var(--t2);
  }
  .off .n {
    color: var(--mute);
  }
  .s {
    display: none;
  }
  .left {
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .tip {
    position: absolute;
    top: 0;
    left: 50%;
    z-index: 5;
    display: none;
    gap: 4px;
    width: max-content;
    min-width: 210px;
    margin-left: 26px;
    padding: 10px 14px;
    border-radius: var(--r-md);
    background: var(--ink);
    color: var(--bg-page);
    font-variant-numeric: tabular-nums;
    pointer-events: none;
  }
  .right .tip {
    right: 50%;
    left: auto;
    margin: 0 26px 0 0;
  }
  a:is(:hover, :focus-visible) .tip {
    display: grid;
  }
  .tip > * {
    display: flex;
    align-items: center;
    gap: 7px;
  }
  .tip b {
    font-weight: 600;
  }
  .tip span b {
    margin-left: auto;
    padding-left: 18px;
    font-weight: 500;
  }
  .tip small {
    font-weight: 400;
    opacity: 0.75;
  }
  .tip em {
    width: 8px;
    height: 8px;
    border-radius: 2px;
    background: color-mix(in oklch, var(--bg-page) 45%, transparent);
  }
  .tip em.i {
    background: linear-gradient(var(--vz1), var(--vz3));
  }
  .tip .sum {
    padding-top: 4px;
    border-top: 1px solid color-mix(in oklch, var(--bg-page) 22%, transparent);
  }
  .each {
    display: none;
    margin-top: 8px;
  }
  details {
    margin-top: 14px;
  }
  summary {
    color: var(--t2);
    font-size: var(--t-sm);
    cursor: pointer;
  }
  .tab {
    margin-top: 10px;
    overflow-x: auto;
  }
  table {
    width: 100%;
    max-width: 760px;
    border-collapse: collapse;
    font-size: var(--t-sm);
    font-variant-numeric: tabular-nums;
  }
  :is(th, td) {
    padding: 7px 0 7px 14px;
    border-bottom: 1px solid var(--hl);
    text-align: right;
    font-weight: 400;
    white-space: nowrap;
  }
  thead th {
    color: var(--mute);
  }
  :is(th, td):first-child {
    padding-left: 0;
    text-align: left;
  }
  tfoot :is(th, td) {
    border: 0;
    font-weight: 600;
  }
  @container (max-width: 47.5rem) {
    .plot {
      --plot: 180px;
      --foot: 30px;
    }
    .months {
      margin: 0 -4px;
      padding: 0;
    }
    .lines span {
      display: none;
    }
    .each {
      display: block;
    }
    .pair {
      gap: 1px;
    }
    .left,
    .w {
      display: none;
    }
    .s {
      display: inline;
    }
    /* On a phone a tap opens the month; the sums are there. */
    a:hover:not(:focus-visible) .tip {
      display: none;
    }
  }
</style>
