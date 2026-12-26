<script lang="ts">
  // The detail one click deeper, over the page. On a phone it comes from below.
  import Icon from "@cell/ui/Icon.svelte";
  import type { Snippet } from "svelte";
  import { dialog } from "./dialog.ts";
  import { more } from "./more.ts";
  import { soon } from "./say.svelte.ts";
  import { t } from "./words.ts";
  /** A sheet lies over everything, the line and the bar on a phone too, wherever in the page it was opened. */
  function over(box: HTMLElement) {
    document.body.append(box);
    // A field that asks for it has the keyboard first.
    if (!box.querySelector("[data-first]")) box.querySelector("[autofocus]")?.setAttribute("data-first", "");
    soon(); // what was said before does not lie over the title
    const open = dialog(box.querySelector<HTMLElement>('[role="dialog"]')!);
    return { destroy: () => (open.destroy(), box.remove()) };
  }
  let { title, wide = false, onclose, children, foot, lead }: { title: string; wide?: boolean; onclose: () => void; children: Snippet; foot?: Snippet; lead?: Snippet } = $props();
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && !e.defaultPrevented && onclose()} />
<div use:over>
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="back" onclick={onclose}></div>
  <div class="sheet" class:wide role="dialog" aria-label={title} tabindex="-1">
    <div class="top">
      <h2 class="t">{@render lead?.()}<span>{title}</span></h2>
      <button class="x" aria-label={t("Schließen", "Close")} onclick={onclose}><Icon name="x" size={14} /></button>
    </div>
    <div class="body" use:more={"y"}>{@render children()}</div>
    {#if foot}<div class="foot acts">{@render foot()}</div>{/if}
  </div>
</div>

<style>
  .back {
    position: fixed;
    inset: 0;
    z-index: 70;
    background: color-mix(in oklch, #000 44%, transparent);
    animation: fadein 0.25s var(--ease) both;
    touch-action: none;
  }
  .sheet {
    position: fixed;
    z-index: 71;
    top: 64px;
    left: calc(var(--nav-w) + (100vw - var(--nav-w)) / 2);
    translate: -50% 0;
    width: min(480px, calc(100vw - var(--nav-w) - 2 * var(--s5)));
    max-height: calc(100dvh - 96px);
    display: flex;
    flex-direction: column;
    padding: var(--s5);
    border-radius: var(--r-screen);
    background: var(--surface);
    box-shadow: var(--shadow-lg);
    outline: 0;
    animation: sheetin 0.32s var(--ease) both;
  }
  .wide {
    width: min(760px, calc(100vw - var(--nav-w) - 2 * var(--s5)));
  }
  .top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    margin-bottom: var(--s4);
    flex: none;
  }
  .t {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
  }
  .x {
    display: grid;
    place-items: center;
    flex: none;
    width: 32px;
    height: 32px;
    border: 0;
    border-radius: 50%;
    background: var(--field);
  }
  .body {
    min-height: 0;
    margin: 0 calc(var(--s5) * -1);
    padding: 2px var(--s5);
    overflow-y: auto;
  }
  .foot {
    flex: none;
    padding-top: var(--s4);
  }
  @media (max-width: 45em) {
    .sheet,
    .wide {
      top: auto;
      bottom: 0;
      left: 0;
      translate: none;
      width: 100vw;
      max-height: calc(100dvh - 72px);
      border-radius: var(--r-screen) var(--r-screen) 0 0;
      padding-bottom: max(var(--s5), env(safe-area-inset-bottom));
    }
    /* A form that fills itself keeps its height, and with it the place of every field. */
    .sheet:has(:global(form .say)) {
      height: calc(100dvh - 72px);
    }
    .sheet:has(:global(form .say)) .body {
      flex: 1;
    }
  }
</style>
