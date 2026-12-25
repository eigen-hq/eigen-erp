<script lang="ts">
  // The person's days from here in their own calendar (App.Calendar), as a card of the settings page.
  // One button does it; the ways that need a few steps stand below, the one for their device first.
  import Icon from "@cell/ui/Icon.svelte";
  import { qr } from "@cell/ui/qr";
  import { tick } from "svelte";
  import { call } from "./api.ts";
  import { data } from "./data.svelte.ts";
  import Fault from "./Fault.svelte";
  import { Doing, tell } from "./say.svelte.ts";
  import { t } from "./words.ts";

  let { about, alone = false }: { /** What of the app stands in it, as a sentence: "Your meetings with customers." */ about: string; /** It has the page to itself, whose headline says it already. */ alone?: boolean } = $props();
  type Address = { there: boolean; since?: string; page: string; address?: string };
  const a = data(() => call<Address>("getCalendarAddress"), ["x_calendar"]);
  const doing = new Doing();
  const address = $derived(a.value?.address ?? ""), webcal = $derived(address.replace(/^https?:/, "webcal:"));
  const code = $derived(webcal && qr(webcal));

  const device = navigator.userAgent, phone = /iPhone|iPad/.test(device) || matchMedia("(max-width: 45em)").matches;
  let way = $state(/Android/.test(device) ? "google" : /Windows/.test(device) ? "outlook" : "apple");
  const ways = [["apple", "iPhone, Mac"], ["google", "Google"], ["outlook", "Outlook"]];
  let sure = $state<"renew" | "drop">(), copied = $state(false), field = $state<HTMLInputElement>(), byHand = $state(false);
  let link = $state<HTMLElement>(), keep = $state<HTMLElement>();
  // What was pressed makes room for the next thing: the keyboard goes along.
  const ask = async (x?: "renew" | "drop") => ((sure = x), await tick(), keep?.querySelector("button")?.focus());

  const add = () =>
    doing.do(async () => {
      a.set(await call<Address>("getCalendarAddress", { create: true }));
      if (webcal) location.href = webcal;
      await tick();
      link?.focus();
    });
  async function copy() {
    try {
      await navigator.clipboard.writeText(address);
      copied = true;
      setTimeout(() => (copied = false), 2400);
    } catch {
      byHand = true; // the browser does not let us: it stands there to be taken by hand
      setTimeout(() => field?.select());
    }
  }
  const renew = () => doing.do(async () => (await call("renewCalendarAddress"), await a.again(), (copied = byHand = false), await ask(), tell(t("Die neue Adresse steht. Füg den Kalender jetzt noch einmal hinzu.", "The new address is ready. Now add the calendar once more."))));
  const drop = () => doing.do(async () => (a.set(await call<Address>("dropCalendarAddress")), (sure = undefined), tell(t("Dein Kalender liest nicht mehr mit.", "Your calendar no longer reads along."))));
</script>

