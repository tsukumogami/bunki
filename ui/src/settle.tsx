import { useEffect } from "react";
import { SETTLE_MS } from "./cardPlace";

// A row of the session list, or an entry of another list, can move under a
// resting pointer: a session starts or ends, the setup band comes, the page
// scrolls. This guard keeps a press meant for what was there before from
// opening what's there now. The cards have a guard of their own, CardPlace,
// which also makes room for them; rows never move to make room.

// SETTLES is the attribute that puts a button under the guard. Its value says
// what the button is for, such as "row:" and a session's id. A button that
// comes back with the same value in the same place hasn't moved.
const SETTLES = "data-settles";

// settles gives the attribute for a button that does what key says.
export function settles(key: string): { "data-settles": string } {
  return { [SETTLES]: key };
}

// SCROLLED_MS is how long after a turn of the wheel, a drag or a key that
// scrolls, a scroll is still the person's doing.
const SCROLLED_MS = 500;

// SCROLL_KEYS scroll the page or bring the next button into view. Typed in a
// text field they move the caret instead, all but Tab.
const SCROLL_KEYS = new Set(["ArrowUp", "ArrowDown", "PageUp", "PageDown", "Home", "End", "Tab", " "]);
const TEXT_FIELDS = new Set(["input", "textarea"]);

// LET_GO_MS is how long after a press is let go of its click may still come.
const LET_GO_MS = 1000;

// Place is where a guarded button is on the screen, and how far everything
// around it was scrolled then.
interface Place {
  top: number;
  bottom: number;
  left: number;
  right: number;
  down: number;
  across: number;
  // room is how far everything around it can be scrolled.
  room: number;
}

const differ = (a: number, b: number) => Math.abs(a - b) >= 1;

