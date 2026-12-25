<script lang="ts">
  // The account somebody gets their money on would change: the old one and the new one.
  import { data, t, type CardProps } from "@cell/app";
  import { api, iban, plural } from "../lib.ts";
  import Change from "../parts/Change.svelte";
  let { input, done }: CardProps = $props();
  const d = data(() => api.getPartner({ id: input.id }), ["partner"]);
  // Bills that are open do not follow by themselves.
  const pay = data(() => api.listPayables(), ["expense", "payment", "transfer", "partner"]);
  const open = $derived((pay.value?.payables ?? []).filter((x) => x.partner === input.id && x.ref.startsWith("expense") && !x.sent && x.iban !== input.iban).length);
</script>

{#if !done}<Change label={t("Geld geht an", "Money goes to")} from={iban(d.value?.partner.ibans[0] ?? "")} to={iban(input.iban ?? "")} />{/if}
{#if !done && open}<p>{t(`Dazu ${open === 1 ? "ist" : "sind"} noch ${plural(open, ["Rechnung", "Rechnungen"], ["", ""])} mit dem bisherigen Konto offen. Danach frage ich dich, welches dafür gilt.`, `${plural(open, ["", ""], ["bill", "bills"])} with the account so far ${open === 1 ? "is" : "are"} still open. I will ask you afterwards which one counts for ${open === 1 ? "it" : "them"}.`)}</p>{/if}
<p class="t2">{t("Ein neues Konto ist ein beliebter Trick von Betrügern. Ruf dort kurz an, unter einer Nummer, die du schon kennst.", "A new account is a favourite trick of fraudsters. Give them a short call, at a number you already know.")}</p>
