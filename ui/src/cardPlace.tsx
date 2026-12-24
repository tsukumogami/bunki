import { createContext, useContext, useEffect, useLayoutEffect, useRef, type ReactNode } from "react";

// A permission card or a question arrives on a timer, above things the person
// may be about to press, and it moves when something above it comes or goes.
// This file keeps its buttons from taking a click or a key press meant for what
// was there before.

// SETTLE_MS is how long a card takes no press after it appears or moves: long
// enough for the person to see it, and longer than a double-click, 500 ms on
// the Mac it was measured on. The page adds next to nothing: in Chrome a card
// was drawn at most 17 ms after the change that brought it, tall or short.
export const SETTLE_MS = 700;

// WHEEL_MS is how long after a turn of the wheel, or an arrow key on a choice,
// a scroll is still its doing, and how long after a key press a scroll may be
// the key's instead of the wheel's.
const WHEEL_MS = 500;

// CLEAR is the room kept between a resting pointer and the buttons, in
// pixels.
const CLEAR = 8;

interface Point {
  x: number;
  y: number;
}

// pointer is where the person's pointer was last seen; null before the first
// move and once it leaves the page.
let pointer: Point | null = null;

// usePointer follows the pointer, so a card that has just arrived knows where
// it rests. App calls it, since a card's own listeners would start too late.
export function usePointer(): void {
  useEffect(() => {
    const seen = (e: PointerEvent) => {
      pointer = { x: e.clientX, y: e.clientY };
    };
    const left = () => {
      pointer = null;
    };
    document.addEventListener("pointermove", seen, true);
    document.addEventListener("pointerdown", seen, true);
    document.documentElement.addEventListener("pointerleave", left);
    return () => {
      document.removeEventListener("pointermove", seen, true);
      document.removeEventListener("pointerdown", seen, true);
      document.documentElement.removeEventListener("pointerleave", left);
      left();
    };
  }, []);
}

// CardMoved is told when the card moved or its text opened, some of which
// happens outside the conversation's own commits. The conversation notes its
// reading position again then, or its next refresh would undo the move and
// bring the buttons back under the pointer.
export const CardMoved = createContext<() => void>(() => {});

// Spot is where one of the card's buttons is.
interface Spot {
  top: number;
  bottom: number;
  left: number;
  right: number;
}

// permissionButtons are a permission card's answer buttons, Allow once and Deny.
function permissionButtons(place: HTMLElement): HTMLElement[] {
  return Array.from(place.querySelectorAll("button")).filter((b) => b.className.startsWith("permission-"));
}

// spots measures the card's controls; none under a DOM that lays nothing out.
function spots(controls: readonly HTMLElement[]): Spot[] {
  return controls
    .filter((b) => typeof b.getBoundingClientRect === "function")
    .map((b) => {
      const { top, bottom, left, right } = b.getBoundingClientRect();
      return { top, bottom, left, right };
    });
}

// under is which of the buttons the pointer is within near pixels of, up being
// how far above their places they're looked for; -1 for none.
function under(at: readonly Spot[], near: number, up = 0): number {
  const p = pointer;
  if (p === null) {
    return -1;
  }
  return at.findIndex((s) => p.x >= s.left - near && p.x <= s.right + near && p.y >= s.top - up - near && p.y <= s.bottom - up + near);
}

function moved(a: readonly Spot[], b: readonly Spot[]): boolean {
  return a.length !== b.length || a.some((s, i) => Math.abs(s.top - (b[i]?.top ?? 0)) >= 1 || Math.abs(s.left - (b[i]?.left ?? 0)) >= 1);
}

