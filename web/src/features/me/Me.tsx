import { AccountPage, Setting } from "@kipit-labs/accounts";
import { useTranslation } from "react-i18next";
import { ThemeSelect } from "@kipit-labs/kipitidy/theme-select";

/** The account: profile, language and theme, password, passkeys and second factors, sessions, sign-out, deletion. */
export function Me() {
  const { t } = useTranslation();
  return (
    <AccountPage
      profile={
        <Setting label={t("theme.theme")}>
          <ThemeSelect
            size="sm"
            labels={{ theme: t("theme.theme"), light: t("theme.light"), dark: t("theme.dark"), system: t("theme.system") }}
          />
        </Setting>
      }
    />
  );
}
