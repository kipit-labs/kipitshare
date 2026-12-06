import { CircleCheck, Download, Eye, EyeOff, File, Link2Off } from "lucide-react";
import { useEffect, useId, useState, type FormEvent } from "react";
// The kit's button styles and input, not its Button: that one brings tooltips, too heavy for the page's budget.
import { buttonVariants } from "@kipit-labs/kipitidy/button";
import { Input } from "@kipit-labs/kipitidy/input";

import { browserLang, langs, size, words, type Lang } from "./i18n";

const names: Record<Lang, string> = { en: "English", fr: "Français" };

/** What the server says the page shows: GET /d/{id}/info. */
type Info = { name: string; size: number; downloadsLeft: number | null; expiresAt: string; password: boolean; unlocked: boolean };

type Problem = "wrong" | "tooMany" | "busy" | "failed";

// The share's id is the link's last segment: /d/{id}.
const id = location.pathname.split("/")[2] ?? "";
const base = `/d/${encodeURIComponent(id)}`;

/** The page a share's link opens: the share's card, its password, the download; or, for anything the server won't
 * serve (unknown, ended, locked, missing alike), the one page saying the link doesn't work. */
export function DownloadPage() {
  const [lang, setLang] = useState<Lang>(() => browserLang(navigator.languages ?? [navigator.language]));
  const w = words[lang];
  const [info, setInfo] = useState<Info | null>();
  useEffect(() => {
    fetch(`${base}/info`)
      .then((r) => (r.ok ? r.json() : null))
      .then(setInfo, () => setInfo(null));
  }, []);
  useEffect(() => {
    document.documentElement.lang = lang;
    document.title = info ? `${info.name} · kipitshare` : info === null ? `${w.gone} · kipitshare` : "kipitshare";
  }, [lang, w, info]);

  return (
    <div className="mx-auto flex min-h-svh w-full max-w-md flex-col gap-6 px-5 pt-[max(1.5rem,env(safe-area-inset-top))] pb-[max(1.5rem,env(safe-area-inset-bottom))]">
      <p className="flex items-center gap-2 text-sm font-semibold">
        <img src="./icon.svg" alt="" className="size-5 rounded" />
        kipitshare
      </p>
      <main className="flex flex-1 flex-col justify-center gap-4">
        {info === null ? (
          <>
            <span className="flex size-13 items-center justify-center rounded-xl bg-muted">
              <Link2Off className="size-6" aria-hidden />
            </span>
            <h1 className="font-heading text-2xl font-semibold tracking-tight">{w.gone}</h1>
            <p className="text-muted-foreground">{w.goneDescription}</p>
          </>
        ) : (
          info && <Card info={info} lang={lang} onGone={() => setInfo(null)} />
        )}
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

function Card({ info, lang, onGone }: { info: Info; lang: Lang; onGone: () => void }) {
  const w = words[lang];
  const field = useId();
  const [unlocked, setUnlocked] = useState(info.unlocked);
  const [password, setPassword] = useState("");
  const [shown, setShown] = useState(false);
  const [problem, setProblem] = useState<Problem>();
  const [busy, setBusy] = useState(false);
  const until = new Date(info.expiresAt).toLocaleString(lang, {
    weekday: "short",
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
  });
  const label = `${w.download} ${size(info.size, lang)}`;

  const unlock = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setProblem(undefined);
    try {
      const r = await fetch(`${base}/unlock`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ password }),
      });
      if (r.status === 404) return onGone();
      if (!r.ok) return setProblem(({ 401: "wrong", 429: "tooMany", 503: "busy" } as const)[r.status as 401] ?? "failed");
      setUnlocked(true);
      location.assign(`${base}/file`); // an attachment: the page stays
    } catch {
      setProblem("failed");
    } finally {
      setBusy(false);
    }
  };

  return (
    <section aria-labelledby={`${field}-name`} className="space-y-4 rounded-xl border bg-card p-6 shadow-sm">
      <span className="flex size-13 items-center justify-center rounded-xl bg-muted">
        <File className="size-6" aria-hidden />
      </span>
      <div className="space-y-1.5">
        <p className="text-sm text-muted-foreground">{w.shared}</p>
        <h1 id={`${field}-name`} className="font-heading text-2xl leading-tight font-semibold tracking-tight break-words">
          {info.name}
        </h1>
      </div>
      <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-2 text-sm">
        <dt className="text-muted-foreground">{w.size}</dt>
        <dd className="font-mono">{size(info.size, lang)}</dd>
        {info.downloadsLeft !== null && (
          <>
            <dt className="text-muted-foreground">{w.left}</dt>
            <dd>{info.downloadsLeft}</dd>
          </>
        )}
        <dt className="text-muted-foreground">{w.until}</dt>
        <dd>{until}</dd>
      </dl>
      {unlocked ? (
        <div className="space-y-4">
          <p role="status" className="flex items-center gap-2 text-sm font-medium">
            <CircleCheck className="size-4" aria-hidden />
            {w.unlocked}
          </p>
          <a href={`${base}/file`} className={buttonVariants({ size: "lg", className: "w-full" })}>
            <Download />
            {label}
          </a>
          <p className="text-sm text-muted-foreground">{info.password ? `${w.resume} ${w.noPassword}` : w.resume}</p>
        </div>
      ) : (
        <form onSubmit={unlock} className="space-y-3">
          {info.password && (
            <div className="space-y-1.5">
              <label htmlFor={field} className="text-sm font-medium">
                {w.password}
              </label>
              <div className="relative">
                <Input
                  id={field}
                  className="h-10 pr-10"
                  type={shown ? "text" : "password"}
                  autoComplete="off"
                  autoCapitalize="none"
                  spellCheck={false}
                  required
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  aria-invalid={problem === "wrong" || undefined}
                  aria-describedby={problem ? `${field}-problem` : undefined}
                />
                <button
                  type="button"
                  aria-label={shown ? w.hide : w.show}
                  aria-pressed={shown}
                  onClick={() => setShown(!shown)}
                  className={buttonVariants({ variant: "ghost", size: "icon-sm", className: "absolute top-1/2 right-1 -translate-y-1/2" })}
                >
                  {shown ? <EyeOff /> : <Eye />}
                </button>
              </div>
            </div>
          )}
          {problem && (
            <p id={`${field}-problem`} role="alert" className="text-sm text-destructive">
              {w[problem]}
            </p>
          )}
          <button type="submit" disabled={busy} className={buttonVariants({ size: "lg", className: "w-full" })}>
            <Download />
            {label}
          </button>
        </form>
      )}
    </section>
  );
}
