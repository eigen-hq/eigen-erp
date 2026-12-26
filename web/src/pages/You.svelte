<script lang="ts">
  // The settings of somebody who does not keep the books: their account, how the page looks, their own data.
  import { data, t, type Data } from "@cell/app";
  import Install from "@cell/app/Install.svelte";
  import Look from "@cell/app/Look.svelte";
  import Privacy from "@cell/app/Privacy.svelte";
  import { api, either, type Mine } from "../lib.ts";
  import MyAccount from "../parts/MyAccount.svelte";
  let { mine }: { /** What they handed in; who may only look hands in nothing. */ mine?: Data<Mine> } = $props();
  const who = $derived(mine?.value?.keepers.slice(0, 3) ?? []);
  // svelte-ignore state_referenced_locally
  const keep = data(async () => (mine ? [] : (await api.listKeepers({})).people.filter((p) => p.keeps).map((p) => p.name)), ["setting"]);
</script>

<div class="page">
  <header class="head">
    <h1 class="headline">{t("So passt es für dich.", "The way you like it.")}</h1>
    {#if who.length}<p class="lead">{t(`Die Bücher ${who.length > 1 ? "führen" : "führt"} hier ${who.join(" und ")}. Frag dort, wenn etwas mit deinem Geld nicht stimmt.`, `${who.join(" and ")} ${who.length > 1 ? "keep" : "keeps"} the books here. Ask there if something is wrong with your money.`)}</p>
    {:else if keep.value?.length}<p class="lead">{t(`Du darfst hier alles ansehen und nichts ändern. Soll etwas anders werden, frag ${either(keep.value)}.`, `You may look at everything here and change nothing. If something should change, ask ${either(keep.value)}.`)}</p>{/if}
  </header>
  {#if mine?.value}<MyAccount {mine} set />{/if}
  <section class="card"><Look /></section>
  <Install />
  <Privacy />
</div>
