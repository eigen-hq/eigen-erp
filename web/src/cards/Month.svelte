<script lang="ts">
  // A month ready for the tax advisor: what is in the folder and who gets it.
  import { data, month, t, type CardProps } from "@cell/app";
  import { api, about } from "../lib.ts";
  import Folder from "../parts/Folder.svelte";
  import Side from "./Side.svelte";
  let { input, change, done }: CardProps = $props();
  const m = data(() => api.getMonth({ month: input.month }), ["month", "document", "expense", "entry"]);
</script>

{#if m.value}
  {@const v = m.value}
  <Side href="/months/{input.month}" label={t("In den Ordner sehen", "Look into the folder")}>
    {#snippet picture()}<Folder name={month(input.month + "-15")} papers={v.papers + v.bills} state={v.state} big />{/snippet}
    <p class="t2">{t(`Eingenommen ${about(v.in)}, ausgegeben ${about(v.out)}, Umsatzsteuer ${about(v.tax)}.`, `Earned ${about(v.in)}, spent ${about(v.out)}, VAT ${about(v.tax)}.`)}</p>
    <label class="field"><span>{t("Geht an", "Goes to")}</span><input type="email" value={input.to ?? v.mail.to} disabled={done} onchange={(e) => change({ to: e.currentTarget.value })} /></label>
    <details><summary>{t("Die Mail dazu", "The mail with it")}</summary><p>{input.message ?? v.mail.text}</p></details>
  </Side>
{:else if !m.fault}<div class="wait" style:height="200px"></div>{/if}

<style>
  summary {
    color: var(--t2);
    font-size: var(--t-sm);
    cursor: pointer;
  }
  details p {
    margin-top: 8px;
    white-space: pre-line;
    line-height: 1.55;
  }
</style>
