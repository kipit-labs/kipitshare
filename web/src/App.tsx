import { useQuery } from "@tanstack/react-query";
import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { Navigate, Outlet, useLocation, useNavigate } from "react-router";
import {
  AcceptInvite,
  AccountsProvider,
  ConfirmEmail,
  ConnectAgent,
  ForgotPassword,
  LinkAccount,
  NewRecoveryCodes,
  Register,
  ResetPassword,
  SecondStep,
  Setup,
  SignIn,
  VerifyEmail,
} from "@kipit-labs/accounts";
import { Button } from "@kipit-labs/kipitidy/button";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";

import { isLanguage, setLanguage } from "@/i18n";
import { fetcher, pictureOf } from "@/lib/api";
import { authQuery, signedOutPaths } from "@/lib/auth";

import { AccountsLayout } from "./features/layout/TopBar";

/** Signed out, a page load of / is the homepage (web/home.go): the sign-in page has an address of its own. */
const paths = {
  signIn: "/login",
  audit: (email?: string) => `/admin/audit?${new URLSearchParams(email ? { email } : {})}`,
};
const onLanguage = (lng: string) => isLanguage(lng) && setLanguage(lng);

/** The accounts package's pages on kipitshare's router and requests; with a provider, it is the home one. */
export function App() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const auth = useQuery(authQuery).data;
  const home = auth?.oidc
    ? { name: new URL(auth.oidc).host, start: "/api/auth/oidc/start", account: auth.account }
    : undefined;
  return (
    <AccountsProvider
      appName="kipitshare"
      logo={
        <span className="flex items-center justify-center gap-2 font-heading text-lg font-semibold">
          <img src="/icon.svg" alt="" className="size-7" />
          kipitshare
        </span>
      }
      navigate={(href, options) =>
        // the audit log's filters are its query: they don't scroll the page
        void navigate(href, { ...options, preventScrollReset: href.split("?")[0] === window.location.pathname })
      }
      fetcher={fetcher}
      home={home}
      paths={paths}
      providers={false}
      usernames={false}
      agentScopes={{ read: t("agents.read"), write: t("agents.write") }}
      picture={pictureOf}
      page={AccountsLayout}
      onLanguage={onLanguage}
    >
      <Screen />
      <NewRecoveryCodes />
    </AccountsProvider>
  );
}

/** Shows the sign-in screen the auth state calls for, else the app. */
function Screen() {
  const { t } = useTranslation();
  const auth = useQuery(authQuery);
  const { pathname } = useLocation();
  const language = auth.data?.user?.language;
  // The account's language follows the user across devices.
  useEffect(() => {
    if (isLanguage(language)) setLanguage(language);
  }, [language]);
  usePageTitle(auth.data?.user ? undefined : ""); // signed out, the tab drops the name of the page left
  if (auth.isPending) return <Loading className="min-h-svh items-center" />;
  if (auth.isError || !auth.data)
    return (
      <div className="flex min-h-svh flex-col items-center justify-center gap-4 p-4 text-center">
        <p>{t("errors.network")}</p>
        <Button variant="outline" onClick={() => auth.refetch()}>
          {t("common.retry")}
        </Button>
      </div>
    );
  const { setupRequired, registrationOpen, mfa, user } = auth.data;
  // An emailed link works signed in too: it may be another account's, or the person's on a shared device.
  if (pathname === "/reset-password") return <ResetPassword />;
  if (pathname === "/verify-email") return <VerifyEmail />;
  if (pathname === "/confirm-email") return <ConfirmEmail />;
  if (pathname === "/invite") return <AcceptInvite />;
  if (!user) {
    if (setupRequired) return <Setup />;
    if (mfa?.length) return <SecondStep methods={mfa} />;
    if (pathname === "/link-account") return <LinkAccount />;
    if (pathname === "/forgot-password") return <ForgotPassword />;
    if (pathname === "/register" && registrationOpen) return <Register />;
    return <SignIn />;
  }
  if (pathname === "/connect-agent") return <ConnectAgent />;
  if (signedOutPaths.includes(pathname)) return <Navigate to="/" replace />;
  return <Outlet />;
}
