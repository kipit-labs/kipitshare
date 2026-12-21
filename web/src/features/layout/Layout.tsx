import { useQuery } from "@tanstack/react-query";
import { useErrorToast, useSignOut } from "@kipit-labs/accounts";
import { Activity, HardDrive, KeyRound, Library, LogOut, Settings, Share2, ShieldCheck, UserRound } from "lucide-react";
import { useEffect, useRef, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link, Outlet, useLocation } from "react-router";
import { AppShell, type AppShellGroup } from "@kipit-labs/kipitidy/app-shell";
import { DropdownMenuItem, DropdownMenuSeparator } from "@kipit-labs/kipitidy/dropdown-menu";
import { formatBytes } from "@kipit-labs/kipitidy/file-picker";
import { useSidebar } from "@kipit-labs/kipitidy/sidebar";
import { SidebarBrand } from "@kipit-labs/kipitidy/sidebar-brand";
import { SidebarUser } from "@kipit-labs/kipitidy/sidebar-user";

import { api, isAdmin, type Status } from "@/lib/api";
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
  const status = useQuery({ queryKey: ["status"], queryFn: api.status, refetchInterval: 15_000 });
  const locked = status.data?.lockedShares ?? 0;
  const nav: AppShellGroup[] = groups.map((g) => ({
    label: g.label && t(g.label),
    items: g.items
      .filter((i) => i.href !== "/admin" || isAdmin(me))
      .map(({ paths, label, ...i }) => ({
        ...i,
        label: t(label),
        current: path === i.href,
        active: under(path, paths),
        ...(i.href === "/shares" && locked > 0 && { badge: locked, badgeLabel: t("nav.locked", { count: locked }) }),
      })),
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
      footer={
        <>
          {status.data && <StatusLine status={status.data} />}
          <UserMenu />
        </>
      }
      header={
        <SidebarBrand
          logo={<img src="/icon.svg" alt="" className="rounded-[27%] dark:ring-1 dark:ring-white/25" />}
          name="kipitshare"
          version={__APP_VERSION__}
        />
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

/** What the instance holds and serves now: the active shares, the files, the volume's room with a bar. */
function StatusLine({ status: s }: { status: Status }) {
  const { t, i18n } = useTranslation();
  const used = s.bytes / (s.bytes + s.free || 1);
  return (
    <div role="status" className="space-y-2 px-2 pb-1 text-xs text-muted-foreground group-data-[collapsible=icon]:hidden">
      <p>
        {t("status.shares", { count: s.shares })} · {t("status.files", { count: s.files })}
      </p>
      <p className="flex items-center gap-1.5">
        <HardDrive className="size-3.5 shrink-0" aria-hidden />
        {t("status.room", { used: formatBytes(s.bytes, i18n.language), free: formatBytes(s.free, i18n.language) })}
      </p>
      <div className="h-1 overflow-hidden rounded-full bg-muted" aria-hidden>
        <div className="h-full rounded-full bg-primary" style={{ width: `${Math.min(100, used * 100)}%` }} />
      </div>
    </div>
  );
}

/** Who is signed in, at the bottom of the sidebar: their account, and signing out. */
function UserMenu() {
  const { t } = useTranslation();
  const me = useMe();
  const { setOpenMobile } = useSidebar();
  const signOut = useSignOut(useErrorToast()());
  return (
    <SidebarUser person={me} detail={me.email} label={t("nav.user", { name: me.name })}>
      <DropdownMenuItem asChild onSelect={() => setOpenMobile(false)}>
        <Link to="/settings">
          <UserRound aria-hidden />
          {t("nav.userAccount")}
        </Link>
      </DropdownMenuItem>
      <DropdownMenuSeparator />
      <DropdownMenuItem variant="destructive" onSelect={() => signOut.mutate()}>
        <LogOut aria-hidden />
        {t("nav.signOut")}
      </DropdownMenuItem>
    </SidebarUser>
  );
}

/** A page's content; kept so the account and admin pages sit as the others do. */
export function Page({ children }: { children: ReactNode }) {
  return <div className="space-y-6">{children}</div>;
}
