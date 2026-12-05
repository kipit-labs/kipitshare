import { describe, expect, it } from "vitest";

import { browserLang, size, words } from "./i18n";

describe("download page words", () => {
  it("speaks the browser's first language it knows", () => {
    expect(browserLang(["de-DE", "fr-CA", "en"])).toBe("fr");
    expect(browserLang(["de"])).toBe("en");
    expect(browserLang([])).toBe("en");
  });

  it("has every English word in French", () => {
    expect(Object.keys(words.fr).sort()).toEqual(Object.keys(words.en).sort());
  });

  it("counts what is left", () => {
    expect(words.en.left(1)).toBe("1 download left");
    expect(words.en.left(3)).toBe("3 downloads left");
    expect(words.fr.left(1)).toBe("1 téléchargement restant");
    expect(words.fr.left(2)).toBe("2 téléchargements restants");
  });

  it("writes sizes in powers of 1000", () => {
    expect(size(12_400_000_000, "en")).toBe("12.4 GB");
    expect(size(999, "en")).toBe("999 byte");
    expect(size(1_500_000, "fr")).toMatch(/^1,5\sMo$/); // a no-break space
  });
});
