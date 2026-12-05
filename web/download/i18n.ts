// The download page's own words: a recipient has no account, so the language is the browser's, or the one they pick.
// shortcut: a plain table, not i18next, to keep the page small; move to i18next if it grows plurals or many strings.
export const words = {
  en: {
    gone: "This link doesn't work",
    goneDescription: "It may have ended, or the address may be incomplete. Ask the person who sent it for a new link.",
    language: "Language",
  },
  fr: {
    gone: "Ce lien ne fonctionne pas",
    goneDescription: "Il a peut-être expiré, ou l'adresse est incomplète. Demandez un nouveau lien à la personne qui l'a envoyé.",
    language: "Langue",
  },
} as const;

export type Lang = keyof typeof words;

export const langs = Object.keys(words) as Lang[];

/** The first of the browser's languages the page speaks, else English. */
export function browserLang(tags: readonly string[]): Lang {
  for (const tag of tags) {
    const base = tag.split("-")[0] as Lang;
    if (langs.includes(base)) return base;
  }
  return "en";
}
