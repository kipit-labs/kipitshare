import { ArrowDownToLine, Check, Eye, File, Files, FileVideo, FolderClosed, Lock } from "lucide-react";
import type { ReactNode } from "react";

import { relative } from "@/lib/when";

import { droppedAt, film, password, useWords } from "./example";
import { Actions, Section } from "./parts";

const card = "rounded-2xl border border-line bg-panel";

/** The New share form, filled in. */
export function Terms() {
  const { t } = useWords();
  return (
    <Section title={t("home.terms.title")} text={t("home.terms.text")} more={t("home.terms.later")} alt={t("home.terms.alt")}>
      <div className={`${card} space-y-6 p-5 sm:p-7`}>
        <Field label={t("shares.password")}>
          <span className="flex gap-2">
            <span className="min-w-0 flex-1 rounded-xl border border-line px-4 py-3 font-mono text-sm sm:text-base">{password}</span>
            <span className="rounded-xl border border-line px-4 py-3 text-sm font-semibold max-sm:hidden">{t("shares.generate")}</span>
          </span>
        </Field>
        <Field label={t("shares.maxDownloads")}>
          <Choice options={["1", "3", "10", t("shares.unlimited")]} picked={1} />
        </Field>
        <Field label={t("shares.endsIn")}>
          <Choice options={[1, 7, 30].map((count) => t("shares.days", { count }))} picked={1} />
        </Field>
        <div className="flex gap-3 border-t border-line pt-6">
          <span className="mt-0.5 grid size-5 shrink-0 place-items-center rounded bg-accent text-accent-ink">
            <Check className="size-3.5" strokeWidth={3} />
          </span>
          <span>
            <span className="block font-semibold">{t("shares.deleteOnEnd")}</span>
            <span className="text-sm text-soft">{t("shares.deleteOnEndHint")}</span>
          </span>
        </div>
      </div>
    </Section>
  );
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <div className="mb-2 text-sm font-semibold">{label}</div>
      {children}
    </div>
  );
}

function Choice({ options, picked }: { options: string[]; picked: number }) {
  return (
    <span className="flex rounded-xl bg-paper p-1 text-sm font-semibold">
      {options.map((o, i) => (
        <span key={o} className={`flex-1 rounded-lg px-2 py-2 text-center ${i === picked ? "bg-accent text-accent-ink" : "text-soft"}`}>
          {o}
        </span>
      ))}
    </span>
  );
}

/** The download page, and its download gone on after a cut. */
export function Recipient() {
  const { t, size, date } = useWords();
  const at = size(droppedAt);
  const done = `${((droppedAt / film.size) * 100).toFixed(1)}%`;
  return (
    <Section title={t("home.recipient.title")} text={t("home.recipient.text")} more={t("home.recipient.resume", { at })} alt={t("home.recipient.alt")} flip>
      <div className="mx-auto max-w-md space-y-4">
        <div className={`${card} space-y-5 p-6 sm:p-7`}>
          <div>
            <p className="text-sm text-soft">{t("home.recipient.shared")}</p>
            <p className="mt-1 font-display text-2xl font-bold tracking-tight">{film.name}</p>
          </div>
          <dl className="grid grid-cols-[auto_1fr] gap-x-5 gap-y-2 text-sm">
            <dt className="text-soft">{t("library.size")}</dt>
            <dd className="font-mono">{size(film.size)}</dd>
            <dt className="text-soft">{t("home.hero.left")}</dt>
            <dd>{film.max - film.used}</dd>
            <dt className="text-soft">{t("shares.ends")}</dt>
            <dd>{date(film.ends)}</dd>
          </dl>
          <div className="flex items-center justify-between rounded-xl border border-line px-4 py-3">
            <span className="font-mono tracking-widest">{"•".repeat(password.length)}</span>
            <Eye className="size-4 shrink-0 text-soft" />
          </div>
          <div className="flex items-center justify-center gap-2 rounded-xl bg-accent py-3 font-semibold text-accent-ink">
            <ArrowDownToLine className="size-4" />
            {t("home.recipient.button", { size: size(film.size) })}
          </div>
        </div>
        <div className={`${card} p-5`}>
          <div className="flex flex-wrap justify-between gap-x-4 text-sm">
            <span className="font-semibold">{t("home.recipient.resumed")}</span>
            <span className="text-soft tabular-nums">{t("home.recipient.progress", { at, size: size(film.size) })}</span>
          </div>
          <div className="relative mt-3 h-3 overflow-hidden rounded-full bg-paper">
            <div className="absolute inset-y-0 left-0 bg-accent" style={{ width: done }} />
            <div className="resuming absolute inset-y-0 right-0" style={{ left: `calc(${done} + 3px)` }} />
          </div>
        </div>
      </div>
    </Section>
  );
}

