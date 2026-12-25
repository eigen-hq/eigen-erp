<script lang="ts">
  // The office: where things stand, what came in, what went out.
  import { at, data, go, t, type Hit, type Proposal } from "@cell/app";
  import Empty from "@cell/app/Empty.svelte";
  import Frame from "@cell/app/Frame.svelte";
  import Start from "@cell/app/Start.svelte";
  import { name } from "./brand.ts";
  import "./cards/index.ts";
  import { api, called, eur, idOf, monthOf } from "./lib.ts";
  import Account from "./pages/Account.svelte";
  import Ahead from "./pages/Ahead.svelte";
  import Bring from "./pages/Bring.svelte";
  import Document from "./pages/Document.svelte";
  import Expense from "./pages/Expense.svelte";
  import Expenses from "./pages/Expenses.svelte";
  import Income from "./pages/Income.svelte";
  import Month from "./pages/Month.svelte";
  import Months from "./pages/Months.svelte";
  import Partner from "./pages/Partner.svelte";
  import People from "./pages/People.svelte";
  import Project from "./pages/Project.svelte";
  import Projects from "./pages/Projects.svelte";
  import Regular from "./pages/Regular.svelte";
  import Settings from "./pages/Settings.svelte";
  import Today from "./pages/Today.svelte";
  import Year from "./pages/Year.svelte";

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
    { href: "/suppliers", label: t("Lieferanten", "Suppliers") },
  ];
  const tabs = $derived(income.some((x) => x.href === at.path) ? income : expenses.some((x) => x.href === at.path) ? expenses : []);
  const under: Record<string, string[]> = { "/income": ["/income", "/regular", "/customers"], "/expenses": ["/expenses", "/suppliers"], "/months": ["/months", "/years"] };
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
  ]);

  async function find(q: string): Promise<Hit[]> {
    const [people, papers, projects] = await Promise.all([api.listPartners({ text: q, limit: 4 }), api.listDocuments({ text: q }), api.listProjects({ text: q })]);
    return [
      ...people.partners.map((p) => ({ title: p.name, sub: p.city, href: "/people/" + p.id, company: true })),
      ...projects.projects.slice(0, 2).map((p) => ({ title: p.name, sub: t("Projekt", "Project"), href: "/projects/" + p.id, icon: "todo" as const })),
      ...papers.papers.slice(0, 4).map((p) => ({ title: `${called(p)}, ${p.name}`, sub: [p.title, eur(p.gross)].filter(Boolean).join(", "), href: "/income/" + p.id, icon: "files" as const })),
    ].slice(0, 7);
  }
  const month = $derived(/^\/months\/(\d{4}-\d{2})$/.exec(at.path)?.[1]);
  const ahead = $derived(/^\/months\/(\d{4})-advance$/.exec(at.path)?.[1]);
  const year = $derived(Number(/^\/years\/(\d{4})$/.exec(at.path)?.[1] ?? 0));
</script>

<svelte:head><title>{name}</title></svelte:head>

<Start>
  {#snippet children(me)}
    <Frame title={name} {areas} {tabs} {on} {me} {mood} {ideas} {find}>
      {#if at.path === "/"}<Today {me} {now} {open} />
      {:else if at.path === "/income"}<Income />
      {:else if idOf("/income")}{#key at.path}<Document id={idOf("/income")} />{/key}
      {:else if at.path === "/regular"}<Regular />
      {:else if at.path === "/customers"}<People kind="customer" />
      {:else if at.path === "/suppliers"}<People kind="supplier" />
      {:else if idOf("/people")}{#key at.path}<Partner id={idOf("/people")} />{/key}
      {:else if at.path === "/expenses"}<Expenses />
      {:else if idOf("/expenses")}{#key at.path}<Expense id={idOf("/expenses")} />{/key}
      {:else if at.path === "/projects"}<Projects />
      {:else if idOf("/projects")}{#key at.path}<Project id={idOf("/projects")} />{/key}
      {:else if at.path === "/account"}<Account />
      {:else if at.path === "/months"}<Months />
      {:else if month}{#key month}<Month {month} />{/key}
      {:else if ahead}{#key ahead}<Ahead year={+ahead} />{/key}
      {:else if year}{#key year}<Year {year} />{/key}
      {:else if at.path === "/bring"}<Bring />
      {:else if at.path.startsWith("/settings")}<Settings />
      {:else}<div class="page"><Empty mood="ask" title={t("Hier ist nichts.", "There is nothing here.")} text={t("Vielleicht ist die Adresse veraltet.", "Maybe the address is out of date.")}><button class="b p" onclick={() => go("/")}>{t("Zur Startseite", "To the start")}</button></Empty></div>{/if}
    </Frame>
  {/snippet}
</Start>

<style>
  /* A field for a day is wider by itself than half a phone. */
  :global(.field > input) {
    min-width: 0;
  }
  /* A round button is as wide as it is high, the large one too. */
  :global(.b.l.round) {
    width: var(--h-l);
  }
  @media (max-width: 720px) {
    :global(.b.l.round) {
      width: 44px;
    }
  }
</style>
