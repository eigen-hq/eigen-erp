// How every search here compares: each word has to stand somewhere in what is
// shown, however it is written, and a sum is found by how it begins. The server
// finds by the same rule (internal/books/find.go), and both are held to
// internal/books/testdata/finds.json.
const two: Record<string, string> = { ä: "ae", ö: "oe", ü: "ue", ß: "ss", ø: "o", ł: "l", ı: "i", æ: "ae", œ: "oe" };
const one: Record<string, string> = { ä: "a", ö: "o", ü: "u" };
const fold = (s: string) =>
  s
    .toLowerCase()
    .normalize("NFC")
    .replace(/[äöüßøłıæœ]/g, (c) => two[c]!)
    .normalize("NFD")
    .replace(/[^\p{L}\p{Nd}]/gu, "");
const words = (s: string) => s.split(/[\s;]+/).map(fold).filter(Boolean);

/** Whether a search finds something with this sum, in euros, and these texts. */
export function finds(search: string, sum: number, ...texts: (string | undefined)[]): boolean {
  const wanted = words(search);
  if (!wanted.length) return true;
  const all = texts.flatMap((t) => (t ? [...words(t), ...words(t.toLowerCase().replace(/[äöü]/g, (c) => one[c]!))] : [])).join("\n");
  const digits = sum ? fold(Math.abs(sum).toFixed(2)) : "";
  return wanted.every((w) => all.includes(w) || digits.startsWith(w));
}
