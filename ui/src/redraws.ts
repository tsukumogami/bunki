import { useLayoutEffect } from "react";

// How often each part of the page was drawn, to check that a change redraws
// what it changed and nothing else. It's off unless the window's localStorage
// has REDRAWS_KEY set to "1" as the page loads, and works in a release build
// like in any other.

export const REDRAWS_KEY = "bunki.redraws";

// Redraws are the counts by part, then by the id of what the part shows.
export type Redraws = Record<string, Record<string, number>>;

interface CountingWindow {
  localStorage: Pick<Storage, "getItem">;
  bunkiRedraws?: () => Redraws;
}

let counts: Map<string, Map<string, number>> | null = null;

// countRedraws switches the count on when the window asks for it, and then
// has window.bunkiRedraws() give the counts so far. Without that, or with
// storage that throws, it defines nothing. The page calls it once, before its
// first draw.
export function countRedraws(window: CountingWindow): void {
  counts = null;
  try {
    if (window.localStorage.getItem(REDRAWS_KEY) !== "1") {
      return;
    }
  } catch {
    return;
  }
  const on = new Map<string, Map<string, number>>();
  counts = on;
  window.bunkiRedraws = () => Object.fromEntries([...on].map(([part, ids]) => [part, Object.fromEntries(ids)]));
}

// useRedrawCount counts each time the part is drawn and the draw reaches the
// page, its first included, so a part that's made anew instead of redrawn
// shows too. Under StrictMode a development build counts that first one twice.
export function useRedrawCount(part: string, id = ""): void {
  const on = counts;
  if (on === null) {
    return;
  }
  // The count is switched on before the first draw or never, so the hook is
  // called at every draw or at none.
  useLayoutEffect(() => {
    const ids = on.get(part) ?? new Map<string, number>();
    on.set(part, ids.set(id, (ids.get(id) ?? 0) + 1));
  });
}
