// What somebody hands in: bills, receipts, statements, all on one pile. The rest goes by itself, and one
// sentence says what became of it.
import { go, t, tell } from "@cell/app";
import { api, plural } from "./lib.ts";

/** What it can read: papers, photos, e-invoices, statements. */
export const readable = "application/pdf,image/*,.xml,.csv,.txt,.sta,.mt940,.zip";

export async function handIn(files: number[], project?: number) {
  const got = await api.takeIn({ files, project });
  if (!got) return; // no network: it waits on the device, and they were told
  const took = got.files;
  const bills = took.filter((x) => x.kind === "expense"), twins = took.filter((x) => x.kind === "twin"), entries = took.filter((x) => x.kind === "statement");
  const says = [
    bills.length && t(bills.length === 1 ? "Der Beleg ist da, ich lese ihn." : `${bills.length} Belege sind da, ich lese sie.`, bills.length === 1 ? "Got the bill, I am reading it." : `Got ${bills.length} bills, I am reading them.`),
    entries.length && t(`${plural(entries.reduce((s, x) => s + (x.new ?? 0), 0), ["neue Bewegung", "neue Bewegungen"], ["new movement", "new movements"])} auf dem Konto.`, `${plural(entries.reduce((s, x) => s + (x.new ?? 0), 0), ["", ""], ["new movement", "new movements"])} on the account.`),
    twins.length && t(took.length === 1 ? "Diesen Beleg habe ich schon." : twins.length === 1 ? "Einen davon hatte ich schon." : `${twins.length} davon hatte ich schon.`, took.length === 1 ? "I have this bill already." : twins.length === 1 ? "I had one of them already." : `I had ${twins.length} of them already.`),
  ].filter(Boolean);
  const one = took.length === 1 ? took[0]!.expense : undefined;
  tell(says.join(" "), one ? { button: { label: t("Ansehen", "See it"), press: () => void go("/expenses/" + one) } } : {});
}
