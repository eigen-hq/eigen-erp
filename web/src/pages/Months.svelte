<script lang="ts">
  // Every month a folder. It closes once the tax advisor has it.
  import { data, day, daysTo, Doing, month as named, t } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { about, api, exact, lastMonth, may, plural, type Month, type Out } from "../lib.ts";
  import Folder from "../parts/Folder.svelte";
  import MonthSheet from "../parts/MonthSheet.svelte";
  const read = data(() => api.listMonths(), ["month", "document", "expense", "entry", "payment"]);
  // How the business is going stands above the folders, and opens the whole
  // year. In the first days of January that is still the last one.
  const latest = async () => {
    const y = await api.getYear({}), old = y.years.find((x) => x < y.year);
    return y.in || y.out || !old ? y : api.getYear({ year: old });
  };
  const now = data(latest, ["document", "expense", "entry", "payment", "lost_paper"]);
  const most = $derived(Math.max(1, ...(now.value?.months ?? []).flatMap((m) => [m.in, m.out])));
  const all = $derived(read.value?.months ?? []);
  const ready = $derived(all.filter((m) => m.state === "ready")), gaps = $derived(all.filter((m) => m.state === "gaps"));
  // What came in after a month was handed over: the tax advisor does not have it yet.
  const late = $derived(all.filter((m) => m.state === "handed" && m.fresh));
  // Without a tax advisor the VAT is the thing to do here.
  const tax = data(async () => (may.change ? api.getVat({}) : undefined), ["vat_return", "document", "expense", "payment", "setting", "loss", "transfer", "entry"]);
  const self = $derived(!!tax.value?.self);
  const vat = $derived(tax.value?.self && (tax.value.state === "open" || tax.value.state === "changed") && all.some((m) => m.month === lastMonth(tax.value!.period)) ? tax.value : undefined);
  // Early in the year also what is paid ahead for the month more time.
  const now0 = new Date();
  const ahead = data(async () => (may.change && now0.getMonth() < 3 ? api.getVat({ period: `${now0.getFullYear()}-advance` }) : undefined), ["vat_return", "setting"]);
  const extra = $derived(ahead.value?.self && ahead.value.state === "open" ? ahead.value : undefined);
  // Reported and not paid yet: that is the thing to do then.
  const owed = $derived(tax.value?.self && tax.value.state === "filed" && tax.value.pay?.sum && !tax.value.pay.debit && !tax.value.pay.sent ? tax.value : undefined);
  const by = $derived(vat?.until ? day(vat.until).replace(/,? \d{4}$/, "") : "");
  const name = (m: Month) => named(m.month + "-15");
  // The oldest month that is ready goes from here: nobody has to open its folder for that.
  let sheet = $state.raw<{ month: string; m: Out<"getMonth"> }>();
  const doing = new Doing();
  const hand = (m: Month) => doing.do(async () => void (sheet = { month: m.month, m: await api.getMonth({ month: m.month }) }));
  const next = $derived(self || !may.change ? undefined : ready.toSorted((a, b) => a.month.localeCompare(b.month))[0]);
  const tells = $derived(late.length > 0 && !vat && !ready.length && !gaps.length);
  const years = $derived([...Map.groupBy(all, (m) => m.month.slice(0, 4))]);
</script>

