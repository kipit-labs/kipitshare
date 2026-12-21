import { useTranslation } from "react-i18next";

// The invented share every section shows: one video, sent on a Friday for 7 days and 3 downloads, one of them used.
const GB = 1e9;
export const film = { name: "regatta-final-cut.mov", size: 14.2 * GB, max: 3, used: 1, ends: new Date("2026-06-19T18:00:00Z") };
export const password = "kiwi-moss-lamp-raft";
export const link = "share.example.com/d/q9Xc2LmA0vT7hKpR3sWbYe";
/** What a browser sends per request (KIPITSHARE_CHUNK_MAX's default). */
export const pieces = Math.ceil(film.size / (50 << 20));
/** Where the recipient's connection dropped. */
export const droppedAt = 8.9 * GB;

/** The page's words and numbers, in its language. */
export function useWords() {
  const { t, i18n } = useTranslation();
  const gb = new Intl.NumberFormat(i18n.language, { style: "unit", unit: "gigabyte", unitDisplay: "short", maximumFractionDigits: 1 });
  const day = new Intl.DateTimeFormat(i18n.language, {
    weekday: "short",
    day: "numeric",
    month: "short",
    hour: "numeric",
    minute: "2-digit",
    timeZone: "UTC", // the same page wherever it is built
  });
  return { t, lang: i18n.language, size: (n: number) => gb.format(n / GB), date: (d: Date) => day.format(d) };
}
