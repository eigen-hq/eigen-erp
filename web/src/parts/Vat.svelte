<script lang="ts">
  // The VAT of a month or a quarter for the tax office: how much, until when,
  // and three steps to be done with it. With a tax advisor it is only there to
  // look at.
  import { day, daysTo, Doing, month, num, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, exact, fullDay, may, onDay, OnDay, plural, type Out } from "../lib.ts";
  import TaxPay from "./TaxPay.svelte";
  import VatLines from "./VatLines.svelte";
  import VatWays from "./VatWays.svelte";
  let { v, before, since, ask }: { v: Out<"getVat">; before?: number; since?: string; ask?: (before: number | undefined, since: string | undefined) => void } = $props();
  const doing = new Doing();
  let title = $state<HTMLElement>();
  const filed = () =>
    doing.do(async () => {
      await api.fileVat({ period: v.period, due: v.due, before, since: since === "new" ? undefined : since });
      tell(v.ahead ? t("Notiert. Im Dezember ziehe ich es wieder ab.", "Noted. In December I take it off again.") : t("Notiert. Kommt noch etwas dazu, sage ich Bescheid.", "Noted. If something else comes in, I tell you."), { undo: true });
      title?.focus(); // the button is gone with the question
    }, true);
  const sum = $derived(exact(Math.abs(v.due)));
  const by = $derived(v.until ? day(v.until).replace(/,? \d{4}$/, "") : "");
  const late = $derived(!!v.until && daysTo(v.until) < 0);
  const whole = $derived(v.until ? fullDay(v.until) : "");
  const eu = $derived(v.eu ?? []);
  /** "2026-04" or "2026-Q2" in words. */
  const named = (p: string) => (p.includes("Q") ? v.name : month(p + "-15"));
</script>

