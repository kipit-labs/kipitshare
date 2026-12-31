import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { KeyRound, Plus } from "lucide-react";
import { useId, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { CopyField } from "@kipit-labs/kipitidy/copy-button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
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
import { PageBody } from "@kipit-labs/kipitidy/top-bar";

import { TopBar } from "@/features/layout/TopBar";
import { api, type NewToken, type Token } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { When } from "@/lib/ago";

/** The API tokens: scripts' keys to files, uploads, shares and the status. */
export function TokensPage() {
  const { t } = useTranslation();
  const tokens = useQuery({ queryKey: ["tokens"], queryFn: api.tokens });
  const list = tokens.data ?? [];
  return (
    <>
      <TopBar crumbs={[{ label: t("tokens.title") }]} actions={<NewTokenDialog />} />
      <PageBody className="max-w-3xl">
        {tokens.isPending ? (
          <Loading />
        ) : tokens.isError ? (
          <div className="space-y-2">
            <p>{errorMessage(tokens.error)}</p>
            <Button variant="outline" onClick={() => tokens.refetch()}>
              {t("common.retry")}
            </Button>
          </div>
        ) : list.length === 0 ? (
          <EmptyState icon={KeyRound} title={t("tokens.empty")} description={t("tokens.emptyDescription")} />
        ) : (
          <List list={list} now={new Date(tokens.dataUpdatedAt)} />
        )}
        <p className="text-sm text-muted-foreground">{t("tokens.scope")}</p>
      </PageBody>
    </>
  );
}

function List({ list, now }: { list: Token[]; now: Date }) {
  const { t } = useTranslation();
  return (
    <ul className="divide-y rounded-xl border bg-card" aria-label={t("tokens.title")}>
      {list.map((tok) => (
        <li key={tok.id} className="flex items-center gap-3 px-4 py-3">
          <div className="min-w-0 flex-1 text-sm text-muted-foreground">
            <div className="truncate text-base font-medium text-foreground">{tok.name}</div>
            <div className="flex flex-wrap gap-x-4">
              <span>
                {t("tokens.created")}: {tok.userName}, <When at={tok.createdAt} now={now} />
              </span>
              <span>
                {t("tokens.lastUsed")}: {tok.lastUsedAt ? <When at={tok.lastUsedAt} now={now} /> : t("tokens.never")}
              </span>
            </div>
          </div>
          <Revoke token={tok} />
        </li>
      ))}
    </ul>
  );
}

function Revoke({ token }: { token: Token }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const revoke = useMutation({
    mutationFn: () => api.revokeToken(token.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["tokens"] }),
  });
  return (
    <ConfirmDialog
      trigger={
        <Button variant="destructive" size="sm" loading={revoke.isPending} aria-label={t("tokens.revokeLabel", { name: token.name })}>
          {t("tokens.revoke")}
        </Button>
      }
      title={t("tokens.revokeTitle", { name: token.name })}
      description={t("tokens.revokeDescription")}
      confirmLabel={t("tokens.revoke")}
      destructive
      onConfirm={() => revoke.mutate()}
    />
  );
}

/** New token: a name, then the token, shown this once. */
function NewTokenDialog() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const field = useId();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [made, setMade] = useState<NewToken>();
  const create = useMutation({
    mutationFn: () => api.createToken(name),
    meta: { error: t("tokens.createFailed") },
    onSuccess: (tok) => {
      setMade(tok);
      void qc.invalidateQueries({ queryKey: ["tokens"] });
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate();
  };
  return (
    <ResponsiveSheet
      open={open}
      onOpenChange={(o) => {
        setOpen(o);
        if (!o) {
          setMade(undefined);
          setName("");
        }
      }}
    >
      <ResponsiveSheetTrigger asChild>
        <Button>
          <Plus />
          {t("tokens.new")}
        </Button>
      </ResponsiveSheetTrigger>
      <ResponsiveSheetContent>
        {made ? (
          <>
            <ResponsiveSheetHeader>
              <ResponsiveSheetTitle>{t("tokens.made")}</ResponsiveSheetTitle>
              <ResponsiveSheetDescription>{t("tokens.madeDescription")}</ResponsiveSheetDescription>
            </ResponsiveSheetHeader>
            <div className="space-y-1.5 px-4">
              <p className="text-sm font-medium">{made.name}</p>
              <CopyField value={made.secret} label={t("tokens.copy")} />
            </div>
            <ResponsiveSheetFooter>
              <Button onClick={() => setOpen(false)}>{t("shares.done")}</Button>
            </ResponsiveSheetFooter>
          </>
        ) : (
          <form onSubmit={submit} className="contents">
            <ResponsiveSheetHeader>
              <ResponsiveSheetTitle>{t("tokens.new")}</ResponsiveSheetTitle>
              <ResponsiveSheetDescription>{t("tokens.newDescription")}</ResponsiveSheetDescription>
            </ResponsiveSheetHeader>
            <div className="px-4">
              <FloatingInput
                id={field}
                label={t("tokens.name")}
                value={name}
                maxLength={64}
                required
                autoComplete="off"
                placeholder={t("tokens.namePlaceholder")}
                onChange={(e) => setName(e.target.value)}
              />
            </div>
            <ResponsiveSheetFooter>
              <Button type="submit" disabled={!name.trim()} loading={create.isPending}>
                {t("tokens.create")}
              </Button>
            </ResponsiveSheetFooter>
          </form>
        )}
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}
