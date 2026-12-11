const units: [Intl.RelativeTimeFormatUnit, number][] = [
  ["year", 365 * 86_400_000],
  ["month", 30 * 86_400_000],
  ["day", 86_400_000],
  ["hour", 3_600_000],
  ["minute", 60_000],
];

/** When, from now, in words of lang: "in 3 days", "2 hours ago", "now" under a minute. */
export function relative(when: Date, now: Date, lang: string): string {
  const diff = when.getTime() - now.getTime();
  const rtf = new Intl.RelativeTimeFormat(lang, { numeric: "auto" });
  for (const [unit, ms] of units) if (Math.abs(diff) >= ms) return rtf.format(Math.round(diff / ms), unit);
  return rtf.format(0, "second");
}

/** A date and time in words of lang, e.g. for a tooltip. */
export const dateTime = (when: Date, lang: string) => when.toLocaleString(lang, { dateStyle: "medium", timeStyle: "short" });

/** How long, in the two largest units of lang: "1 hr, 5 min", "40 sec". */
export function duration(ms: number, lang: string): string {
  const parts: [Intl.NumberFormatOptions["unit"], number][] = [
    ["hour", Math.floor(ms / 3_600_000)],
    ["minute", Math.floor(ms / 60_000) % 60],
    ["second", Math.floor(ms / 1000) % 60],
  ];
  const first = parts.findIndex(([, n]) => n > 0);
  if (first < 0) return new Intl.NumberFormat(lang, { style: "unit", unit: "second", unitDisplay: "short" }).format(0);
  return parts
    .slice(first, first + 2)
    .filter(([, n]) => n > 0)
    .map(([unit, n]) => new Intl.NumberFormat(lang, { style: "unit", unit, unitDisplay: "short" }).format(n))
    .join(", ");
}
