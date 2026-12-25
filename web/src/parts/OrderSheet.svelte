<script lang="ts">
  // The confirmation of an order before it goes: the letter itself, and the mail with it.
  import { data, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../lib.ts";
  import MailSheet from "./MailSheet.svelte";
  import Paper from "./Paper.svelte";
  let { id, onclose }: { id: number; onclose: () => void } = $props();
  const o = data(() => api.getOrder({ id }));
  const title = t("Auftrag bestätigen", "Confirm the order");
</script>

{#if o.value}
  {@const { mail, page } = o.value}
  <MailSheet
    {title}
    {mail}
    files={[page.name + ".pdf"]}
    yes={t("Bestätigung senden", "Send the confirmation")}
    {onclose}
    send={async (m) => {
      await api.confirmOrder({ id, ...m });
      tell(t(`Ist unterwegs an ${m.to ?? mail.to}.`, `On its way to ${m.to ?? mail.to}.`));
    }}
  >
    <div class="letter"><Paper {page} mini fold /></div>
  </MailSheet>
{:else if o.fault}
  <Sheet {title} {onclose}><Fault fault={o.fault} again={o.again} /></Sheet>
{/if}

<style>
  .letter {
    max-height: 340px;
    margin-bottom: 12px;
    padding: 4px max(4px, calc(50% - 220px)) 0;
    overflow: hidden;
    mask-image: linear-gradient(#000 75%, transparent);
  }
</style>
