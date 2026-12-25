<script lang="ts">
  // The account somebody gets their money on would change: the old one and the new one.
  import { data, t, type CardProps } from "@cell/app";
  import { api, exact, iban } from "../lib.ts";
  import Change from "../parts/Change.svelte";
  import Switch from "../parts/Switch.svelte";
  let { input, change, done }: CardProps = $props();
  const d = data(() => api.getPartner({ id: input.id }), ["partner"]);
  // Bills that are open and name the old account follow only where a person says so.
  const pay = data(() => api.listPayables(), ["expense", "payment", "transfer", "partner"]);
  const open = $derived((pay.value?.payables ?? []).filter((x) => x.partner === input.id && x.ref.startsWith("expense") && !x.sent && x.iban !== input.iban));
  const ids = $derived(open.map((x) => Number(x.ref.split("/")[1])));
  const sum = $derived(open.reduce((n, x) => n + x.sum, 0));
</script>

{#if !done}<Change label={t("Geld geht an", "Money goes to")} from={iban(d.value?.partner.ibans[0] ?? "")} to={iban(input.iban ?? "")} />{/if}
{#if !done && ids.length}
  <Switch on={ids.every((id) => input.bills?.includes(id))} change={(on) => change({ bills: on ? ids : [] })} label={ids.length === 1 ? t(`Auch für die offene Rechnung über ${exact(sum)}`, `For the open bill over ${exact(sum)} too`) : t(`Auch für ${ids.length} offene Rechnungen, zusammen ${exact(sum)}`, `For ${ids.length} open bills too, ${exact(sum)} together`)} hint={t(`Dort steht noch das bisherige Konto: ${open.map((x) => x.text).join(", ")}. Sonst frage ich danach einzeln.`, `The account so far still stands there: ${open.map((x) => x.text).join(", ")}. Otherwise I ask about each afterwards.`)} />
{/if}
<p class="t2">{t("Ein neues Konto ist ein beliebter Trick von Betrügern. Ruf dort kurz an, unter einer Nummer, die du schon kennst.", "A new account is a favourite trick of fraudsters. Give them a short call, at a number you already know.")}</p>
