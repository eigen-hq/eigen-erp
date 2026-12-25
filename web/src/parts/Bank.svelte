<script lang="ts">
  // Transfers that were prepared together: the last step belongs to the
  // person, at their bank. One file for the whole lot, or one code after the
  // other for the phone.
  import { Doing, fileURL, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, exact, iban, pageOf, plural, type Out } from "../lib.ts";
  import Qr from "./Qr.svelte";
  let { batch }: { batch: Out<"getPayments">["batches"][number] } = $props();
  const ready = $derived(batch.transfers.filter((x) => !x.stale)), old = $derived(batch.transfers.filter((x) => x.stale));
  let at = $state(0), codes = $state(false);
  const x = $derived(ready[Math.min(at, ready.length - 1)]);
  const sum = $derived(ready.reduce((s, r) => s + r.sum, 0));
  const doing = new Doing();
  const phone = matchMedia("(pointer: coarse) and (max-width: 640px)").matches;
  const copy = async (what: string, s: string) => (await navigator.clipboard.writeText(s), tell(t(`${what} kopiert.`, `Copied: ${what}.`)));
  let code = $state<HTMLElement>();
  /** The code as a picture: banking apps take one from the photos of the same phone. */
  const picture = () =>
    doing.do(async () => {
      const svg = code!.querySelector("svg")!, img = new Image(), at = document.createElement("canvas");
      const text = new XMLSerializer().serializeToString(svg).replace("<svg", '<svg width="640" height="640"');
      img.src = "data:image/svg+xml;charset=utf-8," + encodeURIComponent(text);
      await img.decode();
      at.width = at.height = 720;
      const g = at.getContext("2d")!;
      g.fillStyle = "#fff";
      g.fillRect(0, 0, 720, 720);
      g.drawImage(img, 40, 40, 640, 640);
      const url = URL.createObjectURL(await new Promise<Blob>((ok) => at.toBlob((b) => ok(b!), "image/png")));
      Object.assign(document.createElement("a"), { href: url, download: `${x!.name}.png` }).click();
      setTimeout(() => URL.revokeObjectURL(url), 10_000);
    });
  const sent = (transfer?: number) =>
    doing.do(async () => {
      const { paid } = await api.sentPayments({ batch: batch.batch, transfer });
      tell(paid ? t("Gut, als bezahlt eingetragen.", "Good, entered as paid.") : t("Gut. Der nächste Kontoauszug bestätigt es.", "Good. The next statement will confirm it."), { undo: true });
    }, true);
</script>

