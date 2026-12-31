/** Gives the visitor the file at url. A download goes past the service worker: the page asks for the file, then gives it. */
export async function save(url: string) {
  const res = await fetch(url);
  const attachment = res.headers.get("Content-Disposition");
  if (!res.ok || !attachment) return location.reload(); // no longer to be had: the page says why
  const file = document.createElement("a");
  file.href = URL.createObjectURL(await res.blob());
  file.download = fileName(attachment) ?? url.split("/").pop()!;
  file.click();
  setTimeout(() => URL.revokeObjectURL(file.href), 60_000);
}

/** The name in a Content-Disposition header, plain or encoded (filename*). */
export function fileName(header: string): string | undefined {
  const encoded = /filename\*=utf-8''([^;]+)/i.exec(header)?.[1];
  return encoded ? decodeURIComponent(encoded) : /filename="?([^";]+)/.exec(header)?.[1];
}

/** Makes the links matching selector save their file. */
export function saveLinks(selector: string) {
  document.addEventListener(
    "click",
    (e) => {
      const link = (e.target as Element).closest?.<HTMLAnchorElement>(selector);
      if (!link) return;
      e.preventDefault();
      void save(link.href);
    },
    true,
  );
}
