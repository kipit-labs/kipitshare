import { Link2Off } from "lucide-react";
import { useEffect, useState } from "react";

import { browserLang, langs, words, type Lang } from "./i18n";

const names: Record<Lang, string> = { en: "English", fr: "Français" };

/** The page a share's link opens. Until shares exist (docs/design.md, Build order, phase 3) every link is the one 404
 * the server gives for unknown, ended, locked and missing shares alike. */
export function DownloadPage() {
  const [lang, setLang] = useState<Lang>(() => browserLang(navigator.languages ?? [navigator.language]));
  const w = words[lang];
  useEffect(() => {
    document.documentElement.lang = lang;
    document.title = `${w.gone} · kipitshare`;
  }, [lang, w]);
  return (
    <div className="mx-auto flex min-h-svh w-full max-w-md flex-col gap-6 px-5 pt-[max(1.5rem,env(safe-area-inset-top))] pb-[max(1.5rem,env(safe-area-inset-bottom))]">
      <p className="flex items-center gap-2 text-sm font-semibold">
        <img src="./icon.svg" alt="" className="size-5 rounded" />
        kipitshare
      </p>
      <main className="flex flex-1 flex-col justify-center gap-4">
        <span className="flex size-13 items-center justify-center rounded-xl bg-muted">
          <Link2Off className="size-6" aria-hidden />
        </span>
        <h1 className="font-heading text-2xl font-semibold tracking-tight">{w.gone}</h1>
        <p className="text-muted-foreground">{w.goneDescription}</p>
      </main>
      <nav aria-label={w.language} className="flex justify-center gap-4 text-sm">
        {langs.map((l) => (
          <button
            key={l}
            type="button"
            lang={l}
            aria-pressed={l === lang}
            onClick={() => setLang(l)}
            className="rounded-md px-2 py-1 text-muted-foreground hover:text-foreground aria-pressed:font-medium aria-pressed:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none"
          >
            {names[l]}
          </button>
        ))}
      </nav>
    </div>
  );
}
