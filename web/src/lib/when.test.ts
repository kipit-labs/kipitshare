import { describe, expect, it } from "vitest";

import { relative } from "./when";

const now = new Date("2026-12-05T09:00:00Z");
const at = (ms: number) => new Date(now.getTime() + ms);

describe("relative", () => {
  it("picks the largest unit", () => {
    expect(relative(at(3 * 86_400_000), now, "en")).toBe("in 3 days");
    expect(relative(at(-2 * 3_600_000), now, "en")).toBe("2 hours ago");
    expect(relative(at(90 * 60_000), now, "en")).toBe("in 2 hours");
    expect(relative(at(7 * 86_400_000), now, "fr")).toBe("dans 7 jours");
    expect(relative(at(86_400_000), now, "fr")).toBe("demain");
  });
  it("says now under a minute", () => {
    expect(relative(at(20_000), now, "en")).toBe("now");
  });
});
