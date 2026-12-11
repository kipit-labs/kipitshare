import { File, FileArchive, FileAudio, FileImage, FileText, FileVideo } from "lucide-react";
import { describe, expect, it } from "vitest";

import { fileIcon } from "./kind";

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
