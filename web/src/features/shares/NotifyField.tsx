import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { CheckboxField } from "@kipit-labs/kipitidy/checkbox-field";

import { authQuery, useMe } from "@/lib/auth";

/** The choice to get an email at each finished download of one's share; nothing on a server that sends no email. */
export function NotifyField(props: { checked: boolean; onCheckedChange: (on: boolean) => void }) {
  const { t } = useTranslation();
  const { email } = useMe();
  if (!useQuery(authQuery).data?.emailEnabled) return null;
  return <CheckboxField label={t("shares.notify")} description={<span className="wrap-anywhere">{t("shares.notifyHint", { email })}</span>} {...props} />;
}