const DAY = 86_400_000;
const LOCKED_AFTER = 20;

/** The Shares page, two days after the video was sent. */
export function Watch() {
  const { t, lang } = useWords();
  const now = new Date(film.ends.getTime() - 5 * DAY);
  const when = (days: number) => relative(new Date(now.getTime() + days * DAY), now, lang);
  const of = (n: number, max: number) => t("shares.downloadsOf", { n, max });
  const ends = (days: number) => t("shares.endsAt", { when: when(days) });
  const active = { state: t("shares.states.active"), tone: "text-good" };
  const list = [
    { Icon: FileVideo, name: film.name, ...active, downloads: of(film.used, film.max), ends: ends(5) },
    { Icon: Files, name: t("home.watch.plans"), state: t("shares.ended.limit"), tone: "text-soft", downloads: of(5, 5), ends: t("shares.endedAt", { when: when(-1) }) },
    { Icon: File, name: t("home.watch.choir"), state: t("shares.states.locked"), tone: "text-bad", locked: true, downloads: of(0, 1), ends: t("home.watch.wrong", { count: LOCKED_AFTER }) },
    { Icon: FolderClosed, name: t("home.watch.photos"), ...active, downloads: t("shares.downloadsUnlimited", { count: 4 }), ends: ends(21) },
  ];
  return (
    <Section title={t("home.watch.title")} text={t("home.watch.text")} more={t("home.watch.lock")} alt={t("home.watch.alt")}>
      <ul className={`${card} divide-y divide-line`}>
        {list.map(({ Icon, name, state, tone, locked, downloads, ends }) => (
          <li key={name} className="flex items-start gap-4 p-4 sm:p-5">
            <Icon className="mt-0.5 size-6 shrink-0 text-accent" strokeWidth={1.5} />
            <div className="grid min-w-0 flex-1 gap-x-4 gap-y-1 text-sm grid-cols-[minmax(0,1fr)_auto]">
              <span className="truncate text-base font-semibold">{name}</span>
              <span className="tabular-nums text-right">{downloads}</span>
              <span className={`flex items-center gap-1.5 font-semibold ${tone}`}>
                {locked && <Lock className="size-3.5" />}
                {state}
              </span>
              <span className="text-soft text-right">{ends}</span>
            </div>
          </li>
        ))}
      </ul>
    </Section>
  );
}

export function Details() {
  const { t } = useWords();
  const list = [
    [t("home.details.folders.term"), t("home.details.folders.text")],
    [t("home.details.uploads.term"), t("home.details.uploads.text")],
    [t("home.details.disk.term"), t("home.details.disk.text")],
    [t("home.details.scripts.term"), t("home.details.scripts.text")],
  ];
  return (
    <section className="mx-auto max-w-7xl px-4 py-16 sm:px-8 md:py-24">
      <h2 className="max-w-[22ch] font-display text-[clamp(2rem,4vw,3.25rem)] leading-[1.02] font-bold tracking-[-0.03em] text-balance">
        {t("home.details.title")}
      </h2>
      <dl className="mt-12 grid gap-x-10 gap-y-10 sm:grid-cols-2 lg:grid-cols-4">
        {list.map(([term, text]) => (
          <div key={term} className="border-t-2 border-accent pt-4">
            <dt className="font-display text-xl font-bold tracking-tight">{term}</dt>
            <dd className="mt-2 leading-relaxed text-pretty text-soft">{text}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

export function Closing({ register }: { register: boolean }) {
  const { t } = useWords();
  return (
    <section className="bg-band text-band-ink [--focus:var(--band-ink)]">
      <div className="mx-auto max-w-7xl px-4 py-20 sm:px-8 md:py-28">
        <h2 className="max-w-[16ch] font-display text-[clamp(2.5rem,6vw,5rem)] leading-[0.95] font-bold tracking-[-0.035em] text-balance">
          {t("home.closing.title")}
        </h2>
        <p className="mt-5 mb-8 text-lg leading-relaxed">{register ? t("home.closing.register") : t("home.closing.signIn")}</p>
        <Actions register={register} />
      </div>
    </section>
  );
}
