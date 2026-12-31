/** What the demo's past is made of: a file copied onto the server's disk, or the server's clock set ago ms back. */
export type Order = { path: string; data: ArrayBuffer; at: number } | { ago: number };
