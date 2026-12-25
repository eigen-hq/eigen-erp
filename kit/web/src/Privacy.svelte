<script lang="ts">
  // What everybody has a right to know, as a card of the settings page: everything about themselves in one
  // file, and how long things stay.
  import Icon from "@cell/ui/Icon.svelte";
  import { asFault, call, type Fault as Broken } from "./api.ts";
  import Fault from "./Fault.svelte";
  import { copyOf } from "./person.ts";
  import { Doing } from "./say.svelte.ts";
  import { day, t } from "./words.ts";

  type Period = { what: string; until: string; why: string };
  let list = $state.raw<Period[]>(), fault = $state.raw<Broken>(), until = $state("");
  const doing = new Doing();
  const take = () => doing.do(async () => (until = (await copyOf()).until));
  const read = async () => {
    try {
      list = (await call<{ periods: Period[] }>("listPeriods")).periods;
      fault = undefined;
    } catch (e) {
      fault = asFault(e);
    }
  };
  /** It has the page to itself, whose headline says it already. */
  let { alone = false }: { alone?: boolean } = $props();
</script>

<section class="card" id="privacy">
  <h2 class={alone ? "vh" : "ct"}><Icon name="shield" />{t("Datenschutz", "Privacy")}</h2>
  <div class="mine">
    <p>
      {t("Alles, was hier über dich gespeichert ist", "Everything stored about you here")}
      <small role="status">{until ? t(`Es liegt bei deinen Downloads. Hier wird die Datei bis ${day(until)} von selbst gelöscht.`, `It is in your downloads. Here the file is deleted by itself by ${day(until)}.`) : t("Was in dieser App über dich steht, dein Konto, deine Gespräche mit mir und was du getan hast, in einer Datei zum Lesen und Mitnehmen. Nur du bekommst sie.", "What this app has about you, your account, your talks with me and what you did, in one file to read and take along. Only you get it.")}</small>
    </p>
    <button class="b" disabled={doing.now} onclick={take}>{doing.now ? t("Kommt gleich …", "On its way …") : t("Herunterladen", "Download")}</button>
  </div>
  <details ontoggle={(e) => e.currentTarget.open && !list && void read()}>
    <summary>{t("Wie lange was bleibt", "How long things stay")}</summary>
    {#if fault}<Fault {fault} again={read} small />
    {:else if !list}<div class="wait" style:height="160px"></div>
    {:else}<dl>{#each list as p (p.what)}<div><dt>{p.what}<small>{p.why}</small></dt><dd>{p.until}</dd></div>{/each}</dl>{/if}
  </details>
</section>

<style>
  .mine,
  dl > div {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 16px var(--s5);
  }
  small {
    display: block;
    max-width: 56ch;
    margin-top: 2px;
    color: var(--mute);
    font-size: var(--t-sm);
    line-height: 1.45;
    text-wrap: pretty;
  }
  .mine .b {
    flex: none;
  }
  details {
    margin-top: var(--s4);
  }
  summary {
    width: fit-content;
    color: var(--t2);
    cursor: pointer;
  }
  dl {
    margin-top: 6px;
  }
  dl > div {
    padding: 10px 0;
  }
  dl > div + div {
    border-top: 1px solid var(--hl);
  }
  dd {
    flex: none;
    color: var(--t2);
    font-variant-numeric: tabular-nums;
  }
  @media (max-width: 30em) {
    .mine {
      flex-wrap: wrap;
    }
  }
</style>
