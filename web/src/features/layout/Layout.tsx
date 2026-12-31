import { useQuery } from "@tanstack/react-query";
import { useErrorToast, useSignOut } from "@kipit-labs/accounts";
import { Activity, HardDrive, KeyRound, Library, LogOut, ScrollText, Share2, ShieldCheck, UserRound, type LucideIcon } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, Outlet, ScrollRestoration, useLocation } from "react-router";
import { AppShell, type AppShellGroup } from "@kipit-labs/kipitidy/app-shell";
import { DropdownMenuItem, DropdownMenuSeparator } from "@kipit-labs/kipitidy/dropdown-menu";
import { formatBytes } from "@kipit-labs/kipitidy/file-picker";
import { usePageFocus } from "@kipit-labs/kipitidy/page-focus";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";
import { useSidebar } from "@kipit-labs/kipitidy/sidebar";
import { SidebarBrand } from "@kipit-labs/kipitidy/sidebar-brand";
import { SidebarUser } from "@kipit-labs/kipitidy/sidebar-user";

import { DemoBanner } from "@/demo/DemoBanner";
import { api, isAdmin, pictureOf, type Status } from "@/lib/api";
import { useMe } from "@/lib/auth";

/** A nav entry; `tab: false` ones are under More on phones. */
type Item = { href: string; icon: LucideIcon; label: string; tab?: boolean };

/** The nav: the everyday pages, then what sets the app up and the admin's pages, each group folding under its label. */
const groups: { label?: string; admin?: boolean; items: Item[] }[] = [
  {
    items: [
      { href: "/", icon: Library, label: "nav.library" },
      { href: "/shares", icon: Share2, label: "nav.shares" },
      { href: "/activity", icon: Activity, label: "nav.activity" },
    ],
  },
  { label: "nav.settings", items: [{ href: "/tokens", icon: KeyRound, label: "nav.tokens", tab: false }] },
  {
    label: "nav.admin",
    admin: true,
    items: [
      { href: "/admin", icon: ShieldCheck, label: "nav.people", tab: false },
      { href: "/admin/audit", icon: ScrollText, label: "nav.audit", tab: false },
    ],
  },
];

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
  const nav: AppShellGroup[] = groups
    .filter((g) => !g.admin || isAdmin(me))
    .map((g) => ({
      ...(g.label && { label: t(g.label), fold: true }),
      items: g.items.map(({ label, ...i }) => ({
        ...i,
        label: t(label),
        current: path === i.href,
        ...(i.href === "/shares" && locked > 0 && { badge: locked, badgeLabel: t("nav.locked", { count: locked }) }),
      })),
    }));
  // The account is under the person's name.
  const title = path === "/settings" ? "nav.account" : groups.flatMap((g) => g.items).find((i) => i.href === path)?.label;
  usePageTitle(title ? t(title) : "");
  usePageFocus(path);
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
      {import.meta.env.MODE === "demo" && <DemoBanner />}
      <div className="flex-1">
        <Outlet />
      </div>
      {/* a page or a library folder opens at its top; back, forward and a reload return to where it was */}
      <ScrollRestoration />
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
        {t("status.shares", { count: s.shares })}&emsp;{t("status.files", { count: s.files })}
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
    <SidebarUser person={me} src={pictureOf(me)} detail={me.email} label={t("nav.user", { name: me.name })}>
      <DropdownMenuItem asChild onSelect={() => setOpenMobile(false)}>
        <Link to="/settings">
          <UserRound aria-hidden />
          {t("nav.account")}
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
