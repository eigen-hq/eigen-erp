<script lang="ts">
  // How something stands: a dot that only gets a color when it says something.
  import type { Tone } from "../lib.ts";
  let { tone, text }: { tone: Tone; text: string } = $props();
</script>

<span class="s"><i class="dot {tone || 'plain'}"></i>{text}</span>

<style>
  .s {
    display: inline-flex;
    align-items: baseline;
    gap: 8px;
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.35;
  }
  .dot {
    flex: none;
    translate: 0 -1px;
  }
  .plain {
    background: var(--ink);
  }
  .mute {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--mute);
  }
</style>
