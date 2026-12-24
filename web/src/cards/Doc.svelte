<script lang="ts">
  // A paper that is ready to go: a look at it, and where it goes.
  import { data, t, type CardProps } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import { api } from "../lib.ts";
  import Contacts from "../parts/Contacts.svelte";
  import Paper from "../parts/Paper.svelte";
  import Side from "./Side.svelte";
  let { p, input, change, done }: CardProps = $props();
  const d = data(() => api.getDocument({ id: input.id, page: true }), ["document", "partner", "setting"]);
  const mail = $derived(p.op === "sendDocument" || p.op === "sendReminder" || !p.op);
</script>

{#if d.value}
  <Side href="/income/{input.id}" label={t("Ganz ansehen und ändern", "See it all and change it")}>
    {#snippet picture()}<Paper page={d.value!.page!} mini fold />{/snippet}
    {#if mail && p.op !== "cancelInvoice"}
      <label class="field"><span>{t("Geht an", "Goes to")}</span><input type="email" value={input.to ?? d.value.mail.to} disabled={done} onchange={(e) => change({ to: e.currentTarget.value })} /></label>
      {#if d.value.partner && !d.value.mail.to && !done}<Contacts partner={d.value.partner} picked={input.to ?? ""} pick={(to) => change({ to })} />{/if}
      <details><summary>{t("Die Mail dazu", "The mail with it")}</summary><p>{d.value.mail.text}</p></details>
    {:else if p.op === "cancelInvoice"}
      <p class="t2"><Icon name="turn" size={14} /> {t("Eine Stornorechnung hebt sie ganz auf. Beide bleiben in den Büchern.", "A cancellation takes it back in full. Both stay in the books.")}</p>
    {/if}
    {#each d.value.gaps as g (g.name)}<p class="t2">{g.says}</p>{/each}
  </Side>
{:else if !d.fault}<div class="wait" style:height="220px"></div>{/if}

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
