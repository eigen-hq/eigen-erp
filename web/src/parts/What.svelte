<script lang="ts">
  // What was done: typed freely, and what stood on a paper before is offered
  // with its price. Nothing is picked unless someone goes there.
  import { shortDay, t } from "@cell/app";
  import { exact, one, type Price } from "../lib.ts";
  let { value, prices, theirs = [], label, type, take, left, keys }: { value: string; prices: Price[]; /** What this customer got before, the latest first. */ theirs?: Price[]; label: string; type: (title: string) => void; take: (p: Price) => void; /** The field is left. */ left?: () => void; keys: (e: KeyboardEvent) => void } = $props();
  const id = $props.id();
  let on = $state(false), at = $state(-1);
  const words = $derived(value.toLowerCase().split(/[\s,]+/).filter(Boolean));
  const rows = $derived.by(() => {
    if (!on) return [];
    const said = value.trim().toLowerCase();
    if (!said) return (theirs.length ? theirs : prices).slice(0, 6);
    const l = prices.filter((p) => p.title.toLowerCase() !== said && words.every((w) => `${p.title} ${p.text ?? ""}`.toLowerCase().includes(w)));
    const first = (p: Price) => (said && p.title.toLowerCase().startsWith(said) ? 0 : 1);
    return l.sort((a, b) => first(a) - first(b)).slice(0, 6);
  });
  const unit = (k: string) => (k === "piece" || k === "flat" ? "" : t(" je ", " per ") + one(k));
  const from = (p: Price) => (p.theirsOn ? t(`so zuletzt am ${shortDay(p.theirsOn)}`, `their last price, ${shortDay(p.theirsOn)}`) : p.set ? "" : p.last ? t(`zuletzt ${shortDay(p.last)}`, `last ${shortDay(p.last)}`) : "");
  // On a full page the list may open below what one sees.
  let list = $state<HTMLElement>();
  $effect(() => {
    if (rows.length) list?.scrollIntoView({ block: "nearest" });
  });
  function pick(p: Price | undefined) {
    on = false;
    if (p) take(p);
  }
  function press(e: KeyboardEvent) {
    const n = rows.length;
    if (n && !e.altKey && (e.key === "ArrowDown" || (e.key === "ArrowUp" && at >= 0))) (e.preventDefault(), (at = e.key === "ArrowDown" ? (at + 1) % n : at - 1));
    else if (!on && e.key === "ArrowDown" && !e.altKey && !value.includes("\n")) (e.preventDefault(), (on = true), (at = 0));
    else if (n && at >= 0 && e.key === "Enter") (e.preventDefault(), pick(rows[at]));
    else if (n && e.key === "Escape") (e.stopPropagation(), (on = false));
    else keys(e);
  }
</script>

<div class="what">
  <textarea
    class="e name"
    rows="1"
    role="combobox"
    aria-label={label}
    aria-expanded={rows.length > 0}
    aria-controls={id}
    aria-autocomplete="list"
    aria-activedescendant={at >= 0 && rows.length ? `${id}-${at}` : undefined}
    placeholder={t("Was wurde gemacht?", "What was done?")}
    {value}
    oninput={(e) => ((at = -1), (on = e.currentTarget.value.trim().length > 1), type(e.currentTarget.value))}
    onkeydown={press}
    onfocus={() => value.trim() || !theirs.length || ((at = -1), (on = true))}
    onblur={() => ((on = false), left?.())}
  ></textarea>
  {#if rows.length}
    <div class="list" {id} bind:this={list} role="listbox" aria-label={t("Schon einmal berechnet", "Billed before")}>
      {#each rows as p, i (p.title + p.unit)}
        <!-- svelte-ignore a11y_click_events_have_key_events -->
        <div role="option" id="{id}-{i}" tabindex="-1" aria-selected={i === at} class:on={i === at} onpointerdown={(e) => (e.preventDefault(), pick(p))}>
          <span><b>{p.title}</b>{#if p.text}<small class="cut">{p.text}</small>{/if}</span><span class="end"><b>{exact(p.theirs || p.price)}{unit(p.unit)}</b>{#if from(p)}<small>{from(p)}</small>{/if}</span>
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .what {
    position: relative;
  }
  .name {
    font-weight: 600 !important;
  }
  .list {
    position: absolute;
    z-index: 30;
    top: calc(100% + 6px);
    left: -8px;
    width: max(100%, 420px);
    max-width: 82vw;
    padding: 6px;
    border-radius: var(--r-md);
    background: light-dark(#fff, var(--raised));
    box-shadow: var(--shadow-lg);
    color: var(--ink);
    font: 400 var(--t-sm) / 1.4 var(--font);
    animation: popin 0.16s var(--ease);
    scroll-margin-bottom: 110px; /* above the line one talks to */
  }
  .list > div {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    min-height: 44px;
    padding: 6px 10px;
    border-radius: 9px;
    cursor: pointer;
  }
  .list > div:is(.on, :hover) {
    background: var(--field);
  }
  .list span {
    display: grid;
    min-width: 0;
  }
  .list b {
    font-weight: 500;
  }
  .end {
    flex: none;
    justify-items: end;
    white-space: nowrap;
  }
  small {
    color: var(--mute);
  }
</style>
