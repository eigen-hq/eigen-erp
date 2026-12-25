<script lang="ts">
  // From booked time to an invoice: how far, and how it reads on the paper.
  import { Doing, go, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, exact, hours, today, type Out } from "../lib.ts";
  import Num from "./Num.svelte";
  let { d, onclose }: { d: Out<"getProject">; onclose: () => void } = $props();
  const fixed = $derived(d.project.billing === "fixed");
  const left = $derived(d.sum.openSum), price = $derived(d.project.price ?? 0);
  let until = $state(today()), by = $state("activity"), share = $state(100), some = $state<number>();
  // svelte-ignore state_referenced_locally
  let ahead = $state(d.project.billing === "hours" && d.sum.openSum <= 0); // before there are any hours
  const time = $derived(d.worked.filter((w) => w.billable && w.approved && !w.document && w.day <= until));
  const min = $derived(time.reduce((s, w) => s + w.minutes, 0));
  const sum = $derived(ahead ? (some ?? 0) : fixed ? Math.min(left, (price * share) / 100) : (min / 60) * (d.sum.rate ?? 0));
  // Parts went out before, and nothing accounts for them yet: what comes now is the final invoice.
  const parts = $derived(d.papers.some((p) => p.step === "part" && !["draft", "cancelled", "merged"].includes(p.state)) && !d.papers.some((p) => p.step === "final" && p.state !== "cancelled"));
  const part = $derived(ahead || (fixed && share < 100 && sum < left));
  const ways = [
    ["activity", t("nach Arbeiten", "by kind of work")],
    ["person", t("nach Personen", "by person")],
    ["day", t("Tag für Tag", "day by day")],
  ];
  const lines = $derived([...Map.groupBy(time, (w) => (by === "person" ? w.person : by === "day" ? w.day.split("-").reverse().join(".") + (w.note ? ": " + w.note : "") : w.activity || d.project.name))].map(([k, ws]) => ({ k, m: ws.reduce((s, w) => s + w.minutes, 0) })));
  const doing = new Doing();
  const make = () =>
    doing.do(async () => {
      const x = await api.billProject({ project: d.project.id, until: fixed || ahead ? undefined : until, by: fixed || ahead ? undefined : by, share: fixed && part ? share : undefined, sum: ahead ? some : undefined });
      onclose();
      await go("/income/" + x.id);
    }, true);
</script>

<Sheet title={t("Abrechnen", "Bill it")} {onclose}>
  <div class="stack">
    {#if fixed}
      <p class="t2">{t(`Vom Festpreis über ${exact(price)} sind noch ${exact(left)} offen.`, `Of the fixed price of ${exact(price)}, ${exact(left)} is still open.`)}</p>
      <div class="field"><span>{t("Wie viel davon jetzt?", "How much of it now?")}</span>
        <div class="seg" role="radiogroup" aria-label={t("Wie viel davon jetzt?", "How much of it now?")}>
          {#each [30, 40, 50].filter((s) => (price * s) / 100 < left) as s (s)}<button type="button" role="radio" aria-checked={share === s} onclick={() => (share = s)}>{s} %</button>{/each}
          <button type="button" role="radio" aria-checked={share === 100} onclick={() => (share = 100)}>{t("Alles, was offen ist", "All that is open")}</button>
        </div>
      </div>
    {:else}
      <div class="seg" role="radiogroup" aria-label={t("Was abrechnen?", "Bill what?")}>
        <button type="button" role="radio" aria-checked={!ahead} onclick={() => (ahead = false)}>{t("Gebuchte Stunden", "Booked hours")}</button>
        <button type="button" role="radio" aria-checked={ahead} onclick={() => (ahead = true)}>{t("Einen Abschlag", "A part in advance")}</button>
      </div>
    {/if}
    {#if ahead}
      <div class="field"><span>{t("Betrag ohne Steuer", "Sum without tax")}</span><Num money value={some} change={(v) => (some = v)} label={t("Betrag ohne Steuer", "Sum without tax")} /></div>
    {:else if !fixed}
      <label class="field"><span>{t("Alle Stunden bis", "All hours until")}</span><input type="date" bind:value={until} max={today()} /></label>
      <div class="field"><span>{t("Auf der Rechnung steht es", "The invoice lists it")}</span><div class="seg" role="radiogroup" aria-label={t("Auf der Rechnung steht es", "The invoice lists it")}>{#each ways as w (w[0])}<button type="button" role="radio" aria-checked={by === w[0]} onclick={() => (by = w[0]!)}>{w[1]}</button>{/each}</div></div>
      <ul>{#each lines.slice(0, 8) as l (l.k)}<li><span class="cut">{l.k}</span><b>{hours(l.m)}</b></li>{/each}{#if lines.length > 8}<li class="mute">{t(`und ${lines.length - 8} weitere Zeilen`, `and ${lines.length - 8} more lines`)}</li>{/if}</ul>
    {/if}
    {#if part}<p class="t2 small">{t("Das wird eine Abschlagsrechnung. Mit der Schlussrechnung ziehe ich ab, was darauf bezahlt wurde.", "This becomes a progress invoice. With the final invoice I take off what was paid on it.")}</p>
    {:else if parts}<p class="t2 small">{t("Das wird die Schlussrechnung. Was auf die Abschläge bezahlt wurde, ziehe ich ab.", "This becomes the final invoice. I take off what was paid on the progress invoices.")}</p>{/if}
    <p class="t-num">{exact(sum)}<small> {t("ohne Steuer", "without tax")}</small></p>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}<button class="b p" disabled={doing.now || sum <= 0} onclick={make}>{part ? t("Abschlagsrechnung schreiben", "Write the progress invoice") : parts ? t("Schlussrechnung schreiben", "Write the final invoice") : t("Rechnung schreiben", "Write the invoice")}</button><span class="mute small">{t("Du siehst sie, bevor sie rausgeht.", "You see it before it goes out.")}</span>{/snippet}
</Sheet>

<style>
  ul {
    display: grid;
    padding: 6px 16px;
    border-radius: var(--r-md);
    background: var(--field);
  }
  li {
    display: flex;
    justify-content: space-between;
    gap: 16px;
    padding: 8px 0;
    font-size: var(--t-sm);
  }
  li b {
    font-weight: 500;
    white-space: nowrap;
  }
  .t-num {
    font-size: 30px;
  }
  .t-num small {
    color: var(--mute);
    font-size: var(--t-sm);
    font-weight: 400;
    letter-spacing: 0;
  }
</style>
