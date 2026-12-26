<script lang="ts">
  // Quotes and invoices as rows, by month: the latest open, older ones a line with their sum. What
  // comes next for one stands in its row, so nobody has to open it for that.
  import { Doing, go, month, shortDay, t, tell } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, called, eur, exact, may, plural, stands, unbroken, type Row, type Sheet as Written } from "../lib.ts";
  import Dot from "./Dot.svelte";
  import PaidSheet from "./PaidSheet.svelte";
  import ReminderSheet from "./ReminderSheet.svelte";
  import YesSheet from "./YesSheet.svelte";
  let { papers, who = true, open = 2 }: { papers: Row[]; /** Show the customer's name. */ who?: boolean; /** How many months stand open. */ open?: number } = $props();
  const groups = $derived([...Map.groupBy(papers, (p) => (p.state === "draft" ? "draft" : p.day.slice(0, 7)))]);
  /** What a month comes to: the invoices with their sum, and the quotes beside it, as they are no money yet. */
  const says = (ps: Row[]) => {
    const quotes = ps.filter((p) => p.kind === "quote").length, back = ps.filter((p) => p.kind === "cancellation").length, bills = ps.length - quotes - back;
    const out = [bills && plural(bills, ["Rechnung", "Rechnungen"], ["invoice", "invoices"]), back && plural(back, ["Storno", "Stornos"], ["cancellation", "cancellations"])].filter(Boolean).join(t(" und ", " and "));
    const sum = eur(ps.filter((p) => p.kind !== "quote").reduce((s, p) => s + p.gross, 0));
    return [out && t(`${out} über ${sum}`, `${out} for ${sum}`), quotes && plural(quotes, ["Angebot", "Angebote"], ["quote", "quotes"])].filter(Boolean).join(", ");
  };

  let sheet = $state<{ p: Row; what: "remind" | "paid" } | { p: Row; what: "yes"; doc: Written }>();
  const doing = new Doing();
  const shut = () => (sheet = undefined);
  const rest = (p: Row) => Math.round((p.gross - p.paid) * 100) / 100;
  const yes = (p: Row) =>
    doing.do(async () => {
      const { doc } = await api.getDocument({ id: p.id });
      if (doc.lines.some((l) => l.optional)) return void (sheet = { p, what: "yes", doc });
      await api.answerQuote({ id: p.id, yes: true });
      tell(t("Glückwunsch! Der Auftrag gehört euch.", "Congratulations! The job is yours."), { undo: true });
    });
  const bill = (p: Row) => doing.do(async () => go("/income/" + (await api.billQuote({ id: p.id })).id));
  const steps = (p: Row): [string, () => unknown][] =>
    !may.change ? []
    : p.kind === "invoice" && p.state === "open" ? [...(p.late ? [[t("Erinnern", "Remind"), () => (sheet = { p, what: "remind" })] as [string, () => unknown]] : []), [t("Ist bezahlt", "It is paid"), () => (sheet = { p, what: "paid" })]]
    : p.kind === "quote" && p.state === "sent" ? [[t("Hat zugesagt", "They said yes"), () => yes(p)]]
    : p.kind === "quote" && p.state === "accepted" && !p.billed ? [[t("Abrechnen", "Bill it"), () => bill(p)]]
    : [];
</script>

<div class="papers">
{#each groups as [m, ps], i (m)}
  <details open={i < open + (groups[0]?.[0] === "draft" ? 1 : 0)}>
    <summary><Icon name="caret" size={12} /><b>{m === "draft" ? t("Entwürfe", "Drafts") : month(m + "-15")}</b><span>{m === "draft" ? "" : says(ps)}</span></summary>
    <div class="rows">
      {#each ps as p (p.id)}
        {@const s = stands(p)}
        {@const name = who ? p.name || t("Noch ohne Kunde", "No customer yet") : p.title || called(p)}
        {@const next = steps(p)}
        <div class="row">
          <span class="leaf {p.kind}" aria-hidden="true"></span>
          <a class="mid" href="/income/{p.id}"><span class="cut">{name}</span><small class="cut">{[who ? p.title : "", p.number || p.step ? unbroken(called(p)) : "", p.state === "draft" ? "" : shortDay(p.day)].filter(Boolean).join(", ")}</small></a>
          {#if next.length}<span class="next">{#each next as [label, press] (label)}<button class="b sm" disabled={doing.now} aria-label="{label}: {name}" onclick={press}>{label}</button>{/each}</span>{/if}
          <span class="st"><Dot tone={s.tone} text={s.text} /></span>
          <b class="sum">{exact(p.agreed || p.gross)}</b>
        </div>
      {/each}
    </div>
  </details>
{/each}
</div>
{#if sheet?.what === "remind"}<ReminderSheet documents={[sheet.p.id]} onclose={shut} />
{:else if sheet?.what === "paid"}<PaidSheet ref="document/{sheet.p.id}" open={rest(sheet.p)} what={[unbroken(called(sheet.p)), sheet.p.name].filter(Boolean).join(", ")} onclose={shut} />
{:else if sheet?.what === "yes"}<YesSheet id={sheet.p.id} doc={sheet.doc} onclose={shut} />{/if}

<style>
  .papers {
    container-type: inline-size;
  }
  summary {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 44px;
    cursor: pointer;
    list-style: none;
    color: var(--t2);
  }
  summary::-webkit-details-marker {
    display: none;
  }
  summary :global(svg) {
    rotate: -90deg;
    transition: rotate var(--d2) var(--ease);
  }
  details[open] > summary :global(svg) {
    rotate: 0deg;
  }
  summary span {
    margin-left: auto;
    text-align: right;
    text-wrap: balance;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .leaf {
    flex: none;
    width: 22px;
    height: 28px;
    border-radius: 3px;
    background: light-dark(#fff, #f1f0ee) linear-gradient(#17181c55, #17181c55) 5px 7px / 8px 1.5px no-repeat;
    box-shadow:
      0 0 0 1px #17181c1f,
      0 2px 5px -2px #0000004d;
  }
  .leaf.quote {
    background: none;
    border: 1.5px dashed var(--hl3);
    box-shadow: none;
  }
  /* All of the row opens the paper, but for what else can be pressed in it. */
  .row {
    position: relative;
  }
  .row:has(a:hover) {
    background: color-mix(in oklch, var(--ink) 3%, transparent);
  }
  .mid {
    display: grid;
  }
  .mid::after {
    content: "";
    position: absolute;
    inset: 0;
    border-radius: inherit;
  }
  .next {
    position: relative;
    z-index: 1;
    display: flex;
    gap: 6px;
  }
  small {
    color: var(--mute);
  }
  .sum {
    min-width: 104px;
    text-align: right;
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
  summary b {
    white-space: nowrap;
  }
  /* Beside a form there is less room: what is pressed goes below the name. */
  @container (max-width: 40rem) {
    .row:has(.next) {
      flex-wrap: wrap;
      row-gap: 4px;
    }
    .row:has(.next) .mid {
      flex-basis: 50%;
    }
    .row:has(.next) .st {
      order: 3;
      flex: 1 1 40%;
      padding-left: 34px;
    }
    .next {
      order: 4;
    }
  }
  @container (max-width: 34rem) {
    .row {
      flex-wrap: wrap;
      row-gap: 2px;
    }
    .mid {
      flex-basis: 50%;
    }
    small.cut {
      white-space: normal;
    }
    .st {
      order: 3;
      flex: 1 1 40%;
      padding-left: 34px;
    }
  }
</style>
