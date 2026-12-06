import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { KeyRound, Plus } from "lucide-react";
import { useId, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { CopyField } from "@kipit-labs/kipitidy/copy-button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Input } from "@kipit-labs/kipitidy/input";
import { Label } from "@kipit-labs/kipitidy/label";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetFooter,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
  ResponsiveSheetTrigger,
} from "@kipit-labs/kipitidy/responsive-sheet";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kipit-labs/kipitidy/table";

import { api, type NewToken, type Token } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { When } from "@/lib/ago";

/** The API tokens: scripts' keys to files, uploads, shares and the status. A table on desktops, cards on phones. */
export function TokensPage() {
  const { t } = useTranslation();
  const tokens = useQuery({ queryKey: ["tokens"], queryFn: api.tokens });
  const list = tokens.data ?? [];
  return (
    <div className="space-y-6">
      <PageHeader title={t("tokens.title")} description={t("tokens.description")} actions={<NewTokenDialog />} />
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
    </div>
  );
}

function List({ list, now }: { list: Token[]; now: Date }) {
  const { t } = useTranslation();
  return (
    <>
      <Table className="hidden lg:table">
        <TableHeader>
          <TableRow>
            <TableHead>{t("tokens.name")}</TableHead>
            <TableHead>{t("tokens.createdBy")}</TableHead>
            <TableHead>{t("tokens.created")}</TableHead>
            <TableHead>{t("tokens.lastUsed")}</TableHead>
            <TableHead className="text-right">{t("library.actions")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {list.map((tok) => (
            <TableRow key={tok.id}>
              <TableCell className="font-medium">{tok.name}</TableCell>
              <TableCell>{tok.userName}</TableCell>
              <TableCell>
                <When at={tok.createdAt} now={now} />
              </TableCell>
              <TableCell>{tok.lastUsedAt ? <When at={tok.lastUsedAt} now={now} /> : t("tokens.never")}</TableCell>
              <TableCell className="text-right">
                <Revoke token={tok} />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <ul className="divide-y rounded-lg border lg:hidden" aria-label={t("tokens.title")}>
        {list.map((tok) => (
          <li key={tok.id} className="flex items-start gap-2 p-3">
            <div className="min-w-0 flex-1 space-y-0.5 text-sm text-muted-foreground">
              <div className="truncate text-base font-medium text-foreground">{tok.name}</div>
              <div>
                {tok.userName} · <When at={tok.createdAt} now={now} />
              </div>
              <div>
                {t("tokens.lastUsed")}: {tok.lastUsedAt ? <When at={tok.lastUsedAt} now={now} /> : t("tokens.never")}
              </div>
            </div>
            <Revoke token={tok} />
          </li>
        ))}
      </ul>
    </>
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
            <div className="space-y-1.5 px-4">
              <Label htmlFor={field}>{t("tokens.name")}</Label>
              <Input
                id={field}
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
