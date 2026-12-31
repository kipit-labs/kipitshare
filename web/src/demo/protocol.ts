/** A request handed to the demo's server, and its answer. */
export type Ask = { method: string; url: string; headers: [string, string][]; body: ArrayBuffer };
export type Answer = { status: number; headers: [string, string][]; body: Blob };

/** What the demo's past is made of: a file copied onto the server's disk, or the server's clock set ago ms back. */
export type Order = { path: string; data: ArrayBuffer; at: number } | { ago: number };
