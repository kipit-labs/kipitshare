import type { LucideIcon } from "lucide-react";
import { useTranslation } from "react-i18next";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";

/** A page of the admin app still to be built (docs/design.md, Build order): its title and what it will hold. */
export function Soon({ page, icon }: { page: "library" | "shares" | "activity" | "tokens"; icon: LucideIcon }) {
  const { t } = useTranslation();
  return (
    <div className="space-y-6">
      <PageHeader title={t(`${page}.title`)} description={t(`${page}.description`)} />
      <EmptyState icon={icon} title={t(`${page}.empty`)} description={t(`${page}.emptyDescription`)} />
    </div>
  );
}