// CardPlace holds one card; give it the request's id as its key. controls finds
// the buttons it keeps clear of the pointer, the topmost first: a permission
// card's unless another card says which are its own. The rest below calls them
// the buttons.
//
// When the card appears, or a change to the page moves it,
// and a button would then sit under the resting pointer, it leaves room above
// the card so the buttons start below the pointer, before the page is drawn.
// So a click made without moving the pointer, however late, lands on no
// button. The room stays once the pointer has gone, since closing it would
// move the buttons again.
//
// For SETTLE_MS after that, or after a scroll that isn't the wheel's moves it,
// the card also takes no press: one already on its
// way, a pointer still moving, or a key that reached a button through Tab. A
// press is judged by when it was made, by the event's own time, so one that
// waited for a slow draw counts as made before it.
//
// arrows is for a card with choices that the arrow keys move between; a
// permission card has none and leaves it off. With it, a scroll that an arrow
// key on a choice made, to bring the next one into view, holds up no further
// arrow key on a choice. It holds up all else: a click, Enter and Space. And an
// arrow key that comes too early is dropped whole, so the choice with the focus
// stays the one that's chosen.
//
// Moves are found by watching the page for changes. The watcher runs after
// the change and the conversation's own scroll that goes with it, and before
// they're drawn. Fonts that finish loading can move the card with no such
// change, a long text that wraps differently for one, so it looks then too,
// though the page may have been drawn with them by then.
export function CardPlace({ className, controls = permissionButtons, arrows = false, children }: { className?: string; controls?: (place: HTMLElement) => HTMLElement[]; arrows?: boolean; children: ReactNode }) {
  const ref = useRef<HTMLDivElement | null>(null);
  const roomRef = useRef<HTMLDivElement | null>(null);
  const cardMoved = useContext(CardMoved);
  const told = useRef(cardMoved);
  told.current = cardMoved;
  const find = useRef(controls);
  find.current = controls;

  useLayoutEffect(() => {
    const place = ref.current;
    const above = roomRef.current;
    if (place === null || above === null) {
      return;
    }
    let last: Spot[] = [];
    // since is when the card last moved, and arrowsSince the same for arrow
    // keys on a choice, which don't count a scroll that one of them made.
    let since = performance.now();
    let arrowsSince = since;
    let room = 0;
    // early says the last press on the card began before it had settled, so
    // the click that ends it is dropped however long it was held. So is one
    // from a key that repeats: it was held since before focus got here.
    let early = false;
    // byArrow says that press was an arrow key on a choice, and arrowed when
    // the last one came that wasn't early. Neither is set without arrows.
    let byArrow = false;
    let arrowed = -Infinity;

    const check = () => {
      const now = spots(find.current(place));
      if (!moved(now, last)) {
        return;
      }
      since = arrowsSince = performance.now();
      const on = under(now, CLEAR);
      if (on !== -1 && on !== under(last, 0)) {
        const p = pointer;
        const top = (now[0]?.top ?? 0) - room;
        // Without any room the buttons may be clear of it.
        const next = p === null || under(now, CLEAR, room) === -1 ? 0 : p.y + CLEAR + 1 - top;
        if (next !== room) {
          room = next;
          above.style.height = `${room}px`;
        }
      }
      last = spots(find.current(place));
      told.current();
    };
    // The person sees the card move as they turn the wheel or resize the
    // window. Any other scroll may be theirs too, by the keyboard, or the
    // browser's, making up for something that came or went above: the card
    // then settles again. No scroll changes the room, which would hold the
    // card at the pointer while the person scrolls past it.
    const note = () => {
      last = spots(find.current(place));
    };
    let wheeled = -Infinity;
    const wheel = (e: Event) => {
      wheeled = e.timeStamp;
    };
    // Tab scrolls the next button into view and PageDown scrolls by a page,
    // wherever the focus is. A trackpad goes on sending wheel events once the
    // fingers are off it, so one that comes after the key doesn't make the
    // scroll the wheel's.
    let keyed = -Infinity;
    const key = (e: Event) => {
      keyed = e.timeStamp;
    };
    const scroll = () => {
      const now = performance.now();
      const byWheel = now - wheeled < WHEEL_MS && now - keyed >= WHEEL_MS;
      if (!byWheel && moved(spots(find.current(place)), last)) {
        since = now;
        if (now - arrowed >= WHEEL_MS) {
          arrowsSince = now;
        }
      }
      note();
    };
    const settling = (e: Event) => e.timeStamp < (byArrow ? arrowsSince : since) + SETTLE_MS;
    const press = (e: Event) => {
      byArrow = arrows && e.type === "keydown" && (e as KeyboardEvent).key.startsWith("Arrow") && (e.target as HTMLInputElement).type === "radio";
      early = settling(e) || (e as KeyboardEvent).repeat === true;
      if (byArrow && !early) {
        arrowed = e.timeStamp;
      } else if (byArrow) {
        // An arrow key moves the focus to the next choice and then clicks it.
        // With the click alone dropped, the focus would be on one choice and
        // another one chosen.
        e.preventDefault();
      }
    };
    // A mouse press moves the focus before its click comes, and a tap does so
    // as it ends. One made too early leaves the focus where it was, or the
    // next space the person types would press the button.
    const hold = (e: Event) => {
      if (early || settling(e)) {
        e.preventDefault();
      }
    };
    const click = (e: Event) => {
      if (early || settling(e)) {
        e.preventDefault();
        e.stopPropagation();
      } else if (byArrow) {
        // The page hears of a scroll later than of the click, and a change the
        // click makes would be taken for what moved the card.
        scroll();
      }
      early = false;
      byArrow = false;
    };

    const watcher = new MutationObserver(check);
    watcher.observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true });
    // The card's own arrival came before the watcher. Its first check waits
    // as long as the watcher would, for the conversation's scroll.
    let gone = false;
    queueMicrotask(() => {
      if (!gone) {
        check();
      }
    });
    // A document may have no document.fonts, as in most of the page's tests.
    const fonts = document.fonts as FontFaceSet | undefined;
    fonts?.addEventListener("loadingdone", check);
    document.addEventListener("wheel", wheel, { capture: true, passive: true });
    document.addEventListener("keydown", key, true);
    document.addEventListener("scroll", scroll, true);
    window.addEventListener("resize", note);
    place.addEventListener("pointerdown", press, true);
    place.addEventListener("keydown", press, true);
    place.addEventListener("mousedown", hold, true);
    place.addEventListener("click", click, true);
    return () => {
      gone = true;
      watcher.disconnect();
      fonts?.removeEventListener("loadingdone", check);
      document.removeEventListener("wheel", wheel, true);
      document.removeEventListener("keydown", key, true);
      document.removeEventListener("scroll", scroll, true);
      window.removeEventListener("resize", note);
      place.removeEventListener("pointerdown", press, true);
      place.removeEventListener("keydown", press, true);
      place.removeEventListener("mousedown", hold, true);
      place.removeEventListener("click", click, true);
    };
  }, [arrows]);

  return (
    <div className={className} ref={ref}>
      <div className="card-room" ref={roomRef} />
      {children}
    </div>
  );
}
