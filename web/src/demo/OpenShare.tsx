import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ExternalLink } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { CopyField } from "@kipit-labs/kipitidy/copy-button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@kipit-labs/kipitidy/dialog";
import { useState } from "react";

import { api, type Share } from "@/lib/api";

/** Opens a share's link in the demo's own page, whose server has it: a phone stops the one of a tab left behind. */
export function OpenShare({ share: s, labelled }: { share: Share; labelled?: boolean }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const password = useQuery({
    queryKey: ["sharePassword", s.id],
    queryFn: () => api.sharePassword(s.id),
    enabled: open && s.password && s.state !== "ended",
    staleTime: Infinity,
  }).data?.password;
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        setOpen(o);
        if (!o) for (const key of ["shares", "files", "status", "activity"]) void qc.invalidateQueries({ queryKey: [key] });
      }}
    >
      <DialogTrigger asChild>
        {labelled ? (
          <Button variant="outline" className="w-full">
            <ExternalLink />
            {t("demo.open")}
          </Button>
        ) : (
          <Button variant="ghost" size="icon-sm" aria-label={t("demo.openLabel", { name: s.name })}>
            <ExternalLink />
          </Button>
        )}
      </DialogTrigger>
      <DialogContent
        className="h-[90svh] grid-rows-[auto_auto_minmax(0,1fr)] gap-3 sm:max-w-lg"
        onOpenAutoFocus={(e) => {
          e.preventDefault(); // not in the frame, where Escape wouldn't close
          (e.currentTarget as HTMLElement).focus();
        }}
      >
        <DialogHeader>
          <DialogTitle>{t("demo.recipient")}</DialogTitle>
          <DialogDescription>{t("demo.recipientDescription")}</DialogDescription>
        </DialogHeader>
        <div className="space-y-1.5">
          {password && (
            <>
              <p className="text-muted-foreground">{t("shares.password")}</p>
              <CopyField value={password} label={t("shares.copyPassword")} />
            </>
          )}
        </div>
        <iframe src={s.url} title={t("demo.recipient")} className="size-full rounded-lg border" />
      </DialogContent>
    </Dialog>
  );
}
