// The demo's server: kipitshare's own, built for WebAssembly (make demo), in a worker so the page stays smooth.
import { memoryFiles } from "@kipit-labs/kipitidy/demo-files";
import { answerPage, compile, startServer } from "@kipit-labs/kipitidy/demo-worker";

import program from "./gen/server.bin?url";
import runtime from "./gen/wasm_exec.js?url";
import type { Order } from "./protocol";

/** What the library may weigh: the made-up files and about 100 MB of the visitor's. */
const files = memoryFiles(130e6);
const env = {
  KIPITSHARE_APP_URL: location.origin + import.meta.env.BASE_URL, // the links it gives open the demo
  KIPITSHARE_DATA_DIR: "/data",
  KIPITSHARE_SETUP_TOKEN: "demo",
  KIPITSHARE_CHUNK_MAX: String(8 << 20), // each is copied from the page to the worker, then to the server
  KIPITSHARE_REAL_IP_HEADER: "X-Real-IP", // the made-up recipients' addresses (seed.ts)
  KIPITSHARE_TRUSTED_PROXIES: "192.0.2.1", // where httptest's requests come from
  KIPITSHARE_ADMIN_MFA: "false", // the admin pages without a second factor to set up
};
const started = startServer<[moveTo: (ago: number) => Promise<void>]>({ program: compile(program), runtime, env, files });
answerPage(
  started.then(([handle]) => handle),
  async (order: Order) => {
    if ("path" in order) return files.put(order.path, new Uint8Array(order.data), order.at);
    const [, moveTo] = await started;
    return moveTo(order.ago);
  },
);
