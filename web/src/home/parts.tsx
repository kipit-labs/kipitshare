import type { ReactNode } from "react";

import { useWords } from "./example";

/** The kit's dark: goes by a class; this page goes by the system. */
export const Mark = ({ className }: { className: string }) => (
  <img src="/icon.svg" alt="" className={`${className} ring-white/20 [@media(prefers-color-scheme:dark)]:ring-1`} />
);

/** The ways in, as large buttons: "Create an account" only where visitors may make one. */
export function Actions({ register }: { register: boolean }) {
  const { t } = useWords();
  const main = "rounded-full bg-cta px-6 py-3 font-semibold text-cta-ink hover:opacity-90";
  if (!register)
    return (
      <a href="/login" className={`inline-block ${main}`}>
        {t("home.signIn")}
      </a>
    );
  return (
    <div className="flex flex-wrap items-center gap-2">
      <a href="/register" className={main}>
        {t("home.createAccount")}
      </a>
      <a href="/login" className="rounded-full px-5 py-3 font-semibold hover:bg-current/10">
        {t("home.signIn")}
      </a>
    </div>
  );
}

/** Text on one side, a drawing of the app on the other; flip puts the drawing first from md. */
export function Section({ title, text, more, alt, flip, children }: { title: string; text: string; more: string; alt: string; flip?: boolean; children: ReactNode }) {
  return (
    <section className="mx-auto grid max-w-7xl items-center gap-10 px-4 py-14 sm:px-8 md:grid-cols-12 md:gap-8 md:py-18">
      <div className={flip ? "md:order-2 md:col-span-5 md:col-start-8" : "md:col-span-5"}>
        <h2 className="font-display text-[clamp(2rem,4vw,3.25rem)] leading-[1.02] font-bold tracking-[-0.03em] text-balance">{title}</h2>
        <div className="mt-5 space-y-4 text-lg leading-relaxed text-pretty text-soft">
          <p>{text}</p>
          <p>{more}</p>
        </div>
      </div>
      <figure role="img" aria-label={alt} className={flip ? "md:order-1 md:col-span-6" : "md:col-span-6 md:col-start-7"}>
        {children}
      </figure>
    </section>
  );
}
