<script lang="ts">
  // Where the money goes that somebody gets back.
  import { Doing, t, tell, type Data } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { api, exact, iban, type Mine } from "../lib.ts";
  let { mine, set = false }: { mine: Data<Mine>; /** On the page of settings, where it can be changed too. */ set?: boolean } = $props();
  const now = $derived(iban(mine.value?.iban ?? ""));
  let typed = $state<string>();
  const doing = new Doing();
  const save = (e: SubmitEvent) => {
    e.preventDefault();
    void doing.do(async () => {
      await api.setMyAccount({ iban: typed ?? "" });
      await mine.again();
      typed = undefined;
      tell(t("Gut, dorthin geht dein Geld.", "Good, your money goes there."), { undo: true });
    }, true);
  };
  const id = $props.id();
</script>

<section class="card" class:need={!set}>
  <form onsubmit={save}>
    <label for={id}><b>{set ? t("Dein Konto", "Your account") : t(`Wohin sollen ${exact((mine.value?.back ?? 0) + (mine.value?.checking ?? 0))}?`, `Where should ${exact((mine.value?.back ?? 0) + (mine.value?.checking ?? 0))} go?`)}</b><small>{t("Die Nummer deines eigenen Kontos. Nur wer die Bücher führt, sieht sie.", "The number of your own account. Only those who keep the books see it.")}</small></label>
    <div class="line">
      <input {id} class="in" value={typed ?? now} oninput={(e) => (typed = e.currentTarget.value)} placeholder="DE00 0000 0000 0000 0000 00" autocomplete="off" spellcheck="false" autocapitalize="characters" />
      <button class="b" class:p={!set} disabled={doing.now || !typed?.trim() || iban(typed) === now}>{t("Speichern", "Save")}</button>
    </div>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
</section>

<style>
  form {
    display: grid;
    gap: 12px;
  }
  small {
    display: block;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .in {
    flex: 1 1 260px;
    max-width: 420px;
    font-variant-numeric: tabular-nums;
  }
</style>
