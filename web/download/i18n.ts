// The download page's own words: a recipient has no account, so the language is the browser's, or the one they pick.
// shortcut: a plain table, not i18next, to keep the page small; move to i18next if it grows many strings.
export const words = {
  en: {
    gone: "This link doesn't work",
    goneDescription: "It may have ended, or the address may be incomplete. Ask the person who sent it for a new link.",
    language: "Language",
    password: "Password",
    show: "Show password",
    hide: "Hide password",
    download: "Download",
    left: (n: number) => (n === 1 ? "1 download left" : `${n} downloads left`),
    until: (date: string) => `Available until ${date}`,
    resume: "If the download stops, tap Download again: it picks up where it stopped.",
    wrong: "Wrong password.",
    tooMany: "Too many tries. Wait a minute, then try again.",
    busy: "The server is busy. Try again in a moment.",
    failed: "Something went wrong. Check your connection and try again.",
  },
  fr: {
    gone: "Ce lien ne fonctionne pas",
    goneDescription: "Il a peut-être expiré, ou l'adresse est incomplète. Demandez un nouveau lien à la personne qui l'a envoyé.",
    language: "Langue",
    password: "Mot de passe",
    show: "Afficher le mot de passe",
    hide: "Masquer le mot de passe",
    download: "Télécharger",
    left: (n: number) => (n <= 1 ? `${n} téléchargement restant` : `${n} téléchargements restants`),
    until: (date: string) => `Disponible jusqu'au ${date}`,
    resume: "Si le téléchargement s'arrête, touchez Télécharger à nouveau : il reprend là où il s'est arrêté.",
    wrong: "Mot de passe incorrect.",
    tooMany: "Trop d'essais. Attendez une minute, puis réessayez.",
    busy: "Le serveur est occupé. Réessayez dans un instant.",
    failed: "Une erreur s'est produite. Vérifiez votre connexion et réessayez.",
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

const UNITS = ["byte", "kilobyte", "megabyte", "gigabyte", "terabyte"] as const;

/** A size in lang's words, in powers of 1000 as the admin app writes them: "12.4 GB". */
export function size(n: number, lang: string): string {
  let i = 0;
  while (n >= 1000 && i < UNITS.length - 1) {
    n /= 1000;
    i++;
  }
  return new Intl.NumberFormat(lang, { style: "unit", unit: UNITS[i], unitDisplay: "short", maximumFractionDigits: 1 }).format(n);
}
