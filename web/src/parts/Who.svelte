<script lang="ts">
  // Who a paper goes to: a name is typed, known customers come by themselves,
  // and an unknown one is simply taken in.
  import { t } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import { api, type Partner } from "../lib.ts";
  import type { Change } from "./Paper.svelte";

  let { value, picked, pick, kind = "customer", label = t("Kunde", "Customer"), placeholder = t("Für wen?", "Who is it for?"), class: cls = "e", required = false }: { value: string; picked?: number; pick: (c: Pick<Change, "partner" | "customer">) => void; kind?: string; label?: string; placeholder?: string; class?: string; required?: boolean } = $props();
  // The picked name stands until the page knows it.
  let text = $state(""), mine = $state<string>(), on = $state(false), all = $state.raw<Partner[]>([]), others = $state.raw<{ name: string; city?: string }[]>([]), at = $state(0);
  $effect(() => {
    if (!on) text = mine ?? value;
  });
  $effect(() => {
    void value;
    mine = undefined;
  });
  let n = 0;
  async function look() {
    const mine = ++n, q = text.trim();
    try {
      const r = await api.listPartners({ text: q || undefined, kind: q ? undefined : kind, limit: 6 });
      if (mine === n) (all = r.partners), (others = []), (at = 0);
      if (kind !== "customer" || q.length < 2) return;
      // Whom only the CRM knows comes a moment later, below.
      const more = await api.listPartners({ text: q, limit: 6, crm: true });
      if (mine === n) others = more.others ?? [];
    } catch {
      // Typing goes on without suggestions.
    }
  }
  const exact = $derived([...all, ...others].some((p) => p.name.toLowerCase() === text.trim().toLowerCase()));
  type Row = Partner | { name: string; city?: string; id?: undefined } | "new";
  const rows = $derived<Row[]>([...all, ...others, ...(text.trim() && !exact ? ["new" as const] : [])]);
  function take(r: Row | undefined) {
    on = false;
    if (!r) return;
    mine = r === "new" ? text.trim() : r.name;
    if (r === "new") pick({ partner: 0, customer: { name: text.trim() } });
    else if (r.id === undefined) pick({ partner: 0, customer: { name: r.name } });
    else if (r.id !== picked) pick({ partner: r.id });
  }
  function keys(e: KeyboardEvent) {
    if (!on) return void (e.key === "ArrowDown" && (e.preventDefault(), (on = true), void look()));
    if (e.key === "ArrowDown" || e.key === "ArrowUp") (e.preventDefault(), (at = (at + (e.key === "ArrowDown" ? 1 : -1) + rows.length) % Math.max(1, rows.length)));
    else if (e.key === "Enter") (e.preventDefault(), take(rows[at]));
    else if (e.key === "Escape") (e.stopPropagation(), (on = false), (text = value));
  }
  const id = $props.id();
</script>

<div class="who">
  <input
    class={cls}
    role="combobox"
    aria-label={label}
    aria-expanded={on && rows.length > 0}
    aria-controls={id}
    aria-activedescendant={on && rows.length ? `${id}-${at}` : undefined}
    aria-autocomplete="list"
    autocomplete="off"
    {placeholder}
    {required}
    bind:value={text}
    onfocus={(e) => ((on = true), e.currentTarget.select(), void look())}
    oninput={() => ((on = true), void look())}
    onkeydown={keys}
    onblur={() => (on = false)}
  />
  {#if on && rows.length}
    <div class="list" {id} role="listbox" aria-label={label}>
      {#each rows as r, i (r === "new" ? "new" : (r.id ?? r.name))}
        <!-- svelte-ignore a11y_click_events_have_key_events -->
        <div role="option" id="{id}-{i}" tabindex="-1" aria-selected={i === at} class:on={i === at} onpointerdown={(e) => (e.preventDefault(), take(r))}>
          {#if r === "new"}<span class="new">+</span><span>{t(`„${text.trim()}“ neu aufnehmen`, `Add “${text.trim()}”`)}</span>
          {:else}<Avatar name={r.name} company size={24} /><span class="cut">{r.name}</span>{#if r.id === undefined}<small>{t("aus dem CRM", "from the CRM")}</small>{:else if r.city}<small>{r.city}</small>{/if}{/if}
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .who {
    position: relative;
  }
  input {
    width: 100%;
  }
  .list {
    position: absolute;
    z-index: 30;
    top: calc(100% + 6px);
    left: -8px;
    width: max(100%, 280px);
    max-width: 78vw;
    padding: 6px;
    border-radius: var(--r-md);
    background: light-dark(#fff, var(--raised));
    box-shadow: var(--shadow-lg);
    font: 400 var(--t-sm) / 1.4 var(--font);
    animation: popin 0.16s var(--ease);
  }
  .list > div {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 40px;
    padding: 6px 8px;
    border-radius: 9px;
    cursor: pointer;
  }
  .list > div.on {
    background: var(--field);
  }
  .list > div:hover {
    background: var(--field);
  }
  small {
    margin-left: auto;
    white-space: nowrap;
    color: var(--mute);
  }
  .new {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 8px;
    background: var(--field);
    font-weight: 600;
  }
</style>
