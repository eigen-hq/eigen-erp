<script lang="ts">
  // The special advance for a year: what the month more time costs, how it gets
  // to the tax office, and that it comes back.
  import { data, t, titled } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { about, api } from "../lib.ts";
  import Vat from "../parts/Vat.svelte";
  let { year }: { year: number } = $props();
  let before = $state<number>();
  const read = data(() => api.getVat({ period: `${year}-advance`, before }), ["vat_return", "document", "expense", "payment", "setting", "entry", "transfer"]);
  const v = $derived(read.value);
  titled(() => t(`Sondervorauszahlung ${year}`, `Special advance ${year}`));
  const ask = (n: number | undefined) => ((before = n), void read.again());
</script>

<div class="page">
  <a class="lk back" href="/months"><Icon name="back" size={14} />{t("Monate", "Months")}</a>
  {#if read.fault && !v}<Fault fault={read.fault} again={read.again} />
  {:else if !v}<div class="wait" style:height="320px"></div>
  {:else}
    <header class="head">
      <h1 class="headline">
        {#if v.state === "nothing"}{t(`Für ${year} zahlt ihr nichts voraus.`, `You pay nothing ahead for ${year}.`)}
        {:else if v.state === "filed"}{t("Einen Monat mehr Zeit habt ihr sicher.", "The month more time is yours.")}
        {:else if v.ahead?.known}{t(`Ein Monat mehr Zeit kostet ${about(v.due)} im Voraus.`, `A month more time costs ${about(v.due)} ahead.`)}
        {:else}{t("Ein Monat mehr Zeit kostet etwas im Voraus.", "A month more time costs something ahead.")}{/if}
      </h1>
      <p class="lead">
        {#if v.state === "nothing"}{t("Das gibt es nur für Firmen, die jeden Monat melden und dafür einen Monat länger Zeit haben. Beides steht in den Einstellungen.", "This is only for companies that report every month and have a month longer for it. Both stand in the settings.")}
        {:else}{t(`Mit der Meldung für Dezember ${year} bekommt ihr es zurück.`, `You get it back with the return for December ${year}.`)}{/if}
      </p>
      {#if v.state === "nothing"}<div class="acts"><a class="b" href="/settings/tax">{t("Zu den Einstellungen", "To the settings")}</a></div>{/if}
    </header>
    {#if v.state !== "nothing" && v.state !== "running"}<Vat {v} {before} {ask} />{/if}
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
