import { useInfiniteQuery } from "@tanstack/react-query";
import {
  Activity as ActivityIcon,
  CircleOff,
  Download,
  Eye,
  FileQuestion,
  FolderInput,
  KeyRound,
  Lock,
  Pencil,
  Trash2,
  Upload,
  type LucideIcon,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kipit-labs/kipitidy/table";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";

import { TopBar } from "@/features/layout/TopBar";
import { api, type ActivityEvent, type EventKind } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { When } from "@/lib/ago";

const PAGE = 50;

const icons: Record<EventKind, LucideIcon> = {
  upload: Upload,
  drop: FolderInput,
  missing: FileQuestion,
  delete: Trash2,
  download: Download,
  ended: CircleOff,
  wrong_password: KeyRound,
  locked: Lock,
  password_viewed: Eye,
  edited: Pencil,
};

/** The events about a share; the others are about a file. */
const ofShare = (k: EventKind) => k !== "upload" && k !== "drop" && k !== "missing" && k !== "delete";

/** The activity log, newest first, 50 at a time: a table on desktops, a list on phones. */
export function ActivityPage() {
  const { t } = useTranslation();
  const events = useInfiniteQuery({
    queryKey: ["activity"],
    queryFn: ({ pageParam }) => api.activity(pageParam),
    initialPageParam: "",
    getNextPageParam: (last) => (last.length < PAGE ? undefined : last[last.length - 1].id),
  });
  const list = events.data?.pages.flat() ?? [];
  return (
    <>
      <TopBar crumbs={[{ label: t("activity.title") }]} />
      <PageBody>
        {events.isPending ? (
          <Loading />
        ) : events.isError ? (
          <div className="space-y-2">
            <p>{errorMessage(events.error)}</p>
            <Button variant="outline" onClick={() => events.refetch()}>
              {t("common.retry")}
            </Button>
          </div>
        ) : list.length === 0 ? (
          <EmptyState icon={ActivityIcon} title={t("activity.empty")} description={t("activity.emptyDescription")} />
        ) : (
          <>
            <List list={list} now={new Date(events.dataUpdatedAt)} />
            {events.hasNextPage && (
              <Button variant="outline" loading={events.isFetchingNextPage} onClick={() => events.fetchNextPage()}>
                {t("activity.older")}
              </Button>
            )}
          </>
        )}
      </PageBody>
    </>
  );
}

function List({ list, now }: { list: ActivityEvent[]; now: Date }) {
  const { t } = useTranslation();
  return (
    <>
      <div className="hidden overflow-hidden rounded-xl border bg-card lg:block">
        <Table>
          <TableHeader className="bg-muted/40">
            <TableRow>
              <TableHead className="pl-4">{t("activity.event")}</TableHead>
              <TableHead>{t("activity.ip")}</TableHead>
              <TableHead className="pr-4 text-right">{t("activity.when")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {list.map((e) => (
              <TableRow key={e.id}>
                <TableCell className="w-full pl-4 whitespace-normal">
                  <Line event={e} />
                </TableCell>
                <TableCell className="font-mono text-sm text-muted-foreground">{e.ip}</TableCell>
                <TableCell className="pr-4 text-right text-muted-foreground">
                  <When at={e.at} now={now} />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <ul className="divide-y rounded-xl border bg-card lg:hidden" aria-label={t("activity.title")}>
        {list.map((e) => (
          <li key={e.id} className="space-y-1 p-3">
            <Line event={e} />
            <div className="pl-6 text-sm text-muted-foreground">
              {e.ip && <span className="font-mono">{e.ip}&emsp;</span>}
              <When at={e.at} now={now} />
            </div>
          </li>
        ))}
      </ul>
    </>
  );
}

/** What happened, led by its icon. */
function Line({ event: e }: { event: ActivityEvent }) {
  const { t } = useTranslation();
  const Icon = icons[e.kind];
  const name = ofShare(e.kind) ? e.shareName || t("activity.goneShare") : e.filePath || t("activity.goneFile");
  return (
    <div className="flex min-w-0 items-start gap-2">
      <Icon className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden />
      <span className="min-w-0 wrap-anywhere">
        {t(`activity.events.${e.kind}`, { name, who: e.detail })}
        {e.kind === "ended" && e.detail && <span className="text-muted-foreground"> ({t(`activity.reason.${e.detail}`)})</span>}
      </span>
    </div>
  );
}
