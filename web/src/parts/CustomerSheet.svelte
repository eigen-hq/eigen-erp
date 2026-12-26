<script lang="ts">
  // A new customer, from one sentence or a signature somebody pastes. Only the name has to be there: what an
  // invoice needs beyond it can follow.
  import { Doing, go, Said, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Say from "@cell/app/Say.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, reads } from "../lib.ts";
  import Num from "./Num.svelte";
  let { onclose }: { onclose: () => void } = $props();
  const f = $state({ name: "", contact: "", email: "", phone: "", street: "", zip: "", city: "", vatId: "", days: undefined as number | undefined, note: "" });
  const said = new Said(f, reads("customer"));
  const doing = new Doing();
  const save = (form: HTMLFormElement) =>
    doing.do(async () => {
      if (!(await said.ready(form))) return;
      const { name, days, note, ...rest } = $state.snapshot(f);
      const party = { name: name.trim(), ...Object.fromEntries(Object.entries(rest).filter(([, v]) => v.trim())) };
      await go("/people/" + (await api.savePartner({ change: { party, ...(days ? { terms: { days } } : {}), ...(note.trim() ? { note: note.trim() } : {}) } })).partner.id);
    }, true);
</script>

<Sheet title={t("Neuer Kunde", "New customer")} {onclose}>
  <form id="who" class="stack" novalidate onsubmit={(e) => (e.preventDefault(), void save(e.currentTarget))}>
    <Say {said} hint={t("Café Krume, Marktstraße 5, 53111 Bonn, Frau Klein, info@krume.example", "Café Krume, Marktstraße 5, 53111 Bonn, Ms Klein, info@krume.example")} />
    <div class="fields">
      <label class="field all"><span>{t("Name der Firma oder der Person", "Name of the company or person")}</span><input bind:value={f.name} required /></label>
      <label class="field"><span>{t("Ansprechpartner", "Contact person")}</span><input bind:value={f.contact} /></label>
      <label class="field"><span>{t("E-Mail", "E-mail")}</span><input type="email" bind:value={f.email} /></label>
      <label class="field all"><span>{t("Straße und Nummer", "Street and number")}</span><input bind:value={f.street} /></label>
      <label class="field"><span>{t("Postleitzahl", "Postcode")}</span><input bind:value={f.zip} /></label>
      <label class="field"><span>{t("Ort", "Town")}</span><input bind:value={f.city} /></label>
      <label class="field"><span>{t("Telefon", "Phone")}</span><input type="tel" bind:value={f.phone} /></label>
      <label class="field"><span>{t("USt-IdNr.", "VAT ID")}</span><input bind:value={f.vatId} /></label>
      <div class="field"><span>{t("Tage zum Zahlen", "Days to pay")}</span><Num digits={0} label={t("Tage zum Zahlen", "Days to pay")} value={f.days || undefined} placeholder={t("wie immer", "as usual")} change={(n) => (f.days = n)} /></div>
      <label class="field"><span>{t("Notiz", "Note")}</span><input bind:value={f.note} /></label>
    </div>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </form>
  {#snippet foot()}<button class="b p" form="who" disabled={doing.now}>{t("Anlegen", "Create")}</button><button class="b" onclick={onclose}>{t("Zurück", "Back")}</button>{/snippet}
</Sheet>
