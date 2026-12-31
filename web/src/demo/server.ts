// The demo's server: kipitshare's own, built for WebAssembly (make demo), in a worker so the page stays smooth.
import { memoryFiles } from "./files";
import wasm from "./gen/server.bin?url";
import runtime from "./gen/wasm_exec.js?url";
import type { Answer, Ask, Order } from "./protocol";

type Handle = (method: string, url: string, headers: [string, string][], body: Uint8Array) => Promise<Answer>;
type Server = { handle: Handle; moveTo: (ago: number) => Promise<void> };
type Go = { env: Record<string, string>; importObject: WebAssembly.Imports; run(i: WebAssembly.Instance): Promise<void> };

const scope = self as unknown as { fs: unknown; Go: new () => Go; kipitReady: (handle: Handle, moveTo: Server["moveTo"]) => void };

/** What the library may weigh: the made-up files and about 100 MB of the visitor's. */
const files = memoryFiles(130e6);

async function start(): Promise<Server> {
  scope.fs = files; // before the runtime, which has one that only fails
  await import(/* @vite-ignore */ new URL(runtime, location.origin).href);
  const go = new scope.Go();
  go.env = {
    KIPITSHARE_APP_URL: location.origin + import.meta.env.BASE_URL, // the links it gives open the demo
    KIPITSHARE_DATA_DIR: "/data",
    KIPITSHARE_SETUP_TOKEN: "demo",
    KIPITSHARE_CHUNK_MAX: String(8 << 20), // each is copied from the page to the worker, then to the server
    KIPITSHARE_REAL_IP_HEADER: "X-Real-IP", // the made-up recipients' addresses (seed.ts)
    KIPITSHARE_TRUSTED_PROXIES: "192.0.2.1", // where httptest's requests come from
    KIPITSHARE_ADMIN_MFA: "false", // the admin pages without a second factor to set up
  };
  // Gzipped by the build: GitHub Pages wouldn't.
  const res = await fetch(wasm);
  if (!res.ok || !res.body) throw new Error(`server.bin: ${res.status}`);
  const size = Number(res.headers.get("Content-Length"));
  let read = 0;
  const counted = new TransformStream<Uint8Array<ArrayBuffer>, Uint8Array<ArrayBuffer>>({
    transform(part, to) {
      read += part.length;
      if (size) self.postMessage(Math.min(read / size, 1));
      to.enqueue(part);
    },
  });
  const code = new Response(res.body.pipeThrough(counted).pipeThrough(new DecompressionStream("gzip")), { headers: { "Content-Type": "application/wasm" } });
  const { instance } = await WebAssembly.instantiateStreaming(code, go.importObject);
  return new Promise((resolve, reject) => {
    scope.kipitReady = (handle, moveTo) => resolve({ handle, moveTo });
    go.run(instance).then(() => reject(new Error("the server stopped")), reject);
  });
}

const started = start();
started.then(
  () => self.postMessage("ready"),
  (err: unknown) => self.postMessage(String(err)),
);

self.onmessage = async ({ data, ports: [port] }: MessageEvent<Ask | Order>) => {
  try {
    const server = await started;
    if ("path" in data) port.postMessage(files.put(data.path, new Uint8Array(data.data), data.at));
    else if ("ago" in data) port.postMessage(await server.moveTo(data.ago));
    else port.postMessage(await server.handle(data.method, data.url, data.headers, new Uint8Array(data.body)));
  } catch (err) {
    console.error(err);
    port.postMessage(null);
  }
};
