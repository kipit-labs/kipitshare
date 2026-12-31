import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Copy } from "lucide-react";
import { useId, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { CheckboxField } from "@kipit-labs/kipitidy/checkbox-field";
import { CopyField } from "@kipit-labs/kipitidy/copy-button";
import { formatBytes } from "@kipit-labs/kipitidy/file-picker";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Label } from "@kipit-labs/kipitidy/label";
import { Loading } from "@kipit-labs/kipitidy/loading";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetFooter,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
  ResponsiveSheetTrigger,
} from "@kipit-labs/kipitidy/responsive-sheet";
import { Segmented, SegmentedItem } from "@kipit-labs/kipitidy/segmented";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import { Switch } from "@kipit-labs/kipitidy/switch";

import { OpenShare } from "@/demo/OpenShare";
import { api, type LibraryFile, type Share } from "@/lib/api";
import { errorMessage } from "@/lib/errors";

import { day, message } from "./message";
import { NotifyField } from "./NotifyField";
import { generatePassword, type PasswordKind } from "./password";
import { defaultName, folders, inFolder } from "./pick";

const DAY = 86_400;
const LIMITS = ["1", "3", "10", "unlimited", "other"] as const;
const ENDS = [1, 7, 30] as const;

/** The New share dialog, opened by trigger, or by open from a menu: the form, then the link and the password, shown this once. file is the
 * file to share, folder the folder of the library to share, else the dialog asks for files, or a folder. */
