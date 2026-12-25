<script lang="ts">
  import Icon from "@cell/ui/Icon.svelte";
  import Fault from "./Fault.svelte";
  import { lends } from "./dialog.ts";
  import { hold, hush, news, undo } from "./say.svelte.ts";
  import { t } from "./words.ts";
</script>

<div class="toasts" aria-live="polite">
  {#each news.lines as l (l.id)}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="toast" class:bad={l.fault} use:lends onpointerenter={() => hold(l.id)} onfocusin={() => hold(l.id)} onpointerleave={() => hold(l.id, 4000)} onfocusout={() => hold(l.id, 4000)}>
      {#if l.fault}<Fault fault={l.fault} small />{:else}<span class="says">{#if l.about}<b class="cut">{l.about}</b>{/if}{l.text}</span>{/if}
      {#if l.act}<button class="lk" onclick={() => (hush(l.id), undo(l.act!))}>{t("Rückgängig", "Undo")}</button>{/if}
      {#if l.button}<button class="lk" onclick={() => (hush(l.id), l.button!.press())}>{l.button.label}</button>{/if}
      <button class="x" aria-label={t("Schließen", "Close")} onclick={() => hush(l.id)}><Icon name="x" size={12} /></button>
    </div>
  {/each}
</div>

<style>
  .toasts {
    position: fixed;
    z-index: 90;
    top: 20px;
    left: 50%;
    translate: -50% 0;
    display: grid;
    justify-items: center;
    gap: 8px;
    width: min(560px, calc(100vw - 32px));
    pointer-events: none;
  }
  .toast {
    display: flex;
    align-items: center;
    gap: 14px;
    max-width: 100%;
    padding: 10px 10px 10px 18px;
    border-radius: 22px;
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: var(--shadow-lg);
    font-size: var(--t-sm);
    font-weight: 500;
    animation: popin 0.3s var(--ease) both;
    pointer-events: auto;
  }
  .says {
    display: grid;
    min-width: 0;
    line-height: 1.4;
  }
  .says b {
    font-weight: 600;
  }
  .toast .lk {
    flex: none;
    color: inherit;
    text-decoration: underline;
    text-underline-offset: 3px;
    white-space: nowrap;
  }
  .bad {
    align-items: flex-start;
    padding: 16px;
    background: var(--surface);
    color: var(--ink);
  }
  .x {
    display: grid;
    place-items: center;
    flex: none;
    width: 26px;
    height: 26px;
    border: 0;
    border-radius: 50%;
    background: color-mix(in oklch, currentColor 12%, transparent);
  }
  /* A phone is used with a thumb: the last thing said stands above the line, or above a card's buttons where there are some. */
  @media (max-width: 720px) {
    .toasts {
      top: auto;
      bottom: calc(var(--dock, 92px) + var(--away, 0px));
    }
    :global(:root:has(main .p > .bar)) .toasts {
      bottom: calc(var(--dock, 92px) + var(--away, 0px) + var(--bar, 44px) + 12px);
    }
    .toast:not(:last-child) {
      display: none;
    }
    .toast .lk,
    .x {
      min-width: 44px;
      min-height: 44px;
      margin: -8px 0;
    }
    .x {
      margin-left: -14px;
      background: none;
    }
  }
</style>
