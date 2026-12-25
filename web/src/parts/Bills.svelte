<script lang="ts">
  // Bills as rows with their picture, by month.
  import { daysTo, fileURL, month, shortDay, t } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import { days, eur, exact, plural, type Bill, type Tone } from "../lib.ts";
  import Dot from "./Dot.svelte";
  type Stand = { text: string; tone: Tone };
  let { bills, open = 2, names = {}, who = true, stand = stands }: { bills: Bill[]; open?: number; /** Categories by key. */ names?: Record<string, string>; who?: boolean; /** How one stands, where that is seen with other eyes. */ stand?: (b: Bill) => Stand } = $props();
  const groups = $derived([...Map.groupBy(bills, (b) => (b.state === "look" || b.state === "reading" ? "look" : (b.day ?? b.at).slice(0, 7)))].sort((a, b) => (a[0] === "look" ? -1 : b[0] === "look" ? 1 : b[0].localeCompare(a[0]))));
  function stands(b: Bill): Stand {
    if (b.asked) return { text: t(`${b.asked} wird gefragt`, `${b.asked} is being asked`), tone: "mute" };
    if (b.state === "reading") return { text: t("Ich lese ihn gerade", "I am reading it"), tone: "mute" };
    if (b.state === "look") return { text: t("Bitte ansehen", "Please look at it"), tone: "warn" };
    if (b.state === "gone") return { text: t("Aussortiert", "Set aside"), tone: "mute" };
    if (b.paid >= b.gross - 0.004) return { text: t("Bezahlt", "Paid"), tone: "ok" };
    if (b.how === "card") return { text: t("Geht von selbst ab", "Leaves the account by itself"), tone: "mute" };
    if (b.how === "cash") return { text: t("Bar bezahlt", "Paid in cash"), tone: "ok" };
    if (b.how === "person") return { text: t(`${b.person} bekommt es zurück`, `${b.person} gets it back`), tone: "" };
    if (b.due) {
      const n = daysTo(b.due);
      return n < 0 ? { text: t(`${days(-n)} überfällig`, `${days(-n)} overdue`), tone: "warn" } : { text: t(`Fällig ${shortDay(b.due)}`, `Due ${shortDay(b.due)}`), tone: "" };
    }
    return { text: t("Zu zahlen", "To pay"), tone: "" };
  }
</script>

{#each groups as [m, bs], i (m)}
  <details open={i < open + (groups[0]?.[0] === "look" ? 1 : 0)}>
    <summary><Icon name="caret" size={12} /><b>{m === "look" ? t("Braucht einen Blick", "Needs a look") : month(m + "-15")}</b><span>{m === "look" ? "" : `${plural(bs.length, ["Beleg", "Belege"], ["bill", "bills"])}, ${eur(bs.reduce((s, b) => s + b.gross, 0))}`}</span></summary>
    <div class="rows">
      {#each bs as b (b.id)}
        {@const s = stand(b)}
        <a class="row" href="/expenses/{b.id}">
          <span class="pic">{#if b.page}<img src={fileURL(b.page)} alt="" loading="lazy" />{:else}<Icon name="clip" size={14} />{/if}</span>
          <span class="mid"><span class="cut">{who ? b.name || b.text || t("Neuer Beleg", "New bill") : b.text || b.number || t("Beleg", "Bill")}</span><small class="cut">{[b.day ? shortDay(b.day) : "", who && b.name ? b.text : ""].filter(Boolean).join(" ")}</small></span>
          {#if stand === stands}<span class="cat cut">{b.category ? names[b.category] : ""}</span>{/if}
          <span class="st"><Dot tone={s.tone} text={s.text} /></span>
          <b class="sum">{b.state === "reading" || (b.state === "look" && !b.gross) ? "" : b.guess ? t(`etwa ${exact(b.gross)}`, `about ${exact(b.gross)}`) : exact(b.gross)}</b>
        </a>
      {/each}
    </div>
  </details>
{/each}

<style>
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
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .pic {
    display: grid;
    place-items: center;
    flex: none;
    width: 34px;
    height: 42px;
    border-radius: 4px;
    background: var(--field);
    color: var(--mute);
    overflow: hidden;
    box-shadow: 0 0 0 1px #17181c1f;
  }
  .pic img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    object-position: top;
  }
  .mid {
    display: grid;
  }
  small {
    color: var(--mute);
  }
  .cat {
    flex: 0 0 170px;
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .st {
    flex: 0 0 14.25rem;
  }
  .sum {
    min-width: 104px;
    text-align: right;
    white-space: nowrap;
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
  @container (max-width: 53.75rem) {
    .cat {
      display: none;
    }
    .st {
      flex-basis: auto;
    }
  }
  @container (max-width: 38.75rem) {
    .row {
      flex-wrap: wrap;
      row-gap: 2px;
    }
    .mid {
      flex-basis: 45%;
    }
    .st {
      order: 3;
      flex-basis: 100%;
      padding-left: 46px;
    }
  }
</style>
