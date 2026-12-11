import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Share2, Trash2, Upload } from "lucide-react";
import { useRef } from "react";
import { useTranslation } from "react-i18next";
import { Badge } from "@kipit-labs/kipitidy/badge";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { FileDropOverlay, FilePicker, formatBytes } from "@kipit-labs/kipitidy/file-picker";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kipit-labs/kipitidy/table";
import { UploadRow } from "@kipit-labs/kipitidy/upload-row";

import { api, type LibraryFile } from "@/lib/api";
import { errorMessage } from "@/lib/errors";

import { NewShareDialog } from "../shares/NewShare";

import { useUploads, type Row } from "./uploads";

/** A path's file name and its folder, "" at the library's root. */
const split = (path: string) => {
  const i = path.lastIndexOf("/");
  return { name: path.slice(i + 1), folder: path.slice(0, i + 1) };
};

/** The library: its files as a table on desktops and cards on phones, the uploads under way above them. Files dropped
 * anywhere on the page are uploaded. */
export function LibraryPage() {
  const { t, i18n } = useTranslation();
  const bytes = (n: number) => formatBytes(n, i18n.language);
  const files = useQuery({ queryKey: ["files"], queryFn: api.files, refetchInterval: 5_000 });
  const uploads = useUploads();
  const input = useRef<HTMLInputElement>(null);
  const pickFile = () => input.current?.click();

  const list = files.data ?? [];
  const missing = list.filter((f) => f.missingAt).length;
  const summary = files.data
    ? [
        t("library.summary", { count: list.length, size: bytes(list.reduce((n, f) => n + f.size, 0)) }),
        ...(missing ? [t("library.missingCount", { count: missing })] : []),
      ].join(" · ")
    : t("library.description");

  return (
    <FileDropOverlay page onFiles={uploads.pick} title={t("library.dropTitle")}>
      <div className="space-y-6">
        <PageHeader
          title={t("library.title")}
          description={summary}
          actions={
            <Button onClick={pickFile}>
              <Upload />
              {t("library.upload")}
            </Button>
          }
        />
        <input
          ref={input}
          type="file"
          multiple
          hidden
          aria-label={t("library.upload")}
          onChange={(e) => {
            uploads.pick([...(e.target.files ?? [])]);
            e.target.value = "";
          }}
        />
        {uploads.rows.length > 0 && (
          <section aria-labelledby="uploading" className="space-y-2">
            <h2 id="uploading" className="font-heading text-sm font-semibold">
              {t("library.uploading")}
            </h2>
            {uploads.rows.map((r) => (
              <Uploading key={r.key} row={r} uploads={uploads} pickFile={pickFile} bytes={bytes} />
            ))}
          </section>
        )}
        {files.isPending ? (
          <Loading />
        ) : files.isError ? (
          <div className="space-y-2">
            <p>{errorMessage(files.error)}</p>
            <Button variant="outline" onClick={() => files.refetch()}>
              {t("common.retry")}
            </Button>
          </div>
        ) : list.length === 0 ? (
          <FilePicker
            variant="zone"
            multiple
            onFiles={uploads.pick}
            title={t("library.empty")}
            overTitle={t("library.dropTitle")}
            hint={t("library.emptyDescription")}
            buttonLabel={t("library.choose")}
          />
        ) : (
          <Files list={list} bytes={bytes} />
        )}
        <p className="text-sm text-muted-foreground">{t("library.dropHint")}</p>
      </div>
    </FileDropOverlay>
  );
}

function Uploading({
  row: r,
  uploads,
  pickFile,
  bytes,
}: {
  row: Row;
  uploads: ReturnType<typeof useUploads>;
  pickFile: () => void;
  bytes: (n: number) => string;
}) {
  const { t } = useTranslation();
  const at = { sent: bytes(r.sent), size: bytes(r.size) };
  const status = {
    uploading: t("library.sending", at),
    paused: t(r.file ? "library.paused" : "library.stopped", at),
    failed: r.error,
    done: t("library.inLibrary"),
  }[r.state];
  return (
    <UploadRow
      name={r.name}
      state={r.state}
      progress={r.size ? Math.floor((r.sent / r.size) * 100) : 100}
      status={status}
      doneLabel={t("library.done")}
      onPause={() => uploads.pause(r.key)}
      onResume={r.file ? () => void uploads.start(r.key) : pickFile}
      onRetry={() => void uploads.start(r.key)}
      onCancel={() => uploads.cancel(r.key)}
      actionLabels={{
        pause: t("library.pause", { name: r.name }),
        resume: t(r.file ? "library.resume" : "library.pickAgain", { name: r.name }),
        retry: t("library.retry", { name: r.name }),
        cancel: t(r.state === "done" ? "library.hide" : "library.cancel", { name: r.name }),
      }}
    />
  );
}

