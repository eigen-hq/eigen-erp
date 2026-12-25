<script lang="ts">
  // Something on a receipt that only the one who paid it knows: the receipt, and just those fields.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Side from "../cards/Side.svelte";
  import { api, titleOf, type In, type Own } from "../lib.ts";
  import MyFields from "./MyFields.svelte";
  import Slip from "./Slip.svelte";
  let { r, done }: { r: Own; done: () => Promise<void> } = $props();
  type Said = In<"changeMine">["change"];
  let said = $state<Said>({});
  const v = $derived<Said>({ gross: r.gross, currency: r.currency, date: r.date, shop: r.shop, text: r.text, occasion: r.occasion, guests: r.guests, ...said });
  const asks = $derived(r.asks ?? []);
  // Nobody could read it: where it is from and what for goes along with it.
  const only = $derived(asks.includes("gross") ? [...asks, "shop", "text"] : asks);
  const ready = $derived(asks.every((k) => !!v[k as "gross"]));
  const doing = new Doing();
  const save = (e: SubmitEvent) => {
    e.preventDefault();
    void doing.do(async () => {
      if (!(await api.changeMine({ id: r.id, change: said }))) return;
      tell(t("Danke, das war es schon.", "Thank you, that was all."), { undo: true });
      await done();
    }, true);
  };
</script>

<section class="card need">
  <form onsubmit={save}>
    <div><h2>{titleOf(r)}</h2><p>{r.says}</p></div>
    <Side href="/expenses/{r.id}" label={t("Ganz ansehen", "See it all")}>
      {#snippet picture()}<Slip pages={r.pages} small name={titleOf(r)} />{/snippet}
      <MyFields {v} {only} put={(c) => (said = { ...said, ...c })} />
      {#if doing.fault}<Fault fault={doing.fault} small />{/if}
      <div class="acts"><button class="b p l" disabled={doing.now || !ready}>{t("Fertig", "Done")}</button></div>
    </Side>
  </form>
</section>

<style>
  form {
    display: grid;
    gap: 16px;
  }
  h2 {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
  }
  p {
    max-width: 75ch;
    text-wrap: pretty;
    color: var(--t2);
  }
</style>
