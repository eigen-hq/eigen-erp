<script lang="ts">
  import { data, t, type CardProps } from "@cell/app";
  import { api, exact } from "../lib.ts";
  import Contacts from "../parts/Contacts.svelte";
  import Paper from "../parts/Paper.svelte";
  import Side from "./Side.svelte";
  let { input, change, done }: CardProps = $props();
  const r = data(() => api.getReminder({ documents: input.documents, level: input.level, text: input.text }), ["document", "payment", "reminder"]);
</script>

{#if r.value}
  <Side href="/income/{input.documents[0]}" label={t("Zur Rechnung", "To the invoice")}>
    {#snippet picture()}<Paper page={r.value!.page} mini fold />{/snippet}
    <p class="t-num">{exact(r.value.total)}</p>
    <label class="field"><span>{r.value.mail.to ? t("Geht an", "Goes to") : t("Wohin soll die Erinnerung? Eine Mailadresse habe ich dort noch nicht.", "Where should the reminder go? I have no mail address there yet.")}</span><input type="email" value={input.to ?? r.value.mail.to} placeholder="name@firma.de" disabled={done} onchange={(e) => change({ to: e.currentTarget.value })} /></label>
    {#if r.value.partner && !r.value.mail.to && !done}<Contacts partner={r.value.partner} picked={input.to ?? ""} pick={(to) => change({ to })} />{/if}
    {#if input.subject}<p><b>{input.subject}</b></p>{/if}
    <label class="field"><span>{t("So schreibe ich", "This is what I write")}</span><textarea disabled={done} value={input.mail ?? r.value.mail.text} onchange={(e) => change({ mail: e.currentTarget.value })}></textarea></label>
  </Side>
{:else if !r.fault}<div class="wait" style:height="220px"></div>{/if}

<style>
  textarea {
    max-height: 220px;
    font-size: var(--t-sm);
  }
</style>
