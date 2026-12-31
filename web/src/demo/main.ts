// The website's demo: the app and its server, both in this tab. Reloading starts it over.
import { accountsNamespace } from "@kipit-labs/accounts";

import i18n, { isLanguage, languages, setLanguage } from "@/i18n";

import type { Ask, Order } from "./protocol";
import { seed } from "./seed";

const base = import.meta.env.BASE_URL;

/** Waits for the service worker to take this page's requests. */
async function control() {
  await navigator.serviceWorker.register(`${base}demo-sw.js`, { scope: base });
  if (navigator.serviceWorker.controller) return;
  const taken = new Promise((resolve) => navigator.serviceWorker.addEventListener("controllerchange", resolve, { once: true }));
  await navigator.serviceWorker.ready;
  // A page reloaded past its cache is never taken: reloaded once more, it is.
  await Promise.race([taken, new Promise((resolve) => setTimeout(resolve, 1000))]);
  if (!navigator.serviceWorker.controller) {
    location.reload();
    await new Promise(() => {});
  }
}

/** Sends a file's part as its bytes: WebKit gives a service worker the whole file instead. */
function sendBytes() {
  const send = window.fetch;
  window.fetch = async (input, init) => send(input, init?.body instanceof Blob ? { ...init, body: await init.body.arrayBuffer() } : init);
}

async function start() {
  if (!("serviceWorker" in navigator)) throw new Error(i18n.t("demo.unsupported"));
  const server = new Worker(new URL("./server.ts", import.meta.url), { type: "module" });
  const ready = new Promise<void>((resolve, reject) => {
    server.onmessage = ({ data }: MessageEvent<number | string>) => {
      if (typeof data === "number") bar.value = data * 0.85; // the rest is for starting it and its data
      else if (data === "ready") resolve();
      else reject(new Error(data));
    };
    server.onerror = (e) => reject(new Error(e.message));
  });
  await ready;
  // Only now: a page left while it registers its service worker can leave WebKit installing it until the browser is quit.
  await Promise.race([control(), new Promise((_, reject) => setTimeout(() => reject(new Error(i18n.t("demo.stuck"))), 10_000))]);
  navigator.serviceWorker.addEventListener("message", (e: MessageEvent<Ask>) => server.postMessage(e.data, [e.ports[0], e.data.body]));
  navigator.serviceWorker.startMessages();
  // No passkeys: one would stay on the visitor's device once its account is gone.
  Reflect.deleteProperty(window, "PublicKeyCredential");
  for (const l of languages) i18n.addResourceBundle(l, accountsNamespace, { passkeys: { unavailable: i18n.getResource(l, "translation", "demo.noPasskey") } }, true, true);
  sendBytes();
  localStorage.removeItem("kipitshare.uploads"); // another visit's: gone with it
  // The demo's own words, where the app's would be wrong.
  for (const l of languages) i18n.addResourceBundle(l, "translation", i18n.getResource(l, "translation", "demo.words"), true, true);
  bar.value = 0.92;
  await seed((order: Order) => {
    const { port1, port2 } = new MessageChannel();
    const done = new Promise((resolve, reject) => (port1.onmessage = (e) => (e.data === null ? reject(new Error("the made-up files")) : resolve(e.data))));
    server.postMessage(order, [port2]);
    return done;
  });
}

// The website's page says its language.
const lang = new URLSearchParams(location.search).get("lang");
if (isLanguage(lang)) {
  setLanguage(lang);
  history.replaceState(null, "", location.pathname);
}

// start.html's, which the app takes the place of.
const status = document.querySelector<HTMLElement>(".start p")!;
const bar = document.querySelector<HTMLProgressElement>(".start progress")!;
status.textContent = i18n.t("demo.starting");
bar.setAttribute("aria-label", i18n.t("demo.starting"));
try {
  await start();
  bar.value = 1;
  await import("../main");
} catch (err) {
  console.error(err);
  bar.remove();
  status.textContent = i18n.t("demo.failed", { error: err instanceof Error ? err.message : String(err) });
}
