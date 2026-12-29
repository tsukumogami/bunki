import { useEffect, useRef } from "react";

// useEscape hands onEscape the Escape that comes while active is true. It's
// taken on the way down, before the page's own Escape, which would otherwise go
// home. What it closes ends active, but the key can still be down and go on
// repeating, so the listener stays until the key is let go of or pressed again:
// one press closes one thing. An Escape that ends the composing of a letter is
// the keyboard's.
export function useEscape(active: boolean, onEscape: () => void): void {
  const latest = useRef(onEscape);
  latest.current = onEscape;
  useEffect(() => {
    if (!active) {
      return;
    }
    let held = false;
    let over = false;
    const stop = () => {
      document.removeEventListener("keydown", onDown, true);
      document.removeEventListener("keyup", onUp, true);
    };
    const onDown = (event: KeyboardEvent) => {
      if (event.key !== "Escape") {
        return;
      }
      if (held && event.repeat) {
        event.preventDefault();
        return;
      }
      held = false;
      if (over) {
        stop();
      } else if (!event.defaultPrevented && !event.isComposing) {
        event.preventDefault();
        held = true;
        latest.current();
      }
    };
    const onUp = (event: KeyboardEvent) => {
      if (event.key !== "Escape") {
        return;
      }
      held = false;
      if (over) {
        stop();
      }
    };
    document.addEventListener("keydown", onDown, true);
    document.addEventListener("keyup", onUp, true);
    return () => {
      over = true;
      if (!held) {
        stop();
      }
    };
  }, [active]);
}
