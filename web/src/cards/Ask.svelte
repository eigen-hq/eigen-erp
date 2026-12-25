<script lang="ts">
  // A quote that went quiet: the quote itself, and the kind question that goes out about it.
  import { data, t, type CardProps } from "@cell/app";
  import { api, exact } from "../lib.ts";
  import Paper from "../parts/Paper.svelte";
  import Side from "./Side.svelte";
  let { input, change, done }: CardProps = $props();
  const d = data(() => api.getDocument({ id: input.id, page: true }), ["document", "partner"]);
  const mail = data(() => api.getFollowUp({ id: input.id }), ["setting"]);
</script>

{#if d.value}
  {@const m = mail.value}
  <Side href="/income/{input.id}" label={t("Zum Angebot", "To the quote")}>
    {#snippet picture()}<Paper page={d.value!.page!} mini fold />{/snippet}
    <p class="t-num">{exact(d.value.gross)}</p>
    {#if m || done}
      <label class="field"><span>{t("Geht an", "Goes to")}</span><input type="email" value={input.to ?? m?.to ?? d.value.sentTo} disabled={done} onchange={(e) => change({ to: e.currentTarget.value })} /></label>
      {#if input.subject}<p><b>{input.subject}</b></p>{/if}
      {#if input.text || m}<label class="field"><span>{t("So schreibe ich", "This is what I write")}</span><textarea disabled={done} value={input.text ?? m?.text} onchange={(e) => change({ text: e.currentTarget.value })}></textarea></label>{/if}
    {/if}
  </Side>
{:else if !d.fault}<div class="wait" style:height="220px"></div>{/if}

<style>
  textarea {
    max-height: 240px;
    font-size: var(--t-sm);
  }
</style>
