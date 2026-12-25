<script lang="ts">
  // How the VAT gets to the tax office: get the file, upload it there. Reporting
  // it stays with the person, who is signed in at ELSTER.
  import { Doing, fileURL, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { Snippet } from "svelte";
  import { api, type Out } from "../lib.ts";
  let { v, last }: { v: Out<"getVat">; /** The third step, where the yes stands beside it. */ last?: Snippet } = $props();
  const f = $derived(v.file!);
  const doing = new Doing();
  const get = () =>
    doing.do(async () => {
      const file = await api.writeVatFile({ period: v.period });
      const a = Object.assign(document.createElement("a"), { href: fileURL(file.id), download: file.name });
      a.click();
    }, true);
  const land = (key: string) => doing.do(() => api.updateCompany({ change: { tax: { land: key } } }), true);
</script>

<ol class="steps">
  <li>
    <div>
      <b>{t("Datei laden", "Get the file")}</b>
      {#if f.missing}<p>{t("Dafür brauche ich noch eure Steuernummer. Sie steht auf jedem Brief vom Finanzamt.", "For this I still need your tax number. It stands on every letter from the tax office.")}</p>
      {:else}
        <p>{f.number ? t("Darin stehen alle Zahlen und eure Steuernummer, so wie ELSTER sie braucht.", "It holds all numbers and your tax number, the way ELSTER needs them.") : t("Eure Steuernummer sieht nach einem anderen Bundesland aus. Wo ist euer Finanzamt?", "Your tax number looks like one of another Land. Where is your tax office?")}</p>
        <label class="field land"><span>{t("Finanzamt in", "Tax office in")}</span><select value={f.land} disabled={doing.now} onchange={(e) => void land(e.currentTarget.value)}>{#if !f.land}<option value="">{t("Bitte wählen", "Please choose")}</option>{/if}{#each f.lands as l (l.key)}<option value={l.key}>{l.name}</option>{/each}</select></label>
      {/if}
    </div>
    {#if f.missing}<a class="b p" href="/settings/letter">{t("Eintragen", "Enter it")}</a>{:else}<button class="b p" disabled={doing.now || !f.number} onclick={get}><Icon name="files" size={14} />{t("Datei laden", "Get the file")}</button>{/if}
  </li>
  <li>
    <div>
      <b>{t("Bei ELSTER hochladen", "Upload it at ELSTER")}</b>
      <p>{t("Anmelden, Jahr wählen, auf „Weiter“ und dort die Datei auswählen. Dann sind alle Felder ausgefüllt. Prüf sie kurz und schick sie ab.", "Sign in, pick the year, press “Weiter” and choose the file there. Then all fields are filled in. Look them over and send them.")}</p>
    </div>
    <a class="b" href={v.site} target="_blank" rel="noopener noreferrer"><Icon name="go" size={14} />{t("ELSTER öffnen", "Open ELSTER")}</a>
  </li>
  {#if last}<li>{@render last()}</li>{/if}
</ol>
{#if doing.fault}<Fault fault={doing.fault} small />{/if}
<details>
  <summary>{t("Noch kein Zugang zu ELSTER?", "No access to ELSTER yet?")}</summary>
  <p>{t("Leg dort ein Benutzerkonto für eure Firma an, das kostet nichts. Der Code dafür kommt mit der Post und braucht zwei bis drei Wochen. Fang am besten gleich damit an.", "Create an account for your company there, it is free. The code for it comes by post and takes two to three weeks. Best start right away.")}</p>
</details>

<style>
  .steps {
    display: grid;
    counter-reset: step;
  }
  li {
    display: grid;
    grid-template-columns: 26px minmax(0, 1fr) auto;
    align-items: center;
    gap: 14px;
    padding: 14px 0;
    counter-increment: step;
  }
  li + li {
    border-top: 1px solid var(--hl);
  }
  li::before {
    content: counter(step);
    display: grid;
    place-items: center;
    align-self: start;
    width: 26px;
    height: 26px;
    border-radius: 50%;
    background: var(--field);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  li :global(b) {
    font-weight: 600;
  }
  li :global(p) {
    max-width: 60ch;
    margin-top: 2px;
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.5;
  }
  .land {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 10px;
    margin-top: 10px;
  }
  .land select {
    width: auto;
    min-width: 0;
  }
  details {
    font-size: var(--t-sm);
  }
  summary {
    color: var(--t2);
    cursor: pointer;
  }
  details p {
    max-width: 64ch;
    margin-top: 6px;
    line-height: 1.55;
  }
  @container (max-width: 560px) {
    li {
      grid-template-columns: 26px minmax(0, 1fr);
      align-items: start;
    }
    li > :global(.b) {
      grid-column: 2;
      justify-self: start;
    }
  }
</style>
