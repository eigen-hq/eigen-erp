<script lang="ts">
  // Nothing here yet: what this place is for, and the one step that fills it.
  import Mascot from "@cell/ui/Mascot.svelte";
  import type { Mood } from "@cell/ui/mascot";
  import type { Snippet } from "svelte";
  let { mood = "neutral", title, text = "", children }: { mood?: Mood; title: string; text?: string; children?: Snippet } = $props();
</script>

<div class="e">
  <Mascot {mood} size={56} look />
  <h2>{title}</h2>
  {#if text}<p>{text}</p>{/if}
  {#if children}<div class="acts">{@render children()}</div>{/if}
</div>

<style>
  .e {
    display: grid;
    justify-items: center;
    gap: 8px;
    padding: var(--s8) var(--s4);
    text-align: center;
  }
  h2 {
    margin-top: 8px;
    max-width: 26ch;
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    text-wrap: balance;
  }
  p {
    max-width: 46ch;
    color: var(--t2);
    text-wrap: pretty;
  }
  .acts {
    margin-top: 12px;
    justify-content: center;
  }
</style>
