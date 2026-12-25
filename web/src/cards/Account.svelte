<script lang="ts">
  // The account somebody gets their money on would change: the old one and the new one.
  import { data, t, type CardProps } from "@cell/app";
  import { api, iban } from "../lib.ts";
  import Change from "../parts/Change.svelte";
  let { input, done }: CardProps = $props();
  const d = data(() => api.getPartner({ id: input.id }), ["partner"]);
</script>

{#if !done}<Change label={t("Geld geht an", "Money goes to")} from={iban(d.value?.partner.ibans[0] ?? "")} to={iban(input.iban ?? "")} />{/if}
<p class="t2">{t("Ein neues Konto ist ein beliebter Trick von Betrügern. Ruf dort kurz an, unter einer Nummer, die du schon kennst.", "A new account is a favourite trick of fraudsters. Give them a short call, at a number you already know.")}</p>
