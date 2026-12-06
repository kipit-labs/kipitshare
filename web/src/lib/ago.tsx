import { useTranslation } from "react-i18next";

import { dateTime, relative } from "./when";

/** A time relative to now, in the page's language; the date and time in its title. */
export function When({ at, now }: { at: string; now: Date }) {
  const { i18n } = useTranslation();
  const d = new Date(at);
  return (
    <time dateTime={at} title={dateTime(d, i18n.language)}>
      {relative(d, now, i18n.language)}
    </time>
  );
}
