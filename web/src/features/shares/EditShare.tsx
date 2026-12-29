import { useMutation, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { CheckboxField } from "@kipit-labs/kipitidy/checkbox-field";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Label } from "@kipit-labs/kipitidy/label";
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
import { Switch } from "@kipit-labs/kipitidy/switch";

import { api, type Share, type ShareEdit } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { relative } from "@/lib/when";

import { NotifyField } from "./NotifyField";
import { generatePassword } from "./password";

const DAY = 86_400;
const ENDS = ["keep", "1", "7", "30"] as const;

/** The Edit dialog of a share, opened by trigger: its name, password, downloads, end, "delete file" and, to its
 * creator, the download emails. */
export function EditShareDialog({ share, now, trigger }: { share: Share; now: Date; trigger: ReactNode }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  return (
    <ResponsiveSheet open={open} onOpenChange={setOpen}>
      <ResponsiveSheetTrigger asChild>{trigger}</ResponsiveSheetTrigger>
      <ResponsiveSheetContent className="max-h-[90svh]">
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t("shares.edit.title", { name: share.name })}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription>
            {share.state === "ended" ? t("shares.edit.reopen") : t("shares.edit.description")}
          </ResponsiveSheetDescription>
        </ResponsiveSheetHeader>
        {open && <EditForm share={share} now={now} onDone={() => setOpen(false)} />}
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

function EditForm({ share: s, now, onDone }: { share: Share; now: Date; onDone: () => void }) {
  const { t, i18n } = useTranslation();
  const id = useId();
  const qc = useQueryClient();
  const [name, setName] = useState(s.displayName);
  const [pw, setPw] = useState<"keep" | "new" | "none">(s.password ? "keep" : "none");
  const [password, setPassword] = useState(() => generatePassword("words"));
  const [limited, setLimited] = useState(s.maxDownloads !== null);
  const [max, setMax] = useState(String(s.maxDownloads ?? Math.max(s.downloads + 1, 1)));
  const [ends, setEnds] = useState<(typeof ENDS)[number]>(s.state === "ended" && s.endReason === "expired" ? "7" : "keep");
  const [del, setDel] = useState(s.deleteFileOnEnd);
  const [notify, setNotify] = useState(s.notifyOnDownload);
  const mine = useMe().id === s.createdBy;

  const n = Number(max);
  const valid = (!limited || (Number.isInteger(n) && n >= 1)) && (pw !== "new" || password !== "");
  const edit: ShareEdit = {};
  if (name.trim() !== s.displayName) edit.displayName = name.trim();
  if (pw === "new") edit.password = password;
  if (pw === "none" && s.password) edit.password = "";
  if ((limited ? n : null) !== s.maxDownloads) edit.maxDownloads = limited ? n : null;
  if (ends !== "keep") edit.expiresIn = Number(ends) * DAY;
  if (del !== s.deleteFileOnEnd) edit.deleteFileOnEnd = del;
  if (notify !== s.notifyOnDownload) edit.notifyOnDownload = notify;

  const save = useMutation({
    mutationFn: () => api.editShare(s.id, edit),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["shares"] });
      void qc.invalidateQueries({ queryKey: ["files"] });
      void qc.invalidateQueries({ queryKey: ["status"] });
      onDone();
    },
  });
  const endsAt = new Date(s.endedAt ?? s.expiresAt);

  return (
    <form
      className="flex min-h-0 flex-1 flex-col"
      onSubmit={(e) => {
        e.preventDefault();
        if (valid) save.mutate();
      }}
    >
      <div className="min-h-0 flex-1 space-y-5 overflow-y-auto px-4 pb-1">
        <FloatingInput
          label={t("shares.displayName")}
          description={t("shares.displayNameHint")}
          value={name}
          maxLength={255}
          placeholder={s.files.length > 1 ? undefined : s.file.path.split("/").pop()}
          onChange={(e) => setName(e.target.value)}
        />

        <fieldset className="space-y-2">
          <legend className="text-sm font-medium">{t("shares.password")}</legend>
          <Segmented aria-label={t("shares.password")} value={pw} onValueChange={(v) => setPw(v as typeof pw)}>
            {s.password && <SegmentedItem value="keep">{t("shares.edit.keepPassword")}</SegmentedItem>}
            <SegmentedItem value="new">{t("shares.edit.newPassword")}</SegmentedItem>
            <SegmentedItem value="none">{t("shares.edit.noPassword")}</SegmentedItem>
          </Segmented>
          {pw === "new" && (
            <div className="flex gap-2">
              <FloatingInput
                label={t("shares.edit.passwordField")}
                value={password}
                maxLength={256}
                autoComplete="off"
                spellCheck={false}
                className="flex-1"
                inputClassName="font-mono"
                onChange={(e) => setPassword(e.target.value)}
              />
              <Button type="button" variant="outline" className="h-14 rounded-xl px-5" onClick={() => setPassword(generatePassword("words"))}>
                {t("shares.generate")}
              </Button>
            </div>
          )}
        </fieldset>

        <div className="space-y-2">
          <div className="flex items-center justify-between gap-3">
            <Label htmlFor={`${id}-limited`}>{t("shares.edit.limit")}</Label>
            <Switch id={`${id}-limited`} checked={limited} onCheckedChange={setLimited} />
          </div>
          {limited && (
            <FloatingInput
              type="number"
              min={1}
              step={1}
              inputMode="numeric"
              label={t("shares.downloadsCount")}
              description={t("shares.edit.soFar", { count: s.downloads })}
              value={max}
              onChange={(e) => setMax(e.target.value)}
            />
          )}
        </div>

        <fieldset className="space-y-2">
          <legend className="text-sm font-medium">{t("shares.ends")}</legend>
          <Segmented aria-label={t("shares.ends")} value={ends} onValueChange={(v) => setEnds(v as typeof ends)}>
            {ENDS.map((d) => (
              <SegmentedItem key={d} value={d}>
                {d === "keep" ? t("shares.edit.keepEnd") : t("shares.edit.inDays", { count: Number(d) })}
              </SegmentedItem>
            ))}
          </Segmented>
          {ends === "keep" && (
            <p className="text-sm text-muted-foreground">
              {s.endedAt ? t("shares.endedAt", { when: relative(endsAt, now, i18n.language) }) : t("shares.endsAt", { when: relative(endsAt, now, i18n.language) })}
            </p>
          )}
        </fieldset>

        <CheckboxField label={t("shares.deleteOnEnd")} description={t("shares.deleteOnEndHint")} checked={del} onCheckedChange={setDel} />
        {mine && <NotifyField checked={notify} onCheckedChange={setNotify} />}

        {save.isError && (
          <p role="alert" className="text-sm text-destructive">
            {errorMessage(save.error)}
          </p>
        )}
      </div>

      <ResponsiveSheetFooter>
        <Button type="submit" disabled={!valid || Object.keys(edit).length === 0} loading={save.isPending}>
          {t("shares.edit.save")}
        </Button>
      </ResponsiveSheetFooter>
    </form>
  );
}
