import { Check, CircleCheck, Copy, Download, Eye, EyeOff, File, Files, Link2Off } from "lucide-react";
import { useEffect, useId, useState, type FormEvent } from "react";
// The kit's button styles and input, not its Button: that one brings tooltips, too heavy for the page's budget.
import { buttonVariants } from "@kipit-labs/kipitidy/button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";

import { save } from "../src/demo/save";
import { DemoNote } from "./DemoNote";
import { browserLang, langs, size, words, type Lang } from "./i18n";

const names: Record<Lang, string> = { en: "English", fr: "Français" };

/** What the server says the page shows: GET /d/{id}/info. size is all the files', files (once unlocked) each of a share
 * of several. A sha256 is there once unlocked and computed. */
type Info = {
  name: string;
  size: number;
  count: number;
  files?: { name: string; size: number; sha256?: string }[];
  sha256?: string;
  downloadsLeft: number | null;
  expiresAt: string;
  password: boolean;
  unlocked: boolean;
};

type Problem = "wrong" | "tooMany" | "busy" | "failed";

// The share's id follows the page's own folder, /d/ or the demo's: /d/{id}.
const id = location.pathname.slice(import.meta.env.BASE_URL.length).split("/")[0];
const base = `${import.meta.env.BASE_URL}${encodeURIComponent(id)}`;
/** The demo shows its page in the language its visitor picked. */
const demoLang = import.meta.env.MODE === "demo" ? [localStorage.getItem("lang") ?? ""] : [];
/** Goes to the file, an attachment: the page stays. The demo's needs the page's help. */
const take = (url: string) => (import.meta.env.MODE === "demo" ? void save(url) : location.assign(url));

/** The page a share's link opens: the share's card, its password, the download; or, for anything the server won't
 * serve (unknown, ended, locked, missing alike), the one page saying the link doesn't work. */
export function DownloadPage() {
  const [lang, setLang] = useState<Lang>(() => browserLang([...demoLang, ...(navigator.languages ?? [navigator.language])]));
  const w = words[lang];
  const [info, setInfo] = useState<Info | null>();
  const load = () =>
    fetch(`${base}/info`)
      .then((r) => (r.ok ? r.json() : null))
      .then(setInfo, () => setInfo(null));
  useEffect(() => {
    void load();
  }, []);
  // As load, but one that fails leaves the page as it is.
  const refresh = () =>
    fetch(`${base}/info`)
      .then((r) => (r.ok ? r.json() : undefined))
      .then((now) => now && setInfo(now), () => {});
  // The server computes a big file's checksum in the background: asked again until it is there.
  const pending = !!info?.unlocked && sums(info).some((f) => !f.sha256);
  useEffect(() => {
    if (!pending) return;
    const again = setInterval(refresh, 5000);
    return () => clearInterval(again);
  }, [pending]);
  useEffect(() => {
    document.documentElement.lang = lang;
    document.title = info ? info.name : info === null ? w.gone : "kipitshare";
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
          info && <Card info={info} lang={lang} onGone={() => setInfo(null)} onUnlocked={info.count > 1 ? load : refresh} />
        )}
      </main>
      {import.meta.env.MODE === "demo" && <DemoNote lang={lang} gone={info === null} />}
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

/** The files of a share, each with its checksum. */
const sums = (info: Info) => info.files ?? [{ name: info.name, sha256: info.sha256 }];

function Card({ info, lang, onGone, onUnlocked }: { info: Info; lang: Lang; onGone: () => void; onUnlocked: () => Promise<void> }) {
  const w = words[lang];
  const field = useId();
  const [opened, setUnlocked] = useState(false);
  const unlocked = opened || info.unlocked; // a share of several is unlocked by loading its info again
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
  const many = info.count > 1;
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
      if (many) return void (await onUnlocked()); // the list of files, to take all or one
      setUnlocked(true);
      await onUnlocked(); // before the download: a page going to a file drops its requests
      take(`${base}/file`);
    } catch {
      setProblem("failed");
    } finally {
      setBusy(false);
    }
  };

  return (
    <section aria-labelledby={`${field}-name`} className="space-y-4 rounded-xl border bg-card p-6 shadow-sm">
      <span className="flex size-13 items-center justify-center rounded-xl bg-muted">
        {many ? <Files className="size-6" aria-hidden /> : <File className="size-6" aria-hidden />}
      </span>
      <div className="space-y-1.5">
        <p className="text-sm text-muted-foreground">{many ? w.sharedMany.replace("{n}", String(info.count)) : w.shared}</p>
        <h1 id={`${field}-name`} className="font-heading text-2xl leading-tight font-semibold tracking-tight break-words">
          {info.name}
        </h1>
      </div>
      <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-2 text-sm">
        <dt className="text-muted-foreground">{w.size}</dt>
        <dd className="font-mono">{size(info.size, lang)}</dd>
        {many && (
          <>
            <dt className="text-muted-foreground">{w.files}</dt>
            <dd>{info.count}</dd>
          </>
        )}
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
            {many ? `${w.downloadAll} ${size(info.size, lang)}` : label}
          </a>
          {many && <p className="text-sm text-muted-foreground">{w.tar}</p>}
          <p className="text-sm text-muted-foreground">{info.password ? `${w.resume} ${w.noPassword}` : w.resume}</p>
          {info.files && (
            <ul aria-label={w.files} className="divide-y rounded-lg border text-sm">
              {info.files.map((f, i) => (
                <li key={f.name}>
                  <a href={`${base}/files/${i}`} className="flex items-center gap-3 px-3 py-2.5 hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none">
                    <Download className="size-4 shrink-0" aria-hidden />
                    <span className="min-w-0 flex-1 break-all">{f.name}</span>
                    <span className="shrink-0 font-mono text-muted-foreground">{size(f.size, lang)}</span>
                  </a>
                </li>
              ))}
            </ul>
          )}
          {info.unlocked && <Checksums info={info} lang={lang} />}
        </div>
      ) : (
        <form onSubmit={unlock} className="space-y-3">
          {info.password && (
            <div className="relative">
              <FloatingInput
                id={field}
                label={w.password}
                inputClassName="pr-12"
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
                className={buttonVariants({ variant: "ghost", size: "icon", className: "absolute top-1/2 right-2 -translate-y-1/2" })}
              >
                {shown ? <EyeOff /> : <Eye />}
              </button>
            </div>
          )}
          {problem && (
            <p id={`${field}-problem`} role="alert" className="text-sm text-destructive">
              {w[problem]}
            </p>
          )}
          <button type="submit" disabled={busy} className={buttonVariants({ size: "lg", className: "w-full" })}>
            <Download />
            {many ? w.open : label}
          </button>
        </form>
      )}
    </section>
  );
}

