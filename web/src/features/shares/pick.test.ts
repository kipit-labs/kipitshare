import { describe, expect, it } from "vitest";

import { defaultName, folders, inFolder } from "./pick";

const f = (...paths: string[]) => paths.map((path) => ({ path }));

describe("picking several files", () => {
  it("lists every folder holding a file", () => {
    expect(folders(f("a.mkv", "Trip/day1/a.jpg", "Trip/b.jpg", "Music/x.mp3"))).toEqual(["Music", "Trip", "Trip/day1"]);
  });

  it("takes a folder's files, not a neighbour's sharing its prefix", () => {
    expect(inFolder(f("Trip/a", "Trips/b", "Trip/x/c"), "Trip")).toEqual(f("Trip/a", "Trip/x/c"));
  });

  it("names a share as the server will", () => {
    expect(defaultName(f("Trip/a.jpg"), "Trip")).toBe("Trip");
    expect(defaultName(f("Trip/day1/a.jpg"))).toBe("a.jpg");
    expect(defaultName(f("Trip/day1/a.jpg", "Trip/day2/b.jpg"))).toBe("Trip");
    expect(defaultName(f("Mo/a", "Movies/b"))).toBe("a");
    expect(defaultName(f("song.mp3", "Trip/b.jpg"))).toBe("song");
    expect(defaultName([])).toBe("");
  });
});