{#snippet turn()}
  <div class="acts"><button class="b round" aria-label={t("Vorige", "Previous")} disabled={at <= 0} onclick={() => at--}><Icon name="back" size={14} /></button><span>{t(`${Math.min(at, ready.length - 1) + 1} von ${ready.length}`, `${Math.min(at, ready.length - 1) + 1} of ${ready.length}`)}</span><button class="b round" aria-label={t("Nächste", "Next")} disabled={at >= ready.length - 1} onclick={() => at++}><Icon name="arrow" size={14} /></button></div>
{/snippet}

{#if ready.length || old.length}
  <section class="card need">
    {#if x}
    <div class="head">
      <div>
        <h2 class="t-title">{t(`${plural(ready.length, ["Überweisung", "Überweisungen"], ["", ""])} über ${exact(sum)}`, `${plural(ready.length, ["", ""], ["transfer", "transfers"])}, ${exact(sum)}`)} {t("bereit für die Bank", "ready for the bank")}</h2>
        <p class="t2">{t("Den letzten Schritt machst du bei deiner Bank. Sobald das Geld auf dem Kontoauszug steht, hake ich alles selbst ab.", "The last step is yours, at your bank. Once the money shows on the statement, I tick it all off myself.")}</p>
      </div>
    </div>
    <div class="ways">
      {#if batch.file}<div class="way">
        <b>{ready.length > 1 ? t("Alle auf einmal", "All at once") : t("Als Datei", "As a file")}</b>
        <p>{t("Lade die Datei in dein Online-Banking, meist unter „Sammelüberweisung“ oder „Datei senden“.", "Upload the file to your online banking, usually under “bulk transfer” or “send file”.")}</p>
        <a class={["b l", !phone && "p"]} href={fileURL(batch.file)} download><Icon name="files" size={14} />{t("Datei laden", "Get the file")}</a>
      </div>{/if}
      <div class="way" class:first={phone}>
        <b>{phone ? t("In deiner Banking-App", "In your banking app") : t("Mit dem Handy", "With your phone")}</b>
        {#if phone}
          <p>{t("Tipp an, was du dort einfügen willst.", "Tap what you want to paste there.")}</p>
          <ul class="copies">
            {#each [[t("Empfänger", "Payee"), x.name, x.name], ["IBAN", iban(x.iban), x.iban], [t("Betrag", "Amount"), exact(x.sum), x.sum.toFixed(2).replace(".", ",")], [t("Verwendungszweck", "Reference"), x.text, x.text]] as [name, shown, raw] (name)}
              <li><button onclick={() => copy(name!, raw!)}><span><small>{name}</small>{shown}</span><Icon name="copy" size={14} /></button></li>
            {/each}
          </ul>
          {#if ready.length > 1}{@render turn()}{/if}
          {#if x.code}<div hidden bind:this={code}><Qr text={x.code} label="" /></div><button class="b l" disabled={doing.now} onclick={picture}><Icon name="files" size={14} />{t("Code als Bild sichern", "Save the code as a picture")}</button><p>{t("Viele Banking-Apps lesen den Code auch aus deinen Fotos.", "Many banking apps read the code from your photos too.")}</p>{/if}
        {:else if codes && x.code}
          <div class="code"><div class="q"><Qr text={x.code} label={t(`Code für ${x.name}`, `Code for ${x.name}`)} /></div><div><b>{x.name}</b><p class="t-num">{exact(x.sum)}</p><p>{iban(x.iban)}</p><p>{x.text}</p></div></div>
          {#if ready.length > 1}{@render turn()}{/if}
        {:else}
          <p>{t("Öffne deine Banking-App, wähl „Foto-Überweisung“ oder „Scan2Pay“ und halt sie auf den Code.", "Open your banking app, choose the photo or scan transfer and point it at the code.")}</p>
          <button class="b l" onclick={() => (codes = true)}>{ready.length > 1 ? t("Codes zeigen", "Show the codes") : t("Code zeigen", "Show the code")}</button>
        {/if}
      </div>
    </div>
    <div class="acts sent"><button class="b" disabled={doing.now} onclick={() => sent()}><Icon name="check" size={14} />{t("Ist abgeschickt", "It is sent")}</button><span class="mute small">{t("Dann erinnere ich dich nicht mehr daran.", "Then I stop reminding you.")}</span></div>
    {/if}
    {#each old as o (o.id)}
      <div class="old">
        <p>{t(`Die Überweisung an ${o.name} über ${exact(o.sum)} gilt nicht mehr.`, `The transfer to ${o.name} of ${exact(o.sum)} no longer counts.`)}</p>
        <p class="t2">{t(`Sie ging an ${iban(o.iban)}, und das Konto hat sich danach geändert. Schick sie nicht mehr ab.`, `It was made out to ${iban(o.iban)}, and the account has changed since. Do not send it any more.`)}</p>
        <div class="acts"><button class="b" disabled={doing.now} onclick={() => sent(o.id)}>{t("War schon abgeschickt", "It was sent already")}</button><a class="lk" href={pageOf(o.vat ? "vat/" + o.vat : o.expense ? "expense/" + o.expense : "document/" + o.document)}>{t("Neu überweisen", "Transfer it anew")}</a></div>
      </div>
    {/each}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </section>
{/if}

<style>
  .old {
    display: grid;
    gap: 6px;
    padding: 16px 20px;
    border-radius: var(--r-md);
    background: var(--field);
  }
  .old:not(:first-child) {
    margin-top: 16px;
  }
  .old .acts {
    align-items: center;
    margin-top: 6px;
  }
  .sent {
    align-items: center;
    margin-top: 16px;
  }
  .head {
    display: block;
    padding: 0 0 18px;
  }
  .head p {
    max-width: 64ch;
    margin-top: 4px;
  }
  .ways {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr));
    gap: 12px;
  }
  .way {
    display: grid;
    gap: 10px;
    align-content: start;
    justify-items: start;
    padding: 18px 20px;
    border-radius: var(--r-md);
    background: var(--field);
  }
  .first {
    order: -1;
  }
  .way > p,
  .code p {
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .way .b.l {
    margin-top: 4px;
  }
  .code {
    display: flex;
    gap: 18px;
    align-items: center;
  }
  .code .t-num {
    color: var(--ink);
    font-size: 1.5rem;
  }
  .q {
    flex: none;
    width: 168px;
  }
  .copies {
    width: 100%;
  }
  .copies li + li {
    border-top: 1px solid var(--hl);
  }
  .copies button {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    width: 100%;
    min-height: 52px;
    padding: 8px 0;
    border: 0;
    background: none;
    text-align: left;
    overflow-wrap: anywhere;
  }
  .copies small {
    display: block;
    color: var(--mute);
  }
  .acts span {
    color: var(--mute);
    font-size: var(--t-sm);
  }
</style>
