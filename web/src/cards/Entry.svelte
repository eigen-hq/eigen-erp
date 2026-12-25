<script lang="ts">
  // Money that came or went, and the paper it probably belongs to.
  import { data, day, t, type CardProps } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, exact, pageOf, signed } from "../lib.ts";
  let { input }: CardProps = $props();
  const d = data(() => api.getEntry({ id: input.entry }), ["entry", "payment"]);
  const e = $derived(d.value?.entry);
  const papers = $derived((input.papers ?? []).map((p: { ref: string; sum?: number }) => ({ ...p, c: d.value?.candidates.find((c) => c.ref === p.ref) })));
  const left = $derived(papers.reduce((s: number, p: any) => s + (p.c && !p.c.printed ? p.c.rest - (p.sum ?? p.c.rest) : 0), 0));
</script>

{#if e}
  <div class="pair">
    <div class="end">
      <span>{t("Auf dem Konto", "On the account")}, {day(e.day)}</span>
      <b class="t-num">{signed(e.sum)}</b>
      <span>{e.name}</span>
      {#if e.text}<small>{e.text}</small>{/if}
    </div>
    <div class="arm" aria-hidden="true"><Icon name="arrow" size={18} /></div>
    <div class="ps">
      {#each papers as p (p.ref)}
        <a class="end leaf" href={pageOf(p.ref)}><span>{p.ref.startsWith("document") ? t("Rechnung", "Invoice") : t("Beleg", "Bill")} {p.c?.text}</span><b class="t-num">{p.c?.printed ?? exact(p.c?.rest ?? p.sum ?? 0)}</b><span>{p.c?.name}</span>{#if p.c?.printed && p.c.rest}<span>{t(`etwa ${exact(p.c.rest)}`, `about ${exact(p.c.rest)}`)}</span>{/if}</a>
      {/each}
    </div>
  </div>
  {#if left > 0.004}<p class="t2">{t(`Danach bleiben noch ${exact(left)} offen.`, `After that ${exact(left)} are still open.`)}</p>{/if}
{/if}

<style>
  .pair {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
    gap: 16px;
    align-items: center;
  }
  .ps {
    display: grid;
    gap: 8px;
  }
  .end {
    display: grid;
    gap: 2px;
    padding: 18px 20px;
    border-radius: var(--r-md);
    background: var(--field);
  }
  .end > span,
  small {
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .t-num {
    font-size: 1.5rem;
  }
  .leaf {
    border-radius: 6px;
    background: light-dark(#fff, #f1f0ee);
    color: #17181c;
    box-shadow:
      0 0 0 1px #17181c14,
      0 8px 18px -12px #00000059;
  }
  .leaf > span {
    color: #64676e;
  }
  @container (max-width: 35rem) {
    .pair {
      grid-template-columns: minmax(0, 1fr);
      gap: 8px;
    }
    .arm {
      justify-self: center;
      rotate: 90deg;
    }
  }
</style>
