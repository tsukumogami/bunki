// scrollerOf is what scrolls the part, if anything does. Where the part stands
// decides that, not the part.
export function scrollerOf(part: HTMLElement): HTMLElement | null {
  if (typeof getComputedStyle !== "function") {
    return null;
  }
  for (let e: HTMLElement | null = part; e !== null; e = e.parentElement) {
    if (/^(auto|scroll)$/.test(getComputedStyle(e).overflowY)) {
      return e;
    }
  }
  return null;
}
