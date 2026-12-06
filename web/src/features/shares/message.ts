import type { Share } from "@/lib/api";

type T = (key: string, options?: Record<string, unknown>) => string;

/** A day in lang's words, short: "Sat, Dec 12". */
export const day = (at: string, lang: string) => new Date(at).toLocaleDateString(lang, { weekday: "short", day: "numeric", month: "short" });

/** The message "Copy both" copies: what is shared, for how long, the link, and the password when there is one. */
export function message(share: Pick<Share, "name" | "url" | "maxDownloads" | "expiresAt">, password: string, t: T, lang: string): string {
  const downloads = share.maxDownloads === null ? t("shares.unlimitedDownloads") : t("shares.nDownloads", { count: share.maxDownloads });
  const until = t("shares.until", { date: day(share.expiresAt, lang) });
  return [`${share.name}, ${downloads}, ${until}`, share.url, ...(password ? [t("shares.passwordLine", { password })] : [])].join("\n");
}
