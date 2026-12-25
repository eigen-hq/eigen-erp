<script lang="ts">
  // Files that go along with something: each by its name, opened with a press, taken out again where one may.
  import Icon from "@cell/ui/Icon.svelte";
  import { fileOf, type Uploaded } from "./api.ts";
  import { data } from "./data.svelte.ts";
  import { view } from "./view.svelte.ts";
  import { t } from "./words.ts";

  let { ids, drop }: { ids: number[]; /** Takes one out. Left out: they are only there to look at. */ drop?: (id: number) => void } = $props();
  const files = data(async (): Promise<Uploaded[]> => Promise.all(ids.map((id) => fileOf(id).catch(() => ({ id, name: t("Eine Datei, die es nicht mehr gibt", "A file that is no longer there"), mime: "", size: 0 })))));
  const size = (n: number) => (n >= 1e6 ? `${(n / 1e6).toLocaleString(undefined, { maximumFractionDigits: 1 })} MB` : `${Math.max(1, Math.round(n / 1e3))} KB`);
</script>

{#if files.value?.length}
  <ul aria-label={t("Anhänge", "Attachments")}>
    {#each files.value as f (f.id)}
      <li>
        <button type="button" class="file" disabled={!f.size} onclick={() => view(f, files.value)}><Icon name="clip" size={14} /><span class="cut">{f.name}</span>{#if f.size}<small>{size(f.size)}</small>{/if}</button>
        {#if drop}<button type="button" class="x" aria-label={t(`${f.name} weglassen`, `Leave ${f.name} out`)} onclick={() => drop(f.id)}><Icon name="x" size={12} /></button>{/if}
      </li>
    {/each}
  </ul>
{/if}

<style>
  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    max-width: 100%;
    border-radius: var(--r-sm);
    background: var(--field);
  }
  button {
    display: flex;
    align-items: center;
    min-width: 0;
    height: 36px;
    border: 0;
    border-radius: inherit;
    background: none;
  }
  .file {
    gap: 8px;
    padding: 0 12px;
  }
  .file:not(:disabled):hover .cut {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  small {
    flex: none;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .x {
    justify-content: center;
    width: 32px;
    margin-left: -8px;
    color: var(--mute);
  }
  .x:hover {
    color: var(--ink);
  }
</style>
