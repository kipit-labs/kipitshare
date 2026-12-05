import { describe, expect, it } from "vitest";

import { browserLang, words } from "./i18n";

describe("download page words", () => {
  it("speaks the browser's first language it knows", () => {
    expect(browserLang(["de-DE", "fr-CA", "en"])).toBe("fr");
    expect(browserLang(["de"])).toBe("en");
    expect(browserLang([])).toBe("en");
  });

  it("has every English word in French", () => {
    expect(Object.keys(words.fr).sort()).toEqual(Object.keys(words.en).sort());
  });
});
