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
    <p class="t2">{t(`Umsatz ${about(v.in)}, Ausgaben ${about(v.out)}, beides ohne Umsatzsteuer. ${v.tax < 0 ? `Vom Finanzamt zurück: ${about(-v.tax)}.` : `Umsatzsteuer: ${about(v.tax)}.`}`, `Billed ${about(v.in)}, spent ${about(v.out)}, both without VAT. ${v.tax < 0 ? `Back from the tax office: ${about(-v.tax)}.` : `VAT: ${about(v.tax)}.`}`)}</p>
    {#if input.self}<p>{t("Ich mache nur die Dateien. Weitergeben willst du sie selbst.", "I only make the files. You want to pass them on yourself.")}</p>{:else}
    <label class="field"><span>{t("Geht an", "Goes to")}</span><input type="email" value={input.to ?? v.mail.to} disabled={done} onchange={(e) => change({ to: e.currentTarget.value })} /></label>
    <details open={!!(input.message || input.subject)}><summary>{t("Die Mail dazu", "The mail with it")}</summary><p><b>{input.subject ?? v.mail.subject}</b></p><p>{input.message ?? v.mail.text}</p></details>
    {/if}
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
