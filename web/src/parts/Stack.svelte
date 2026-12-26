<script lang="ts">
  // The pile on the desk: everything that needs a yes, one at a time. What is
  // done goes off the pile and the next one lies on top. An empty desk only
  // says "all done" when it is: before that comes what else helps, with its step.
  import { Doing, first, go, moves, t, type Data, type Proposal as P } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Proposal from "@cell/app/Proposal.svelte";
  import { tick } from "svelte";
  import { fly } from "svelte/transition";
  import { api, iconOf, pageOf, type Today } from "../lib.ts";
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
    const next = all[i + 1] ?? all[i - 1];
    picked = next?.id ?? 0;
    await read.again();
    // Transfers are prepared: the last step is the person's, at their bank.
    if ((done.op === "preparePayments" || (done.op === "chooseAccount" && done.input.prepare !== false)) && (await api.getPayments()).batches[0]?.transfers.some((x) => Date.now() - Date.parse(x.at) < 60_000)) return void (await go("/expenses?pay"));
    await tick();
    desk?.focus({ preventScroll: true }); // whoever works with the keyboard goes on with the next one
  }
  // The dots are one stop for the keyboard; the arrows walk along them.
  function walk(e: KeyboardEvent & { currentTarget: HTMLElement }) {
    const to = { ArrowLeft: i - 1, ArrowRight: i + 1, Home: 0, End: all.length - 1 }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    show(to);
    (e.currentTarget.parentElement!.children[(to + all.length) % all.length] as HTMLElement).focus();
  }
  const icon = (p: P) => iconOf[(p.kind === "alone" ? "alone" : (p.ref ?? "").split("/")[0]) ?? ""] ?? "todo";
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
          <span>{t(`${i + 1} von ${all.length}`, `${i + 1} of ${all.length}`)}</span>
          <span class="dots" role="toolbar" aria-label={t("Alle auf dem Stapel", "All on the pile")}>{#each all as x, n (x.id)}<button class:on={n === i} aria-label={x.title} aria-current={n === i} title={x.title} tabindex={n === i ? 0 : -1} onkeydown={walk} onclick={() => show(n)}><Icon name={icon(x)} size={14} /></button>{/each}</span>
          <button class="b round" aria-label={t("Voriges", "Previous")} onclick={() => show(i - 1)}><Icon name="back" size={14} /></button>
          <button class="b round" aria-label={t("Nächstes", "Next")} onclick={() => show(i + 1)}><Icon name="arrow" size={14} /></button>
        </nav>
      {/if}
      {#key p.id}
        <div class="one" in:fly={{ x: moves() ? 40 * from : 0, duration: moves() ? 280 : 0 }}><Proposal {p} again={() => again(p)} /></div>
      {/key}
    </section>
  </div>
{/if}

<style>
  .pile {
    position: relative;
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
    overflow: clip;
  }
  nav {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 16px;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .dots {
    display: flex;
    flex: 1;
    gap: 4px;
    margin-left: 8px;
    overflow-x: auto;
    scrollbar-width: none;
  }
  .dots button {
    display: grid;
    place-items: center;
    flex: none;
    width: 28px;
    height: 28px;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--mute);
  }
  .dots button:hover {
    background: var(--field);
    color: var(--ink);
  }
  .dots .on {
    background: var(--ink) !important;
    color: var(--bg-page) !important;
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
