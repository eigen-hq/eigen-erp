<script lang="ts">
  // A few facts, label and value.
  let { rows }: { rows: ([string, string] | false | undefined | "" | 0)[] } = $props();
</script>

<dl>{#each rows as r, i (i)}{#if r}<dt>{r[0]}</dt><dd>{r[1]}</dd>{/if}{/each}</dl>

<style>
  dl {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 8px 20px;
  }
  dt {
    color: var(--mute);
  }
  dd {
    overflow-wrap: anywhere;
    font-variant-numeric: tabular-nums;
  }
</style>
