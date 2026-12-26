<script lang="ts">
  // The bank account: what is there, what nobody has explained yet, and every
  // movement next to the paper it belongs to.
  import { at, data, day, Doing, go, month, shortDay, t, tell } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Menu from "@cell/app/Menu.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { finds } from "../find.ts";
  import { api, exact, may, pageOf, plural, signed, type Entry } from "../lib.ts";
  import Drop from "../parts/Drop.svelte";
  import Excel from "../parts/Excel.svelte";
  import Unclear from "../parts/Unclear.svelte";

  const read = data(() => api.listEntries({}), ["entry", "account", "payment", "lost_paper"]);
  const kinds = data(() => api.listCategories());
  const accounts = $derived(read.value?.accounts ?? []);
  const all = $derived(read.value?.entries ?? []);
  const unclear = $derived(all.filter((e) => e.state === "open" && !e.noPaper));
  let account = $state(0), pick = $state("all"), q = $state("");
  const filters: [string, string][] = [
    ["all", t("Alle", "All")],
    ["in", t("Eingang", "In")],
    ["out", t("Ausgang", "Out")],
  ];
  // A long list has the newest; a search looks at all of them.
  const older = data(async () => (read.value?.more && q.trim() ? api.listEntries({ text: q.trim() }) : undefined));
  const shown = $derived.by(() => {
    return (older.value?.entries ?? all).filter((e) => (!account || e.account === account) && (pick === "all" || e.sum > 0 === (pick === "in")) && finds(q, e.sum, e.name, e.text, e.says, ...e.papers.map((p) => p.name)));
  });
  const groups = $derived([...Map.groupBy(shown, (e) => e.day.slice(0, 7))]);
  const sum = (es: Entry[], sign: number) => es.filter((e) => e.sum * sign > 0).reduce((s, e) => s + e.sum, 0);
  // A link to one movement brings it into view.
  const focus = $derived(Number(at.query.get("entry")) || 0);
  let went = 0;
  $effect(() => {
    if (!focus || went === focus || !all.length) return;
    went = focus;
    setTimeout(() => {
      const row = document.getElementById("entry-" + focus);
      row?.closest("details")?.setAttribute("open", "");
      row?.scrollIntoView({ block: "center", behavior: "smooth" });
    }, 120);
  });
  const doing = new Doing();
  const free = (e: Entry) => doing.do(async () => (await api.releaseEntry({ entry: e.id }), tell(t("Gelöst. Du kannst es oben neu zuordnen.", "Released. You can match it again above."), { undo: true }), await go("/account?entry=" + e.id, true)));
  const group = (iban = "") => iban.replace(/(.{4})(?=.)/g, "$1 ");
</script>

