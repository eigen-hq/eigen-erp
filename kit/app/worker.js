// Keeps the page on the device, so that it opens without a network. install.go
// writes KIT above this: the page, the files it needs and the release they are.
// Only the page and its built files are kept. What /api, /auth and every other
// address answer passes by here untouched.
const PAGE = "page-" + KIT.release,
  GIVEN = "given";

addEventListener("install", (e) =>
  e.waitUntil(
    caches
      .open(PAGE)
      .then((c) => c.addAll(KIT.files))
      .then(() => skipWaiting()),
  ),
);

addEventListener("activate", (e) =>
  e.waitUntil(
    (async () => {
      for (const name of await caches.keys()) if (name.startsWith("page-") && name !== PAGE) await caches.delete(name);
      await clients.claim();
      // Pages of the release before change over when the person goes on (release.svelte.ts).
      for (const c of await clients.matchAll()) c.postMessage({ release: KIT.release });
    })(),
  ),
);

addEventListener("fetch", (e) => {
  const r = e.request,
    url = new URL(r.url);
  if (url.origin !== location.origin) return;
  if (r.method === "POST" && url.pathname === "/share") return e.respondWith(given(r));
  if (r.method !== "GET") return;
  if (url.pathname.startsWith("/assets/")) e.respondWith(file(e));
  else if (r.mode === "navigate" && !/^\/(api|auth|mcp|scim|knowledge)\/|\.\w+$/.test(url.pathname)) e.respondWith(page(r));
});

/** The page from the server, which also decides who has to sign in. The kept one where no server answers. */
async function page(r) {
  // Marked, so that the page knows it stands here without the server (me.svelte.ts).
  const kept = () => new Response(KIT.page.replace("<head>", '<head><meta name="kept" />'), { headers: { "Content-Type": "text/html; charset=utf-8", "Content-Security-Policy": KIT.csp } });
  try {
    const res = await Promise.race([fetch(r), new Promise((done) => setTimeout(done, 5000))]);
    return !res || (res.status >= 502 && res.status <= 504) ? kept() : res;
  } catch {
    return kept();
  }
}

/** A built file never changes under its name. */
async function file(e) {
  const c = await caches.open(PAGE),
    kept = await c.match(e.request, { ignoreVary: true });
  if (kept) return kept;
  const res = await fetch(e.request);
  if (res.ok) e.waitUntil(c.put(e.request, res.clone()));
  return res;
}

/** What was shared from the phone waits here until the page has it (given.ts). */
async function given(r) {
  const form = await r.formData();
  await caches.delete(GIVEN);
  const c = await caches.open(GIVEN);
  const words = [...new Set(["title", "text", "url"].map((k) => String(form.get(k) ?? "").trim()))].filter(Boolean).join("\n");
  if (words) await c.put("/given/words", new Response(words));
  for (const [i, f] of form.getAll("files").entries()) if (f instanceof File) await c.put("/given/" + i, new Response(f, { headers: { "Content-Type": f.type || "application/octet-stream", "X-Name": encodeURIComponent(f.name) } }));
  return Response.redirect("/?given", 303);
}
