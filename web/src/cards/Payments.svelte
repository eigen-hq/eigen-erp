<script lang="ts">
  // Bills to pay together. One can leave some out.
  import { data, shortDay, t, type CardProps } from "@cell/app";
  import { api, exact, iban } from "../lib.ts";
  let { input, change, done }: CardProps = $props();
  const d = data(() => api.listPayables(), ["expense", "payment", "transfer", "document"]);
  // Everything that was suggested stays on the list, also what someone takes out.
  // svelte-ignore state_referenced_locally
  const asked: string[] = input.refs ?? [];
  const rows = $derived((d.value?.payables ?? []).filter((x) => asked.includes(x.ref)));
  const picked = $derived<string[]>(input.refs ?? []);
  const sum = $derived(rows.filter((r) => picked.includes(r.ref)).reduce((s, r) => s + r.sum, 0));
  const flip = (ref: string) => change({ refs: picked.includes(ref) ? picked.filter((x) => x !== ref) : [...picked, ref] });
</script>

{#if d.value}
  <ul>
    {#each rows as r (r.ref)}
      <li>
        <label>
          <input type="checkbox" checked={picked.includes(r.ref)} disabled={done} onchange={() => flip(r.ref)} />
          <span class="mid"><span class="cut">{r.name}</span><small class="cut">{r.what}</small><small>{iban(r.iban ?? "")}{r.fresh ? t(", zum ersten Mal", ", for the first time") : ""}</small></span>
          <span class="when">{r.saves ? t(`spart ${exact(r.saves)} bis ${shortDay(r.early!)}`, `saves ${exact(r.saves)} by ${shortDay(r.early!)}`) : r.due ? t(`fällig ${shortDay(r.due)}`, `due ${shortDay(r.due)}`) : ""}</span>
          <b>{exact(r.sum)}</b>
        </label>
      </li>
    {/each}
  </ul>
  {#if rows.length > 1}<p class="sum"><span>{t("Zusammen", "Together")}</span><b>{exact(sum)}</b></p>{/if}
{/if}

<style>
  li + li {
    border-top: 1px solid var(--hl);
  }
  label {
    display: flex;
    align-items: center;
    gap: 14px;
    min-height: 56px;
    padding: 8px 0;
    cursor: pointer;
  }
  input {
    width: 18px;
    height: 18px;
    margin: 0;
    accent-color: var(--ink);
  }
  .mid {
    display: grid;
    flex: 1;
    min-width: 0;
  }
  small,
  .when {
    color: var(--mute);
    font-size: var(--t-sm);
  }
  b {
    min-width: 92px;
    text-align: right;
    font-variant-numeric: tabular-nums;
    font-weight: 500;
  }
  .sum {
    display: flex;
    justify-content: space-between;
    padding-top: 12px;
    border-top: 1.5px solid var(--ink);
    font-size: var(--t-lead);
  }
  .sum b {
    font-weight: 600;
  }
  @container (max-width: 560px) {
    label {
      flex-wrap: wrap;
      row-gap: 0;
    }
    .when {
      order: 4;
      flex-basis: 100%;
      padding-left: 32px;
    }
  }
</style>