export function NewShareDialog({
  file,
  folder,
  trigger,
  open: controlled,
  onOpenChange,
}: {
  file?: LibraryFile;
  folder?: string;
  trigger?: ReactNode;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
}) {
  const [own, setOwn] = useState(false);
  const open = controlled ?? own;
  const [created, setCreated] = useState<{ share: Share; password: string }>();
  const { t } = useTranslation();
  const setOpen = (o: boolean) => {
    setOwn(o);
    onOpenChange?.(o);
    if (!o) setCreated(undefined);
  };
  return (
    <ResponsiveSheet
      open={open}
      onOpenChange={setOpen}
    >
      {trigger && <ResponsiveSheetTrigger asChild>{trigger}</ResponsiveSheetTrigger>}
      <ResponsiveSheetContent className="max-h-[90svh]">
        {created ? (
          <Created {...created} onDone={() => setOpen(false)} />
        ) : (
          <>
            <ResponsiveSheetHeader>
              <ResponsiveSheetTitle>{t("shares.new")}</ResponsiveSheetTitle>
              <ResponsiveSheetDescription>{t("shares.newDescription")}</ResponsiveSheetDescription>
            </ResponsiveSheetHeader>
            <ShareForm file={file} folder={folder} onCreated={(share, password) => setCreated({ share, password })} />
          </>
        )}
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

function ShareForm({
  file,
  folder: given,
  onCreated,
}: {
  file?: LibraryFile;
  folder?: string;
  onCreated: (s: Share, password: string) => void;
}) {
  const { t, i18n } = useTranslation();
  const qc = useQueryClient();
  const id = useId();
  const files = useQuery({ queryKey: ["files"], queryFn: api.files, enabled: !file });
  const choices = (files.data ?? []).filter((f) => !f.missingAt);
  const [mode, setMode] = useState<"files" | "folder">(given ? "folder" : "files");
  const [ids, setIds] = useState<string[]>([]);
  const [folder, setFolder] = useState(given ?? "");
  const [filter, setFilter] = useState("");
  const byFolder = mode === "folder" && !file;
  const picked = file
    ? [file]
    : byFolder
      ? folder
        ? inFolder(choices, folder)
        : []
      : ids.flatMap((i) => choices.filter((f) => f.id === i));
  const chosen = picked[0];
  const [name, setName] = useState("");
  const [locked, setLocked] = useState(true);
  const [kind, setKind] = useState<PasswordKind>("words");
  const [password, setPassword] = useState(() => generatePassword("words"));
  const [limit, setLimit] = useState<(typeof LIMITS)[number]>("1");
  const [other, setOther] = useState("5");
  const [days, setDays] = useState("7");
  const [del, setDel] = useState<boolean>();
  const [notify, setNotify] = useState(false);
  const deleteOnEnd = del ?? chosen?.origin === "upload";
  const max = limit === "unlimited" ? undefined : Number(limit === "other" ? other : limit);

  const create = useMutation({
    mutationFn: () =>
      api.createShare({
        ...(byFolder ? { folder } : picked.length === 1 ? { fileId: chosen!.id } : { fileIds: picked.map((f) => f.id) }),
        displayName: name.trim() || undefined,
        password: locked ? password : undefined,
        maxDownloads: max,
        expiresIn: Number(days) * DAY,
        deleteFileOnEnd: deleteOnEnd,
        notifyOnDownload: notify,
      }),
    meta: { error: t("shares.createFailed") },
    onSuccess: (share) => {
      void qc.invalidateQueries({ queryKey: ["shares"] });
      void qc.invalidateQueries({ queryKey: ["files"] });
      void qc.invalidateQueries({ queryKey: ["status"] });
      onCreated(share, locked ? password : "");
    },
  });
  const fileName = defaultName(picked, byFolder ? folder : undefined);
  const shown = choices.filter((f) => f.path.toLowerCase().includes(filter.trim().toLowerCase()));
  const total = picked.reduce((n, f) => n + f.size, 0);
  const valid = !!chosen && (!locked || password !== "") && (max === undefined || (Number.isInteger(max) && max >= 1));

  return (
    <form
      className="flex min-h-0 flex-1 flex-col"
      onSubmit={(e) => {
        e.preventDefault();
        if (valid) create.mutate();
      }}
    >
      <div className="min-h-0 flex-1 space-y-5 overflow-y-auto px-4 pb-1">
      <div className="space-y-2">
        {file ? (
          <>
            <p className="text-sm font-medium">{t("shares.file")}</p>
            <p className="text-sm wrap-anywhere">{file.path}</p>
          </>
        ) : given ? (
          <>
            <p className="text-sm font-medium">{t("shares.folder")}</p>
            <p className="text-sm wrap-anywhere">{given}</p>
            {files.isPending ? (
              <Loading />
            ) : (
              <p className="text-sm text-muted-foreground">
                {t("shares.picked", { count: picked.length, size: formatBytes(total, i18n.language) })}
              </p>
            )}
          </>
        ) : (
          <>
            <Segmented aria-label={t("shares.what")} value={mode} onValueChange={(v) => setMode(v as typeof mode)}>
              <SegmentedItem value="files">{t("shares.pickFiles")}</SegmentedItem>
              <SegmentedItem value="folder">{t("shares.pickFolder")}</SegmentedItem>
            </Segmented>
            {byFolder ? (
              <FloatingSelect
                label={t("shares.folder")}
                description={t("shares.folderHint")}
                value={folder}
                onValueChange={setFolder}
                options={folders(choices).map((d) => ({ value: d, label: `${d} (${t("shares.nFiles", { count: inFolder(choices, d).length })})` }))}
              />
            ) : (
              <>
                <FloatingInput size="sm" type="search" label={t("shares.filterFiles")} value={filter} onChange={(e) => setFilter(e.target.value)} />
                <div role="group" aria-label={t("shares.files")} className="max-h-56 space-y-2 overflow-y-auto rounded-lg border p-3">
                  {shown.map((f) => (
                    <CheckboxField
                      key={f.id}
                      label={<span className="break-all">{f.path}</span>}
                      checked={ids.includes(f.id)}
                      onCheckedChange={(on) => setIds((l) => (on ? [...l, f.id] : l.filter((i) => i !== f.id)))}
                    />
                  ))}
                  {shown.length === 0 && <p className="text-sm text-muted-foreground">{t("shares.noFiles")}</p>}
                </div>
              </>
            )}
            {picked.length > 0 && (
              <p className="text-sm text-muted-foreground">
                {t("shares.picked", { count: picked.length, size: formatBytes(total, i18n.language) })}
              </p>
            )}
          </>
        )}
      </div>

      <FloatingInput
        label={t("shares.displayName")}
        description={t("shares.displayNameHint")}
        value={name}
        maxLength={255}
        placeholder={fileName}
        onChange={(e) => setName(e.target.value)}
      />

      <div className="space-y-2">
        <div className="flex items-center justify-between gap-3">
          <Label htmlFor={`${id}-locked`}>{t("shares.usePassword")}</Label>
          <Switch id={`${id}-locked`} checked={locked} onCheckedChange={setLocked} />
        </div>
        {locked && (
          <>
            <div className="flex gap-2">
              <FloatingInput
                label={t("shares.password")}
                value={password}
                maxLength={256}
                autoComplete="off"
                spellCheck={false}
                className="flex-1"
                inputClassName="font-mono"
                onChange={(e) => setPassword(e.target.value)}
              />
              <Button type="button" variant="outline" className="h-14 rounded-xl px-5" onClick={() => setPassword(generatePassword(kind))}>
                {t("shares.generate")}
              </Button>
            </div>
            <Segmented
              size="sm"
              aria-label={t("shares.passwordKind")}
              value={kind}
              onValueChange={(v) => {
                setKind(v as PasswordKind);
                setPassword(generatePassword(v as PasswordKind));
              }}
            >
              <SegmentedItem value="words">{t("shares.words")}</SegmentedItem>
              <SegmentedItem value="chars">{t("shares.chars")}</SegmentedItem>
            </Segmented>
          </>
        )}
      </div>

      <fieldset className="space-y-2">
        <legend className="text-sm font-medium">{t("shares.maxDownloads")}</legend>
        <div className="flex flex-wrap items-center gap-2">
          <Segmented aria-label={t("shares.maxDownloads")} value={limit} onValueChange={(v) => setLimit(v as typeof limit)}>
            {LIMITS.map((l) => (
              <SegmentedItem key={l} value={l}>
                {l === "unlimited" ? t("shares.unlimited") : l === "other" ? t("shares.other") : l}
              </SegmentedItem>
            ))}
          </Segmented>
          {limit === "other" && (
            <FloatingInput
              size="sm"
              type="number"
              min={1}
              step={1}
              inputMode="numeric"
              label={t("shares.downloadsCount")}
              value={other}
              onChange={(e) => setOther(e.target.value)}
              className="w-44"
            />
          )}
        </div>
      </fieldset>

      <fieldset className="space-y-2">
        <legend className="text-sm font-medium">{t("shares.endsIn")}</legend>
        <Segmented aria-label={t("shares.endsIn")} value={days} onValueChange={setDays}>
          {ENDS.map((d) => (
            <SegmentedItem key={d} value={String(d)}>
              {t("shares.days", { count: d })}
            </SegmentedItem>
          ))}
        </Segmented>
      </fieldset>

      <CheckboxField
        label={t("shares.deleteOnEnd")}
        description={t("shares.deleteOnEndHint")}
        checked={deleteOnEnd}
        onCheckedChange={setDel}
      />
      <NotifyField checked={notify} onCheckedChange={setNotify} />
      </div>

      <ResponsiveSheetFooter>
        <Button type="submit" disabled={!valid} loading={create.isPending}>
          {t("shares.create")}
        </Button>
      </ResponsiveSheetFooter>
    </form>
  );
}

/** The link and the password of a share on, shown again to its creator or an admin, opened by trigger. */
export function SentDialog({ share, trigger }: { share: Share; trigger: ReactNode }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  // gcTime 0: the password leaves memory with the dialog.
  const password = useQuery({
    queryKey: ["sharePassword", share.id],
    queryFn: () => api.sharePassword(share.id),
    enabled: open,
    gcTime: 0,
    staleTime: Infinity,
  });
  return (
    <ResponsiveSheet open={open} onOpenChange={setOpen}>
      <ResponsiveSheetTrigger asChild>{trigger}</ResponsiveSheetTrigger>
      <ResponsiveSheetContent className="max-h-[90svh]">
        {password.data ? (
          <Created share={share} password={password.data.password} again onDone={() => setOpen(false)} />
        ) : (
          <>
            <ResponsiveSheetHeader>
              <ResponsiveSheetTitle>{share.name}</ResponsiveSheetTitle>
              <ResponsiveSheetDescription>{t("shares.againDescription")}</ResponsiveSheetDescription>
            </ResponsiveSheetHeader>
            <div className="px-4 pb-4">
              {password.isError ? <p role="alert">{errorMessage(password.error)}</p> : <Loading />}
            </div>
          </>
        )}
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

/** A share's link and password: once made, or again (SentDialog). */
function Created({ share, password, again, onDone }: { share: Share; password: string; again?: boolean; onDone: () => void }) {
  const { t, i18n } = useTranslation();
  const [copied, setCopied] = useState(false);
  const both = message(share, password, t, i18n.language);
  return (
    <>
      <ResponsiveSheetHeader className="flex-row items-start gap-3">
        {!again && (
          <span className="flex size-9 shrink-0 items-center justify-center rounded-full bg-primary text-primary-foreground">
            <Check className="size-4" aria-hidden />
          </span>
        )}
        <div className="space-y-1">
          <ResponsiveSheetTitle>{again ? share.name : t("shares.created")}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription>
            {again ? t("shares.againDescription") : password ? t("shares.createdDescription") : t("shares.createdNoPassword")}
          </ResponsiveSheetDescription>
        </div>
      </ResponsiveSheetHeader>
      <div className="space-y-4 overflow-y-auto px-4">
        <div className="space-y-1.5">
          <p className="text-sm text-muted-foreground">{t("shares.link")}</p>
          <CopyField value={share.url} label={t("shares.copyLink", { name: share.name })} />
          {import.meta.env.MODE === "demo" && <OpenShare share={share} labelled />}
        </div>
        {password && (
          <>
            <div className="space-y-1.5">
              <p className="text-sm text-muted-foreground">{t("shares.password")}</p>
              <CopyField value={password} label={t("shares.copyPassword")} />
            </div>
            <figure className="space-y-2 rounded-lg bg-muted p-3.5">
              <figcaption className="text-xs text-muted-foreground">{t("shares.bothPreview")}</figcaption>
              <p className="text-sm leading-relaxed whitespace-pre-line [overflow-wrap:anywhere]">{both}</p>
            </figure>
          </>
        )}
        <dl className="grid grid-cols-3 gap-2 text-sm">
          <div>
            <dt className="text-muted-foreground">{t("shares.downloads")}</dt>
            <dd className="font-medium">{share.maxDownloads ?? t("shares.unlimited")}</dd>
          </div>
          <div>
            <dt className="text-muted-foreground">{t("shares.ends")}</dt>
            <dd className="font-medium">{day(share.expiresAt, i18n.language)}</dd>
          </div>
          <div>
            <dt className="text-muted-foreground">{t("shares.fileAfter")}</dt>
            <dd className="font-medium">{share.deleteFileOnEnd ? t("shares.fileDeleted") : t("shares.fileKept")}</dd>
          </div>
        </dl>
      </div>
      <ResponsiveSheetFooter>
        {password && (
          <Button
            variant="outline"
            onClick={() => {
              void navigator.clipboard.writeText(both);
              setCopied(true);
            }}
          >
            {copied ? <Check /> : <Copy />}
            {copied ? t("shares.copiedBoth") : t("shares.copyBoth")}
          </Button>
        )}
        <Button onClick={onDone}>{t("shares.done")}</Button>
      </ResponsiveSheetFooter>
    </>
  );
}
