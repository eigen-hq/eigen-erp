<script lang="ts">
  // One prepared step on a page of its own: where a link from outside leads,
  // such as the place that shows what waits in all apps. Decided or not.
  import { call } from "./api.ts";
  import { lookOf, type Proposal as P } from "./cards.svelte.ts";
  import { data } from "./data.svelte.ts";
  import Empty from "./Empty.svelte";
  import { pathOf } from "./prose.ts";
  import Proposal from "./Proposal.svelte";
  import { go } from "./router.svelte.ts";
  import { titled } from "./title.svelte.ts";
  import { t } from "./words.ts";

  let { id, home }: { id: number; /** What the first page is called: Today. */ home: string } = $props();
  const card = data(() => call<P>("getProposal", { id }), ["proposal"]);
  const place = $derived(card.value && lookOf(card.value).at?.(card.value));
  const p = $derived(place ? undefined : card.value);
  $effect(() => {
    if (place) void go(place, true);
  });
  titled(() => p?.title);
  const about = $derived(p?.ref ? pathOf(p.ref) : undefined);
</script>

<div class="page">
  {#if card.fault && !p}
    <Empty mood="think" title={card.fault.message} text={card.fault.detail}><a class="b p" href="/">{t(`Zu ${home}`, `To ${home}`)}</a></Empty>
  {:else if !p}<div class="wait" style:height="320px"></div>
  {:else}
    <header class="head"><h1 class="headline">{p.state === "open" || p.state === "failed" ? t("Das wartet auf dich.", "This is waiting for you.") : p.state === "timed" ? t("Das ist abgemacht.", "This is agreed.") : t("Das ist entschieden.", "This is decided.")}</h1></header>
    <section class="card" class:ready={p.state === "open"}><Proposal {p} again={card.again} /></section>
    <div class="acts">
      <a class="b" href="/">{t(`Zu ${home}`, `To ${home}`)}</a>
      {#if about && about !== "/"}<a class="b q" href={about}>{t("Worum es geht", "What it is about")}</a>{/if}
    </div>
  {/if}
</div>
