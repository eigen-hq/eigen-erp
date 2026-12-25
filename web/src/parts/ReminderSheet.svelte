<script lang="ts">
  // The reminder before it goes: the letter itself, and the mail with it.
  import { data, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, exact } from "../lib.ts";
  import MailSheet from "./MailSheet.svelte";
  import Paper from "./Paper.svelte";
  let { documents, onclose, sent }: { documents: number[]; onclose: () => void; sent?: () => void } = $props();
  const r = data(() => api.getReminder({ documents }));
</script>

{#if r.value}
  {@const v = r.value}
  <MailSheet
    title={t(`${v.name} über ${exact(v.total)}`, `${v.name}, ${exact(v.total)}`)}
    mail={v.mail}
    partner={v.partner}
    files={[`${v.name}.pdf`]}
    yes={t("Jetzt senden", "Send now")}
    {onclose}
    send={async (m) => {
      // The letter opens with its own words; what was changed is the mail.
      const out = await api.sendReminder({ documents, to: m.to, subject: m.subject, mail: m.text });
      tell(t(`Ist unterwegs an ${out.mail.to}.`, `On its way to ${out.mail.to}.`));
      sent?.();
    }}
  >
    <div class="letter"><Paper page={v.page} mini fold /></div>
  </MailSheet>
{:else if r.fault}
  <Sheet title={t("An die Zahlung erinnern", "Remind about the payment")} {onclose}><Fault fault={r.fault} again={r.again} /></Sheet>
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
