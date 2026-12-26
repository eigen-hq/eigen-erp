// The pages of the books, and how one gets around in them: the same for who keeps them and for who looks.
import { at, lazy, t, type Hit } from "@cell/app";
import { api, iconOf, pageOf } from "./lib.ts";

const People = lazy(() => import("./pages/People.svelte"));
export const books = {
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
};

export const areas = [
  { href: "/income", label: t("Einnahmen", "Income"), icon: "files" as const },
  { href: "/expenses", label: t("Ausgaben", "Expenses"), icon: "clip" as const },
  { href: "/projects", label: t("Projekte", "Projects"), icon: "todo" as const },
  { href: "/account", label: t("Konto", "Account"), icon: "card" as const },
  { href: "/months", label: t("Monate", "Months"), icon: "calendar" as const },
];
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
export const tabs = () => [income, expenses].find((l) => l.some((x) => x.href === at.path)) ?? [];
const under: Record<string, string[]> = { "/income": ["/income", "/regular", "/customers"], "/expenses": ["/expenses", "/running", "/suppliers"], "/months": ["/months", "/years"] };
export const on = (a: { href: string }) => (a.href === "/" ? at.path === "/" : (under[a.href] ?? [a.href]).some((p) => at.path === p || at.path.startsWith(p + "/")));

export async function find(q: string): Promise<Hit[]> {
  return (await api.search({ text: q, limit: 6 })).found.map((h) => {
    const kind = h.ref.split("/")[0]!;
    return { href: pageOf(h.ref)!, title: h.title, sub: h.text, ...(kind === "partner" ? { company: true } : { icon: iconOf[kind] }) };
  });
}
