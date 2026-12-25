<script lang="ts">
  // What was done here, by whom, and the way back: the people's own steps
  // and the agent's. ref narrows it to one thing.
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { call } from "./api.ts";
  import Avatar from "./Avatar.svelte";
  import { data } from "./data.svelte.ts";
  import Fault from "./Fault.svelte";
  import { pathOf } from "./prose.ts";
  import { Doing, undo } from "./say.svelte.ts";
  import { day, daysTo, t, time } from "./words.ts";

  type Entry = { id: number; at: string; op: string; title: string; note?: string; ref?: string; byName?: string; via: string; undoOf?: number; undone?: number; left?: boolean; lasting?: string; counter?: string };
  let { ref = "", via = "", limit = 50, tables = [], brief = false }: { ref?: string; via?: string; limit?: number; /** Whose changes make it look again. */ tables?: string[]; /** Only the last ones, without the way to earlier. */ brief?: boolean } = $props();
  type Page = { acts: Entry[]; more?: boolean };
  let older = $state.raw<Page>({ acts: [] });
  // svelte-ignore state_referenced_locally
  const log = data(() => call<Page>("listLog", { ref: ref || undefined, via: via || undefined, limit }), ["proposal", ...tables]);
  const all = $derived([...(log.value?.acts ?? []), ...older.acts].sort((a, b) => b.at.localeCompare(a.at) || b.id - a.id));
  const rest = $derived(older.acts.length ? older.more : log.value?.more);
  const days = $derived(Map.groupBy(all, (e) => daysTo(e.at)));
  /** The same thing done again and again by the same one, with nobody else in between, is one line. */
  function runs(es: Entry[]): Entry[][] {
    const out: Entry[][] = [];
    let last = "", stretch = new Map<string, Entry[]>();
    for (const e of es) {
      const doer = e.via + e.byName, what = e.op + e.title + !!e.undone;
      if (doer !== last) (stretch = new Map()), (last = doer);
      const run = stretch.get(what);
      if (run) run.push(e);
      else stretch.set(what, out[out.push([e]) - 1]!);
    }
    return out.flatMap((r) => (r.length > 2 ? [r] : r.map((e) => [e]))).sort((a, b) => b[0]!.at.localeCompare(a[0]!.at) || b[0]!.id - a[0]!.id);
  }
  function names(run: Entry[]): string {
    const all = [...new Set(run.map((e) => e.note).filter(Boolean))], rest = all.length - 2;
    return all.length ? all.slice(0, 2).join(", ") + (rest > 0 ? t(` und ${rest} weitere`, ` and ${rest} more`) : "") : "";
  }
  let open = $state.raw<number[]>([]); // by their oldest entry, which stays while new ones come
  const own = (e: Entry) => e.via === "auto" || e.via === "chat" || e.via === "rule";
  /** An undo of an undo has nothing to press: what it brought back stands in the list with its own undo. */
  const twice = (e: Entry) => e.op === "undo" && all.some((x) => x.id === e.undoOf && x.op === "undo");
  const by = (e: Entry) =>
    e.via === "auto" ? t("von mir aus", "by myself") : e.via === "rule" ? t("nach fester Regel", "by a fixed rule") : e.via === "chat" ? t(`für ${e.byName}`, `for ${e.byName}`) : e.via === "assistant" ? t(`${e.byName}, über eine andere App`, `${e.byName}, through another app`) : e.via === "visitor" ? t(`${e.byName || "jemand"} von außen, ohne Konto`, `${e.byName || "someone"} from outside, without an account`) : (e.byName ?? "");
  const doing = new Doing();
  const more = () =>
    doing.do(async () => {
      const p = await call<Page>("listLog", { ref: ref || undefined, via: via || undefined, limit, before: Math.min(...all.map((e) => e.id)) });
      older = { acts: [...older.acts, ...p.acts], more: p.more };
    });
</script>

{#snippet face(e: Entry)}{#if own(e)}<Mascot mood="neutral" size={28} />{:else if e.via === "visitor"}<span class="out"><Icon name="globe" size={16} /></span>{:else}<Avatar name={e.byName ?? "?"} size={28} />{/if}{/snippet}
{#snippet one(e: Entry)}
  <li class:gone={e.undone && !e.left}>
    {@render face(e)}
    <div class="mid">
      <p><b>{twice(e) ? t("Doch wieder hergeholt", "Brought back after all") : e.title}</b>{#if e.note}{" "}{#if e.ref && pathOf(e.ref)}<a class="lk" href={pathOf(e.ref)}>{e.note}</a>{:else}<span class="t2">{e.note}</span>{/if}{/if}</p>
      <small>{time(e.at)}, {by(e)}{#if e.left}{t(", zum Teil zurückgenommen", ", taken back in part")}{:else if e.undone}{t(", zurückgenommen", ", taken back")}{/if}</small>
    </div>
    {#if (!e.undone || e.left) && !e.lasting && !e.counter && !twice(e)}<button class="b sm" onclick={() => undo(e.id, e.op === "undo").then((ok) => void (ok && log.again()))}>{e.op === "undo" ? t("Doch wieder her", "Bring it back") : e.left ? t("Rest zurücknehmen", "Take back the rest") : t("Rückgängig", "Undo")}</button>{/if}
  </li>
{/snippet}

{#if log.fault}<Fault fault={log.fault} again={log.again} />
{:else if !log.value}<div class="wait" style:height="160px"></div>
{:else}
  <div class="log">
    {#each days as [n, es] (n)}
      <h2>{day(es[0]!.at)}</h2>
      <ul>
        {#each runs(es) as run (run.at(-1)!.id)}
          {@const e = run[0]!}{@const id = run.at(-1)!.id}
          {#if run.length === 1}{@render one(e)}
          {:else}
            <li>
              {@render face(e)}
              <div class="mid">
                <p><b>{t(`${e.title}, ${run.length} Mal`, `${e.title}, ${run.length} times`)}</b> <span class="t2">{names(run)}</span></p>
                <small>{t(`${time(run.at(-1)!.at)} bis ${time(e.at)}`, `${time(run.at(-1)!.at)} to ${time(e.at)}`)}, {by(e)}</small>
              </div>
              <button class="b sm" aria-expanded={open.includes(id)} onclick={() => (open = open.includes(id) ? open.filter((x) => x !== id) : [...open, id])}>{open.includes(id) ? t("Einklappen", "Fold up") : t("Alle zeigen", "Show all")}</button>
            </li>
            {#if open.includes(id)}<li class="each"><ul>{#each run as x (x.id)}{@render one(x)}{/each}</ul></li>{/if}
          {/if}
        {/each}
      </ul>
    {:else}<p class="mute">{t("Noch ist hier nichts passiert.", "Nothing has happened here yet.")}</p>{/each}
    {#if !brief && rest}<button class="b" disabled={doing.now} onclick={more}>{t("Frühere zeigen", "Show earlier")}</button>{/if}
  </div>
{/if}

<style>
  .log {
    display: grid;
    justify-items: start;
    gap: 4px;
  }
  .out {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--field);
    color: var(--t2);
  }
  h2 {
    margin-top: 14px;
    color: var(--mute);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  h2:first-child {
    margin-top: 0;
  }
  ul {
    width: 100%;
  }
  li {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 52px;
    padding: 6px 0;
  }
  .each {
    padding: 0 0 8px 40px;
  }
  .mid {
    flex: 1;
    min-width: 0;
  }
  p {
    overflow-wrap: anywhere;
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .gone p {
    text-decoration: line-through;
    text-decoration-color: var(--mute);
  }
</style>
