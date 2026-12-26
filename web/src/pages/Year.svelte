<script lang="ts">
  // How the business is going: a sentence, the year as a picture, and what is
  // behind it. Below, what the tax office may ask for.
  import { data, day, go, num, t, titled, wrong } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { about, api, days, exact, fullDay, may, plural } from "../lib.ts";
  import Bars from "../parts/Bars.svelte";
  import Export from "../parts/Export.svelte";
  import Howto from "../parts/Howto.svelte";
  import Limit from "../parts/Limit.svelte";
  import Num from "../parts/Num.svelte";
  import SpendingSheet from "../parts/SpendingSheet.svelte";
  import YearBars from "../parts/YearBars.svelte";
  let { id: year }: { id: number } = $props();
  const read = data(() => api.getYear({ year }), ["document", "expense", "entry", "payment", "lost_paper", "account", "setting"]);
  const y = $derived(read.value);
  titled(() => String(year));
  const some = $derived(!!y && (y.in !== 0 || y.out !== 0));
  const buyers = $derived(y ? [...y.customers.map((c) => ({ category: String(c.id ?? ""), name: c.name, sum: c.sum })), ...(y.others.count ? [{ category: "", name: t(`${y.others.count} weitere`, `${y.others.count} more`), sum: y.others.sum }] : [])] : []);
  const best = $derived(y?.customers[0]);
  const where: Record<string, string> = { unclear: "/account", look: "/expenses", lost: "/income", wages: "/account", small: "/settings/tax" };
  let kind = $state("");
  /** What came in before the books here began, for the limits of a small business. */
  const before = (sum: number | undefined) => void api.updateCompany({ change: { tax: { earlier: sum === undefined ? null! : { year, sum } } } }).catch(wrong);
</script>

