import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ChevronRight, Folder, Share2, Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useSearchParams } from "react-router";
import { Badge } from "@kipit-labs/kipitidy/badge";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { FileName } from "@kipit-labs/kipitidy/file-name";
import { IconTile } from "@kipit-labs/kipitidy/icon-tile";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kipit-labs/kipitidy/table";

import { api, type LibraryFile } from "@/lib/api";

import { NewShareDialog } from "../shares/NewShare";

import { browse, crumbs, split, type Folder as Dir } from "./group";
import { fileIcon } from "./kind";

type Bytes = (n: number) => string;

/** A folder's place in the address: `?in=films/old%20reels`, nothing for the root. */
const at = (path: string) => ({ search: path ? `?${new URLSearchParams({ in: path })}` : "" });

/** The library as folders: the open one's subfolders, then its files; the path above leads back up. A filter searches
 * the open folder and every folder under it. */
export function Files({ list, filter, bytes }: { list: LibraryFile[]; filter: string; bytes: Bytes }) {
  const { t, i18n } = useTranslation();
  const dir = useSearchParams()[0].get("in") ?? "";
  const prefix = dir ? `${dir}/` : "";
  const q = filter.trim().toLowerCase();
  const view = q
    ? { folders: [], files: list.filter((f) => f.path.startsWith(prefix) && f.path.toLowerCase().includes(q)) }
    : browse(list, dir, i18n.language);
  // a filter's results come from several folders: each says where it is, from the open folder down
  const where = (f: LibraryFile) => (q ? split(f.path).folder.slice(prefix.length) || t("library.here") : undefined);
  const empty = view.folders.length + view.files.length === 0;
  return (
    <div className="space-y-3">
      {dir && <Path dir={dir} />}
      {empty ? (
        <p className="py-8 text-center text-muted-foreground">{t(q ? "library.noMatch" : "library.emptyFolder")}</p>
      ) : (
        <>
          <div className="hidden overflow-hidden rounded-xl border bg-card lg:block">
            <Table>
              <TableHeader className="bg-muted/40">
                <TableRow>
                  <TableHead className="w-full pl-4">{t("library.name")}</TableHead>
                  <TableHead className="text-right">{t("library.size")}</TableHead>
                  <TableHead>{t("library.origin")}</TableHead>
                  <TableHead>{t("library.added")}</TableHead>
                  <TableHead className="text-right">{t("library.shares")}</TableHead>
                  <TableHead className="text-right">{t("library.downloads")}</TableHead>
                  <TableHead className="pr-4 text-right">{t("library.actions")}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {view.folders.map((d) => (
                  <FolderRow key={d.path} dir={d} bytes={bytes} />
                ))}
                {view.files.map((f) => (
                  <FileRow key={f.id} file={f} where={where(f)} bytes={bytes} />
                ))}
              </TableBody>
            </Table>
          </div>
          <ul className="divide-y overflow-hidden rounded-xl border bg-card lg:hidden" aria-label={t("library.title")}>
            {view.folders.map((d) => (
              <li key={d.path} className="flex items-center gap-3 p-3">
                <Link to={at(d.path)} className="flex min-w-0 flex-1 items-center gap-3">
                  <IconTile icon={Folder} className="size-9" />
                  <div className="min-w-0 flex-1">
                    <div className="truncate font-medium" title={d.name}>
                      {d.name}
                    </div>
                    <div className="text-sm text-muted-foreground">
                      {t("library.folderCount", { count: d.files })} · {bytes(d.size)}
                    </div>
                  </div>
                </Link>
                <ShareButton folder={d.path} />
                <Delete folder={d} />
              </li>
            ))}
            {view.files.map((f) => (
              <FileItem key={f.id} file={f} where={where(f)} bytes={bytes} />
            ))}
          </ul>
        </>
      )}
    </div>
  );
}

/** The open folder's path from the library down, each folder a link but the last. */
function Path({ dir }: { dir: string }) {
  const { t } = useTranslation();
  const link = "rounded-sm text-muted-foreground hover:text-foreground";
  return (
    <nav aria-label={t("library.path")}>
      <ol className="flex flex-wrap items-center gap-1 text-sm">
        <li>
          <Link to={at("")} className={link}>
            {t("library.title")}
          </Link>
        </li>
        {crumbs(dir).map((c, i, all) => (
          <li key={c.path} className="flex min-w-0 items-center gap-1">
            <ChevronRight className="size-4 shrink-0 text-muted-foreground" aria-hidden />
            {i === all.length - 1 ? (
              <span aria-current="page" className="font-medium wrap-anywhere">
                {c.name}
              </span>
            ) : (
              <Link to={at(c.path)} className={`${link} wrap-anywhere`}>
                {c.name}
              </Link>
            )}
          </li>
        ))}
      </ol>
    </nav>
  );
}

