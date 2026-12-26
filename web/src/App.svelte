<script lang="ts">
  // Who keeps the books gets the office, who may look at them the same without a pen. Everybody else has a
  // place for their own receipts and trips.
  import Start from "@cell/app/Start.svelte";
  import "./cards/index.ts";
  import Office from "./Office.svelte";
</script>

<Start>
  {#snippet children(me)}
    {#if me.more.keeps}<Office {me} />{:else if me.more.looks}{#await import("./Reader.svelte") then { default: Reader }}<Reader {me} />{/await}{:else}{#await import("./Staff.svelte") then { default: Staff }}<Staff {me} />{/await}{/if}
  {/snippet}
</Start>

<style>
  /* A field for a day is wider by itself than half a phone. */
  :global(.field > input) {
    min-width: 0;
  }
</style>