// Each ends where the file goes, dropped onto the window: a file's name typed into a shell could run something.
const commands = [
  ["Windows (PowerShell)", "Get-FileHash -LiteralPath"],
  ["macOS (Terminal)", "shasum -a 256"],
  ["Linux", "sha256sum"],
] as const;

/** How to tell that the file arrived whole: each file's SHA-256, and the command that gives the one received. */
function Checksums({ info, lang }: { info: Info; lang: Lang }) {
  const w = words[lang];
  const files = sums(info);
  const many = files.length > 1;
  return (
    <details className="rounded-lg border px-3 py-2.5 text-sm">
      <summary className="cursor-pointer font-medium focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none">{w.check}</summary>
      <div className="mt-3 space-y-3">
        <ul aria-label={w.checksums} className="space-y-3">
          {files.map((f) => (
            <li key={f.name}>
              <p className="break-all text-muted-foreground">{many ? f.name : "SHA-256"}</p>
              {f.sha256 ? <Sum value={f.sha256} label={many ? `${w.copy} (${f.name})` : w.copy} copied={w.copied} /> : <p>{w.notReady}</p>}
            </li>
          ))}
        </ul>
        <p>{w.howTo}</p>
        <dl className="space-y-1.5">
          {commands.map(([system, command]) => (
            <div key={system}>
              <dt className="text-muted-foreground">{system}</dt>
              <dd className="font-mono select-all">{command}</dd>
            </div>
          ))}
        </dl>
        <p>{many ? `${w.same} ${w.checkMany}` : w.same}</p>
      </div>
    </details>
  );
}

function Sum({ value, label, copied }: { value: string; label: string; copied: string }) {
  const [done, setDone] = useState(false);
  const copy = () =>
    navigator.clipboard.writeText(value).then(
      () => {
        setDone(true);
        setTimeout(() => setDone(false), 1500);
      },
      () => {}, // refused: the text is there to select
    );
  return (
    <div className="flex items-center gap-1">
      <code className="min-w-0 flex-1 font-mono break-all select-all">{value}</code>
      {/* a page over plain http has no clipboard */}
      {navigator.clipboard && (
        <button type="button" aria-label={done ? copied : label} onClick={copy} className={buttonVariants({ variant: "ghost", size: "icon" })}>
          {done ? <Check /> : <Copy />}
        </button>
      )}
    </div>
  );
}
