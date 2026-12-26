<script lang="ts">
  // Who sees the books, and whether they may change something there too. Everybody else hands in receipts and
  // trips of their own.
  import { data, Doing, here, t, tell } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api, either, type In, type Out } from "../lib.ts";
  type Person = Out<"listKeepers">["people"][number];
  type May = In<"setAccess">["may"];
  const read = data(() => api.listKeepers({}), ["setting", "kit_person"]);
  const all = $derived(read.value?.people ?? []);
  const see = $derived(all.filter((p) => p.keeps || p.looks)), rest = $derived(all.filter((p) => !p.keeps && !p.looks));
  const may = $derived(!!here.me?.person.admin);
  const doing = new Doing();
  const ways: [May, string][] = [
    ["look", t("Nur ansehen", "Only look")],
    ["change", t("Auch ändern", "Change too")],
  ];
  const says = { look: t("darf alles ansehen und nichts ändern.", "may look at everything and change nothing."), change: t("darf jetzt alles sehen und ändern.", "may see and change everything now."), own: t("sieht nur noch eigene Belege.", "only sees receipts of their own now.") };
  const set = (p: Person, way: May) =>
    doing.do(async () => {
      read.set(await api.setAccess({ person: p.id, may: way }));
      tell(`${p.name} ${says[way as keyof typeof says]}`, { undo: true });
    });
</script>

<section class="card">
  <h2 class="ct">{t("Wer die Bücher sieht", "Who sees the books")}</h2>
  {#if read.fault && !read.value}<Fault fault={read.fault} again={read.again} small />
  {:else if !read.value}<div class="wait" style:height="120px"></div>
  {:else}
    <p class="t2">{t("Rechnungen, Konto, Monate und die Belege von allen. „Nur ansehen“ passt für die Steuerberatung: Dort lässt sich nichts ändern, senden oder löschen. Wen du auf eurer Plattform von außen einlädst, der beginnt damit.", "Invoices, the account, the months and everybody's receipts. “Only look” is right for a tax advisor: nothing can be changed, sent or deleted there. Whoever you let in from outside on your platform starts with that.")}</p>
    <ul>
      {#each see as p (p.id)}
        <li>
          <Avatar name={p.name} size={32} />
          <span><b>{p.name}</b><small>{p.admin ? t("Verwaltet eure Plattform und darf deshalb immer alles", "Runs your platform and so may always do everything") : [p.mail, p.guest && t("von außen", "from outside")].filter(Boolean).join(", ")}</small></span>
          {#if may && !p.admin}
            <div class="seg" role="radiogroup" aria-label={t(`Was ${p.name} darf`, `What ${p.name} may do`)}>{#each ways as w (w[0])}<button role="radio" aria-checked={(w[0] === "change") === p.keeps} disabled={doing.now} onclick={() => (w[0] === "change") !== p.keeps && void set(p, w[0])}>{w[1]}</button>{/each}</div>
            <button class="b q round" aria-label={t(`${p.name} herausnehmen`, `Take ${p.name} out`)} title={t("Herausnehmen", "Take out")} disabled={doing.now} onclick={() => void set(p, "own")}><Icon name="x" size={14} /></button>
          {:else if !p.admin}<em class="mute small">{ways.find((w) => (w[0] === "change") === p.keeps)![1]}</em>{/if}
        </li>
      {/each}
    </ul>
    {#if may && rest.length}
      <label class="field"><span>{t("Jemanden dazunehmen, erst einmal zum Ansehen", "Add somebody, to look at first")}</span><select disabled={doing.now} value="" onchange={(e) => { const p = rest.find((x) => x.id === e.currentTarget.value); e.currentTarget.value = ""; if (p) void set(p, "look"); }}><option value="" disabled>{t("Auswählen …", "Choose …")}</option>{#each rest as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select></label>
    {/if}
    {#if may}<small class="only">{t("Wer in der Liste fehlt, kann diese App noch nicht öffnen. Einladen kannst du auf eurer Plattform.", "Whoever is missing from the list cannot open this app yet. You invite people on your platform.")}</small>
    {:else}<small class="only"><Icon name="lock" size={14} />{t(`Das ändert nur ${either(see.filter((p) => p.admin).map((p) => p.name))}.`, `Only ${either(see.filter((p) => p.admin).map((p) => p.name))} can change this.`)}</small>{/if}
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
  em {
    font-style: normal;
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
  /* On a phone what they may do stands under who they are. */
  @media (max-width: 640px) {
    li {
      flex-wrap: wrap;
      padding: 12px 0;
    }
    li span {
      flex-basis: calc(100% - 100px);
    }
    li .seg {
      order: 1;
      margin-left: 46px;
    }
  }
</style>
