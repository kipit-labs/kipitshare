import { type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Badge } from "@kipit-labs/kipitidy/badge";
import { FileName } from "@kipit-labs/kipitidy/file-name";
import { formatBytes } from "@kipit-labs/kipitidy/file-picker";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
  ResponsiveSheetTrigger,
} from "@kipit-labs/kipitidy/responsive-sheet";

import type { Share } from "@/lib/api";
import { dateTime, duration, relative } from "@/lib/when";

/** What a share's recipients did with it: visits, downloads, what it sent and how fast, and each file's downloads. */
export function RecapDialog({ share: s, now, trigger }: { share: Share; now: Date; trigger: ReactNode }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const r = s.recap;
  const facts: [string, ReactNode][] = [
    [t("shares.recap.visits"), r.visits],
    [t("shares.recap.downloads"), s.maxDownloads === null ? s.downloads : t("shares.downloadsOf", { n: s.downloads, max: s.maxDownloads })],
    [t("shares.recap.sent"), formatBytes(r.bytesSent, lang)],
    [t("shares.recap.speed"), r.speed > 0 ? t("shares.recap.perSecond", { size: formatBytes(r.speed, lang) }) : "—"],
    [t("shares.recap.sending"), duration(r.sendingMs, lang)],
    [
      t("shares.recap.last"),
      r.lastSentAt ? (
        <time dateTime={r.lastSentAt} title={dateTime(new Date(r.lastSentAt), lang)}>
          {relative(new Date(r.lastSentAt), now, lang)}
        </time>
      ) : (
        t("shares.recap.never")
      ),
    ],
  ];
  return (
    <ResponsiveSheet>
      <ResponsiveSheetTrigger asChild>{trigger}</ResponsiveSheetTrigger>
      <ResponsiveSheetContent className="max-h-[90svh]">
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t("shares.recap.title", { name: s.name })}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription>{t("shares.recap.description")}</ResponsiveSheetDescription>
        </ResponsiveSheetHeader>
        <div className="space-y-4 overflow-y-auto px-4 pb-4">
          {r.downloading > 0 && (
            <Badge variant="success" role="status">
              {t("shares.recap.downloading", { count: r.downloading })}
            </Badge>
          )}
          <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3">
            {facts.map(([label, value]) => (
              <div key={label} className="rounded-lg border p-3">
                <dt className="text-xs text-muted-foreground">{label}</dt>
                <dd className="mt-1 font-medium tabular-nums">{value}</dd>
              </div>
            ))}
          </dl>
          <section aria-label={t("shares.recap.files")} className="space-y-2">
            <h3 className="text-sm font-medium">{t("shares.recap.files")}</h3>
            <ul className="divide-y rounded-lg border text-sm">
              {s.files.map((f) => (
                <li key={f.id} className="flex items-center gap-3 p-2.5">
                  <FileName name={f.path} className="flex-1" />
                  <span className="shrink-0 text-muted-foreground tabular-nums">{formatBytes(f.size, lang)}</span>
                  <span className="w-28 shrink-0 text-right tabular-nums">{t("shares.nDownloads", { count: f.downloads })}</span>
                </li>
              ))}
            </ul>
          </section>
        </div>
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}
