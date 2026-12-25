<script lang="ts">
  // The page of the address one is at (pages.svelte.ts). What is given here goes to every page.
  import type { Snippet } from "svelte";
  import Empty from "./Empty.svelte";
  import { net } from "./net.svelte.ts";
  import { ahead, anew, arrivedAt, pageAt } from "./pages.svelte.ts";
  import { at } from "./router.svelte.ts";
  import { t } from "./words.ts";

  let { none, ...props }: { none?: Snippet; [prop: string]: unknown } = $props();
  const p = $derived(pageAt(at.path));
  let stuck = $state(false);
  $effect(() => {
    if (p?.page) return arrivedAt();
    if (!p) return;
    if (!p.lost) return void ahead(at.path);
    // Without a network it comes with the network, else the server has a newer page.
    if (!net.away) stuck = !anew();
  });
</script>

{#if p?.page}
  {#key p.id}<p.page {...props} id={p.id} />{/key}
{:else if p?.lost && (net.away || stuck)}
  <div class="page">
    <Empty
      mood="think"
      title={net.away ? t("Diese Seite kommt, sobald wieder Netz da ist.", "This page comes as soon as there is a connection.") : t("Diese Seite lässt sich gerade nicht öffnen.", "This page does not open right now.")}
      text={net.away ? t("Auf diesem Gerät warst du noch nicht hier. Alles andere geht weiter.", "You have not been here on this device yet. Everything else goes on.") : t("Es liegt nicht an dir, und nichts ist verloren.", "It is not your fault, and nothing is lost.")}
    >
      {#if !net.away}<button class="b p" onclick={() => location.reload()}>{t("Noch einmal versuchen", "Try again")}</button>{/if}
    </Empty>
  </div>
{:else if p}
  <div class="page" aria-busy="true"></div>
{:else if none}
  {@render none()}
{:else}
  <div class="page"><Empty mood="think" title={t("Diese Seite gibt es nicht.", "There is no such page.")}><a class="b p" href="/">{t("Zum Anfang", "To the start")}</a></Empty></div>
{/if}
