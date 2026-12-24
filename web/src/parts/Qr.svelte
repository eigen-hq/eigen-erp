<script lang="ts">
  // The code a banking app reads: who gets how much, with which words.
  import { qr } from "@cell/ui/qr";
  let { text, label }: { text: string; label: string } = $props();
  const code = $derived(qr(text));
  const path = $derived(code?.map((row, y) => row.map((on, x) => (on ? `M${x} ${y}h1v1h-1z` : "")).join("")).join(""));
</script>

{#if code}
  <svg viewBox="-2 -2 {code.length + 4} {code.length + 4}" role="img" aria-label={label} shape-rendering="crispEdges"><rect x="-2" y="-2" width={code.length + 4} height={code.length + 4} rx="1.5" fill="#fff" /><path d={path} fill="#000" /></svg>
{/if}

<style>
  svg {
    display: block;
    width: 100%;
    height: auto;
  }
</style>
