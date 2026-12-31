// The demo's service worker: kipitidy's, which also hands a share's page's requests to the open demo that has the share.
import { answerResponse, askClient, demoClients, serveDemo } from "@kipit-labs/kipitidy/demo-proxy";

/** The download page's folder, and what it asks of a share there. */
const links = (base: string) => `${base}d/`;
const ofShare = /^[^/]+\/(info|unlock|file|files\/\d+)$/;

serveDemo({
  page: (url, base) => (url.pathname.startsWith(links(base)) ? links(base) : base),
  own: (request, url, base) =>
    url.pathname.startsWith(links(base)) && ofShare.test(url.pathname.slice(links(base).length)) ? askAll(request, url, base) : undefined,
});

/** Asks every open demo, each with a server of its own, and answers as the one that has the share. */
async function askAll(request: Request, url: URL, base: string): Promise<Response> {
  const body = await request.arrayBuffer();
  const demos = (await demoClients()).filter((c) => !new URL(c.url).pathname.startsWith(links(base)));
  const found = demos.map(async (c) => {
    const answer = await askClient(c, request, url.origin + url.pathname.slice(base.length - 1), body.slice(0));
    if (!answer || answer.status === 404) throw new Error("not here");
    return answerResponse(answer);
  });
  const none = () => new Response(null, { status: 404 });
  // A tab the browser put to sleep never answers: the page isn't left waiting for it.
  const late = url.pathname.endsWith("/info") ? [new Promise<Response>((resolve) => setTimeout(() => resolve(none()), 10_000))] : [];
  return Promise.race([Promise.any(found).catch(none), ...late]);
}
