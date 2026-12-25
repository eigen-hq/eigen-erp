<script lang="ts">
  // The card of forgetPerson, which an AI may only prepare: what a yes deletes stands on it.
  import type { CardProps } from "./cards.svelte.ts";
  let { input, change, done }: CardProps = $props();
</script>

{#if typeof input.ref === "string" && !done}
  {#await import("./Forgetting.svelte") then m}<m.default ref={input.ref} {input} {change} />{/await}
{/if}
