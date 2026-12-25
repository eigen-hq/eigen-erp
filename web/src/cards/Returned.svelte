<script lang="ts">
  // A mail that did not arrive: which one, and the right address for it.
  import { data, t, type CardProps } from "@cell/app";
  import { api } from "../lib.ts";
  import Contacts from "../parts/Contacts.svelte";
  import Paper from "../parts/Paper.svelte";
  import Side from "./Side.svelte";
  let { p, input, change, done }: CardProps = $props();
  const [kind, id] = $derived((p.ref ?? "").split("/"));
  const d = data(() => (kind === "document" ? api.getDocument({ id: +id!, page: true }) : Promise.resolve(undefined)), ["document", "partner", "post"]);
  // A month goes to the tax advisor, whose address stands in the settings.
  const firm = data(() => (kind === "month" ? api.getCompany({}) : Promise.resolve(undefined)), ["setting"]);
  const mail = $derived(d.value?.mails.find((m) => m.id === input.id));
</script>

{#if d.value && mail}
  <Side href="/income/{id}" label={t("Ganz ansehen", "See it all")}>
    {#snippet picture()}<Paper page={d.value!.page!} mini fold />{/snippet}
    <label class="field"><span>{mail.back === "gone" ? t("Die richtige Adresse", "The right address") : t("Geht an", "Goes to")}</span><input type="email" value={input.to ?? mail.to} disabled={done} onchange={(e) => change({ to: e.currentTarget.value.trim() })} /></label>
    {#if d.value.partner && !done}<Contacts partner={d.value.partner} picked={input.to ?? mail.to} pick={(to) => change({ to })} />{/if}
    <p class="mute small">{t("Eine neue Adresse merke ich mir für diesen Kunden.", "I remember a new address for this customer.")}</p>
    <details><summary>{t("Die Mail dazu", "The mail with it")}</summary><p><b>{mail.subject}</b></p><p>{mail.text}</p></details>
  </Side>
{:else if firm.value}
  <p class="t2">{t("Geht noch einmal an", "Goes once more to")} <b>{firm.value.company.advisor.email}</b>. <a class="lk" href="/settings/tax">{t("Adresse ändern", "Change the address")}</a></p>
{:else if !d.fault && !firm.fault}<div class="wait" style:height="220px"></div>{/if}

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
