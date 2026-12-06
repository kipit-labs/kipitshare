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

  it("writes sizes in powers of 1000", () => {
    expect(size(12_400_000_000, "en")).toBe("12.4 GB");
    expect(size(999, "en")).toBe("999 byte");
    expect(size(1_500_000, "fr")).toMatch(/^1,5\sMo$/); // a no-break space
  });
});