function Files({ list, bytes }: { list: LibraryFile[]; bytes: (n: number) => string }) {
  const { t, i18n } = useTranslation();
  const added = (f: LibraryFile) => new Date(f.createdAt).toLocaleDateString(i18n.language, { dateStyle: "medium" });
  return (
    <>
      <Table className="hidden lg:table">
        <TableHeader>
          <TableRow>
            <TableHead>{t("library.name")}</TableHead>
            <TableHead>{t("library.size")}</TableHead>
            <TableHead>{t("library.origin")}</TableHead>
            <TableHead>{t("library.added")}</TableHead>
            <TableHead>{t("library.shares")}</TableHead>
            <TableHead>{t("library.downloads")}</TableHead>
            <TableHead className="text-right">{t("library.actions")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {list.map((f) => {
            const { name, folder } = split(f.path);
            return (
              <TableRow key={f.id}>
                <TableCell>
                  <div className="flex items-center gap-2 font-medium">
                    {name}
                    {f.missingAt && <Badge variant="destructive">{t("library.missing")}</Badge>}
                  </div>
                  <div className="text-xs text-muted-foreground">{folder || t("library.root")}</div>
                </TableCell>
                <TableCell className="tabular-nums">{bytes(f.size)}</TableCell>
                <TableCell>{t(`library.from.${f.origin}`)}</TableCell>
                <TableCell>{added(f)}</TableCell>
                <TableCell className="tabular-nums">{f.shares}</TableCell>
                <TableCell className="tabular-nums">{f.downloads}</TableCell>
                <TableCell className="text-right whitespace-nowrap">
                  <ShareFile file={f} />
                  <Delete file={f} />
                </TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
      <ul className="divide-y rounded-lg border lg:hidden" aria-label={t("library.title")}>
        {list.map((f) => (
          <li key={f.id} className="flex items-center gap-3 p-3">
            <div className="min-w-0 flex-1">
              <div className="truncate font-medium">{f.path}</div>
              <div className="text-sm text-muted-foreground">
                {bytes(f.size)} · {t(`library.from.${f.origin}`)}
                {f.shares > 0 && <> · {t("library.sharesCount", { count: f.shares })}</>}
                {f.downloads > 0 && <> · {t("shares.nDownloads", { count: f.downloads })}</>}
                {f.missingAt && <span className="font-semibold text-destructive"> · {t("library.missing")}</span>}
              </div>
            </div>
            <ShareFile file={f} />
            <Delete file={f} />
          </li>
        ))}
      </ul>
    </>
  );
}

function ShareFile({ file }: { file: LibraryFile }) {
  const { t } = useTranslation();
  if (file.missingAt) return null;
  return (
    <NewShareDialog
      file={file}
      trigger={
        <Button variant="ghost" size="icon-sm" aria-label={t("library.shareLabel", { name: file.path })}>
          <Share2 />
        </Button>
      }
    />
  );
}

function Delete({ file }: { file: LibraryFile }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const del = useMutation({
    mutationFn: () => api.deleteFile(file.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["files"] }),
  });
  return (
    <ConfirmDialog
      trigger={
        <Button variant="ghost" size="icon-sm" aria-label={t("library.deleteLabel", { name: file.path })} loading={del.isPending}>
          <Trash2 />
        </Button>
      }
      title={t("library.deleteTitle", { name: file.path })}
      description={file.shares ? t("library.deleteShares", { count: file.shares }) : t("library.deleteDescription")}
      confirmLabel={t("library.delete")}
      destructive
      onConfirm={() => del.mutate()}
    />
  );
}
