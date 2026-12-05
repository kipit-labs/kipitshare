import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "./api";
import { create, send } from "./tus";

/** A tus server in memory: the bytes it holds, and the requests it got. fail makes the next PATCHes throw as a
 * dropped connection would, after keeping `keep` bytes of the first. */
function server(length: number, chunkMax = 4) {
  const s = {
    got: new Uint8Array(length),
    offset: 0,
    calls: [] as string[],
    fail: 0,
    keep: 0,
    gone: false,
    meta: "",
  };
  vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
    const h = new Headers(init.headers);
    s.calls.push(`${init.method} ${init.method === "PATCH" ? h.get("Upload-Offset") : ""}`.trim());
    if (s.gone) return new Response(JSON.stringify({ code: "not_found" }), { status: 404 });
    if (init.method === "POST") {
      expect(h.get("Upload-Length")).toBe(String(length));
      s.meta = h.get("Upload-Metadata") ?? "";
      return new Response(null, { status: 201, headers: { Location: "/api/v1/uploads/U1" } });
    }
    if (init.method === "HEAD")
      return new Response(null, { status: 200, headers: { "Upload-Offset": String(s.offset), "Kipitshare-Chunk-Max": String(chunkMax) } });
    expect(url).toBe("/api/v1/uploads/U1");
    expect(h.get("Content-Type")).toBe("application/offset+octet-stream");
    if (Number(h.get("Upload-Offset")) !== s.offset) return new Response(JSON.stringify({ code: "offset_mismatch" }), { status: 409 });
    const body = new Uint8Array(await (init.body as Blob).arrayBuffer());
    expect(body.length).toBeLessThanOrEqual(chunkMax);
    if (s.fail > 0) {
      s.fail--;
      s.got.set(body.subarray(0, s.keep), s.offset);
      s.offset += s.keep;
      throw new TypeError("network error");
    }
    s.got.set(body, s.offset);
    s.offset += body.length;
    const headers: Record<string, string> = { "Upload-Offset": String(s.offset) };
    if (s.offset === length) headers["Kipitshare-File"] = "F1";
    return new Response(null, { status: 204, headers });
  });
  return s;
}

const file = (n: number) => new Blob([Uint8Array.from({ length: n }, (_, i) => i)]);
const noWait = () => Promise.resolve();

afterEach(() => vi.unstubAllGlobals());

describe("tus client", () => {
  it("creates an upload named in its metadata", async () => {
    const s = server(10);
    expect(await create(new File(["0123456789"], "résumé.txt"))).toBe("/api/v1/uploads/U1");
    expect(s.meta).toBe("filename csOpc3Vtw6kudHh0");
  });

  it("sends a file in chunks of the server's size and gives the library file", async () => {
    const s = server(10);
    const seen: number[] = [];
    const id = await send("/api/v1/uploads/U1", file(10), { signal: new AbortController().signal, onProgress: (n) => seen.push(n) });
    expect(id).toBe("F1");
    expect(s.got).toEqual(new Uint8Array(await file(10).arrayBuffer()));
    expect(s.calls).toEqual(["HEAD", "PATCH 0", "PATCH 4", "PATCH 8"]);
    expect(seen).toEqual([0, 4, 8, 10]);
  });

  it("asks the offset after a broken chunk and goes on from there", async () => {
    const s = server(10);
    s.fail = 1;
    s.keep = 3;
    const id = await send("/api/v1/uploads/U1", file(10), { signal: new AbortController().signal, onProgress: () => {}, wait: noWait });
    expect(id).toBe("F1");
    expect(s.got).toEqual(new Uint8Array(await file(10).arrayBuffer()));
    expect(s.calls).toEqual(["HEAD", "PATCH 0", "HEAD", "PATCH 3", "PATCH 7"]);
  });

  it("waits longer after each failure, and gives up after the last retry", async () => {
    const s = server(10);
    s.fail = 99;
    const waits: number[] = [];
    const wait = (ms: number) => (waits.push(ms), Promise.resolve());
    await expect(send("/api/v1/uploads/U1", file(10), { signal: new AbortController().signal, onProgress: () => {}, wait, retries: 3 })).rejects.toThrow(
      "network error",
    );
    expect(waits).toEqual([1000, 2000, 4000]);
  });

  it("stops at once on an error retrying won't fix", async () => {
    const s = server(10);
    s.gone = true;
    await expect(send("/api/v1/uploads/U1", file(10), { signal: new AbortController().signal, onProgress: () => {} })).rejects.toBeInstanceOf(
      ApiError,
    );
    expect(s.calls).toEqual(["HEAD"]);
  });

  it("pauses when aborted, and resumes from the server's offset", async () => {
    const s = server(10);
    const ctl = new AbortController();
    await expect(
      send("/api/v1/uploads/U1", file(10), {
        signal: ctl.signal,
        onProgress: (n) => n >= 4 && ctl.abort(),
      }),
    ).rejects.toThrow();
    expect(s.offset).toBe(4);
    expect(await send("/api/v1/uploads/U1", file(10), { signal: new AbortController().signal, onProgress: () => {} })).toBe("F1");
    expect(s.calls).toEqual(["HEAD", "PATCH 0", "HEAD", "PATCH 4", "PATCH 8"]);
  });
});
