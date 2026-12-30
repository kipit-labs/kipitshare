/** A path's file name and its folder, "" at the library's root. */
export const split = (path: string) => {
  const i = path.lastIndexOf("/");
  return { name: path.slice(i + 1), folder: path.slice(0, i + 1) };
};

export type Folder = { name: string; path: string; files: number; size: number };

/** What a folder holds ("" for the library's root): its subfolders by name, with the files and bytes under each, and
 * its own files in the list's order. */
export function browse<F extends { path: string; size: number }>(files: F[], dir: string, lang?: string) {
  const prefix = dir ? `${dir}/` : "";
  const folders = new Map<string, Folder>();
  const own: F[] = [];
  for (const f of files) {
    if (!f.path.startsWith(prefix)) continue;
    const rest = f.path.slice(prefix.length);
    const i = rest.indexOf("/");
    if (i < 0) {
      own.push(f);
      continue;
    }
    const name = rest.slice(0, i);
    const sub = folders.get(name) ?? { name, path: prefix + name, files: 0, size: 0 };
    sub.files++;
    sub.size += f.size;
    folders.set(name, sub);
  }
  return { folders: [...folders.values()].sort((a, b) => a.name.localeCompare(b.name, lang)), files: own };
}

/** The folders leading to a folder, from the root's first one down to it. */
export const crumbs = (dir: string) =>
  dir ? dir.split("/").map((name, i, parts) => ({ name, path: parts.slice(0, i + 1).join("/") })) : [];

/** A folder's place in the address: `?in=films/old%20reels`, nothing for the root. */
export const at = (path: string) => ({ search: path ? `?${new URLSearchParams({ in: path })}` : "" });
