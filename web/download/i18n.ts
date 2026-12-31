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
    shared: "Someone shared a file with you",
    sharedMany: "Someone shared {n} files with you",
    files: "Files",
    open: "Open",
    downloadAll: "Download all",
    tar: "“Download all” gives one .tar file holding them all, to open on a computer. On a phone, download the files one by one.",
    size: "Size",
    left: "Downloads left",
    until: "Available until",
    unlocked: "Unlocked on this device",
    resume: "If the download stops, tap Download again: it picks up where it stopped.",
    noPassword: "No password needed for the next 6 hours.",
    check: "Check that the file arrived whole",
    checksums: "Checksums",
    copy: "Copy the checksum",
    copied: "Copied",
    notReady: "Not ready yet: a big file takes a few minutes. It will show here by itself.",
    howTo: "On your computer, type this, then a space, drag the downloaded file onto the window and press Enter:",
    same: "It must give the same letters and numbers (capitals don't matter). If not, download the file again.",
    checkMany: "From “Download all”, open the .tar first, then check the files in it.",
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
    shared: "On a partagé un fichier avec vous",
    sharedMany: "On a partagé {n} fichiers avec vous",
    files: "Fichiers",
    open: "Ouvrir",
    downloadAll: "Tout télécharger",
    tar: "« Tout télécharger » donne un seul fichier .tar qui les contient tous, à ouvrir sur un ordinateur. Sur un téléphone, téléchargez les fichiers un par un.",
    size: "Taille",
    left: "Téléchargements restants",
    until: "Disponible jusqu'au",
    unlocked: "Déverrouillé sur cet appareil",
    resume: "Si le téléchargement s'arrête, touchez Télécharger à nouveau : il reprend là où il s'est arrêté.",
    noPassword: "Plus besoin du mot de passe pendant 6 heures.",
    check: "Vérifier que le fichier est arrivé entier",
    checksums: "Sommes de contrôle",
    copy: "Copier la somme de contrôle",
    copied: "Copié",
    notReady: "Pas encore prête : il faut quelques minutes pour un gros fichier. Elle s'affichera ici toute seule.",
    howTo: "Sur votre ordinateur, tapez ceci, puis une espace, faites glisser le fichier téléchargé sur la fenêtre et appuyez sur Entrée :",
    same: "Vous devez obtenir les mêmes lettres et chiffres (les majuscules ne comptent pas). Sinon, téléchargez le fichier à nouveau.",
    checkMany: "Avec « Tout télécharger », ouvrez d'abord le .tar, puis vérifiez les fichiers qu'il contient.",
    wrong: "Mot de passe incorrect.",
    tooMany: "Trop d'essais. Attendez une minute, puis réessayez.",
    busy: "Le serveur est occupé. Réessayez dans un instant.",
    failed: "Une erreur s'est produite. Vérifiez votre connexion et réessayez.",
  },
} as const;

/** What the website's demo adds. */
export const demoWords = {
  en: {
    note: "This is a demo: the link works only in the browser that made it, while the demo stays open. On your own server, it works for anyone you send it to.",
    open: "Open the demo",
  },
  fr: {
    note: "C'est une démo : le lien ne marche que dans le navigateur qui l'a créé, tant que la démo reste ouverte. Sur votre propre serveur, il marche pour tous ceux à qui vous l'envoyez.",
    open: "Ouvrir la démo",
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
