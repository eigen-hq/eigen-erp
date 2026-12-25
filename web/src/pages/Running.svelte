<script lang="ts">
  // What goes out again and again, the largest first: nobody keeps this list, it is found in the bills
  // and on the account. What became dearer stands on top.
  import { data, day, t } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Avatar from "@cell/app/Avatar.svelte";
  import { about, api, exact, onDay, pageOf, plural, type Out } from "../lib.ts";
  type Cost = Out<"listRunningCosts">["costs"][number];
  const read = data(() => api.listRunningCosts(), ["expense", "entry", "partner", "payment"]);
  const v = $derived(read.value);
  const dearer = $derived((v?.costs ?? []).filter((c) => (c.more ?? 0) > 0).toSorted((a, b) => (b.more ?? 0) - (a.more ?? 0)));
  const more = $derived(dearer.reduce((n, c) => n + (c.more ?? 0), 0));
  const most = $derived(Math.max(1, ...(v?.costs ?? []).map((c) => c.month)));
  const each = (c: Cost) => ({ 1: t("im Monat", "a month"), 3: t("im Vierteljahr", "a quarter"), 6: t("im halben Jahr", "every half year"), 12: t("im Jahr", "a year") })[c.months];
  const page = (c: Cost) => (c.partner ? `/people/${c.partner}` : pageOf(c.ref));
</script>

<div class="page">
  <header class="head">
    <h1 class="headline">
      {#if !v}&nbsp;
      {:else if v.costs.length}{t(`Rund ${about(v.month)} gehen jeden Monat von selbst raus.`, `About ${about(v.month)} go out every month by themselves.`)}
      {:else}{t("Hier steht, was immer wieder abgeht.", "This is what goes out again and again.")}{/if}
    </h1>
    {#if v?.costs.length}<p class="lead">{t(`Das sind ${about(v.year)} im Jahr, ohne Löhne, Steuern und Material.`, `That is ${about(v.year)} a year, without wages, taxes and material.`)}</p>{/if}
  </header>
  {#if read.fault && !v}<Fault fault={read.fault} again={read.again} />
  {:else if !v}<div class="wait" style:height="320px"></div>
  {:else if !v.costs.length && !v.over.length}
    <section class="card"><Empty mood="think" title={t("Noch wiederholt sich nichts.", "Nothing repeats yet.")} text={t("Miete, Versicherungen und Abos finde ich von selbst, sobald Belege oder Kontoauszüge aus drei Monaten da sind.", "I find rent, insurance and subscriptions by myself, once there are bills or bank statements of three months.")} /></section>
  {:else}
    {#if dearer.length}
      <section class="card">
        <h2>{t("Teurer geworden", "Became dearer")} <span class="mute">{t(`${about(more)} mehr im Jahr`, `${about(more)} more a year`)}</span></h2>
        <div class="rows">
          {#each dearer as c (c.ref)}
            <a class="row" href={page(c)}>
              <span class="mid cut">{c.name}<small>{t(`seit ${day(c.since ?? "")}`, `since ${day(c.since ?? "")}`)}</small></span>
              <span class="step"><s>{exact(c.before ?? 0)}</s> <b>{exact(c.sum)}</b> <span class="mute">{each(c)}</span></span>
              <span class="st">{t(`${exact(c.more ?? 0)} mehr im Jahr`, `${exact(c.more ?? 0)} more a year`)}</span>
            </a>
          {/each}
        </div>
      </section>
    {/if}
    {#if v.costs.length}
      <section class="card">
        <div class="rows play">
          {#each v.costs as c (c.ref)}
            <a class="row" href={page(c)}>
              <Avatar name={c.name} company size={34} />
              <span class="mid cut">{c.name}<small>{c.what || c.kind || ""}</small></span>
              <span class="bar"><i style:--w={c.month / most}></i><b>{c.varies ? t("rund ", "about ") + about(c.sum) : exact(c.sum)} <span class="mute">{each(c)}</span></b></span>
              <span class="st">{t(`wieder ${onDay(c.next)}`, `again ${onDay(c.next)}`)}</span>
            </a>
          {/each}
        </div>
      </section>
    {/if}
    {#if v.over.length}
      <details class="card">
        <summary>{t("Kommt nicht mehr", "Stopped coming")} <span class="mute">{plural(v.over.length, ["Posten", "Posten"], ["item", "items"])}</span></summary>
        <p class="mute small">{t("Gekündigt, oder der Beleg fehlt noch.", "Cancelled, or the bill is still missing.")}</p>
        <div class="rows">{#each v.over as c (c.ref)}<a class="row" href={page(c)}><span class="mid cut">{c.name}<small>{t(`zuletzt ${onDay(c.last)}`, `last ${onDay(c.last)}`)}</small></span><b>{exact(c.sum)}</b></a>{/each}</div>
      </details>
    {/if}
  {/if}
</div>

<style>
  h2 span {
    font-weight: 400;
  }
  small {
    display: block;
    overflow: hidden;
    color: var(--mute);
    text-overflow: ellipsis;
  }
  .mid {
    flex: 0 1 280px;
  }
  .step,
  .bar {
    flex: 1 1 200px;
    min-width: 0;
    font-variant-numeric: tabular-nums;
  }
  .step s {
    color: var(--mute);
  }
  b {
    font-weight: 500;
  }
  .bar {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .bar i {
    flex: 0 1 calc(var(--w) * 60%);
    min-width: 3px;
    height: 10px;
    border-radius: 2px 4px 4px 2px;
    background: var(--vizg);
  }
  .bar b {
    white-space: nowrap;
  }
  .bar span {
    font-weight: 400;
  }
  .st {
    flex: 0 0 190px;
    color: var(--t2);
    font-size: var(--t-sm);
    text-align: right;
    white-space: nowrap;
  }
  summary {
    cursor: pointer;
    font-weight: 500;
  }
  summary span {
    font-weight: 400;
  }
  @container (max-width: 43.75rem) {
    .row {
      flex-wrap: wrap;
    }
    .mid {
      flex: 1 1 60%;
    }
    .step,
    .bar {
      flex: 1 1 100%;
      order: 3;
    }
    .st {
      flex: 1 0 100%;
      order: 4;
      margin-top: -8px;
      text-align: left;
    }
    .play .bar,
    .play .st {
      padding-left: 46px;
    }
  }
</style>
