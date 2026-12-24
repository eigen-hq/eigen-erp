<script lang="ts">
  // The kinds of cost to pick from: what this company has most first, the
  // rest one press deeper.
  import { t } from "@cell/app";
  import type { Out } from "../lib.ts";
  let { all, off = false, pick }: { all: Out<"listCategories">["categories"]; off?: boolean; pick: (key: string) => void } = $props();
  let more = $state(false);
  const sorted = $derived(all.toSorted((a, b) => (b.used ?? 0) - (a.used ?? 0)));
</script>

<div class="chips">
  {#each more ? sorted : sorted.slice(0, 6) as c (c.key)}<button class="b sm" disabled={off} onclick={() => pick(c.key)}>{c.name}</button>{/each}
  {#if !more && all.length > 6}<button class="b q sm" onclick={() => (more = true)}>{t("Etwas anderes …", "Something else …")}</button>{/if}
</div>

<style>
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
</style>
