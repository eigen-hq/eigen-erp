<script lang="ts">
  // An agent's prose with its marks and links (see prose.ts): no HTML.
  import { prose, type Block, type Inline, type Leads } from "./prose.ts";
  let { text, leads }: { text: string; leads?: Leads } = $props();
  const all = $derived(prose(text, leads));
</script>

{#snippet line(parts: Inline[])}
  <!-- one line on purpose: whitespace between the tags would show in the text -->
  {#each parts as x, i (i)}{#if x.t === "text"}{x.v}{:else if x.t === "bold"}<strong>{@render line(x.parts)}</strong>{:else if x.t === "code"}<code>{x.v}</code>{:else}<a class="lk" href={x.href} target={x.href.startsWith("http") ? "_blank" : undefined} rel="noreferrer">{x.v}</a>{/if}{/each}
{/snippet}

{#snippet draw(blocks: Block[])}
  {#each blocks as b, i (i)}
    {#if b.t === "p"}<p>{@render line(b.parts)}</p>
    {:else if b.t === "ul"}<ul>{#each b.items as it, j (j)}<li>{@render line(it)}</li>{/each}</ul>
    {:else if b.t === "ol"}<ol start={b.start}>{#each b.items as it, j (j)}<li>{@render line(it)}</li>{/each}</ol>
    {:else if b.t === "quote"}<blockquote>{@render draw(b.blocks)}</blockquote>
    {:else if b.t === "table"}<div class="tb"><table><thead><tr>{#each b.head as c, j (j)}<th>{@render line(c)}</th>{/each}</tr></thead><tbody>{#each b.rows as r, j (j)}<tr>{#each r as c, n (n)}<td>{@render line(c)}</td>{/each}</tr>{/each}</tbody></table></div>{/if}
  {/each}
{/snippet}

<div class="prose">{@render draw(all)}</div>

<style>
  .prose { display: grid; gap: 0.6em; max-width: 60ch; user-select: text; -webkit-user-select: text; }
  p, li { white-space: pre-line; text-wrap: pretty; overflow-wrap: anywhere; }
  ul, ol { display: grid; gap: 0.3em; padding-left: 1.3em; list-style: disc; }
  ol { list-style: decimal; }
  li::marker { color: var(--mute); }
  blockquote { display: grid; gap: 0.6em; margin: 0; padding: 12px 16px; border-radius: 14px; background: var(--shade); }
  .tb { overflow-x: auto; scrollbar-width: none; }
  table { border-collapse: collapse; font-size: var(--t-body); font-variant-numeric: tabular-nums; }
  th, td { padding: 7px 20px 7px 0; border-bottom: 1px solid var(--hl); text-align: left; vertical-align: top; }
  th { color: var(--mute); font-size: var(--t-sm); font-weight: 500; }
  tr:last-child td { border-bottom: 0; }
  code { padding: 0.05em 0.35em; border-radius: 5px; background: var(--shade); font: inherit; font-size: 0.92em; white-space: pre-wrap; }
</style>
