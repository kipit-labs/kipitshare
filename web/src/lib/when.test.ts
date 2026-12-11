import { describe, expect, it } from "vitest";

import { duration, relative } from "./when";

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

describe("duration", () => {
  it("gives the two largest units", () => {
    expect(duration(3_600_000 + 5 * 60_000 + 7_000, "en")).toBe("1 hr, 5 min");
    expect(duration(2 * 3_600_000 + 9_000, "en")).toBe("2 hr");
    expect(duration(40_000, "en")).toBe("40 sec");
    expect(duration(0, "en")).toBe("0 sec");
  });
});
