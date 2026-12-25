<script lang="ts">
  // Asking about a quote nobody answered, before it goes.
  import { data, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../lib.ts";
  import MailSheet from "./MailSheet.svelte";
  let { id, file, onclose }: { id: number; file: string; onclose: () => void } = $props();
  const m = data(() => api.getFollowUp({ id }));
  const title = t("Nach dem Angebot fragen", "Ask about the quote");
</script>

{#if m.value}
  {@const mail = m.value}
  <MailSheet
    {title}
    {mail}
    files={[file]}
    yes={t("Nachfragen", "Ask them")}
    {onclose}
    send={async (x) => {
      await api.sendFollowUp({ id, ...x });
      tell(t(`Ist unterwegs an ${x.to ?? mail.to}.`, `On its way to ${x.to ?? mail.to}.`));
    }}
  />
{:else if m.fault}
  <Sheet {title} {onclose}><Fault fault={m.fault} again={m.again} /></Sheet>
{/if}
