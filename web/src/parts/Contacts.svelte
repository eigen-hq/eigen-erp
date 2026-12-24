<script lang="ts">
  // A paper with nowhere to go: the people the CRM knows there, one press each.
  import { data, t } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import { api } from "../lib.ts";
  let { partner, picked, pick }: { partner: number; picked: string; pick: (email: string) => void } = $props();
  const l = data(() => api.listContacts({ partner }));
</script>

{#if l.value?.contacts.length}
  <div class="known">
    <span>{t("Aus dem CRM", "From the CRM")}</span>
    {#each l.value.contacts as c (c.email)}
      <button type="button" class="b" aria-pressed={c.email === picked} title={c.email} onclick={() => pick(c.email)}><Avatar name={c.name} size={22} /><span>{c.name}{#if c.role}<small>{c.role}</small>{/if}</span></button>
    {/each}
  </div>
{/if}

<style>
  .known {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    padding: 10px 0;
  }
  .known > span {
    margin-right: 4px;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  @media (max-width: 640px) {
    .known > span {
      flex-basis: 100%;
    }
  }
  .b {
    height: auto;
    min-height: 44px;
    padding-block: 5px;
    text-align: left;
  }
  .b[aria-pressed="true"] {
    border-color: var(--ink);
  }
  .b span {
    display: grid;
    line-height: 1.3;
  }
  small {
    color: var(--mute);
    font-weight: 400;
  }
</style>