<div class="page">
  <div class="bar">
    <a class="lk back" href="/months"><Icon name="back" size={14} />{t("Monate", "Months")}</a>
    {#if y && y.years.length > 1}<nav class="seg" aria-label={t("Jahr", "Year")}>{#each y.years as x (x)}<button aria-pressed={x === year} onclick={() => go("/years/" + x)}>{x}</button>{/each}</nav>{/if}
  </div>
  {#if read.fault && !y}<Fault fault={read.fault} again={read.again} />
  {:else if !y}<div class="wait" style:height="420px"></div>
  {:else}
    <header class="head">
      <h1 class="headline">{y.says}</h1>
      {#if y.before}<p class="lead">{t(`Verglichen mit ${y.before.year} bis zum ${day(y.before.until).replace(/ \d{4}$/, "")}: Da blieben ${about(y.before.left)}.`, `Compared with ${y.before.year} up to ${day(y.before.until).replace(/,? \d{4}$/, "")}: ${about(y.before.left)} were left then.`)}</p>{/if}
    </header>
    {#if !some}<section class="card"><Empty mood="think" title={t("Noch ist nichts gebucht.", "Nothing is booked yet.")} text={t("Mit der ersten Rechnung oder dem ersten Beleg dieses Jahres entsteht hier das Bild.", "With the first invoice or bill of this year the picture starts here.")} /></section>
    {:else}
      <section class="card">
        <dl class="sums">
          <div><dt><i class="i"></i>{t("Umsatz", "Billed")}</dt><dd class="t-num">{about(y.in)}</dd>{#if y.before}<dd class="mute small">{y.before.year}: {about(y.before.in)}</dd>{/if}</div>
          <div><dt><i></i>{t("Ausgaben", "Spent")}</dt><dd class="t-num">{about(y.out)}</dd>{#if y.before}<dd class="mute small">{y.before.year}: {about(y.before.out)}</dd>{/if}</div>
          <div><dt>{y.left < 0 ? t("Fehlt", "Short by") : t("Übrig", "Left over")}</dt><dd class="t-num">{about(Math.abs(y.left))}</dd>{#if y.before}<dd class="mute small">{y.before.year}: {about(y.before.left)}</dd>{/if}</div>
        </dl>
        <p class="mute small">{y.small ? t("Nach dem Datum der Rechnung, auch was noch nicht bezahlt ist", "By the date of the invoice, also what is not paid yet") : t("Ohne Umsatzsteuer und nach dem Datum der Rechnung, auch was noch nicht bezahlt ist", "Without VAT and by the date of the invoice, also what is not paid yet")}</p>
        <YearBars year={y} />
        <div class="means">
          {#each y.notes as n (n.kind)}<a class="note" href={n.kind === "small" && !may.change ? undefined : where[n.kind]}><Icon name="info" size={14} /><span>{n.says}</span><Icon name="arrow" size={14} /></a>{/each}
          <details><summary>{t("Was diese Zahlen sind", "What these numbers are")}</summary><p class="t2 small">{y.means}</p></details>
        </div>
      </section>

      {#if y.small}
        <section class="card">
          <p class="ct">{t("Ohne Umsatzsteuer als Kleinunternehmer", "Without VAT as a small business")}</p>
          <Limit small={y.small} />
          <p class="aside">{y.small.says}</p>
          {#if y.small.since && may.change}
            <label class="field before">
              <span>{t(`Vor dem ${fullDay(y.small.since)} eingenommen`, `Taken in before ${fullDay(y.small.since)}`)}</span>
              <Num late money value={y.small.earlier ?? undefined} label={t(`Vor dem ${fullDay(y.small.since)} eingenommen`, `Taken in before ${fullDay(y.small.since)}`)} change={before} />
              <small>{y.small.earlier == null ? t("Das ganze Jahr zählt, und ich kenne nur, was seitdem kam. War es nichts, trag eine Null ein.", "The whole year counts, and I only know what came since. If it was nothing, enter a zero.") : t("Ist oben mitgezählt.", "It is counted above.")}</small>
            </label>
          {/if}
        </section>
      {/if}

      <div class="grid2">
        {#if buyers.length || y.pays.papers || y.open.count}
          <div class="stack">
            {#if buyers.length}
              <section class="card">
                <p class="ct">{t(`Die besten Kunden ${year}`, `The best customers of ${year}`)}{#if !y.small}<span class="end">{t("ohne Umsatzsteuer", "without VAT")}</span>{/if}</p>
                <Bars costs={buyers} shut="" pick={(id) => go("/people/" + id)} />
                {#if best && best.share >= 40 && y.customers.length > 1}<p class="aside">{t(`${best.name} bringt ${best.share} % des Umsatzes. Fällt dieser Kunde aus, trifft es euch hart.`, `${best.name} brings ${best.share}% of what you bill. Losing this customer would hit you hard.`)}</p>{/if}
              </section>
            {/if}
            {#if y.pays.papers || y.open.count}
              <section class="card">
                <p class="ct">{t("Wie schnell Kunden zahlen", "How quickly customers pay")}</p>
                {#if y.pays.days > 0}
                  <p class="fast"><b class="t-num">{days(y.pays.days)}</b><span class="t2">{t("dauert es im Schnitt, bis eine Rechnung bezahlt ist", "pass on average until an invoice is paid")}{#if y.pays.before}, {t(`${year - 1} waren es ${y.pays.before}`, `in ${year - 1} it was ${y.pays.before}`)}{/if}.</span></p>
                {/if}
                {#if y.pays.papers}<p class="t2 small">{t(`${num(y.pays.inTime)} von ${num(y.pays.papers)} bezahlten Rechnungen kamen pünktlich.`, `${num(y.pays.inTime)} of ${plural(y.pays.papers, ["", ""], ["paid invoice", "paid invoices"])} came in time.`)}</p>{/if}
                <div class="rows">
                  {#each y.pays.slow as s (s.id)}<a class="row" href="/people/{s.id}"><Icon name="user" size={16} /><span class="mid cut">{s.name}</span><span class="t2 small">{t(`im Schnitt ${days(s.late)} zu spät`, `${days(s.late)} late on average`)}</span></a>{/each}
                  {#if y.open.count}<a class="row" href="/income"><Icon name="files" size={16} /><span class="mid">{t("Heute noch offen, mit Umsatzsteuer", "Still open today, with VAT")}<small>{plural(y.open.count, ["Rechnung", "Rechnungen"], ["invoice", "invoices"])}{#if y.late.count}, {t(`davon ${about(y.late.sum)} überfällig`, `${about(y.late.sum)} of it overdue`)}{/if}</small></span><b>{exact(y.open.sum)}</b></a>{/if}
                </div>
              </section>
            {/if}
          </div>
        {/if}
        {#if y.costs.some((c) => c.sum > 0)}
          <section class="card">
            <p class="ct">{t(`Ausgaben ${year}`, `Spent in ${year}`)}{#if !y.small}<span class="end">{t("ohne Umsatzsteuer", "without VAT")}</span>{/if}</p>
            <Bars costs={y.costs.filter((c) => c.sum > 0)} shut="" pick={(c) => (kind = c)} />
          </section>
        {/if}
      </div>
    {/if}

    <h2 class="t-title office">{t("Wenn das Finanzamt fragt", "When the tax office asks")}</h2>
    <div class="grid2">
      {#if may.change}<Export {year} />{/if}
      <Howto />
    </div>
    {#if kind}<SpendingSheet {year} category={kind} onclose={() => (kind = "")} />{/if}
  {/if}
</div>

<style>
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    min-height: 36px;
  }
  .back {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .sums {
    display: flex;
    flex-wrap: wrap;
    gap: 18px 56px;
    margin-bottom: 26px;
  }
  dt {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 4px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  dt i {
    width: 10px;
    height: 10px;
    border-radius: 3px;
    background: color-mix(in oklch, var(--viz) 46%, transparent);
  }
  dt .i {
    background: linear-gradient(var(--vz1), var(--vz3));
  }
  .means {
    display: grid;
    gap: 6px;
    margin-top: 14px;
    font-size: var(--t-sm);
  }
  .means p {
    max-width: 80ch;
    margin-top: 8px;
    line-height: 1.55;
  }
  .note {
    display: flex;
    align-items: center;
    gap: 9px;
    justify-self: start;
    color: var(--t2);
    text-decoration: none;
  }
  .note :global(svg) {
    flex: none;
  }
  .note:hover {
    color: var(--ink);
  }
  summary {
    color: var(--t2);
    cursor: pointer;
  }
  .aside {
    margin-top: 16px;
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.5;
  }
  .before {
    justify-self: start;
    max-width: 420px;
    margin-top: 18px;
  }
  .before :global(.num) {
    max-width: 180px;
  }
  .fast {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 14px;
    margin-bottom: 8px;
  }
  .rows {
    margin-top: 12px;
  }
  .row b {
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
  small {
    display: block;
    color: var(--mute);
  }
  .office {
    margin-top: 26px;
  }
  @container (max-width: 47.5rem) {
    .sums {
      gap: 14px 20px;
    }
    .sums .t-num {
      font-size: 1.25rem;
    }
  }
</style>
