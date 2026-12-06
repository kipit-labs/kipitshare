import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";
import type { UploadState } from "@kipit-labs/kipitidy/upload-row";

import { api, ApiError, type PendingUpload } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { create, send } from "@/lib/tus";

/** One file going up. Without file, an upload a reload or another device left: picking the same file goes on. */
export type Row = {
  key: string;
  name: string;
  size: number;
  sent: number;
  state: UploadState;
  url?: string;
  file?: File;
  error?: string;
};

// The uploads this browser started, file → upload URL, so a reload picks them up from the same file.
const storeKey = "kipitshare.uploads";
const fileKey = (f: File) => `${f.name}:${f.size}:${f.lastModified}`;
const url = (id: string) => `/api/v1/uploads/${id}`;

function stored(): Record<string, string> {
  try {
    return JSON.parse(localStorage.getItem(storeKey) ?? "{}");
  } catch {
    return {};
  }
}

function store(key: string, url?: string) {
  const all = stored();
  if (url) all[key] = url;
  else delete all[key];
  try {
    localStorage.setItem(storeKey, JSON.stringify(all));
  } catch {
    // Storage blocked: resuming goes by name and size alone.
  }
}

/** The page's uploads: the ones under way here, and the server's unfinished ones of this user. */
export function useUploads() {
  const qc = useQueryClient();
  const [rows, setRows] = useState<Row[]>([]);
  // The server's unfinished uploads this page has no row for yet: a reload or another device left them.
  const pending = useQuery({ queryKey: ["uploads"], queryFn: api.uploads }).data ?? [];
  const all = [
    ...rows,
    ...pending
      .map((u): Row => ({ key: url(u.id), url: url(u.id), name: u.name, size: u.length, sent: u.offset, state: "paused" }))
      .filter((p) => !rows.some((r) => r.url === p.url)),
  ];
  const live = useRef(all);
  useEffect(() => {
    live.current = all;
  });
  const ctls = useRef(new Map<string, AbortController>());

  const update = useCallback((key: string, change: Partial<Row>) => {
    setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...change } : r)));
  }, []);

  const start = useCallback(
    async (key: string) => {
      const row = live.current.find((r) => r.key === key);
      if (!row?.file) return;
      const ctl = new AbortController();
      ctls.current.set(key, ctl);
      update(key, { state: "uploading", error: undefined });
      try {
        let url = row.url;
        if (!url) {
          url = await create(row.file);
          store(fileKey(row.file), url);
          update(key, { url });
        }
        await send(url, row.file, { signal: ctl.signal, onProgress: (sent) => update(key, { sent }) });
        store(fileKey(row.file));
        update(key, { state: "done", sent: row.size });
        for (const queryKey of [["files"], ["uploads"], ["status"]]) void qc.invalidateQueries({ queryKey });
      } catch (err) {
        if (ctl.signal.aborted) return update(key, { state: "paused" });
        // The upload is gone (ended, or swept after a day idle): a retry starts it again.
        const gone = err instanceof ApiError && err.status === 404;
        if (gone) store(fileKey(row.file));
        update(key, { state: "failed", error: errorMessage(err), ...(gone && { url: undefined, sent: 0 }) });
      } finally {
        ctls.current.delete(key);
      }
    },
    [qc, update],
  );

  /** Uploads files: each goes on from where an upload of the same file stopped, or starts. */
  const pick = useCallback(
    (files: File[]) => {
      for (const file of files) {
        const url = stored()[fileKey(file)];
        const known =
          live.current.find((r) => url && r.url === url) ??
          live.current.find((r) => !r.file && r.name === file.name && r.size === file.size);
        if (known?.state === "uploading") continue;
        if (known) {
          const row = { ...known, file };
          setRows((rs) => (rs.some((r) => r.key === row.key) ? rs.map((r) => (r.key === row.key ? row : r)) : [...rs, row]));
          live.current = live.current.map((r) => (r.key === row.key ? row : r));
          void start(known.key);
          continue;
        }
        const row: Row = { key: crypto.randomUUID(), name: file.name, size: file.size, sent: 0, state: "uploading", file, url };
        setRows((rs) => [...rs, row]);
        live.current = [...live.current, row];
        void start(row.key);
      }
    },
    [start],
  );

  const pause = useCallback((key: string) => ctls.current.get(key)?.abort(), []);

  /** Stops an upload and drops what arrived of it; a finished one is only hidden. */
  const cancel = useCallback(
    (key: string) => {
      const row = live.current.find((r) => r.key === key);
      ctls.current.get(key)?.abort();
      setRows((rs) => rs.filter((r) => r.key !== key));
      if (!row || row.state === "done") return;
      if (row.file) store(fileKey(row.file));
      if (!row.url) return;
      qc.setQueryData<PendingUpload[]>(["uploads"], (us) => us?.filter((u) => url(u.id) !== row.url));
      // shortcut: a failed DELETE leaves the upload to the sweep of uploads idle for a day.
      api.cancelUpload(row.url.slice(url("").length)).catch(() => {});
    },
    [qc],
  );

  return { rows: all, pick, start, pause, cancel };
}
