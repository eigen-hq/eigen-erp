<script lang="ts">
  // A small business has earned enough to be none any more: how much it was, and from when VAT is added.
  import { data, t, type CardProps } from "@cell/app";
  import { api, fullDay } from "../lib.ts";
  import Limit from "../parts/Limit.svelte";
  let { p, input, change, done }: CardProps = $props();
  // The year that counts: this one for the next, the one before when it is January already.
  const [, about, now] = $derived((p.ref ?? "").split("/"));
  const year = $derived(now === "now" ? +about! - 1 : new Date(p.at).getFullYear());
  const read = data(() => api.getSmallBusiness({ year }), ["payment", "document", "setting"]);
  const s = $derived(read.value);
  const company = data(() => api.getCompany(), ["setting"]);
  // Who has only started this year is no small business from that payment on, not only from January.
  const young = $derived(!done && !!s?.passed && s.year === new Date(p.at).getFullYear() && !s.over);
</script>

{#if s}
  <Limit small={s} />
  <label class="field when"><span>{t("Erster Tag mit Umsatzsteuer", "First day with VAT")}</span><input type="date" value={input.from} disabled={done} onchange={(e) => e.currentTarget.value && change({ from: e.currentTarget.value })} /></label>
  {#if young}
    <p class="t2">{t(`Habt ihr die Firma erst ${s.year} gegründet? Dann gilt es schon ab der Zahlung vom ${fullDay(s.passed!)}.`, `Did you only start the company in ${s.year}? Then it holds from the payment on ${fullDay(s.passed!)} already.`)}
      {#if input.from !== s.passed}<button class="lk" onclick={() => change({ from: s.passed! })}>{t("Ja, erst dieses Jahr", "Yes, only this year")}</button>{:else}<button class="lk" onclick={() => change({ from: `${s.year + 1}-01-01` })}>{t("Nein, schon länger", "No, for longer already")}</button>{/if}</p>
  {/if}
  <p class="t2">{t("Eure Preise bleiben, die Steuer kommt obendrauf. Firmen bekommen sie zurück, für Privatleute wird es teurer. Dafür bekommt ihr die Steuer auf euren Einkäufen zurück.", "Your prices stay, the tax goes on top. Companies get it back, private customers pay more. In return you get back the tax on what you buy.")}</p>
  {#if !done && company.value && !company.value.company.advisor.email}<p class="t2">{t("Ab dann meldet ihr sie ans Finanzamt, die Zahlen rechne ich aus. Hol dir dafür jetzt den ", "From then on you report it to the tax office; I work out the numbers. For that, get your ")}<a class="lk" href="https://www.elster.de/eportal/registrierung-auswahl" target="_blank" rel="noopener noreferrer">{t("Zugang zu ELSTER", "ELSTER access")}</a>{t(", der Code dazu kommt mit der Post.", " now, the code comes by post.")}</p>{/if}
{:else if !read.fault}<div class="wait" style:height="180px"></div>{/if}

<style>
  .when {
    justify-self: start;
  }
</style>