// useSettle guards every button that `settles` marks, wherever on the page it
// is. App calls it once.
//
// After each change to the page, before it's drawn, and after each scroll and
// resize, it looks at where the guarded buttons are. One that wasn't there
// before, or that moved on the screen, takes no press for SETTLE_MS: no click,
// Enter or Space. A press is judged by when it began, so one already on its way
// as the button moved, or held since before, is dropped too.
//
// Two moves don't count. One is the person's own scrolling, which they watch,
// but not what the browser scrolls back when a list got shorter. The other is
// what their own press did at once, as folding a branch does, or Esc going to
// the home view, but for a button that a click brought under the pointer, which
// a double-click would hit.
export function useSettle(): void {
  useEffect(() => {
    let last = new Map<string, Place>();
    // since is when each button last moved or arrived.
    const since = new Map<string, number>();
    let scrolledAt = -Infinity;
    // began is the press under way or just let go of: when it began and ended,
    // and whether a key made it.
    let began: { at: number; ended?: number; byKey: boolean } | null = null;
    // own is set while the page is changed by a press it let through, and says
    // where that was; a key's press has no place.
    let own: { x: number; y: number } | "key" | null = null;
    let clear: ReturnType<typeof setTimeout> | undefined;
    // held is what the pointer is pressed on.
    let held: EventTarget | null = null;

    // places finds the guarded buttons that are laid out. The tests' DOM lays
    // nothing out, unless a test gives it a layout.
    const places = () => {
      const found = new Map<string, Place>();
      const scrolls = new Map<Element, { down: number; across: number; room: number }>();
      const scrolled = (el: Element | null): { down: number; across: number; room: number } => {
        if (el === null) {
          return { down: 0, across: 0, room: 0 };
        }
        let sum = scrolls.get(el);
        if (sum === undefined) {
          const outer = scrolled(el.parentElement ?? null);
          sum = { down: outer.down + el.scrollTop, across: outer.across + el.scrollLeft, room: outer.room + el.scrollHeight - el.clientHeight };
          scrolls.set(el, sum);
        }
        return sum;
      };
      for (const button of Array.from(document.querySelectorAll("button"))) {
        const key = button.getAttribute(SETTLES);
        if (key === null || typeof button.getBoundingClientRect !== "function") {
          continue;
        }
        const { top, bottom, left, right } = button.getBoundingClientRect();
        if (bottom > top) {
          found.set(key, { top, bottom, left, right, ...scrolled(button.parentElement ?? null) });
        }
      }
      return found;
    };

    const look = () => {
      const now = performance.now();
      const at = places();
      const byPerson = now - scrolledAt < SCROLLED_MS;
      for (const [key, place] of at) {
        const was = last.get(key);
        if (was !== undefined) {
          const down = place.top - was.top;
          const across = place.left - was.left;
          if (!differ(down, 0) && !differ(across, 0)) {
            continue;
          }
          const shorter = place.room <= was.room - 1;
          if (byPerson && !shorter && !differ(down, was.down - place.down) && !differ(across, was.across - place.across)) {
            continue;
          }
        }
        if (own !== null && !(own !== "key" && own.x >= place.left && own.x < place.right && own.y >= place.top && own.y < place.bottom)) {
          continue;
        }
        since.set(key, now);
      }
      for (const key of since.keys()) {
        if (!at.has(key)) {
          since.delete(key);
        }
      }
      last = at;
    };

    const wheel = (e: Event) => {
      scrolledAt = e.timeStamp;
    };
    // The page hears of a scroll after it happened, and what drags it may be
    // held for longer than SCROLLED_MS. A finger that scrolls sends touchmove
    // alone: the browser has ended its pointer events.
    const drag = (e: PointerEvent) => {
      if (e.buttons > 0) {
        scrolledAt = e.timeStamp;
      }
    };
    // A scrollbar's thumb sends nothing while it's dragged but the scrolls of
    // what it was pressed on.
    const scroll = (e: Event) => {
      if (held !== null && e.target === held) {
        scrolledAt = e.timeStamp;
      }
      look();
    };
    // mine takes what happens to the page now for the person's own doing.
    const mine = (how: { x: number; y: number } | "key") => {
      own = how;
      clearTimeout(clear);
      clear = setTimeout(() => {
        own = null;
      }, 0);
    };
    const press = (e: Event) => {
      if (e.type === "pointerdown") {
        held = e.target;
      }
      const key = e.type === "keydown" ? (e as KeyboardEvent).key : undefined;
      const typed = TEXT_FIELDS.has((e.target as Element | null)?.localName ?? "") && key !== "Tab";
      if (key !== undefined && SCROLL_KEYS.has(key) && !typed) {
        scrolledAt = e.timeStamp;
      }
      if (key === "Escape") {
        mine("key");
      }
      if (key === undefined || key === "Enter" || key === " ") {
        // A key that repeats has been held since its first press.
        if ((e as KeyboardEvent).repeat !== true || began === null) {
          began = { at: e.timeStamp, byKey: key !== undefined };
        }
      }
    };
    const ended = (e: Event) => {
      if (e.type !== "keyup") {
        held = null;
      }
      if (began !== null && began.byKey === (e.type === "keyup")) {
        began.ended = e.timeStamp;
      }
    };
    const click = (e: MouseEvent) => {
      // A click that no press made is a script's, such as a screen reader's.
      const made = began !== null && (began.ended === undefined || e.timeStamp - began.ended < LET_GO_MS) ? began : null;
      const at = made === null ? e.timeStamp : Math.min(made.at, e.timeStamp);
      let el = e.target as Element | null;
      while (el !== null && el.localName !== "button") {
        el = el.parentNode as Element | null;
      }
      const key = el === null ? null : el.getAttribute(SETTLES);
      if (key !== null && at < (since.get(key) ?? -Infinity) + SETTLE_MS) {
        e.preventDefault();
        e.stopPropagation();
        return;
      }
      mine(made === null || made.byKey ? "key" : { x: e.clientX, y: e.clientY });
    };

    look();
    const watcher = new MutationObserver(look);
    watcher.observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true });
    // A document may have no document.fonts, as in most of the page's tests.
    const fonts = document.fonts as FontFaceSet | undefined;
    fonts?.addEventListener("loadingdone", look);
    window.addEventListener("resize", look);
    document.addEventListener("scroll", scroll, true);
    document.addEventListener("wheel", wheel, { capture: true, passive: true });
    document.addEventListener("touchmove", wheel, { capture: true, passive: true });
    document.addEventListener("pointermove", drag, true);
    document.addEventListener("pointerdown", press, true);
    document.addEventListener("keydown", press, true);
    document.addEventListener("pointerup", ended, true);
    document.addEventListener("pointercancel", ended, true);
    document.addEventListener("keyup", ended, true);
    document.addEventListener("click", click, true);
    return () => {
      clearTimeout(clear);
      watcher.disconnect();
      fonts?.removeEventListener("loadingdone", look);
      window.removeEventListener("resize", look);
      document.removeEventListener("scroll", scroll, true);
      document.removeEventListener("wheel", wheel, true);
      document.removeEventListener("touchmove", wheel, true);
      document.removeEventListener("pointermove", drag, true);
      document.removeEventListener("pointerdown", press, true);
      document.removeEventListener("keydown", press, true);
      document.removeEventListener("pointerup", ended, true);
      document.removeEventListener("pointercancel", ended, true);
      document.removeEventListener("keyup", ended, true);
      document.removeEventListener("click", click, true);
    };
  }, []);
}
