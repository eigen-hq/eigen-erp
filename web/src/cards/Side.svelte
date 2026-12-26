<script lang="ts">
  // The thing itself on the left, what matters about it on the right.
  import type { Snippet } from "svelte";
  let { picture, children, href, label, after = false }: { picture: Snippet; children: Snippet; href?: string; label?: string; /** On a phone the words come first. */ after?: boolean } = $props();
</script>

<div class="room">
  <div class="side" class:after>
    <div class="pic">
      <div class="desk">{@render picture()}</div>
      {#if href}<a class="lk" {href}>{label}</a>{/if}
    </div>
    <div class="say">{@render children()}</div>
  </div>
</div>

<style>
  /* A card stands on a page or in the conversation: how it is laid out goes by the room it has there. */
  .room {
    container-type: inline-size;
  }
  .side {
    display: grid;
    grid-template-columns: minmax(0, 340px) minmax(0, 1fr);
    gap: 24px;
    align-items: start;
  }
  .pic {
    display: grid;
    gap: 10px;
    font-size: var(--t-sm);
  }
  /* A long paper stands in a pocket: cut off clean, and what one sees of it stays easy to read. */
  .desk {
    position: relative;
    max-width: 356px;
    max-height: 330px;
    margin: -8px;
    padding: 8px;
    overflow: hidden;
  }
  .desk::after {
    content: "";
    position: absolute;
    inset: auto 0 0;
    height: 10px;
    border-bottom: 1px solid var(--hl3);
    background: linear-gradient(transparent, #17181c1f);
  }
  .lk {
    justify-self: start;
    padding: 4px 0;
  }
  .say {
    display: grid;
    gap: 14px;
    align-content: start;
    min-width: 0;
  }
  @container (max-width: 36rem) {
    .side {
      grid-template-columns: minmax(0, 1fr);
      gap: 16px;
    }
    .desk {
      max-height: 240px;
    }
    .after .say {
      order: -1;
    }
  }
</style>
