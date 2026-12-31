import { useQuery } from "@tanstack/react-query";
import { Search, Upload } from "lucide-react";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { FileDropOverlay, FilePicker, formatBytes } from "@kipit-labs/kipitidy/file-picker";
import { FileViewSwitch, useFileView } from "@kipit-labs/kipitidy/file-view";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";
import { UploadRow } from "@kipit-labs/kipitidy/upload-row";

import { api } from "@/lib/api";
import { errorMessage } from "@/lib/errors";

import { Files } from "./Files";
import { useUploads, type Row } from "./uploads";

/** The library: its files as tiles, or as a table on desktops and cards on phones, the uploads under way above them. Files dropped
 * anywhere on the page are uploaded. */
export function LibraryPage() {
  const { t, i18n } = useTranslation();
  const bytes = (n: number) => formatBytes(n, i18n.language);
  const files = useQuery({ queryKey: ["files"], queryFn: api.files, refetchInterval: 5_000 });
  const uploads = useUploads();
  const input = useRef<HTMLInputElement>(null);
  const pickFile = () => input.current?.click();
  const [filter, setFilter] = useState("");
  const [view, setView] = useFileView("kipitshare.view", "list");

  const list = files.data ?? [];
  const missing = list.filter((f) => f.missingAt).length;
  const summary = files.data
    ? [
        t("library.summary", { count: list.length, size: bytes(list.reduce((n, f) => n + f.size, 0)) }),
        ...(missing ? [t("library.missingCount", { count: missing })] : []),
      ].join("\u2003")
    : t("library.description");

  return (
    <FileDropOverlay page onFiles={uploads.pick} title={t("library.dropTitle")}>
      <div className="space-y-6">
        <PageHeader
          title={t("library.title")}
          description={summary}
          actions={
            <div className="flex w-full items-center gap-2 sm:w-auto">
              {list.length > 0 && (
                <FileViewSwitch
                  size="lg"
                  view={view}
                  onViewChange={setView}
                  labels={{ view: t("library.view"), grid: t("library.viewGrid"), list: t("library.viewList") }}
                  className="shrink-0"
                />
              )}
              {list.length > 0 && (
                <FloatingInput
                  type="search"
                  size="sm"
                  label={t("library.filter")}
                  icon={<Search />}
                  className="min-w-0 flex-1 sm:w-64 sm:flex-none"
                  inputClassName="[&::-webkit-search-cancel-button]:appearance-none"
                  value={filter}
                  onChange={(e) => setFilter(e.target.value)}
                />
              )}
              <Button size="lg" onClick={pickFile}>
                <Upload />
                {t("library.upload")}
              </Button>
            </div>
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
          <Files list={list} filter={filter} as={view} bytes={bytes} />
        )}
        <p className="flex items-center gap-3 rounded-xl border border-dashed p-4 text-sm text-muted-foreground lg:p-5">
          <Upload className="size-5 shrink-0" aria-hidden />
          {t("library.dropHint")}
        </p>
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
