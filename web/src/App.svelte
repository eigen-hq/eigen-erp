<script lang="ts">
  // The office: where things stand, what came in, what went out.
  import { at, data, lazy, pages, t, type Hit, type Proposal, type Uploaded } from "@cell/app";
  import Frame from "@cell/app/Frame.svelte";
  import Pages from "@cell/app/Pages.svelte";
  import Start from "@cell/app/Start.svelte";
  import { name } from "./brand.ts";
  import "./cards/index.ts";
  import { api, called, eur, monthOf } from "./lib.ts";
  import Today from "./pages/Today.svelte";

  const People = lazy(() => import("./pages/People.svelte"));
  pages({
    "/": Today,
    "/income": lazy(() => import("./pages/Income.svelte")),
    "/income/:id": lazy(() => import("./pages/Document.svelte")),
    "/regular": lazy(() => import("./pages/Regular.svelte")),
    "/customers": People,
    "/suppliers": People,
    "/people/:id": lazy(() => import("./pages/Partner.svelte")),
    "/expenses": lazy(() => import("./pages/Expenses.svelte")),
    "/expenses/:id": lazy(() => import("./pages/Expense.svelte")),
    "/running": lazy(() => import("./pages/Running.svelte")),
    "/projects": lazy(() => import("./pages/Projects.svelte")),
    "/projects/:id": lazy(() => import("./pages/Project.svelte")),
    "/account": lazy(() => import("./pages/Account.svelte")),
    "/months": lazy(() => import("./pages/Months.svelte")),
    "/months/*": lazy(() => import("./pages/Period.svelte")),
    "/years/:id": lazy(() => import("./pages/Year.svelte")),
    "/bring": lazy(() => import("./pages/Bring.svelte")),
    "/settings*": lazy(() => import("./pages/Settings.svelte")),
  });

  const now = data(() => api.getToday(), ["document", "payment", "expense", "entry", "contract", "setting", "worked", "account"]);
  const open = data(async () => (await api.listProposals({})) as { proposals: Proposal[] }, ["proposal"]);
  const waiting = $derived(open.value?.proposals.length ?? 0);
  const mood = $derived(!now.value?.known ? "ok" : now.value.outlook.low.sum < 0 ? "bad" : now.value.late.count || now.value.look ? "warn" : "ok");

  const areas = $derived([
    { href: "/", label: t("Heute", "Today"), icon: "sun" as const, count: waiting },
    { href: "/income", label: t("Einnahmen", "Income"), icon: "files" as const },
    { href: "/expenses", label: t("Ausgaben", "Expenses"), icon: "clip" as const, count: now.value?.look },
    { href: "/projects", label: t("Projekte", "Projects"), icon: "todo" as const },
    { href: "/account", label: t("Konto", "Account"), icon: "card" as const, count: now.value?.unclear },
    { href: "/months", label: t("Monate", "Months"), icon: "calendar" as const },
  ]);
  const income = [
    { href: "/income", label: t("Rechnungen und Angebote", "Invoices and quotes") },
    { href: "/regular", label: t("Regelmäßig", "Regular") },
    { href: "/customers", label: t("Kunden", "Customers") },
  ];
  const expenses = [
    { href: "/expenses", label: t("Belege", "Bills") },
    { href: "/running", label: t("Laufend", "Recurring") },
    { href: "/suppliers", label: t("Lieferanten", "Suppliers") },
  ];
  const tabs = $derived(income.some((x) => x.href === at.path) ? income : expenses.some((x) => x.href === at.path) ? expenses : []);
  const under: Record<string, string[]> = { "/income": ["/income", "/regular", "/customers"], "/expenses": ["/expenses", "/running", "/suppliers"], "/months": ["/months", "/years"] };
  const on = (a: { href: string }) => (a.href === "/" ? at.path === "/" : (under[a.href] ?? [a.href]).some((p) => at.path === p || at.path.startsWith(p + "/")));

  // What one could say, with a customer of their own once there is one.
  const best = data(() => api.listPartners({ kind: "customer", limit: 1 }));
  const whom = $derived(best.value?.partners[0]?.name.replace(/,? (GmbH|UG|AG|KG|OHG|GbR|mbH|e\. ?K\.|& Co\.).*$/, ""));
  const soon = new Date();
  soon.setMonth(soon.getMonth() + 1, 1);
  const ideas = $derived([
    whom ? t(`Schreib ${whom} eine Rechnung über 12 Stunden`, `Bill ${whom} for 12 hours`) : t("Schreib eine Rechnung über 12 Stunden", "Write an invoice for 12 hours"),
    t("Wer schuldet uns noch Geld?", "Who still owes us money?"),
    t(`Reicht das Geld bis Ende ${monthOf(soon)}?`, `Will the money last until the end of ${monthOf(soon)}?`),
    t("Rechne alle Stunden vom letzten Monat ab", "Bill all hours of last month"),
    t("Wie läuft es dieses Jahr?", "How is this year going?"),
    t("Welche Abos haben wir, und was wurde teurer?", "Which subscriptions do we have, and what became dearer?"),
  ]);

  async function find(q: string): Promise<Hit[]> {
    const [people, papers, projects] = await Promise.all([api.listPartners({ text: q, limit: 4 }), api.listDocuments({ text: q }), api.listProjects({ text: q })]);
    return [
      ...people.partners.map((p) => ({ title: p.name, sub: p.city, href: "/people/" + p.id, company: true })),
      ...projects.projects.slice(0, 2).map((p) => ({ title: p.name, sub: t("Projekt", "Project"), href: "/projects/" + p.id, icon: "todo" as const })),
      ...papers.papers.slice(0, 4).map((p) => ({ title: `${called(p)}, ${p.name}`, sub: [p.title, eur(p.gross)].filter(Boolean).join(", "), href: "/income/" + p.id, icon: "files" as const })),
    ].slice(0, 7);
  }
  /** What a file given to the line is good for here, before anyone has to say so. */
  const offer = (f: Uploaded): Hit | undefined =>
    /\.(xlsx|xls|ods|csv|tsv|vcf)$/i.test(f.name) ? { href: `/bring?file=${f.id}`, title: t("Als Liste übernehmen", "Import it as a list"), sub: t("Kunden, Preise oder offene Rechnungen. Du siehst vorher, was daraus wird.", "Customers, prices or open invoices. You see first what becomes of it."), icon: "team" }
    : /\.(pdf|xml)$/i.test(f.name) || f.mime.startsWith("image/") ? { href: `/expenses?file=${f.id}`, title: t("Als Beleg abgeben", "Hand it in as a bill"), sub: t("Ich lese ihn, prüfe ihn und lege ihn zum richtigen Monat", "I read it, check it and file it under the right month"), icon: "clip" }
    : undefined;
</script>

<Start>
  {#snippet children(me)}
    <Frame title={name} {areas} {tabs} {on} {me} {mood} {ideas} {find} {offer}>
      <Pages {me} {now} {open} />
    </Frame>
  {/snippet}
</Start>

<style>
  /* A field for a day is wider by itself than half a phone. */
  :global(.field > input) {
    min-width: 0;
  }
</style>
