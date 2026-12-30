import { File, FileArchive, FileAudio, FileImage, FileText, FileVideo } from "lucide-react";
import { describe, expect, it } from "vitest";

import { fileIcon, nameParts } from "./kind";

describe("a file's icon", () => {
  it("follows the extension, whatever its case and folder", () => {
    expect(fileIcon("films/Night walk.MKV")).toBe(FileVideo);
    expect(fileIcon("photo.jpeg")).toBe(FileImage);
    expect(fileIcon("song.flac")).toBe(FileAudio);
    expect(fileIcon("backup.tar.gz")).toBe(FileArchive);
    expect(fileIcon("notes.pdf")).toBe(FileText);
  });

  it("is a plain file without a known extension", () => {
    expect(fileIcon("README")).toBe(File);
    expect(fileIcon("archive.v2/data")).toBe(File);
    expect(fileIcon("thing.xyz")).toBe(File);
  });
});

it("a file's name is split from its extension", () => {
  expect(nameParts("films/Concert, full set.mkv")).toEqual({ stem: "Concert, full set", ext: "mkv" });
  expect(nameParts("v1.2/README")).toEqual({ stem: "README", ext: "" });
  expect(nameParts(".hidden")).toEqual({ stem: ".hidden", ext: "" });
  expect(nameParts("Mr. Smith goes")).toEqual({ stem: "Mr. Smith goes", ext: "" });
});
