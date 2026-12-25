<script lang="ts">
  // The thing itself on the left, what matters about it on the right.
  import type { Snippet } from "svelte";
  let { picture, children, href, label, after = false }: { picture: Snippet; children: Snippet; href?: string; label?: string; /** On a phone the words come first. */ after?: boolean } = $props();
</script>

<div class="side" class:after>
  <div class="pic">
    <div class="desk">{@render picture()}</div>
    {#if href}<a class="lk" {href}>{label}</a>{/if}
  </div>
  <div class="say">{@render children()}</div>
</div>

<style>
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
  .desk {
    max-height: 330px;
    margin: -8px;
    padding: 8px;
    overflow: hidden;
    mask-image: linear-gradient(#000 82%, transparent);
  }
  .say {
    display: grid;
    gap: 14px;
    align-content: start;
    min-width: 0;
  }
  @container (max-width: 640px) {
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