function FolderRow({ dir: d, bytes }: { dir: Dir; bytes: Bytes }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  // the whole row opens the folder for a pointer; keyboards and screen readers have the link
  return (
    <TableRow className="cursor-pointer" onClick={() => void navigate(at(d.path))}>
      <TableCell className="max-w-0 py-3 pl-4">
        <Link to={at(d.path)} className="flex items-center gap-3 font-medium">
          <IconTile icon={Folder} className="size-9" />
          <span className="truncate" title={d.name}>
            {d.name}
          </span>
        </Link>
      </TableCell>
      <TableCell className="text-right tabular-nums">{bytes(d.size)}</TableCell>
      <TableCell colSpan={4} className="text-muted-foreground">
        {t("library.folderCount", { count: d.files })}
      </TableCell>
      {/* the dialog's clicks bubble up the React tree too: none of them may open the folder */}
      <TableCell className="pr-4" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-end">
          <ShareButton folder={d.path} labelled />
          <Delete folder={d} />
        </div>
      </TableCell>
    </TableRow>
  );
}

function FileRow({ file: f, where, bytes }: { file: LibraryFile; where?: string; bytes: Bytes }) {
  const { t, i18n } = useTranslation();
  const count = (n: number) => <span className={n ? "font-medium" : "text-muted-foreground"}>{n}</span>;
  return (
    <TableRow className={f.missingAt ? "opacity-60" : undefined}>
      <TableCell className="max-w-0 py-3 pl-4">
        <div className="flex items-center gap-3">
          <IconTile icon={fileIcon(f.path)} className="size-9" />
          <div className="min-w-0">
            <div className="flex items-center gap-2 font-medium">
              <FileName name={split(f.path).name} />
              {f.missingAt && <Badge variant="destructive">{t("library.missing")}</Badge>}
            </div>
            {where && <Where path={where} />}
          </div>
        </div>
      </TableCell>
      <TableCell className="text-right tabular-nums">{bytes(f.size)}</TableCell>
      <TableCell>
        <Badge variant={f.origin === "upload" ? "secondary" : "outline"}>{t(`library.from.${f.origin}`)}</Badge>
      </TableCell>
      <TableCell className="text-muted-foreground">
        {new Date(f.createdAt).toLocaleDateString(i18n.language, { dateStyle: "medium" })}
      </TableCell>
      <TableCell className="text-right tabular-nums">{count(f.shares)}</TableCell>
      <TableCell className="text-right tabular-nums">{count(f.downloads)}</TableCell>
      <TableCell className="pr-4">
        <div className="flex items-center justify-end">
          <ShareButton file={f} labelled />
          <Delete file={f} />
        </div>
      </TableCell>
    </TableRow>
  );
}

function FileItem({ file: f, where, bytes }: { file: LibraryFile; where?: string; bytes: Bytes }) {
  const { t } = useTranslation();
  return (
    <li className={`flex items-center gap-3 p-3 ${f.missingAt ? "opacity-60" : ""}`}>
      <IconTile icon={fileIcon(f.path)} className="size-9" />
      <div className="min-w-0 flex-1">
        <FileName name={split(f.path).name} className="font-medium" />
        {where && <Where path={where} />}
        <div className="text-sm text-muted-foreground">
          {bytes(f.size)} · {t(`library.from.${f.origin}`)}
          {f.shares > 0 && <> · {t("library.sharesCount", { count: f.shares })}</>}
          {f.downloads > 0 && <> · {t("shares.nDownloads", { count: f.downloads })}</>}
          {f.missingAt && <span className="font-semibold text-destructive"> · {t("library.missing")}</span>}
        </div>
      </div>
      <ShareButton file={f} />
      <Delete file={f} />
    </li>
  );
}

/** The folder a filter found a file in. */
const Where = ({ path }: { path: string }) => (
  <div className="truncate text-xs text-muted-foreground" title={path}>
    {path}
  </div>
);

/** Share opens the New share dialog on a file, or on every file of a folder. */
function ShareButton({ file, folder, labelled }: { file?: LibraryFile; folder?: string; labelled?: boolean }) {
  const { t } = useTranslation();
  if (file?.missingAt) return null;
  return (
    <NewShareDialog
      file={file}
      folder={folder}
      trigger={
        <Button
          variant={labelled ? "outline" : "ghost"}
          size={labelled ? "sm" : "icon-sm"}
          className={labelled ? "mr-1" : undefined}
          aria-label={t("library.shareLabel", { name: file?.path ?? folder })}
        >
          <Share2 />
          {labelled && t("library.share")}
        </Button>
      }
    />
  );
}

/** Delete removes a file, or a folder with every file under it, once confirmed. */
function Delete({ file, folder }: { file?: LibraryFile; folder?: Dir }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const name = file?.path ?? folder!.path;
  const del = useMutation({
    mutationFn: () => (file ? api.deleteFile(file.id) : api.deleteFolder(folder!.path)),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["files"] }),
  });
  return (
    <ConfirmDialog
      trigger={
        <Button
          variant="ghost"
          size="icon-sm"
          className="text-destructive hover:bg-destructive/10 hover:text-destructive"
          aria-label={t("library.deleteLabel", { name })}
          loading={del.isPending}
        >
          <Trash2 />
        </Button>
      }
      title={t("library.deleteTitle", { name })}
      description={
        folder
          ? t("library.deleteFolder", { count: folder.files })
          : file!.shares
            ? t("library.deleteShares", { count: file!.shares })
            : t("library.deleteDescription")
      }
      confirmLabel={t("library.delete")}
      destructive
      onConfirm={() => del.mutate()}
    />
  );
}
