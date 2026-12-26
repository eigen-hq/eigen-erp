<script lang="ts">
  // Beside a field's name: nobody said this, it was assumed, and why. It goes once they change it.
  import type { Said } from "./said.svelte.ts";
  import { t } from "./words.ts";
  let { said, of }: { said: Said<any>; of: string } = $props();
  const why = $derived(said.why(of));
</script>

{#if why}{" "}<small class="as" title={why}>{t("angenommen", "assumed")}<i>: {why}</i></small>{/if}
