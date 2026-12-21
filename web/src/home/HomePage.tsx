import { Closing, Details, Recipient, Terms, Watch } from "./sections";
import { Hero } from "./Hero";
import { Mark } from "./parts";
import { useWords } from "./example";

/** The homepage, shown at / to the signed out and prerendered: no script reaches the browser. register is whether
 * visitors may make an account here. */
export function HomePage({ register }: { register: boolean }) {
  const { t } = useWords();
  return (
    <>
      <main>
        <Hero register={register} />
        <Terms />
        <Recipient />
        <Watch />
        <Details />
        <Closing register={register} />
      </main>
      <footer className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-4 px-4 py-8 text-sm text-soft sm:px-8">
        <span className="flex items-center gap-2">
          <Mark className="size-5 rounded" />
          kipitshare
        </span>
        <a href="https://github.com/kipit-labs/kipitshare" className="rounded underline-offset-4 hover:text-ink hover:underline">
          {t("home.source")}
        </a>
      </footer>
    </>
  );
}
