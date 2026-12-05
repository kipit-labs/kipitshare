import { Activity, KeyRound, Library, Settings, Share2, ShieldCheck } from "lucide-react";
import { useEffect, useRef, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link, Outlet, useLocation } from "react-router";
import { AppShell, type AppShellGroup } from "@kipit-labs/kipitidy/app-shell";

import { isAdmin } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { focusHeading } from "@/lib/focus";
import { setTitle } from "@/lib/title";

/** Each nav entry with the paths that are its pages; a path matches itself and what is under it. */
const groups = [
  {
    items: [
      { href: "/", icon: Library, label: "nav.library", paths: ["/"] },
      { href: "/shares", icon: Share2, label: "nav.shares", paths: ["/shares"] },
      { href: "/activity", icon: Activity, label: "nav.activity", paths: ["/activity"] },
      { href: "/tokens", icon: KeyRound, label: "nav.tokens", paths: ["/tokens"], tab: false },
    ],
  },
  {
    label: "nav.accounts",
    items: [
      { href: "/settings", icon: Settings, label: "nav.settings", paths: ["/settings"], tab: false },
      { href: "/admin", icon: ShieldCheck, label: "nav.admin", paths: ["/admin"], tab: false },
    ],
  },
];

const under = (path: string, paths: string[]) =>
  paths.some((p) => path === p || (p !== "/" && path.startsWith(p + "/")));

/**
 * The signed-in admin app: an icon rail from md, a full sidebar from lg, a bottom tab bar on phones (Library, Shares,
 * Activity, the rest under More).
 */
export function Layout() {
  const { t } = useTranslation();
  const path = useLocation().pathname;
  const me = useMe();
  const nav: AppShellGroup[] = groups.map((g) => ({
    label: g.label && t(g.label),
    items: g.items
      .filter((i) => i.href !== "/admin" || isAdmin(me))
      .map(({ paths, label, ...i }) => ({ ...i, label: t(label), current: path === i.href, active: under(path, paths) })),
  }));
  // The page names the tab; a page swapped in takes the focus to its heading, as a page load would leave it at the
  // top, so screen readers say where they are and the keyboard starts there.
  const item = groups.flatMap((g) => g.items).find((i) => under(path, i.paths));
  useEffect(() => setTitle(item ? t(item.label) : ""), [item, t]);
  const main = useRef<HTMLDivElement>(null);
  const first = useRef(true);
  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    focusHeading(main.current);
  }, [path]);
  return (
    <AppShell
      nav={nav}
      moreLabel={t("nav.more")}
      navLabel={t("nav.main")}
      skipLabel={t("nav.skip")}
      collapse="md"
      // Link, not NavLink: the shell sets aria-current itself, from `current` and `active`.
      renderLink={(item, children) => <Link to={item.href}>{children}</Link>}
      header={
        <span className="flex items-center gap-2 px-1 pt-1 font-heading text-lg font-semibold">
          <img src="/icon.svg" alt="" className="size-6 shrink-0 rounded-md" />
          <span className="group-data-[collapsible=icon]:hidden">kipitshare</span>
        </span>
      }
    >
      <div
        ref={main}
        className="mx-auto w-full max-w-6xl flex-1 px-4 pt-[max(1.5rem,env(safe-area-inset-top))] pb-8 lg:px-8 [&_h1]:outline-none"
      >
        <Outlet />
      </div>
    </AppShell>
  );
}

/** A page's content; kept so the account and admin pages sit as the others do. */
export function Page({ children }: { children: ReactNode }) {
  return <div className="space-y-6">{children}</div>;
}
