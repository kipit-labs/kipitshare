import { EllipsisVertical, Folder, Share2, Trash2 } from "lucide-react";
import { createElement, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Badge } from "@kipit-labs/kipitidy/badge";
import { Button } from "@kipit-labs/kipitidy/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@kipit-labs/kipitidy/dropdown-menu";
import { FileGrid, FileTile } from "@kipit-labs/kipitidy/file-grid";

import type { LibraryFile } from "@/lib/api";

import { NewShareDialog } from "../shares/NewShare";

import { Delete } from "./Delete";
import { at, split, type Folder as Dir } from "./group";
import { fileIcon, nameParts } from "./kind";

/** The open folder as tiles: its subfolders, then its files. What a file came from and its downloads are the list's to
 * show. */
export function FilesGrid({
  folders,
  files,
  where,
  bytes,
}: {
  folders: Dir[];
  files: LibraryFile[];
  /** The folder a filter found a file in. */
  where: (f: LibraryFile) => string | undefined;
  bytes: (n: number) => string;
}) {
  const { t } = useTranslation();
  return (
    <>
      {folders.length > 0 && (
        <FileGrid aria-label={t("library.folders")}>
          {folders.map((d) => (
            <FileTile
              key={d.path}
              icon={<Folder aria-hidden />}
              name={d.name}
              link={<Link to={at(d.path)} title={d.name} />}
              meta={t("library.folderCount", { count: d.files })}
              actions={<Actions folder={d} />}
            />
          ))}
        </FileGrid>
      )}
      {files.length > 0 && (
        <FileGrid aria-label={t("library.files")}>
          {files.map((f) => (
            <File key={f.id} file={f} where={where(f)} bytes={bytes} />
          ))}
        </FileGrid>
      )}
    </>
  );
}

function File({ file: f, where, bytes }: { file: LibraryFile; where?: string; bytes: (n: number) => string }) {
  const { t } = useTranslation();
  const { stem, ext } = nameParts(f.path);
  return (
    <FileTile
      className={f.missingAt ? "opacity-60" : undefined}
      preview={
        <>
          {createElement(fileIcon(f.path), { "aria-hidden": true })}
          {ext.toUpperCase()}
        </>
      }
      name={<span title={split(f.path).name}>{stem}</span>}
      meta={
        <>
          {where && (
            <span className="block truncate" title={where}>
              {where}
            </span>
          )}
          <span className="flex items-center justify-between gap-2">
            {bytes(f.size)}
            {f.missingAt ? (
              <Badge variant="destructive">{t("library.missing")}</Badge>
            ) : (
              f.shares > 0 && (
                <span className="flex items-center gap-1">
                  <Share2 className="size-3" aria-hidden />
                  <span aria-hidden>{f.shares}</span>
                  <span className="sr-only">{t("library.sharesCount", { count: f.shares })}</span>
                </span>
              )
            )}
          </span>
        </>
      }
      actions={<Actions file={f} />}
    />
  );
}

/** A tile's menu: Share, unless the file is missing, and Delete. */
function Actions({ file, folder }: { file?: LibraryFile; folder?: Dir }) {
  const { t } = useTranslation();
  const [dialog, setDialog] = useState<"share" | "delete">();
  const close = () => setDialog(undefined);
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button variant="ghost" size="icon-sm" aria-label={t("library.actionsFor", { name: file?.path ?? folder!.path })}>
            <EllipsisVertical />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          {!file?.missingAt && (
            <DropdownMenuItem onSelect={() => setDialog("share")}>
              <Share2 />
              {t("library.share")}
            </DropdownMenuItem>
          )}
          <DropdownMenuItem variant="destructive" onSelect={() => setDialog("delete")}>
            <Trash2 />
            {t("library.delete")}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <NewShareDialog file={file} folder={folder?.path} open={dialog === "share"} onOpenChange={close} />
      <Delete file={file} folder={folder} open={dialog === "delete"} onOpenChange={close} />
    </>
  );
}
