<script lang="ts">
  // Where customers answer to, and whether the office reads along there.
  import { data, Doing, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api } from "../lib.ts";
  import Switch from "./Switch.svelte";
  const read = data(() => api.getInbox(), ["setting"]);
  const a = $derived(read.value?.answers);
  const doing = new Doing();
  const set = (on: boolean) => doing.do(async () => read.set(on ? await api.openAnswers({}) : await api.closeAnswers({})), true);
</script>

{#if a}
  <section class="card">
    <p class="ct">{t("Wenn Kunden auf eine Mail antworten", "When customers answer a mail")}</p>
    {#if !a.address}<p class="t2">{t("Auf eurem Briefkopf fehlt noch eine Mailadresse. Dorthin sollen die Antworten gehen.", "There is no mail address on your letterhead yet. That is where answers should go.")} <a class="lk" href="/settings">{t("Eintragen", "Enter it")}</a></p>
    {:else if a.can}
      <Switch on={a.read} change={set} disabled={doing.now} label={t(`Antworten an ${a.address} lese ich mit`, `I read answers to ${a.address}`)} hint={t("Ich erkenne Zusagen, Fragen und Hinweise zur Zahlung und bereite den nächsten Schritt vor. Mails gehen dann auch von dieser Adresse hinaus. Alles andere, was dort liegt, lasse ich in Ruhe.", "I notice a yes, a question or word of a payment, and prepare the next step. Mails then go out from this address too. I leave everything else there alone.")} />
    {:else}
      <p class="t2">{a.read ? t(`Antworten an ${a.address} lese ich mit und bereite den nächsten Schritt vor.`, `I read answers to ${a.address} and prepare the next step.`) : t(`Antworten gehen an ${a.address}, und ihr lest sie dort selbst.`, `Answers go to ${a.address}, and you read them there yourselves.`)}</p>
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </section>
{/if}
