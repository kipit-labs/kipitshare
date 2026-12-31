import type { ComponentProps } from "react";
import type { AccountsPageParts } from "@kipit-labs/accounts";
import { useTranslation } from "react-i18next";
import { TopBar as KitTopBar, PageBody } from "@kipit-labs/kipitidy/top-bar";

/** The kit's top bar with the app's sidebar button: from md only, phones have the tab bar. */
export function TopBar(props: ComponentProps<typeof KitTopBar>) {
  const { t } = useTranslation();
  return <KitTopBar trigger="md" triggerLabel={t("nav.sidebar")} {...props} />;
}

/** How the accounts package lays out its signed-in pages (account, people, audit log): its title in the bar, its
 * description opening the body. */
export function AccountsLayout({ title, description, actions, children }: AccountsPageParts) {
  return (
    <>
      <TopBar crumbs={[{ label: title }]} actions={actions} />
      <PageBody>
        {description && <p className="text-sm text-muted-foreground">{description}</p>}
        {children}
      </PageBody>
    </>
  );
}
