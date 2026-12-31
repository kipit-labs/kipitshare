import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Ban, BarChart3, Check, Copy, Ellipsis, KeyRound, Pencil } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@kipit-labs/kipitidy/dropdown-menu";

import { api, isAdmin, type Share } from "@/lib/api";
import { useMe } from "@/lib/auth";

import { EditShareDialog } from "./EditShare";
import { SentDialog } from "./NewShare";
import { RecapDialog } from "./Recap";

/** Whether a share can still be changed: not revoked, its files not deleted. */
const editable = (s: Share) => s.state !== "ended" || s.endReason === "limit" || s.endReason === "expired";

/** A share's Copy link button, and the menu of its other actions, each opening its dialog. */
export function ShareActions({ share: s, now }: { share: Share; now: Date }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const me = useMe();
  const [dialog, setDialog] = useState<"recap" | "edit" | "sent" | "revoke">();
  const close = () => setDialog(undefined);
  const revoke = useMutation({
    mutationFn: () => api.revokeShare(s.id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["shares"] });
      void qc.invalidateQueries({ queryKey: ["files"] });
      void qc.invalidateQueries({ queryKey: ["status"] });
    },
  });
  const mine = s.createdBy === me.id || isAdmin(me);
  const on = s.state !== "ended";
  return (
    <span className="inline-flex shrink-0 items-center gap-1">
      <CopyLink share={s} />
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button variant="ghost" size="icon-sm" loading={revoke.isPending} aria-label={t("shares.actionsFor", { name: s.name })}>
            <Ellipsis />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem onSelect={() => setDialog("recap")}>
            <BarChart3 />
            {t("shares.recap.menu")}
          </DropdownMenuItem>
          {mine && editable(s) && (
            <DropdownMenuItem onSelect={() => setDialog("edit")}>
              <Pencil />
              {t("shares.edit.menu")}
            </DropdownMenuItem>
          )}
          {mine && on && s.password && (
            <DropdownMenuItem onSelect={() => setDialog("sent")}>
              <KeyRound />
              {t("shares.showPassword")}
            </DropdownMenuItem>
          )}
          {on && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem variant="destructive" onSelect={() => setDialog("revoke")}>
                <Ban />
                {t("shares.revoke")}
              </DropdownMenuItem>
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      <RecapDialog share={s} now={now} open={dialog === "recap"} onOpenChange={close} />
      <EditShareDialog share={s} now={now} open={dialog === "edit"} onOpenChange={close} />
      <SentDialog share={s} open={dialog === "sent"} onOpenChange={close} />
      <ConfirmDialog
        open={dialog === "revoke"}
        onOpenChange={close}
        title={t("shares.revokeTitle", { name: s.name })}
        description={t("shares.revokeDescription")}
        confirmLabel={t("shares.revoke")}
        destructive
        onConfirm={() => revoke.mutate()}
      />
    </span>
  );
}

function CopyLink({ share: s }: { share: Share }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  return (
    <Button
      variant="outline"
      size="sm"
      aria-label={t("shares.copyLink", { name: s.name })}
      onClick={() => {
        void navigator.clipboard.writeText(s.url);
        setCopied(true);
        setTimeout(() => setCopied(false), 1500);
      }}
    >
      {copied ? <Check /> : <Copy />}
      {t("shares.copy")}
    </Button>
  );
}
