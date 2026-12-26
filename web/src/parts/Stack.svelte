<script lang="ts">
  // The pile on the desk: everything that needs a yes, one at a time. What is
  // done goes off the pile and the next one lies on top. An empty desk only
  // says "all done" when it is: before that comes what else helps, with its step.
  import { Doing, first, go, moves, t, type Data, type Proposal as P } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Menu from "@cell/app/Menu.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Proposal from "@cell/app/Proposal.svelte";
  import { tick } from "svelte";
  import { fly } from "svelte/transition";
  import { api, pageOf, type Today } from "../lib.ts";
  let { read, name, next, rest = false }: { read: Data<{ proposals: P[] }>; name: string; next?: Today["next"]; rest?: boolean } = $props();
  const doing = new Doing();
  // The invoice comes onto this desk, where it is looked at and sent.
  const bill = () =>
    doing.do(async () => {
      await api.billProject({ project: next!.project!, until: next!.until, offer: true });
      await read.again();
      await tick();
      desk?.focus({ preventScroll: true });
    }, true);
  const all = $derived(read.value?.proposals ?? []);
  let picked = $state(0), from = $state(1), desk = $state<HTMLElement>();
  const i = $derived(Math.max(0, all.findIndex((p) => p.id === picked)));
  const p = $derived(all[i]);
  const show = (n: number) => {
    from = n > i ? 1 : -1;
    picked = all[(n + all.length) % all.length]?.id ?? 0;
  };
  async function again(done: P) {
    from = 1;
    const at = all.findIndex((x) => x.id === done.id);
    if (at >= 0) picked = (all[at + 1] ?? all[at - 1])?.id ?? 0; // else the next one lies on top already
    await read.again();
    // Transfers are prepared: the last step is the person's, at their bank.
    if ((done.op === "preparePayments" || (done.op === "chooseAccount" && done.input.prepare !== false)) && (await api.getPayments()).batches[0]?.transfers.some((x) => Date.now() - Date.parse(x.at) < 60_000)) return void (await go("/expenses?pay"));
    await tick();
    desk?.focus({ preventScroll: true }); // whoever works with the keyboard goes on with the next one
  }
  const hour = new Date().getHours();
</script>

{#if !read.value}<div class="wait" style:height="340px"></div>
{:else if !p && next}
  <section class="card free" bind:this={desk} tabindex="-1">
    <Mascot mood={next.do ? "neutral" : "happy"} size={64} look />
    <div class="say">
      <h2>{next.title}</h2>
      <p>{next.why}</p>
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    </div>
    {#if next.do && next.project}<button class="b p l" disabled={doing.now} onclick={bill}><Icon name="files" size={14} />{next.do}</button>
    {:else if next.do && next.ref}<a class="b p l" href={pageOf(next.ref)}>{next.do}</a>{/if}
  </section>
{:else if !p}
  <section class="card free" bind:this={desk} tabindex="-1">
    <Mascot mood="happy" size={64} look />
    <div>
      <h2>{t("Der Tisch ist leer.", "The desk is clear.")}</h2>
      <p>{rest ? t("Ein Ja brauche ich gerade nicht. Was nur du tun kannst, steht gleich darunter.", "I need no yes right now. What only you can do is right below.") : hour >= 16 || hour < 4 ? t(`Alles erledigt. Schönen Feierabend, ${first(name)}.`, `All done. Have a good evening, ${first(name)}.`) : t("Ich melde mich, sobald etwas ein Ja von dir braucht.", "I will let you know as soon as something needs your yes.")}</p>
    </div>
  </section>
{:else}
  <div class="pile" class:two={all.length > 1} class:three={all.length > 2}>
    <section class="card ready" bind:this={desk} tabindex="-1" aria-label={t("Braucht dein Ja", "Needs your yes")}>
      {#if all.length > 1}
        <nav aria-label={t("Der Stapel", "The pile")}>
          <Menu label={t(`${i + 1} von ${all.length}, alle zeigen`, `${i + 1} of ${all.length}, show all`)} class="b" items={all.map((x, n) => ({ label: x.title, press: () => show(n) }))}>{t(`${i + 1} von ${all.length}`, `${i + 1} of ${all.length}`)}<Icon name="caret" size={12} /></Menu>
          <button class="b round" aria-label={t("Voriges", "Previous")} onclick={() => show(i - 1)}><Icon name="back" size={14} /></button>
          <button class="b round" aria-label={t("Nächstes", "Next")} onclick={() => show(i + 1)}><Icon name="arrow" size={14} /></button>
        </nav>
      {/if}
      <!-- An each holds on to its card: it may be off the pile before the press on it gets its answer. -->
      {#each [p] as x (x.id)}
        <div class="one" in:fly={{ x: moves() ? 40 * from : 0, duration: moves() ? 280 : 0 }}><Proposal p={x} again={() => again(x)} /></div>
      {/each}
    </section>
  </div>
{/if}

<style>
  /* Above what follows: the list of all may be longer than the card on top. */
  .pile {
    position: relative;
    z-index: 1;
    isolation: isolate;
  }
  section {
    outline: 0;
  }
  /* The sheets beneath. */
  .pile::before,
  .pile::after {
    content: "";
    position: absolute;
    z-index: -1;
    inset: auto 12px -8px;
    height: 60px;
    border-radius: var(--r-card);
    background: color-mix(in oklch, var(--surface) 82%, var(--ink) 4%);
    box-shadow: 0 0 0 1px var(--hl);
    opacity: 0;
  }
  .pile::after {
    z-index: -2;
    inset: auto 24px -15px;
  }
  .two::before {
    opacity: 1;
  }
  .three::after {
    opacity: 0.7;
  }
  .two {
    margin-bottom: 10px;
  }
  .pile .card {
    background: var(--surface) !important;
    overflow: clip visible;
  }
  nav {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 6px;
    margin-bottom: 12px;
  }
  nav :global(.m) {
    margin-right: auto;
    font-variant-numeric: tabular-nums;
  }
  /* Beside the title where there is room: the first screen belongs to the card. */
  @container (min-width: 40rem) {
    nav {
      position: absolute;
      z-index: 2;
      top: 16px;
      right: 20px;
      margin: 0;
    }
    nav + .one :global(.p > header) {
      padding-right: 190px;
    }
  }
  .say {
    flex: 1 1 260px;
  }
  .free {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 20px;
    padding: 28px;
  }
  h2 {
    font-size: var(--t-title);
    letter-spacing: var(--tr-t);
  }
  .free p {
    color: var(--t2);
  }
</style>
