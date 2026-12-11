import { describe, expect, it } from "vitest";

import { browse, crumbs } from "./group";

const f = (...entries: [string, number][]) => entries.map(([path, size]) => ({ path, size }));
const files = f(["b/new.mkv", 5], ["new.pdf", 1], ["a/z/x.mp4", 3], ["b/old.mkv", 2], ["old.pdf", 4], ["a/y.txt", 1]);

describe("browsing the library", () => {
  it("lists a folder's subfolders by name, with what they hold, and its own files in the list's order", () => {
    const at = browse(files, "");
    expect(at.folders).toEqual([
      { name: "a", path: "a", files: 2, size: 4 },
      { name: "b", path: "b", files: 2, size: 7 },
    ]);
    expect(at.files.map((x) => x.path)).toEqual(["new.pdf", "old.pdf"]);
  });

  it("opens a folder by its path", () => {
    const at = browse(files, "a");
    expect(at.folders).toEqual([{ name: "z", path: "a/z", files: 1, size: 3 }]);
    expect(at.files.map((x) => x.path)).toEqual(["a/y.txt"]);
  });

  it("doesn't take a neighbour sharing the folder's prefix", () => {
    expect(browse(f(["ab/x", 1]), "a")).toEqual({ folders: [], files: [] });
  });

  it("breaks a path into the folders leading to it", () => {
    expect(crumbs("films/old reels/1998")).toEqual([
      { name: "films", path: "films" },
      { name: "old reels", path: "films/old reels" },
      { name: "1998", path: "films/old reels/1998" },
    ]);
    expect(crumbs("")).toEqual([]);
  });
});
