<script lang="ts">
  // A month on its way to the tax advisor: what goes along, and to whom.
  import { month as named, t } from "@cell/app";
  import { api, type Out } from "../lib.ts";
  import MailSheet from "./MailSheet.svelte";
  let { month, m, onclose }: { /** 2026-11 */ month: string; m: Out<"getMonth">; onclose: () => void } = $props();
  const name = $derived(named(month + "-15"));
</script>

<MailSheet title={t(`${name} an die Steuerberatung`, `${name} to the tax advisor`)} mail={m.mail} files={[t("Buchungen für DATEV", "Bookings for DATEV"), t("Alle Belege", "All bills"), t("Übersicht", "Overview")]} yes={t("Senden", "Send")} hint={m.gaps.length ? t("Was noch fehlt, steht in der Mail und kommt nach.", "What is missing is named in the mail and follows later.") : t("Kommt später noch etwas dazu, reichst du es hier nach.", "If something is added later, you send it from here.")} send={(x) => api.handOverMonth({ month, to: x.to, subject: x.subject, message: x.text })} {onclose} />