<div class="page">
  <header class="head">
    <h1 class="headline">
      {#if !read.value}&nbsp;
      {:else if !all.length}{may.change ? t("Zeig mir euer Konto.", "Show me your account.") : t("Noch kein Kontoauszug.", "No bank statement yet.")}
      {:else if unclear.length && !may.change}{t(unclear.length === 1 ? "Eine Zahlung ist noch nicht geklärt." : `${unclear.length} Zahlungen sind noch nicht geklärt.`, unclear.length === 1 ? "One payment is not explained yet." : `${unclear.length} payments are not explained yet.`)}
      {:else if unclear.length}{t(unclear.length === 1 ? "Bei einer Zahlung brauche ich dich." : `Bei ${unclear.length} Zahlungen brauche ich dich.`, unclear.length === 1 ? "I need you for one payment." : `I need you for ${unclear.length} payments.`)}
      {:else}{t("Auf dem Konto ist alles geklärt.", "Everything on the account is explained.")}{/if}
    </h1>
    {#if all.length && may.change}<p class="lead">{t(`${plural(all.length - unclear.length, ["Bewegung habe", "Bewegungen habe"], ["", ""])} ich selbst zugeordnet.`, `I matched ${plural(all.length - unclear.length, ["", ""], ["movement", "movements"])} myself.`)}</p>{/if}
  </header>
  {#if read.fault && !read.value}<Fault fault={read.fault} again={read.again} />
  {:else if !read.value}<div class="wait" style:height="240px"></div>
  {:else}
    {#if may.change}{#each unclear as e (e.id)}<Unclear {e} kinds={kinds.value} />{/each}{/if}
    <div class="tops">
      {#each accounts as a (a.id)}
        <button class="card bankcard" class:off={account && account !== a.id} disabled={accounts.length < 2} aria-pressed={accounts.length > 1 ? account === a.id : undefined} onclick={() => (account = account === a.id ? 0 : a.id)}>
          <span class="nm"><Icon name="card" size={16} />{a.name}</span>
          <b class="t-num">{exact(a.balance)}</b>
          <small>{a.balanceDay ? t(`Stand ${day(a.balanceDay)}`, `As of ${day(a.balanceDay)}`) : ""}</small>
          <small>{group(a.iban)}</small>
        </button>
      {/each}
      {#if may.change}<Drop title={all.length ? t("Neuen Kontoauszug hierher ziehen", "Drop a new statement here") : t("Zieh einen Kontoauszug hierher", "Drop a bank statement here")} text={t("Aus dem Online-Banking als CAMT, MT940 oder CSV. Was ich schon kenne, zähle ich nicht doppelt.", "From your online banking as CAMT, MT940 or CSV. What I know already is not counted twice.")} />{/if}
    </div>
    {#if all.length}
      <section class="card">
        <div class="bar">
          <div class="seg" role="radiogroup" aria-label={t("Zeigen", "Show")}>{#each filters as f (f[0])}<button role="radio" aria-checked={pick === f[0]} onclick={() => (pick = f[0])}>{f[1]}</button>{/each}</div>
          <input class="in" type="search" bind:value={q} placeholder={t("Name, Zweck oder Betrag", "Name, purpose or sum")} aria-label={t("Suchen", "Search")} />
        </div>
        {#each groups as [m, es], i (m)}
          <details open={i < 2 || !!q}>
            <summary><Icon name="caret" size={12} /><b>{month(m + "-15")}</b><span><i class="in-">{signed(Math.round(sum(es, 1) * 100) / 100)}</i><i>{signed(Math.round(sum(es, -1) * 100) / 100)}</i></span></summary>
            <div class="led">
              {#each es as e (e.id)}
                <div class="mv" class:here={focus === e.id} id={e.state === "open" && !e.noPaper && may.change ? undefined : "entry-" + e.id}>
                  <span class="mute d">{shortDay(e.day)}</span>
                  <span class="who"><span class="cut">{e.name || e.text}</span>{#if e.name && e.text}<small class="cut">{e.text}</small>{/if}</span>
                  <b class:plus={e.sum > 0}>{signed(e.sum)}</b>
                  <span class="link" class:loose={!e.papers.length} aria-hidden="true"></span>
                  <span class="to">
                    {#each e.papers as p (p.ref)}<a class="leaf cut" href={pageOf(p.ref)}><Icon name={p.ref.startsWith("document") ? "files" : "clip"} size={12} />{p.name}</a>{/each}
                    {#if !e.papers.length}<span class="t2 cut">{e.state === "open" && !e.noPaper ? t("Noch offen", "Still open") : e.says || (e.noPaper ? t("Ohne Beleg", "Without a bill") : "")}</span>{/if}
                  </span>
                  {#if e.state === "done" && !e.handed && may.change}<Menu label={t("Mehr zu dieser Bewegung", "More on this movement")} class="b q round sm" items={[{ label: t("Das gehört woanders hin", "This belongs elsewhere"), hint: t("Ich löse es, und du ordnest es neu zu.", "I release it, and you match it again."), press: () => void free(e) }]}><Icon name="dots" size={14} /></Menu>{:else}<span></span>{/if}
                </div>
              {/each}
            </div>
          </details>
        {:else}<p class="mute none">{t("Dazu gibt es nichts.", "There is nothing like that.")}</p>{/each}
        <Excel count={plural(shown.length, ["Bewegung", "Bewegungen"], ["movement", "movements"])} none={!shown.length} more={read.value.more && !q.trim()} ask={{ list: "account", account, text: q.trim(), way: pick === "all" ? "" : pick }} />
      </section>
    {:else if may.change}<section class="card"><Empty mood="think" title={t("Mit einem Auszug fängt es an.", "It starts with one statement.")} text={t("Danach sehe ich, wer bezahlt hat, ordne die Belege zu und kann ausrechnen, ob das Geld reicht.", "Then I see who has paid, match the bills and can work out whether the money lasts.")} /></section>{/if}
  {/if}
</div>

<style>
  .tops {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr));
    gap: 12px;
  }
  .bankcard {
    display: grid;
    gap: 2px;
    align-content: center;
    justify-items: start;
    text-align: left;
    color: inherit;
    border: 0;
    opacity: 1;
  }
  .bankcard.off {
    opacity: 0.5;
  }
  .nm {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--t2);
  }
  .bankcard small {
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    justify-content: space-between;
    margin-bottom: 8px;
  }
  .bar .in {
    max-width: 280px;
    border-radius: var(--r-pill);
    min-height: 36px;
    padding: 6px 16px;
  }
  summary {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px 10px;
    min-height: 44px;
    cursor: pointer;
    list-style: none;
    color: var(--t2);
  }
  summary::-webkit-details-marker {
    display: none;
  }
  summary > :global(svg) {
    rotate: -90deg;
    transition: rotate var(--d2) var(--ease);
  }
  details[open] > summary > :global(svg) {
    rotate: 0deg;
  }
  summary span {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 0 18px;
    margin-left: auto;
    color: var(--mute);
    font-size: var(--t-sm);
    font-variant-numeric: tabular-nums;
  }
  summary i {
    font-style: normal;
  }
  .mv {
    display: grid;
    grid-template-columns: 62px minmax(0, 5fr) 116px 44px minmax(0, 5fr) 32px;
    align-items: center;
    gap: 0 14px;
    min-height: 50px;
    padding: 0 8px;
    margin: 0 -8px;
    border-radius: var(--r-sm);
  }
  .mv:hover,
  .mv.here {
    background: var(--field);
  }
  .mv.here {
    box-shadow: 0 0 0 1.5px var(--ink);
  }
  .d {
    font-size: var(--t-sm);
  }
  .who {
    display: grid;
  }
  .who small {
    color: var(--mute);
  }
  .mv b {
    text-align: right;
    font-weight: 500;
    font-variant-numeric: tabular-nums;
  }
  .plus {
    color: var(--ok);
  }
  .link {
    height: 2px;
    border-radius: 2px;
    background: linear-gradient(90deg, transparent, color-mix(in oklch, var(--viz) 70%, transparent));
  }
  .link.loose {
    background: none;
    border-top: 2px dotted var(--hl);
  }
  .to {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    min-width: 0;
    font-size: var(--t-sm);
  }
  .leaf {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    max-width: 100%;
    padding: 4px 10px;
    border-radius: 5px;
    background: light-dark(#fff, #f1f0ee);
    color: #17181c;
    box-shadow: 0 0 0 1px #17181c1a;
  }
  .none {
    padding: 24px 0;
  }
  @container (max-width: 47.5rem) {
    .mv {
      grid-template-columns: minmax(0, 1fr) auto 32px;
      gap: 2px 10px;
      padding: 10px 0;
      margin: 0;
    }
    .d,
    .link {
      display: none;
    }
    .to {
      grid-row: 2;
      grid-column: 1 / 3;
    }
    .mv > :global(:last-child) {
      grid-row: 1;
      grid-column: 3;
    }
  }
</style>
