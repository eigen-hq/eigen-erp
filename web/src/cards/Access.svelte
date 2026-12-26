<script lang="ts">
  // Who gets to see the books, and what they may do there.
  import { data, t, type CardProps } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import { api } from "../lib.ts";
  let { input }: CardProps = $props();
  const all = data(() => api.listKeepers({}));
  const who = $derived(all.value?.people.find((y) => [y.id, y.name, y.mail].includes(input.person)));
  const says: Record<string, string> = { look: t("Alles ansehen, nichts ändern", "Look at everything, change nothing"), change: t("Alles sehen und ändern", "See and change everything"), own: t("Nur eigene Belege und Reisen", "Only receipts and trips of their own") };
</script>

<div class="one"><Avatar name={who?.name ?? input.person} size={36} /><span><b>{who?.name ?? input.person}</b><small>{who?.mail}</small></span><b>{says[input.may] ?? input.may}</b></div>

<style>
  .one {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 14px;
  }
  span {
    flex: 1 1 200px;
    min-width: 0;
  }
  b {
    font-weight: 500;
  }
  small {
    display: block;
    color: var(--mute);
    font-size: var(--t-sm);
    overflow-wrap: anywhere;
  }
</style>
