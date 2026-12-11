import { File, FileArchive, FileAudio, FileImage, FileText, FileVideo, type LucideIcon } from "lucide-react";

const kinds: [LucideIcon, string[]][] = [
  [FileVideo, ["mp4", "mkv", "mov", "avi", "webm", "m4v", "wmv", "mpg", "mpeg", "ts"]],
  [FileImage, ["jpg", "jpeg", "png", "gif", "webp", "heic", "heif", "avif", "tif", "tiff", "raw", "dng", "svg", "bmp"]],
  [FileAudio, ["mp3", "flac", "wav", "m4a", "aac", "ogg", "opus", "aiff"]],
  [FileArchive, ["zip", "tar", "gz", "tgz", "bz2", "xz", "zst", "7z", "rar", "iso", "dmg"]],
  [FileText, ["pdf", "txt", "md", "doc", "docx", "odt", "rtf", "csv", "xls", "xlsx", "ods", "ppt", "pptx", "odp", "epub"]],
];

/** The icon for a file, from its path's extension. */
export function fileIcon(path: string): LucideIcon {
  const name = path.slice(path.lastIndexOf("/") + 1);
  const dot = name.lastIndexOf(".");
  const ext = dot > 0 ? name.slice(dot + 1).toLowerCase() : "";
  return kinds.find(([, exts]) => exts.includes(ext))?.[0] ?? File;
}
