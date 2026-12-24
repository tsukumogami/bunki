import { createContext, useContext, useEffect, useLayoutEffect, useRef, type ReactNode } from "react";

// A permission card arrives on a timer, above things the person may be about
// to press, and it moves when something above it comes or goes. This file
// keeps its buttons from taking a click or a key press meant for what was
// there before.

// SETTLE_MS is how long a card takes no press after it appears or moves.
export const SETTLE_MS = 700;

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

// spots measures the answer buttons, Allow once and Deny; none under a DOM
// that lays nothing out.
function spots(place: HTMLElement): Spot[] {
  return Array.from(place.querySelectorAll("button"))
    .filter((b) => b.className.startsWith("permission-") && typeof b.getBoundingClientRect === "function")
    .map((b) => {
      const { top, bottom, left, right } = b.getBoundingClientRect();
      return { top, bottom, left, right };
    });
}

// under is which of the buttons the pointer is on or next to, up being how
// far above their places they're looked for; -1 for none.
function under(at: readonly Spot[], up = 0): number {
  const p = pointer;
  if (p === null) {
    return -1;
  }
  return at.findIndex((s) => p.x >= s.left - CLEAR && p.x <= s.right + CLEAR && p.y >= s.top - up - CLEAR && p.y <= s.bottom - up + CLEAR);
}

function moved(a: readonly Spot[], b: readonly Spot[]): boolean {
  return a.length !== b.length || a.some((s, i) => Math.abs(s.top - (b[i]?.top ?? 0)) >= 1 || Math.abs(s.left - (b[i]?.left ?? 0)) >= 1);
}

// CardPlace holds one permission card; give it the request's id as its key.
//
// When the card appears, or anything but the person's own scroll moves it,
// and a button would then sit under the resting pointer, it leaves room above
// the card so the buttons start below the pointer, before the page is drawn.
// So a click made without moving the pointer, however late, lands on no
// button.
//
// For SETTLE_MS after that the card also takes no press: one already on its
// way, a pointer still moving, or a key that reached a button through Tab. A
// press is judged by when it was made, by the event's own time, so one that
// waited for a slow draw counts as made before it.
//
// Moves are found by watching the page for changes. The watcher runs after
// the change and the conversation's own scroll that goes with it, and before
// they're drawn.
export function CardPlace({ className, children }: { className?: string; children: ReactNode }) {
  const ref = useRef<HTMLDivElement | null>(null);
  const roomRef = useRef<HTMLDivElement | null>(null);
  const cardMoved = useContext(CardMoved);
  const told = useRef(cardMoved);
  told.current = cardMoved;

  useLayoutEffect(() => {
    const place = ref.current;
    const above = roomRef.current;
    if (place === null || above === null) {
      return;
    }
    let last: Spot[] = [];
    let since = performance.now();
    let room = 0;
    // early says the last press on the card began before it had settled, so
    // the click that ends it is dropped however long it was held.
    let early = false;

    const check = () => {
      const now = spots(place);
      if (!moved(now, last)) {
        return;
      }
      since = performance.now();
      const on = under(now);
      if (on !== -1 && on !== under(last)) {
        const p = pointer;
        const top = (now[0]?.top ?? 0) - room;
        // Without any room the buttons may be clear of it.
        const next = p === null || under(now, room) === -1 ? 0 : p.y + CLEAR + 1 - top;
        if (next !== room) {
          room = next;
          above.style.height = `${room}px`;
        }
      }
      last = spots(place);
      told.current();
    };
    // A scroll or a resize is the person's own: they see the card move.
    const note = () => {
      last = spots(place);
    };
    const settling = (e: Event) => e.timeStamp < since + SETTLE_MS;
    const press = (e: Event) => {
      early = settling(e) || (e as KeyboardEvent).repeat === true;
    };
    const click = (e: Event) => {
      if (early || settling(e)) {
        e.preventDefault();
        e.stopPropagation();
      }
      early = false;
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
    document.addEventListener("scroll", note, true);
    window.addEventListener("resize", note);
    place.addEventListener("pointerdown", press, true);
    place.addEventListener("keydown", press, true);
    place.addEventListener("click", click, true);
    return () => {
      gone = true;
      watcher.disconnect();
      document.removeEventListener("scroll", note, true);
      window.removeEventListener("resize", note);
      place.removeEventListener("pointerdown", press, true);
      place.removeEventListener("keydown", press, true);
      place.removeEventListener("click", click, true);
    };
  }, []);

  return (
    <div className={className} ref={ref}>
      <div className="card-room" ref={roomRef} />
      {children}
    </div>
  );
}
