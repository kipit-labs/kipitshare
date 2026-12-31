import { demoWords, type Lang } from "./i18n";

/** Says what a link of the website's demo is worth; gone, on a page of its own, leads to the demo. */
export function DemoNote({ lang, gone }: { lang: Lang; gone: boolean }) {
  if (window !== window.top) return null; // inside the demo, which says it itself (OpenShare)
  return (
    <p className="rounded-lg bg-muted px-3 py-2.5 text-sm text-muted-foreground">
      {demoWords[lang].note}{" "}
      {gone && (
        <a href={`${import.meta.env.BASE_URL}../?lang=${lang}`} className="font-medium text-foreground underline underline-offset-4">
          {demoWords[lang].open}
        </a>
      )}
    </p>
  );
}
