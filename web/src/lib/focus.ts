/** Focuses the first heading shown in root , else root. */
export function focusHeading(root: HTMLElement | null) {
  const headings = [...(root?.querySelectorAll<HTMLElement>("h1, h2") ?? [])];
  const heading = headings.find((h) => h.getClientRects().length > 0) ?? root;
  heading?.setAttribute("tabindex", "-1");
  heading?.focus({ preventScroll: true });
}
