<script lang="ts">
  // The VAT is ready to be reported: the way there, and the yes says it is done.
  import { data, t, type CardProps } from "@cell/app";
  import { api, exact, lastMonth } from "../lib.ts";
  import VatLines from "../parts/VatLines.svelte";
  import VatWays from "../parts/VatWays.svelte";
  let { input, change, done }: CardProps = $props();
  const read = data(() => api.getVat({ period: input.period, before: input.before, since: input.since }), ["vat_return", "document", "expense", "payment", "setting", "loss"]);
  const v = $derived(read.value);
  let since = $state<string>();
  const ask = (n: number | undefined, from: string | undefined) => {
    since = from;
    change({ before: n, since: from === "new" ? undefined : from });
    void read.again();
  };
</script>

{#if v}
  {#if done}<p>{t(`Gemeldet: ${exact(input.due ?? v.filed?.due ?? v.due)} für ${v.name}.`, `Reported: ${exact(input.due ?? v.filed?.due ?? v.due)} for ${v.name}.`)}</p>
  {:else}
    {#snippet last()}<div><b>{t("Hier abhaken", "Tick it off here")}</b><p>{t("Erst wenn du es bei ELSTER abgeschickt hast.", "Only once you have sent it at ELSTER.")}</p></div>{/snippet}
    {#if v.file || v.ahead}<VatWays {v} {last} before={input.before} {since} {ask} />{/if}
    {#if v.ahead?.known && input.before !== undefined}<p>{v.ahead.since ? t(`Auf ein ganzes Jahr gerechnet und davon ein Elftel: ${exact(v.due)}.`, `Scaled up to a whole year, and an eleventh of that: ${exact(v.due)}.`) : t(`Ein Elftel davon sind ${exact(v.due)}.`, `An eleventh of it is ${exact(v.due)}.`)}</p>{/if}
    {#if v.lines.length && !v.ahead}<details><summary>{t("Die Zahlen im Einzelnen, auch zum Abtippen", "The numbers one by one, also for typing")}</summary><VatLines {v} /></details>{/if}
    {#each v.ahead ? [] : v.notes as n (n)}<p class="t2">{n}</p>{/each}
    {#if v.eu?.length}<p class="t2"><a class="lk" href="/months/{lastMonth(v.period)}">{t("Dazu gehört diesmal eine zweite Meldung über eure Verkäufe in andere EU-Länder.", "This time a second report goes with it, about your sales to other EU countries.")}</a></p>{/if}
  {/if}
{:else if !read.fault}<div class="wait" style:height="180px"></div>{/if}

<style>
  summary {
    color: var(--t2);
    font-size: var(--t-sm);
    cursor: pointer;
  }
</style>
