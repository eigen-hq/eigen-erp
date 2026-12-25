<script lang="ts">
  // The written confirmation of an order: the letter, and the mail it goes with.
  import { data, t, type CardProps } from "@cell/app";
  import { api } from "../lib.ts";
  import Paper from "../parts/Paper.svelte";
  import Side from "./Side.svelte";
  let { input, change, done }: CardProps = $props();
  const o = data(() => api.getOrder({ id: input.id }), ["document", "partner", "setting"]);
</script>

{#if o.value}
  {@const { page, mail } = o.value}
  <Side href="/income/{input.id}" label={t("Zum Angebot", "To the quote")}>
    {#snippet picture()}<Paper {page} mini fold />{/snippet}
    <p class="t-num">{page.total.value}</p>
    <label class="field"><span>{t("Geht an", "Goes to")}</span><input type="email" value={input.to ?? mail.to} disabled={done} onchange={(e) => change({ to: e.currentTarget.value })} /></label>
    {#if input.subject}<p><b>{input.subject}</b></p>{/if}
    <label class="field"><span>{t("So schreibe ich", "This is what I write")}</span><textarea disabled={done} value={input.text ?? mail.text} onchange={(e) => change({ text: e.currentTarget.value })}></textarea></label>
  </Side>
{:else if !o.fault}<div class="wait" style:height="220px"></div>{/if}

<style>
  textarea {
    max-height: 240px;
    font-size: var(--t-sm);
  }
</style>
