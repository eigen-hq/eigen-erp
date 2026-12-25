<script lang="ts">
  // Who keeps the books and so sees everything. Everybody else hands in receipts and trips of their own.
  import { data, Doing, here, t, tell } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api } from "../lib.ts";
  const read = data(() => api.listKeepers({}), ["setting", "kit_person"]);
  const all = $derived(read.value?.people ?? []);
  const keep = $derived(all.filter((p) => p.keeps)), rest = $derived(all.filter((p) => !p.keeps));
  const may = $derived(!!here.me?.person.admin);
  const doing = new Doing();
  const name = (ids: string[], says: string) =>
    doing.do(async () => {
      read.set(await api.nameKeepers({ people: ids }));
      tell(says, { undo: true });
    });
  const add = (id: string) => name([...keep.map((p) => p.id), id], t(`${all.find((p) => p.id === id)?.name} sieht jetzt alles.`, `${all.find((p) => p.id === id)?.name} sees everything now.`));
  const drop = (id: string) => name(keep.filter((p) => p.id !== id).map((p) => p.id), t(`${all.find((p) => p.id === id)?.name} sieht nur noch eigene Belege.`, `${all.find((p) => p.id === id)?.name} only sees receipts of their own now.`));
</script>

<section class="card">
  <h2 class="ct">{t("Wer die Bücher führt", "Who keeps the books")}</h2>
  {#if read.fault && !read.value}<Fault fault={read.fault} again={read.again} small />
  {:else if !read.value}<div class="wait" style:height="120px"></div>
  {:else}
    <p class="t2">{t("Sie sehen und tun hier alles: Rechnungen, Konto, Belege und Reisen von allen.", "They see and do everything here: invoices, the account, everybody's receipts and trips.")}</p>
    <ul>
      {#each keep as p (p.id)}
        <li>
          <Avatar name={p.name} size={32} />
          <span><b>{p.name}</b><small>{p.admin ? t("Verwaltet eure Plattform und sieht deshalb immer alles", "Runs your platform and so always sees everything") : p.mail}</small></span>
          {#if may && !p.admin}<button class="b q round" aria-label={t(`${p.name} herausnehmen`, `Take ${p.name} out`)} title={t("Herausnehmen", "Take out")} disabled={doing.now} onclick={() => drop(p.id)}><Icon name="x" size={14} /></button>{/if}
        </li>
      {/each}
    </ul>
    {#if may && rest.length}
      <label class="field"><span>{t("Jemanden dazunehmen", "Add somebody")}</span><select disabled={doing.now} value="" onchange={(e) => (void add(e.currentTarget.value), (e.currentTarget.value = ""))}><option value="" disabled>{t("Auswählen …", "Choose …")}</option>{#each rest as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select></label>
    {:else if !may}<small class="only"><Icon name="lock" size={14} />{t(`Das ändert nur ${keep.filter((p) => p.admin).slice(0, 3).map((p) => p.name).join(" oder ")}.`, `Only ${keep.filter((p) => p.admin).slice(0, 3).map((p) => p.name).join(" or ")} can change this.`)}</small>{/if}
  {/if}
</section>
<section class="card">
  <h2 class="ct">{t("Und alle anderen", "And everybody else")}</h2>
  <p class="t2">{t("Sie geben hier ab, was sie für die Firma bezahlt haben oder gefahren sind, und sehen nur das. Ihr Geld kommt mit der nächsten Überweisung zurück. Was sie von Hand eintragen, liegt vorher bei dir auf Heute.", "They hand in here what they paid for the company or drove, and see only that. Their money comes back with the next transfer. What they type in by hand is on your page Today first.")}</p>
</section>

<style>
  .card {
    display: grid;
    gap: 14px;
  }
  .ct {
    margin-bottom: 0;
  }
  p {
    max-width: 72ch;
  }
  li {
    display: flex;
    align-items: center;
    gap: 14px;
    min-height: 52px;
  }
  li + li {
    border-top: 1px solid var(--hl);
  }
  li span {
    flex: 1;
    min-width: 0;
  }
  li b {
    display: block;
    font-weight: 500;
  }
  li small {
    display: block;
    color: var(--mute);
    font-size: var(--t-sm);
    overflow-wrap: anywhere;
  }
  .field {
    max-width: 340px;
  }
  .only {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--mute);
    font-size: var(--t-sm);
  }
</style>