{#snippet last()}
  <div><b>{t("Hier abhaken", "Tick it off here")}</b><p>{#if v.pay && !v.pay.debit && v.state !== "offer"}{t("Dann bereite ich die Überweisung vor.", "Then I prepare the transfer.")}{:else if v.state === "offer"}{t("Dann rechne ich ab jetzt mit einem Monat mehr für jede Meldung.", "From then on I count a month more for every report.")}{:else if v.ahead}{t("Dann erinnere ich dich nicht mehr daran.", "Then I stop reminding you.")}{:else}{t("Dann erinnere ich dich nicht mehr daran und melde mich nur, wenn sich noch etwas ändert.", "Then I stop reminding you and only speak up when something changes.")}{/if}</p></div>
  <button class="b" disabled={doing.now || (v.ahead && !v.ahead.known)} onclick={filed}><Icon name="check" size={14} />{t("Ist gemeldet", "It is reported")}</button>
{/snippet}

<section class={["card", v.self && (v.state === "open" || v.state === "changed") && "need"]}>
  <p class="ct" tabindex="-1" bind:this={title}>{v.ahead ? v.name : t(`Umsatzsteuer für ${v.name}`, `VAT for ${v.name}`)}</p>
  <div class="top">
    {#if !v.ahead || v.ahead.known}<p class="t-num">{sum}</p>{/if}
    <p class="t2">
      {#if v.ahead}{v.ahead.known ? (v.state === "filed" ? t("gehen voraus ans Finanzamt.", "go to the tax office ahead of time.") : t(`gehen voraus ans Finanzamt, ein Elftel von ${exact(v.ahead.before ?? 0)}.`, `go to the tax office ahead of time, an eleventh of ${exact(v.ahead.before ?? 0)}.`)) : t("Ein Elftel der Umsatzsteuer vom Vorjahr geht voraus ans Finanzamt. Ich brauche eine Zahl von dir, dann rechne ich es aus.", "An eleventh of last year's VAT goes to the tax office ahead of time. I need one number from you, then I work it out.")}
      {:else if !v.lines.length}{t("Es gibt nichts zu zahlen, gemeldet werden muss es trotzdem.", "There is nothing to pay, but it has to be reported all the same.")}{:else if v.due < 0}{t("bekommt ihr vom Finanzamt zurück.", "comes back from the tax office.")}{:else}{t("gehen ans Finanzamt.", "go to the tax office.")}{/if}
      {#if !v.self}{t("Das meldet eure Steuerberatung.", "Your tax advisor reports it.")}
      {:else if v.state === "filed" && v.filed}{t(`${OnDay(v.filed.at.slice(0, 10))} gemeldet.`, `Reported ${onDay(v.filed.at.slice(0, 10))}.`)}{#if v.pay?.sum && !v.pay.debit}{" "}{late ? t(`Das Geld war am ${by} fällig. Überweis es am besten heute.`, `The money was due on ${by}. It is best to transfer it today.`) : t(`Das Geld muss bis zum ${by} dort sein.`, `The money has to be there by ${by}.`)}{/if}
      {:else if v.state === "changed" && v.filed}{t(`Gemeldet waren ${exact(v.filed.due)}.`, `You had reported ${exact(v.filed.due)}.`)}
      {:else if v.state === "offer"}{#if v.ahead?.known}{t(`So viel kostet es, wenn ihr für jede Meldung einen Monat länger Zeit haben wollt.`, `This is what it costs to have a month longer for every report.`)}{/if}
      {:else if late && v.ahead}{t(`Das war am ${whole} fällig. Beantragt ihr die längere Frist gerade erst, geht beides zusammen.`, `This was due on ${whole}. If you are only now asking for the longer time, both go together.`)}
      {:else if late}{t(`Das war am ${by} fällig. Hol es am besten heute nach, dann bleibt ein Zuschlag klein oder fällt ganz weg.`, `This was due on ${by}. It is best to do it today; then any surcharge stays small or does not apply.`)}
      {:else}{v.due > 0 ? t(`Meldung und Geld müssen bis zum ${by} dort sein.`, `The report and the money have to be there by ${by}.`) : t(`Die Meldung muss bis zum ${by} dort sein.`, `The report has to be there by ${by}.`)}{/if}
    </p>
  </div>
  {#if v.self && v.missing}<p class="note"><Icon name="info" size={14} />{t(`${plural(v.missing, ["Sache ist", "Sachen sind"], ["", ""])} noch offen und ${v.missing === 1 ? "kann" : "können"} die Summe ändern.`, `${plural(v.missing, ["", ""], ["thing is", "things are"])} still open and may change the sum.`)}</p>{/if}
  {#each v.ahead ? [] : v.notes as n (n)}<p class="note"><Icon name="info" size={14} />{n}</p>{/each}

  {#if !may.change}<!-- only to look at -->{:else if v.pay && (v.pay.ref || v.pay.debit)}<TaxPay {v} pay={v.pay} />{/if}
  {#if !may.change}<!-- only to look at -->{:else if v.self && v.handed}
    <div class="acts"><button class="b p" disabled={doing.now} onclick={filed}><Icon name="check" size={14} />{t("Ist schon gemeldet", "It is reported already")}</button></div>
    <details><summary>{t("Doch selbst melden", "Report it yourselves after all")}</summary><VatWays {v} /></details>
  {:else if v.self && v.state !== "filed"}<VatWays {v} {last} {before} {since} {ask} />{/if}
  {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  {#if v.lines.length && !v.ahead}
    <details><summary>{t("Die Zahlen im Einzelnen, auch zum Abtippen", "The numbers one by one, also for typing")}</summary><VatLines {v} /></details>
  {/if}
  {#if (!v.self || v.state === "filed") && !v.ahead && may.change}<details><summary>{v.self ? t("Datei noch einmal laden", "Get the file again") : t("Doch selbst melden", "Report it yourselves after all")}</summary><VatWays {v} /></details>{/if}

  {#if eu.length && v.self}
    <div class="eu">
      <p class="ct">{t("Dazu gehört eine zweite Meldung", "A second report goes with it")}</p>
      <p class="t2">{t("Ihr habt an Firmen in anderen EU-Ländern verkauft. Das Bundeszentralamt für Steuern will wissen, an wen. Auch das geht über ELSTER, als „Zusammenfassende Meldung“.", "You sold to companies in other EU countries. The Federal Central Tax Office wants to know to whom. This goes through ELSTER as well, as “Zusammenfassende Meldung”.")}{#if eu.length > 1}{" "}{t("Weil es viele Waren waren, will es jeden Monat einzeln.", "Because there were many goods, it wants each month on its own.")}{/if}</p>
      {#each eu as e (e.period)}
      <p class="for"><b>{named(e.period)}</b> <span class="t2">{daysTo(e.until) < 0 ? t(`war am ${fullDay(e.until)} fällig`, `was due on ${fullDay(e.until)}`) : t(`bis zum ${fullDay(e.until)}`, `by ${fullDay(e.until)}`)}</span></p>
      <div class="table">
        <table>
          <thead><tr><th>{t("Kunde", "Customer")}</th><th>{t("USt-IdNr.", "VAT ID")}</th><th>{t("Was", "What")}</th><th class="n">{t("Volle Euro", "Whole euros")}</th></tr></thead>
          <tbody>{#each e.rows as r (r.vatId + r.kind)}<tr><td>{r.name}</td><td>{r.vatId}</td><td>{r.kind === "L" ? t("Waren (L)", "Goods (L)") : t("Leistungen (S)", "Services (S)")}</td><td class="n">{num(r.sum)}</td></tr>{/each}</tbody>
        </table>
      </div>
      {/each}
    </div>
  {/if}
</section>

<style>
  .card {
    display: grid;
    gap: 14px;
  }
  .ct {
    margin: 0;
    outline: none;
  }
  .for {
    margin-top: 4px;
  }
  .for b {
    font-weight: 600;
  }
  .top {
    display: grid;
    gap: 4px;
  }
  .top .t-num {
    font-size: 2.125rem;
  }
  .top .t2 {
    max-width: 68ch;
  }
  .note {
    display: flex;
    gap: 9px;
    max-width: 76ch;
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.5;
  }
  .note :global(svg) {
    margin-top: 3px;
  }
  summary {
    color: var(--t2);
    font-size: var(--t-sm);
    cursor: pointer;
  }
  .eu {
    display: grid;
    gap: 10px;
    padding-top: 16px;
    border-top: 1px solid var(--hl);
  }
  .eu .t2 {
    max-width: 76ch;
    line-height: 1.55;
  }
  .table {
    overflow-x: auto;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: var(--t-sm);
  }
  th {
    color: var(--mute);
    font-weight: 400;
    text-align: left;
  }
  th,
  td {
    padding: 7px 16px 7px 0;
    white-space: nowrap;
  }
  td {
    border-top: 1px solid var(--hl);
  }
  .n {
    padding-right: 0;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
</style>
