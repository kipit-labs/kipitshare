/** Names the tab after the page; name is "" for none. */
export function setTitle(name: string) {
  document.title = name ? `${name} · kipitshare` : "kipitshare";
}
