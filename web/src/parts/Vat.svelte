<script lang="ts">
  // The VAT of a month or a quarter for the tax office: how much, until when,
  // and three steps to be done with it. With a tax advisor it is only there to
  // look at.
  import { day, daysTo, Doing, num, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, exact, onDay, OnDay, plural, type Out } from "../lib.ts";
  import TaxPay from "./TaxPay.svelte";
  import VatLines from "./VatLines.svelte";
  import VatWays from "./VatWays.svelte";
  let { v, before, ask }: { v: Out<"getVat">; before?: number; ask?: (n: number | undefined) => void } = $props();
  const doing = new Doing();
  const filed = () => doing.do(async () => (await api.fileVat({ period: v.period, due: v.due, before }), tell(v.ahead ? t("Notiert. Im Dezember ziehe ich es wieder ab.", "Noted. In December I take it off again.") : t("Notiert. Kommt noch etwas dazu, sage ich Bescheid.", "Noted. If something else comes in, I tell you."), { undo: true })), true);
  const sum = $derived(exact(Math.abs(v.due)));
  const by = $derived(v.until ? day(v.until).replace(/,? \d{4}$/, "") : "");
  const late = $derived(!!v.until && daysTo(v.until) < 0);
</script>

{#snippet last()}
  <div><b>{t("Hier abhaken", "Tick it off here")}</b><p>{#if v.pay && !v.pay.debit}{t("Dann kümmern wir uns um die Überweisung.", "Then we see to the transfer.")}{:else if v.ahead}{t("Dann erinnere ich dich nicht mehr daran.", "Then I stop reminding you.")}{:else}{t("Dann erinnere ich dich nicht mehr daran und melde mich nur, wenn sich noch etwas ändert.", "Then I stop reminding you and only speak up when something changes.")}{/if}</p></div>
  <button class="b" disabled={doing.now || (v.ahead && !v.ahead.known)} onclick={filed}><Icon name="check" size={14} />{t("Ist gemeldet", "It is reported")}</button>
{/snippet}

<section class={["card", v.self && (v.state === "open" || v.state === "changed") && "need"]}>
  <p class="ct">{v.ahead ? v.name : t(`Umsatzsteuer für ${v.name}`, `VAT for ${v.name}`)}</p>
  <div class="top">
    {#if !v.ahead || v.ahead.known}<p class="t-num">{sum}</p>{/if}
    <p class="t2">
      {#if v.ahead}{v.ahead.known ? (v.state === "filed" ? t("gehen voraus ans Finanzamt.", "go to the tax office ahead of time.") : t(`gehen voraus ans Finanzamt, ein Elftel von ${exact(v.ahead.before ?? 0)}.`, `go to the tax office ahead of time, an eleventh of ${exact(v.ahead.before ?? 0)}.`)) : t("Ein Elftel der Umsatzsteuer vom Vorjahr geht voraus ans Finanzamt. Ich brauche eine Zahl von dir, dann rechne ich es aus.", "An eleventh of last year's VAT goes to the tax office ahead of time. I need one number from you, then I work it out.")}
      {:else if !v.lines.length}{t("Es gibt nichts zu zahlen, gemeldet werden muss es trotzdem.", "There is nothing to pay, but it has to be reported all the same.")}{:else if v.due < 0}{t("bekommt ihr vom Finanzamt zurück.", "comes back from the tax office.")}{:else}{t("gehen ans Finanzamt.", "go to the tax office.")}{/if}
      {#if !v.self}{t("Das meldet eure Steuerberatung.", "Your tax advisor reports it.")}
      {:else if v.state === "filed" && v.filed}{t(`${OnDay(v.filed.at.slice(0, 10))} gemeldet.`, `Reported ${onDay(v.filed.at.slice(0, 10))}.`)}{#if v.pay?.sum && !v.pay.debit}{" "}{t(`Das Geld muss bis zum ${by} dort sein.`, `The money has to be there by ${by}.`)}{/if}
      {:else if v.state === "changed" && v.filed}{t(`Gemeldet waren ${exact(v.filed.due)}.`, `You had reported ${exact(v.filed.due)}.`)}
      {:else if late && v.ahead}{t(`Fällig ist das bis zum ${by}. Beantragt ihr die längere Frist gerade erst, geht beides zusammen.`, `This is due by ${by}. If you are only now asking for the longer time, both go together.`)}
      {:else if late}{t(`Das war am ${by} fällig. Hol es am besten heute nach, dann bleibt ein Zuschlag klein oder fällt ganz weg.`, `This was due on ${by}. Best do it today, then a surcharge stays small or does not come at all.`)}
      {:else}{v.due > 0 ? t(`Meldung und Geld müssen bis zum ${by} dort sein.`, `The report and the money have to be there by ${by}.`) : t(`Die Meldung muss bis zum ${by} dort sein.`, `The report has to be there by ${by}.`)}{/if}
    </p>
  </div>
  {#if v.self && v.missing}<p class="note"><Icon name="info" size={14} />{t(`${plural(v.missing, ["Sache ist", "Sachen sind"], ["", ""])} noch offen und ${v.missing === 1 ? "kann" : "können"} die Summe ändern.`, `${plural(v.missing, ["", ""], ["thing is", "things are"])} still open and may change the sum.`)}</p>{/if}
  {#each v.ahead ? [] : v.notes as n (n)}<p class="note"><Icon name="info" size={14} />{n}</p>{/each}

  {#if v.pay && (v.pay.ref || v.pay.debit)}<TaxPay {v} pay={v.pay} />{/if}
  {#if v.self && v.state !== "filed"}<VatWays {v} {last} {before} {ask} />{#if doing.fault}<Fault fault={doing.fault} small />{/if}{/if}
  {#if v.lines.length && !v.ahead}
    <details><summary>{t("Die Zahlen im Einzelnen, auch zum Abtippen", "The numbers one by one, also for typing")}</summary><VatLines {v} /></details>
  {/if}
  {#if (!v.self || v.state === "filed") && !v.ahead}<details><summary>{v.self ? t("Noch einmal an die Datei", "Get the file again") : t("Doch selbst melden", "Report it yourselves after all")}</summary><VatWays {v} /></details>{/if}

  {#if v.eu && v.self}
    <div class="eu">
      <p class="ct">{t("Dazu gehört eine zweite Meldung", "A second report goes with it")}</p>
      <p class="t2">{t(`Weil ihr an Firmen in anderen EU-Ländern verkauft habt, will das Bundeszentralamt für Steuern für ${v.eu.name} wissen, an wen. Auch das geht über ELSTER, als „Zusammenfassende Meldung“, bis zum ${day(v.eu.until).replace(/ \d{4}$/, "")}.`, `Because you sold to companies in other EU countries, the Federal Central Tax Office wants to know for ${v.eu.name} to whom. This goes through ELSTER as well, as “Zusammenfassende Meldung”, by ${day(v.eu.until).replace(/,? \d{4}$/, "")}.`)}</p>
      <div class="table">
        <table>
          <thead><tr><th>{t("Kunde", "Customer")}</th><th>{t("USt-IdNr.", "VAT ID")}</th><th>{t("Was", "What")}</th><th class="n">{t("Volle Euro", "Whole euros")}</th></tr></thead>
          <tbody>{#each v.eu.rows as r (r.vatId + r.kind)}<tr><td>{r.name}</td><td>{r.vatId}</td><td>{r.kind === "L" ? t("Waren (L)", "Goods (L)") : t("Leistungen (S)", "Services (S)")}</td><td class="n">{num(r.sum)}</td></tr>{/each}</tbody>
        </table>
      </div>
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
