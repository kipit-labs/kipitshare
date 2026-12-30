import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";

import { api, type LibraryFile } from "@/lib/api";

import type { Folder as Dir } from "./group";

/** Delete removes a file, or a folder with every file under it, once confirmed. It is a button, or with open the dialog
 * alone, for a menu. */
export function Delete({
  file,
  folder,
  open,
  onOpenChange,
}: {
  file?: LibraryFile;
  folder?: Dir;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
}) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const name = file?.path ?? folder!.path;
  const del = useMutation({
    mutationFn: () => (file ? api.deleteFile(file.id) : api.deleteFolder(folder!.path)),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["files"] }),
  });
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      trigger={open === undefined && (
        <Button
          variant="ghost"
          size="icon-sm"
          className="text-destructive hover:bg-destructive/10 hover:text-destructive"
          aria-label={t("library.deleteLabel", { name })}
          loading={del.isPending}
        >
          <Trash2 />
        </Button>
      )}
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
