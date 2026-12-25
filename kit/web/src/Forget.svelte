<script lang="ts">
  // Deletes what nobody needs any more about somebody, after one look at it:
  //   {#if forget}<Forget ref="person/12" name={p.name} onclose={() => (forget = false)} ongone={() => go("/people")} />{/if}
  import { call } from "./api.ts";
  import Fault from "./Fault.svelte";
  import Forgetting from "./Forgetting.svelte";
  import { copyOf, type Choice, type Look, type Portion } from "./person.ts";
  import { Doing, tell } from "./say.svelte.ts";
  import Sheet from "./Sheet.svelte";
  import { t } from "./words.ts";

  let { ref, name, onclose, ongone }: { ref: string; name: string; onclose: () => void; ongone?: () => void } = $props();
  let input = $state.raw<Choice>({}), look = $state.raw<Look>(), took = $state(false);
  const doing = new Doing(), copying = new Doing();
  const saw = (l: Look) => {
    if (!look) input = { ...input, tell: !!l.mail };
    look = l;
  };
  const copy = () => copying.do(async () => (await copyOf(ref), (took = true)));
  const erase = () =>
    doing.do(async () => {
      const r = await call<{ stays: Portion[]; told?: boolean }>("forgetPerson", { ref, ...input });
      onclose();
      ongone?.();
      tell((r.stays.length ? t("Gelöscht ist, was gehen durfte.", "What was free to go is deleted.") : t("Gelöscht, für immer.", "Deleted, for good.")) + (r.told ? t(" Die Antwort ist unterwegs.", " The answer is on its way.") : ""));
    }, true);
</script>

<Sheet title={t(`Daten von ${name} löschen?`, `Delete the data of ${name}?`)} {onclose}>
  <Forgetting {ref} {input} change={(x) => (input = { ...input, ...x })} onlook={saw} />
  {#if look}
    <div class="copy">
      <span>{t("Vorher eine Kopie?", "A copy first?")}<small>{took ? t("Sie liegt bei deinen Downloads. Sieh sie durch, bevor du sie weitergibst: Auch andere können darin vorkommen.", "It is in your downloads. Look through it before you hand it on: others may be named in it too.") : t("Alles über sie in einer Datei, zum Weitergeben.", "Everything about them in one file, to hand over.")}</small></span>
      <button class="b" disabled={copying.now} onclick={copy}>{copying.now ? t("Kommt gleich …", "On its way …") : t("Herunterladen", "Download")}</button>
    </div>
  {/if}
  {#if doing.fault}<div class="broke"><Fault fault={doing.fault} small /></div>{/if}
  {#snippet foot()}
    <button class="b p l" disabled={doing.now || !look} onclick={erase}>{t("Für immer löschen", "Delete for good")}</button>
    <button class="b l" onclick={onclose}>{t("Nichts löschen", "Delete nothing")}</button>
  {/snippet}
</Sheet>

<style>
  .copy {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px 16px;
    margin-top: var(--s5);
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--field);
  }
  .copy span {
    flex: 1 1 240px;
    min-width: 0;
  }
  .copy .b {
    flex: none;
  }
  small {
    display: block;
    margin-top: 2px;
    color: var(--mute);
    font-size: var(--t-sm);
    text-wrap: pretty;
  }
  .broke {
    margin-top: var(--s4);
  }
</style>
