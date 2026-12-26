<script lang="ts">
  // A step in another app of the company, in that app's words. What goes out is read here, and one yes does it there.
  import Icon from "@cell/ui/Icon.svelte";
  import type { CardProps } from "./cards.svelte.ts";
  import { t } from "./words.ts";
  let { input }: CardProps = $props();
</script>

{#if input.text}<p class="paper">{input.text}</p>{/if}
{#if input.url}<a class="b" href={input.url} target="_blank" rel="noreferrer"><Icon name="out" size={14} />{t(`In ${input.app} ansehen`, `Look at it in ${input.app}`)}</a>{/if}

<style>
  .paper {
    padding: 20px 24px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1px var(--hl);
    line-height: 1.55;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .b {
    justify-self: start;
  }
  @media (max-width: 45em) {
    .paper {
      padding: 16px;
    }
  }
</style>
