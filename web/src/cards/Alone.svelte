<script lang="ts">
  // A habit the agent may take over: nothing to look at, only to agree to.
  import { t, type CardProps } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  let { input }: CardProps = $props();
</script>

{#if input.change?.alone}<p class="t2"><Icon name="set" size={14} /> {t("Du kannst es jederzeit in den Einstellungen zurücknehmen.", "You can take it back in the settings at any time.")}</p>{/if}

<style>
  p {
    display: flex;
    align-items: center;
    gap: 8px;
  }
</style>
