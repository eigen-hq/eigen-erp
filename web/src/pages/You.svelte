<script lang="ts">
  // The settings of somebody who hands in receipts: their account, how the page looks, their own data.
  import { t, type Data } from "@cell/app";
  import Install from "@cell/app/Install.svelte";
  import Look from "@cell/app/Look.svelte";
  import Privacy from "@cell/app/Privacy.svelte";
  import type { Mine } from "../lib.ts";
  import MyAccount from "../parts/MyAccount.svelte";
  let { mine }: { mine: Data<Mine> } = $props();
  const who = $derived(mine.value?.keepers.slice(0, 3) ?? []);
</script>

<div class="page">
  <header class="head">
    <h1 class="headline">{t("So passt es für dich.", "The way you like it.")}</h1>
    {#if who.length}<p class="lead">{t(`Die Bücher ${who.length > 1 ? "führen" : "führt"} hier ${who.join(" und ")}. Frag dort, wenn etwas mit deinem Geld nicht stimmt.`, `${who.join(" and ")} ${who.length > 1 ? "keep" : "keeps"} the books here. Ask there if something is wrong with your money.`)}</p>{/if}
  </header>
  {#if mine.value}<MyAccount {mine} set />{/if}
  <section class="card"><Look /></section>
  <Install />
  <Privacy />
</div>
