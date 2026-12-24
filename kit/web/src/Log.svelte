<script lang="ts">
  // What was done here, by whom, and the way back: the people's own steps
  // and the agent's. ref narrows it to one thing.
  import Mascot from "@cell/ui/Mascot.svelte";
  import { call } from "./api.ts";
  import Avatar from "./Avatar.svelte";
  import { data } from "./data.svelte.ts";
  import Fault from "./Fault.svelte";
  import { pathOf } from "./prose.ts";
  import { undo } from "./say.svelte.ts";
  import { day, daysTo, t, time } from "./words.ts";

  type Entry = { id: number; at: string; op: string; title: string; note?: string; ref?: string; byName?: string; via: string; undoOf?: number; undone?: number; lasting?: string; counter?: string };
  let { ref = "", via = "", limit = 50, tables = [], brief = false }: { ref?: string; via?: string; limit?: number; /** Whose changes make it look again. */ tables?: string[]; /** Only the last ones, without the way to earlier. */ brief?: boolean } = $props();
  let older = $state.raw<Entry[]>([]);
  // svelte-ignore state_referenced_locally
  const log = data(() => call<{ acts: Entry[] }>("listLog", { ref: ref || undefined, via: via || undefined, limit }), ["proposal", ...tables]);
  const all = $derived([...(log.value?.acts ?? []), ...older]);
  const days = $derived(Map.groupBy(all, (e) => daysTo(e.at)));
  const own = (e: Entry) => e.via === "auto" || e.via === "chat" || e.via === "rule";
  const by = (e: Entry) =>
    e.via === "auto" ? t("von mir aus", "by myself") : e.via === "rule" ? t("nach fester Regel", "by a fixed rule") : e.via === "chat" ? t(`für ${e.byName}`, `for ${e.byName}`) : e.via === "assistant" ? t(`${e.byName}, über eine andere App`, `${e.byName}, through another app`) : (e.byName ?? "");
  const more = async () => (older = [...older, ...(await call<{ acts: Entry[] }>("listLog", { ref: ref || undefined, via: via || undefined, limit, before: all.at(-1)!.id })).acts]);
</script>

{#if log.fault}<Fault fault={log.fault} again={log.again} />
{:else if !log.value}<div class="wait" style:height="160px"></div>
{:else}
  <div class="log">
    {#each days as [n, es] (n)}
      <h3>{day(es[0]!.at)}</h3>
      <ul>
        {#each es as e (e.id)}
          <li class:gone={e.undone}>
            {#if own(e)}<Mascot mood="neutral" size={28} />{:else}<Avatar name={e.byName ?? "?"} size={28} />{/if}
            <div class="mid">
              <p><b>{e.title}</b>{#if e.note}{" "}{#if e.ref && pathOf(e.ref)}<a class="lk" href={pathOf(e.ref)}>{e.note}</a>{:else}<span class="t2">{e.note}</span>{/if}{/if}</p>
              <small>{time(e.at)}, {by(e)}{#if e.undone}{t(", zurückgenommen", ", taken back")}{/if}</small>
            </div>
            {#if !e.undone && !e.lasting && !e.counter && e.op !== "undo"}<button class="b sm" onclick={() => undo(e.id).then((ok) => void (ok && log.again()))}>{t("Rückgängig", "Undo")}</button>{/if}
          </li>
        {/each}
      </ul>
    {:else}<p class="mute">{t("Noch ist hier nichts passiert.", "Nothing has happened here yet.")}</p>{/each}
    {#if !brief && ((log.value.acts.length === limit && !older.length) || (older.length && older.length % limit === 0))}<button class="b" onclick={more}>{t("Frühere zeigen", "Show earlier")}</button>{/if}
  </div>
{/if}

<style>
  .log {
    display: grid;
    justify-items: start;
    gap: 4px;
  }
  h3 {
    margin-top: 14px;
    color: var(--mute);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  h3:first-child {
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
