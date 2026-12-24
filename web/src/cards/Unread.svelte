<script lang="ts">
  // A paper nobody could read: the paper, and the few things that make an expense of it.
  import { data, t, type CardProps } from "@cell/app";
  import { api } from "../lib.ts";
  import Num from "../parts/Num.svelte";
  import Slip from "../parts/Slip.svelte";
  import Side from "./Side.svelte";
  let { input, change, done }: CardProps = $props();
  const d = data(() => api.getExpense({ id: input.id }), ["expense"]);
  const e = $derived(d.value);
  const put = (c: Record<string, unknown>) => change({ change: { ...input.change, ...c } });
</script>

{#if e}
  <Side href="/expenses/{e.id}" label={t("Ganz ansehen", "See it all")}>
    {#snippet picture()}<Slip pages={e.pages} small name={e.name} />{/snippet}
    {#if !done}
      <label class="field"><span>{t("Von wem", "From whom")}</span><input value={input.change?.supplier?.name ?? e.doc.supplier?.name ?? ""} oninput={(x) => put({ supplier: { name: x.currentTarget.value } })} /></label>
      <div class="two">
        <div class="field"><span>{t("Betrag", "Amount")}</span><Num money value={input.change?.gross || undefined} change={(v) => put({ gross: v ?? 0 })} label={t("Betrag", "Amount")} /></div>
        <label class="field"><span>{t("Vom", "Dated")}</span><input type="date" value={input.change?.date ?? ""} onchange={(x) => put({ date: x.currentTarget.value })} /></label>
      </div>
      <label class="field"><span>{t("Wofür", "What for")}</span><input value={input.change?.text ?? e.doc.text ?? ""} oninput={(x) => put({ text: x.currentTarget.value })} /></label>
    {/if}
  </Side>
{:else if !d.fault}<div class="wait" style:height="220px"></div>{/if}

<style>
  .two {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 14px 12px;
  }
</style>
