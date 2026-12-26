<script lang="ts">
  // The office, for who keeps the books: where things stand, what came in, what went out.
  import { data, lazy, pages, t, type Hit, type Me, type Proposal, type Uploaded } from "@cell/app";
  import Frame from "@cell/app/Frame.svelte";
  import Pages from "@cell/app/Pages.svelte";
  import { areas, books, find, on, tabs } from "./books.ts";
  import { name } from "./brand.ts";
  import { here } from "./here.svelte.ts";
  import { api, monthOf } from "./lib.ts";
  import Today from "./pages/Today.svelte";

  let { me }: { me: Me } = $props();
  pages({
    "/": Today,
    ...books,
    "/bring": lazy(() => import("./pages/Bring.svelte")),
    "/settings*": lazy(() => import("./pages/Settings.svelte")),
  });

  const now = data(() => api.getToday(), ["document", "payment", "expense", "entry", "contract", "setting", "worked", "account"]);
  const open = data(async () => (await api.listProposals({})) as { proposals: Proposal[] }, ["proposal"]);
  const waiting = $derived(open.value?.proposals.length ?? 0);
  const mood = $derived(!now.value?.known ? "ok" : now.value.outlook.low.sum < 0 ? "bad" : now.value.late.count || now.value.look ? "warn" : "ok");

  const counts = $derived<Record<string, number | undefined>>({ "/expenses": now.value?.look, "/account": now.value?.unclear });
  const all = $derived([{ href: "/", label: t("Heute", "Today"), icon: "sun" as const, count: waiting }, ...areas.map((a) => ({ ...a, count: counts[a.href] }))]);

  // What one could say, with a customer of their own once there is one.
  const best = data(() => api.listPartners({ kind: "customer", limit: 1 }));
  const whom = $derived(best.value?.partners[0]?.name.replace(/,? (GmbH|UG|AG|KG|OHG|GbR|mbH|e\. ?K\.|& Co\.).*$/, ""));
  const soon = new Date();
  soon.setMonth(soon.getMonth() + 1, 1);
  const ideas = $derived([
    ...here.ideas,
    whom ? t(`Schreib ${whom} eine Rechnung über 12 Stunden`, `Bill ${whom} for 12 hours`) : t("Schreib eine Rechnung über 12 Stunden", "Write an invoice for 12 hours"),
    t("Wer schuldet uns noch Geld?", "Who still owes us money?"),
    t(`Reicht das Geld bis Ende ${monthOf(soon)}?`, `Will the money last until the end of ${monthOf(soon)}?`),
    t("Rechne alle Stunden vom letzten Monat ab", "Bill all hours of last month"),
    t("Wie läuft es dieses Jahr?", "How is this year going?"),
    t("Welche Abos haben wir, und was wurde teurer?", "Which subscriptions do we have, and what became dearer?"),
  ]);

  /** What a file given to the line is good for here, before anyone has to say so. */
  const offer = (f: Uploaded): Hit | undefined =>
    /\.(xlsx|xls|ods|csv|tsv|vcf)$/i.test(f.name) ? { href: `/bring?file=${f.id}`, title: t("Als Liste übernehmen", "Import it as a list"), sub: t("Kunden, Preise oder offene Rechnungen. Du siehst vorher, was daraus wird.", "Customers, prices or open invoices. You see first what becomes of it."), icon: "team" }
    : /\.(pdf|xml)$/i.test(f.name) || f.mime.startsWith("image/") ? { href: `/expenses?file=${f.id}`, title: t("Als Beleg abgeben", "Hand it in as a bill"), sub: t("Ich lese ihn, prüfe ihn und lege ihn zum richtigen Monat", "I read it, check it and file it under the right month"), icon: "clip" }
    : undefined;
</script>

<Frame title={name} areas={all} tabs={tabs()} {on} {me} {mood} {ideas} {find} {offer}>
  <Pages {me} {now} {open} />
</Frame>
