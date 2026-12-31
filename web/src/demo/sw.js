// The demo's service worker: hands each page's requests to /api to the server that page runs (src/demo/main.ts), images
// and downloads included, and a share's page's to the open demo that has the share; and finds under the demo's folder
// the files the app asks for at the root.

const base = new URL("./", self.location.href).pathname;
/** The download page's folder, and what it asks of a share there. */
const links = `${base}d/`;
const ofShare = /^[^/]+\/(info|unlock|file|files\/\d+)$/;

self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));

self.addEventListener("fetch", (e) => {
  const url = new URL(e.request.url);
  if (url.origin !== self.location.origin) return;
  if (e.request.mode === "navigate") {
    // GitHub Pages has no page at the app's addresses, nor at the links': a reload gets the app.
    if (url.pathname.startsWith(base)) e.respondWith(fetch(url.pathname.startsWith(links) ? links : base));
  } else if (url.pathname.startsWith("/api/")) e.respondWith(ask(e));
  else if (url.pathname.startsWith(links) && ofShare.test(url.pathname.slice(links.length))) e.respondWith(askAll(e.request, url));
  else if (!url.pathname.startsWith(base)) e.respondWith(fetch(base + url.pathname.slice(1)));
});

async function ask({ request, clientId }) {
  const client = await self.clients.get(clientId);
  if (!client) return Response.error();
  return response(await send(client, request, request.url, await request.arrayBuffer()));
}

/** Asks every open demo, each with a server of its own, and answers as the one that has the share. */
async function askAll(request, url) {
  const body = await request.arrayBuffer();
  const demos = (await self.clients.matchAll({ type: "window" })).filter((c) => !new URL(c.url).pathname.startsWith(links));
  const found = demos.map(async (c) => {
    const answer = await send(c, request, url.origin + url.pathname.slice(base.length - 1), body.slice(0));
    if (!answer || answer.status === 404) throw new Error("not here");
    return answer;
  });
  const none = { status: 404, headers: [], body: null };
  // A tab the browser put to sleep never answers: the page isn't left waiting for it.
  const late = url.pathname.endsWith("/info") ? [new Promise((resolve) => setTimeout(resolve, 10_000, none))] : [];
  return response(await Promise.race([Promise.any(found).catch(() => none), ...late]));
}

/** A client's answer to request, null when its server failed. */
function send(client, request, url, body) {
  const { port1, port2 } = new MessageChannel();
  const answered = new Promise((resolve) => (port1.onmessage = (m) => resolve(m.data)));
  client.postMessage({ method: request.method, url, headers: [...request.headers], body }, [port2, body]);
  return answered;
}

function response(answer) {
  if (!answer) return Response.error();
  const empty = [204, 304].includes(answer.status);
  return new Response(empty ? null : answer.body, { status: answer.status, headers: answer.headers });
}
