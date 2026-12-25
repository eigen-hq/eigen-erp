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
  const ways: [string, string][] = [
    ["cash", t("Bar", "Cash")],
    ["card", t("Karte", "Card")],
    ["transfer", t("Noch zu überweisen", "Still to transfer")],
  ];
  const taxes: [string, string][] = [
    ["19", "19 %"],
    ["7", "7 %"],
    ["none", t("Keine", "None")],
  ];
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
      <div class="field"><span>{t("Umsatzsteuer darin", "VAT in it")}</span><div class="seg" role="radiogroup" aria-label={t("Umsatzsteuer darin", "VAT in it")}>{#each taxes as x (x[0])}<button type="button" role="radio" aria-checked={(input.change?.tax ?? "19") === x[0]} onclick={() => put({ tax: x[0] })}>{x[1]}</button>{/each}</div></div>
      <div class="field"><span>{t("Bezahlt", "Paid")}</span><div class="seg" role="radiogroup" aria-label={t("Bezahlt", "Paid")}>{#each ways as x (x[0])}<button type="button" role="radio" aria-checked={(input.change?.how ?? e.how) === x[0]} onclick={() => put({ how: x[0] })}>{x[1]}</button>{/each}</div></div>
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
