<script lang="ts">
  // A receipt as it came in: its pages as pictures, large on a click.
  import { fileURL, t } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  let { pages, small = false, name = "" }: { pages: number[]; small?: boolean; name?: string } = $props();
  let big = $state(0), box = $state<HTMLDialogElement>();
  const open = (id: number) => ((big = id), box?.showModal());
</script>

<div class="slip" class:small>
  {#each small ? pages.slice(0, 1) : pages as p, i (p)}
    <button onclick={() => open(p)} aria-label={t(`${name} groß ansehen, Seite ${i + 1}`, `See ${name} large, page ${i + 1}`)}><img src={fileURL(p)} alt={t(`Beleg ${name}`, `Bill ${name}`)} loading="lazy" /></button>
  {:else}
    <div class="none"><Icon name="clip" size={22} /><span>{t("Ohne Beleg", "No paper")}</span></div>
  {/each}
</div>
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog bind:this={box} onclick={() => box?.close()} aria-label={t("Beleg groß", "The bill, large")}>
  {#if big}<img src={fileURL(big)} alt={t(`Beleg ${name}`, `Bill ${name}`)} />{/if}
  <button class="b" onclick={() => box?.close()}><Icon name="x" size={14} />{t("Schließen", "Close")}</button>
</dialog>

<style>
  .slip {
    display: grid;
    gap: 12px;
  }
  .slip button {
    display: block;
    width: 100%;
    padding: 0;
    border: 0;
    border-radius: 6px;
    background: #fff;
    overflow: hidden;
    cursor: zoom-in;
    box-shadow:
      0 0 0 1px #17181c14,
      0 1px 2px #0000001f,
      0 18px 44px -18px #00000047;
  }
  .slip img {
    display: block;
    width: 100%;
    height: auto;
  }
  .small button {
    max-height: 300px;
  }
  :global(:root[style*="dark"]) .slip img {
    filter: brightness(0.94);
  }
  .none {
    display: grid;
    place-items: center;
    place-content: center;
    gap: 8px;
    aspect-ratio: 210 / 240;
    border: 1.5px dashed var(--hl3);
    border-radius: 6px;
    color: var(--mute);
  }
  .small .none {
    aspect-ratio: 3 / 2;
  }
  dialog {
    max-width: 100vw;
    max-height: 100dvh;
    width: 100vw;
    height: 100dvh;
    padding: 24px;
    border: 0;
    background: none;
    overflow: auto;
    cursor: zoom-out;
  }
  dialog::backdrop {
    background: #000000b8;
  }
  dialog img {
    display: block;
    width: min(1000px, 100%);
    margin: 0 auto 64px;
    border-radius: 6px;
  }
  dialog .b {
    position: fixed;
    right: 20px;
    bottom: 20px;
  }
</style>
