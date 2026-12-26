<script lang="ts">
  // What people come for most often, one press away. Everything else they say in the line below.
  import { Doing, go, t, upload } from "@cell/app";
  import Icon from "@cell/ui/Icon.svelte";
  import { handIn, readable } from "../hand.ts";
  import { api } from "../lib.ts";
  let { statement = true }: { /** The page asks for the first statement in a place of its own. */ statement?: boolean } = $props();
  let pick = $state<HTMLInputElement>(), reads = $state<"" | "bill" | "statement">("");
  const doing = new Doing(), taking = new Doing();
  const write = (kind: "invoice" | "quote") => doing.do(async () => go("/income/" + (await api.createDocument({ kind, lines: [] })).id));
  const choose = (what: "bill" | "statement") => {
    reads = what;
    pick!.accept = what === "bill" ? "application/pdf,image/*,.xml,.zip" : readable;
    pick!.click();
  };
  const take = (files: File[]) =>
    taking.do(async () => {
      if (files.length) await handIn(await Promise.all(files.map(async (f) => (await upload(f)).id)));
    });
</script>

<div class="acts wishes" role="group" aria-label={t("Was möchtest du tun?", "What would you like to do?")}>
  <button class="b" disabled={doing.now} onclick={() => write("invoice")}><Icon name="files" size={14} />{t("Rechnung schreiben", "Write an invoice")}</button>
  <button class="b" disabled={doing.now} onclick={() => write("quote")}><Icon name="write" size={14} />{t("Angebot schreiben", "Write a quote")}</button>
  <button class="b" disabled={taking.now} onclick={() => choose("bill")}><Icon name="clip" size={14} />{taking.now && reads === "bill" ? t("Ich sehe es mir an …", "Having a look …") : t("Beleg abgeben", "Hand in a bill")}</button>
  {#if statement}<button class="b" disabled={taking.now} onclick={() => choose("statement")}><Icon name="card" size={14} />{taking.now && reads === "statement" ? t("Ich sehe es mir an …", "Having a look …") : t("Kontoauszug einlesen", "Read a statement")}</button>{/if}
  <input bind:this={pick} type="file" multiple hidden onchange={(e) => (void take([...(e.currentTarget.files ?? [])]), (e.currentTarget.value = ""))} />
</div>

<style>
  .wishes {
    margin-top: 4px;
  }
  /* On a phone they are one row to push along: what waits for a yes stays in sight. */
  @media (max-width: 45em) {
    .wishes {
      flex-wrap: nowrap;
      margin-inline: calc(-1 * var(--s4));
      padding: 2px var(--s4);
      overflow-x: auto;
      scrollbar-width: none;
    }
    .wishes .b {
      flex: none;
      height: 44px;
      padding-inline: 18px;
    }
  }
</style>
