import { describe, expect, it } from "vitest";

import { generatePassword, passwordAlphabet } from "./password";

describe("generatePassword", () => {
  it("makes 4 words from a list of 256 distinct ones", () => {
    const { words } = passwordAlphabet;
    expect(new Set(words).size).toBe(words.length);
    expect(words.length).toBeGreaterThanOrEqual(256);
    for (let i = 0; i < 50; i++) {
      const p = generatePassword("words").split("-");
      expect(p).toHaveLength(4);
      for (const w of p) expect(words).toContain(w);
    }
  });

  it("makes 12 characters with no look-alikes", () => {
    for (let i = 0; i < 50; i++) expect(generatePassword("chars")).toMatch(/^[a-km-np-zA-HJ-NP-Z2-9]{12}$/);
    expect(passwordAlphabet.chars).not.toMatch(/[01oOlIi]/);
  });

  it("varies", () => {
    expect(new Set(Array.from({ length: 20 }, () => generatePassword("chars"))).size).toBe(20);
  });
});
