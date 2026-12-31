// The website's demo: the app and its server, both in this tab (@kipit-labs/kipitidy/demo-page). Reloading starts it over.
import { accountsNamespace } from "@kipit-labs/accounts";
import { startDemo, takeLanguage } from "@kipit-labs/kipitidy/demo-page";

import i18n, { isLanguage, languages, setLanguage } from "@/i18n";

import { seed } from "./seed";

/** Sends a file's part as its bytes: WebKit gives a service worker the whole file instead. */
function sendBytes() {
  const send = window.fetch;
  window.fetch = async (input, init) => send(input, init?.body instanceof Blob ? { ...init, body: await init.body.arrayBuffer() } : init);
}

const lang = takeLanguage();
if (isLanguage(lang)) setLanguage(lang);

await startDemo({
  worker: () => new Worker(new URL("./server.ts", import.meta.url), { type: "module" }),
  base: import.meta.env.BASE_URL,
  texts: {
    starting: i18n.t("demo.starting"),
    unsupported: i18n.t("demo.unsupported"),
    stuck: i18n.t("demo.stuck"),
    failed: (error) => i18n.t("demo.failed", { error }),
  },
  prepare: async (server, progress) => {
    for (const l of languages) i18n.addResourceBundle(l, accountsNamespace, { passkeys: { unavailable: i18n.getResource(l, "translation", "demo.noPasskey") } }, true, true);
    sendBytes();
    localStorage.removeItem("kipitshare.uploads"); // another visit's: gone with it
    // The demo's own words, where the app's would be wrong.
    for (const l of languages) i18n.addResourceBundle(l, "translation", i18n.getResource(l, "translation", "demo.words"), true, true);
    progress(0.5);
    await seed(server.order);
  },
  open: () => import("../main"),
});
