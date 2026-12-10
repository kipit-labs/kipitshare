import type { LibraryFile } from "@/lib/api";

/** Every folder of the library holding a file, at any depth, by path. */
export function folders(files: Pick<LibraryFile, "path">[]): string[] {
  const all = new Set<string>();
  for (const f of files) {
    const parts = f.path.split("/").slice(0, -1);
    parts.forEach((_, i) => all.add(parts.slice(0, i + 1).join("/")));
  }
  return [...all].sort();
}

/** The files under folder, as the server takes them for a folder share. */
export const inFolder = <F extends Pick<LibraryFile, "path">>(files: F[], folder: string) => files.filter((f) => f.path.startsWith(`${folder}/`));

const base = (p: string) => p.split("/").pop() ?? p;

/** The name the server gives a share left without one: the file's; for several, the folder's (the one picked, else the
 * one they share), else the first file's without its extension. */
export function defaultName(picked: Pick<LibraryFile, "path">[], folder?: string): string {
  if (folder) return base(folder);
  if (picked.length === 0) return "";
  if (picked.length === 1) return base(picked[0].path);
  let dir = picked[0].path.split("/").slice(0, -1);
  for (const f of picked.slice(1)) while (dir.length && !f.path.startsWith(`${dir.join("/")}/`)) dir = dir.slice(0, -1);
  if (dir.length) return dir[dir.length - 1];
  return base(picked[0].path).replace(/\.[^.]*$/, "");
}
