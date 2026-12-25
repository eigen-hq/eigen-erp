<script lang="ts">
  // The VAT is ready to be reported: the way there, and the yes says it is done.
  import { data, t, type CardProps } from "@cell/app";
  import { api, exact, lastMonth } from "../lib.ts";
  import VatLines from "../parts/VatLines.svelte";
  import VatWays from "../parts/VatWays.svelte";
  let { input, done }: CardProps = $props();
  const read = data(() => api.getVat({ period: input.period }), ["vat_return", "document", "expense", "payment", "setting", "loss"]);
  const v = $derived(read.value);
</script>

{#if v}
  {#if done}<p>{t(`Gemeldet: ${exact(input.due ?? v.filed?.due ?? v.due)} für ${v.name}.`, `Reported: ${exact(input.due ?? v.filed?.due ?? v.due)} for ${v.name}.`)}</p>
  {:else}
    {#snippet last()}<div><b>{t("Hier abhaken", "Tick it off here")}</b><p>{t("Erst wenn du es bei ELSTER abgeschickt hast.", "Only once you have sent it at ELSTER.")}</p></div>{/snippet}
    {#if v.file}<VatWays {v} {last} />{/if}
    {#if v.lines.length}<details><summary>{t("Die Zahlen im Einzelnen, auch zum Abtippen", "The numbers one by one, also for typing")}</summary><VatLines {v} /></details>{/if}
    {#if v.eu}<p class="t2"><a class="lk" href="/months/{lastMonth(v.period)}">{t("Dazu gehört diesmal eine zweite Meldung über eure Verkäufe in andere EU-Länder.", "This time a second report goes with it, about your sales to other EU countries.")}</a></p>{/if}
  {/if}
{:else if !read.fault}<div class="wait" style:height="180px"></div>{/if}

<style>
  summary {
    color: var(--t2);
    font-size: var(--t-sm);
    cursor: pointer;
  }
</style>
