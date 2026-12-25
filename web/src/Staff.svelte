<script lang="ts">
  // For everybody who does not keep the books: what they paid for the company, and what comes back.
  import { data, lazy, pages, t, type Hit, type Me, type Uploaded } from "@cell/app";
  import Frame from "@cell/app/Frame.svelte";
  import Pages from "@cell/app/Pages.svelte";
  import { name } from "./brand.ts";
  import { finds } from "./find.ts";
  import { api, either, exact, titleOf } from "./lib.ts";
  import Mine from "./pages/Mine.svelte";

  let { me }: { me: Me } = $props();
  pages({
    "/": Mine,
    "/expenses/:id": lazy(() => import("./pages/MyPaper.svelte")),
    "/settings*": lazy(() => import("./pages/You.svelte")),
  });
  const mine = data(() => api.listMine({}), ["expense", "payment", "transfer", "partner", "setting"]);
  const all = $derived(mine.value?.receipts ?? []);
  const areas = $derived([{ href: "/", label: t("Meine Belege", "My receipts"), icon: "clip" as const, count: all.filter((r) => r.state === "ask").length || undefined }]);
  const ideas = [
    t("Ich war heute mit meinem Auto in Bonn, 64 km hin und zurück", "I drove to Bonn today in my own car, 64 km there and back"),
    t("4,50 € für die Parkuhr, ohne Beleg", "€4.50 for the parking meter, no receipt"),
    t("Wann bekomme ich mein Geld zurück?", "When do I get my money back?"),
  ];
  const find = async (q: string): Promise<Hit[]> =>
    all
      .filter((r) => finds(q, r.euros ?? r.gross ?? 0, r.shop, r.text, r.trip?.where, r.trip?.purpose))
      .slice(0, 6)
      .map((r) => ({ title: titleOf(r), sub: [r.trip ? r.trip.purpose : r.text, exact(r.euros ?? r.gross ?? 0)].filter(Boolean).join(", "), href: "/expenses/" + r.id, icon: "clip" as const }));
  const offer = (f: Uploaded): Hit | undefined =>
    /\.(pdf|xml)$/i.test(f.name) || f.mime.startsWith("image/") ? { href: `/?file=${f.id}`, title: t("Als Beleg abgeben", "Hand it in as a receipt"), sub: t("Ich lese ihn, und du bekommst dein Geld zurück", "I read it, and you get your money back"), icon: "clip" } : undefined;
</script>

<Frame title={name} {areas} {me} {ideas} {find} {offer}>
  <Pages {me} {mine}>
    {#snippet none()}
      <div class="page">
        <header class="head">
          <h1 class="headline">{t("Das sehen nur die, die hier die Bücher führen.", "Only those who keep the books here see this.")}</h1>
          {#if mine.value?.keepers.length}<p class="lead">{t(`Frag ${either(mine.value.keepers)}, wenn du es brauchst.`, `Ask ${either(mine.value.keepers)} if you need it.`)}</p>{/if}
        </header>
        <div class="acts"><a class="b p l" href="/">{t("Zu meinen Belegen", "To my receipts")}</a></div>
      </div>
    {/snippet}
  </Pages>
</Frame>
