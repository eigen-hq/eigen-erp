<script lang="ts">
  // How the VAT gets to the tax office: get the file, upload it there. The special
  // advance is one number that is typed in. Reporting it stays with the person,
  // who is signed in at ELSTER.
  import { Doing, fileURL, month, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { Snippet } from "svelte";
  import { api, type Out } from "../lib.ts";
  import Num from "./Num.svelte";
  let { v, last, before, since, ask }: { v: Out<"getVat">; /** The third step, where the yes stands beside it. */ last?: Snippet; /** What somebody said they paid in the year before, and from when on. */ before?: number; since?: string; ask?: (before: number | undefined, since: string | undefined) => void } = $props();
  const f = $derived(v.file!);
  const copy = async () => (await navigator.clipboard.writeText(String(v.due)), tell(t(`${v.due} kopiert.`, `Copied ${v.due}.`)));
  const doing = new Doing();
  let got = $state(""), other = $state(false);
  const old = $derived((v.ahead?.year ?? 0) - 1);
  /** The months a business can have begun in, in the year that counts. */
  const starts = $derived(Array.from({ length: 11 }, (_, i) => `${old}-${String(i + 2).padStart(2, "0")}`));
  const landed = $derived(f?.lands.find((l) => l.key === f.land)?.name);
  const get = () =>
    doing.do(async () => {
      const file = await api.writeVatFile({ period: v.period });
      const a = Object.assign(document.createElement("a"), { href: fileURL(file.id), download: file.name });
      a.click();
      got = file.name;
    }, true);
  const land = (key: string) => doing.do(async () => (await api.updateCompany({ change: { tax: { land: key } } }), (other = false)), true);
</script>

<ol class="steps">
  {#if v.ahead}
  {#if ask && (before !== undefined || !v.ahead.known)}<li class="wide">
    <div>
      <b>{since === "new" ? t(`Was werdet ihr ${v.ahead.year} an Umsatzsteuer zahlen?`, `What VAT will you pay in ${v.ahead.year}?`) : t(`Was habt ihr ${old} vorausgezahlt?`, `What did you pay in advance in ${old}?`)}</b>
      <p>{since === "new" ? t("Schätz, was ihr dieses Jahr voraussichtlich ans Finanzamt zahlt. Mehr verlangt das Formular bei einer neuen Firma nicht.", "Estimate what you expect to pay the tax office this year. The form asks no more of a new company.") : t("Alle Umsatzsteuer-Meldungen des Jahres zusammen. Die Summe steht im Umsatzsteuerbescheid oder bei ELSTER in euren Meldungen.", "All VAT returns of the year together. The sum stands in the VAT assessment, or at ELSTER with your returns.")}</p>
      <label class="field land"><span>{t("Euch gibt es", "You have been around")}</span><select value={since ?? ""} onchange={(e) => ask(before, e.currentTarget.value || undefined)}><option value="">{t(`schon länger als seit Januar ${old}`, `since January ${old} or longer`)}</option>{#each starts as m (m)}<option value={m}>{t(`seit ${month(m + "-15")}`, `since ${month(m + "-15")}`)}</option>{/each}<option value="new">{t(`erst seit ${v.ahead.year}`, `only since ${v.ahead.year}`)}</option></select></label>
    </div>
    <Num class="in sum" money label={t("Summe in Euro", "Sum in euros")} value={before} change={(n) => ask(n, since)} placeholder={t("0,00", "0.00")} />
  </li>{/if}
  {#if v.ahead.known}<li>
    <div>
      <b>{t("Bei ELSTER eintragen", "Enter it at ELSTER")}</b>
      <p>{t(`Melde dich dort an, wähl das Jahr ${v.ahead.year} und trag bei Kennzahl 38 diese Zahl ein. Mehr braucht es nicht.`, `Sign in there, pick the year ${v.ahead.year} and enter this number in field 38. Nothing else is needed.`)}</p>
      <button class="copy" onclick={copy} aria-label={t(`${v.due} kopieren`, `Copy ${v.due}`)}>{v.due}<Icon name="copy" size={12} /></button>
    </div>
    <a class="b p" href={v.site} target="_blank" rel="noopener noreferrer"><Icon name="go" size={14} />{t("ELSTER öffnen", "Open ELSTER")}</a>
  </li>{:else}<li>
    <div>
      <b>{t("Bei ELSTER eintragen", "Enter it at ELSTER")}</b>
      <p>{t("Sobald ich deine Zahl kenne, steht hier die eine Summe, die ins Formular gehört.", "Once I know your number, the one sum that belongs into the form stands here.")}</p>
    </div>
  </li>{/if}
  {:else}
  <li class:ok={got}>
    <div>
      <b>{t("Datei laden", "Get the file")}</b>
      {#if got}<p role="status">{t(`„${got}“ liegt jetzt bei deinen Downloads. Am besten geht es am Computer weiter.`, `“${got}” is in your downloads now. It is easiest to go on at a computer.`)}</p>
      {:else if f.missing}<p>{t("Dafür brauche ich noch eure Steuernummer. Sie steht auf jedem Brief vom Finanzamt.", "For this I still need your tax number. It stands on every letter from the tax office.")}</p>
      {:else}
        <p>{f.number ? t("Darin stehen alle Zahlen und eure Steuernummer, so wie ELSTER sie braucht.", "It holds all numbers and your tax number, the way ELSTER needs them.") : t("Eure Steuernummer sieht nach einem anderen Bundesland aus. Wo ist euer Finanzamt?", "Your tax number looks like one of another Land. Where is your tax office?")}</p>
        {#if landed && f.number && !other}<p>{t(`Euer Finanzamt ist in ${landed}.`, `Your tax office is in ${landed}.`)} <button class="lk" onclick={() => (other = true)}>{t("Ändern", "Change")}</button></p>
        {:else}<label class="field land"><span>{t("Finanzamt in", "Tax office in")}</span><select value={f.land} disabled={doing.now} onchange={(e) => void land(e.currentTarget.value)}>{#if !f.land}<option value="">{t("Bitte wählen", "Please choose")}</option>{/if}{#each f.lands as l (l.key)}<option value={l.key}>{l.name}</option>{/each}</select></label>{/if}
      {/if}
    </div>
    {#if f.missing}<a class="b p" href="/settings/letter">{t("Eintragen", "Enter it")}</a>{:else}<button class={["b", !got && "p"]} disabled={doing.now || !f.number} onclick={get}><Icon name="files" size={14} />{got ? t("Noch einmal", "Once more") : t("Datei laden", "Get the file")}</button>{/if}
  </li>
  <li>
    <div>
      <b>{t("Bei ELSTER hochladen", "Upload it at ELSTER")}</b>
      <p>{t("Melde dich an, wähl das Jahr, geh auf „Weiter“ und such dort die Datei aus. Dann sind alle Felder ausgefüllt. Prüf sie kurz und schick sie ab.", "Sign in, pick the year, press “Weiter” and choose the file there. Then all fields are filled in. Look them over and send them.")}</p>
    </div>
    <a class={["b", got && "p"]} href={v.site} target="_blank" rel="noopener noreferrer"><Icon name="go" size={14} />{t("ELSTER öffnen", "Open ELSTER")}</a>
  </li>
  {/if}
  {#if last}<li>{@render last()}</li>{/if}
</ol>
{#if doing.fault}<Fault fault={doing.fault} small />{/if}
<details>
  <summary>{t("Noch kein Zugang zu ELSTER?", "No access to ELSTER yet?")}</summary>
  <p>{t("Leg dort ein Benutzerkonto für eure Firma an, das kostet nichts. Der Code dafür kommt mit der Post und braucht zwei bis drei Wochen. Fang am besten gleich damit an.", "Create an account for your company there, it is free. The code for it comes by post and takes two to three weeks. It is best to start right away.")}</p>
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
  .ok::before {
    content: "✓";
    background: var(--ok-bg, var(--field));
    color: var(--ok, var(--ink));
  }
  .steps :global(.sum) {
    width: 150px;
  }
  .copy {
    margin-top: 8px;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 32px;
    padding: 2px 14px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--field);
    color: var(--ink);
    font: inherit;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    cursor: pointer;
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
  @container (max-width: 35rem) {
    li {
      grid-template-columns: 26px minmax(0, 1fr);
      align-items: start;
    }
    li > :global(.b),
    li > :global(.sum) {
      grid-column: 2;
      justify-self: start;
    }
  }
</style>
