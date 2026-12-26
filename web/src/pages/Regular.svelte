<script lang="ts">
  // What is billed again and again, each with a ring that closes until the
  // next invoice goes out.
  import { at, data, day, daysTo, Doing, go, t } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { about, api, days, exact, may, onDay, type Contract } from "../lib.ts";
  import ContractSheet from "../parts/ContractSheet.svelte";
  import Switch from "../parts/Switch.svelte";
  const read = data(() => api.listContracts(), ["contract", "document"]);
  const firm = data(() => api.getCompany(), ["setting"]);
  const all = $derived(read.value?.contracts ?? []);
  const on = $derived(all.filter((c) => c.state !== "ended")), over = $derived(all.filter((c) => c.state === "ended"));
  const monthly = $derived(on.filter((c) => c.state === "on").reduce((s, c) => s + c.net / c.months, 0));
  let sheet = $state<Contract | "new">();
  // A link leads to one of them: /regular?contract=3.
  const asked = $derived(Number(at.query.get("contract")) || 0);
  $effect(() => {
    const c = all.find((x) => x.id === asked);
    if (c && may.change) sheet = c;
  });
  const shut = () => ((sheet = undefined), asked ? void go("/regular", true) : undefined);
  const part = (c: Contract) => Math.max(0.02, Math.min(1, 1 - daysTo(c.next) / (c.months * 30.44)));
  const often = (n: number) => (n === 1 ? t("jeden Monat", "every month") : n === 3 ? t("jedes Vierteljahr", "every quarter") : n === 6 ? t("jedes halbe Jahr", "every half year") : t("jedes Jahr", "every year"));
  const doing = new Doing();
  const turn = (c: Contract) => doing.do(() => api.saveContract({ id: c.id, change: { state: c.state === "on" ? "paused" : "on" } }));
</script>

<div class="page">
  <header class="head">
    <h1 class="headline">{#if !read.value}&nbsp;{:else if on.length}{t(`${about(monthly)} im Monat kommen von selbst.`, `${about(monthly)} a month come by themselves.`)}{:else}{t("Was sich wiederholt, schreibe ich von selbst.", "What repeats, I write by myself.")}{/if}</h1>
    {#if on.length}<p class="lead">{t("Das ist der Schnitt, ohne Umsatzsteuer.", "That is the average, without VAT.")}</p>{/if}
    {#if may.change}<div class="acts top"><button class="b p l" onclick={() => (sheet = "new")}><Icon name="plus" size={14} />{t("Regelmäßige Rechnung", "Regular invoice")}</button></div>{/if}
  </header>
  {#if read.fault && !read.value}<Fault fault={read.fault} again={read.again} />
  {:else if !read.value}<div class="wait" style:height="200px"></div>
  {:else if !on.length}<section class="card"><Empty mood="wink" title={t("Miete, Wartung, Abo?", "Rent, maintenance, a subscription?")} text={t("Einmal einrichten, dann liegt jede Rechnung zur rechten Zeit fertig da.", "Set it up once and every invoice is ready at the right time.")} /></section>
  {:else}
    <div class="ring">
      {#each on as c (c.id)}
        <article class="card" class:off={c.state !== "on"}>
          <svelte:element this={may.change ? "button" : "div"} class="open" role={may.change ? "button" : undefined} onclick={() => may.change && (sheet = c)}>
            <svg viewBox="0 0 64 64" aria-hidden="true"><circle cx="32" cy="32" r="27" /><circle class="v" cx="32" cy="32" r="27" pathLength="100" stroke-dasharray="{c.state === 'on' ? part(c) * 100 : 0} 100" /><text x="32" y="33">{c.state === "on" ? Math.max(0, daysTo(c.next)) : "–"}</text><text class="u" x="32" y="44">{t("Tage", "days")}</text></svg>
            <span class="mid"><b>{c.name}</b><span class="t2">{c.who}</span><span class="sum">{exact(c.net)} <span class="mute">{often(c.months)}</span></span></span>
          </svelte:element>
          {#if may.change}<Switch on={c.state === "on"} change={() => turn(c)} disabled={doing.now} label={c.state === "on" ? t(`Nächste ${onDay(c.next)}`, `Next one ${onDay(c.next)}`) : t("Pausiert", "Paused")} hint={c.until ? t(`Läuft bis ${day(c.until)}`, `Runs until ${day(c.until)}`) : ""} />
          {:else}<p class="t2">{c.state === "on" ? t(`Nächste ${onDay(c.next)}`, `Next one ${onDay(c.next)}`) : t("Pausiert", "Paused")}</p>{/if}
        </article>
      {/each}
    </div>
    {#if firm.value && may.change}<section class="card"><Switch on={!!firm.value.company.alone.contracts} change={(v) => doing.do(async () => firm.set(await api.updateCompany({ change: { alone: { contracts: v } } })))} label={t("Gleich verschicken", "Send them right away")} hint={t("Sonst lege ich dir jede Rechnung vorher hin.", "Otherwise I show you every invoice first.")} /></section>{/if}
    {#if over.length}<details class="card"><summary>{t("Beendet", "Ended")} <span class="mute">{over.length}</span></summary><div class="rows">{#each over as c (c.id)}<svelte:element this={may.change ? "button" : "div"} class="row" role={may.change ? "button" : undefined} onclick={() => may.change && (sheet = c)}><span class="mid">{c.name}<small>{c.who}</small></span><b>{exact(c.net)}</b></svelte:element>{/each}</div></details>{/if}
  {/if}
</div>
{#if sheet}<ContractSheet c={sheet === "new" ? undefined : sheet} onclose={shut} />{/if}

<style>
  .top {
    margin-top: 12px;
  }
  .ring {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 360px), 1fr));
    gap: 12px;
  }
  article {
    display: grid;
    gap: 10px;
  }
  .off svg,
  .off .mid {
    opacity: 0.5;
  }
  .open {
    display: flex;
    gap: 20px;
    align-items: center;
    padding: 0;
    border: 0;
    background: none;
    text-align: left;
  }
  .mid {
    display: grid;
    gap: 2px;
  }
  .mid b {
    font-weight: 600;
  }
  .sum {
    margin-top: 4px;
  }
  svg {
    flex: none;
    width: 84px;
    height: 84px;
  }
  circle {
    fill: none;
    stroke: var(--field);
    stroke-width: 6;
  }
  .v {
    stroke: var(--viz);
    stroke-linecap: round;
    rotate: -90deg;
    transform-origin: center;
    transition: stroke-dasharray var(--d3, 0.4s) var(--ease);
  }
  text {
    fill: var(--ink);
    font-size: 1.0625rem;
    font-weight: 600;
    text-anchor: middle;
  }
  .u {
    fill: var(--mute);
    font-size: 0.5312rem;
    font-weight: 400;
  }
  small {
    display: block;
    color: var(--mute);
  }
  summary {
    cursor: pointer;
    font-weight: 500;
  }
</style>
