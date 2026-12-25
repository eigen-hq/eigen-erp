<script lang="ts">
  // What stands on a receipt, in the words of who paid it.
  import { t } from "@cell/app";
  import { today, type In } from "../lib.ts";
  import Sum from "./Sum.svelte";
  type Said = In<"changeMine">["change"];
  let { v, only, put }: { v: Said; /** The ones to show. */ only: string[]; put: (c: Said) => void } = $props();
  const has = (k: string) => only.includes(k);
  const id = $props.id();
  const ways: [string, string][] = [
    ["me", t("Ich selbst", "Myself")],
    ["company", t("Die Firma", "The company")],
    ["nobody", t("Noch niemand", "Nobody yet")],
  ];
</script>

{#if has("gross") || has("date")}<div class="two">
  {#if has("gross")}<div class="field"><span>{t("Betrag", "Amount")}</span><Sum value={v.gross || undefined} currency={v.currency || "EUR"} change={(n) => put({ gross: n ?? 0 })} coin={(c) => put({ currency: c === "EUR" ? "" : c })} label={t("Betrag", "Amount")} /></div>{/if}
  {#if has("date")}<label class="field"><span>{t("Wann", "When")}</span><input type="date" value={v.date ?? ""} max={today()} onchange={(x) => put({ date: x.currentTarget.value })} /></label>{/if}
</div>{/if}
{#if has("shop")}<label class="field"><span>{t("Wo", "Where")}</span><input value={v.shop ?? ""} placeholder={t("Baumarkt, Tankstelle, Hotel", "Hardware store, petrol station, hotel")} oninput={(x) => put({ shop: x.currentTarget.value })} /></label>{/if}
{#if has("text")}<label class="field"><span>{t("Wofür", "What for")}</span><input value={v.text ?? ""} placeholder={t("Schrauben für die Theke", "Screws for the counter")} oninput={(x) => put({ text: x.currentTarget.value })} /></label>{/if}
{#if has("occasion")}<label class="field"><span>{t("Worum ging es bei dem Essen?", "What was the meal about?")}</span><input value={v.occasion ?? ""} placeholder={t("Neue Theke für das Café Lindgren", "New counter for Café Lindgren")} oninput={(x) => put({ occasion: x.currentTarget.value })} /></label>{/if}
{#if has("guests")}<label class="field"><span>{t("Wer war dabei? Alle Namen, auch deiner", "Who took part? All names, yours too")}</span><input value={v.guests ?? ""} placeholder={t("Anna Lindgren (Café Lindgren), …", "Anna Lindgren (Café Lindgren), …")} oninput={(x) => put({ guests: x.currentTarget.value })} /></label>{/if}
{#if has("paid")}<div class="field"><span id="{id}-p">{t("Bezahlt hat", "Paid by")}</span><div class="seg" role="radiogroup" aria-labelledby="{id}-p">{#each ways as w (w[0])}<button type="button" role="radio" aria-checked={(v.paid || "me") === w[0]} onclick={() => put({ paid: w[0] })}>{w[1]}</button>{/each}</div></div>{/if}

<style>
  .two {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 190px), 1fr));
    gap: 14px 12px;
  }
</style>