<div class="page">
  <header class="head">
    <h1 class="headline">
      {#if !read.value}&nbsp;
      {:else if vat}{t(`Die Umsatzsteuer für ${vat.name.replace(/ \d{4}$/, "")} ist zu melden.`, `The VAT for ${vat.name.replace(/ \d{4}$/, "")} has to be reported.`)}
      {:else if ready.length && self}{t(ready.length === 1 ? `${name(ready[0]!)} ist vollständig.` : `${ready.length} Monate sind vollständig.`, ready.length === 1 ? `${name(ready[0]!)} is complete.` : `${ready.length} months are complete.`)}
      {:else if ready.length}{t(ready.length === 1 ? `${name(ready[0]!)} ist fertig für die Steuerberatung.` : `${ready.length} Monate sind fertig für die Steuerberatung.`, ready.length === 1 ? `${name(ready[0]!)} is ready for the tax advisor.` : `${ready.length} months are ready for the tax advisor.`)}
      {:else if gaps.length}{t(`In ${name(gaps[0]!)} fehlt noch etwas.`, `Something is missing in ${name(gaps[0]!)}.`)}
      {:else if late.length}{t(late.length === 1 ? `Für ${name(late[0]!)} kam noch etwas nach.` : `Für ${late.length} Monate kam noch etwas nach.`, late.length === 1 ? `Something came in later for ${name(late[0]!)}.` : `Something came in later for ${late.length} months.`)}
      {:else if all.some((m) => m.state === "handed")}{t("Alles ist übergeben.", "Everything is handed over.")}
      {:else}{t("Hier sammle ich eure Monate.", "This is where I collect your months.")}{/if}
    </h1>
    {#if next && !vat}<p class="lead">{t(`Jede Zahlung auf dem Konto ist erklärt, und die Papiere dazu sind da: ${plural(next.papers, ["Rechnung", "Rechnungen"], ["", ""])} und ${plural(next.bills, ["Beleg", "Belege"], ["", ""])}.`, `Every payment on the account is explained, and its papers are here: ${plural(next.papers, ["", ""], ["invoice", "invoices"])} and ${plural(next.bills, ["", ""], ["bill", "bills"])}.`)}</p>
    <div class="acts top"><button class="b p l" disabled={doing.now} onclick={() => hand(next)}><Icon name="mail" size={14} />{ready.length === 1 ? t("An die Steuerberatung", "To the tax advisor") : t(`${name(next)} an die Steuerberatung`, `${name(next)} to the tax advisor`)}</button></div>{/if}
    {#if tells}<p class="lead">{t("Es geht mit dem nächsten Monat von selbst mit. Eilt es, reich es gleich nach.", "It goes along with the next month by itself. If it is urgent, send it now.")}</p>
    <div class="acts top"><a class="b l" href="/months/{late[0]!.month}">{t("Ansehen", "Take a look")}</a></div>{/if}
  </header>
  {#if read.fault && !read.value}<Fault fault={read.fault} again={read.again} />
  {:else if !read.value}<div class="wait" style:height="240px"></div>
  {:else if !all.length}<section class="card"><Empty mood="think" title={t("Noch ist kein Monat da.", "No month yet.")} text={t("Mit der ersten Rechnung oder dem ersten Beleg lege ich den Ordner an.", "With the first invoice or bill I start the folder.")} /></section>
  {:else}
    {#if vat}
      <a class="card year vat" href="/months/{lastMonth(vat.period)}">
        <span class="says"><b class="t-title">{vat.due < 0 ? t(`${exact(-vat.due)} kommen vom Finanzamt zurück`, `${exact(-vat.due)} comes back from the tax office`) : t(`${exact(vat.due)} ans Finanzamt`, `${exact(vat.due)} to the tax office`)}</b><span class="t2 small">{vat.state === "changed" ? t("Seit eurer Meldung kam etwas dazu, das die Zahlen ändert.", "Something has come in since you reported it that changes the numbers.") : daysTo(vat.until!) < 0 ? t(`War am ${by} fällig. Die Datei für ELSTER liegt bereit.`, `Was due on ${by}. The file for ELSTER is ready.`) : t(`Bis zum ${by}. Die Datei für ELSTER liegt bereit.`, `By ${by}. The file for ELSTER is ready.`)}</span></span>
        <Icon name="arrow" size={16} />
      </a>
    {/if}
    {#if owed}
      <a class="card year vat" href="/months/{lastMonth(owed.period)}">
        <span class="says"><b class="t-title">{t(`${exact(owed.pay!.sum!)} müssen noch ans Finanzamt`, `${exact(owed.pay!.sum!)} still has to go to the tax office`)}</b><span class="t2 small">{owed.pay!.ready ? t("Die Überweisung liegt bereit, du musst sie nur noch bei der Bank abschicken.", "The transfer is ready; you only have to send it at the bank.") : daysTo(owed.until!) < 0 ? t(`Das war am ${day(owed.until!).replace(/,? \d{4}$/, "")} fällig.`, `This was due on ${day(owed.until!).replace(/,? \d{4}$/, "")}.`) : t(`Bis zum ${day(owed.until!).replace(/,? \d{4}$/, "")}.`, `By ${day(owed.until!).replace(/,? \d{4}$/, "")}.`)}</span></span>
        <Icon name="arrow" size={16} />
      </a>
    {/if}
    {#if extra}
      <a class="card year vat" href="/months/{extra.period}">
        <span class="says"><b class="t-title">{extra.ahead?.known ? t(`${exact(extra.due)} Sondervorauszahlung`, `${exact(extra.due)} special advance`) : t(`Sondervorauszahlung für ${extra.ahead?.year}`, `Special advance for ${extra.ahead?.year}`)}</b><span class="t2 small">{t(`Bis zum ${day(extra.until!).replace(/,? \d{4}$/, "")} ans Finanzamt, damit ihr weiter einen Monat länger Zeit habt.`, `To the tax office by ${day(extra.until!).replace(/,? \d{4}$/, "")}, so that you keep the extra month.`)}</span></span>
        <Icon name="arrow" size={16} />
      </a>
    {/if}
    {#if now.value && (now.value.in || now.value.out)}
      <a class="card year" href="/years/{now.value.year}">
        <span class="says"><b class="t-title">{now.value.says}</b><span class="t2 small">{may.change ? t("Beste Kunden, größte Ausgaben und die Daten fürs Finanzamt", "Best customers, biggest costs and the data for the tax office") : t("Beste Kunden und größte Ausgaben", "Best customers and biggest costs")}</span></span>
        <span class="mini play" aria-hidden="true">{#each { length: 12 }, i}{@const m = now.value.months[i]}<span>{#if m && (m.in || m.out)}<i class="i" style:--h={Math.max(0, m.in) / most}></i><i style:--h={Math.max(0, m.out) / most}></i>{/if}</span>{/each}</span>
        <Icon name="arrow" size={16} />
      </a>
    {/if}
    <p class="mute small">{t("Umsatz und Ausgaben ohne Umsatzsteuer, nach dem Datum der Rechnung", "Billed and spent without VAT, by the date of the invoice")}</p>
    {#each years as [y, ms] (y)}
      {#if years.length > 1}<h2 class="t-title"><a class="lk" href="/years/{y}">{y}</a></h2>{/if}
      <div class="months">
        {#each ms as m (m.month)}
          <a href="/months/{m.month}"><Folder name={named(m.month + "-15").replace(" " + y, "")} papers={m.papers + m.bills} state={m.state} missing={m.missing} late={m.fresh} /><span class="t2">{t(`${about(m.in)} Umsatz, ${about(m.out)} Ausgaben`, `${about(m.in)} billed, ${about(m.out)} spent`)}</span></a>
        {/each}
      </div>
    {/each}
  {/if}
</div>
{#if sheet}<MonthSheet {...sheet} onclose={() => (sheet = undefined)} />{/if}

<style>
  .top {
    margin-top: 14px;
  }
  .months {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 190px), 1fr));
    gap: 28px 20px;
    padding: 14px 0;
  }
  .year {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 260px auto;
    align-items: center;
    gap: 28px;
    color: inherit;
    text-decoration: none;
  }
  .says {
    display: grid;
    gap: 6px;
  }
  .mini {
    display: grid;
    grid-template-columns: repeat(12, minmax(0, 1fr));
    height: 56px;
    border-bottom: 1px solid var(--hl3);
  }
  .vat {
    grid-template-columns: minmax(0, 1fr) auto;
  }
  .mini span {
    display: flex;
    align-items: end;
    justify-content: center;
    gap: 1px;
  }
  .mini i {
    width: 7px;
    height: max(1px, calc(var(--h) * 100%));
    border-radius: 2px 2px 0 0;
    background: color-mix(in oklch, var(--viz) 46%, transparent);
  }
  .mini .i {
    background: linear-gradient(var(--vz1), var(--vz3));
  }
  .months a {
    display: grid;
    gap: 10px;
    color: inherit;
    text-align: center;
    text-wrap: balance;
    font-size: var(--t-sm);
    transition: translate var(--d2) var(--ease);
  }
  .months a:hover {
    translate: 0 -3px;
  }
  @container (max-width: 47.5rem) {
    .year {
      grid-template-columns: minmax(0, 1fr) auto;
      gap: 16px;
    }
    .mini {
      grid-column: 1 / -1;
      grid-row: 2;
    }
  }
</style>
