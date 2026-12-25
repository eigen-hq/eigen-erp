<script lang="ts">
  // One calm line above the one line: no network and what goes on without it,
  // something that did not arrive, or a page that has to be loaded anew.
  import Icon from "@cell/ui/Icon.svelte";
  import Fault from "./Fault.svelte";
  import { later, laters, type Input } from "./later.svelte.ts";
  import { leaving } from "./leave.svelte.ts";
  import { net } from "./net.svelte.ts";
  import { release } from "./release.svelte.ts";
  import { tell } from "./say.svelte.ts";
  import Sheet from "./Sheet.svelte";
  import { daysTo, list, t, time, when } from "./words.ts";

  let away = $state(false), slow = $state(false), open = $state(false);
  // A server that starts anew is back before anyone has to know.
  $effect(() => {
    if (!net.away) return void (away = false);
    const w = setTimeout(() => (away = true), 1500);
    return () => clearTimeout(w);
  });
  const waiting = $derived(later.inputs.length - later.refused.length);
  const waits = $derived(waiting ? (waiting === 1 ? t("Eine Eingabe wartet.", "One input waits.") : t(`${waiting} Eingaben warten.`, `${waiting} inputs wait.`)) : "");
  $effect(() => {
    if (!waiting) return void (slow = false);
    const w = setTimeout(() => (slow = true), 1500);
    return () => clearTimeout(w);
  });
  const still = $derived.by(() => {
    const { sayLater, ...own } = laters(), names = Object.values(own).map((x) => t(x, x.charAt(0).toLowerCase() + x.slice(1)));
    if (names.length > 2) return t("Was du eingibst, merke ich mir.", "I keep what you enter.");
    if (sayLater) names.push(t("was du mir schreibst,", "what you write to me"));
    if (!names.length) return t("Was hier steht, bleibt.", "What is here stays.");
    const all = list(names);
    return t(`${all[0]!.toUpperCase()}${all.slice(1)} merke ich mir.`, `I keep ${all}.`);
  });
  const line = $derived.by(() => {
    // What one reads is from then.
    const from = net.from && (daysTo(net.from) ? when(net.from) : time(net.from));
    if (away) return `${navigator.onLine ? t("Gerade keine Verbindung", "No connection right now") : t("Kein Netz", "No connection")}${from ? t(`, Stand ${from}`, `, as of ${from}`) : ""}. ${waits || still}`;
    const n = later.refused.length;
    if (n) return n === 1 ? t("Eine Eingabe kam nicht an.", "One input did not arrive.") : t(`${n} Eingaben kamen nicht an.`, `${n} inputs did not arrive.`);
    if (slow) return waits; // the rest gets through, this one does not
    return release.broken ? t("Eine neue Fassung ist da.", "A new version is here.") : "";
  });
  /** What they said, wherever in it that stands. */
  const words = (v: unknown): string => (!v || typeof v !== "object" ? "" : Object.entries(v).map(([k, x]) => (/^(text|said)$/.test(k) && typeof x === "string" ? x.trim() : words(x))).filter(Boolean).join("\n"));
  const name = (x: Input) => words(x.input) || laters()[x.op] || t("Eingabe", "Input");
  const leave = (x: Input) => void later.drop(x).then(() => tell(t("Verworfen.", "Discarded."), { button: { label: t("Rückgängig", "Undo"), press: () => void later.again(x) } }));
  $effect(() => {
    if (!later.inputs.length) open = false;
  });
</script>

<div class="at" role="status">
  {#if line}
    <p>
      {#if away}<Icon name="cloud" size={16} />{/if}<span>{line}</span>
      {#if later.inputs.length}<button class="lk" onclick={() => (open = true)}>{t("Ansehen", "Show")}</button>
      {:else if release.broken && !away}<button class="lk" onclick={() => location.reload()}>{t("Neu laden", "Load it")}</button>{/if}
    </p>
  {/if}
</div>

{#if leaving.answer}
  <Sheet title={t("Es wartet noch etwas", "Something still waits")} onclose={() => leaving.answer?.(false)}>
    <p class="ask">{later.inputs.length === 1 ? t("Eine Eingabe ist noch nicht angekommen. Wenn du dich jetzt abmeldest, ist sie weg.", "One input has not arrived yet. If you sign out now, it is gone.") : t(`${later.inputs.length} Eingaben sind noch nicht angekommen. Wenn du dich jetzt abmeldest, sind sie weg.`, `${later.inputs.length} inputs have not arrived yet. If you sign out now, they are gone.`)}</p>
    {#snippet foot()}
      <button class="b p l" onclick={() => leaving.answer?.(false)}>{t("Angemeldet bleiben", "Stay signed in")}</button>
      <button class="b l" onclick={() => leaving.answer?.(true)}>{t("Trotzdem abmelden", "Sign out anyway")}</button>
    {/snippet}
  </Sheet>
{:else if open}
  <Sheet title={t("Noch nicht angekommen", "Not there yet")} onclose={() => (open = false)}>
    <ul>
      {#each later.inputs as x (x.id)}
        <li>
          <div class="what">
            <p>{name(x)}</p>
            <small>{when(x.at)}</small>
            {#if x.wrong}<Fault small fault={{ message: x.wrong.error, ...x.wrong }}>{#if x.wrong.code !== "too-old"}<button class="b" onclick={() => void later.again(x)}>{t("Noch einmal", "Try again")}</button>{/if}</Fault>{/if}
          </div>
          <button class="b round" aria-label={t(`${name(x)} verwerfen`, `Discard ${name(x)}`)} title={t("Verwerfen", "Discard")} onclick={() => leave(x)}><Icon name="x" size={12} /></button>
        </li>
      {/each}
    </ul>
    {#if waiting}<p class="mute small">{t("Es geht von selbst raus, sobald du Netz hast. Es zählt der Zeitpunkt, der hier steht.", "It goes out by itself as soon as you have a connection. The time shown here is the one that counts.")}</p>{/if}
  </Sheet>
{/if}

<style>
  /* What stands above the line on a page moves up for it. */
  :global(:root:has(.dock > .at p)) {
    --away: 46px;
  }
  .at:empty,
  .at:not(:has(p)) {
    display: contents;
  }
  .at p {
    display: flex;
    align-items: center;
    justify-self: center;
    gap: 10px;
    width: fit-content;
    max-width: 100%;
    margin: 0 auto;
    padding: 8px 16px;
    border-radius: 20px;
    background: var(--surface);
    box-shadow: var(--shadow-sm), inset 0 0 0 1px var(--hl);
    color: var(--t2);
    font-size: var(--t-sm);
    animation: popin 0.3s var(--ease) both;
  }
  .lk {
    white-space: nowrap;
  }
  .ask {
    max-width: 46ch;
    color: var(--t2);
    font-size: var(--t-lead);
    line-height: 1.5;
    text-wrap: pretty;
  }
  ul {
    display: grid;
    gap: 4px;
    margin-bottom: var(--s4);
  }
  li {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    padding: 10px 0;
  }
  .what {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: 4px;
  }
  .what > p {
    display: -webkit-box;
    overflow: hidden;
    font-weight: 500;
    line-height: 1.45;
    overflow-wrap: anywhere;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    -webkit-box-orient: vertical;
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
</style>
