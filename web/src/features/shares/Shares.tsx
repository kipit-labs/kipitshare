import { useQuery } from "@tanstack/react-query";
import { Lock, Plus, Share2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Badge } from "@kipit-labs/kipitidy/badge";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { FileName } from "@kipit-labs/kipitidy/file-name";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { Segmented, SegmentedItem } from "@kipit-labs/kipitidy/segmented";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kipit-labs/kipitidy/table";
import { Tip } from "@kipit-labs/kipitidy/tooltip";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";

import { OpenShare } from "@/demo/OpenShare";
import { TopBar } from "@/features/layout/TopBar";
import { api, type Share } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { dateTime, relative } from "@/lib/when";

import { NewShareDialog } from "./NewShare";
import { ShareActions } from "./ShareActions";

const TABS = ["active", "ended", "all"] as const;
type Tab = (typeof TABS)[number];

const shown = (s: Share, tab: Tab) => tab === "all" || (s.state === "ended") === (tab === "ended");

/** The shares: tabs Active, Ended and All, a table on desktops and cards on phones. */
export function SharesPage() {
  const { t } = useTranslation();
  const [tab, setTab] = useState<Tab>("active");
  const shares = useQuery({ queryKey: ["shares"], queryFn: api.shares, refetchInterval: 10_000 });
  const all = shares.data ?? [];
  const list = all.filter((s) => shown(s, tab));
  const locked = all.filter((s) => s.state === "locked");
  const newShare = (
    <NewShareDialog
      trigger={
        <Button>
          <Plus />
          {t("shares.new")}
        </Button>
      }
    />
  );
  return (
    <>
      <TopBar crumbs={[{ label: t("shares.title") }]} actions={newShare} />
      <PageBody>
        <Segmented aria-label={t("shares.show")} value={tab} onValueChange={(v) => setTab(v as Tab)}>
          {TABS.map((v) => (
            <SegmentedItem key={v} value={v}>
              {t(`shares.tab.${v}`)}
              {shares.data && <span className="tabular-nums text-muted-foreground">{all.filter((s) => shown(s, v)).length}</span>}
            </SegmentedItem>
          ))}
        </Segmented>
        {locked.length > 0 && (
          <div role="alert" className="flex items-start gap-3 rounded-lg border border-destructive/40 bg-destructive/5 p-3 text-sm">
            <Lock className="mt-0.5 size-4 shrink-0 text-destructive" aria-hidden />
            <p>{locked.length === 1 ? t("shares.lockedOne", { name: locked[0].name }) : t("shares.lockedAlert", { count: locked.length })}</p>
          </div>
        )}
        {shares.isPending ? (
          <Loading />
        ) : shares.isError ? (
          <div className="space-y-2">
            <p>{errorMessage(shares.error)}</p>
            <Button variant="outline" onClick={() => shares.refetch()}>
              {t("common.retry")}
            </Button>
          </div>
        ) : list.length === 0 ? (
          <EmptyState icon={Share2} title={t(`shares.none.${tab}`)} description={t("shares.emptyDescription")} />
        ) : (
          <List list={list} now={new Date(shares.dataUpdatedAt)} />
        )}
      </PageBody>
    </>
  );
}

/** now is when the list was read: the ends are relative to it. */
function List({ list, now }: { list: Share[]; now: Date }) {
  const { t } = useTranslation();
  return (
    <>
      <div className="hidden overflow-hidden rounded-xl border bg-card lg:block">
        <Table>
          <TableHeader className="bg-muted/40">
            <TableRow>
              <TableHead className="w-full pl-4">{t("shares.name")}</TableHead>
              <TableHead>{t("shares.state")}</TableHead>
              <TableHead>{t("shares.downloads")}</TableHead>
              <TableHead>{t("shares.ends")}</TableHead>
              <TableHead className="pr-4 text-right">{t("library.actions")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {list.map((s) => (
              <TableRow key={s.id}>
                <TableCell className="max-w-0 pl-4">
                  <FileName name={s.name} className="font-medium" />
                  <Shared share={s} className="text-xs text-muted-foreground" />
                </TableCell>
                <TableCell>
                  <StateBadge share={s} />
                </TableCell>
                <TableCell>
                  <Downloads share={s} />
                </TableCell>
                <TableCell>
                  <Ends share={s} now={now} />
                </TableCell>
                <TableCell className="pr-4 text-right whitespace-nowrap">
                  {import.meta.env.MODE === "demo" && <OpenShare share={s} />}
                  <ShareActions share={s} now={now} />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <ul className="divide-y rounded-xl border bg-card lg:hidden" aria-label={t("shares.title")}>
        {list.map((s) => (
          <li key={s.id} className="space-y-2 p-3">
            <div className="flex items-start gap-2">
              <div className="min-w-0 flex-1">
                <FileName name={s.name} className="font-medium" />
                <Shared share={s} className="text-sm text-muted-foreground" />
              </div>
              <ShareActions share={s} now={now} />
            </div>
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
              <StateBadge share={s} />
              <Downloads share={s} />
              <Ends share={s} now={now} />
            </div>
            {import.meta.env.MODE === "demo" && <OpenShare share={s} labelled />}
          </li>
        ))}
      </ul>
    </>
  );
}

function StateBadge({ share: s }: { share: Share }) {
  const { t } = useTranslation();
  switch (s.state) {
    case "active":
      return <Badge variant="success">{t("shares.states.active")}</Badge>;
    case "locked":
      return <Badge variant="destructive">{t("shares.states.locked")}</Badge>;
    case "missing":
      return <Badge variant="warning">{t("shares.states.missing")}</Badge>;
    default:
      return <Badge variant="secondary">{t(`shares.ended.${s.endReason ?? "expired"}`)}</Badge>;
  }
}

/** n of m with a bar, or n for unlimited. */
function Downloads({ share: s }: { share: Share }) {
  const { t } = useTranslation();
  if (s.maxDownloads === null) return <span className="tabular-nums">{t("shares.downloadsUnlimited", { count: s.downloads })}</span>;
  return (
    <span className="inline-flex items-center gap-2">
      <span className="tabular-nums">{t("shares.downloadsOf", { n: s.downloads, max: s.maxDownloads })}</span>
      <span className="h-1.5 w-12 overflow-hidden rounded-full bg-muted" aria-hidden>
        <span
          className="block h-full rounded-full bg-primary"
          style={{ width: `${Math.min(100, (s.downloads / s.maxDownloads) * 100)}%` }}
        />
      </span>
    </span>
  );
}

/** When it ends or ended, relative, the date on hover or focus. */
function Ends({ share: s, now }: { share: Share; now: Date }) {
  const { t, i18n } = useTranslation();
  const at = new Date(s.endedAt ?? s.expiresAt);
  const when = relative(at, now, i18n.language);
  return (
    <Tip content={dateTime(at, i18n.language)}>
      <time dateTime={at.toISOString()} tabIndex={0} className="rounded-sm text-muted-foreground focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none">
        {s.endedAt ? t("shares.endedAt", { when }) : t("shares.endsAt", { when })}
      </time>
    </Tip>
  );
}

/** What a share shares, under its name: the file's path, or how many files. */
function Shared({ share, className }: { share: Share; className: string }) {
  const { t } = useTranslation();
  if (share.files.length > 1) return <div className={className}>{t("shares.nFiles", { count: share.files.length })}</div>;
  return share.name !== share.file.path && <FileName name={share.file.path} className={className} />;
}
