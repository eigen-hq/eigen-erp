<script lang="ts">
  // The account as a curve: what was, where it stands, and where it is going
  // by everything known today. The pointer or the arrow keys walk along it.
  import { day, moves, shortDay, t } from "@cell/app";
  import { about, eur, exact, pageOf, signed, type Today } from "../lib.ts";
  let { past, outlook, balance }: { past: Today["past"]; outlook: Today["outlook"]; balance: number } = $props();

  let w = $state(900);
  const H = 250, TOP = 34, FOOT = 26;
  const small = $derived(w < 620);
  const was = $derived(past.slice(small ? -28 : -61));
  const all = $derived([...was, ...outlook.points.slice(1)]);
  const now = $derived(was.length - 1);
  const top = $derived(Math.max(1, ...all.map((p) => p.sum))), low = $derived(Math.min(0, ...all.map((p) => p.sum)));
  const x = (i: number) => (i / Math.max(1, all.length - 1)) * w;
  const y = (v: number) => TOP + (1 - (v - low) / (top - low)) * (H - TOP - FOOT);
  // Money stands still and then jumps: steps, with soft corners.
  function steps(from: number, to: number) {
    let d = `M${x(from)} ${y(all[from]!.sum)}`, at = y(all[from]!.sum);
    for (let i = from + 1; i <= to; i++) {
      const ny = y(all[i]!.sum), nx = x(i);
      if (Math.abs(ny - at) < 0.5) continue;
      const r = Math.min(5, Math.abs(ny - at) / 2, (x(1) - x(0)) * 0.9), s = Math.sign(ny - at);
      d += `H${nx - r}Q${nx} ${at} ${nx} ${at + s * r}V${ny - s * r}Q${nx} ${ny} ${nx + r} ${ny}`;
      at = ny;
    }
    return d + `H${x(to)}`;
  }
  const lowest = $derived(all.findIndex((p, i) => i >= now && p.day === outlook.low.day));
  const items = $derived(Map.groupBy(outlook.items, (i) => i.day));
  const marks = $derived(all.map((p, i) => ({ p, i })).filter(({ p, i }) => i > now && items.has(p.day)));
  const months = $derived(all.map((p, i) => ({ p, i })).filter(({ p }) => p.day.endsWith("-01")));
  const monthName = (d: string) => new Date(d + "T12:00:00").toLocaleDateString(t("de-DE", "en-GB"), { month: small ? "short" : "long" });

  let at = $state(-1);
  const seen = $derived(at >= 0 ? all[at] : undefined);
  const here = $derived(seen ? (items.get(seen.day) ?? []) : []);
  const move = (e: PointerEvent) => {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    at = Math.max(0, Math.min(all.length - 1, Math.round(((e.clientX - r.left) / r.width) * (all.length - 1))));
  };
  const lit = moves();
  const labelLeft = $derived(lowest >= 0 && x(lowest) > w - 170);
  // The lowest sum is said near the foot, where the months are: the month it would lie on gives way.
  const under = (i: number) => {
    const at = x(i) + 6, l = x(lowest);
    return lowest > now + 2 && y(outlook.low.sum) + 22 > H - 24 && (labelLeft ? at > l - 200 && at < l : at > l - 130 && at < l + 80);
  };
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="c play" class:lit bind:clientWidth={w} onpointermove={move} onpointerdown={move} onpointerleave={() => (at = -1)}>
  <svg viewBox="0 0 {w} {H}" width={w} height={H} aria-hidden="true">
    <defs>
      <linearGradient id="money" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="s1" /><stop offset="1" class="s2" /></linearGradient>
      <linearGradient id="light" x1="0" y1="0" x2={w} y2="0" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="var(--vz1)" /><stop offset=".34" stop-color="var(--vz2)" /><stop offset=".67" stop-color="var(--vz3)" /><stop offset="1" stop-color="var(--vz4)" /></linearGradient>
    </defs>
    {#each months as m (m.i)}<line class="grid" x1={x(m.i)} x2={x(m.i)} y1={TOP - 6} y2={H - FOOT} />{#if !under(m.i)}<text x={x(m.i) + 6} y={H - 8}>{monthName(m.p.day)}</text>{/if}{/each}
    <line class="zero" x1="0" x2={w} y1={y(0)} y2={y(0)} />
    <path class="area" d="{steps(0, now)}V{y(low)}H0Z" />
    <path class="area far" d="{steps(now, all.length - 1)}V{y(low)}H{x(now)}Z" />
    <path class="line" d={steps(0, now)} pathLength="1" />
    <path class="line far" d={steps(now, all.length - 1)} />
    {#each marks as m (m.i)}<circle class="m" cx={x(m.i)} cy={y(m.p.sum)} r="2.5" />{/each}
    {#if lowest > now + 2}
      <circle class="low" class:bad={outlook.low.sum < 0} cx={x(lowest)} cy={y(outlook.low.sum)} r="5" />
      <text class="t" x={x(lowest) + (labelLeft ? -2 : 0)} y={y(outlook.low.sum) + 22} text-anchor={labelLeft ? "end" : "middle"}>{t(`am wenigsten: ${about(outlook.low.sum)}`, `lowest: ${about(outlook.low.sum)}`)}</text>
    {/if}
    {#if seen && at >= 0}<line class="cross" x1={x(at)} x2={x(at)} y1={TOP - 6} y2={H - FOOT} /><circle class="on" cx={x(at)} cy={y(seen.sum)} r="5" />
    {:else}<circle class="halo" cx={x(now)} cy={y(balance)} r="5" /><circle class="on" cx={x(now)} cy={y(balance)} r="5" /><text class="t now" x={x(now)} y={y(balance) - 14} text-anchor="middle">{t("heute", "today")}</text>{/if}
  </svg>
  <input class="walk" type="range" min="0" max={all.length - 1} value={at < 0 ? now : at} aria-label={t("Tag auf der Kurve", "Day on the curve")} aria-valuetext={seen ? `${day(seen.day)}: ${eur(seen.sum)}` : eur(balance)} oninput={(e) => (at = +e.currentTarget.value)} onblur={() => (at = -1)} tabindex="0" />
  {#if seen}
    <div class="tip" class:right={at > all.length / 2} style:left="{x(at)}px">
      <b>{exact(seen.sum)}</b>
      <span>{at > now ? t(`voraussichtlich ${day(seen.day)}`, `expected ${day(seen.day)}`) : day(seen.day)}</span>
      {#each here.slice(0, 5) as i, n (n)}<span class="i"><span class="cut">{i.name}</span><span>{signed(i.sum)}</span></span>{/each}
      {#if here.length > 5}<span>{t(`und ${here.length - 5} mehr`, `and ${here.length - 5} more`)}</span>{/if}
    </div>
  {/if}
</div>

<details>
  <summary>{t("Womit ich rechne", "What I count on")}</summary>
  <div class="tab">
    <table>
      <tbody>
        {#each outlook.items as i, n (n)}
          <tr><td>{shortDay(i.day)}</td><td>{#if i.id}<a class="lk" href={pageOf(i.id)}>{i.name}</a>{:else}{i.name}{/if}<small>{i.kind === "invoice" ? t("offene Rechnung", "open invoice") : i.kind === "bill" ? t("zu zahlen", "to pay") : i.kind === "contract" ? t("Vertrag", "contract") : t("kommt regelmäßig", "comes regularly")}</small></td><td class:in={i.sum > 0}>{signed(i.sum)}</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
</details>

<style>
  .c {
    position: relative;
    height: 250px;
    touch-action: pan-y;
  }
  svg {
    display: block;
    overflow: visible;
  }
  .s1 {
    stop-color: var(--vz2);
    stop-opacity: 0.2;
  }
  .s2 {
    stop-color: var(--vz3);
    stop-opacity: 0;
  }
  .area {
    fill: url(#money);
  }
  .area.far {
    opacity: 0.45;
  }
  .line {
    fill: none;
    stroke: url(#light);
    stroke-width: 2.25;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .line.far {
    stroke-width: 2;
    stroke-dasharray: 1 5;
  }
  .lit .line:not(.far) {
    animation: draw 1.1s var(--ease) backwards;
  }
  .lit .far,
  .lit .m,
  .lit .low {
    animation: fadein 0.6s 0.8s var(--ease) backwards;
  }
  .grid,
  .zero {
    stroke: var(--hl);
  }
  .cross {
    stroke: var(--hl3);
  }
  text {
    fill: var(--mute);
    font-size: 0.6875rem;
  }
  .t {
    fill: var(--t2);
    font-size: 0.75rem;
    font-weight: 500;
    paint-order: stroke;
    stroke: var(--surface);
    stroke-width: 4px;
    stroke-linejoin: round;
  }
  .m {
    fill: var(--surface);
    stroke: var(--vz3);
    stroke-width: 1.5;
  }
  .on {
    fill: var(--ink);
    stroke: var(--surface);
    stroke-width: 2;
  }
  .halo {
    fill: none;
    stroke: var(--ink);
    animation: ping2 2.8s var(--ease) infinite;
    animation-play-state: var(--gplay, running);
  }
  .low {
    fill: var(--surface);
    stroke: var(--ink);
    stroke-width: 2;
  }
  .low.bad {
    stroke: var(--bad);
  }
  .walk {
    position: absolute;
    inset: auto 0 0;
    width: 100%;
    height: 20px;
    margin: 0;
    opacity: 0;
    pointer-events: none;
  }
  .c:has(.walk:focus-visible) {
    outline: 2px solid var(--focus);
    outline-offset: 6px;
    border-radius: 6px;
  }
  .tip {
    position: absolute;
    top: 0;
    z-index: 5;
    display: grid;
    gap: 2px;
    width: max-content;
    max-width: 260px;
    margin-left: 14px;
    padding: 10px 14px;
    border-radius: var(--r-md);
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-cap);
    font-variant-numeric: tabular-nums;
    pointer-events: none;
  }
  .tip.right {
    translate: calc(-100% - 28px) 0;
  }
  .tip b {
    font-size: var(--t-body);
  }
  .i {
    display: flex;
    justify-content: space-between;
    gap: 16px;
  }
  details {
    margin-top: 12px;
  }
  summary {
    color: var(--t2);
    font-size: var(--t-sm);
    cursor: pointer;
  }
  .tab {
    max-height: 340px;
    margin-top: 10px;
    overflow-y: auto;
  }
  table {
    width: 100%;
    max-width: 640px;
    border-collapse: collapse;
    font-size: var(--t-sm);
  }
  td {
    padding: 7px 12px 7px 0;
    border-bottom: 1px solid var(--hl);
    vertical-align: top;
  }
  td:first-child {
    width: 84px;
    color: var(--mute);
  }
  td:last-child {
    padding-right: 6px;
    text-align: right;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  td.in {
    font-weight: 600;
  }
  td small {
    display: block;
    color: var(--mute);
  }
</style>
