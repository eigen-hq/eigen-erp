<script lang="ts" module>
  import type { Doc } from "../lib.ts";
  export type Reply = Doc["replies"][number];
</script>

<script lang="ts">
  // What a customer wrote, on their page or by mail, in their own words.
  import { day, fileURL, t, time } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  let { reply }: { reply: Reply } = $props();
</script>

<figure>
  {#if reply.forged}<p class="odd"><Icon name="warn" size={14} /><span>{t("Kommt nicht von der Adresse, die sie nennt.", "Does not come from the address it names.")}</span></p>{/if}
  {#if reply.text}<blockquote>{reply.text}</blockquote>{/if}
  {#each reply.files ?? [] as f (f.file)}<a class="b sm" href={fileURL(f.file)} target="_blank" rel="noopener"><Icon name="clip" size={14} /><span>{f.name}</span></a>{/each}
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
  .odd {
    display: flex;
    gap: 6px;
    margin: 0;
    color: var(--warn-ink);
    font-size: var(--t-sm);
  }
  .b {
    justify-self: start;
    max-width: 100%;
  }
  .b span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  figcaption {
    color: var(--mute);
    font-size: var(--t-sm);
  }
</style>
