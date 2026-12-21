import { createInstance } from "i18next";
import { renderToStaticMarkup } from "react-dom/server";
import { I18nextProvider } from "react-i18next";

import en from "@/locales/en.json";
import fr from "@/locales/fr.json";

import { HomePage } from "./HomePage";

const catalogs = { en, fr };

/** The homepage's files (scripts/prerender.mjs): one per language, and per whether visitors may make an account. */
export function pages(): { file: string; lang: string; title: string; description: string; body: string }[] {
  return Object.entries(catalogs).flatMap(([lang, translation]) => {
    // Not the app's instance: it reads the browser.
    const i18n = createInstance({ lng: lang, resources: { [lang]: { translation } }, initAsync: false, interpolation: { escapeValue: false } });
    void i18n.init();
    return [false, true].map((register) => ({
      file: `home.${lang}${register ? ".register" : ""}.html`,
      lang,
      ...translation.home.meta,
      body: renderToStaticMarkup(
        <I18nextProvider i18n={i18n}>
          <HomePage register={register} />
        </I18nextProvider>,
      ),
    }));
  });
}