<section class="card" id="calendar">
  <h2 class={alone ? "vh" : "ct"}><Icon name="calendar" />{t("Im eigenen Kalender", "In your own calendar")}</h2>
  <p class="t2 intro">{about} {t("Dein Kalender schaut von selbst nach, was neu ist. Was du dort änderst, ändert hier nichts.", "Your calendar looks for what is new by itself. What you change there changes nothing here.")}</p>
  {#if a.fault?.code === "calendar-sealed"}
    <Fault fault={a.fault} small><button class="b p" disabled={doing.now} onclick={renew}>{t("Neue Adresse", "New address")}</button></Fault>
  {:else if a.fault && !a.value}<Fault fault={a.fault} again={a.again} small />
  {:else if !a.value}<div class="wait"></div>
  {:else if !a.value.there}
    <button class="b p" disabled={doing.now} onclick={add}>{t("Zum Kalender hinzufügen", "Add to calendar")}</button>
  {:else}
    <div class="acts">
      <a class="b p" href={webcal} bind:this={link}>{t("Zum Kalender hinzufügen", "Add to calendar")}</a>
      <button class="b" onclick={copy}><Icon name={copied ? "check" : "copy"} />{copied ? t("Kopiert", "Copied") : t("Adresse kopieren", "Copy the address")}</button>
      <span class="off" role="status">{copied ? t("Die Adresse ist kopiert.", "The address is copied.") : ""}</span>
    </div>
    {#if byHand}<input class="in" bind:this={field} readonly value={address} aria-label={t("Adresse deines Kalenders", "Address of your calendar")} onfocus={(e) => e.currentTarget.select()} />{/if}
    <div class="how">
      <div>
        <div class="seg" role="radiogroup" aria-label={t("Dein Kalender", "Your calendar")}>{#each ways as [w, l] (w)}<button role="radio" aria-checked={way === w} onclick={() => (way = w!)}>{l}</button>{/each}</div>
        {#if way === "apple"}
          <p>{phone ? t("Tipp oben auf den Knopf und dann auf „Abonnieren“.", "Tap the button above, then “Subscribe”.") : t("Auf dem Mac genügt der Knopf. Fürs iPhone hältst du die Kamera auf den Code und tippst auf „Abonnieren“.", "On a Mac the button is enough. For your iPhone, point its camera at the code and tap “Subscribe”.")}</p>
        {:else if way === "google"}
          <p>{t("Kopier die Adresse und füg sie bei Google am Computer ein: „Weitere Kalender“, das Plus, dann „Per URL“. Auf dem Android-Telefon steht er danach auch.", "Copy the address and paste it at Google on a computer: “Other calendars”, the plus, then “From URL”. After that it is on your Android phone too.")}</p>
          <p class="mute">{t("Google schaut nur ein paar Mal am Tag nach. Neues kann dort bis morgen brauchen.", "Google looks only a few times a day. News can take until tomorrow there.")}</p>
          <a class="lk" href="https://calendar.google.com/calendar/u/0/r/settings/addbyurl" target="_blank" rel="noreferrer">{t("Bei Google öffnen", "Open at Google")}</a>
        {:else}
          <p>{t("Kopier die Adresse. In Outlook gehst du auf „Kalender“, „Kalender hinzufügen“, „Aus dem Internet abonnieren“ und fügst sie ein.", "Copy the address. In Outlook go to “Calendar”, “Add calendar”, “Subscribe from web” and paste it.")}</p>
        {/if}
      </div>
      {#if way === "apple" && code && !phone}
        <svg class="qr" viewBox="-3 -3 {code.length + 6} {code.length + 6}" role="img" aria-label={t("Code mit der Adresse für die Kamera deines iPhones", "Code with the address for your iPhone's camera")}><path d={code.map((r, y) => r.map((on, x) => (on ? `M${x} ${y}h1v1h-1z` : "")).join("")).join("")} /></svg>
      {/if}
    </div>
    <div class="keep" bind:this={keep}>
      {#if sure}
        <p role="alert">{sure === "renew" ? t("Die alte Adresse gilt dann sofort nicht mehr. Du fügst den Kalender danach auf jedem Gerät neu hinzu.", "The old address stops at once. Afterwards you add the calendar again on every device.") : t("Dein Kalender bekommt dann nichts Neues mehr von hier. Du kannst ihn jederzeit wieder hinzufügen.", "Your calendar then gets nothing new from here. You can add it again any time.")}</p>
        <div class="acts">
          <button class="b p" disabled={doing.now} onclick={sure === "renew" ? renew : drop}>{sure === "renew" ? t("Neue Adresse holen", "Get a new address") : t("Abschalten", "Turn it off")}</button>
          <button class="b" onclick={() => ask()}>{t("Lieber nicht", "Rather not")}</button>
        </div>
      {:else}
        <p class="mute">{t("Wer die Adresse kennt, sieht diese Termine. Ist sie in falsche Hände geraten, hol dir eine neue.", "Whoever knows the address sees these dates. If it got into the wrong hands, get a new one.")}</p>
        <div class="acts">
          <button class="b" onclick={() => ask("renew")}>{t("Neue Adresse", "New address")}</button>
          <button class="b" onclick={() => ask("drop")}>{t("Abschalten", "Turn it off")}</button>
        </div>
      {/if}
    </div>
  {/if}
</section>

<style>
  .intro,
  p {
    max-width: 60ch;
    text-wrap: pretty;
  }
  .intro {
    margin-bottom: 14px;
  }
  .wait {
    width: 200px;
    height: var(--h-m);
    border-radius: var(--r-pill);
  }
  .off {
    position: absolute;
    clip-path: inset(50%);
  }
  .in {
    margin-top: 12px;
    font: var(--t-sm) var(--font-mono);
  }
  .how {
    display: flex;
    justify-content: space-between;
    gap: var(--s5);
    min-height: 148px;
    margin-top: var(--s5);
  }
  .how > div {
    display: grid;
    align-content: start;
    justify-items: start;
    gap: 10px;
    min-width: 0;
  }
  .seg {
    margin-bottom: 4px;
  }
  .qr {
    flex: none;
    width: 148px;
    height: 148px;
    border-radius: var(--r-md);
    background: #fff;
    fill: #000;
    shape-rendering: crispEdges;
  }
  .keep {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px var(--s5);
    margin-top: var(--s4);
    font-size: var(--t-sm);
  }
  .keep p {
    flex: 1 1 320px;
    max-width: 56ch;
  }
  @media (max-width: 45em) {
    .qr {
      display: none;
    }
    .how {
      min-height: 0;
    }
  }
</style>
