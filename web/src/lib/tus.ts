import { ApiError, apiError } from "./api";

// Our own tus 1.0 client (core, creation): the server is ours too, so this is all it needs (docs/design.md, Library).
const version = "1.0.0";
const octets = "application/offset+octet-stream";

const wait = (ms: number, signal: AbortSignal) =>
  new Promise<void>((resolve, reject) => {
    const t = setTimeout(resolve, ms);
    signal.addEventListener("abort", () => (clearTimeout(t), reject(signal.reason)), { once: true });
  });

async function tus(url: string, method: string, headers: Record<string, string>, init: RequestInit = {}): Promise<Response> {
  const res = await fetch(url, { ...init, method, credentials: "same-origin", headers: { "Tus-Resumable": version, ...headers } });
  if (!res.ok) throw await apiError(res);
  return res;
}

/** Starts the upload of file; its URL, to send it to. */
export async function create(file: File): Promise<string> {
  const name = btoa(String.fromCharCode(...new TextEncoder().encode(file.name)));
  const res = await tus("/api/v1/uploads", "POST", { "Upload-Length": String(file.size), "Upload-Metadata": `filename ${name}` });
  return res.headers.get("Location") ?? "";
}

/** Whether a failure may pass on its own: no answer, the server failing or busy, the upload's offset moved. */
const passing = (err: unknown) => !(err instanceof ApiError) || err.status >= 500 || err.status === 409;

export type SendOptions = {
  /** Aborting pauses the upload: send again to resume it. */
  signal: AbortSignal;
  /** The bytes the server holds, after each chunk. */
  onProgress: (sent: number) => void;
  /** Tries after a chunk fails, waiting 1, 2, 4… s before each. */
  retries?: number;
  wait?: (ms: number, signal: AbortSignal) => Promise<void>;
};

/**
 * Sends file to the upload at url from where the server stands, one PATCH of at most the server's chunk size at a
 * time. A failed chunk is retried after asking the server its offset again. Resolves with the library file's id.
 */
export async function send(url: string, file: Blob, opts: SendOptions): Promise<string> {
  const { signal, onProgress, retries = 8 } = opts;
  let offset = -1;
  let chunk = 50 << 20;
  for (let failures = 0; ; ) {
    signal.throwIfAborted();
    try {
      if (offset < 0) {
        const res = await tus(url, "HEAD", {}, { signal });
        offset = Number(res.headers.get("Upload-Offset"));
        chunk = Number(res.headers.get("Kipitshare-Chunk-Max")) || chunk;
        onProgress(offset);
      }
      const body = file.slice(offset, offset + chunk);
      const res = await tus(url, "PATCH", { "Content-Type": octets, "Upload-Offset": String(offset) }, { body, signal });
      offset = Number(res.headers.get("Upload-Offset"));
      failures = 0;
      onProgress(offset);
      const id = res.headers.get("Kipitshare-File");
      if (id) return id;
    } catch (err) {
      if (signal.aborted || !passing(err) || ++failures > retries) throw err;
      await (opts.wait ?? wait)(1000 * 2 ** (failures - 1), signal);
      offset = -1;
    }
  }
}
