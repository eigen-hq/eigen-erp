<script lang="ts">
  // Every month a folder. It closes once the tax advisor has it.
  import { data, month as named, t } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { about, api, type Month } from "../lib.ts";
  import Folder from "../parts/Folder.svelte";
  const read = data(() => api.listMonths(), ["month", "document", "expense", "entry", "payment"]);
  const all = $derived(read.value?.months ?? []);
  const ready = $derived(all.filter((m) => m.state === "ready")), gaps = $derived(all.filter((m) => m.state === "gaps"));
  const name = (m: Month) => named(m.month + "-15");
  const years = $derived([...Map.groupBy(all, (m) => m.month.slice(0, 4))]);
</script>

<div class="page">
  <header class="head">
    <h1 class="headline">
      {#if !read.value}&nbsp;
      {:else if ready.length}{t(ready.length === 1 ? `${name(ready[0]!)} ist fertig für die Steuerberatung.` : `${ready.length} Monate sind fertig für die Steuerberatung.`, ready.length === 1 ? `${name(ready[0]!)} is ready for the tax advisor.` : `${ready.length} months are ready for the tax advisor.`)}
      {:else if gaps.length}{t(`In ${name(gaps[0]!)} fehlt noch etwas.`, `Something is missing in ${name(gaps[0]!)}.`)}
      {:else if all.some((m) => m.state === "handed")}{t("Alles ist übergeben.", "Everything is handed over.")}
      {:else}{t("Hier sammle ich eure Monate.", "This is where I collect your months.")}{/if}
    </h1>
  </header>
  {#if read.fault && !read.value}<Fault fault={read.fault} again={read.again} />
  {:else if !read.value}<div class="wait" style:height="240px"></div>
  {:else if !all.length}<section class="card"><Empty mood="think" title={t("Noch ist kein Monat da.", "No month yet.")} text={t("Mit der ersten Rechnung oder dem ersten Beleg lege ich den Ordner an.", "With the first invoice or bill I start the folder.")} /></section>
  {:else}
    {#each years as [y, ms] (y)}
      {#if years.length > 1}<h2 class="t-title">{y}</h2>{/if}
      <div class="months">
        {#each ms as m (m.month)}
          <a href="/months/{m.month}"><Folder name={named(m.month + "-15").replace(" " + y, "")} papers={m.papers + m.bills} state={m.state} missing={m.missing} /><span class="t2">{t(`${about(m.in)} rein, ${about(m.out)} raus`, `${about(m.in)} in, ${about(m.out)} out`)}</span></a>
        {/each}
      </div>
    {/each}
  {/if}
</div>

<style>
  .months {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 190px), 1fr));
    gap: 28px 20px;
    padding: 14px 0;
  }
  a {
    display: grid;
    gap: 10px;
    color: inherit;
    text-align: center;
    font-size: var(--t-sm);
    transition: translate var(--d2) var(--ease);
  }
  a:hover {
    translate: 0 -3px;
  }
</style>
