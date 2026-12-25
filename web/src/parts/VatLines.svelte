<script lang="ts">
  // The fields of the VAT return with their numbers, to copy one by one and to
  // see the papers behind each.
  import { num, shortDay, t, tell } from "@cell/app";
  import Sheet from "@cell/app/Sheet.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, exact, pageOf, type Out } from "../lib.ts";
  let { v }: { v: Out<"getVat"> } = $props();
  type Line = Out<"getVat">["lines"][number];
  let open = $state<Line>();
  let papers = $state<Out<"getVat">["behind"]>();
  const look = async (l: Line) => {
    papers = undefined;
    open = l;
    papers = (await api.getVat({ period: v.period, box: l.box })).behind;
  };
  /** As the form takes it, in German always. */
  const typed = (n: number, whole: boolean) => new Intl.NumberFormat("de-DE", { useGrouping: false, minimumFractionDigits: whole ? 0 : 2, maximumFractionDigits: whole ? 0 : 2 }).format(n);
  const copy = async (s: string) => (await navigator.clipboard.writeText(s), tell(t(`${s} kopiert.`, `Copied ${s}.`)));
</script>

{#snippet value(box: string, n: number, whole: boolean)}
  <button class="v" onclick={() => copy(typed(n, whole))} aria-label={t(`Feld ${box}: ${typed(n, whole)} kopieren`, `Copy field ${box}: ${typed(n, whole)}`)}><i>{box}</i><b>{whole ? num(n) : exact(n).replace(/\s?€/, "")}</b><Icon name="copy" size={12} /></button>
{/snippet}

<ul>
  {#each v.lines as l (l.box)}
    <li>
      <button class="name" onclick={() => look(l)}>{l.name}{#if l.base && l.tax && !l.taxBox}<small>{t(`macht ${exact(l.tax)} Steuer, das rechnet ELSTER selbst`, `makes ${exact(l.tax)} of tax, ELSTER works that out`)}</small>{/if}</button>
      <span class="vs">{#if l.base}{@render value(l.box, l.base, true)}{/if}{#if l.taxBox || !l.base}{@render value(l.taxBox || l.box, l.tax ?? 0, false)}{/if}</span>
    </li>
  {/each}
  <li class="sum"><span class="name">{v.due < 0 ? t("Bekommt ihr zurück", "You get back") : t("Zu zahlen", "To pay")}</span><span class="vs">{@render value("83", v.due, false)}</span></li>
</ul>

{#if open}
  <Sheet title={open.name} onclose={() => (open = undefined)}>
    {#if !papers}<div class="wait" style:height="200px"></div>
    {:else}<div class="rows">{#each papers as p, i (i)}<a class="row" href={pageOf(p.ref)} onclick={() => (open = undefined)}><span class="mute small d">{shortDay(p.day)}</span><span class="mid">{p.name}<small>{[p.number, p.what === "early" ? t("Skonto abgezogen", "discount taken") : p.what === "paid" ? t("Geld dafür gekommen", "money came in for it") : p.what === "lost" ? t("aufgegeben", "given up") : ""].filter(Boolean).join(", ")}</small></span><b>{exact(p.net || p.tax || 0)}</b></a>{/each}</div>{/if}
  </Sheet>
{/if}

<style>
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 6px 20px;
    padding: 8px 0;
  }
  li + li {
    border-top: 1px solid var(--hl);
  }
  .name {
    flex: 1 1 220px;
    min-width: 0;
    padding: 4px 0;
    border: 0;
    background: none;
    text-align: left;
  }
  button.name:hover {
    text-decoration: underline;
    text-decoration-color: var(--mute);
    text-underline-offset: 3px;
  }
  small {
    display: block;
    color: var(--mute);
  }
  .sum .name {
    font-weight: 600;
  }
  .vs {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .v {
    display: inline-flex;
    align-items: center;
    gap: 10px;
    min-height: 34px;
    padding: 0 12px 0 6px;
    border: 0;
    border-radius: var(--r-sm);
    background: var(--field);
    font-variant-numeric: tabular-nums;
  }
  .v:hover {
    background: var(--tint-ink);
  }
  .v i {
    display: grid;
    place-items: center;
    min-width: 28px;
    height: 24px;
    border-radius: 5px;
    background: var(--card, var(--bg));
    color: var(--t2);
    font-size: var(--t-cap);
    font-style: normal;
  }
  .v b {
    min-width: 72px;
    font-weight: 500;
    text-align: right;
  }
  .v :global(svg) {
    color: var(--mute);
  }
  .rows small {
    overflow-wrap: anywhere;
  }
  .d {
    flex: none;
    width: 64px;
  }
  .row b {
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
</style>
