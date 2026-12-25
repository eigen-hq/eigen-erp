<script lang="ts">
  // Something about the company that decides where money and papers go, or a habit the agent may
  // take over: what it is now and what it would be.
  import { data, t, type CardProps } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, iban } from "../lib.ts";
  import Change from "../parts/Change.svelte";
  let { p, input, done }: CardProps = $props();
  const firm = data(() => api.getCompany({}), ["setting"]);
  const old = $derived(firm.value?.company), to = $derived(input.change ?? {});
  const alone: [string, string][] = [
    ["contracts", t("Rechnungen aus Verträgen", "Invoices of contracts")],
    ["reminders", t("Die erste, freundliche Erinnerung", "The first, friendly reminder")],
    ["months", t("Vollständige Monate an die Steuerberatung", "Complete months to the tax advisor")],
  ];
</script>

{#if !done}
  {#if to.seller?.iban}<Change label={t("Unser Konto auf Rechnungen", "Our account on invoices")} from={iban(old?.seller.iban ?? "")} to={iban(to.seller.iban)} />{/if}
  {#if to.advisor?.email}<Change label={t("Fertige Monate gehen an", "Finished months go to")} from={old?.advisor.email ?? ""} to={to.advisor.email} />{/if}
  {#if to.greeting}<Change label={t("Gruß unter den Mails", "How mails end")} from={old?.greeting ?? ""} to={to.greeting} />{/if}
{/if}
{#if to.alone}
  {#if p.kind !== "alone"}<ul>{#each alone as [k, name] (k)}{#if to.alone[k]}<li><Icon name="check" size={14} />{name}</li>{/if}{/each}</ul>{/if}
  <p class="t2"><Icon name="set" size={14} /> {t("Du kannst es jederzeit in den Einstellungen zurücknehmen.", "You can take it back in the settings at any time.")}</p>
{/if}

<style>
  p,
  li {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  ul {
    display: grid;
    gap: 6px;
    list-style: none;
  }
</style>
