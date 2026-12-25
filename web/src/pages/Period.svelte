<script lang="ts">
  // One month, or what a year's longer time costs ahead: /months/2026-11, /months/2027-advance.
  import { at, go } from "@cell/app";
  import Ahead from "./Ahead.svelte";
  import Month from "./Month.svelte";
  const month = $derived(/^\/months\/(\d{4}-\d{2})$/.exec(at.path)?.[1]), year = $derived(Number(/^\/months\/(\d{4})-advance$/.exec(at.path)?.[1] ?? 0));
  $effect(() => void (month || year || !at.path.startsWith("/months/") || go("/months", true)));
</script>

{#key at.path}{#if month}<Month {month} />{:else if year}<Ahead {year} />{/if}{/key}
