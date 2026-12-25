<script lang="ts" module>
  import type { Doc } from "../lib.ts";
  export type Reply = Doc["replies"][number];
</script>

<script lang="ts">
  // What a customer wrote on their page, in their own words.
  import { day, t, time } from "@cell/app";
  let { reply }: { reply: Reply } = $props();
</script>

<figure>
  {#if reply.text}<blockquote>{reply.text}</blockquote>{/if}
  <figcaption>{reply.name ? reply.name + ", " : ""}{day(reply.at)}, {time(reply.at)}{#if reply.answeredAt}{t(`, beantwortet ${day(reply.answeredAt)}`, `, answered ${day(reply.answeredAt)}`)}{/if}</figcaption>
</figure>

<style>
  figure {
    display: grid;
    gap: 6px;
    min-width: 0;
    margin: 0;
  }
  blockquote {
    margin: 0;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--field);
    line-height: 1.5;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
  figcaption {
    color: var(--mute);
    font-size: var(--t-sm);
  }
</style>
