<script lang="ts">
  // The special advance for a year: what the month more time costs, how it gets
  // to the tax office, and that it comes back. Whoever does not have that month
  // yet finds here what it takes.
  import { data, t, titled } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { about, api, fullDay, may } from "../lib.ts";
  import Vat from "../parts/Vat.svelte";
  let { year }: { year: number } = $props();
  let before = $state<number>(), since = $state<string>();
  const read = data(() => api.getVat({ period: `${year}-advance`, before, since: since === "new" ? undefined : since }), ["vat_return", "document", "expense", "payment", "setting", "entry", "transfer"]);
  const own = data(() => api.getCompany({}), ["setting"]);
  const v = $derived(read.value), later = $derived(!!own.value?.company.tax.later);
  titled(() => t(`Sondervorauszahlung ${year}`, `Special advance ${year}`));
  const ask = (n: number | undefined, from: string | undefined) => ((before = n), (since = from), void read.again());
</script>

<div class="page">
  <a class="lk back" href="/months"><Icon name="back" size={14} />{t("Monate", "Months")}</a>
  {#if read.fault && !v}<Fault fault={read.fault} again={read.again} />
  {:else if !v || !own.value}<div class="wait" style:height="320px"></div>
  {:else}
    <header class="head">
      <h1 class="headline">
        {#if v.state === "nothing"}{later ? t(`Für ${year} zahlt ihr nichts voraus.`, `Nothing to pay in advance for ${year}.`) : t("Einen Monat länger Zeit bekommt ihr umsonst.", "A month longer costs you nothing.")}
        {:else if v.state === "filed"}{t("Den Monat länger Zeit habt ihr.", "The extra month is yours.")}
        {:else if v.state === "running"}{t(`Die Sondervorauszahlung für ${year} kommt im Januar.`, `The special advance for ${year} comes in January.`)}
        {:else if v.ahead?.known}{t(`Ein Monat länger Zeit kostet ${about(v.due)} im Voraus.`, `An extra month costs ${about(v.due)} up front.`)}
        {:else}{t("Ein Monat länger Zeit kostet etwas im Voraus.", "An extra month costs something up front.")}{/if}
      </h1>
      <p class="lead">
        {#if v.state === "nothing"}{later ? t("Voraus zahlt nur, wer jeden Monat meldet. Den Monat länger Zeit habt ihr trotzdem.", "Only who reports every month pays in advance. You have the extra month all the same.") : t("Voraus zahlt nur, wer jeden Monat meldet. Ihr schickt einmal den Antrag bei ELSTER ab, ohne eine Zahl darin, und schaltet es danach in den Einstellungen ein.", "Only who reports every month pays in advance. You send the request at ELSTER once, with no number in it, and then switch it on in the settings.")}
        {:else if v.state === "running"}{later ? t(`Dann rechne ich aus, wie viel es ist, und erinnere dich. Bis zum ${fullDay(v.until!)} muss es beim Finanzamt sein.`, `Then I work out how much it is, and remind you. It has to be with the tax office by ${fullDay(v.until!)}.`) : t(`Damit habt ihr das ganze Jahr für jede Meldung einen Monat länger Zeit. Ab Januar steht hier, wie viel es ist. Bis zum ${fullDay(v.until!)} muss es beim Finanzamt sein.`, `With it you have a month longer for every report all year. From January on you find here how much it is. It has to be with the tax office by ${fullDay(v.until!)}.`)}
        {:else}{t(`Mit der Meldung für Dezember ${year} bekommt ihr es zurück.`, `You get it back with the return for December ${year}.`)}{/if}
      </p>
      {#if v.state === "nothing" && may.change}<div class="acts">{#if later}<a class="b" href="/settings/tax">{t("Zu den Einstellungen", "To the settings")}</a>{:else}<a class="b p" href={v.site} target="_blank" rel="noopener noreferrer"><Icon name="go" size={14} />{t("ELSTER öffnen", "Open ELSTER")}</a><a class="b" href="/settings/tax">{t("Abgeschickt, jetzt einschalten", "Sent, now switch it on")}</a>{/if}</div>{/if}
    </header>
    {#if v.state !== "nothing" && v.state !== "running"}<Vat {v} {before} {since} {ask} />{/if}
  {/if}
</div>

<style>
  .back {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    justify-self: start;
  }
</style>
