<script lang="ts">
  // What only a person can do or say and is no card: a transfer at the bank, a missing receipt. And
  // what they said yes to for later, until it leaves.
  import { data, day, daysTo, t, time } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, iconOf, pageOf, type Today } from "../lib.ts";
  let { todo }: { todo: Today["todo"] } = $props();
  const timed = data(() => api.listProposals({ state: "timed" }), ["proposal"]);
  const later = $derived([...(timed.value?.proposals ?? [])].sort((a, b) => (a.until ?? "").localeCompare(b.until ?? "")));
  const icon = (ref = "") => iconOf[ref.split("/")[0]!] ?? "todo";
  const when = (due: string) => (daysTo(due) < 0 ? t("überfällig", "overdue") : t(`bis ${day(due)}`, `by ${day(due)}`));
</script>

{#if todo.length}
  <section class="card">
    <h2 class="ct">{t("Das kannst nur du", "Only you can do this")}</h2>
    <ul>
      {#each todo as x (x.ref)}
        <li>
          <a href={pageOf(x.ref) ?? "/"}>
            <Icon name={icon(x.ref)} size={16} />
            <span><b>{x.title}</b><small>{x.why}</small></span>
            {#if x.due}<em class:warn={x.urgent}>{when(x.due)}</em>{/if}
            <i><Icon name="arrow" size={14} /></i>
          </a>
        </li>
      {/each}
    </ul>
  </section>
{/if}
{#if later.length}
  <section class="card">
    <h2 class="ct">{t("Geht von selbst hinaus", "Leaves by itself")}</h2>
    <ul>
      {#each later as p (p.id)}
        <li>
          <a href="/to/proposal/{p.id}">
            <Icon name="clock" size={16} />
            <span><b>{p.title}</b></span>
            <em>{day(p.until!)}, {time(p.until!)}</em>
            <i><Icon name="arrow" size={14} /></i>
          </a>
        </li>
      {/each}
    </ul>
  </section>
{/if}

<style>
  h2 {
    margin-bottom: 4px;
  }
  li + li {
    border-top: 1px solid var(--hl);
  }
  a {
    display: grid;
    grid-template-columns: 16px minmax(0, 1fr) auto 14px;
    gap: 2px 14px;
    align-items: start;
    margin: 0 -10px;
    padding: 12px 10px;
    border-radius: var(--r-md);
  }
  a:hover {
    background: var(--field);
  }
  a > :global(svg) {
    margin-top: 3px;
    color: var(--mute);
  }
  span {
    display: grid;
    gap: 2px;
  }
  b {
    font-weight: 500;
    overflow-wrap: anywhere;
  }
  small {
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
  em {
    padding-top: 2px;
    color: var(--mute);
    font-size: var(--t-sm);
    font-style: normal;
    white-space: nowrap;
  }
  em.warn {
    color: var(--warn-ink);
  }
  i {
    grid-column: 4;
    margin-top: 3px;
    color: var(--mute);
    transition: translate var(--quick, 0.15s);
  }
  a:hover i {
    translate: 3px 0;
  }
  @media (max-width: 560px) {
    a {
      grid-template-columns: 16px minmax(0, 1fr) 14px;
    }
    em {
      grid-row: 2;
      grid-column: 2;
    }
    i {
      grid-row: 1;
      grid-column: 3;
    }
  }
</style>
